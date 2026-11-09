package libra

import (
	"bytes"
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/research/libra/active"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type p8Fixture struct {
	*fixture
	c             *pipeline.Connection
	localCounter  *pipeline.LocalCounter
	initialNative map[uint64]struct {
		Page    vm.Page
		Binding vm.MappingIdentity
	}
	executor                 *active.Executor
	collector                *lt.Collector
	trace, audit, policy     bytes.Buffer
	q, stridePage, target, u driver.Ptr
	peerTraining             driver.Ptr
	armed                    bool
	armGPU, armCU            int
	armVA                    uint64
	handoffs                 []pipeline.Handoff
	cancelBeforeIssue        bool
}

func p8New(t *testing.T, mode string, edits ...func(*ppc.Config)) *p8Fixture {
	return p8NewPlatform(t, mode, nil, edits...)
}

func p8NewPlatform(t *testing.T, mode string, platformEdits []func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder, edits ...func(*ppc.Config)) *p8Fixture {
	return p8NewPlatformGPUs(t, mode, 2, platformEdits, edits...)
}

// Reuse the original controlled active fixture; only its participant domain varies.
func p8NewPlatformGPUs(t *testing.T, mode string, gpus int, platformEdits []func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder, edits ...func(*ppc.Config)) *p8Fixture {
	ids := make([]int, gpus)
	for i := range ids {
		ids[i] = i + 1
	}
	modeledCounter := mode == "counter" || mode == "epoch-counter"
	epochVisibility := mode == "epoch" || mode == "epoch-counter" || mode == "lifecycle"
	x := &p8Fixture{fixture: newFixtureGPUs(t, false, gpus, platformEdits...)}
	allocate := func(gpu int, unified bool) driver.Ptr {
		x.p.Driver.SelectGPU(x.ctx, gpu)
		var a driver.Ptr
		if unified {
			a = x.p.Driver.AllocateUnifiedMemory(x.ctx, 4096)
		} else {
			a = x.p.Driver.AllocateMemory(x.ctx, 4096)
		}
		queue := x.p.Driver.CreateCommandQueue(x.ctx)
		x.p.Driver.EnqueueMemCopyH2D(queue, a, pattern(1))
		x.p.Driver.TickLater(x.p.Engine.CurrentTime())
		x.run()
		return a
	}
	x.q = allocate(2, false)
	x.stridePage = allocate(2, false)
	x.target = allocate(1, false)
	if gpus == 4 {
		x.peerTraining = allocate(3, false)
	}
	if mode != "map" && (!modeledCounter || epochVisibility) {
		x.u = allocate(1, true)
	}
	visibilityConfig := vm.DefaultDemandVisibilityConfig(gpus)
	visibilityConfig.UnifiedEpochs = epochVisibility
	if e := x.fixture.p.EnableDemandVisibility(visibilityConfig); e != nil {
		t.Fatal(e)
	}
	registered := []driver.Ptr{x.q, x.stridePage, x.target}
	if x.peerTraining != 0 {
		registered = append(registered, x.peerTraining)
	}
	for _, a := range registered {
		if _, e := x.fixture.p.DemandVisibility.RegisterPage(x.pid, uint64(a), true); e != nil {
			t.Fatal(e)
		}
	}
	if e := x.fixture.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(gpus)); e != nil {
		t.Fatal(e)
	}
	if epochVisibility {
		if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.u), true); e != nil {
			t.Fatal(e)
		}
	}
	max := uint64(x.target) / 4096
	if x.u != 0 {
		max = uint64(x.u) / 4096
	}
	if epochVisibility {
		x.initialNative = map[uint64]struct {
			Page    vm.Page
			Binding vm.MappingIdentity
		}{}
		for va := uint64(4096); va <= max*4096; va += 4096 {
			if p, b, ok := x.p.Driver.InspectBinding(x.pid, va); ok {
				x.initialNative[va] = struct {
					Page    vm.Page
					Binding vm.MappingIdentity
				}{p, b}
			}
		}
	}
	mc := mmp.DefaultConfig()
	mc.MaxVPN = max
	p, e := mmp.New(mc)
	if e != nil {
		t.Fatal(e)
	}
	ec := estimator.DefaultConfig()
	ec.GPUs = ids
	ec.MaxVPN = max
	ec.Label = mmp.Tier1DemandProxy
	if modeledCounter {
		ec.Label = mmp.Tier1LocalTLB
	}
	pc := ppc.DefaultConfig()
	pc.GPUs = ids
	pc.MaxVPN = max
	pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: 370, Unit: "ns"}, Migration: ppc.Duration{Value: 4759, Unit: "ns"}, Evidence: "p2r_remote_and_p7c_clean_controlled_diagnostic_not_paper_calibration"}
	for _, edit := range edits {
		edit(&pc)
	}
	x.c, e = pipeline.New(p, pipeline.Config{Enabled: true, Monitoring: true, DemandProxy: !modeledCounter}, ec, pc, func(a pipeline.Audit) error { return json.NewEncoder(&x.policy).Encode(a) })
	if e != nil {
		t.Fatal(e)
	}
	x.executor, e = active.Attach(x.fixture.p, x.c, active.Config{LegacyProtocol: mode != "lifecycle", Enabled: true, AllowMigration: mode != "map" && (!modeledCounter || epochVisibility), PID: x.pid, MaxActions: 32, MaxObservations: 10000, Audit: &x.audit})
	if e != nil {
		t.Fatal(e)
	}
	x.watch(x.executor.GetPortByName("Control"))
	x.watch(x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().GetPortByName("PageActions"))
	for _, g := range ids {
		n, known := x.fixture.p.Driver.AvailablePages(g)
		if !known {
			t.Fatal("unknown native capacity")
		}
		canMap := true
		if e = x.c.Capacity(ppc.Capacity{GPU: g, FreePages: &n, CanMap: &canMap, Cause: mmp.Cause{ID: "actual_setup_capacity:" + string(rune('0'+g)), Sequence: 1, TimeS: float64(x.fixture.p.Engine.CurrentTime())}, Evidence: "actual_allocator_snapshot; stationary_mapping_enabled"}); e != nil {
			t.Fatal(e)
		}
	}
	cfg := traceadapter.DefaultConfig()
	cfg.MaxRecords = 10000
	counter, e := pipeline.NewLocalCounter(x.c, pipeline.LocalCounterConfig{Enabled: modeledCounter, MaxRequests: 10000, Inspect: x.p.Driver.InspectBinding, UnifiedBinding: x.p.DemandVisibility.CommittedBinding})
	x.localCounter = counter
	if e != nil {
		t.Fatal(e)
	}
	stream, e := x.c.NewTraceStream(cfg, pipeline.TraceOptions{BeforeRecord: counter.Process, HoldObservedPage: x.executor.HoldObservedPage, AfterRecord: func(r lt.Record) error {
		if !x.armed || r.Type != "tlb_hit" || r.Level == nil || *r.Level != "L1" || r.GPU != x.armGPU || r.CU != x.armCU || r.VA != x.armVA {
			return nil
		}
		x.armed = false
		// Explicit controlled trigger at this actual hit. Real L2 misses already
		// trained MMP; neither this trigger nor its predictions train it again.
		h, e := x.c.Trigger(mmp.FaultTrigger{Kind: mmp.Synthetic, Event: mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}}, "")
		if e == nil {
			x.handoffs = append(x.handoffs, h)
			if x.cancelBeforeIssue && h.Batch != nil {
				for _, d := range h.Batch.Entries {
					if d.ID != "" && (d.Action == ppc.Migrate || d.Action == ppc.MapRemotePTEOnly) {
						_, e = x.c.Outcome(ppc.Outcome{DecisionID: d.ID, Page: d.Request.Page, From: *d.From, To: d.To, Status: "cancel", Cause: mmp.Cause{ID: "controlled_preissue_cancel:" + d.ID, Sequence: r.EventID, TimeS: r.Time}, Evidence: "controlled_cancel_before_native_issue"})
						if e != nil {
							return e
						}
					}
				}
			}
		}
		return e
	}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	x.collector, e = lt.Attach(x.fixture.p, lt.Config{Enabled: true, DemandCompletions: modeledCounter, PolicyEpochs: epochVisibility, MaxRecords: 10000, MaxLinks: 100000, Writer: &x.trace, OnRecord: func(r lt.Record) error {
		if e := x.executor.Observe(r); e != nil {
			return e
		}
		return stream.Process(r)
	}})
	if e != nil {
		t.Fatal(e)
	}
	return x
}

// Controlled-trigger wiring test, NOT a genuine workload-performance trial.
// Counts are obtained only from real completed local L1-hit representatives.
func TestP8QModeledCounterOriginalPPCPhysicalMap(t *testing.T) {
	x := p8New(t, "counter")
	x.train(1, 0, x.target, 8, true)
	x.train(2, 0, x.q, 8, false)
	x.read(2, 0, x.stridePage, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	stats := x.executor.Stats()
	if stats.MapCompleted != 1 || stats.MigrationBytes != 0 || x.c.PPC.SnapshotStats().Confirmed != 1 {
		t.Fatal("original counted prediction failed real map", stats, x.c.PPC.SnapshotStats())
	}
	h := x.handoffs[len(x.handoffs)-1]
	if len(h.Prediction.Candidates) != 1 || h.Prediction.Candidates[0].EstimateEvidence == nil || h.Prediction.Candidates[0].EstimateEvidence.Label != mmp.Tier1LocalTLB || h.Prediction.Candidates[0].EstimateEvidence.Token.Allocation == 0 {
		t.Fatal("count identity/provenance lost", h)
	}
	before, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	faults := x.p.DemandVisibility.Snapshot().Faults
	x.read(2, 0, x.target, 0)
	after, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if before != after || x.p.DemandVisibility.Snapshot().Faults != faults || len(x.events(0, isPull)) != 0 {
		t.Fatal("mapped demand faulted or page moved")
	}
	x.finish()
}

func (x *p8Fixture) read(gpu, cu int, addr driver.Ptr, off uint64) {
	x.t.Helper()
	o := p3Issue(x.fixture, gpu, cu, addr, off, x.now()+1)
	x.run()
	x.verifyOp(o)
	if e := x.executor.Check(); e != nil {
		x.t.Fatal(e)
	}
}
func (x *p8Fixture) train(gpu, cu int, addr driver.Ptr, count int, trigger bool) {
	x.read(gpu, cu, addr, 0)
	for i := 1; i <= count; i++ {
		if trigger && i == count {
			x.armed = true
			x.armGPU = gpu
			x.armCU = cu
			x.armVA = uint64(addr)
		}
		x.read(gpu, cu, addr, uint64(i%64)*64)
	}
}
func (x *p8Fixture) finish() {
	x.t.Helper()
	s, e := x.collector.Finish()
	if e != nil || !s.Complete {
		x.t.Fatal("incomplete actual active observation", s, e)
	}
	if e = lt.Read(bytes.NewReader(x.trace.Bytes()), nil); e != nil {
		x.t.Fatal(e)
	}
	if x.armed {
		x.t.Fatal("controlled trigger was never reached")
	}
	x.end()
	if root := os.Getenv("LIBRA_P8_OUT"); root != "" {
		dir := filepath.Join(root, x.t.Name())
		if e = os.MkdirAll(dir, 0755); e != nil {
			x.t.Fatal(e)
		}
		for n, b := range map[string][]byte{"trace.jsonl": x.trace.Bytes(), "actions.jsonl": x.audit.Bytes(), "pipeline.jsonl": x.policy.Bytes()} {
			if e = os.WriteFile(filepath.Join(dir, n), b, 0644); e != nil {
				x.t.Fatal(e)
			}
		}
		for n, v := range map[string]interface{}{"physical.json": x.r, "summary.json": map[string]interface{}{"executor": x.executor.Stats(), "ppc": x.c.PPC.SnapshotStats(), "trace": s, "handoffs": x.handoffs, "epoch_history": x.fixture.p.MigrationEpochs.History()}} {
			b, _ := json.MarshalIndent(v, "", "  ")
			if e = os.WriteFile(filepath.Join(dir, n), append(b, '\n'), 0644); e != nil {
				x.t.Fatal(e)
			}
		}
	}
}

func TestP8BActualPPCMapBeforeDemand(t *testing.T) {
	x := p8New(t, "map")
	x.train(1, 0, x.target, 4, true) // Actual local proxy4 supplied by the existing estimator.
	x.train(2, 0, x.q, 4, false)
	x.read(2, 0, x.stridePage, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if s.Issued != 1 || s.MapCompleted != 1 || s.Migrations != 0 || x.c.PPC.SnapshotStats().Confirmed != 1 {
		t.Fatal("original PPC mapping did not reach timed service", s, x.c.PPC.SnapshotStats())
	}
	before, _, _ := x.fixture.p.Driver.InspectBinding(x.pid, uint64(x.target))
	faults := x.fixture.p.DemandVisibility.Snapshot().Faults
	if before.DeviceID != 1 || x.fixture.p.DemandVisibility.ProactiveServices != 1 {
		t.Fatal("not one proactive owner-preserving service")
	}
	x.read(2, 0, x.target, 0)
	after, _, _ := x.fixture.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if before != after || x.fixture.p.DemandVisibility.Snapshot().Faults != faults || len(x.events(0, isPull)) != 0 || len(x.events(0, isRemote)) == 0 {
		t.Fatal("map-only access moved page, faulted again or failed remote traffic")
	}
	if len(x.handoffs) != 2 || len(x.handoffs[1].Prediction.Candidates) != 1 || x.handoffs[1].Prediction.Candidates[0].VPN != uint64(x.target)/4096 || *x.handoffs[1].Prediction.Candidates[0].EstimatedAccesses != 4 {
		t.Fatal("actual MMP candidate/count provenance lost", x.handoffs)
	}
	var admission, completion float64
	d := json.NewDecoder(bytes.NewReader(x.audit.Bytes()))
	for {
		var a struct {
			TimeS float64
			Stage string
		}
		e := d.Decode(&a)
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if a.Stage == "native_admitted" {
			admission = a.TimeS
		}
		if a.Stage == "native_completed" {
			completion = a.TimeS
		}
	}
	if math.Abs(completion-admission-32e-9) > 1e-15 {
		t.Fatal("proactive service did not receive the same 32 full MMU cycles as demand service", admission, completion)
	}
	x.finish()
}

func TestP8BDemandJoinsProactivePending(t *testing.T) {
	x := p8New(t, "map")
	x.train(1, 0, x.target, 4, true)
	x.train(2, 0, x.q, 4, false)
	x.read(2, 0, x.stridePage, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component()
	var triggerRead *operation
	scheduled := false
	merged := false
	m.GetPortByName("Top").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRetrieve || scheduled {
			return
		}
		r, ok := h.Item.(*vm.TranslationReq)
		if !ok || r.PID != x.pid || r.DeviceID != 2 || r.VAddr != uint64(x.target) {
			return
		}
		scheduled = true
		// Controlled input admission relative to this actual 100-cycle walker,
		// not a service delay or changed timing parameter. The cached R hit
		// triggers its real prediction while P's walk is still in progress.
		triggerRead = p3Issue(x.fixture, 2, 0, x.stridePage, 64, x.now()+75)
	}})
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosAfterEvent {
			v := x.p.DemandVisibility.Snapshot()
			if v.Pending == 1 && v.Waiters == 2 {
				merged = true
			}
		}
	}})
	demand := p3Issue(x.fixture, 2, 0, x.target, 0, x.now()+1)
	x.run()
	x.verifyOp(demand)
	if triggerRead != nil {
		x.verifyOp(triggerRead)
	}
	if !scheduled || !merged || x.executor.Stats().MapCompleted != 1 || x.p.DemandVisibility.ProactiveServices != 1 || x.p.DemandVisibility.Snapshot().Faults != 0 || len(x.events(0, isPull)) != 0 {
		t.Fatal("demand did not join actual proactive service", merged, x.executor.Stats(), x.p.DemandVisibility.Snapshot())
	}
	if e := x.executor.Check(); e != nil {
		t.Fatal(e)
	}
	x.finish()
}

func TestP8BNativeIdentityAndDuplicateGuards(t *testing.T) {
	for _, kind := range []string{"stale_generation", "wrong_process", "moving_page", "invalid_requester", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			x := p8New(t, "map")
			var receipt *vm.PageActionRsp
			service := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().GetPortByName("PageActions")
			service.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos == sim.HookPosPortMsgSend {
					if r, ok := h.Item.(*vm.PageActionRsp); ok {
						v := *r
						receipt = &v
					}
				}
			}})
			x.train(1, 0, x.target, 4, true)
			x.train(2, 0, x.q, 4, false)
			x.read(2, 0, x.stridePage, 0)
			changed := false
			x.executor.GetPortByName("Control").AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend || changed {
					return
				}
				q, ok := h.Item.(*vm.PageActionReq)
				if !ok {
					return
				}
				changed = true
				switch kind {
				case "stale_generation":
					q.Expected.Allocation++
				case "wrong_process":
					q.PID++
				case "moving_page":
					q.Kind = "migrate"
					q.Destination = 2
				case "invalid_requester":
					q.Requester = 0
				}
			}})
			x.armed = true
			x.armGPU = 2
			x.armCU = 0
			x.armVA = uint64(x.stridePage)
			x.read(2, 0, x.stridePage, 64)
			s := x.executor.Stats()
			if !changed || len(x.events(0, isPull)) != 0 {
				t.Fatal("native guard fixture not reached")
			}
			if kind != "duplicate" {
				if s.Failed != 1 || s.Completed != 0 || x.p.DemandVisibility.ProactiveServices != 0 || x.c.PPC.SnapshotStats().Confirmed != 0 {
					t.Fatal("invalid operation succeeded", s)
				}
			} else {
				before := s
				if _, e := x.c.Handoff(x.handoffs[1].Prediction, ""); e != nil {
					t.Fatal(e)
				}
				x.run()
				if s = x.executor.Stats(); s.Issued != before.Issued || s.Completed != before.Completed || s.Duplicate != 1 {
					t.Fatal("duplicate prediction issued another native operation", s)
				}
				if receipt == nil {
					t.Fatal("missing real completed receipt")
				}
				x.schedule(x.now()+1, func() {
					receipt.SendTime = x.p.Engine.CurrentTime()
					if e := service.Send(receipt); e != nil {
						t.Fatal("could not inject duplicate real receipt")
					}
				})
				x.run()
				if s = x.executor.Stats(); s.Completed != 1 || s.RejectedResponses != 1 || x.c.PPC.SnapshotStats().Confirmed != 1 {
					t.Fatal("duplicate physical receipt double-confirmed PPC", s)
				}
			}
			owner, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
			if owner.DeviceID != 1 {
				t.Fatal("rejected action changed owner")
			}
			x.finish()
		})
	}
}

func TestP8BOwnerTransitionDuringPendingIsRejected(t *testing.T) {
	x := p8New(t, "map")
	before, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	x.train(1, 0, x.target, 4, true)
	x.train(2, 0, x.q, 4, false)
	x.read(2, 0, x.stridePage, 0)
	seen := false
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component()
	m.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookPageAction {
			return
		}
		o := h.Item.(vm.PageActionObservation)
		if o.Stage != "admitted" || o.Request.Kind != "map" {
			return
		}
		seen = true
		if x.p.DemandVisibility.Snapshot().Pending != 1 {
			t.Fatal("not actually pending")
		}
		var bad interface{}
		func() { defer func() { bad = recover() }(); x.p.Driver.Remap(x.ctx, uint64(x.target), 4096, 2) }()
		if bad == nil {
			t.Fatal("moving stationary mapping accepted")
		}
		if e := x.p.Driver.FreeMemory(x.ctx, x.target); e == nil {
			t.Fatal("pending mapping frame released")
		}
	}})
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	after, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if !seen || after != before || x.executor.Stats().MapCompleted != 1 {
		t.Fatal("guarded mapping failed or changed owner")
	}
	x.finish()
}

func TestP8BDisabledExecutorDoesNothing(t *testing.T) {
	if x, e := active.Attach(nil, nil, active.Config{}); e != nil || x != nil {
		t.Fatal("disabled active path installed state")
	}
}

func TestP8DOriginalPPCDirtyMigration(t *testing.T) {
	x := p8New(t, "migrate")
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 1, x.u, 4, true)
	expected := pattern(2)
	// Real source-cache writes occur after the source's earlier count report.
	// PPC uses that last reported estimate, not a fabricated current counter.
	for off := 0; off < 4096; off += 64 {
		x.access(1, uint64(off), expected[off:off+64], true)
	}
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	observed := 0
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		if a := x.p.MigrationEpochs.Active(); a != nil {
			observed++
			p, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
			owner := uint64(1)
			if a.Stage == "committed" {
				owner = 2
			}
			if p.DeviceID != owner {
				t.Fatal("PPC migration committed destination early", a.Stage, p)
			}
		}
	}})
	start := len(x.r.Events)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if observed == 0 || s.Migrations != 1 || s.MigrationBytes != 4096 || s.MapCompleted != 0 || x.c.PPC.SnapshotStats().Confirmed != 1 {
		t.Fatal("original cost-aware migration did not physically complete", s, x.c.PPC.SnapshotStats())
	}
	nativeID := x.p.MigrationEpochs.History()[0].Token.RequestID
	validateCopyWithRelease(t, x.fixture, start, expected, func(e event) bool { return e.Type == "*vm.PageActionRsp" && e.Action == "send" && e.RspTo == nativeID })
	x.readPage(2, expected)
	oldHolder := p3Issue(x.fixture, 1, 1, x.u, 0, x.now()+1)
	oldHolder.Expected = expected[:64]
	x.run()
	x.verifyOp(oldHolder)
	if e := x.executor.Check(); e != nil {
		t.Fatal(e)
	}
	final := x.snapshot().Page
	history := x.p.MigrationEpochs.History()
	if final.DeviceID != 2 || !final.IsPinned || final.IsMigrating || len(history) != 1 || history[0].ActionID == "" || history[0].Stage != "complete" {
		t.Fatal("unverified active epoch", history, final)
	}
	x.finish()
}

func TestP8CUnknownEvidenceNeverExecutes(t *testing.T) {
	t.Run("unknown_count", func(t *testing.T) {
		x := p8New(t, "map")
		x.train(2, 0, x.q, 1, true)
		s := x.executor.Stats()
		if s.Issued != 0 || s.Deferred != 1 || x.c.PPC.SnapshotStats().Confirmed != 0 {
			t.Fatal("unknown count executed", s)
		}
		x.finish()
	})
	t.Run("unknown_cost", func(t *testing.T) {
		x := p8New(t, "map", func(c *ppc.Config) { c.Costs = nil })
		x.train(1, 0, x.target, 4, true)
		x.train(2, 0, x.q, 4, false)
		x.read(2, 0, x.stridePage, 0)
		x.armed = true
		x.armGPU = 2
		x.armCU = 0
		x.armVA = uint64(x.stridePage)
		x.read(2, 0, x.stridePage, 64)
		s := x.executor.Stats()
		if s.Issued != 0 || s.Deferred == 0 || x.c.PPC.SnapshotStats().Confirmed != 0 {
			t.Fatal("unknown cost executed", s)
		}
		x.finish()
	})
}

func TestP8CCancelBeforeIssuePreventsPhysicalAction(t *testing.T) {
	x := p8New(t, "map")
	x.train(1, 0, x.target, 4, true)
	x.train(2, 0, x.q, 4, false)
	x.read(2, 0, x.stridePage, 0)
	x.cancelBeforeIssue = true
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if s.Issued != 0 || s.Completed != 0 || s.Failed != 1 || x.c.PPC.SnapshotStats().Cancelled != 1 || x.p.DemandVisibility.ProactiveServices != 0 {
		t.Fatal("cancelled decision physically executed", s)
	}
	x.finish()
}

func TestP8EOnePredictionMapsAndMigrates(t *testing.T) {
	x := p8New(t, "combined")
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 0, x.target, 28, true)
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	start := len(x.r.Events)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if s.MapCompleted != 1 || s.Migrations != 1 || s.Completed != 2 || s.MigrationBytes != 4096 || x.c.PPC.SnapshotStats().Confirmed != 2 {
		t.Fatal("one original prediction did not complete both real actions", s, x.c.PPC.SnapshotStats())
	}
	if len(x.handoffs) != 3 {
		t.Fatal("unexpected trigger population")
	}
	h := x.handoffs[2]
	if len(h.Prediction.Candidates) != 2 || h.Batch == nil || len(h.Batch.Entries) != 3 || h.Batch.Entries[1].Action != ppc.MapRemotePTEOnly || h.Batch.Entries[2].Action != ppc.Migrate {
		t.Fatal("actual MMP/PPC split decision lost", h)
	}
	for i, c := range h.Prediction.Candidates {
		if c.EstimatedAccesses == nil || *c.EstimatedAccesses != 28 || c.EstimateEvidence == nil || h.Batch.Entries[i+1].UsedRequesterEstimate == nil || *h.Batch.Entries[i+1].UsedRequesterEstimate != 28 {
			t.Fatal("original estimate/provenance dropped", c)
		}
	}
	for _, entry := range h.Batch.Entries[1:] {
		state, ok := x.c.PPC.Snapshot(entry.Request.Page)
		if !ok || state.Pending != nil {
			t.Fatal("physical receipt left logical proposal pending")
		}
	}
	nativeID := x.p.MigrationEpochs.History()[0].Token.RequestID
	validateCopyWithRelease(t, x.fixture, start, pattern(1), func(e event) bool { return e.Type == "*vm.PageActionRsp" && e.Action == "send" && e.RspTo == nativeID })
	remoteStart := len(x.r.Events)
	x.read(2, 0, x.target, 0)
	if len(x.events(remoteStart, isRemote)) != 1 {
		t.Fatal("PTE-only page did not stay remote")
	}
	localStart := len(x.r.Events)
	x.read(2, 0, x.u, 0)
	if len(x.events(localStart, isRemote)) != 0 {
		t.Fatal("migrated page did not become local")
	}
	p, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if p.DeviceID != 1 || x.snapshot().Page.DeviceID != 2 || x.p.DemandVisibility.ProactiveServices != 1 {
		t.Fatal("combined physical placement invalid")
	}
	x.finish()
}

func p8IncompleteCopy(t *testing.T, modes ...string) *p8Fixture {
	return p8IncompleteCopySetup(t, nil, modes...)
}

func p8IncompleteCopySetup(t *testing.T, setup func(*p8Fixture), modes ...string) *p8Fixture {
	t.Helper()
	mode := "migrate"
	if len(modes) > 0 {
		mode = modes[0]
	}
	x := p8New(t, mode)
	if setup != nil {
		setup(x)
	}
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	corrupted := false
	for _, controller := range x.p.GPUs[1].MemControllers {
		for _, port := range controller.(sim.PortOwner).Ports() {
			port.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend || corrupted {
					return
				}
				r, ok := h.Item.(*mem.WriteDoneRsp)
				if !ok || r.Dst.Component() != x.p.GPUs[1].PMC {
					return
				}
				a := x.p.MigrationEpochs.Active()
				if a == nil || a.ActionID == "" || a.Stage != "copy_started" {
					return
				}
				corrupted = true
				r.RespondTo = "controlled_missing_active_copy_ack"
			}})
		}
	}
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	o := p3Issue(x.fixture, 2, 0, x.stridePage, 64, x.now()+1)
	if e := x.executor.RunChecked(); e == nil {
		t.Fatal("incomplete native operation reported successful experiment")
	}
	x.verifyOp(o)
	a := x.p.MigrationEpochs.Active()
	_, writes, copied, _ := x.p.GPUs[1].PMC.InspectEpochCopy()
	if !corrupted || a == nil || a.Stage != "copy_started" || writes != 1 || copied != 4032 || x.snapshot().Page.DeviceID != 1 || x.executor.Stats().Completed != 0 || x.c.PPC.SnapshotStats().Confirmed != 0 || x.c.PPC.SnapshotStats().Pending != 1 {
		t.Fatal("active partial copy did not fail closed", a, x.executor.Stats(), x.c.PPC.SnapshotStats())
	}
	if e := x.p.Driver.FreeMemory(x.ctx, x.u); e == nil {
		t.Fatal("unfinished operation released a referenced frame")
	}
	if root := os.Getenv("LIBRA_P8_OUT"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(map[string]interface{}{"status": "INCOMPLETE; recovery BLOCKED", "error": x.executor.Check().Error(), "epoch": a, "acknowledged_bytes": copied, "pending_copy_writes": writes, "executor": x.executor.Stats(), "ppc": x.c.PPC.SnapshotStats(), "physical": x.r}, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, "incomplete.json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "actions-incomplete.jsonl"), x.audit.Bytes(), 0644); e != nil {
			t.Fatal(e)
		}
	}
	return x
}

func TestP8DIncompleteCopyIsFatalDiagnostic(t *testing.T) {
	p8IncompleteCopy(t)
	t.Log("PASS fail-stop assertions; post-control recovery remains BLOCKED, not implemented")
}

// A quiescent native remap creates a new allocation binding without a new CU
// observation for that candidate. The actor must not silently replace the
// observed generation with the fresh one and execute old estimate evidence.
func TestP8CChangedObservedGenerationRejectsAction(t *testing.T) {
	x := p8New(t, "migrate")
	x.addr = x.u
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	_, before, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	x.p.Driver.Remap(x.ctx, uint64(x.u), 4096, 1)
	_, after, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if before == after {
		t.Fatal("native remap did not change generation")
	}
	x.armed, x.armGPU, x.armCU, x.armVA = true, 2, 0, uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	s := x.executor.Stats()
	if s.Issued != 0 || s.Completed != 0 || s.Failed != 1 || x.c.PPC.SnapshotStats().Confirmed != 0 || len(x.events(0, isPull)) != 0 {
		t.Fatal("stale observed candidate binding submitted as a fresh operation", before, after, s)
	}
	x.finish()
}
