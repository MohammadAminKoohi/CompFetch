package vm

import (
	"encoding/json"
	"testing"
)

// This interface lets the original failure compile without adding a test-only
// production path. The legacy RegisterPage guard must continue to reject v2.
type p9dFinalizedRegistrar interface {
	RegisterFinalizedPage(Page, MappingIdentity, bool) (VisibilityToken, error)
}

func p9dFinalized(t *testing.T) (PageTable, *DemandVisibility, Page, MappingIdentity) {
	t.Helper()
	pt := NewPageTable(12)
	p := Page{PID: 7, VAddr: 4096, PAddr: 2<<32 + 4096, PageSize: 4096, DeviceID: 2, Valid: true}
	pt.Insert(p)
	p.PAddr, p.DeviceID = 1<<32+4096, 1
	pt.Update(p) // The benchmark's cold Distribute/Remap, before any CU access.
	_, b, _ := LookupPageBinding(pt, p.PID, p.VAddr)
	v, err := NewDemandVisibility(pt, DefaultDemandVisibilityConfig(2))
	if err != nil || b.Version != 2 {
		t.Fatal(err, b)
	}
	return pt, v, p, b
}

func p9dRegistrar(t *testing.T, v *DemandVisibility) p9dFinalizedRegistrar {
	t.Helper()
	r, ok := interface{}(v).(p9dFinalizedRegistrar)
	if !ok {
		t.Fatal("cold finalized mapping cannot be registered with explicit native identity evidence")
	}
	return r
}

func TestP9DColdFinalizedStationaryMapping(t *testing.T) {
	pt, v, page, binding := p9dFinalized(t)
	if _, err := v.RegisterPage(page.PID, page.VAddr, true); err == nil {
		t.Fatal("legacy unproved version-2 registration accepted")
	}
	token, err := p9dRegistrar(t, v).RegisterFinalizedPage(page, binding, true)
	if err != nil || token.Allocation != binding.Allocation || token.Mapping != 2 || token.Owner != 1 || token.PAddr != page.PAddr {
		t.Fatal("wrong native finalized registration", token, err)
	}
	if CheckPageMutation(pt, page.PID, page.VAddr) == nil {
		t.Fatal("registered finalized page lost its mutation guard")
	}
	q := TranslationReqBuilder{}.WithPID(page.PID).WithVAddr(page.VAddr).WithDeviceID(2).Build()
	state, fault := v.Admit(q)
	if state != "pending" || fault == nil || fault.ValidateFault(page.PID, 1, 2, q.ID) != nil {
		t.Fatal("actual remote admission/proof missing", state, fault)
	}
	var proof map[string]json.RawMessage
	raw, _ := json.Marshal(fault)
	_ = json.Unmarshal(raw, &proof)
	if len(proof["cold_registration"]) == 0 {
		t.Fatal("finalized native provenance was not propagated")
	}
	for i := 0; i < 31; i++ {
		v.Tick()
	}
	if req, _, _ := v.Next(); req != nil {
		t.Fatal("mapping completed before its existing timed service")
	}
	v.Tick()
	req, grant, first := v.Next()
	if req != q || !first || !v.Validate(q, grant.Token) || grant.ValidateEpochEvidence(1) != nil {
		t.Fatal("native timed grant invalid", req, grant)
	}
	if req, _, _ := v.Next(); req != nil {
		t.Fatal("duplicate translation completion")
	}
	after, b, _ := LookupPageBinding(pt, page.PID, page.VAddr)
	if after != page || b != binding || v.Snapshot().Pending != 0 || v.Snapshot().Completed != 1 {
		t.Fatal("stationary service altered physical identity or lost completion")
	}
}

func TestP9DRejectStaleFinalizedRegistration(t *testing.T) {
	for _, which := range []string{"pid", "owner", "pa", "allocation", "mapping", "unified", "hot", "reallocated", "changed"} {
		t.Run(which, func(t *testing.T) {
			pt, v, p, b := p9dFinalized(t)
			r := p9dRegistrar(t, v)
			switch which {
			case "pid":
				p.PID++
			case "owner":
				p.DeviceID = 2
			case "pa":
				p.PAddr += 4096
			case "allocation":
				b.Allocation++
			case "mapping":
				b.Version++
			case "unified":
				p.Unified = true
			case "hot":
				v.SealProcess(p.PID)
			case "reallocated":
				pt.Remove(p.PID, p.VAddr)
				fresh := p
				fresh.PAddr += 4096
				pt.Insert(fresh)
				pt.Update(p) // Same final PA/owner/version2, different allocation birth.
				_, now, _ := LookupPageBinding(pt, p.PID, p.VAddr)
				if now.Version != b.Version || now.Allocation == b.Allocation {
					t.Fatal("ABA fixture did not isolate allocation generation")
				}
			case "changed":
				newPage := p
				newPage.PAddr += 4096
				pt.Update(newPage)
			}
			if _, err := r.RegisterFinalizedPage(p, b, true); err == nil || v.Snapshot().Pages != 0 {
				t.Fatal("stale/unsupported evidence accepted or partial registration left behind", err)
			}
		})
	}
}

func TestP9DFinalizedPIDCollision(t *testing.T) {
	pt, v, one, b1 := p9dFinalized(t)
	two := one
	two.PID, two.DeviceID, two.PAddr = 8, 2, 2<<32+8192
	pt.Insert(two)
	two.DeviceID, two.PAddr = 1, 1<<32+8192
	pt.Update(two)
	_, b2, _ := LookupPageBinding(pt, two.PID, two.VAddr)
	r := p9dRegistrar(t, v)
	if _, err := r.RegisterFinalizedPage(two, b1, true); err == nil {
		t.Fatal("wrong-process allocation evidence accepted")
	}
	t1, err := r.RegisterFinalizedPage(one, b1, true)
	if err != nil {
		t.Fatal(err)
	}
	t2, err := r.RegisterFinalizedPage(two, b2, true)
	if err != nil || t1.Allocation == t2.Allocation || t1.PID == t2.PID || v.Snapshot().Pages != 2 {
		t.Fatal("PID lifetimes aliased", t1, t2, err)
	}
	q := TranslationReqBuilder{}.WithPID(two.PID).WithVAddr(two.VAddr).WithDeviceID(1).Build()
	if v.Validate(q, &t1) || !v.Validate(q, &t2) {
		t.Fatal("wrong-PID token or correct native token misclassified")
	}
	if _, err := r.RegisterFinalizedPage(one, b1, true); err == nil || v.Snapshot().Pages != 2 {
		t.Fatal("duplicate registration corrupted state")
	}
}
