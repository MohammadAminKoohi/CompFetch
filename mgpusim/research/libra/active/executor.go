// Package active is the bounded default-OFF physical consumer of the original
// MMP/estimator/PPC pipeline. It owns no predictor or migration policy.
package active

import (
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"io"
	"reflect"
)

type Config struct {
	LegacyProtocol              bool // explicit pre-P9J retained/pinned compatibility diagnostics
	Enabled, AllowMigration     bool
	MigrationOnly               bool // diagnostic action mask: mapping proposals stay unexecuted.
	PID                         vm.PID
	MaxActions, MaxObservations int
	Audit                       io.Writer
}
type Audit struct {
	ObservedThrough uint64 `json:",omitempty"` // last actual P3 record before this native audit
	Epoch           *vm.MigrationSnapshot
	TimeS           float64
	Stage           string
	Handoff         *pipeline.Handoff
	Decision        *ppc.Decision
	Request         *vm.PageActionReq
	Response        *vm.PageActionRsp
	Native          *vm.PageActionObservation
	Failure         string
}
type Stats struct{ Offered, Deferred, NoAction, Rejected, Issued, Admitted, Completed, Failed, Duplicate, RejectedResponses, MapCompleted, Migrations, MigrationBytes uint64 }
type operation struct {
	handoff  pipeline.Handoff
	decision ppc.Decision
	request  *vm.PageActionReq
}
type Executor struct {
	*sim.TickingComponent
	p             *runner.Platform
	c             *pipeline.Connection
	cfg           Config
	port, service sim.Port
	queue         []*operation
	current       *operation
	seen          map[string]lt.Record
	decisions     map[string]bool
	last          lt.Record
	enc           *json.Encoder
	err           error
	stats         Stats
}
type hook struct{ f func(sim.HookCtx) }

func (h *hook) Func(c sim.HookCtx) { h.f(c) }

// Attach installs no hooks, ports, callbacks or policy in OFF mode. When ON,
// the caller supplies the existing pipeline.Connection, never a replacement.
func Attach(p *runner.Platform, c *pipeline.Connection, cfg Config) (*Executor, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if p == nil || c == nil || cfg.Audit == nil || cfg.PID == 0 || (len(p.GPUs) != 2 && len(p.GPUs) != 4) || p.MigrationEpochs == nil || p.MigrationEpochs.GPUCount() != len(p.GPUs) || cfg.MaxActions < 1 || cfg.MaxActions > vm.MaxPageActionHistory || cfg.MaxObservations < 1 || cfg.MaxObservations > 1000000 {
		return nil, fmt.Errorf("invalid bounded active configuration")
	}
	if _, ok := p.Engine.(*sim.SerialEngine); !ok {
		return nil, fmt.Errorf("active pilot requires serial engine")
	}
	if cfg.AllowMigration && !cfg.LegacyProtocol && !p.MigrationEpochs.LifecycleEnabled() {
		if e := p.EnableMigrationLifecycle(); e != nil {
			return nil, e
		}
	}
	m := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if e := m.EnablePageActions(cfg.PID, cfg.MaxActions); e != nil {
		return nil, e
	}
	x := &Executor{p: p, c: c, cfg: cfg, service: m.GetPortByName("PageActions"), seen: map[string]lt.Record{}, decisions: map[string]bool{}, enc: json.NewEncoder(cfg.Audit)}
	x.TickingComponent = sim.NewTickingComponent("LIBRA.Active", p.Engine, sim.GHz, x)
	x.port = sim.NewLimitNumMsgPort(x, 16, "LIBRA.Active.Control")
	x.AddPort("Control", x.port)
	link := sim.NewDirectConnection("LIBRA.Active.ControlBus", p.Engine, sim.GHz)
	link.PlugIn(x.port, 16)
	link.PlugIn(x.service, 16)
	if e := c.SetActionSink(x.enqueue); e != nil {
		return nil, e
	}
	// Observation callbacks only enqueue. Scheduling occurs outside component
	// and collector locks, after the enclosing real simulator event returns.
	p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosAfterEvent && x.current == nil && len(x.queue) > 0 && x.err == nil {
			x.TickLater(p.Engine.CurrentTime())
		}
	}})
	m.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookPageAction {
			return
		}
		o := h.Item.(vm.PageActionObservation)
		if o.Stage == "admitted" {
			x.stats.Admitted++
		}
		x.log(Audit{Stage: "native_" + o.Stage, Native: &o})
	}})
	p.Driver.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookMigrationEpoch {
			return
		}
		s := h.Item.(vm.MigrationSnapshot)
		if s.ActionID != "" {
			x.log(Audit{Stage: "epoch_" + s.Stage, Epoch: &s})
		}
	}})
	return x, nil
}
func (x *Executor) log(a Audit) {
	if x.err != nil {
		return
	}
	a.TimeS = float64(x.p.Engine.CurrentTime())
	a.ObservedThrough = x.last.EventID
	if e := x.enc.Encode(a); e != nil {
		x.err = e
	}
}

// Observe is called for the exact authentic P3 record, before its pipeline step.
func (x *Executor) Observe(r lt.Record) error {
	if x.err != nil {
		return x.err
	}
	if e := r.Validate(); e != nil {
		return e
	}
	if r.EventID <= x.last.EventID || r.Time < x.last.Time {
		return fmt.Errorf("active observation order decreases")
	}
	if _, ok := x.seen[r.RequestID]; !ok && len(x.seen) >= x.cfg.MaxObservations {
		return fmt.Errorf("active origin ledger full")
	}
	x.seen[r.RequestID] = r
	x.last = r
	return nil
}
func (x *Executor) HoldObservedPage(r lt.Record) bool {
	return x.current != nil && x.current.decision.Request.Page == (ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN})
}

func (x *Executor) enqueue(h pipeline.Handoff) error {
	if x.err != nil {
		return x.err
	}
	if h.Batch == nil {
		return fmt.Errorf("active consumer requires original PPC batch")
	}
	if h.Batch.Duplicate {
		x.stats.Duplicate++
		x.log(Audit{Stage: "duplicate_handoff", Handoff: &h})
		return x.err
	}
	// Freeze, do not reconstruct: original Prediction, entries, monitor evidence
	// and original decision objects are retained together for the whole operation.
	b, e := json.Marshal(h)
	if e != nil {
		return e
	}
	var frozen pipeline.Handoff
	if e = json.Unmarshal(b, &frozen); e != nil {
		return e
	}
	for _, d := range frozen.Batch.Entries {
		x.stats.Offered++
		if x.cfg.MigrationOnly && d.Action == ppc.MapRemotePTEOnly {
			x.stats.NoAction++
			x.log(Audit{Stage: "mode_withheld_mapping", Handoff: &frozen, Decision: &d})
			continue
		}
		if d.Action != ppc.Migrate && d.Action != ppc.MapRemotePTEOnly {
			switch d.Action {
			case ppc.Defer:
				x.stats.Deferred++
			case ppc.NoOp:
				x.stats.NoAction++
			case ppc.Reject:
				x.stats.Rejected++
			default:
				return fmt.Errorf("unknown PPC action")
			}
			x.log(Audit{Stage: "no_physical_action", Handoff: &frozen, Decision: &d})
			continue
		}
		if x.decisions[d.ID] {
			x.stats.Duplicate++
			continue
		}
		if len(x.decisions) >= x.cfg.MaxActions {
			return fmt.Errorf("active action bound exhausted")
		}
		observed, ok := x.seen[frozen.Prediction.RequestID]
		state, present := x.c.PPC.Snapshot(d.Request.Page)
		if !ok || uint64(observed.PID) != frozen.Prediction.PID || observed.GPU != frozen.Prediction.GPU || observed.CU != frozen.Prediction.CU || frozen.Prediction.PID != uint64(x.cfg.PID) || d.Request.Event != frozen.Prediction.Event || !present || state.Pending == nil || !reflect.DeepEqual(*state.Pending, d) || d.From == nil || d.ID == "" {
			return fmt.Errorf("original prediction/decision/origin mismatch")
		}
		p, binding, found := x.p.Driver.InspectBinding(x.cfg.PID, d.Request.Page.VPN*4096)
		// Preserve observed generation evidence from the original pipeline. A
		// fresh authoritative snapshot cannot make an older estimate current.
		var observedBinding vm.MappingIdentity
		observedGeneration := false
		for _, record := range x.c.NativeBindings() {
			if record.Page == d.Request.Page {
				observedBinding, observedGeneration = record.Identity, true
				break
			}
		}
		q := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: sim.GetIDGenerator().Generate(), Src: x.port, Dst: x.service}, DecisionID: d.ID, PredictionRequestID: frozen.Prediction.RequestID, EventID: frozen.Prediction.Sequence, PID: x.cfg.PID, VAddr: d.Request.Page.VPN * 4096, Requester: uint64(frozen.Prediction.GPU), CU: uint64(frozen.Prediction.CU), Destination: uint64(d.To), Owner: uint64(*d.From), Expected: observedBinding, Kind: "map"}
		if d.Action == ppc.Migrate {
			q.Kind = "migrate"
		}
		x.decisions[d.ID] = true
		op := &operation{frozen, d, q}
		if !observedGeneration || binding != observedBinding {
			if e = x.fail(op, "unobserved_or_stale_native_binding"); e != nil {
				return e
			}
			continue
		}
		if !found || !p.Valid || p.DeviceID != q.Owner || p.IsMigrating || (q.Kind == "migrate" && !x.cfg.AllowMigration) {
			if e = x.fail(op, "active_preflight_rejected"); e != nil {
				return e
			}
			continue
		}
		x.queue = append(x.queue, op)
		x.log(Audit{Stage: "queued", Handoff: &op.handoff, Decision: &op.decision, Request: q})
	}
	return x.err
}

func (x *Executor) cause(id string) mmp.Cause {
	return mmp.Cause{ID: "native_action:" + id, Sequence: x.last.EventID, TimeS: float64(x.p.Engine.CurrentTime())}
}
func (x *Executor) fail(op *operation, why string) error {
	_, e := x.c.Outcome(ppc.Outcome{DecisionID: op.decision.ID, Page: op.decision.Request.Page, From: *op.decision.From, To: op.decision.To, Status: "failure", Cause: x.cause(op.decision.ID + ":failure"), Evidence: "native_precontrol_rejection:" + why})
	if e != nil {
		return e
	}
	x.stats.Failed++
	x.log(Audit{Stage: "rejected", Handoff: &op.handoff, Decision: &op.decision, Request: op.request, Failure: why})
	return x.err
}

func (x *Executor) Tick(now sim.VTimeInSec) bool {
	if x.err != nil {
		return false
	}
	if msg := x.port.Peek(); msg != nil {
		r, ok := msg.(*vm.PageActionRsp)
		op := x.current
		if !ok || op == nil || r.Src != x.service || r.RespondTo != op.request.ID || r.DecisionID != op.decision.ID {
			x.stats.RejectedResponses++
			x.port.Retrieve(now)
			return true
		}
		if r.Failure != "" {
			x.err = x.fail(op, r.Failure)
		} else {
			x.err = x.complete(op, r)
		}
		x.port.Retrieve(now)
		x.current = nil
		return true
	}
	if x.current != nil || len(x.queue) == 0 {
		return false
	}
	op := x.queue[0]
	logical, known := x.c.PPC.Snapshot(op.decision.Request.Page)
	if !known || logical.Pending == nil || !reflect.DeepEqual(*logical.Pending, op.decision) {
		x.stats.Failed++
		x.log(Audit{Stage: "cancelled_before_issue", Decision: &op.decision, Request: op.request})
		x.queue = x.queue[1:]
		return true
	}
	// A new modeled local count carries its own native monitor lifetime. A
	// current candidate binding cannot revive retired/changed monitor evidence.
	proofs := []*mmp.MonitorEvidence{op.handoff.Prediction.Initiating.EstimateEvidence}
	if op.decision.UsedSourceEvidence != nil {
		proofs = append(proofs, op.decision.UsedSourceEvidence.Monitor)
	}
	for _, proof := range proofs {
		if proof != nil && proof.Label.NativeLocal() {
			t := proof.Token
			page, identity, ok := x.p.Driver.InspectBinding(vm.PID(t.PID), t.VPN*4096)
			if !x.c.MMP.MonitorValid(t) || !ok || !page.Valid || page.IsMigrating || page.DeviceID != uint64(t.GPU) || identity.Allocation != t.Allocation || identity.Version != t.Mapping {
				x.err = x.fail(op, "stale_local_counter_monitor")
				x.queue = x.queue[1:]
				return true
			}
		}
	}
	p, b, found := x.p.Driver.InspectBinding(x.cfg.PID, op.request.VAddr)
	if !found || b != op.request.Expected || p.DeviceID != op.request.Owner || p.IsMigrating {
		x.err = x.fail(op, "stale_before_issue")
		x.queue = x.queue[1:]
		return true
	}
	op.request.SendTime = now
	if x.port.Send(op.request) != nil {
		return false
	}
	x.queue = x.queue[1:]
	x.current = op
	x.stats.Issued++
	x.log(Audit{Stage: "issued", Handoff: &op.handoff, Decision: &op.decision, Request: op.request})
	return true
}

func (x *Executor) complete(op *operation, r *vm.PageActionRsp) error {
	q := op.request
	p, b, found := x.p.Driver.InspectBinding(q.PID, q.VAddr)
	if !found || !p.Valid || p != r.Page || b != r.Binding || b.Allocation != q.Expected.Allocation {
		return fmt.Errorf("fatal: physical receipt is stale or inconsistent")
	}
	if q.Kind == "map" {
		request := &vm.TranslationReq{PID: q.PID, VAddr: q.VAddr, DeviceID: q.Requester}
		if p.DeviceID != q.Owner || b != q.Expected || r.Epoch != nil || x.p.DemandVisibility == nil || !x.p.DemandVisibility.Validate(request, r.Visibility) {
			return fmt.Errorf("fatal: unverified PTE-only completion")
		}
	} else {
		s := r.Epoch
		if s == nil || s.ActionID != q.DecisionID || s.Token.RequestID != q.ID || s.Token.PID != q.PID || s.Token.VAddr != q.VAddr || s.Token.SourceGPU != q.Owner || s.Token.DestinationGPU != q.Destination || s.Token.Allocation != q.Expected.Allocation || s.Token.Mapping != q.Expected.Version || s.Stage != "complete" || s.Bytes != 4096 || s.Committed != p || p.DeviceID != q.Destination || (!x.cfg.LegacyProtocol && (!s.SourceReleased || !s.SourceRetired || s.SourceRetained || p.IsPinned)) || s.ValidateEvidence(float64(x.p.Engine.CurrentTime())) != nil {
			return fmt.Errorf("fatal: unverified migration completion")
		}
		if q.Destination != q.Requester && (x.p.DemandVisibility == nil || !x.p.DemandVisibility.Validate(&vm.TranslationReq{PID: q.PID, VAddr: q.VAddr, DeviceID: q.Requester}, r.Visibility)) {
			return fmt.Errorf("fatal: unverified coordinated requester mapping")
		}
	}
	o := ppc.Outcome{DecisionID: op.decision.ID, Page: op.decision.Request.Page, From: *op.decision.From, To: op.decision.To, Status: "success", Cause: x.cause(op.decision.ID + ":success"), Evidence: "timed_mgpusim_native_ack:" + r.ID, SourceReleased: r.Epoch != nil && r.Epoch.SourceReleased, RequesterMapped: q.Kind == "map" || q.Requester != q.Destination}

	result, e := x.c.Outcome(o)
	if e != nil {
		return e
	}
	if result.Status != "success" {
		return fmt.Errorf("fatal: physical outcome did not match pending PPC proposal")
	}
	x.stats.Completed++
	if q.Kind == "map" {
		x.stats.MapCompleted++
	} else {
		x.stats.Migrations++
		x.stats.MigrationBytes += r.Epoch.Bytes
	}
	x.log(Audit{Stage: "confirmed", Handoff: &op.handoff, Decision: &op.decision, Request: q, Response: r})
	return x.err
}
func (x *Executor) Stats() Stats { return x.stats }
func (x *Executor) Check() error {
	if x.err != nil {
		return x.err
	}
	if x.current != nil || len(x.queue) > 0 {
		return fmt.Errorf("fatal/incomplete active operation; no retry or reclamation")
	}
	return x.p.Driver.CheckMemoryFailures()
}
func (x *Executor) RunChecked() error {
	if e := x.p.Engine.Run(); e != nil {
		return e
	}
	return x.Check()
}
