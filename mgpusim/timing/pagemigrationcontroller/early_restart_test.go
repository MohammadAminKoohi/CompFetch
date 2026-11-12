package pagemigrationcontroller

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Source-idle inspection must include every source-PMC send/response while not
// treating B's queued traffic on the shared memory bus as an unfinished pull.
// This is a transport inspector test, not a retirement or copy certificate.
func TestP10GSourceIdleExcludesUnrelatedTransport(t *testing.T) {
	e := sim.NewSerialEngine()
	p := NewPageMigrationController("Source", e, nil, nil)
	pt := vm.NewPageTable(12)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if m.EnablePhysicalQuiescence(func() bool { return true }) != nil || m.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil ||
		m.EnableEarlyRestart(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
		t.Fatal("cold controlled mode selection")
	}
	p.Epochs = m
	a, b := sim.NewLimitNumMsgPort(nil, 8, "UnrelatedSender"), sim.NewLimitNumMsgPort(nil, 8, "MemoryReceiver")
	c := sim.NewDirectConnection("SharedMemoryBus", e, sim.GHz)
	c.PlugIn(p.localMemPort, 8)
	c.PlugIn(a, 8)
	c.PlugIn(b, 8)
	q := mem.ReadReqBuilder{}.WithSrc(a).WithDst(b).WithAddress(0x400002000).WithByteSize(64).Build()
	if a.Send(q) != nil {
		t.Fatal("B send")
	}
	if !p.SourcePhysicalIdle() {
		t.Fatal("unrelated B sender queue incorrectly counted as a source-PMC descendant")
	}
	// The same transport must still exclude every queued message involving PMC.
	own := mem.ReadReqBuilder{}.WithSrc(p.localMemPort).WithDst(b).WithAddress(0x100001000).WithByteSize(64).Build()
	if p.localMemPort.Send(own) != nil || p.SourcePhysicalIdle() {
		t.Fatal("own queued physical source read was ignored")
	}
}
