package cp

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP10KDMAEndpointRetiresOwnRequestsWithoutWaitingForB(t *testing.T) {
	e := sim.NewSerialEngine()
	own := sim.NewLimitNumMsgPort(nil, 8, "DMAEndpoint")
	control := sim.NewLimitNumMsgPort(nil, 8, "DMAControl")
	b := sim.NewLimitNumMsgPort(nil, 8, "GPUProducer")
	memory := sim.NewLimitNumMsgPort(nil, 8, "SharedMemory")
	cp := sim.NewLimitNumMsgPort(nil, 8, "CommandProcessor")
	bus := sim.NewDirectConnection("MemoryBus", e, sim.GHz)
	for _, p := range []sim.Port{own, b, memory} {
		bus.PlugIn(p, 8)
	}
	link := sim.NewDirectConnection("DMAControlBus", e, sim.GHz)
	link.PlugIn(control, 8)
	link.PlugIn(cp, 8)
	dma := &DMAEngine{ToMem: own, ToCP: control}
	unrelated := mem.ReadReqBuilder{}.WithSrc(b).WithDst(memory).WithAddress(0x400002000).WithByteSize(64).Build()
	if b.Send(unrelated) != nil {
		t.Fatal("real B sender")
	}
	idle := func() bool {
		if q, ok := interface{}(dma).(interface{ PhysicalEndpointIdle() bool }); ok {
			return q.PhysicalEndpointIdle()
		}
		return dma.PhysicalIdle()
	}
	if !idle() {
		t.Fatal("DMA certificate incorrectly waits for unrelated GPU memory traffic on shared bus")
	}
	req := mem.WriteReqBuilder{}.WithSrc(own).WithDst(memory).WithAddress(0x100001000).WithData([]byte{7}).Build()
	if own.Send(req) != nil || idle() {
		t.Fatal("own accepted DMA physical packet omitted")
	}
}
