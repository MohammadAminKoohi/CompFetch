package vm

import "testing"

// State-machine isolation only; the native four-GPU integration test separately
// proves real flush/drain/copy/restart acknowledgments and physical bytes.
func TestP9FFourGPUVisibility(t *testing.T) {
	pt := NewPageTable(12)
	pt.Insert(Page{PID: 1, VAddr: 4096, PAddr: 1<<32 + 4096, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
	pt.Insert(Page{PID: 1, VAddr: 8192, PAddr: 3<<32 + 4096, PageSize: 4096, DeviceID: 3, Valid: true, Unified: true})
	cfg := DefaultDemandVisibilityConfig(4)
	cfg.UnifiedEpochs = true
	v, err := NewDemandVisibility(pt, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMigrationEpochs(pt, DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	for _, va := range []uint64{4096, 8192} {
		if _, err = v.RegisterPage(1, va, true); err != nil {
			t.Fatal("four-GPU native registration", err)
		}
	}
	q := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 3}
	q.ID = "third-ready"
	v.Admit(q)
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	_, grant, _ := v.Next()
	if !v.Validate(q, grant.Token) {
		t.Fatal("third GPU did not acquire Ready mapping")
	}
	old := *grant.Token
	token, err := m.Begin(1, 4096, 2, "real-unit-epoch", 1)
	if err != nil {
		t.Fatal(err)
	}
	for gpu := uint64(3); gpu <= 4; gpu++ {
		r := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: gpu}
		r.ID = string(rune('a' + gpu))
		if state, _ := v.Admit(r); state != "pending" {
			t.Fatal("request not held", gpu, state)
		}
	}
	for i := 0; i < 40; i++ {
		v.Tick()
	}
	if r, _, _ := v.Next(); r != nil || v.Validate(q, &old) {
		t.Fatal("incomplete destination or old Ready grant exposed")
	}
	finishUnifiedUnit(t, m, token)
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	for gpu := uint64(3); gpu <= 4; gpu++ {
		r, p, _ := v.Next()
		if r == nil || r.DeviceID != gpu || p.Token.Owner != 2 || p.Token.Allocation != old.Allocation || p.Token.Mapping != old.Mapping+1 || !v.Validate(r, p.Token) || v.Validate(r, &old) {
			t.Fatal("stale/lost third/fourth grant", r, p)
		}
	}
	if r, _, _ := v.Next(); r != nil || v.Snapshot().Waiters != 0 {
		t.Fatal("duplicate/lost completion")
	}
	p, b, _ := LookupPageBinding(pt, 1, 8192)
	if p.DeviceID != 3 || b.Version != 1 || p.IsMigrating || p.IsPinned {
		t.Fatal("unrelated pair changed", p, b)
	}
}

func TestP9FEpochRejectsOwnerOutsideParticipants(t *testing.T) {
	pt := NewPageTable(12)
	pt.Insert(Page{PID: 1, VAddr: 4096, PAddr: 5<<32 + 4096, PageSize: 4096, DeviceID: 5, Valid: true, Unified: true})
	m, err := NewMigrationEpochs(pt, DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Begin(1, 4096, 2, "wrong-owner-domain", 0); err == nil || m.Active() != nil {
		t.Fatal("epoch admitted an unregistered source GPU")
	}
}
