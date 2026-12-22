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
