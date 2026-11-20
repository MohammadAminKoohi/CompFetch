package libra

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	"reflect"
	"testing"
)

// Inject only a deliberately labeled adversarial control/ACK on real ports.
// Retry concerns injection admission under existing port pressure, never a
// simulated migration retry, data delay or fabricated successful completion.
func p7cInject(f *fixture, port sim.Port, msg sim.Msg) {
	tries := 0
	var send func()
	send = func() {
		tries++
		if tries > 1024 {
			f.t.Fatal("diagnostic packet never admitted")
		}
		msg.Meta().SendTime = f.p.Engine.CurrentTime()
		if port.Send(msg) != nil {
			f.schedule(f.now()+1, send)
		}
	}
	f.schedule(f.now()+1, send)
}

func TestP7CRejectEarlyWrongAndDuplicateCompletions(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	injected := false
	var completed *vm.PageMigrationRspFromDriver
	x.p.Driver.GetPortByName("MMU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgSend {
			return
		}
		if r, ok := h.Item.(*vm.PageMigrationRspFromDriver); ok {
			copy := *r
			token := *r.Epoch
			copy.Epoch = &token
			completed = &copy
		}
	}})
	x.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgSend {
			return
		}
		q, ok := h.Item.(*protocol.PageMigrationReqToCP)
		if !ok || injected {
			return
		}
		injected = true
		a := x.p.MigrationEpochs.Active()
		m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
		r := vm.NewPageMigrationRspFromDriver(0, x.p.Driver.GetPortByName("MMU"), m.GetPortByName("Migration"))
		token := *q.Migration
		r.Epoch = &token
		r.ID = sim.GetIDGenerator().Generate()
		r.RespondTo = a.ProtocolRequestID
		r.VAddr = []uint64{token.VAddr}
		p7cInject(x.fixture, r.Src, r)
		bad := protocol.NewPageMigrationRspToDriver(0, x.p.GPUs[1].CommandProcessor.ToDriver, q.Src)
		wrong := token
		wrong.PID++
		bad.Migration = &wrong
		bad.RespondTo = q.ID
		bad.Bytes = 4096
		p7cInject(x.fixture, bad.Src, bad)
		truncated := protocol.NewPageMigrationRspToDriver(0, x.p.GPUs[1].CommandProcessor.ToDriver, q.Src)
		truncated.Migration = &token
		truncated.RespondTo = q.ID
		truncated.Bytes = 4032
		p7cInject(x.fixture, truncated.Src, truncated)
	}})
	x.read(2, 0, x.addr, 0)
	if !injected || completed == nil {
		t.Fatal("actual adversarial scenario not reached")
	}
	duplicate := *completed
	duplicate.ID = sim.GetIDGenerator().Generate()
	p7cInject(x.fixture, duplicate.Src, &duplicate)
	x.run()
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if m.RejectedEpochCompletions < 2 || x.p.Driver.RejectedMigrationACKs < 2 {
		t.Fatal("invalid completions not rejected", m.RejectedEpochCompletions, x.p.Driver.RejectedMigrationACKs)
	}
	p7cAssert(t, x)
	x.finish(t)
}

func TestP7CDuplicateCopyWriteACK(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	injected := false
	for _, controller := range x.p.GPUs[1].MemControllers {
		for _, port := range controller.(sim.PortOwner).Ports() {
			p := port
			p.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend || injected {
					return
				}
				r, ok := h.Item.(*mem.WriteDoneRsp)
				if !ok || x.p.MigrationEpochs.Active() == nil || x.p.MigrationEpochs.Active().Stage != "copy_started" {
					return
				}
				if r.Dst.Component() != x.p.GPUs[1].PMC {
					return
				}
				injected = true
				copy := *r
				copy.ID = sim.GetIDGenerator().Generate()
				p7cInject(x.fixture, p, &copy)
			}})
		}
	}
	x.read(2, 0, x.addr, 0)
	if !injected {
		t.Fatal("no real copy write ACK injected")
	}
	_, _, bytes, rejected := x.p.GPUs[1].PMC.InspectEpochCopy()
	if bytes != 4096 || rejected == 0 {
		t.Fatal("duplicate write counted as new copy completion", bytes, rejected)
	}
	x.readPage(2, pattern(1))
	p7cAssert(t, x)
	x.finish(t)
}

func TestP7CSameVPNProcessesAndOldEpoch(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	ctx1, addr1 := x.ctx, x.addr
	var old *vm.PageMigrationRspFromDriver
	port := x.p.Driver.GetPortByName("MMU")
	port.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			if r, ok := h.Item.(*vm.PageMigrationRspFromDriver); ok && old == nil {
				copy := *r
				token := *r.Epoch
				copy.Epoch = &token
				old = &copy
			}
		}
	}})
	x.read(2, 0, x.addr, 0)
	first := x.snapshot()
	if old == nil {
		t.Fatal("native old completion missing")
	}
	ctx2 := x.p.Driver.Init()
	addr2 := x.p.Driver.AllocateUnifiedMemory(ctx2, 4096)
	second := x.p.Driver.InspectMemory(ctx2, addr2)
	if addr1 != addr2 || first.Page.PID == second.Page.PID || first.Page.PAddr == second.Page.PAddr {
		t.Fatal("actual equal-VA process fixture invalid")
	}
	q := x.p.Driver.CreateCommandQueue(ctx2)
	x.p.Driver.EnqueueMemCopyH2D(q, addr2, pattern(1))
	x.p.Driver.TickLater(x.p.Engine.CurrentTime())
	x.run()
	x.ctx = ctx2
	x.addr = addr2
	x.pid = second.Page.PID
	injected := false
	x.after = func(e event) {
		if !injected && e.Action == "send" && e.Type == "*protocol.PageMigrationReqToCP" {
			injected = true
			copy := *old
			copy.ID = sim.GetIDGenerator().Generate()
			p7cInject(x.fixture, port, &copy)
		}
	}
	x.read(2, 0, x.addr, 0)
	x.after = nil
	history := x.p.MigrationEpochs.History()
	if !injected || len(history) != 2 || history[0].Token.Epoch >= history[1].Token.Epoch || history[0].Token.Allocation == history[1].Token.Allocation || history[0].Token.PID == history[1].Token.PID {
		t.Fatal("epoch/PID isolation", history)
	}
	if current := x.p.Driver.InspectMemory(ctx1, addr1); current.Page != first.Page {
		t.Fatal("other PID mapping changed")
	}
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if m.RejectedEpochCompletions == 0 {
		t.Fatal("old epoch committed new process")
	}
	x.r.Metrics["two_process_epochs"] = history
	x.finish(t)
}

func TestP7CMixedStationaryVisibility(t *testing.T) {
	x := p7New(t, 3, true, "native", func(c *replay.ShadowConfig) { c.Trace.TriggerMode = traceadapter.VisibilityAndStock }, nil)
	q := x.p.Driver.AllocateMemory(x.ctx, 4096)
	queue := x.p.Driver.CreateCommandQueue(x.ctx)
	x.p.Driver.EnqueueMemCopyH2D(queue, q, pattern(1))
	x.p.Driver.TickLater(x.p.Engine.CurrentTime())
	x.run()
	if e := x.p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(3)); e != nil {
		t.Fatal(e)
	}
	token, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(q), true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.addr), true); e == nil {
		t.Fatal("moving unified page registered stationary")
	}
	if e = x.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(3)); e != nil {
		t.Fatal(e)
	}
	before := x.p.Driver.InspectMemory(x.ctx, q)
	x.read(2, 0, q, 0)
	at := x.now() + 1
	a := p3Issue(x.fixture, 2, 0, x.addr, 0, at)
	b := p3Issue(x.fixture, 3, 0, q, 64, at)
	x.run()
	x.verifyOp(a)
	x.verifyOp(b)
	x.read(2, 0, q, 128)
	after := x.p.Driver.InspectMemory(x.ctx, q)
	if before.Page != after.Page || x.p.DemandVisibility.Snapshot().Grants != 2 {
		t.Fatal("stationary view moved or shared readiness")
	}
	panicSeen := func(fn func()) (p interface{}) { defer func() { p = recover() }(); fn(); return nil }
	if panicSeen(func() { x.p.Driver.Remap(x.ctx, uint64(q), 4096, 2) }) == nil {
		t.Fatal("Ready holder conflicting remap succeeded")
	}
	if e = x.p.Driver.FreeMemory(x.ctx, q); e == nil {
		t.Fatal("Ready holder frame freed")
	}
	if latest := x.p.DemandVisibility.Snapshot().Tokens[0]; latest != token {
		t.Fatal("stationary lifetime silently rewritten")
	}
	p7cAssert(t, x)
	x.finish(t)
	hs := p7Handoffs(t, x)
	kinds := map[mmp.TriggerKind]int{}
	for _, h := range hs {
		kinds[h.Prediction.Kind]++
	}
	if kinds[mmp.Tier1Visibility] != 2 || kinds[mmp.StockMigration] != 1 {
		t.Fatal("existing pipeline failed distinct real trigger sources", kinds)
	}
	x.r.Metrics["mixed_visibility"] = x.p.DemandVisibility.Snapshot()
}

func TestP7CFeatureOffAndShadowNoninterference(t *testing.T) {
	var base interface{}
	for _, mode := range []string{"off", "trace", "native"} {
		t.Run(mode, func(t *testing.T) {
			x := p7cNew(t, 2, mode, nil)
			x.read(2, 0, x.addr, 0)
			x.read(2, 0, x.addr, 64)
			p7cAssert(t, x)
			x.r.Metrics["engine_event_count"] = x.engineEvents
			x.r.Metrics["timing_classification"] = "enabled migration varies in untraced controls; no exact engine-order guarantee"
			x.finish(t)
			t.Logf("mode=%s end_ns=%.0f engine_events=%d physical_port_events=%d", mode, x.now(), x.engineEvents, len(x.r.Events))
			p := x.snapshot().Page
			p.PID = 0
			value := []interface{}{p, len(x.r.Events), len(x.events(0, isRemote)), len(x.events(0, isPull)), len(x.events(0, isMigration))}
			if base == nil {
				base = value
			} else if !reflect.DeepEqual(base, value) {
				t.Fatal("shadow changed native memory execution", base, value)
			}
		})
	}
	t.Run("feature_off_original_control", func(t *testing.T) {
		x := p7New(t, 2, false, "off", nil, nil)
		if x.p.MigrationEpochs != nil || x.p.Driver.MigrationEpochs != nil {
			t.Fatal("enabled by default")
		}
		x.read(2, 0, x.addr, 0)
		x.read(2, 0, x.addr, 64)
		x.finish(t)
		if x.now() != 2298 || x.engineEvents != 1716 {
			t.Fatal("OFF deterministic baseline changed", x.now(), x.engineEvents)
		}
	})
}
