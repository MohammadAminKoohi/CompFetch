package libra

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

// Real CU requests and the original MMP/PPC/executor; explicitly controlled
// synthetic trigger/proxy count wiring evidence, not a native benchmark result.
func TestP8SReadyOriginalPPCMigration(t *testing.T) {
	x := p8New(t, "epoch")
	x.train(1, 0, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.read(2, 1, x.u, 0) // Real visibility fault, owner-preserving remote grant.
	before, birth, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if before.DeviceID != 1 || len(x.p.MigrationEpochs.History()) != 0 {
		t.Fatal("demand caused stock migration")
	}
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	stats := x.executor.Stats()
	if stats.Migrations != 1 || stats.MigrationBytes != 4096 || x.c.PPC.SnapshotStats().Confirmed == 0 {
		t.Fatal("original PPC failed native unified migration", stats)
	}
	after, id, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if after.DeviceID != 2 || !after.IsPinned || after.IsMigrating || id.Allocation != birth.Allocation || id.Version != birth.Version+1 {
		t.Fatal("bad native commit", after, id)
	}
	remote := len(x.events(0, isRemote))
	x.read(2, 1, x.u, 128)
	if len(x.events(0, isRemote)) != remote {
		t.Fatal("post-commit owner demand stayed remote")
	}
	x.read(1, 0, x.u, 256) // Former owner obtains a new-version remote translation.
	var hfound bool
	for _, h := range x.handoffs {
		if h.Batch != nil {
			for _, d := range h.Batch.Entries {
				if d.Action == ppc.Migrate {
					hfound = true
					if d.Request.Page.VPN != uint64(x.u)/4096 || d.UsedRequesterEstimate == nil {
						t.Fatal("original identity/count lost")
					}
				}
			}
		}
	}
	if !hfound {
		t.Fatal("no original prediction migration decision")
	}
	if err := lt.Read(bytes.NewReader(x.trace.Bytes()), nil); err != nil {
		t.Fatal(err)
	}
	x.finish()
	assertUnifiedReplay(t, x)
}

func TestP8SIncompleteCopyClosesVisibility(t *testing.T) {
	x := p8IncompleteCopy(t, "epoch")
	s := x.p.DemandVisibility.Snapshot()
	var old *vm.VisibilityToken
	for i := range s.Tokens {
		if s.Tokens[i].VAddr == uint64(x.u) {
			copy := s.Tokens[i]
			old = &copy
		}
	}
	if old == nil || x.p.DemandVisibility.Validate(&vm.TranslationReq{PID: x.pid, VAddr: uint64(x.u), DeviceID: 1}, old) || x.c.PPC.SnapshotStats().Confirmed != 0 {
		t.Fatal("incomplete copy reopened a grant or confirmed PPC")
	}
}

func TestP8SUnifiedLiveShadowReplay(t *testing.T) {
	x := p7New(t, 2, true, "native", func(c *replay.ShadowConfig) { c.Trace.TriggerMode = traceadapter.VisibilityTriggers }, nil)
	cfg := vm.DefaultDemandVisibilityConfig(2)
	cfg.UnifiedEpochs = true
	if err := x.p.EnableDemandVisibility(cfg); err != nil {
		t.Fatal(err)
	}
	if err := x.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.addr), true); err != nil {
		t.Fatal(err)
	}
	x.read(1, 0, x.addr, 0)
	x.read(2, 0, x.addr, 0)
	x.read(2, 1, x.addr, 64)
	out := x.finish(t)
	if len(x.p.MigrationEpochs.History()) != 0 || out.State.PPC.Confirmed != 0 || out.State.Trace.VisibilityTriggerEvents != 1 {
		t.Fatal("shadow changed physical state or lost native trigger")
	}
}

func TestP8SCounterRetiresAndRebinds(t *testing.T) {
	x := p8New(t, "epoch-counter")
	x.train(1, 0, x.u, 4, false)
	source := mmp.Source{GPU: 1, CU: 0, PID: uint64(x.pid)}
	count, proof := x.c.MMP.ReadAccessEstimate(source, 0)
	if count == nil || *count != 4 || proof == nil {
		t.Fatal("real source local count unavailable", count)
	}
	old := proof.Token
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.read(2, 1, x.u, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if x.executor.Stats().Migrations != 1 || x.localCounter.Snapshot().Retired != 1 || x.c.MMP.MonitorValid(old) {
		t.Fatal("native admission did not retire source evidence", x.executor.Stats(), x.localCounter.Snapshot())
	}
	state, _ := x.c.MMP.Snapshot(source)
	if state.Ways[0].AccessKnown {
		t.Fatal("old source count survived commit")
	}
	x.read(2, 1, x.u, 0) // Post-invalidation miss is deliberately outside the hit counter population.
	for i := 0; i < 4; i++ {
		x.read(2, 1, x.u, uint64(128+i*64))
	}
	newCount, newProof := x.c.MMP.ReadAccessEstimate(mmp.Source{GPU: 2, CU: 1, PID: uint64(x.pid)}, 0)
	if newCount == nil || *newCount != 4 || newProof == nil || newProof.Token.Mapping != 2 || newProof.Token.Generation <= old.Generation {
		t.Fatal("new owner counter failed native rebind", newCount, newProof)
	}
	assertUnifiedReplay(t, x)
	var last lt.Record
	if err := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error { last = r; return nil }); err != nil {
		t.Fatal(err)
	}
	result, err := x.c.Estimator.Sample(old, mmp.Cause{ID: "controlled-late-old-counter", Sequence: last.EventID, TimeS: x.now() * 1e-9})
	if err != nil || result.Status != "ignored_stale" {
		t.Fatal("late counter accepted", result, err)
	}
	x.finish()
}

func TestP8SDirtyUnifiedEpoch(t *testing.T) {
	x := p8New(t, "epoch")
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 0, x.u, 4, true)
	expected := pattern(2)
	for off := 0; off < 4096; off += 64 {
		x.access(1, uint64(off), expected[off:off+64], true)
	}
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	start := len(x.r.Events)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if x.executor.Stats().Migrations != 1 {
		t.Fatal("no original PPC dirty move", x.executor.Stats())
	}
	id := x.p.MigrationEpochs.History()[0].Token.RequestID
	validateCopyWithRelease(t, x.fixture, start, expected, func(e event) bool { return e.Type == "*vm.PageActionRsp" && e.Action == "send" && e.RspTo == id })
	x.readPage(2, expected)
	x.finish()
	assertUnifiedReplay(t, x)
}

func TestP8SMultipleCUsAfterRestartBeforeCommit(t *testing.T) {
	x := p8New(t, "epoch")
	x.train(1, 0, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.read(2, 1, x.u, 0)
	var waiting []*operation
	held := false
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		if a := x.p.MigrationEpochs.Active(); a != nil && len(waiting) > 0 && x.p.DemandVisibility.Snapshot().Waiters > 0 {
			held = true
		}
		if len(waiting) > 0 {
			return
		}
		if a := x.p.MigrationEpochs.Active(); a != nil && a.Stage == "gpu_restarted" {
			waiting = append(waiting, p3Issue(x.fixture, 2, 2, x.u, 128, x.now()+1), p3Issue(x.fixture, 1, 3, x.u, 192, x.now()+1))
		}
	}})
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if len(waiting) != 2 || len(x.p.MigrationEpochs.History()) != 1 || !held {
		t.Fatal("controlled concurrent admission/held visibility missing", held)
	}
	s := x.p.MigrationEpochs.History()[0]
	for _, o := range waiting {
		x.verifyOp(o)
		if o.CompleteNS < s.Times["complete"]*1e9 || o.Completions != 1 {
			t.Fatal("early/duplicate pending CU demand", o, s)
		}
	}
	x.finish()
}

func TestP8SOriginalPPCUnifiedPTEOnly(t *testing.T) {
	x := p8New(t, "epoch")
	x.train(1, 0, x.u, 28, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if s.MapCompleted != 1 || s.Migrations != 0 || s.MigrationBytes != 0 {
		t.Fatal("PTE-only decision copied data", s)
	}
	faults := x.p.DemandVisibility.Snapshot().Faults
	x.read(2, 1, x.u, 0)
	p, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if p.DeviceID != 1 || p.IsPinned || x.p.DemandVisibility.Snapshot().Faults != faults || len(x.events(0, isRemote)) == 0 || len(x.events(0, isPull)) != 0 {
		t.Fatal("remote mapping was mistaken for local data")
	}
	x.finish()
	assertUnifiedReplay(t, x)
}
