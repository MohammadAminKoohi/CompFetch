package runner

import (
	"bytes"
	"testing"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// A cancelled translation can leave its VIRTUAL instruction-cache parent
// waiting for a response. It is not an old physical reference. The native
// final invalidation must cancel that child, retaining the logical retry.
func TestP10JVirtualInstructionParentPhysicalDrain(t *testing.T) {
	p := MakeR9NanoBuilder().WithNumGPU(2).Build()
	d := p.Driver
	c := d.Init()
	d.SelectGPU(c, 1)
	va := d.AllocateMemory(c, 4096)
	if err := p.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); err != nil {
		t.Fatal(err)
	}
	if err := p.EnablePhysicalQuiescence(); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 64)
	for i := range data {
		data[i] = byte(i + 1)
	}
	q := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(q, va, data)
	d.TickLater(p.Engine.CurrentTime())
	if err := p.RunChecked(); err != nil {
		t.Fatal(err)
	}
	ic := p.GPUs[0].L1ICaches[0].(interface {
		sim.Component
		PhysicalIdle() bool
	})
	var at sim.Component
	for _, pt := range p.GPUs[0].CommandProcessor.AddressTranslators {
		if pt.Component().Name() == "GPU[1].SA[0].L1IAddrTrans" {
			at = pt.Component()
			break
		}
	}
	if at == nil {
		t.Fatal("native virtual-cache/AT path missing")
	}
	client := sim.NewLimitNumMsgPort(nil, 16, "RetainedLogicalClient")
	ctrl := sim.NewLimitNumMsgPort(nil, 16, "NativeControlClient")
	top := sim.NewDirectConnection("VirtualInput", p.Engine, sim.GHz)
	top.PlugIn(client, 16)
	top.PlugIn(ic.GetPortByName("Top"), 16)
	control := sim.NewDirectConnection("Control", p.Engine, sim.GHz)
	control.PlugIn(ctrl, 16)
	control.PlugIn(ic.GetPortByName("Control"), 16)
	control.PlugIn(at.GetPortByName("Control"), 16)
	run := func() {
		if err := p.RunChecked(); err != nil {
			t.Fatal(err)
		}
	}
	stop := mem.ControlMsgBuilder{}.WithSrc(ctrl).WithDst(at.GetPortByName("Control")).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).ToDiscardTransactions().Build()
	stop.DrainPhysical = true
	stop.Correlate = true
	if ctrl.Send(stop) != nil {
		t.Fatal("native AT closure send")
	}
	run()
	if ack, ok := ctrl.Retrieve(p.Engine.CurrentTime()).(*mem.ControlMsg); !ok || ack.RespondTo != stop.ID {
		t.Fatal("AT closure ACK")
	}
	old := mem.ReadReqBuilder{}.WithSrc(client).WithDst(ic.GetPortByName("Top")).WithPID(c.ProcessID()).WithAddress(uint64(va)).WithByteSize(64).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).Build()
	if client.Send(old) != nil {
		t.Fatal("virtual instruction miss")
	}
	run()
	if client.Peek() != nil || ic.PhysicalIdle() || !at.(interface{ PhysicalIdle() bool }).PhysicalIdle() {
		t.Fatal("missing cancelled-translation parent counterexample")
	}
	if !p.MigrationEpochs.PhysicalTrafficIdle() {
		t.Fatal("physical drain incorrectly waits for a virtual instruction parent whose AT is closed")
	}
	natural, err := p.physicalIdleCheck(true)
	if err != nil || natural() {
		t.Fatal("ordinary DMA incorrectly treats a live virtual parent as retired", err)
	}
	if ic.(interface{ MigrationCleanCut() bool }).MigrationCleanCut() {
		t.Fatal("virtual parent incorrectly certifies the final isolation cut")
	}
	// Only the existing final discard/invalidation, followed by actual native
	// restart, permits the retained logical parent to retry. No response is forged.
	f := cache.FlushReqBuilder{}.WithSrc(ctrl).WithDst(ic.GetPortByName("Control")).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).DiscardInflight().InvalidateAllCacheLines().PauseAfterFlushing().Build()
	if ctrl.Send(f) != nil {
		t.Fatal("native final flush")
	}
	run()
	if ack, ok := ctrl.Retrieve(p.Engine.CurrentTime()).(*cache.FlushRsp); !ok || ack.RspTo != f.ID {
		t.Fatal("final flush ACK")
	}
	restart := cache.RestartReqBuilder{}.WithSrc(ctrl).WithDst(ic.GetPortByName("Control")).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).Build()
	restart.Correlate = true
	if ctrl.Send(restart) != nil {
		t.Fatal("cache restart")
	}
	run()
	if ack, ok := ctrl.Retrieve(p.Engine.CurrentTime()).(*cache.RestartRsp); !ok || ack.RspTo != restart.ID {
		t.Fatal("cache restart ACK")
	}
	r := mem.ControlMsgBuilder{}.WithSrc(ctrl).WithDst(at.GetPortByName("Control")).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).ToRestart().Build()
	r.Correlate = true
	if ctrl.Send(r) != nil {
		t.Fatal("AT restart")
	}
	run()
	if ack, ok := ctrl.Retrieve(p.Engine.CurrentTime()).(*mem.ControlMsg); !ok || ack.RespondTo != r.ID {
		t.Fatal("AT restart ACK")
	}
	retry := mem.ReadReqBuilder{}.WithSrc(client).WithDst(ic.GetPortByName("Top")).WithPID(c.ProcessID()).WithAddress(uint64(va)).WithByteSize(64).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).Build()
	retry.RetryOf = old.ID
	if client.Send(retry) != nil {
		t.Fatal("retained logical retry")
	}
	run()
	if ack, ok := client.Retrieve(p.Engine.CurrentTime()).(*mem.DataReadyRsp); !ok || ack.RespondTo != retry.ID || !bytes.Equal(ack.Data, data) || client.Peek() != nil {
		t.Fatal("retry data/identity/exactly-once completion")
	}
	if !ic.PhysicalIdle() || !p.MigrationEpochs.PhysicalTrafficIdle() {
		t.Fatal("retry left outstanding work")
	}
}
