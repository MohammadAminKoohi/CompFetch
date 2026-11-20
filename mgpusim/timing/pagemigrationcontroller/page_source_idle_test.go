package pagemigrationcontroller

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP10KSourceLifetimeIncludesOwnTrafficExcludesUnrelatedBus(t *testing.T) {
	e := sim.NewSerialEngine()
	p := NewPageMigrationController("SelectiveSource", e, nil, nil)
	pt := vm.NewPageTable(12)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if m.EnablePhysicalQuiescence(func() bool { return true }) != nil || m.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil || m.EnablePageSelective(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
		t.Fatal("controlled cold selection")
	}
	p.Epochs = m
	producer := sim.NewLimitNumMsgPort(nil, 8, "UnrelatedProducer")
	receiver := sim.NewLimitNumMsgPort(nil, 8, "NativeMemory")
	link := sim.NewDirectConnection("SelectiveSharedMemory", e, sim.GHz)
	for _, port := range []sim.Port{p.localMemPort, producer, receiver} {
		link.PlugIn(port, 8)
	}
	b := mem.WriteReqBuilder{}.WithSrc(producer).WithDst(receiver).WithAddress(0x400002000).WithData([]byte{9}).Build()
	if producer.Send(b) != nil {
		t.Fatal("accepted B sender packet")
	}
	if !p.SourcePhysicalIdle() {
		t.Fatal("unrelated queued B traffic prevents source-PMC isolation; endpoint lifetime was incorrectly global")
	}
	own := mem.ReadReqBuilder{}.WithSrc(p.localMemPort).WithDst(receiver).WithAddress(0x100001000).WithByteSize(64).Build()
	if p.localMemPort.Send(own) != nil || p.SourcePhysicalIdle() {
		t.Fatal("real source-PMC physical read omitted")
	}
}
