package ppc

import (
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

func u64ptr(v uint64) *uint64 { return &v }
func intptr(v int) *int       { return &v }
func boolptr(v bool) *bool    { return &v }

func TestPPC_ClosedLoopCompressibilityFeedbackUnlocksAndBypasses(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	// Base cost: remote=370ns, migration=4648ns -> needs (dst-src) >= 13 accesses to migrate uncompressed.
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig() // High=0.25x (1162ns -> >=4 accesses), Incomp=2.0x (9296ns -> >=26 accesses)

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		if err := coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}

	// Setup page 10 owned by GPU 1 with owner demand = 2, requester GPU 2 demand = 8 (delta = 6 -> benefit = 2220 ns < 4648 ns uncompressed!).
	pHigh := PageKey{PID: 1, VPN: 10}
	if err := coord.RecordOwner(Ownership{Page: pHigh, Owner: intptr(1), Cause: mmp.Cause{ID: "own-10", Sequence: 2}, Evidence: "test"}); err != nil {
		t.Fatal(err)
	}
	// Seed owner demand = 2 via synthetic prediction from GPU 1
	predOwner := mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: 3, TimeS: 1e-6, RequestID: "r-own-10", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10, EstimatedAccesses: u64ptr(2)},
	}
	if _, err := coord.SubmitPrediction(predOwner, "synthetic_ppc_fixture"); err != nil {
		t.Fatal(err)
	}

	// Record HintHigh (11) for page 10 -> effective C_mig drops 4648 -> 1162 ns -> benefit 2220 > 1162 -> UNLOCKS migration!
	coord.RecordCompressibilityHint(pHigh, HintHigh)
	predReq := mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 4, TimeS: 2e-6, RequestID: "r-req-10", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10, EstimatedAccesses: u64ptr(8)},
	}
	batch, err := coord.SubmitPrediction(predReq, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 1 || batch.Entries[0].Action != Migrate || batch.Entries[0].Reason != "compressibility_hint_unlocked" {
		t.Fatalf("expected HintHigh to unlock migration, got %+v", batch.Entries)
	}
	if batch.Entries[0].EffectiveMigrationCost != 1162 {
		t.Fatalf("expected EffectiveMigrationCost 1162, got %d", batch.Entries[0].EffectiveMigrationCost)
	}

	// Page 2000 (different 64 KiB fragment (VPN >> 4)): HintIncompressible (01) with delta = 15 (benefit = 5550 > 4648 base, but < 9296 incomp threshold) -> bypassed to RDMA!
	pIncomp := PageKey{PID: 1, VPN: 2000}
	if err := coord.RecordOwner(Ownership{Page: pIncomp, Owner: intptr(1), Cause: mmp.Cause{ID: "own-2000", Sequence: 5, TimeS: 2.5e-6}, Evidence: "test"}); err != nil {
		t.Fatal(err)
	}
	predOwn2 := mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: 6, TimeS: 3e-6, RequestID: "r-own-2000", VPN: 2000},
		Initiating: &mmp.Candidate{VPN: 2000, EstimatedAccesses: u64ptr(1)},
	}
	if _, err := coord.SubmitPrediction(predOwn2, "synthetic_ppc_fixture"); err != nil {
		t.Fatal(err)
	}
	coord.RecordCompressibilityHint(pIncomp, HintIncompressible)
	predReq2 := mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 7, TimeS: 4e-6, RequestID: "r-req-2000", VPN: 2000},
		Initiating: &mmp.Candidate{VPN: 2000, EstimatedAccesses: u64ptr(16)},
	}
	batch2, err := coord.SubmitPrediction(predReq2, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch2.Entries) != 1 || batch2.Entries[0].Action != MapRemotePTEOnly || batch2.Entries[0].Reason != "incompressible_rdma_bypass" {
		t.Fatalf("expected HintIncompressible to bypass to RDMA, got %+v", batch2.Entries)
	}

	stats := coord.SnapshotStats()
	if stats.HintUnlockedMigrations != 1 || stats.IncompressibleRDMABypass != 1 {
		t.Fatalf("expected 1 unlocked + 1 bypassed, got %+v", stats)
	}
}

func TestPPC_GRITReactiveNoPrefetchAndThrashProtection(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Policy = "grit"
	cfg.GRIT = DefaultGRITConfig()
	if cfg.GRIT.FaultThreshold != 4 || cfg.GRIT.AccessCounterThreshold != 256 || cfg.GRIT.NeighborGroupPages != 8 {
		t.Fatalf("unexpected GRIT defaults: %+v", cfg.GRIT)
	}

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		if err := coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	// Page 10 (group [8,16)) and speculative candidate 11.
	p10 := PageKey{PID: 1, VPN: 10}
	p11 := PageKey{PID: 1, VPN: 11}
	for _, pk := range []PageKey{p10, p11} {
		if err := coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "own-" + string(rune('0'+pk.VPN)), Sequence: 2}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}

	// Seed large LIBRA owner demand + native local monitor evidence on page 10.
	// GRIT MUST completely ignore r.Demands and never attach UsedSourceEvidence.
	ownerRec := coord.pages[p10]
	ownerRec.Demands[1] = Estimate{
		Value:    u64ptr(250),
		Evidence: string(mmp.Tier1LocalLookups),
		Monitor: &mmp.MonitorEvidence{
			Label: mmp.Tier1LocalLookups,
			Token: mmp.MonitorToken{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Generation: 1, Allocation: 1, Mapping: 1},
			Cause: mmp.Cause{ID: "mon-10", Sequence: 2, TimeS: 0.5e-6},
		},
	}

	// Fault 1 on page 10 with speculative candidate 11:
	// - Below FaultThreshold=4 -> MapRemotePTEOnly("grit_below_fault_threshold")
	// - Speculative candidate 11 -> NoOp("grit_reactive_no_prefetch")
	// - UsedSourceEvidence and UsedRequesterEstimate MUST be nil (independent of LIBRA).
	batch1, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 3, TimeS: 1e-6, RequestID: "grit-1", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10, EstimatedAccesses: u64ptr(1)},
		Candidates: []mmp.Candidate{{VPN: 11}},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch1.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(batch1.Entries))
	}
	if batch1.Entries[0].Action != MapRemotePTEOnly || batch1.Entries[0].Reason != "grit_below_fault_threshold" {
		t.Fatalf("expected remote-map below FaultThreshold=4, got %+v", batch1.Entries[0])
	}
	if batch1.Entries[0].UsedSourceEvidence != nil || batch1.Entries[0].UsedRequesterEstimate != nil {
		t.Fatalf("GRIT must not read LIBRA demands/evidence, got %+v", batch1.Entries[0])
	}
	if batch1.Entries[1].Action != NoOp || batch1.Entries[1].Reason != "grit_reactive_no_prefetch" {
		t.Fatalf("expected GRIT to reject speculative prefetch candidate, got %+v", batch1.Entries[1])
	}
	if _, err := coord.Resolve(Outcome{
		DecisionID: batch1.Entries[0].ID,
		Page:       p10,
		Cause:      mmp.Cause{ID: "res-grit-1", Sequence: 4, TimeS: 1.5e-6},
		Status:     "success",
		From:       1,
		To:         1,
		Evidence:   "test",
	}); err != nil {
		t.Fatal(err)
	}

	// Faults 2 & 3 stay remote-mapped (already confirmed).
	seq := uint64(5)
	for i := 2; i <= 3; i++ {
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "grit-" + string(rune('0'+i)), VPN: 10},
			Initiating: &mmp.Candidate{VPN: 10},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		if b.Entries[0].Action != NoOp || b.Entries[0].Reason != "remote_mapping_already_confirmed" {
			t.Fatalf("fault %d should stay remote-mapped below threshold 4, got %+v", i, b.Entries[0])
		}
		seq++
	}

	// Fault 4 triggers reactive migration despite large LIBRA owner demand.
	batch4, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "grit-4", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if batch4.Entries[0].Action != Migrate || batch4.Entries[0].Reason != "grit_reactive_migrate" {
		t.Fatalf("expected reactive migrate on fault 4, got %+v", batch4.Entries[0])
	}
	if batch4.Entries[0].UsedSourceEvidence != nil {
		t.Fatalf("GRIT must not attach LIBRA UsedSourceEvidence, got %+v", batch4.Entries[0].UsedSourceEvidence)
	}
	if _, err := coord.Resolve(Outcome{
		DecisionID:     batch4.Entries[0].ID,
		Page:           p10,
		Cause:          mmp.Cause{ID: "res-grit-4", Sequence: seq + 1, TimeS: float64(seq+1) * 1e-6},
		Status:         "success",
		From:           1,
		To:             2,
		Evidence:       "test",
		SourceReleased: true,
	}); err != nil {
		t.Fatal(err)
	}
	// Verify GRIT does NOT lock out subsequent migration via legacy RecentMigration / ThrashLimit=2.
	if !coord.pages[p10].RecentMigration {
		t.Fatalf("expected RecentMigration flag set on record after migration")
	}
	seq += 2
	// GPU 1 faults 4 times on page 10 -> not blocked by RecentMigration; Wait: GPU 2 is now owner,
	// so GPU 1 is a 2nd reader without writes -> non-destructive shared remote map (NO fake duplicate Migrate!).
	bBack, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "grit-back-1", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if bBack.Entries[0].Reason == "grit_ro_duplicate_copy" || bBack.Entries[0].Reason == "grit_thrash_remote_map" {
		t.Fatalf("unexpected legacy GRIT reason: %+v", bBack.Entries[0])
	}
}

func TestPPC_GRITPATableWritebackOver64Entries(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Policy = "grit"
	cfg.GRIT = DefaultGRITConfig()
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(200), CanMap: boolptr(true), Cause: mmp.Cause{ID: "ptcap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	// Use isolated 8-page groups (stride 8) so neighbor hints never shortcut FaultThreshold=4.
	seq := uint64(2)
	const totalPages = 70
	for i := 0; i < totalPages; i++ {
		vpn := uint64((i + 1) * 8)
		pk := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "ptown-" + string(rune(i+1)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		// 3 faults on each page (leaves RemoteFaults[2] == 3).
		for f := 0; f < 3; f++ {
			b, err := coord.SubmitPrediction(mmp.Prediction{
				Kind:       mmp.Synthetic,
				Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ptf-" + string(rune(i+1)) + "-" + string(rune('0'+f)), VPN: vpn},
				Initiating: &mmp.Candidate{VPN: vpn},
			}, "synthetic_ppc_fixture")
			if err != nil {
				t.Fatal(err)
			}
			seq++
			if f == 0 {
				if b.Entries[0].Action != MapRemotePTEOnly {
					t.Fatalf("page %d fault 0 should remote-map, got %+v", vpn, b.Entries[0])
				}
				if _, err := coord.Resolve(Outcome{
					DecisionID: b.Entries[0].ID, Page: pk,
					Cause:  mmp.Cause{ID: "ptres-" + b.Entries[0].ID, Sequence: seq, TimeS: float64(seq) * 1e-6},
					Status: "success", From: 1, To: 1, Evidence: "test",
				}); err != nil {
					t.Fatal(err)
				}
				seq++
			}
		}
	}
	if len(coord.paCache) != 64 || len(coord.paTable) != 6 {
		t.Fatalf("expected paCache=64 paTable=6 after 70 pages, got paCache=%d paTable=%d", len(coord.paCache), len(coord.paTable))
	}
	// Revisit the very first page (VPN 8), which was evicted into paTable with RemoteFaults[2]==3.
	// Its 4th fault MUST migrate immediately (state preserved across paTable writeback!).
	evicted := PageKey{PID: 1, VPN: 8}
	if _, inTable := coord.paTable[evicted]; !inTable {
		t.Fatalf("expected VPN 8 in paTable before reload")
	}
	b4, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ptf-evicted-4", VPN: 8},
		Initiating: &mmp.Candidate{VPN: 8},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if b4.Entries[0].Action != Migrate || b4.Entries[0].Reason != "grit_reactive_migrate" {
		t.Fatalf("expected evicted page VPN 8 to migrate on 4th fault via paTable writeback, got %+v", b4.Entries[0])
	}
}

func TestPPC_GRITReadOnlyMultiReaderSharedRemoteMapNoFakeDuplicate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2, 3}
	cfg.Policy = "grit"
	cfg.GRIT = DefaultGRITConfig()
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cfg.GPUs {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "rocap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	pk := PageKey{PID: 1, VPN: 64}
	_ = coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "ro-own", Sequence: 2}, Evidence: "test"})
	coord.RecordGRITAccess(pk, 1, false, 10)
	seq := uint64(3)
	for f := 1; f <= 4; f++ {
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ro-" + string(rune('0'+f)), VPN: 64},
			Initiating: &mmp.Candidate{VPN: 64},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if f == 1 {
			if b.Entries[0].Action != MapRemotePTEOnly || b.Entries[0].Reason != "grit_below_fault_threshold" {
				t.Fatalf("fault 1 expected below-threshold remote map, got %+v", b.Entries[0])
			}
			if _, err := coord.Resolve(Outcome{
				DecisionID: b.Entries[0].ID, Page: pk,
				Cause:  mmp.Cause{ID: "rores-1", Sequence: seq, TimeS: float64(seq) * 1e-6},
				Status: "success", From: 1, To: 1, Evidence: "test",
			}); err != nil {
				t.Fatal(err)
			}
			seq++
		}
		if f == 4 {
			if b.Entries[0].Action == Migrate || b.Entries[0].Reason == "grit_ro_duplicate_copy" {
				t.Fatalf("RO multi-reader must never emit destructive Migrate/grit_ro_duplicate_copy, got %+v", b.Entries[0])
			}
		}
	}
	// Fresh reader GPU 3 hits fault 1 with neighbor hint gritSchemeRemoteMap -> non-destructive shared MapRemotePTEOnly.
	b3, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 3, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ro-gpu3-1", VPN: 64},
		Initiating: &mmp.Candidate{VPN: 64},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if b3.Entries[0].Action != MapRemotePTEOnly || b3.Entries[0].Reason != "grit_ro_shared_remote_map" {
		t.Fatalf("expected non-destructive shared remote map for RO multi-reader, got %+v", b3.Entries[0])
	}
	if st := coord.SnapshotStats(); st.GRITDuplicateDecisions != 0 || st.GRITReactiveMigrations != 0 {
		t.Fatalf("expected 0 duplicate/reactive migrations on RO shared page, got %+v", st)
	}
}

func TestPPC_GRITWrittenAccessCounterGate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Policy = "grit"
	cfg.GRIT = DefaultGRITConfig()
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cfg.GPUs {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "wcap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	pk := PageKey{PID: 1, VPN: 80}
	_ = coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "w-own", Sequence: 2}, Evidence: "test"})
	coord.RecordGRITAccess(pk, 2, true, 100) // below AccessCounterThreshold=256
	seq := uint64(3)
	for f := 1; f <= 4; f++ {
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "w-" + string(rune('0'+f)), VPN: 80},
			Initiating: &mmp.Candidate{VPN: 80},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if b.Entries[0].Action == Migrate {
			t.Fatalf("written page below AccessCounterThreshold=256 must not migrate, got %+v", b.Entries[0])
		}
		if f == 1 {
			if _, err := coord.Resolve(Outcome{
				DecisionID: b.Entries[0].ID, Page: pk,
				Cause:  mmp.Cause{ID: "wres-1", Sequence: seq, TimeS: float64(seq) * 1e-6},
				Status: "success", From: 1, To: 1, Evidence: "test",
			}); err != nil {
				t.Fatal(err)
			}
			seq++
		}
	}
	// Once single dominant writer reaches 256 writes, migration unlocks.
	coord.RecordGRITAccess(pk, 2, true, 156)
	bMig, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "w-unlock", VPN: 80},
		Initiating: &mmp.Candidate{VPN: 80},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if bMig.Entries[0].Action != Migrate || bMig.Entries[0].Reason != "grit_reactive_migrate" {
		t.Fatalf("expected dominant writer at count 256 to migrate, got %+v", bMig.Entries[0])
	}
}

func TestPPC_GRITNeighboringAware8PagePropagation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Policy = "grit"
	cfg.GRIT = DefaultGRITConfig()
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cfg.GPUs {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "ncap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	// Group [16, 24): VPN 16 triggers migration on fault 4; neighbor VPN 17 inherits gritSchemeMigrate;
	// next group page VPN 24 MUST NOT inherit the hint.
	for _, vpn := range []uint64{16, 17, 24} {
		_ = coord.RecordOwner(Ownership{Page: PageKey{PID: 1, VPN: vpn}, Owner: intptr(1), Cause: mmp.Cause{ID: "nown-" + string(rune(vpn)), Sequence: 2}, Evidence: "test"})
	}
	// Pre-touch VPN 17 (in paCache) so we verify live propagation to existing entry as well.
	seq := uint64(3)
	b17Init, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "n17-init", VPN: 17},
		Initiating: &mmp.Candidate{VPN: 17},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	seq++
	if _, err := coord.Resolve(Outcome{
		DecisionID: b17Init.Entries[0].ID, Page: PageKey{PID: 1, VPN: 17},
		Cause:  mmp.Cause{ID: "n17-res", Sequence: seq, TimeS: float64(seq) * 1e-6},
		Status: "success", From: 1, To: 1, Evidence: "test",
	}); err != nil {
		t.Fatal(err)
	}
	seq++
	// Drive VPN 16 through 4 faults to transition scheme to Migrate.
	for f := 1; f <= 4; f++ {
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "n16-" + string(rune('0'+f)), VPN: 16},
			Initiating: &mmp.Candidate{VPN: 16},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if f == 1 {
			if _, err := coord.Resolve(Outcome{
				DecisionID: b.Entries[0].ID, Page: PageKey{PID: 1, VPN: 16},
				Cause:  mmp.Cause{ID: "n16-res", Sequence: seq, TimeS: float64(seq) * 1e-6},
				Status: "success", From: 1, To: 1, Evidence: "test",
			}); err != nil {
				t.Fatal(err)
			}
			seq++
		}
		if f == 4 && b.Entries[0].Action != Migrate {
			t.Fatalf("expected VPN 16 to migrate on fault 4, got %+v", b.Entries[0])
		}
	}
	// Neighbor VPN 17 (2nd fault, <4) MUST migrate immediately via inherited neighbor hint!
	b17Next, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "n17-next", VPN: 17},
		Initiating: &mmp.Candidate{VPN: 17},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	seq++
	if b17Next.Entries[0].Action != Migrate || b17Next.Entries[0].Reason != "grit_neighbor_migrate" {
		t.Fatalf("expected neighbor VPN 17 to inherit Migrate hint, got %+v", b17Next.Entries[0])
	}
	// Page VPN 24 (outside 8-page group [16,24)) MUST stay below fault threshold!
	b24, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "n24-1", VPN: 24},
		Initiating: &mmp.Candidate{VPN: 24},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if b24.Entries[0].Action != MapRemotePTEOnly || b24.Entries[0].Reason != "grit_below_fault_threshold" {
		t.Fatalf("expected VPN 24 (next 8-page group) not to inherit hint, got %+v", b24.Entries[0])
	}
}

func TestPPC_AwaitHintUses64KiBFragmentVPNShift4(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cfg.GPUs {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "fcap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	// Trigger VPN 16 (fragment 16>>4 = 1, 2MiB PDE 16>>9 = 0).
	// Candidate VPN 17 (same 64 KiB fragment 17>>4 = 1) -> MUST set AwaitingHint = true.
	// Candidate VPN 32 (different 64 KiB fragment 32>>4 = 2, SAME 2MiB PDE 32>>9 = 0!) -> MUST NOT set AwaitingHint!
	for _, vpn := range []uint64{16, 17, 32} {
		pk := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "fown-" + string(rune(vpn)), Sequence: 2}, Evidence: "test"})
		coord.pages[pk].Demands[1] = Estimate{Value: u64ptr(2), Evidence: "test"}
	}
	batch, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 3, TimeS: 1e-6, RequestID: "frag-test", VPN: 16},
		Initiating: &mmp.Candidate{VPN: 16, EstimatedAccesses: u64ptr(8)}, // delta=6 -> unprofitable base, profitable HintHigh
		Candidates: []mmp.Candidate{
			{VPN: 17, EstimatedAccesses: u64ptr(8)},
			{VPN: 32, EstimatedAccesses: u64ptr(8)},
		},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(batch.Entries))
	}
	s17, _ := coord.Snapshot(PageKey{PID: 1, VPN: 17})
	s32, _ := coord.Snapshot(PageKey{PID: 1, VPN: 32})
	if !s17.AwaitingHint {
		t.Fatalf("expected same 64 KiB fragment candidate VPN 17 to set AwaitingHint=true")
	}
	if s32.AwaitingHint {
		t.Fatalf("expected different 64 KiB fragment candidate VPN 32 (same 2 MiB PDE) to leave AwaitingHint=false")
	}
}

func TestPPC_CoupledCongestionGateBlocksLightBurstsAndUnlocksSustained(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts() // remote=370ns, mig=4648ns -> needs delta >= 13 uncompressed, >= 4 under HintHigh
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.Compressibility.CongestionGateEnabled = true
	cfg.Compressibility.CongestionMinPages = 4
	cfg.Compressibility.CongestionWindowS = 100e-6

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		if err := coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	// Setup 5 pages owned by GPU 1 with owner demand = 2, all marked HintHigh (11).
	seq := uint64(2)
	for vpn := uint64(10); vpn < 15; vpn++ {
		p := PageKey{PID: 1, VPN: vpn}
		if err := coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "own-" + string(rune('a'+vpn-10)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
		seq++
		if _, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "own-d-" + string(rune('a'+vpn-10)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(2)},
		}, "synthetic_ppc_fixture"); err != nil {
			t.Fatal(err)
		}
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
	}

	// Light burst: first 3 distinct remote pages (delta = 6 -> benefit = 2220 ns < 4648 ns) MUST stay gated!
	for i := 0; i < 3; i++ {
		vpn := uint64(10 + i)
		batch, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "light-" + string(rune('0'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(8)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if len(batch.Entries) != 1 || batch.Entries[0].Action != MapRemotePTEOnly {
			t.Fatalf("light burst page %d should be gated (MapRemotePTEOnly), got %+v", i, batch.Entries)
		}
	}

	// 4th distinct remote page within 100 us opens the 89-FF Congestion Gate -> HintHigh unlocks migration!
	batch4, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "burst-4", VPN: 13},
		Initiating: &mmp.Candidate{VPN: 13, EstimatedAccesses: u64ptr(8)},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch4.Entries) != 1 || batch4.Entries[0].Action != Migrate || batch4.Entries[0].Reason != "compressibility_hint_unlocked" {
		t.Fatalf("expected 4th distinct page to open congestion gate and unlock migration, got %+v", batch4.Entries)
	}
	if st := coord.SnapshotStats(); st.PTECostGateBypassed != 3 {
		t.Fatalf("expected 3 PTECostGateBypassed, got %d", st.PTECostGateBypassed)
	}
}

func TestPPC_CoupledCongestionGateOpensOnBandwidthStarvedStream(t *testing.T) {
	// Simulates 4 GB/s Cross-RC arrival spacing (~50 us/page): a narrow 100 us window
	// would starve at 2 pages, whereas the 1 ms window with minPages=8 cleanly keeps
	// <=7-page light bursts gated OFF and unlocks sustained 8+-page streams.
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.Compressibility.CongestionGateEnabled = true
	// Rely on defaults: CongestionMinPages=8, CongestionWindowS=1e-3 (1 ms).

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "bwcap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	seq := uint64(2)
	for vpn := uint64(50); vpn < 59; vpn++ {
		p := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "bwown-" + string(rune('a'+vpn-50)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		_, _ = coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "bwo-" + string(rune('a'+vpn-50)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(2)},
		}, "synthetic_ppc_fixture")
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
	}
	for i := 0; i < 7; i++ {
		vpn := uint64(50 + i)
		ts := 100e-6 + float64(i)*50e-6 // 50 us spacing (2 pages per 100 us!)
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: ts, RequestID: "bwl-" + string(rune('0'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(8)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if b.Entries[0].Action != MapRemotePTEOnly {
			t.Fatalf("page %d (<8) should stay gated, got %+v", i, b.Entries[0])
		}
	}
	b8, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: 100e-6 + 7*50e-6, RequestID: "bwl-7", VPN: 57},
		Initiating: &mmp.Candidate{VPN: 57, EstimatedAccesses: u64ptr(8)},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if b8.Entries[0].Action != Migrate || b8.Entries[0].Reason != "compressibility_hint_unlocked" {
		t.Fatalf("8th distinct page across 350 us should unlock migration, got %+v", b8.Entries[0])
	}
}

func TestPPC_CompressedHBMPoolAndElasticReclamation(t *testing.T) {
	// Scenario A: 16 compressible pages (1024 B compressed = 2 extents each) on 8 physical frames (64 extents).
	// Budget = 64 extents: 16*2 = 32 data + 1 meta + 16 staging = 49 <= 64 extents -> ALL 16 fit!
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.CompressedPool = DefaultCompressedPoolConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var compactedCount int
	coord.SetVictimCompactionHook(func(gpu int, page PageKey, compBytes int) {
		compactedCount++
	})
	if err := coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-1", Sequence: 1}, Evidence: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(8), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-2", Sequence: 1}, Evidence: "test"}); err != nil {
		t.Fatal(err)
	}

	seq := uint64(2)
	migrated := 0
	for vpn := uint64(100); vpn < 116; vpn++ {
		p := PageKey{PID: 1, VPN: vpn}
		if err := coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "own-" + string(rune(vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
		seq++
		if _, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "o-" + string(rune(vpn)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(1)},
		}, "synthetic_ppc_fixture"); err != nil {
			t.Fatal(err)
		}
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
		batch, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "r-" + string(rune(vpn)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(32)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if len(batch.Entries) != 1 || batch.Entries[0].Action != Migrate {
			t.Fatalf("expected compressed pool to admit page %d, got %+v", vpn, batch.Entries)
		}
		if _, err := coord.Resolve(Outcome{
			DecisionID:      batch.Entries[0].ID,
			Page:            p,
			Cause:           mmp.Cause{ID: "res-" + string(rune(vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:          "success",
			From:            1,
			To:              2,
			Evidence:        "test",
			SourceReleased:  true,
			CompressedBytes: 900, // 900 + 16 = 916 -> 2 extents (1 KiB)
		}); err != nil {
			t.Fatal(err)
		}
		seq++
		migrated++
	}
	if migrated != 16 {
		t.Fatalf("expected all 16 compressible pages admitted into 8-frame physical HBM budget, got %d", migrated)
	}
	snap, ok := coord.PoolSnapshot(2)
	if !ok {
		t.Fatalf("missing pool snapshot for GPU 2")
	}
	if snap.PeakTotalExtents > snap.BudgetExtents {
		t.Fatalf("Equal-Total-VRAM violated: peak=%d > budget=%d extents", snap.PeakTotalExtents, snap.BudgetExtents)
	}
	if compactedCount == 0 || snap.CompressedPages == 0 {
		t.Fatalf("expected victim compaction into compressed HBM pool, got compacted=%d snap=%+v", compactedCount, snap)
	}

	// Scenario B: Elastic Reclamation on 100% incompressible pages (12 pages on 8 physical frames).
	// MUST admit exactly 8 full uncompressed frames with 0 metadata extents, 0 staging frames, 0 wasted pool!
	coordIncomp, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = coordIncomp.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "ic-1", Sequence: 1}, Evidence: "test"})
	_ = coordIncomp.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(8), CanMap: boolptr(true), Cause: mmp.Cause{ID: "ic-2", Sequence: 1}, Evidence: "test"})
	seq = 2
	incompMigrated := 0
	for vpn := uint64(200); vpn < 212; vpn++ {
		p := PageKey{PID: 1, VPN: vpn}
		_ = coordIncomp.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "io-" + string(rune(vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		_, _ = coordIncomp.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "io-d-" + string(rune(vpn)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(1)},
		}, "synthetic_ppc_fixture")
		seq++
		// High enough demand to exceed 2x incompressible migration cost so we test pure HBM capacity wall
		coordIncomp.RecordCompressibilityHint(p, HintIncompressible)
		batch, err := coordIncomp.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ir-" + string(rune(vpn)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(64)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if batch.Entries[0].Action == Migrate {
			if _, err := coordIncomp.Resolve(Outcome{
				DecisionID:      batch.Entries[0].ID,
				Page:            p,
				Cause:           mmp.Cause{ID: "ires-" + string(rune(vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6},
				Status:          "success",
				From:            1,
				To:              2,
				Evidence:        "test",
				SourceReleased:  true,
				CompressedBytes: 4096,
			}); err != nil {
				t.Fatal(err)
			}
			seq++
			incompMigrated++
		}
	}
	if incompMigrated != 8 {
		t.Fatalf("Elastic Reclamation must admit all 8 full uncompressed frames with 0 wasted pool, got %d", incompMigrated)
	}
	incompSnap, _ := coordIncomp.PoolSnapshot(2)
	if incompSnap.UsedMetaExtents != 0 || incompSnap.UsedStagingExtents != 0 || incompSnap.CompressedPages != 0 {
		t.Fatalf("Elastic Reclamation must waste 0 pool extents on incompressible workload, got %+v", incompSnap)
	}
}

func TestPPC_CompressedPoolMixedFragmentNoOverrun(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.CompressedPool = DefaultCompressedPoolConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "m-1", Sequence: 1}, Evidence: "test"})
	_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(8), CanMap: boolptr(true), Cause: mmp.Cause{ID: "m-2", Sequence: 1}, Evidence: "test"})

	// Simulate 16 pages in a single 64 KiB fragment (VPN 16..31) where half are
	// compressible (2 extents) and half are incompressible (8 extents).
	// RecordFragmentExtents MUST latch the conservative max (8), and canAdmit
	// MUST NEVER shrink pending reservations below pr.ReservedExt.
	seq := uint64(2)
	pending := []struct {
		id  string
		pk  PageKey
		cmp int
	}{}
	for i := 0; i < 16; i++ {
		vpn := uint64(16 + i)
		p := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "mo-" + string(rune('a'+i)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		_, _ = coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "mod-" + string(rune('a'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(1)},
		}, "synthetic_ppc_fixture")
		seq++
		// Alternate fragment probe: 2 then 8 -> max latch MUST hold 8!
		if i == 0 {
			coord.RecordFragmentExtents(p, 2)
		} else if i == 1 {
			coord.RecordFragmentExtents(p, 8)
		} else if i == 2 {
			coord.RecordFragmentExtents(p, 2) // must NOT overwrite max latch of 8
		}
		batch, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "mr-" + string(rune('a'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(64)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if batch.Entries[0].Action == Migrate {
			compBytes := 4096
			if i%2 == 0 {
				compBytes = 512
			}
			pending = append(pending, struct {
				id  string
				pk  PageKey
				cmp int
			}{batch.Entries[0].ID, p, compBytes})
		}
	}
	for _, it := range pending {
		_, err := coord.Resolve(Outcome{
			DecisionID:      it.id,
			Page:            it.pk,
			Cause:           mmp.Cause{ID: "mres-" + it.id, Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:          "success",
			From:            1,
			To:              2,
			Evidence:        "test",
			SourceReleased:  true,
			CompressedBytes: it.cmp,
		})
		if err != nil {
			t.Fatal(err)
		}
		seq++
	}
	snap, _ := coord.PoolSnapshot(2)
	if snap.PeakTotalExtents > snap.BudgetExtents {
		t.Fatalf("Equal-Total-VRAM violated on mixed fragment: peak=%d > budget=%d extents", snap.PeakTotalExtents, snap.BudgetExtents)
	}
}

func TestPPC_CompressedPoolConcurrentMixedFragmentBeforeIncompProbe(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.CompressedPool = DefaultCompressedPoolConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cm-1", Sequence: 1}, Evidence: "test"})
	_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(8), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cm-2", Sequence: 1}, Evidence: "test"})

	// Probe ONLY a compressible page first (HintHigh, fragExt=2), then admit
	// 16 concurrent pages in the SAME 64 KiB fragment BEFORE any incompressible
	// probe completes. Half turn out incompressible (4096 B) at Resolve time.
	// Worst-case full-frame reservations must prevent any budget overflow.
	seq := uint64(2)
	type pend struct {
		id  string
		pk  PageKey
		cmp int
	}
	var pending []pend
	for i := 0; i < 16; i++ {
		vpn := uint64(32 + i)
		p := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "cmo-" + string(rune('a'+i)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		_, _ = coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "cmod-" + string(rune('a'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(1)},
		}, "synthetic_ppc_fixture")
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
		coord.RecordFragmentExtents(p, 2)
		batch, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "cmr-" + string(rune('a'+i)), VPN: vpn},
			Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: u64ptr(64)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if batch.Entries[0].Action == Migrate {
			compBytes := 4096
			if i%2 == 0 {
				compBytes = 512
			}
			pending = append(pending, pend{batch.Entries[0].ID, p, compBytes})
		}
	}
	for _, it := range pending {
		_, err := coord.Resolve(Outcome{
			DecisionID:      it.id,
			Page:            it.pk,
			Cause:           mmp.Cause{ID: "cmres-" + it.id, Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:          "success",
			From:            1,
			To:              2,
			Evidence:        "test",
			SourceReleased:  true,
			CompressedBytes: it.cmp,
		})
		if err != nil {
			t.Fatal(err)
		}
		seq++
	}
	snap, _ := coord.PoolSnapshot(2)
	if snap.PeakTotalExtents > snap.BudgetExtents {
		t.Fatalf("Equal-Total-VRAM violated under concurrent mixed-fragment admissions: peak=%d > budget=%d extents", snap.PeakTotalExtents, snap.BudgetExtents)
	}
}
