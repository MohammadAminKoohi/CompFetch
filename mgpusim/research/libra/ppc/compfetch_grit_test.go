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
	// Simulates 4 GB/s Cross-RC arrival spacing (~50 us/page): explicitly configures
	// a 1 ms window with minPages=8 so <=7-page light bursts stay gated OFF and
	// sustained 8+-page streams unlock.
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.Compressibility.CongestionGateEnabled = true
	cfg.Compressibility.CongestionMinPages = 8
	cfg.Compressibility.CongestionWindowS = 1e-3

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

func TestPPC_UnifiedCongestionGateDefault100us4Pages(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = CompressibilityConfig{
		Enabled:               true,
		CongestionGateEnabled: true,
	}
	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if coord.cfg.Compressibility.CongestionMinPages != 4 {
		t.Fatalf("expected unified default CongestionMinPages=4, got %d", coord.cfg.Compressibility.CongestionMinPages)
	}
	if coord.cfg.Compressibility.CongestionWindowS != 100e-6 {
		t.Fatalf("expected unified default CongestionWindowS=100us, got %g", coord.cfg.Compressibility.CongestionWindowS)
	}
}

func TestPPC_NoDupFEqualsUPlusPAndMinActiveWindow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.CompressedPool = DefaultCompressedPoolConfig()
	if cfg.CompressedPool.StagingFrames != 1 || cfg.CompressedPool.MinActiveFrames != 16 || !cfg.CompressedPool.NoDup {
		t.Fatalf("unexpected NoDup pool defaults: %+v", cfg.CompressedPool)
	}

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(200), CanMap: boolptr(true), Cause: mmp.Cause{ID: "nd-1", Sequence: 1}, Evidence: "test"})
	_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(64), CanMap: boolptr(true), Cause: mmp.Cause{ID: "nd-2", Sequence: 1}, Evidence: "test"})

	seq := uint64(2)
	pinnedPage := PageKey{PID: 1, VPN: 1000}
	admitted := 0
	for i := 0; i < 96; i++ {
		p := PageKey{PID: 1, VPN: uint64(1000 + i)}
		_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "ndo-" + string(rune(i+1)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ndr-" + string(rune(i+1)), VPN: p.VPN},
			Initiating: &mmp.Candidate{VPN: p.VPN, EstimatedAccesses: u64ptr(64)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if b.Entries[0].Action != Migrate {
			continue
		}
		if _, err := coord.Resolve(Outcome{
			DecisionID:      b.Entries[0].ID,
			Page:            p,
			Cause:           mmp.Cause{ID: "ndres-" + b.Entries[0].ID, Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:          "success",
			From:            1,
			To:              2,
			Evidence:        "test",
			SourceReleased:  true,
			CompressedBytes: 1900, // 1900+16 -> 4 extents (0.5 frame)
		}); err != nil {
			t.Fatal(err)
		}
		seq++
		admitted++
		if i == 0 {
			coord.SetPagePinned(2, pinnedPage, true)
		}
	}
	if admitted <= 64 {
		t.Fatalf("expected strict NoDup pool to hold >64 compressible pages in 64 frames, got %d", admitted)
	}
	snap, ok := coord.PoolSnapshot(2)
	if !ok {
		t.Fatal("missing pool snapshot")
	}
	if !snap.NoDup || snap.SwapFrames != 1 {
		t.Fatalf("expected NoDup=true and SwapFrames=1, got %+v", snap)
	}
	if snap.ActiveFrames < 16 {
		t.Fatalf("expected U >= MinActiveFrames (16), got %d", snap.ActiveFrames)
	}
	if snap.PeakCombinedFrames > snap.BudgetFrames {
		t.Fatalf("F = U + P violated: peakCombined=%d > budget=%d", snap.PeakCombinedFrames, snap.BudgetFrames)
	}
	if snap.PeakTotalExtents > snap.BudgetExtents {
		t.Fatalf("extent budget violated: peak=%d > budget=%d", snap.PeakTotalExtents, snap.BudgetExtents)
	}
	if coord.IsPoolResident(2, pinnedPage) {
		t.Fatalf("pinned active-wave page must NEVER be compacted into P")
	}
	// Verify strict NoDup: active + compressed == admitted (no clean-victim double-storage).
	if snap.UncompressedPages+snap.CompressedPages != uint64(admitted) {
		t.Fatalf("NoDup violated: active(%d) + comp(%d) != admitted(%d)", snap.UncompressedPages, snap.CompressedPages, admitted)
	}
}

func TestPPC_MMPStrideAsyncLocalUnpackSpeculativeCap(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts()
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.CompressedPool = DefaultCompressedPoolConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(200), CanMap: boolptr(true), Cause: mmp.Cause{ID: "sp-1", Sequence: 1}, Evidence: "test"})
	_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(24), CanMap: boolptr(true), Cause: mmp.Cause{ID: "sp-2", Sequence: 1}, Evidence: "test"})

	seq := uint64(2)
	for i := 0; i < 32; i++ {
		p := PageKey{PID: 1, VPN: uint64(2000 + i)}
		_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(1), Cause: mmp.Cause{ID: "spo-" + string(rune(i+1)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		coord.RecordCompressibilityHint(p, HintHigh)
		b, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "spr-" + string(rune(i+1)), VPN: p.VPN},
			Initiating: &mmp.Candidate{VPN: p.VPN, EstimatedAccesses: u64ptr(64)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if b.Entries[0].Action == Migrate {
			_, err = coord.Resolve(Outcome{
				DecisionID:      b.Entries[0].ID,
				Page:            p,
				Cause:           mmp.Cause{ID: "spres-" + b.Entries[0].ID, Sequence: seq, TimeS: float64(seq) * 1e-6},
				Status:          "success",
				From:            1,
				To:              2,
				Evidence:        "test",
				SourceReleased:  true,
				CompressedBytes: 900,
			})
			if err != nil {
				t.Fatal(err)
			}
			seq++
		}
	}
	poolPages := coord.CompressedPoolPages(2)
	if len(poolPages) < 4 {
		t.Fatalf("expected >=4 PoolResident pages for unpack test, got %d", len(poolPages))
	}

	// Submit MMP prediction with anchor (already active) + 3 speculative PoolResident candidates.
	// Only 2 speculative PromoteLocalPool ops may be in-flight simultaneously!
	anchor := PageKey{PID: 1, VPN: 2031}
	cands := []mmp.Candidate{
		{VPN: poolPages[0].Page.VPN},
		{VPN: poolPages[1].Page.VPN},
		{VPN: poolPages[2].Page.VPN},
	}
	bSpec, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "spec-unpack", VPN: anchor.VPN},
		Initiating: &mmp.Candidate{VPN: anchor.VPN},
		Candidates: cands,
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	seq++
	if bSpec.Entries[1].Action != PromoteLocalPool || bSpec.Entries[1].PromoteKind != PromoteSpeculative {
		t.Fatalf("expected spec candidate 0 to emit PromoteLocalPool(Speculative), got %+v", bSpec.Entries[1])
	}
	if bSpec.Entries[2].Action != PromoteLocalPool || bSpec.Entries[2].PromoteKind != PromoteSpeculative {
		t.Fatalf("expected spec candidate 1 to emit PromoteLocalPool(Speculative), got %+v", bSpec.Entries[2])
	}
	if bSpec.Entries[3].Action != NoOp || bSpec.Entries[3].Reason != "pool_speculative_cap_reached" {
		t.Fatalf("expected spec candidate 2 to hit <=2 cap, got %+v", bSpec.Entries[3])
	}
	if got := coord.SpeculativePromoteInFlight(2); got != 2 {
		t.Fatalf("expected 2 speculative promotes in-flight, got %d", got)
	}

	// Demand miss on poolPages[3] MUST proceed even while 2 speculative unpacks are in-flight.
	bDem, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "dem-unpack", VPN: poolPages[3].Page.VPN},
		Initiating: &mmp.Candidate{VPN: poolPages[3].Page.VPN},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	seq++
	if bDem.Entries[0].Action != PromoteLocalPool || bDem.Entries[0].PromoteKind != PromoteDemand {
		t.Fatalf("expected demand miss on PoolResident page to emit PromoteLocalPool(Demand), got %+v", bDem.Entries[0])
	}

	// Resolve all 3 promotions cleanly.
	for _, d := range []Decision{bSpec.Entries[1], bSpec.Entries[2], bDem.Entries[0]} {
		if _, err := coord.Resolve(Outcome{
			DecisionID: d.ID,
			Page:       d.Request.Page,
			Cause:      mmp.Cause{ID: "upres-" + d.ID, Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:     "success",
			From:       2,
			To:         2,
			Evidence:   "local_sdma_unpack",
		}); err != nil {
			t.Fatal(err)
		}
		seq++
		if coord.IsPoolResident(2, d.Request.Page) {
			t.Fatalf("promoted page %v must no longer be PoolResident", d.Request.Page)
		}
	}
	snap, _ := coord.PoolSnapshot(2)
	if snap.PromotionsSpeculative != 2 || snap.PromotionsDemand != 1 || snap.SpeculativeCapped != 1 || snap.SpeculativeInFlight != 0 {
		t.Fatalf("unexpected promote stats: %+v", snap)
	}
	if snap.PeakCombinedFrames > snap.BudgetFrames {
		t.Fatalf("F = U + P violated after promote/demote: %+v", snap)
	}
}

func TestPPC_FairBaselineEvictionT2AndGRIT(t *testing.T) {
	t.Run("T2_CostAwareEviction", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.GPUs = []int{1, 2}
		cfg.Costs = Tier1DiagnosticCosts() // C_rem=370, C_mig=4648
		cfg.Eviction = DefaultEvictionConfig()
		coord, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "e1", Sequence: 1}, Evidence: "test"})
		_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(0), CanMap: boolptr(true), Cause: mmp.Cause{ID: "e2", Sequence: 1}, Evidence: "test"})

		seq := uint64(2)
		// Fill GPU 2 with hot page (VPN 10, N=20) and cold page (VPN 11, N=2).
		for _, it := range []struct {
			vpn uint64
			dem uint64
		}{{10, 20}, {11, 2}} {
			p := PageKey{PID: 1, VPN: it.vpn}
			_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(2), Cause: mmp.Cause{ID: "eo-" + string(rune(it.vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
			seq++
			_, _ = coord.SubmitPrediction(mmp.Prediction{
				Kind:       mmp.Synthetic,
				Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "ed-" + string(rune(it.vpn)), VPN: it.vpn},
				Initiating: &mmp.Candidate{VPN: it.vpn, EstimatedAccesses: u64ptr(it.dem)},
			}, "synthetic_ppc_fixture")
			seq++
		}
		if err := coord.Maintenance(1, mmp.Cause{ID: "em1", Sequence: seq, TimeS: float64(seq) * 1e-6}); err != nil {
			t.Fatal(err)
		}
		seq++
		// Re-populate demands after Maintenance decay (hot=20, cold=2).
		coord.pages[PageKey{PID: 1, VPN: 10}].Demands[2] = Estimate{Value: u64ptr(20), Evidence: "test"}
		coord.pages[PageKey{PID: 1, VPN: 11}].Demands[2] = Estimate{Value: u64ptr(2), Evidence: "test"}

		// Incoming low-benefit page (N=10): (10-2)*370=2960 <= 4648+4648 -> MUST NOT evict!
		pLow := PageKey{PID: 1, VPN: 12}
		_ = coord.RecordOwner(Ownership{Page: pLow, Owner: intptr(1), Cause: mmp.Cause{ID: "eo-12", Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		bLow, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "el-12", VPN: 12},
			Initiating: &mmp.Candidate{VPN: 12, EstimatedAccesses: u64ptr(10)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if bLow.Entries[0].Action != MapRemotePTEOnly {
			t.Fatalf("expected low-benefit page not to evict, got %+v", bLow.Entries[0])
		}

		// Incoming high-benefit page (N=30): (30-2)*370=10360 > 4648+4648 -> EVICTS cold VPN 11!
		pHi := PageKey{PID: 1, VPN: 13}
		_ = coord.RecordOwner(Ownership{Page: pHi, Owner: intptr(1), Cause: mmp.Cause{ID: "eo-13", Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		bHi, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "eh-13", VPN: 13},
			Initiating: &mmp.Candidate{VPN: 13, EstimatedAccesses: u64ptr(30)},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		seq++
		if bHi.Entries[0].Action != Migrate || bHi.Entries[0].EvictVictim == nil || bHi.Entries[0].EvictVictim.VPN != 11 {
			t.Fatalf("expected high-benefit page to evict cold VPN 11, got %+v", bHi.Entries[0])
		}
		if _, err := coord.Resolve(Outcome{
			DecisionID:     bHi.Entries[0].ID,
			Page:           pHi,
			Cause:          mmp.Cause{ID: "eres-13", Sequence: seq, TimeS: float64(seq) * 1e-6},
			Status:         "success",
			From:           1,
			To:             2,
			Evidence:       "test",
			SourceReleased: true,
		}); err != nil {
			t.Fatal(err)
		}
		if *coord.pages[PageKey{PID: 1, VPN: 10}].Owner != 2 {
			t.Fatalf("hot VPN 10 should remain on GPU 2")
		}
		if *coord.pages[PageKey{PID: 1, VPN: 11}].Owner == 2 {
			t.Fatalf("evicted VPN 11 should no longer be owned by GPU 2")
		}
		cap2, _, _ := coord.CapacitySnapshot(2)
		if *cap2.FreePages != 0 {
			t.Fatalf("swap eviction must preserve FreePages=0, got %d", *cap2.FreePages)
		}
	})

	t.Run("GRIT_BimodalCLOCK_ScanResistanceAndPhaseShift", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.GPUs = []int{1, 2}
		cfg.Policy = "grit"
		cfg.GRIT = DefaultGRITConfig()
		cfg.Eviction = DefaultEvictionConfig()
		coord, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		_ = coord.SetCapacity(Capacity{GPU: 1, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "g1", Sequence: 1}, Evidence: "test"})
		_ = coord.SetCapacity(Capacity{GPU: 2, FreePages: u64ptr(0), CanMap: boolptr(true), Cause: mmp.Cause{ID: "g2", Sequence: 1}, Evidence: "test"})
		seq := uint64(2)
		// Place 2 hot pages on GPU 2 (VPN 40, 41).
		for _, vpn := range []uint64{40, 41} {
			p := PageKey{PID: 1, VPN: vpn}
			_ = coord.RecordOwner(Ownership{Page: p, Owner: intptr(2), Cause: mmp.Cause{ID: "go-" + string(rune(vpn)), Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
			seq++
			coord.TouchLocalPage(2, p)
		}
		// Advance epoch once to clear RecentMigration (keep HotBit & RecentUse via re-touch).
		_ = coord.Maintenance(1, mmp.Cause{ID: "gm1", Sequence: seq, TimeS: float64(seq) * 1e-6})
		seq++
		coord.TouchLocalPage(2, PageKey{PID: 1, VPN: 40})
		coord.TouchLocalPage(2, PageKey{PID: 1, VPN: 41})

		// New page (VPN 48, different 8-page group) reaches 4 faults while both resident pages are hot.
		// Bimodal-CLOCK MUST protect hot resident pages on first sweep (no Belady thrashing!).
		pScan := PageKey{PID: 1, VPN: 48}
		_ = coord.RecordOwner(Ownership{Page: pScan, Owner: intptr(1), Cause: mmp.Cause{ID: "go-48", Sequence: seq, TimeS: float64(seq) * 1e-6}, Evidence: "test"})
		seq++
		var last Decision
		for f := 0; f < 4; f++ {
			b, err := coord.SubmitPrediction(mmp.Prediction{
				Kind:       mmp.Synthetic,
				Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "gs-" + string(rune('0'+f)), VPN: 48},
				Initiating: &mmp.Candidate{VPN: 48},
			}, "synthetic_ppc_fixture")
			if err != nil {
				t.Fatal(err)
			}
			seq++
			last = b.Entries[0]
			if f == 0 && last.Action == MapRemotePTEOnly {
				_, _ = coord.Resolve(Outcome{DecisionID: last.ID, Page: pScan, Cause: mmp.Cause{ID: "gsr-0", Sequence: seq, TimeS: float64(seq) * 1e-6}, Status: "success", From: 1, To: 1, Evidence: "test"})
				seq++
			}
		}
		if last.Action == Migrate {
			t.Fatalf("Bimodal-CLOCK should protect hot working set on first scan sweep, got %+v", last)
		}
		if *coord.pages[PageKey{PID: 1, VPN: 40}].Owner != 2 || *coord.pages[PageKey{PID: 1, VPN: 41}].Owner != 2 {
			t.Fatalf("hot working set pages must remain owned by GPU 2")
		}

		// Phase shift: old pages go unreferenced across Maintenance(2) -> cold!
		_ = coord.Maintenance(2, mmp.Cause{ID: "gm2", Sequence: seq, TimeS: float64(seq) * 1e-6})
		seq++
		bEvict, err := coord.SubmitPrediction(mmp.Prediction{
			Kind:       mmp.Synthetic,
			Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: seq, TimeS: float64(seq) * 1e-6, RequestID: "gphase-evict", VPN: 48},
			Initiating: &mmp.Candidate{VPN: 48},
		}, "synthetic_ppc_fixture")
		if err != nil {
			t.Fatal(err)
		}
		if bEvict.Entries[0].Action != Migrate || bEvict.Entries[0].Reason != "grit_evict_migrate" || bEvict.Entries[0].EvictVictim == nil {
			t.Fatalf("expected phased shift to reclaim cold victim in GRIT Bimodal-CLOCK, got %+v", bEvict.Entries[0])
		}
	})
}

func TestPPC_WireBudgetedFragmentBatching(t *testing.T) {
	// 1) GRIT always B=1.
	gCfg := DefaultConfig()
	gCfg.Policy = "grit"
	gCfg.Batch = DefaultBatchConfig()
	gc, _ := New(gCfg)
	if b := gc.MaxBatchSizeForPage(PageKey{PID: 1, VPN: 16}); b != 1 {
		t.Fatalf("expected GRIT B=1, got %d", b)
	}

	// 2) Fair T2+Batch (UncompressedOnly): B<=4 at W_max=16 KiB.
	t2Cfg := DefaultConfig()
	t2Cfg.Batch = BatchConfig{Enabled: true, WireBudgetBytes: DefaultWireBudgetBytes, MaxBatchPages: 16, UncompressedOnly: true}
	t2c, _ := New(t2Cfg)
	if b := t2c.MaxBatchSizeForPage(PageKey{PID: 1, VPN: 16}); b != 4 {
		t.Fatalf("expected T2+Batch B=4, got %d", b)
	}

	// 3) T3 scaled by 2-bit fragment hint and measured extent count.
	t3Cfg := DefaultConfig()
	t3Cfg.Costs = Tier1DiagnosticCosts()
	t3Cfg.Compressibility = DefaultCompressibilityConfig()
	t3Cfg.Batch = DefaultBatchConfig()
	t3c, _ := New(t3Cfg)

	p := PageKey{PID: 1, VPN: 16}
	if b := t3c.MaxBatchSizeForPage(p); b != 4 {
		t.Fatalf("expected T3 HintUntested B=4, got %d", b)
	}
	t3c.RecordCompressibilityHint(p, HintModerate)
	if b := t3c.MaxBatchSizeForPage(p); b != 8 {
		t.Fatalf("expected T3 HintModerate B=8, got %d", b)
	}
	t3c.RecordCompressibilityHint(p, HintHigh)
	if b := t3c.MaxBatchSizeForPage(p); b != 16 {
		t.Fatalf("expected T3 HintHigh B=16, got %d", b)
	}
	// Measured 4 extents (2048 B/pg) narrows B from 16 -> 8 under W_max = 16,384 B.
	t3c.RecordFragmentExtents(p, 4)
	if b := t3c.MaxBatchSizeForPage(p); b != 8 {
		t.Fatalf("expected T3 measured 4-ext B=8, got %d", b)
	}

	// Verify FormFragmentBatches determinism & PageMask on 12 contiguous pages.
	var decs []Decision
	from := 1
	for i := 0; i < 12; i++ {
		decs = append(decs, Decision{
			ID:      "d-" + string(rune('a'+i)),
			Action:  Migrate,
			From:    &from,
			To:      2,
			Request: Request{Page: PageKey{PID: 1, VPN: uint64(16 + i)}},
		})
	}
	batches := t3c.FormFragmentBatches(decs)
	if len(batches) != 2 || batches[0].BatchSize != 8 || batches[1].BatchSize != 4 {
		t.Fatalf("expected [8, 4] batches for 12 pages at 2 KiB/pg, got %+v", batches)
	}
	if batches[0].PageMask != 0x00FF || batches[1].PageMask != 0x0F00 {
		t.Fatalf("unexpected PageMasks: %04x, %04x", batches[0].PageMask, batches[1].PageMask)
	}
	if batches[0].EstimatedBytes != 16384 || batches[1].EstimatedBytes != 8192 {
		t.Fatalf("unexpected EstimatedBytes: %d, %d", batches[0].EstimatedBytes, batches[1].EstimatedBytes)
	}
}

func TestPPC_UnitFixedLinkBWGateAndImmediateHintWake(t *testing.T) {
	// Verify unit-fixed C_rem(BW_eff) = 370 * (16 / BW_eff) ns/MMAT-count.
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2}
	cfg.Costs = Tier1DiagnosticCosts() // Remote=370 ns
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.Compressibility.LinkBWGateEnabled = true
	cfg.Compressibility.ConcurrencyPairs = 2
	cfg.Batch = DefaultBatchConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	base := *cfg.Costs
	p := PageKey{PID: 1, VPN: 16}
	coord.RecordCompressibilityHint(p, HintHigh)
	coord.RecordFragmentExtents(p, 2) // 1024 B/pg -> B=16

	wantRem := map[float64]uint64{4: 1480, 8: 740, 16: 370, 32: 185}
	for _, bw := range []float64{4, 8, 16, 32} {
		coord.SetObservedLinkBW(2, bw)
		eff, bypassed := coord.effectiveCostsForLinkAndHint(base, p, 2, HintHigh, true)
		if bypassed {
			t.Fatalf("expected congested HintHigh not bypassed at %g GB/s", bw)
		}
		if eff.Remote.Value != wantRem[bw] {
			t.Fatalf("BW=%g GB/s: expected C_rem=%d ns/count, got %d", bw, wantRem[bw], eff.Remote.Value)
		}
		if eff.Migration.Value >= base.Migration.Value {
			t.Fatalf("BW=%g GB/s: expected batched compressed C_mig < base(%d), got %d", bw, base.Migration.Value, eff.Migration.Value)
		}
	}

	// Verify static Eq. 2 is untouched when LinkBWGateEnabled == false.
	staticCfg := DefaultConfig()
	staticCfg.GPUs = []int{1, 2}
	staticCfg.Costs = Tier1DiagnosticCosts()
	staticCfg.Compressibility = DefaultCompressibilityConfig()
	staticCfg.Compressibility.LinkBWGateEnabled = false
	sc, _ := New(staticCfg)
	sc.SetObservedLinkBW(2, 4.0)
	sEff, _ := sc.effectiveCostsForLinkAndHint(base, p, 2, HintHigh, true)
	if sEff.Remote.Value != 370 || sEff.Migration.Value != 1162 {
		t.Fatalf("expected static Eq. 2 preserved when LinkBWGateEnabled=false, got %+v", sEff)
	}

	// Verify immediate wake of AwaitingHint siblings in same 64 KiB fragment (VPN >> 4).
	wakeCfg := DefaultConfig()
	wakeCfg.GPUs = []int{1, 2}
	wakeCfg.Costs = Tier1DiagnosticCosts()
	wakeCfg.Compressibility = DefaultCompressibilityConfig()
	wc, _ := New(wakeCfg)
	for _, g := range wakeCfg.GPUs {
		_ = wc.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(50), CanMap: boolptr(true), Cause: mmp.Cause{ID: "wc-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	var woken []PageKey
	wc.SetHintWakeHook(func(pk PageKey, hint uint8) {
		woken = append(woken, pk)
	})
	for _, vpn := range []uint64{16, 17, 32} {
		pk := PageKey{PID: 1, VPN: vpn}
		_ = wc.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "wo-" + string(rune(vpn)), Sequence: 2}, Evidence: "test"})
		wc.pages[pk].Demands[1] = Estimate{Value: u64ptr(2), Evidence: "test"}
	}
	b, err := wc.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 3, TimeS: 1e-6, RequestID: "wake-frag", VPN: 16},
		Initiating: &mmp.Candidate{VPN: 16, EstimatedAccesses: u64ptr(8)},
		Candidates: []mmp.Candidate{{VPN: 17, EstimatedAccesses: u64ptr(8)}, {VPN: 32, EstimatedAccesses: u64ptr(8)}},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	// Resolve the initial MapRemotePTEOnly proposals so siblings have Pending==nil.
	for i, d := range b.Entries {
		if d.Action == MapRemotePTEOnly {
			_, _ = wc.Resolve(Outcome{DecisionID: d.ID, Page: d.Request.Page, Cause: mmp.Cause{ID: "wres-" + string(rune('a'+i)), Sequence: uint64(4 + i), TimeS: float64(4+i) * 1e-6}, Status: "success", From: 1, To: 1, Evidence: "test"})
		}
	}
	sibs := wc.AwaitingHintSiblings(PageKey{PID: 1, VPN: 16})
	if len(sibs) != 2 || sibs[0].VPN != 16 || sibs[1].VPN != 17 {
		t.Fatalf("expected [16,17] awaiting hint in fragment 1, got %+v", sibs)
	}
	wc.RecordCompressibilityHint(PageKey{PID: 1, VPN: 16}, HintHigh)
	if len(woken) != 2 || woken[0].VPN != 16 || woken[1].VPN != 17 {
		t.Fatalf("expected immediate wake of [16,17] upon first fragment probe, got %+v", woken)
	}
	if wc.HasPending(PageKey{PID: 1, VPN: 17}) {
		t.Fatalf("expected sibling VPN 17 no longer parked after fragment hint resolution")
	}
}

func TestPPC_LinkBWGateNoPhantomBatchAmortization(t *testing.T) {
	// Reproduces W7_transpose_512_dist @ 16 GB/s (4-GPU, ConcurrencyPairs=2):
	// strided HintUntested pages (stride 2 within one 64 KiB fragment) with
	// diff=8 (benefit=2960 ns) MUST NOT be falsely unlocked by assuming B=4
	// and pairs=2 (old cMig=819 ns). Physical single-page B=1, pairs=1 cost
	// is 3000+500+250+4096/16 = 4006 ns.
	cfg := DefaultConfig()
	cfg.GPUs = []int{1, 2, 3, 4}
	cfg.Costs = Tier1DiagnosticCosts() // Remote=370 ns, Migration=4648 ns
	cfg.Compressibility = DefaultCompressibilityConfig()
	cfg.Compressibility.LinkBWGateEnabled = true
	cfg.Compressibility.CongestionGateEnabled = true
	cfg.Compressibility.ConcurrencyPairs = 2
	cfg.Batch = DefaultBatchConfig()

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cfg.GPUs {
		_ = coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(256), CanMap: boolptr(true), Cause: mmp.Cause{ID: "nb-cap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"})
	}
	coord.SetObservedLinkBW(4, 16.0)

	stridedVPNs := []uint64{313, 315, 317, 319} // same 64 KiB fragment (19), stride 2
	for i, vpn := range stridedVPNs {
		pk := PageKey{PID: 1, VPN: vpn}
		_ = coord.RecordOwner(Ownership{Page: pk, Owner: intptr(1), Cause: mmp.Cause{ID: "nb-own-" + string(rune('a'+i)), Sequence: 2, TimeS: 1e-6}, Evidence: "test"})
	}
	bStrided, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 4, CU: 0, PID: 1}, Sequence: 3, TimeS: 2e-6, RequestID: "w7-strided", VPN: 313},
		Initiating: &mmp.Candidate{VPN: 313, EstimatedAccesses: u64ptr(8)},
		Candidates: []mmp.Candidate{
			{VPN: 315, EstimatedAccesses: u64ptr(8)},
			{VPN: 317, EstimatedAccesses: u64ptr(8)},
			{VPN: 319, EstimatedAccesses: u64ptr(8)},
		},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range bStrided.Entries {
		if d.Action == Migrate {
			t.Fatalf("strided HintUntested diff=8 page VPN %d must not migrate under B=1 cost 4006 ns, got %+v", d.Request.Page.VPN, d)
		}
		if d.EffectiveMigrationCost != 4006 {
			t.Fatalf("expected HintUntested effective cost 4006 ns at 16 GB/s, got %d", d.EffectiveMigrationCost)
		}
	}

	// HintUntested with diff=12 (benefit=4440 ns > 4006 ns) MUST still migrate
	// immediately (preserves XRC4_BF16_KV @ 4G early admission before first BW sample).
	pHighDiff := PageKey{PID: 1, VPN: 70}
	_ = coord.RecordOwner(Ownership{Page: pHighDiff, Owner: intptr(1), Cause: mmp.Cause{ID: "nb-own-70", Sequence: 4, TimeS: 3e-6}, Evidence: "test"})
	bHighDiff, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 4, CU: 0, PID: 1}, Sequence: 5, TimeS: 4e-6, RequestID: "kv-diff12", VPN: 70},
		Initiating: &mmp.Candidate{VPN: 70, EstimatedAccesses: u64ptr(12)},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(bHighDiff.Entries) != 1 || bHighDiff.Entries[0].Action != Migrate {
		t.Fatalf("expected HintUntested diff=12 (4440 > 4006 ns) to migrate, got %+v", bHighDiff.Entries)
	}

	// HintHigh MUST only amortize (tCtrl+tRTT) over actual ready contiguous siblings,
	// never over unmaterialized maxBatch=16.
	pFrag := PageKey{PID: 1, VPN: 16}
	coord.RecordCompressibilityHint(pFrag, HintHigh)
	coord.RecordFragmentExtents(pFrag, 2) // 1024 B/pg -> maxB=16
	base := *cfg.Costs
	c1, _ := coord.effectiveCostsForLinkHintAndBatch(base, pFrag, 4, HintHigh, true, 1)
	c4, _ := coord.effectiveCostsForLinkHintAndBatch(base, pFrag, 4, HintHigh, true, 4)
	c16, _ := coord.effectiveCostsForLinkHintAndBatch(base, pFrag, 4, HintHigh, true, 16)
	// Expected at 16 GB/s, pairs=2, wireNS=1024/16=64, tLocal/2=125:
	//   effB=1  -> 3500/2  + 125 + 64 = 1939
	//   effB=4  -> 3500/8  + 125 + 64 = 627
	//   effB=16 -> 3500/32 + 125 + 64 = 298
	if c1.Migration.Value != 1939 || c4.Migration.Value != 627 || c16.Migration.Value != 298 {
		t.Fatalf("unexpected HintHigh readyBatch costs: B1=%d B4=%d B16=%d (want 1939, 627, 298)", c1.Migration.Value, c4.Migration.Value, c16.Migration.Value)
	}

	// Verify contiguousReadyRun handles duplicates, unsorted input, strides, and 64 KiB fragment boundaries.
	cands := []mmp.Candidate{{VPN: 17}, {VPN: 15}, {VPN: 16}, {VPN: 17}, {VPN: 18}, {VPN: 20}}
	if got := contiguousReadyRun(cands, PageKey{PID: 1, VPN: 16}); got != 3 {
		t.Fatalf("expected run length 3 for [16,17,18] excluding frag-0 VPN 15 and strided VPN 20, got %d", got)
	}
	if got := contiguousReadyRun(cands, PageKey{PID: 1, VPN: 15}); got != 1 {
		t.Fatalf("expected run length 1 across fragment boundary for VPN 15, got %d", got)
	}
	if got := contiguousReadyRun(cands, PageKey{PID: 1, VPN: 20}); got != 1 {
		t.Fatalf("expected run length 1 for isolated strided VPN 20, got %d", got)
	}
}
