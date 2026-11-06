package trace

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
)

func TestP9DStrictColdFinalizedTrace(t *testing.T) {
	pt := vm.NewPageTable(12)
	p := vm.Page{PID: 7, VAddr: 4096, PAddr: 2<<32 + 4096, PageSize: 4096, DeviceID: 2, Valid: true}
	pt.Insert(p)
	p.DeviceID, p.PAddr = 1, 1<<32+4096
	pt.Update(p)
	_, binding, _ := vm.LookupPageBinding(pt, p.PID, p.VAddr)
	v, err := vm.NewDemandVisibility(pt, vm.DefaultDemandVisibilityConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.RegisterFinalizedPage(p, binding, true); err != nil {
		t.Fatal(err)
	}
	q := vm.TranslationReqBuilder{}.WithPID(p.PID).WithVAddr(p.VAddr).WithDeviceID(2).Build()
	q.ID = "walk"
	_, fault := v.Admit(q)
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	_, grant, _ := v.Next()
	write := false
	owner := uint64(1)
	l2, related := "L2", "walk"
	base := Record{SchemaVersion: 1, GPU: 2, CU: 0, CUName: "GPU[2].SA[0].CU[0]", PID: 7, RequestID: "root", RootID: "root", VA: 4096, VPN: 1, PageBytes: 4096, Write: &write, Path: "vector", Class: "native_controlled_schema_fixture", Component: "MMU"}
	records := make([]Record, 7)
	for i := range records {
		records[i] = base
		records[i].EventID = uint64(i + 1)
		records[i].Time = float64(i+1) * 1e-9
	}
	records[0].Type, records[0].Component = "demand_access", base.CUName+".ToVectorMem"
	records[1].Type, records[1].Level, records[1].RelatedID = "tlb_miss", &l2, &related
	records[2].Type, records[2].RequestID = "page_walk", q.ID
	for i, proof := range []*vm.VisibilityProof{fault, &grant} {
		r := &records[i+3]
		r.SchemaVersion, r.Type, r.RequestID, r.Visibility = 2, []string{"visibility_fault", "visibility_grant"}[i], q.ID, proof
		r.Class, r.PhysicalAddress = "tier1_stationary_demand_visibility_not_paper_far_fault", &p.PAddr
	}
	records[3].OwnerBefore, records[4].OwnerAfter = &owner, &owner
	records[5].Type, records[5].RequestID, records[5].OwnerAfter = "pte_map", q.ID, &owner
	records[6].Type, records[6].Class, records[6].Component = "demand_complete", "cu_memory_response_retrieved", base.CUName+".ToVectorMem"
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Read(bytes.NewReader(buf.Bytes()), nil); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(fault)
	for _, mutate := range []func(*vm.VisibilityProof){
		func(p *vm.VisibilityProof) { p.ColdRegistration = nil },
		func(p *vm.VisibilityProof) { p.ColdRegistration.Page.PID++ },
		func(p *vm.VisibilityProof) { p.ColdRegistration.Page.PAddr += 4096 },
		func(p *vm.VisibilityProof) { p.ColdRegistration.Binding.Allocation++ },
		func(p *vm.VisibilityProof) { p.ColdRegistration.Binding.Version++ },
		func(p *vm.VisibilityProof) { p.ColdRegistration.BeforeCUAdmission = false },
		func(p *vm.VisibilityProof) { p.Token.Unified = true },
	} {
		var bad vm.VisibilityProof
		_ = json.Unmarshal(raw, &bad)
		mutate(&bad)
		r := records[3]
		r.Visibility = &bad
		if r.Validate() == nil {
			t.Fatal("missing/stale cold native proof accepted", bad)
		}
	}
	// False-valued fields must still be present; zero substitution is forbidden.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	var cold map[string]json.RawMessage
	_ = json.Unmarshal(fields["cold_registration"], &cold)
	var page map[string]json.RawMessage
	_ = json.Unmarshal(cold["Page"], &page)
	delete(page, "IsMigrating")
	cold["Page"], _ = json.Marshal(page)
	fields["cold_registration"], _ = json.Marshal(cold)
	bad, _ := json.Marshal(fields)
	if requiredVisibilityFields(bad) == nil {
		t.Fatal("omitted cold page state silently accepted")
	}
}
