package driver

import (
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"testing"
)

// Controlled ACK identities, not performance evidence. No fake ACK is used in
// native fixtures. A matched ACK alone is deliberately insufficient to clean.
func TestP10IFlushJoinAndPhysicalRetirement(t *testing.T) {
	engine := sim.NewSerialEngine()
	d := MakeBuilder().WithEngine(engine).WithLog2PageSize(12).Build("Driver")
	ready := false
	x := &dmaOrdering{ready: func() bool { return ready }}
	d.dmaOrdering = x
	q := d.CreateCommandQueue(d.Init())
	cmd := &MemCopyD2HCommand{ID: "read"}
	q.Enqueue(cmd)
	x.stats.Activity = 7
	g := &dmaFlush{cmd: cmd, queue: q, generation: 7, expected: map[string]*protocol.FlushReq{}}
	x.group = g
	ports := make([]sim.Port, 4)
	for i := range ports {
		ports[i] = sim.NewLimitNumMsgPort(d, 16, "Participant")
		r := protocol.NewFlushReq(0, d.gpuPort, ports[i])
		g.expected[r.ID] = r
		cmd.AddReq(r)
	}
	var requests []*protocol.FlushReq
	for _, r := range g.expected {
		requests = append(requests, r)
	}
	m := &defaultMemoryCopyMiddleware{driver: d}
	ack := func(r *protocol.FlushReq, src sim.Port) {
		rsp := sim.GeneralRspBuilder{}.WithSrc(src).WithDst(d.gpuPort).WithOriginalReq(r).Build()
		m.processOrderedFlushACK(0, rsp)
	}
	ack(requests[0], ports[(indexPort(ports, requests[0].Dst)+1)%4])
	if len(g.expected) != 4 {
		t.Fatal("wrong source advanced")
	}
	fake := *requests[0]
	ack(&fake, fake.Dst)
	if len(g.expected) != 4 {
		t.Fatal("copied request advanced")
	}
	for _, r := range requests {
		ack(r, r.Dst)
	}
	ack(requests[0], requests[0].Dst)
	if x.stats.FlushACKs != 4 || x.stats.RejectedACKs != 3 || x.group == nil || x.clean == 7 {
		t.Fatal("ACK-only certificate", x)
	}
	// Pending physical descendants/backpressure keep the proof false. Changing
	// the producer generation invalidates the entire cut rather than clearing.
	ready = true
	d.NoteCacheActivity()
	m.finishOrderedFlush(0)
	if x.err == nil || x.group == nil || x.clean == x.stats.Activity {
		t.Fatal("changed producer incorrectly certified")
	}
}
func indexPort(ps []sim.Port, p sim.Port) int {
	for i, q := range ps {
		if p == q {
			return i
		}
	}
	panic("port")
}
