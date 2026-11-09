package vm

import "testing"

// Authority/allocator preconditions only; real physical quiescence and copying
// are established by the separate four-GPU native integration tests.
func TestP9JRetirementAndReleaseGuards(t *testing.T) {
	_, m := epochAuthority(t, 16)
	sourceDone := false
	if e := m.EnablePhysicalQuiescence(func() bool { return true }); e != nil {
		t.Fatal(e)
	}
	if e := m.EnableLifecycle(func(MigrationToken) bool { return sourceDone }); e != nil {
		t.Fatal(e)
	}
	k, e := m.Begin(1, 4096, 2, "lifecycle", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.BindProtocol(k, "controlled-protocol-id"); e != nil {
		t.Fatal(e)
	}
	dst := epochPage(1)
	dst.PAddr = 50 * 4096
	dst.DeviceID = 2
	if e = m.Reserve(k, dst, 1); e != nil {
		t.Fatal(e)
	}
	released := 0
	if e = m.ReleaseSource(k, 1, func() { released++ }); e == nil {
		t.Fatal("release before proof")
	}
	for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete"} {
		n := uint64(0)
		if s == "copy_complete" {
			n = 4096
		}
		if e = m.Advance(k, s, float64(i+2), n); e != nil {
			t.Fatal(e)
		}
	}
	if e = m.RetireSource(k, 5); e == nil {
		t.Fatal("outstanding source descendants certified")
	}
	sourceDone = true
	if e = m.RetireSource(k, 5); e != nil {
		t.Fatal(e)
	}
	if e = m.RetireSource(k, 5); e == nil {
		t.Fatal("duplicate retirement")
	}
	for i, s := range []string{"gpu_restarted", "rdma_restarted"} {
		if e = m.Advance(k, s, float64(i+6), 0); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = m.Commit(k, 8); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Finish(k, 8); e == nil {
		t.Fatal("completed without allocator release")
	}
	bad := k
	bad.Allocation++
	if e = m.ReleaseSource(bad, 8, func() { released++ }); e == nil {
		t.Fatal("wrong birth release")
	}
	if e = m.ReleaseSource(k, 8, func() { released++ }); e != nil {
		t.Fatal(e)
	}
	if e = m.ReleaseSource(k, 8, func() { released++ }); e == nil {
		t.Fatal("duplicate release")
	}
	out, e := m.Finish(k, 9)
	if e != nil || released != 1 || out.Committed.IsPinned || !out.SourceReleased {
		t.Fatal(e, out, released)
	}
	if e = out.ValidateEvidence(9); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*MigrationSnapshot){func(s *MigrationSnapshot) { s.SourceRetired = false }, func(s *MigrationSnapshot) { s.SourceReleased = false }, func(s *MigrationSnapshot) { delete(s.Times, "source_retired") }, func(s *MigrationSnapshot) { s.Times["source_released"] = 1 }, func(s *MigrationSnapshot) { s.Committed.IsPinned = true }} {
		bad := out.Clone()
		mutate(&bad)
		if bad.ValidateEvidence(9) == nil {
			t.Fatal("forged lifetime evidence accepted", bad)
		}
	}
	if _, e = m.Begin(1, 4096, 1, "next-valid", 10); e != nil {
		t.Fatal("proven unpinned allocation cannot move again", e)
	}
}
