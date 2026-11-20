package libra

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

// Uses the existing original-MMP/PPC fixture. Trigger/count training is the
// existing explicitly controlled diagnostic, not a claimed kernel benchmark.
func TestP9BNativeRestartOverlap(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		for _, ready := range []bool{false, true} {
			t.Run(fmt.Sprintf("dirty=%v/ready=%v", dirty, ready), func(t *testing.T) {
				x := p8New(t, "epoch")
				if e := x.p.MigrationEpochs.EnableRestartOverlap(); e != nil {
					t.Fatal(e)
				}
				x.addr = x.u
				x.r.Initial = x.snapshot()
				x.train(1, 0, x.u, 4, true)
				expected := pattern(1)
				if dirty {
					expected = pattern(2)
					for off := 0; off < 4096; off += 64 {
						x.access(1, uint64(off), expected[off:off+64], true)
					}
				}
				x.train(2, 0, x.q, 28, false)
				x.read(2, 0, x.stridePage, 0)
				if ready {
					o := p3Issue(x.fixture, 2, 1, x.u, 0, x.now()+1)
					o.Expected = append([]byte(nil), expected[:64]...)
					x.run()
					x.verifyOp(o)
				}
				oldPage, oldBirth, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
				var oldGrant *vm.VisibilityToken
				for _, token := range x.p.DemandVisibility.Snapshot().Tokens {
					if token.VAddr == uint64(x.u) {
						q := token
						oldGrant = &q
					}
				}
				var oldPull *pmc.DataPullReq
				x.p.GPUs[1].PMC.GetPortByName("Remote").AcceptHook(&hook{func(h sim.HookCtx) {
					if q, ok := h.Item.(*pmc.DataPullReq); ok && h.Pos == sim.HookPosPortMsgSend && oldPull == nil {
						copy := *q
						oldPull = &copy
					}
				}})
				gpuACK, rdmaACK := map[string]float64{}, map[string]float64{}
				x.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
					if h.Pos != sim.HookPosPortMsgRetrieve {
						return
					}
					switch q := h.Item.(type) {
					case *protocol.GPURestartRsp:
						gpuACK[q.RespondTo] = x.now()
					case *protocol.RDMARestartRspToDriver:
						rdmaACK[q.RespondTo] = x.now()
					}
				}})
				var waiting []*operation
				held := false
				x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
					if h.Pos != sim.HookPosAfterEvent {
						return
					}
					a := x.p.MigrationEpochs.Active()
					if a == nil {
						return
					}
					actual, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
					if a.Stage != "committed" && (actual.DeviceID != 1 || actual.PAddr != oldPage.PAddr) {
						t.Fatal("early ownership publication", a)
					}
					if len(waiting) > 0 && x.p.DemandVisibility.Snapshot().Waiters > 0 {
						held = true
					}
					if a.Stage == "reserved" && len(waiting) == 0 {
						waiting = append(waiting, p3Issue(x.fixture, 2, 2, x.u, 128, x.now()+1), p3Issue(x.fixture, 1, 3, x.u, 192, x.now()+1))
						for i, o := range waiting {
							offset := 128 + 64*i
							o.Expected = append([]byte(nil), expected[offset:offset+64]...)
						}
					}
				}})
				start := len(x.r.Events)
				x.armed, x.armGPU, x.armCU, x.armVA = true, 2, 0, uint64(x.stridePage)
				x.read(2, 0, x.stridePage, 64)
				hist := x.p.MigrationEpochs.History()
				if len(hist) != 1 || x.executor.Stats().Migrations != 1 || len(waiting) != 2 || !held || len(gpuACK) != 2 || len(rdmaACK) != 2 {
					t.Fatal("integrated path/count/held grant missing", hist, len(waiting), held, gpuACK, rdmaACK)
				}
				s := hist[0]
				lastGPU, lastRDMA := float64(0), float64(0)
				for _, at := range gpuACK {
					if at > lastGPU {
						lastGPU = at
					}
				}
				for _, at := range rdmaACK {
					if at > lastRDMA {
						lastRDMA = at
					}
				}
				if lastRDMA >= lastGPU || s.Times["committed"]*1e9 < lastGPU || s.Times["committed"]*1e9 < lastRDMA || !s.SourceRetained {
					t.Fatal("no actual overlap or premature join", s, lastGPU, lastRDMA)
				}
				for _, o := range waiting {
					x.verifyOp(o)
					if o.Completions != 1 || o.CompleteNS < s.Times["complete"]*1e9 {
						t.Fatal("early/duplicate CU demand", o)
					}
				}
				validateCopyWithRelease(t, x.fixture, start, expected, func(e event) bool {
					return e.Action == "send" && e.Type == "*vm.PageActionRsp" && e.RspTo == s.Token.RequestID
				})
				x.readPage(2, expected)
				request := &vm.TranslationReq{PID: x.pid, VAddr: uint64(x.u), DeviceID: 2}
				if oldGrant == nil || x.p.DemandVisibility.Validate(request, oldGrant) || x.p.MigrationEpochs.ValidateMapping(request, oldPage, &oldBirth) {
					t.Fatal("stale TLB/grant proof survived")
				}
				assertUnifiedReplay(t, x)
				// Replay an actual captured old physical source read, through network
				// and storage. It must not update the completed destination epoch.
				if oldPull == nil {
					t.Fatal("no actual source pull captured")
				}
				protectedStart := len(x.r.Events)
				sourceRejected := x.p.GPUs[s.Token.SourceGPU-1].PMC.RejectedEpochPackets
				x.schedule(x.now()+1, func() {
					oldPull.SendTime = x.p.Engine.CurrentTime()
					if err := oldPull.Src.Send(oldPull); err != nil {
						t.Fatal(err)
					}
				})
				x.run()
				if len(x.events(protectedStart, func(e event) bool {
					return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" && e.ID == oldPull.ID
				})) != 0 || x.p.GPUs[s.Token.SourceGPU-1].PMC.RejectedEpochPackets != sourceRejected+1 {
					t.Fatal("protected source admitted an old physical pull")
				}
				// This last subsection preserves the historical retained-source
				// vulnerability diagnostic. P9J's separate positive tests require
				// rejection with the supported source protection enabled.
				x.p.GPUs[s.Token.SourceGPU-1].PMC.LegacyUnvalidatedPulls = true
				oldOffset := int(oldPull.ToReadFromPhyAddress - s.Token.SourcePA)
				before := len(x.r.Events)
				rejected := x.p.GPUs[1].PMC.RejectedEpochPackets
				x.schedule(x.now()+1, func() {
					oldPull.SendTime = x.p.Engine.CurrentTime()
					if err := oldPull.Src.Send(oldPull); err != nil {
						t.Fatal(err)
					}
				})
				x.run()
				responses := x.events(before, func(e event) bool {
					return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" && e.ID == oldPull.ID
				})
				if len(responses) != 1 || responses[0].Bytes != 64 || responses[0].DataSHA256 != fmt.Sprintf("%x", sha256.Sum256(expected[oldOffset:oldOffset+64])) || x.p.GPUs[1].PMC.RejectedEpochPackets != rejected+1 {
					t.Fatal("unsafe delayed source reference", responses)
				}
				if x.c.PPC.SnapshotStats().Confirmed != 1 {
					t.Fatal("extra physical confirmation")
				}
				x.finish()
				t.Logf("actual native epoch=%+v GPU_ACK_ns=%v RDMA_ACK_ns=%v; retained-source probe remains reachable; all pending CUs complete once", s, lastGPU, lastRDMA)
			})
		}
	}
}

func TestP9BIncompleteCopyStillFailStops(t *testing.T) {
	x := p8IncompleteCopySetup(t, func(x *p8Fixture) {
		if e := x.p.MigrationEpochs.EnableRestartOverlap(); e != nil {
			t.Fatal(e)
		}
	}, "epoch")
	if a := x.p.MigrationEpochs.Active(); a == nil || a.Stage != "copy_started" || x.c.PPC.SnapshotStats().Confirmed != 0 {
		t.Fatal("incomplete copy released", a)
	}
}

func TestP9BWrongEarlyAndDuplicateNativeCompletions(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	if err := x.p.MigrationEpochs.EnableRestartOverlap(); err != nil {
		t.Fatal(err)
	}
	injected := false
	var completed *vm.PageMigrationRspFromDriver
	x.p.Driver.GetPortByName("MMU").AcceptHook(&hook{func(h sim.HookCtx) {
		if r, ok := h.Item.(*vm.PageMigrationRspFromDriver); ok && h.Pos == sim.HookPosPortMsgSend {
			copy := *r
			token := *r.Epoch
			copy.Epoch = &token
			completed = &copy
		}
	}})
	x.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		q, ok := h.Item.(*protocol.PageMigrationReqToCP)
		if !ok || h.Pos != sim.HookPosPortMsgSend || injected {
			return
		}
		injected = true
		m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
		early := vm.NewPageMigrationRspFromDriver(0, x.p.Driver.GetPortByName("MMU"), m.GetPortByName("Migration"))
		token := *q.Migration
		early.Epoch = &token
		early.ID = sim.GetIDGenerator().Generate()
		early.RespondTo = x.p.MigrationEpochs.Active().ProtocolRequestID
		early.VAddr = []uint64{token.VAddr}
		p7cInject(x.fixture, early.Src, early)
		bad := protocol.NewPageMigrationRspToDriver(0, x.p.GPUs[1].CommandProcessor.ToDriver, q.Src)
		wrong := token
		wrong.Epoch++
		bad.Migration = &wrong
		bad.RespondTo = q.ID
		bad.Bytes = 4096
		p7cInject(x.fixture, bad.Src, bad)
	}})
	x.read(2, 0, x.addr, 0)
	if !injected || completed == nil {
		t.Fatal("adversarial native path not exercised")
	}
	dup := *completed
	dup.ID = sim.GetIDGenerator().Generate()
	p7cInject(x.fixture, dup.Src, &dup)
	x.run()
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if m.RejectedEpochCompletions < 2 || x.p.Driver.RejectedMigrationACKs < 1 {
		t.Fatal("wrong/duplicate native responses accepted")
	}
	p7cAssert(t, x)
	x.finish(t)
}
