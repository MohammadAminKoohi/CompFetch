package libra

import (
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

// Controlled native-service test, not a policy/workload result. Real CU memory
// traffic, GPU dirty caches, four CP/RDMA participants and PMC writes are used;
// only the physical action request is supplied by this isolated fixture.
func TestP9FFourGPUNativeMigration(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		t.Run(fmt.Sprintf("dirty=%v", dirty), func(t *testing.T) {
			f := newFixtureGPUs(t, false, 4)
			u := f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 3)
			f.addr = u
			q := f.p.Driver.CreateCommandQueue(f.ctx)
			f.p.Driver.EnqueueMemCopyH2D(q, u, pattern(1))
			f.p.Driver.TickLater(f.p.Engine.CurrentTime())
			f.run()
			cfg := vm.DefaultDemandVisibilityConfig(4)
			cfg.UnifiedEpochs = true
			if err := f.p.EnableDemandVisibility(cfg); err != nil {
				t.Fatal(err)
			}
			if err := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); err != nil {
				t.Fatal(err)
			}
			if err := f.p.MigrationEpochs.EnableRestartOverlap(); err != nil {
				t.Fatal(err)
			}
			old, err := f.p.DemandVisibility.RegisterPage(f.pid, uint64(u), true)
			if err != nil {
				t.Fatal(err)
			}
			m := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
			if err = m.EnablePageActions(f.pid, 8); err != nil {
				t.Fatal(err)
			}
			f.watch(m.GetPortByName("PageActions"))
			expected := pattern(1)
			if dirty {
				expected = pattern(2)
				for off := 0; off < 4096; off += 64 {
					f.access(3, uint64(off), expected[off:off+64], true)
				}
			}
			ready := p3Issue(f, 1, 5, u, 0, f.now()+1)
			ready.Expected = append([]byte(nil), expected[:64]...)
			f.run()
			f.verifyOp(ready)
			page, b, _ := f.p.Driver.InspectBinding(f.pid, uint64(u))
			f.r.Initial = f.snapshot()
			if page.DeviceID != 3 || b.Version != 1 || page.PAddr/(4<<30) != 3 {
				t.Fatal("initial native GPU3 route", page, b)
			}
			client := sim.NewLimitNumMsgPort(m, 8, "FourGPUControlledClient")
			link := sim.NewDirectConnection("FourGPUControlledLink", f.p.Engine, sim.GHz)
			link.PlugIn(client, 8)
			link.PlugIn(m.GetPortByName("PageActions"), 8)
			request := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "controlled-four-gpu-copy", Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: "controlled-native-contract", PredictionRequestID: "not-a-workload-prediction", EventID: 1, PID: f.pid, VAddr: uint64(u), Requester: 4, Destination: 4, Owner: 3, Expected: b, Kind: "migrate"}
			acks := map[string]map[string]bool{}
			f.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgRetrieve {
					return
				}
				kind := ""
				id := ""
				var port sim.Port
				switch r := h.Item.(type) {
				case *protocol.RDMADrainRspToDriver:
					kind = "drain"
					id = r.RespondTo
					port = r.Src
				case *protocol.ShootDownCompleteRsp:
					kind = "shootdown"
					id = r.RespondTo
					port = r.Src
				case *protocol.GPURestartRsp:
					kind = "gpu_restart"
					id = r.RespondTo
					port = r.Src
				case *protocol.RDMARestartRspToDriver:
					kind = "rdma_restart"
					id = r.RespondTo
					port = r.Src
				}
				if kind != "" {
					if acks[kind] == nil {
						acks[kind] = map[string]bool{}
					}
					if id == "" || acks[kind][port.Name()] {
						t.Fatal("duplicate/unmatched native participant ACK", kind, id)
					}
					acks[kind][port.Name()] = true
				}
			}})
			var waiters []*operation
			f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosAfterEvent {
					return
				}
				a := f.p.MigrationEpochs.Active()
				if a == nil {
					return
				}
				current, _, _ := f.p.Driver.InspectBinding(f.pid, uint64(u))
				if a.Stage != "committed" && (current.DeviceID != 3 || current.PAddr != page.PAddr) {
					t.Fatal("early committed owner", a)
				}
				if a.Stage == "reserved" && len(waiters) == 0 {
					if f.p.DemandVisibility.Validate(&vm.TranslationReq{PID: f.pid, VAddr: uint64(u), DeviceID: 1}, &old) {
						t.Fatal("third GPU Ready usable during epoch")
					}
					for gpu := 1; gpu <= 4; gpu++ {
						o := p3Issue(f, gpu, 2, u, uint64(gpu*64), f.now()+1)
						o.Expected = append([]byte(nil), expected[gpu*64:gpu*64+64]...)
						waiters = append(waiters, o)
					}
				}
			}})
			start := len(f.r.Events)
			freeBefore := map[int]uint64{}
			for gpu := 1; gpu <= 4; gpu++ {
				n, known := f.p.Driver.AvailablePages(gpu)
				if !known {
					t.Fatal("unknown capacity")
				}
				freeBefore[gpu] = n
			}
			f.schedule(f.now()+1, func() {
				request.SendTime = f.p.Engine.CurrentTime()
				if err := client.Send(request); err != nil {
					t.Fatal(err)
				}
			})
			f.run()
			rsp, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
			if !ok || rsp.RespondTo != request.ID || rsp.DecisionID != request.DecisionID || rsp.Failure != "" || rsp.Epoch == nil || client.Peek() != nil {
				t.Fatal("native response", rsp)
			}
			hist := f.p.MigrationEpochs.History()
			if len(hist) != 1 {
				t.Fatal("copy history", hist)
			}
			s := hist[0]
			if s.Stage != "complete" || s.Bytes != 4096 || s.Token.SourceGPU != 3 || s.Committed.DeviceID != 4 || !s.Committed.IsPinned || !s.SourceRetained || s.Token.Allocation != b.Allocation || rsp.Binding.Version != b.Version+1 {
				t.Fatal("native identity/commit", s, rsp)
			}
			if s.Committed.PAddr/(4<<30) != 4 {
				t.Fatal("destination routed outside GPU4")
			}
			for gpu := 1; gpu <= 4; gpu++ {
				n, known := f.p.Driver.AvailablePages(gpu)
				want := freeBefore[gpu]
				if gpu == 4 {
					want--
				}
				if !known || n != want {
					t.Fatal("retention/reservation capacity mismatch", gpu, n, want)
				}
			}
			for _, kind := range []string{"drain", "shootdown", "gpu_restart", "rdma_restart"} {
				if len(acks[kind]) != 4 {
					t.Fatal("participant omitted", kind, acks)
				}
			}
			for _, o := range waiters {
				f.verifyOp(o)
				if o.CompleteNS < s.Times["complete"]*1e9 {
					t.Fatal("waiter released before native completion", o)
				}
			}
			if len(waiters) != 4 {
				t.Fatal("missing four-CU waiters")
			}
			validateCopyWithRelease(t, f, start, expected, func(e event) bool {
				return e.Action == "send" && e.Type == "*vm.PageActionRsp" && e.RspTo == request.ID
			})
			for _, gpu := range []int{1, 3, 4} {
				f.access(gpu, 320, expected[320:384], false)
			}
			if f.p.DemandVisibility.Validate(&vm.TranslationReq{PID: f.pid, VAddr: uint64(u), DeviceID: 1}, &old) {
				t.Fatal("stale third-GPU grant survived")
			}
			f.readPage(4, expected)
			f.end()
			t.Logf("four actual participants, source3→destination4 epoch%d bytes4096; third GPU stale grant rejected; four waiters once", s.Token.Epoch)
		})
	}
}
