package vm

import (
	"testing"
)

func setupBatchPageTable(t *testing.T, gpus int, pid PID, vaddrs []uint64, dev uint64) (*pageTableImpl, *MigrationEpochs) {
	t.Helper()
	pt := NewPageTable(12).(*pageTableImpl)
	for i, va := range vaddrs {
		pt.Insert(Page{
			PID:      pid,
			VAddr:    va,
			PAddr:    0x100000 + uint64(i)*4096,
			PageSize: 4096,
			Valid:    true,
			Unified:  true,
			DeviceID: dev,
		})
	}
	m, err := NewMigrationEpochs(pt, DefaultConcurrentMigrationConfig(gpus))
	if err != nil {
		t.Fatal(err)
	}
	return pt, m
}

func TestFragmentBatch16PagesSingleEpoch(t *testing.T) {
	const fragBase = uint64(0x20000)
	vaddrs := make([]uint64, 16)
	for i := range vaddrs {
		vaddrs[i] = fragBase + uint64(i)*4096
	}
	// Reject invalid fragment masks.
	if _, _, err := FragmentPageMask(nil); err == nil {
		t.Fatal("expected error for empty batch")
	}
	if _, _, err := FragmentPageMask([]uint64{fragBase, fragBase + 0x10000}); err == nil {
		t.Fatal("expected error for cross-64KiB-fragment batch")
	}
	if _, _, err := FragmentPageMask([]uint64{fragBase, fragBase}); err == nil {
		t.Fatal("expected error for duplicate batch vaddr")
	}
	tooMany := append(append([]uint64(nil), vaddrs...), fragBase+0x10000)
	if _, _, err := FragmentPageMask(tooMany); err == nil {
		t.Fatal("expected error for >16 page batch")
	}

	_, m := setupBatchPageTable(t, 4, 7, vaddrs, 1)
	if err := m.EnablePhysicalQuiescence(func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := m.EnableLifecycle(func(MigrationToken) bool { return true }); err != nil {
		t.Fatal(err)
	}
	// Scope participants to {1, 3} (plus optional holder 2 -> sorted [1,2,3]).
	tok, err := m.BeginBatch(7, vaddrs, 3, "batch-16", []uint64{1, 3, 2}, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if tok.PageMask != 0xFFFF || tok.PageCount() != 16 || !tok.IsBatch() || tok.PageBytes != 16*4096 {
		t.Fatalf("unexpected batch token: %+v", tok)
	}
	if got := m.ActiveForToken(tok).Participants; len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("unexpected scoped participants: %v", got)
	}
	// Reserve 16 destination frames in one epoch.
	dstPages := make([]Page, 16)
	for i, va := range vaddrs {
		dstPages[i] = Page{
			PID:      7,
			VAddr:    va,
			PAddr:    0x300000 + uint64(i)*4096,
			PageSize: 4096,
			Valid:    true,
			Unified:  true,
			DeviceID: 3,
		}
	}
	if err := m.ReserveBatch(tok, dstPages, 2.0); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(tok); err != nil {
		t.Fatal(err)
	}
	for i, stage := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		bytes := uint64(0)
		if stage == "copy_complete" {
			bytes = tok.PageBytes
		}
		if err := m.Advance(tok, stage, float64(3+i), bytes); err != nil {
			t.Fatalf("advance %s: %v", stage, err)
		}
		if stage == "copy_complete" {
			if err := m.RetireSourceForToken(tok, float64(3+i)); err != nil {
				t.Fatalf("retire batch: %v", err)
			}
		}
	}
	committed, err := m.CommitBatch(tok, 10.0)
	if err != nil || len(committed) != 16 {
		t.Fatalf("commit batch failed: len=%d err=%v", len(committed), err)
	}
	var released []uint64
	if err := m.ReleaseSources(tok, 10.0, func(pas []uint64) { released = append(released, pas...) }); err != nil {
		t.Fatal(err)
	}
	if len(released) != 16 {
		t.Fatalf("expected 16 released source PAs, got %d", len(released))
	}
	snap, err := m.Finish(tok, 11.0)
	if err != nil || snap.Stage != "complete" || len(snap.BatchCommitted) != 16 {
		t.Fatalf("finish batch failed: %v stage=%s len=%d", err, snap.Stage, len(snap.BatchCommitted))
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("expected 0 active epochs after finish, got %d", m.ActiveCount())
	}
}

func TestDisjointPairConcurrentEpochsAndRejectOverlap(t *testing.T) {
	pt := NewPageTable(12).(*pageTableImpl)
	// Page A on GPU1, Page B on GPU2, Page C on GPU1 (overlaps GPU1), Page D on GPU3.
	pt.Insert(Page{PID: 1, VAddr: 0x10000, PAddr: 0x100000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1})
	pt.Insert(Page{PID: 1, VAddr: 0x20000, PAddr: 0x200000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 2})
	pt.Insert(Page{PID: 1, VAddr: 0x30000, PAddr: 0x300000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1})
	pt.Insert(Page{PID: 1, VAddr: 0x40000, PAddr: 0x400000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 3})
	m, err := NewMigrationEpochs(pt, DefaultConcurrentMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}

	// Start GPU1 -> GPU3.
	tok1, err := m.BeginBatch(1, []uint64{0x10000}, 3, "ep-1", []uint64{1, 3}, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	// Overlapping participant GPU1 -> GPU4 must fail.
	if _, err := m.BeginBatch(1, []uint64{0x30000}, 4, "ep-gpu-overlap", []uint64{1, 4}, 1.0); err == nil {
		t.Fatal("expected rejection for overlapping participant GPU")
	}
	// Overlapping (PID, VAddr) must fail even with disjoint GPUs.
	if _, err := m.BeginBatch(1, []uint64{0x10000}, 4, "ep-va-overlap", []uint64{2, 4}, 1.0); err == nil {
		t.Fatal("expected rejection for overlapping (PID, VAddr)")
	}
	// Disjoint pair GPU2 -> GPU4 must succeed concurrently!
	tok2, err := m.BeginBatch(1, []uint64{0x20000}, 4, "ep-2", []uint64{2, 4}, 1.5)
	if err != nil {
		t.Fatalf("expected disjoint GPU2->4 epoch to succeed: %v", err)
	}
	if m.ActiveCount() != 2 {
		t.Fatalf("expected 2 concurrent epochs, got %d", m.ActiveCount())
	}
	// 3rd concurrent epoch must fail.
	if _, err := m.BeginBatch(1, []uint64{0x40000}, 4, "ep-3", []uint64{3, 4}, 2.0); err == nil {
		t.Fatal("expected rejection when exceeding MaxConcurrent=2")
	}
	// Verify deterministic ascending epoch order.
	actives := m.ActiveEpochs()
	if len(actives) != 2 || actives[0].Token.Epoch != tok1.Epoch || actives[1].Token.Epoch != tok2.Epoch {
		t.Fatalf("non-deterministic active order: %+v", actives)
	}
	// Both epochs reserve, advance, commit, and finish independently.
	p1 := Page{PID: 1, VAddr: 0x10000, PAddr: 0x500000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 3}
	p2 := Page{PID: 1, VAddr: 0x20000, PAddr: 0x600000, PageSize: 4096, Valid: true, Unified: true, DeviceID: 4}
	if err := m.Reserve(tok1, p1, 2.0); err != nil {
		t.Fatal(err)
	}
	if err := m.Reserve(tok2, p2, 2.0); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(tok1); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(tok2); err != nil {
		t.Fatal(err)
	}
	for i, stage := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		b1, b2 := uint64(0), uint64(0)
		if stage == "copy_complete" {
			b1, b2 = 4096, 4096
		}
		if err := m.Advance(tok2, stage, float64(3+i), b2); err != nil {
			t.Fatal(err)
		}
		if err := m.Advance(tok1, stage, float64(3+i), b1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Commit(tok2, 10.0); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Finish(tok2, 11.0); err != nil {
		t.Fatal(err)
	}
	if m.ActiveCount() != 1 {
		t.Fatalf("expected 1 active epoch remaining, got %d", m.ActiveCount())
	}
	if _, err := m.Commit(tok1, 10.0); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Finish(tok1, 11.0); err != nil {
		t.Fatal(err)
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("expected 0 active epochs, got %d", m.ActiveCount())
	}
}

func TestLocalPoolDemotePromoteHoldsMMUWalksNoFault(t *testing.T) {
	pt := NewPageTable(12).(*pageTableImpl)
	const pid = PID(1)
	const va = uint64(0x10000)
	const origPA = uint64(0x100000)
	const newPA = uint64(0x200000)
	pt.Insert(Page{PID: pid, VAddr: va, PAddr: origPA, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1})

	vcfg := DefaultDemandVisibilityConfig(4)
	vcfg.UnifiedEpochs = true
	vcfg.LatencyCycles = 2
	v, err := NewDemandVisibility(pt, vcfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMigrationEpochs(pt, DefaultConcurrentMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.RegisterPage(pid, va, true); err != nil {
		t.Fatal(err)
	}

	callbackState := ""
	callbackFired := 0
	v.SetPoolPromoteHandler(func(p PID, addr uint64, reqGPU uint64) {
		callbackFired++
		// Calling PoolState inside the handler proves v.mu is NOT held (no deadlock).
		st, _, _ := v.PoolState(p, addr)
		callbackState = st
	})

	// Demote page: page.Valid remains true and DemandVisibility holds walks.
	if err := m.LocalPoolDemoteBegin(pid, va, 42); err != nil {
		t.Fatal(err)
	}
	if err := m.LocalPoolDemoteComplete(pid, va, 42); err != nil {
		t.Fatal(err)
	}
	if !v.IsPoolHeld(pid, va) {
		t.Fatal("expected IsPoolHeld=true for pool_resident page")
	}
	p, _, _ := LookupPageBinding(pt, pid, va)
	if !p.Valid {
		t.Fatal("CRITICAL INVARIANT VIOLATED: page.Valid cleared during local pool demote")
	}

	// Demand translation on GPU 1 must be HELD (pending), NEVER failure/global_unallocated!
	req := TranslationReqBuilder{}.WithPID(pid).WithVAddr(va).WithDeviceID(1).Build()
	state, proof := v.Admit(req)
	if state != "pending" || proof != nil {
		t.Fatalf("expected held pending translation during pool_resident, got state=%q proof=%+v", state, proof)
	}
	if callbackFired != 1 || callbackState != "pool_resident" {
		t.Fatalf("expected promote callback with pool_resident, got count=%d state=%q", callbackFired, callbackState)
	}
	// Ticking while pool_resident must NOT release waiter.
	for i := 0; i < 10; i++ {
		v.Tick()
		if got, _, _ := v.Next(); got != nil {
			t.Fatal("waiter released before local pool promote committed")
		}
	}

	// Promote page into newPA inside fixed pool and atomically commit remap.
	if err := m.LocalPoolPromoteBegin(pid, va, newPA); err != nil {
		t.Fatal(err)
	}
	committed, err := m.LocalPoolPromoteCommit(pid, va, newPA, 5.0)
	if err != nil {
		t.Fatal(err)
	}
	if committed.PAddr != newPA || !committed.Valid || v.IsPoolHeld(pid, va) {
		t.Fatalf("unexpected committed page: %+v held=%v", committed, v.IsPoolHeld(pid, va))
	}
	// Tick latency cycles and confirm the held waiter completes with the new PAddr!
	for i := 0; i < vcfg.LatencyCycles; i++ {
		v.Tick()
	}
	gotReq, gotProof, _ := v.Next()
	if gotReq == nil || gotReq.ID != req.ID || gotProof.Status != "ready_grant" || gotProof.Token == nil || gotProof.Token.PAddr != newPA {
		t.Fatalf("held waiter did not complete with new PA: req=%v proof=%+v", gotReq, gotProof)
	}
}
