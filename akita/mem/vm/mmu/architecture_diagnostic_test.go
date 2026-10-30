package mmu

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Exercise the real missing-global-page path, without installing a fake mapping
// or interpreting allocation absence as a remote far fault.
func TestArchitectureGlobalAbsentDiagnostic(t *testing.T) {
	got := architectureMissingPagePanic()
	if got != "page not found" {
		t.Fatalf("re-audit global allocation failure behavior: panic=%v", got)
	}
	t.Log("global page absent => panic(page not found); allocation/fault service NOT IMPLEMENTED")
}

func architectureMissingPagePanic() (failure interface{}) {
	defer func() { failure = recover() }()
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(vm.NewPageTable(12)).Build("ArchitectureMissing")
	r := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).WithDeviceID(2).Build()
	m.walkingTranslations = []transaction{{req: r}}
	m.finalizePageWalk(1, 0)
	return nil
}
