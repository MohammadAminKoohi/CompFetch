package trace

import (
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func nativeProof(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1})
	m, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	k, e := m.Begin(1, 4096, 2, "root", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.BindProtocol(k, "actual-mmu-driver-request"); e != nil {
		t.Fatal(e)
	}
	s := m.Active()
	if e = s.ValidateEvidence(0); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(s)
	return map[string]json.RawMessage{"migration": b, "mapping_identity": json.RawMessage(`{"Allocation":1,"Version":1}`)}
}

func TestP7CStrictNativeProofFields(t *testing.T) {
	if e := requiredMigrationFields(nativeProof(t)); e != nil {
		t.Fatal(e)
	}
	for _, part := range []string{"Source", "Committed", "Token", "mapping_identity", "migration"} {
		for _, kind := range []string{"missing", "null"} {
			t.Run(part+"/"+kind, func(t *testing.T) {
				fields := nativeProof(t)
				if part == "mapping_identity" || part == "migration" {
					if kind == "missing" {
						return
					} // These are independently optional record fields.
					fields[part] = json.RawMessage(`null`)
				} else {
					var root map[string]json.RawMessage
					_ = json.Unmarshal(fields["migration"], &root)
					var nested map[string]json.RawMessage
					_ = json.Unmarshal(root[part], &nested)
					key := "IsPinned"
					if part == "Token" {
						key = "SourcePA"
					}
					if kind == "missing" {
						delete(nested, key)
					} else {
						nested[key] = json.RawMessage(`null`)
					}
					root[part], _ = json.Marshal(nested)
					fields["migration"], _ = json.Marshal(root)
				}
				if e := requiredMigrationFields(fields); e == nil {
					t.Fatal("accepted omitted/null mandatory native evidence")
				}
			})
		}
	}
	for _, key := range []string{"Bytes", "Failure", "SourceRetained", "Times", "ProtocolRequestID", "Stage"} {
		t.Run(key, func(t *testing.T) {
			fields := nativeProof(t)
			var root map[string]json.RawMessage
			_ = json.Unmarshal(fields["migration"], &root)
			root[key] = json.RawMessage(`null`)
			fields["migration"], _ = json.Marshal(root)
			if requiredMigrationFields(fields) == nil {
				t.Fatal("accepted null mandatory epoch field")
			}
		})
	}
}
