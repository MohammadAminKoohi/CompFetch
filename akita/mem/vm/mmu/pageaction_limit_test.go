package mmu

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// This limit is retained host-side operation identity storage. Increasing it
// must not enlarge native ports/response queues or weaken cold setup guards.
func TestP10AActionLedgerCapacity(t *testing.T) {
	for _, limit := range []int{256, 4096, vm.MaxPageActionHistory, vm.MaxPageActionHistory + 1} {
		pt := vm.NewPageTable(12)
		m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("BoundedActions")
		e, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
		if err != nil {
			t.Fatal(err)
		}
		m.Epochs = e
		err = m.EnablePageActions(1, limit)
		if limit > vm.MaxPageActionHistory {
			if err == nil {
				t.Fatal("unbounded action history accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal("valid finite identity ledger rejected", limit, err)
		}
		if m.actionLimit != limit {
			t.Fatal("wrong ledger limit")
		}
		if m.EnablePageActions(1, limit) == nil {
			t.Fatal("warm/repeated endpoint setup accepted")
		}
	}
}
