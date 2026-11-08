package main

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	"testing"
)

// Observation-only unit test: the real workload counterexample is preserved
// separately. These are CU port receipts, not a GPU workload or physical copy.
func TestP9ISupersededCUReceiptIsNotLogicalCompletion(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	va := p.Driver.AllocateMemory(ctx, 4096)
	m := watch(p, ctx.ProcessID())
	var trace bytes.Buffer
	c, err := lt.Attach(p, lt.Config{Enabled: true, DemandCompletions: true, MaxRecords: 1000, MaxLinks: 10000, Writer: &trace})
	if err != nil {
		t.Fatal(err)
	}
	port := p.GPUs[0].CUs[0].(*cu.ComputeUnit).ToVectorMem.(*sim.LimitNumMsgPort)
	q := mem.ReadReqBuilder{}.WithSrc(port).WithPID(ctx.ProcessID()).WithAddress(uint64(va)).WithByteSize(64).Build()
	old := q.ID
	port.InvokeHook(sim.HookCtx{Pos: sim.HookPosPortMsgSend, Item: q})
	// Native CU shadow retry reuses the same request object with a fresh ID.
	q.ID = sim.GetIDGenerator().Generate()
	port.InvokeHook(sim.HookCtx{Pos: sim.HookPosPortMsgSend, Item: q})
	oldRsp := mem.DataReadyRspBuilder{}.WithRspTo(old).WithData(make([]byte, 64)).Build()
	if port.Recv(oldRsp) != nil {
		t.Fatal("receive")
	}
	port.Retrieve(0)
	if m.Requests[old].Completions != 0 {
		t.Fatal("discarded old receipt became a second logical completion")
	}
	current := mem.DataReadyRspBuilder{}.WithRspTo(q.ID).WithData(make([]byte, 64)).Build()
	if port.Recv(current) != nil {
		t.Fatal("receive")
	}
	port.Retrieve(0)
	if m.Requests[q.ID].Completions != 1 || m.Requests[q.ID].Replaces != old {
		t.Fatal("logical retry lost")
	}
	sum, err := c.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if sum.SupersededReceipts != 1 || sum.RecordedCounts["demand_complete"] != 1 || m.DiscardedCUResponses != 1 {
		t.Fatal("trace counted stale receipt", sum, m.DiscardedCUResponses)
	}
	if err := lt.Read(bytes.NewReader(trace.Bytes()), nil); err != nil {
		t.Fatal(err)
	}
}
