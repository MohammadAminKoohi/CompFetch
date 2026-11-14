package libra

import (
	"bytes"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Identical CONTROLLED actions, data, placement and B requests across protocols.
// This separates native overhead/cache disruption from online policy feedback.
// It is neither a policy-generated migration nor application timing evidence.
func TestP10KMatchedNativeActionsPreserveUnrelatedCache(t *testing.T) {
	for _, mode := range []string{"global", "early", "selective"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixtureGPUs(t, true, 4)
			b := f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 4)
			q := f.p.Driver.CreateCommandQueue(f.ctx)
			f.p.Driver.EnqueueMemCopyH2D(q, b, pattern(1))
			f.p.Driver.TickLater(f.p.Engine.CurrentTime())
			f.run()
			v := vm.DefaultDemandVisibilityConfig(4)
			v.UnifiedEpochs = true
			if f.p.EnableDemandVisibility(v) != nil || f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)) != nil || f.p.EnableMigrationLifecycle() != nil {
				t.Fatal("cold native lifecycle")
			}
			if mode == "early" {
				if e := f.p.EnableEarlyRestart(); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "selective" {
				if e := f.p.EnablePageSelective(); e != nil {
					t.Fatal(e)
				}
			}
			if f.p.MigrationEpochs.EnableRestartOverlap() != nil {
				t.Fatal("restart option")
			}
			for _, a := range []uint64{uint64(f.addr), uint64(b)} {
				if _, e := f.p.DemandVisibility.RegisterPage(f.pid, a, true); e != nil {
					t.Fatal(e)
				}
			}
			mm := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
			if e := mm.EnablePageActions(f.pid, 16); e != nil {
				t.Fatal(e)
			}
			client := sim.NewLimitNumMsgPort(mm, 8, "MatchedNativeClient")
			link := sim.NewDirectConnection("MatchedNativeActions", f.p.Engine, sim.GHz)
			link.PlugIn(client, 8)
			link.PlugIn(mm.GetPortByName("PageActions"), 8)
			memoryPorts := map[string]bool{}
			for _, g := range f.p.GPUs {
				for _, c := range g.MemControllers {
					memoryPorts[c.(sim.Component).GetPortByName("Top").Name()] = true
				}
			}
			bp, _, _ := f.p.Driver.InspectBinding(f.pid, uint64(b))
			warm := p3Issue(f, 4, 1, b, 0, f.now()+1)
			f.run()
			f.verifyOp(warm)
			for step, dest := range []uint64{2, 3, 1} {
				page, binding, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
				id := fmt.Sprintf("matched-controlled-%d", step)
				r := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: id, Src: client, Dst: mm.GetPortByName("PageActions")}, DecisionID: id, PredictionRequestID: "controlled-not-policy", EventID: uint64(step + 1), PID: f.pid, VAddr: uint64(f.addr), Requester: dest, Destination: dest, Owner: page.DeviceID, Expected: binding, Kind: "migrate"}
				f.schedule(f.now()+1, func() {
					r.SendTime = f.p.Engine.CurrentTime()
					if client.Send(r) != nil {
						t.Fatal("native admission")
					}
				})
				f.run()
				ack, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
				if !ok || ack.Failure != "" || ack.Epoch == nil || !ack.Epoch.SourceRetired || !ack.Epoch.SourceReleased || ack.Epoch.Bytes != 4096 {
					t.Fatal("full native outcome", ack)
				}
				s := ack.Epoch
				f.readPage(int(dest), pattern(1))
				start := len(f.r.Events)
				op := p3Issue(f, 4, 1, b, 0, f.now()+1)
				f.run()
				f.verifyOp(op)
				if !bytes.Equal(op.Received, pattern(1)[:64]) {
					t.Fatal("unrelated B changed")
				}
				reads := 0
				for _, e := range f.r.Events[start:] {
					if e.Action == "retrieve" && e.Type == "*mem.ReadReq" && e.Address == bp.PAddr && memoryPorts[e.Port] {
						reads++
					}
				}
				if mode == "selective" && reads != 0 {
					t.Fatal("page A control forced B DRAM refetch", reads)
				}
				if mode != "selective" && reads == 0 {
					t.Fatal("reference global reset did not exercise B refetch")
				}
				t.Logf("controlled mode=%s step=%d native_epoch_ns=%.0f pre_copy_ns=%.0f copy_ns=%.0f B_original_request=%s B_DRAM_refetches=%d", mode, step, (s.Times["complete"]-s.Times["admitted"])*1e9, (s.Times["copy_started"]-s.Times["reserved"])*1e9, (s.Times["copy_complete"]-s.Times["copy_started"])*1e9, op.req.Meta().ID, reads)
			}
		})
	}
}
