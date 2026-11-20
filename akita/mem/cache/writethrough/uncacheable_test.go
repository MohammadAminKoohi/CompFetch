package writethrough

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Native component test: actual cache pipeline, storage, timed controller and
// connection backpressure. The four-GPU integration separately uses real DRAM.
func TestP10MUncacheableCoalescingAndBackpressure(t *testing.T) {
	e := sim.NewSerialEngine()
	dram := idealmemcontroller.MakeBuilder().WithEngine(e).WithNewStorage(4096).Build("Memory")
	port := dram.GetPortByName("Top")
	c := NewBuilder().WithEngine(e).WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: port}).Build("DataCache")
	link := sim.NewDirectConnection("NativeLink", e, sim.GHz)
	client := sim.NewLimitNumMsgPort(c, 1, "Client")
	for _, p := range []sim.Port{client, c.topPort, c.bottomPort, port} {
		link.PlugIn(p, 1)
	}
	if err := c.SetUncacheableModule(port); err != nil {
		t.Fatal(err)
	}
	physicalReads := 0
	port.AcceptHook(&uncachedHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if _, ok := h.Item.(*mem.ReadReq); ok {
				physicalReads++
			}
		}
	}})
	data := make([]byte, 64)
	for i := range data {
		data[i] = byte(i + 1)
	}
	if err := dram.Storage.Write(256, data); err != nil {
		t.Fatal(err)
	}
	reads := []*mem.ReadReq{
		mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(256).WithByteSize(4).CanWaitForCoalesce().Build(),
		mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(260).WithByteSize(4).Build(),
	}
	for _, r := range reads {
		if err := c.topPort.Recv(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	// First response fills the one-slot client. The second must remain losslessly
	// retained by the actual cache/connection until space is explicitly available.
	seen := map[string]bool{}
	for len(seen) < 2 {
		msg := client.Retrieve(e.CurrentTime())
		r, ok := msg.(*mem.DataReadyRsp)
		if !ok {
			t.Fatal("missing actual response", msg)
		}
		if seen[r.RespondTo] {
			t.Fatal("duplicate", r.RespondTo)
		}
		seen[r.RespondTo] = true
		off := 0
		if r.RespondTo == reads[1].ID {
			off = 4
		} else if r.RespondTo != reads[0].ID {
			t.Fatal("wrong identity")
		}
		if !bytes.Equal(r.Data, data[off:off+4]) {
			t.Fatal("wrong original bytes")
		}
		if err := e.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if physicalReads != 1 {
		t.Fatal("same-wave coalescing changed", physicalReads)
	}
	if !c.PhysicalIdle() {
		t.Fatal("retained uncompleted reference")
	}
	if c.directory.Lookup(0, 256) != nil || c.mshr.Query(0, 256) != nil {
		t.Fatal("remote retained directory/MSHR")
	}
	// A subsequent independent read must perform a new real controller access.
	if err := dram.Storage.Write(256, []byte{91, 92, 93, 94}); err != nil {
		t.Fatal(err)
	}
	q := mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(256).WithByteSize(4).Build()
	q.RecvTime = e.CurrentTime()
	if err := c.topPort.Recv(q); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	r := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp)
	if physicalReads != 2 {
		t.Fatal("missing independent remote service", physicalReads)
	}
	if r.RespondTo != q.ID || !bytes.Equal(r.Data, []byte{91, 92, 93, 94}) {
		t.Fatal("stale remote retention")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if !c.PhysicalIdle() {
		t.Fatal("not empty")
	}
}

type uncachedHook struct{ f func(sim.HookCtx) }

func (h *uncachedHook) Func(c sim.HookCtx) { h.f(c) }
