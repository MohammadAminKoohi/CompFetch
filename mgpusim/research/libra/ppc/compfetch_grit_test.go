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

	// Page 2000 (different 2MiB region): HintIncompressible (01) with delta = 15 (benefit = 5550 > 4648 base, but < 9296 incomp threshold) -> bypassed to RDMA!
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

	coord, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []int{1, 2} {
		if err := coord.SetCapacity(Capacity{GPU: g, FreePages: u64ptr(100), CanMap: boolptr(true), Cause: mmp.Cause{ID: "cap-" + string(rune('0'+g)), Sequence: 1}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, vpn := range []uint64{10, 11} {
		if err := coord.RecordOwner(Ownership{Page: PageKey{PID: 1, VPN: vpn}, Owner: intptr(1), Cause: mmp.Cause{ID: "own-" + string(rune('0'+vpn)), Sequence: 2}, Evidence: "test"}); err != nil {
			t.Fatal(err)
		}
	}

	// Submit initiating page 10 + speculative candidate 11.
	// GRIT MUST migrate page 10 reactively AND ignore speculative candidate 11 (NoOp)!
	pred := mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 3, TimeS: 1e-6, RequestID: "grit-1", VPN: 10},
		Initiating: &mmp.Candidate{VPN: 10},
		Candidates: []mmp.Candidate{{VPN: 11}},
	}
	batch, err := coord.SubmitPrediction(pred, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(batch.Entries))
	}
	if batch.Entries[0].Action != Migrate || batch.Entries[0].Reason != "grit_reactive_migrate" {
		t.Fatalf("expected reactive migrate for initiating page, got %+v", batch.Entries[0])
	}
	if batch.Entries[1].Action != NoOp || batch.Entries[1].Reason != "grit_reactive_no_prefetch" {
		t.Fatalf("expected GRIT to reject speculative prefetch candidate, got %+v", batch.Entries[1])
	}

	// Owner-dominated page (like N1_owner_continues): GRIT MUST choose MapRemotePTEOnly instead of thrashing!
	pContended := PageKey{PID: 1, VPN: 50}
	if err := coord.RecordOwner(Ownership{Page: pContended, Owner: intptr(1), Cause: mmp.Cause{ID: "own-50", Sequence: 4, TimeS: 1.5e-6}, Evidence: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 1, CU: 0, PID: 1}, Sequence: 5, TimeS: 2e-6, RequestID: "own-50-d", VPN: 50},
		Initiating: &mmp.Candidate{VPN: 50, EstimatedAccesses: u64ptr(64)},
	}, "synthetic_ppc_fixture"); err != nil {
		t.Fatal(err)
	}
	batchContended, err := coord.SubmitPrediction(mmp.Prediction{
		Kind:       mmp.Synthetic,
		Event:      mmp.Event{Source: mmp.Source{GPU: 2, CU: 0, PID: 1}, Sequence: 6, TimeS: 3e-6, RequestID: "req-50-d", VPN: 50},
		Initiating: &mmp.Candidate{VPN: 50, EstimatedAccesses: u64ptr(16)},
	}, "synthetic_ppc_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(batchContended.Entries) != 1 || batchContended.Entries[0].Action != MapRemotePTEOnly {
		t.Fatalf("expected GRIT to remote-map owner-dominated page, got %+v", batchContended.Entries)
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
