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
	u := p.GPUs[0].CUs[0].(*cu.ComputeUnit)
	q := mem.ReadReqBuilder{}.WithSrc(port).WithPID(ctx.ProcessID()).WithAddress(uint64(va)).WithByteSize(64).Build()
	old := q.ID
	port.InvokeHook(sim.HookCtx{Pos: sim.HookPosPortMsgSend, Item: q})
	// Native retry now preserves the old attempt and explicitly links a new one.
	retry := *q
	retry.RetryOf = old
	retry.ID = sim.GetIDGenerator().Generate()
	q = &retry
	u.InFlightVectorMemAccess = []cu.VectorMemAccessInfo{{Read: q}}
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

// A current-ID receipt whose native operation is still shadowed is not accepted
// by the CU. This was incorrectly treated as completion before the P10B repair.
func TestP10BShadowedReceiptIsNotCompletion(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	va := p.Driver.AllocateMemory(ctx, 4096)
	m := watch(p, ctx.ProcessID())
	var buf bytes.Buffer
	collector, err := lt.Attach(p, lt.Config{Enabled: true, DemandCompletions: true, MaxRecords: 100, MaxLinks: 1000, Writer: &buf})
	if err != nil {
		t.Fatal(err)
	}
	u := p.GPUs[0].CUs[0].(*cu.ComputeUnit)
	port := u.ToVectorMem.(*sim.LimitNumMsgPort)
	req := mem.ReadReqBuilder{}.WithSrc(port).WithPID(ctx.ProcessID()).WithAddress(uint64(va)).WithByteSize(64).Build()
	port.InvokeHook(sim.HookCtx{Pos: sim.HookPosPortMsgSend, Item: req})
	rsp := mem.DataReadyRspBuilder{}.WithRspTo(req.ID).WithData(make([]byte, 64)).Build()
	if port.Recv(rsp) != nil {
		t.Fatal("receipt")
	}
	port.Retrieve(0)
	if m.Requests[req.ID].Completions != 0 || m.DiscardedCUResponses != 1 {
		t.Fatal("native CU would reject shadowed receipt")
	}
	u.InFlightVectorMemAccess = []cu.VectorMemAccessInfo{{Read: req}}
	if port.Recv(rsp) != nil {
		t.Fatal("receipt")
	}
	port.Retrieve(0)
	summary, err := collector.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if m.Requests[req.ID].Completions != 1 || summary.RecordedCounts["demand_complete"] != 1 || summary.SupersededReceipts != 1 {
		t.Fatal("accepted completion or rejected receipt miscounted")
	}
}
