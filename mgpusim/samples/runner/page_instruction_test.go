package runner

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

type pageInstructionHook struct{ f func(sim.HookCtx) }

func (h *pageInstructionHook) Func(c sim.HookCtx) { h.f(c) }

// Real virtual instruction cache -> AT -> TLB -> RDMA/cache/DRAM and real
// four-GPU PMC migration. The cache's accepted A MSHR is kept, not reset.
func TestP10KNativeInstructionMSHRSurvivesIsolation(t *testing.T) {
	p := MakeR9NanoBuilder().WithNumGPU(4).Build()
	d := p.Driver
	c := d.Init()
	a := d.AllocateUnifiedMemoryOnGPU(c, 4096, 1)
	b := d.AllocateUnifiedMemoryOnGPU(c, 4096, 4)
	data := bytes.Repeat([]byte{77}, 4096)
	bdata := bytes.Repeat([]byte{18}, 4096)
	q := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(q, a, data)
	d.EnqueueMemCopyH2D(q, b, bdata)
	d.TickLater(0)
	if e := p.RunChecked(); e != nil {
		t.Fatal(e)
	}
	v := vm.DefaultDemandVisibilityConfig(4)
	v.UnifiedEpochs = true
	if p.EnableDemandVisibility(v) != nil || p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)) != nil || p.EnablePageSelective() != nil {
		t.Fatal("cold native configuration")
	}
	for _, va := range []uint64{uint64(a), uint64(b)} {
		if _, e := p.DemandVisibility.RegisterPage(c.ProcessID(), va, true); e != nil {
			t.Fatal(e)
		}
	}
	mm := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if e := mm.EnablePageActions(c.ProcessID(), 8); e != nil {
		t.Fatal(e)
	}
	ic := p.GPUs[1].L1ICaches[0].(sim.Component)
	client := sim.NewLimitNumMsgPort(nil, 16, "InstructionClient")
	actions := sim.NewLimitNumMsgPort(nil, 8, "InstructionMigration")
	l := sim.NewDirectConnection("InstructionInput", p.Engine, sim.GHz)
	l.PlugIn(client, 16)
	l.PlugIn(ic.GetPortByName("Top"), 16)
	l2 := sim.NewDirectConnection("InstructionAction", p.Engine, sim.GHz)
	l2.PlugIn(actions, 8)
	l2.PlugIn(mm.GetPortByName("PageActions"), 8)
	run := func() {
		if e := p.RunChecked(); e != nil {
			t.Fatal(e)
		}
	}
	send := func(va uint64) *mem.ReadReq {
		r := mem.ReadReqBuilder{}.WithSrc(client).WithDst(ic.GetPortByName("Top")).WithPID(c.ProcessID()).WithAddress(va).WithByteSize(64).WithSendTime(sim.GHz.NextTick(p.Engine.CurrentTime())).Build()
		if client.Send(r) != nil {
			t.Fatal("virtual send")
		}
		return r
	}
	warm := send(uint64(b))
	run()
	if r, ok := client.Retrieve(p.Engine.CurrentTime()).(*mem.DataReadyRsp); !ok || r.RespondTo != warm.ID || !bytes.Equal(r.Data, bdata[:64]) {
		t.Fatal("warm B")
	}
	page, binding, _ := d.InspectBinding(c.ProcessID(), uint64(a))
	action := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "InstructionPageMove", Src: actions, Dst: mm.GetPortByName("PageActions")}, DecisionID: "ControlledInstructionMove", PredictionRequestID: "controlled-not-policy", EventID: 1, PID: c.ProcessID(), VAddr: uint64(a), Requester: 2, Destination: 3, Owner: 1, Expected: binding, Kind: "migrate"}
	started := false
	// Admit the move when the old virtual miss has actually left the cache.
	// The original cache MSHR and downstream logical root must survive the cut.
	ic.GetPortByName("Bottom").AcceptHook(&pageInstructionHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend && !started {
			if r, ok := h.Item.(mem.AccessReq); ok && r.GetAddress() == uint64(a) {
				started = true
				action.SendTime = p.Engine.CurrentTime()
				if actions.Send(action) != nil {
					t.Fatal("native action")
				}
			}
		}
	}})
	var rb *mem.ReadReq
	d.AcceptHook(&pageInstructionHook{func(h sim.HookCtx) {
		if h.Pos == vm.HookMigrationEpoch {
			s := h.Item.(vm.MigrationSnapshot)
			if s.Stage == "reserved" && rb == nil {
				rb = send(uint64(b))
			}
		}
	}})
	old := send(uint64(a))
	run()
	r, ok := actions.Retrieve(p.Engine.CurrentTime()).(*vm.PageActionRsp)
	if !ok || r.Failure != "" || r.Epoch == nil || !r.Epoch.PageSelective || !r.Epoch.SourceReleased || r.Epoch.Bytes != 4096 {
		t.Fatal("native copy", r)
	}
	seen := map[string]bool{}
	for m := client.Retrieve(p.Engine.CurrentTime()); m != nil; m = client.Retrieve(p.Engine.CurrentTime()) {
		z, ok := m.(*mem.DataReadyRsp)
		if !ok || seen[z.RespondTo] {
			t.Fatal("logical completion", m)
		}
		seen[z.RespondTo] = true
		expected := data[:64]
		if z.RespondTo == rb.ID {
			expected = bdata[:64]
		}
		if !bytes.Equal(z.Data, expected) {
			t.Fatal("actual returned bytes")
		}
	}
	if !seen[old.ID] || !seen[rb.ID] || len(seen) != 2 {
		t.Fatal("original A root or B root lost")
	}
	now, gen, ok := d.InspectBinding(c.ProcessID(), uint64(a))
	if !ok || now.DeviceID != 3 || now.PAddr == page.PAddr || gen.Allocation != binding.Allocation || gen.Version != binding.Version+1 {
		t.Fatal("native identity")
	}
	check := send(uint64(a))
	run()
	if z, ok := client.Retrieve(p.Engine.CurrentTime()).(*mem.DataReadyRsp); !ok || z.RespondTo != check.ID || !bytes.Equal(z.Data, data[:64]) {
		t.Fatal("committed A cache data")
	}
}
