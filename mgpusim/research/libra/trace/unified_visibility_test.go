package trace

import (
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

// Malformed epoch bridges must not turn an old grant into current evidence.
// This is parser/state proof validation, not a physical migration test.
func TestP8SStrictVisibilityBridge(t *testing.T) {
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
	cfg := vm.DefaultDemandVisibilityConfig(2)
	cfg.UnifiedEpochs = true
	v, err := vm.NewDemandVisibility(pt, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	old, err := v.RegisterPage(1, 4096, true)
	if err != nil {
		t.Fatal(err)
	}
	k, err := m.Begin(1, 4096, 2, "native", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.BindProtocol(k, "protocol"); err != nil {
		t.Fatal(err)
	}
	if err = m.Reserve(k, vm.Page{PID: 1, VAddr: 4096, PAddr: 12288, PageSize: 4096, DeviceID: 2, Valid: true, Unified: true}, 1); err != nil {
		t.Fatal(err)
	}
	if err = m.StartSynchronization(k); err != nil {
		t.Fatal(err)
	}
	for i, stage := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		var n uint64
		if stage == "copy_complete" {
			n = 4096
		}
		if err = m.Advance(k, stage, float64(i+2), n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = m.Commit(k, 8); err != nil {
		t.Fatal(err)
	}
	s, err := m.Finish(k, 9)
	if err != nil {
		t.Fatal(err)
	}
	next := v.Snapshot().Tokens[0]
	p := vm.VisibilityProof{Token: &next, Previous: &old, Migration: &s, Requester: 1, RequestID: "request", ServiceID: "service", Status: "ready_grant", Missing: true}
	if err = p.ValidateEpochEvidence(9); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if err = requiredVisibilityFields(raw); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"previous_token", "migration"} {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		var nested map[string]json.RawMessage
		_ = json.Unmarshal(fields[field], &nested)
		key := "Writable"
		if field == "migration" {
			key = "SourceRetained"
		}
		delete(nested, key)
		fields[field], _ = json.Marshal(nested)
		bad, _ := json.Marshal(fields)
		if requiredVisibilityFields(bad) == nil {
			t.Fatal("omitted nested evidence accepted", field)
		}
	}
	for _, change := range []func(*vm.VisibilityProof){
		func(p *vm.VisibilityProof) { p.Migration = nil },
		func(p *vm.VisibilityProof) { p.Token.Allocation++ },
		func(p *vm.VisibilityProof) { p.Token.Epoch++ },
		func(p *vm.VisibilityProof) { p.Previous.PID++ },
		func(p *vm.VisibilityProof) { p.Previous.PAddr += 4096 },
		func(p *vm.VisibilityProof) { p.Migration.Stage = "copy_complete" },
	} {
		var bad vm.VisibilityProof
		_ = json.Unmarshal(raw, &bad)
		change(&bad)
		if bad.ValidateEpochEvidence(9) == nil {
			t.Fatal("forged bridge accepted")
		}
	}
	if p.ValidateEpochEvidence(8) == nil {
		t.Fatal("future completion accepted")
	}
}
