package vm

import (
	"math"
	"testing"
)

func epochPage(pid PID) Page {
	return Page{PID: pid, VAddr: 4096, PAddr: (uint64(pid) + 10) * 4096, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1}
}
func epochAuthority(t *testing.T, max int) (PageTable, *MigrationEpochs) {
	t.Helper()
	p := NewPageTable(12)
	p.Insert(epochPage(1))
	p.Insert(epochPage(2))
	m, e := NewMigrationEpochs(p, MigrationConfig{GPUs: 2, MaxOperations: max})
	if e != nil {
		t.Fatal(e)
	}
	return p, m
}
func epochAdvanceAll(t *testing.T, m *MigrationEpochs, k MigrationToken) Page {
	t.Helper()
	p := epochPage(k.PID)
	p.DeviceID = 2
	p.PAddr = 50 * 4096
	if e := m.Reserve(k, p, 1); e != nil {
		t.Fatal(e)
	}
	for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		n := uint64(0)
		if s == "copy_complete" {
			n = 4096
		}
		if e := m.Advance(k, s, float64(i+2), n); e != nil {
			t.Fatal(e)
		}
	}
	return p
}
func TestMigrationEpochIdentityAndCommit(t *testing.T) {
	p, m := epochAuthority(t, 8)
	a, e := m.Begin(1, 4096, 2, "first", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.Begin(2, 4096, 2, "conflict", 0); e == nil {
		t.Fatal("conflicting native operation accepted")
	}
	if _, e = m.Commit(a, 0); e == nil {
		t.Fatal("early commit")
	}
	bad := a
	bad.PID = 2
	if e = m.Advance(bad, "drained", 1, 0); e == nil {
		t.Fatal("wrong PID accepted")
	}
	dest := epochAdvanceAll(t, m, a)
	s, b, _ := LookupPageBinding(p, 1, 4096)
	if s.DeviceID != 1 || s.PAddr != a.SourcePA || b.Version != 1 {
		t.Fatal("pending destination published")
	}
	s2, b2, _ := LookupPageBinding(p, 2, 4096)
	if s2.DeviceID != 1 || b2.Allocation == b.Allocation {
		t.Fatal("PID collision")
	}
	committed, e := m.Commit(a, 8)
	if e != nil || committed.PAddr != dest.PAddr {
		t.Fatal(e)
	}
	if _, e = m.Commit(a, 8); e == nil {
		t.Fatal("duplicate commit")
	}
	out, e := m.Finish(a, 9)
	if e != nil || out.Stage != "complete" || out.Committed.IsMigrating || !out.Committed.IsPinned || !out.SourceRetained {
		t.Fatal(out, e)
	}
	if _, e = m.Finish(a, 10); e == nil {
		t.Fatal("duplicate finish")
	}
	if _, e = m.Begin(1, 4096, 1, "pinned", 11); e == nil {
		t.Fatal("permanent pin removed")
	}
	k, e := m.Begin(2, 4096, 2, "second-PID", 11)
	if e != nil || k.Epoch <= a.Epoch || k.Allocation == a.Allocation {
		t.Fatal(k, e)
	}
	if e = m.Abort(a, "late", 12); e == nil {
		t.Fatal("old epoch aborted other PID")
	}
	if e = m.Abort(k, "before-copy", 12); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Finish(k, 13); e != nil {
		t.Fatal(e)
	}
	if m.Active() != nil || len(m.History()) != 2 {
		t.Fatal("temporary state leaked")
	}
}
func TestMigrationEpochReallocationAndFailures(t *testing.T) {
	p, m := epochAuthority(t, 8)
	a, e := m.Begin(1, 4096, 2, "old", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = CheckPageMutation(p, 1, 4096); e == nil {
		t.Fatal("active lifetime unguarded")
	}
	if _, e = m.Finish(a, 1); e == nil {
		t.Fatal("incomplete copy completed")
	}
	if e = m.Abort(a, "OOM", 1); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Finish(a, 2); e != nil {
		t.Fatal(e)
	}
	p.Remove(1, 4096)
	p.Insert(epochPage(1))
	n, e := m.Begin(1, 4096, 2, "new", 3)
	if e != nil || n.Allocation == a.Allocation || n.Epoch <= a.Epoch {
		t.Fatal(n, e)
	}
	if _, e = m.Commit(a, 4); e == nil {
		t.Fatal("stale allocation commit")
	}
	if _, e = m.Finish(a, 4); e == nil {
		t.Fatal("old completion changed new allocation")
	}
	bad := epochPage(1)
	bad.DeviceID = 2
	bad.PAddr = n.SourcePA
	if e = m.Reserve(n, bad, 4); e == nil {
		t.Fatal("invalid destination accepted")
	}
	bad.PAddr = 100 * 4096
	if e = m.Reserve(n, bad, 4); e != nil {
		t.Fatal(e)
	}
	for i, s := range []string{"drained", "invalidated", "copy_started"} {
		if e = m.Advance(n, s, float64(i+5), 0); e != nil {
			t.Fatal(e)
		}
	}
	if e = m.Advance(n, "copy_complete", 8, 4032); e == nil {
		t.Fatal("incomplete write bytes accepted")
	}
	if e = m.Abort(n, "partial-copy", 8); e == nil {
		t.Fatal("unsafe partial-copy rollback")
	}
	if e = m.CheckQuiescent(); e == nil {
		t.Fatal("incomplete epoch reported success")
	}
	s, _, _ := LookupPageBinding(p, 1, 4096)
	if s.DeviceID != 1 || s.PAddr != n.SourcePA {
		t.Fatal("failed destination published")
	}
}
func TestMigrationEpochBoundsAndOverflow(t *testing.T) {
	_, m := epochAuthority(t, 1)
	a, e := m.Begin(1, 4096, 2, "one", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.Abort(a, "reject", 1); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Finish(a, 2); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Begin(1, 4096, 2, "bound", 3); e == nil {
		t.Fatal("operation bound ignored")
	}
	_, x := epochAuthority(t, 8)
	x.serial = math.MaxUint64
	if _, e = x.Begin(1, 4096, 2, "overflow", 0); e == nil {
		t.Fatal("epoch wrapped")
	}
}

func TestMigrationEpochInvalidTimeIsAtomic(t *testing.T) {
	_, m := epochAuthority(t, 8)
	k, e := m.Begin(1, 4096, 2, "invalid-time", 2)
	if e != nil {
		t.Fatal(e)
	}
	p := epochPage(1)
	p.PAddr = 100 * 4096
	p.DeviceID = 2
	if e = m.Reserve(k, p, 1); e == nil {
		t.Fatal("backdated reservation")
	}
	if m.Active().Pending != nil {
		t.Fatal("rejected reservation left a pending frame")
	}
	if e = m.Abort(k, "bad-time", math.NaN()); e == nil {
		t.Fatal("invalid abort timestamp")
	}
	if m.Active().Stage != "admitted" {
		t.Fatal("invalid abort changed native state")
	}
	if e = m.Abort(k, "safe", 3); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Finish(k, 2); e == nil {
		t.Fatal("backdated failed completion")
	}
}

func TestP7CAbortCannotSkipPausedGPURecovery(t *testing.T) {
	_, m := epochAuthority(t, 8)
	k, e := m.Begin(1, 4096, 2, "paused-gpu", 0)
	if e != nil {
		t.Fatal(e)
	}
	p := epochPage(1)
	p.DeviceID = 2
	p.PAddr = 100 * 4096
	if e = m.Reserve(k, p, 1); e != nil {
		t.Fatal(e)
	}
	if e = m.Advance(k, "drained", 2, 0); e != nil {
		t.Fatal(e)
	}
	if m.CanAbort(k) {
		t.Fatal("paused GPU reported safely cancellable without a recovery handshake")
	}
	if e = m.Abort(k, "no restart ACKs", 3); e == nil {
		t.Fatal("abort skipped paused GPU recovery")
	}
}

func TestP7CAbortCannotSkipIssuedDrain(t *testing.T) {
	_, m := epochAuthority(t, 8)
	k, e := m.Begin(1, 4096, 2, "issued-drain", 0)
	if e != nil {
		t.Fatal(e)
	}
	p := epochPage(1)
	p.DeviceID = 2
	p.PAddr = 100 * 4096
	if e = m.Reserve(k, p, 1); e != nil {
		t.Fatal(e)
	}
	if e = m.StartSynchronization(k); e != nil {
		t.Fatal(e)
	}
	if m.CanAbort(k) {
		t.Fatal("issued but unacknowledged drain admitted cancellation")
	}
	if e = m.Abort(k, "pending drain", 2); e == nil {
		t.Fatal("drain forgotten by page-state abort")
	}
}

func TestP7CEvidenceCannotClaimFutureBarrier(t *testing.T) {
	_, m := epochAuthority(t, 8)
	k, e := m.Begin(1, 4096, 2, "future-barrier", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.BindProtocol(k, "real-parent"); e != nil {
		t.Fatal(e)
	}
	s := m.Active()
	s.Times["committed"] = 0
	if e = s.ValidateEvidence(0); e == nil {
		t.Fatal("admitted proof claimed future commit barrier")
	}
}
