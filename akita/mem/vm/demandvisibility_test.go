package vm

import "testing"

func visibilityTest(t *testing.T, c DemandVisibilityConfig) (*DemandVisibility, PageTable) {
	t.Helper()
	pt := NewPageTable(12)
	for pid := PID(1); pid <= 2; pid++ {
		for i := uint64(1); i <= 3; i++ {
			pt.Insert(Page{PID: pid, VAddr: i * 4096, PAddr: (uint64(pid)*10 + i) * 4096, PageSize: 4096, DeviceID: 1, Valid: true})
		}
	}
	v, e := NewDemandVisibility(pt, c)
	if e != nil {
		t.Fatal(e)
	}
	return v, pt
}
func visibilityReq(pid PID, va, gpu uint64) *TranslationReq {
	return TranslationReqBuilder{}.WithPID(pid).WithVAddr(va).WithDeviceID(gpu).Build()
}

func TestDemandVisibilityStateAndBounds(t *testing.T) {
	c := DefaultDemandVisibilityConfig(3)
	c.MaxServices = 1
	c.MaxWaiters = 2
	c.LatencyCycles = 3
	v, pt := visibilityTest(t, c)
	token, e := v.RegisterPage(1, 4096, true)
	if e != nil {
		t.Fatal(e)
	}
	other, _ := v.RegisterPage(1, 8192, true)
	owner := visibilityReq(1, 4096, 1)
	state, p := v.Admit(owner)
	if state != "ready" || p.Token == nil || *p.Token != token {
		t.Fatal("owner not locally ready")
	}
	v.CompleteReady(owner, false)
	a, b := visibilityReq(1, 4096, 2), visibilityReq(1, 4096, 2)
	state, p = v.Admit(a)
	if state != "pending" || p == nil || p.ValidateFault(1, 1, 2, a.ID) != nil {
		t.Fatal(state, p)
	}
	if state, p = v.Admit(b); state != "pending" || p != nil {
		t.Fatal("join invented second fault")
	}
	cReq := visibilityReq(1, 8192, 3)
	if state, _ = v.Admit(cReq); state != "retry" {
		t.Fatal("service bound ignored")
	}
	if e := CheckPageMutation(pt, 1, 4096); e == nil {
		t.Fatal("pending page not protected")
	}
	if e := v.ResetProcess(1); e == nil {
		t.Fatal("pending process reset accepted")
	}
	for i := 0; i < 2; i++ {
		v.Tick()
		if q, _, _ := v.Next(); q != nil {
			t.Fatal("zero/short service time")
		}
	}
	v.Tick()
	for i, want := range []*TranslationReq{a, b} {
		q, proof, first := v.Next()
		if q != want || first != (i == 0) || proof.Status != "ready_grant" || !v.Validate(q, proof.Token) {
			t.Fatal("correlation/grant", q, proof, first)
		}
	}
	if state, _ = v.Admit(a); state != "duplicate" {
		t.Fatal("duplicate terminal response")
	}
	if state, p = v.Admit(cReq); state != "pending" || p == nil || *p.Token != other {
		t.Fatal("queue did not retry")
	}
	for i := 0; i < 3; i++ {
		v.Tick()
	}
	v.Next()
	s := v.Snapshot()
	if s.Pending != 0 || s.Waiters != 0 || s.Faults != 2 || s.Grants != 2 || s.Completed != 4 || len(s.Holders) != 3 {
		t.Fatal("resource accounting", s)
	}
	if e := CheckPageMutation(pt, 1, 4096); e == nil {
		t.Fatal("ready holder lost lifetime protection")
	}
	if e := v.ResetProcess(1); e == nil {
		t.Fatal("granted process reset accepted")
	}
}

func TestDemandVisibilityIsolationGenerationAndFailures(t *testing.T) {
	v, _ := visibilityTest(t, DefaultDemandVisibilityConfig(3))
	old, e := v.RegisterPage(1, 4096, true)
	if e != nil {
		t.Fatal(e)
	}
	if e := v.ResetProcess(1); e != nil {
		t.Fatal(e)
	}
	now, e := v.RegisterPage(1, 4096, false)
	if e != nil || now.Incarnation == old.Incarnation || now.Generation == old.Generation {
		t.Fatal("generation reused", e)
	}
	q := visibilityReq(1, 4096, 1)
	if v.Validate(q, &old) {
		t.Fatal("stale generation accepted")
	}
	if !v.Validate(q, &now) {
		t.Fatal("owner not ready after cold reset")
	}
	pid2, e := v.RegisterPage(2, 4096, true)
	if e != nil || pid2.PAddr == now.PAddr {
		t.Fatal("PID namespace alias")
	}
	for _, r := range []*TranslationReq{visibilityReq(1, 65536, 2), visibilityReq(2, 8192, 2)} {
		s, p := v.Admit(r)
		if s != "failure" || p == nil || p.Token != nil {
			t.Fatal("missing allocation/registration did not fail explicitly")
		}
		v.CompleteReady(r, true)
	}
	w := visibilityReq(1, 4096, 1)
	w.Write = true
	if state, p := v.Admit(w); state != "failure" || p.Status != "write_permission" {
		t.Fatal("read-only write admitted")
	}
	if state, _ := v.Admit(visibilityReq(2, 4096, 2)); state != "pending" {
		t.Fatal("PID2 remote service missing")
	}
	if state, _ := v.Admit(visibilityReq(1, 4096, 2)); state != "pending" {
		t.Fatal("PID1 incorrectly shared GPU2 ready")
	}
	if state, _ := v.Admit(visibilityReq(1, 4096, 3)); state != "pending" {
		t.Fatal("GPU3 incorrectly shared GPU2 state")
	}
}

func TestDemandVisibilityInvalidConfiguration(t *testing.T) {
	for _, change := range []func(*DemandVisibilityConfig){func(c *DemandVisibilityConfig) { c.LatencyCycles = 0 }, func(c *DemandVisibilityConfig) { c.MaxServices = 0 }, func(c *DemandVisibilityConfig) { c.GPUs = 0 }, func(c *DemandVisibilityConfig) { c.MaxRequests = 1 }} {
		c := DefaultDemandVisibilityConfig(2)
		change(&c)
		if _, e := NewDemandVisibility(NewPageTable(12), c); e == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}

func TestDemandVisibilityHardResourceLimitsAndEarlySeal(t *testing.T) {
	c := DefaultDemandVisibilityConfig(2)
	c.MaxPages = 1
	c.MaxServices = 1
	c.MaxWaiters = 1
	c.MaxRequests = 1
	v, _ := visibilityTest(t, c)
	if _, e := v.RegisterPage(1, 4096, true); e != nil {
		t.Fatal(e)
	}
	if _, e := v.RegisterPage(1, 8192, true); e == nil {
		t.Fatal("registration bound ignored")
	}
	v.SealProcess(1) // A real CU send seals before the ROB/AT reaches the MMU.
	if e := v.ResetProcess(1); e == nil {
		t.Fatal("request in upstream pipeline escaped reset guard")
	}
	r := visibilityReq(1, 4096, 1)
	if s, _ := v.Admit(r); s != "ready" {
		t.Fatal(s)
	}
	v.CompleteReady(r, false)
	r2 := visibilityReq(1, 4096, 2)
	s, p := v.Admit(r2)
	if s != "failure" || p.Status != "request_ledger_bound" {
		t.Fatal("finite request ledger did not fail explicitly", s, p)
	}
	v.CompleteReady(r2, true)
	z := v.Snapshot()
	if z.Requests != 1 || z.Pending != 0 || z.Waiters != 0 || z.Faults != 0 || z.Failures != 1 {
		t.Fatal("resource limit leaked state", z)
	}
}

func TestDemandVisibilityRejectsPriorRemapAndAllocationABA(t *testing.T) {
	pt := NewPageTable(12)
	p := Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true}
	pt.Insert(p)
	before := pt.(*pageTableImpl).binding(1, 4096)
	p.PAddr = 12288
	pt.Update(p)
	v, e := NewDemandVisibility(pt, DefaultDemandVisibilityConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := v.RegisterPage(1, 4096, true); e == nil {
		t.Fatal("previously remapped page accepted as initial mapping")
	}
	pt.Remove(1, 4096)
	pt.Insert(p)
	after := pt.(*pageTableImpl).binding(1, 4096)
	if after.allocation == before.allocation || after.version != 1 {
		t.Fatal("allocation incarnation reused")
	}
	if _, e := v.RegisterPage(1, 4096, true); e != nil {
		t.Fatal("fresh cold allocation rejected", e)
	}
}
