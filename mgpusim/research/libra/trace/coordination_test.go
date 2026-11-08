package trace

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

// Policy source identity belongs to the original CU root, not physical target.
// No new trace format or fabricated origin is needed: Validator already checks
// GPU/CU/PID/path against the mandatory observed demand root.
func TestP9GCoordinatedEpochSource(t *testing.T) {
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
	m, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if e != nil {
		t.Fatal(e)
	}
	token, e := m.Begin(1, 4096, 3, "native-selected-action", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.BindAction(token, "controlled-ppc-original"); e != nil {
		t.Fatal(e)
	}
	if e = m.BindProtocol(token, "native-mmu-driver"); e != nil {
		t.Fatal(e)
	}
	root := valid()
	root.GPU = 2
	root.CUName = "GPU[2].SA[0].CU[0]"
	root.Component = root.CUName + ".ToVectorMem"
	// The prediction root may concern another page; the epoch still preserves it.
	root.VA = 8192
	root.VPN = 2
	r := root
	r.SchemaVersion = 3
	r.EventID = 2
	r.RequestID = token.RequestID
	r.Type = "migration_epoch"
	r.Class = "policy_single_migration_epoch"
	r.Component = "MMU"
	r.VA = 4096
	r.VPN = 1
	r.RelatedID = &token.RequestID
	r.Migration = m.Active()
	_, binding, _ := vm.LookupPageBinding(pt, 1, 4096)
	r.Mapping = &binding
	owner := uint64(1)
	pa := uint64(8192)
	r.OwnerBefore = &owner
	r.PhysicalAddress = &pa
	v := NewValidator()
	if e = v.Process(root); e != nil {
		t.Fatal(e)
	}
	if e = v.Process(r); e != nil {
		t.Fatal("valid original requester2/selected owner3 rejected", e)
	}
	for _, part := range []string{"gpu", "cu", "pid", "root", "stock_classification"} {
		t.Run(part, func(t *testing.T) {
			bad := r
			switch part {
			case "gpu":
				bad.GPU = 3
				bad.CUName = "GPU[3].SA[0].CU[0]"
			case "cu":
				bad.CU = 4
				bad.CUName = "GPU[2].SA[1].CU[0]"
			case "pid":
				bad.PID = 2
			case "root":
				bad.RootID = "unobserved"
			case "stock_classification":
				copy := *r.Migration
				copy.ActionID = ""
				bad.Migration = &copy
				bad.Class = "stock_single_demand_migration_epoch"
			}
			v := NewValidator()
			if e = v.Process(root); e != nil {
				t.Fatal(e)
			}
			if e = v.Process(bad); e == nil {
				t.Fatal(fmt.Sprintf("accepted corrupted %s", part))
			}
		})
	}
}
