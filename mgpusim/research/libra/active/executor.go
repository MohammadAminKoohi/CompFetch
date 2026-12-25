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
	SerialActions               bool // compatibility: wait for every native ACK before next FIFO issue
	LegacyProtocol              bool // explicit pre-P9J retained/pinned compatibility diagnostics
	Enabled, AllowMigration     bool
	MigrationOnly               bool // diagnostic action mask: mapping proposals stay unexecuted.
	PID                         vm.PID
	MaxActions, MaxObservations int
	Audit                       io.Writer
	LookupPageCompBytes         func(pid vm.PID, vaddr uint64) int // optional actual lossless compressed bytes from PMC
	EnableBatching              bool                               // coalesce ready queued Migrate ops within W_max 64 KiB fragment
	WireBudgetBytes             uint64                             // W_max wire budget when EnableBatching is true (default 16384 B)
	OnLocalPoolOp               func(d ppc.Decision) error         // optional handler for PromoteLocalPool / DemoteLocalPool
	EnsureDestFrame             func(destGPU uint64, incoming ppc.PageKey, demoteVictim *ppc.PageKey, needed uint64, wake func()) bool
}
type Audit struct {
	ObservedThrough   uint64 `json:",omitempty"` // last actual P3 record before this native audit
	Epoch             *vm.MigrationSnapshot
	TimeS             float64
	Stage             string
	Handoff           *pipeline.Handoff
	Decision          *ppc.Decision
	Request           *vm.PageActionReq
	Response          *vm.PageActionRsp
	Native            *vm.PageActionObservation
	Failure           string
	RequesterEvidence *mmp.MonitorEvidence `json:",omitempty"`
}
type Stats struct {
	Offered, Deferred, NoAction, Rejected, Issued, Admitted, Completed, Failed, Duplicate, RejectedResponses, MapCompleted, Migrations, MigrationBytes, WaitingRetained, Resumed, RetiredWaiters uint64
	BatchEpochs, LocalPoolOps, PeakConcurrentMigrations                                                                                                                                     uint64
}
type operation struct {
	handoff        pipeline.Handoff
	decision       ppc.Decision
	request        *vm.PageActionReq
	requesterProof *mmp.MonitorEvidence
	companions     []*operation // additional same-fragment decisions batched into this request
	isEvict        bool         // real timed victim eviction back to HomeOwner inside F
	onEvictDone    func()
}

// observedOrigin retains exactly the original source fields used at admission.
// The immutable full prediction/handoff and event records remain separately
// recorded; no source identity is evicted to fit the host budget.
type observedOrigin struct {
	PID     uint32
	GPU, CU int
}

type Executor struct {
	*sim.TickingComponent
	p             *runner.Platform
	c             *pipeline.Connection
	cfg           Config
	port, service sim.Port
	queue         []*operation
	queuedMaps    int          // readiness count for this same queue, not another scheduler
	physical      *operation   // first in-flight native migration (kept in sync with physicals[0])
	physicals     []*operation // up to MaxConcurrentEpochs (1 or 2) disjoint in-flight migrations
	current       *operation
	other         []*operation // bounded native in-flight correlation, not a policy queue
	exactBlocked    bool // cached when fast-path pairMask says disjoint but ScopedParticipants overlaps
	waitingForFrame bool // true while EnsureDestFrame is awaiting async local pool demote
	hasLastResume   bool
	lastResumeTime  sim.VTimeInSec
	seen            map[string]observedOrigin
	decisions     map[string]bool
	waiting       map[waitingKey]deferredOrigin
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
	if p == nil || c == nil || cfg.Audit == nil || cfg.PID == 0 || (len(p.GPUs) != 2 && len(p.GPUs) != 4) || p.MigrationEpochs == nil || p.MigrationEpochs.GPUCount() != len(p.GPUs) || cfg.MaxActions < 1 || cfg.MaxActions > vm.MaxPageActionHistory || cfg.MaxObservations < 1 || cfg.MaxObservations > 8000000 {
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
	x := &Executor{p: p, c: c, cfg: cfg, service: m.GetPortByName("PageActions"), seen: map[string]observedOrigin{}, decisions: map[string]bool{}, waiting: map[waitingKey]deferredOrigin{}, enc: json.NewEncoder(cfg.Audit)}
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
		if h.Pos == sim.HookPosAfterEvent && x.err == nil {
			if x.canIssue() {
				x.TickLater(p.Engine.CurrentTime())
			} else if x.current == nil && len(x.waiting) > 0 {
				now := p.Engine.CurrentTime()
				if !x.hasLastResume || now != x.lastResumeTime {
					if x.resumeReady() {
						x.hasLastResume = false
						x.TickLater(now)
					} else {
						x.hasLastResume = true
						x.lastResumeTime = now
					}
				}
			}
		}
	}})
	m.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookPageAction {
			return
		}
		o := h.Item.(vm.PageActionObservation)
		if o.Stage == "admitted" {
			x.stats.Admitted++
			if o.Request.Kind == "map" {
				q := o.Request
				if x.findOperation(q.ID) == nil {
					x.err = fmt.Errorf("native map admission lacks original operation")
					return
				}
				x.err = c.PhysicalAdmission(ppc.PageKey{PID: uint64(q.PID), VPN: q.VAddr / 4096}, q.DecisionID, q.ID, int(q.Owner), int(q.Destination), x.cause(q.DecisionID+":admitted"))
			}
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
	x.seen[r.RequestID] = observedOrigin{PID: r.PID, GPU: r.GPU, CU: r.CU}
	x.last = r
	return nil
}
func (x *Executor) HoldObservedPage(r lt.Record) bool {
	if x.current != nil && opCoversPage(x.current, uint64(r.PID), r.VPN) {
		return true
	}
	for _, op := range x.other {
		if opCoversPage(op, uint64(r.PID), r.VPN) {
			return true
		}
	}
	return false
}

func opCoversPage(op *operation, pid, vpn uint64) bool {
	if op.decision.Request.Page.PID == pid && op.decision.Request.Page.VPN == vpn {
		return true
	}
	for _, comp := range op.companions {
		if comp.decision.Request.Page.PID == pid && comp.decision.Request.Page.VPN == vpn {
			return true
		}
	}
	return false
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
		if err := x.accept(frozen, d, nil); err != nil {
			return err
		}
	}
	return x.err
}

// accept consumes the actual decision, retaining the unchanged original handoff.
func (x *Executor) accept(frozen pipeline.Handoff, d ppc.Decision, original *vm.MappingIdentity) error {
	x.stats.Offered++
	if x.cfg.MigrationOnly && d.Action == ppc.MapRemotePTEOnly {
		x.stats.NoAction++
		x.log(Audit{Stage: "mode_withheld_mapping", Handoff: &frozen, Decision: &d})
		return x.err
	}
	if d.Action == ppc.PromoteLocalPool || d.Action == ppc.DemoteLocalPool {
		if x.cfg.OnLocalPoolOp != nil {
			if err := x.cfg.OnLocalPoolOp(d); err != nil {
				return err
			}
			x.stats.LocalPoolOps++
		} else {
			x.stats.NoAction++
		}
		x.log(Audit{Stage: "local_pool_op", Handoff: &frozen, Decision: &d})
		return x.err
	}
	if d.Action != ppc.Migrate && d.Action != ppc.MapRemotePTEOnly {
		switch d.Action {
		case ppc.Defer:
			x.stats.Deferred++
			if d.Reason == "pending_action" {
				if err := x.retain(frozen, d); err != nil {
					return err
				}
			}
		case ppc.NoOp:
			x.stats.NoAction++
		case ppc.Reject:
			x.stats.Rejected++
		default:
			return fmt.Errorf("unknown PPC action")
		}
		x.log(Audit{Stage: "no_physical_action", Handoff: &frozen, Decision: &d})
		return x.err
	}
	if x.decisions[d.ID] {
		x.stats.Duplicate++
		return x.err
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
	op := &operation{handoff: frozen, decision: d, request: q, requesterProof: state.Demands[d.Request.Event.GPU].Monitor}
	if original != nil && !x.validDeferredBinding(d.Request.Page, *original, observedBinding) {
		return x.fail(op, "stale_deferred_native_lifetime")
	}
	if !observedGeneration || binding != observedBinding {
		if e := x.fail(op, "unobserved_or_stale_native_binding"); e != nil {
			return e
		}
		return x.err
	}
	if !found || !p.Valid || p.DeviceID != q.Owner || p.IsMigrating || (q.Kind == "migrate" && !x.cfg.AllowMigration) {
		if e := x.fail(op, "active_preflight_rejected"); e != nil {
			return e
		}
		return x.err
	}
	x.queue = append(x.queue, op)
	x.exactBlocked = false
	if q.Kind == "map" {
		x.queuedMaps++
		if (state.AwaitingHint || state.AwaitingCapacity) && len(state.Waiting) > 0 {
			if err := x.retain(frozen, d); err != nil {
				return err
			}
		}
	}
	x.log(Audit{Stage: "queued", RequesterEvidence: op.requesterProof, Handoff: &op.handoff, Decision: &op.decision, Request: q})
	return x.err
}

func (x *Executor) cause(id string) mmp.Cause {
	return mmp.Cause{ID: "native_action:" + id, Sequence: x.last.EventID, TimeS: float64(x.p.Engine.CurrentTime())}
}
func (x *Executor) fail(op *operation, why string) error {
	all := append([]*operation{op}, op.companions...)
	for _, member := range all {
		_, e := x.c.Outcome(ppc.Outcome{DecisionID: member.decision.ID, Page: member.decision.Request.Page, From: *member.decision.From, To: member.decision.To, Status: "failure", Cause: x.cause(member.decision.ID + ":failure"), Evidence: "native_precontrol_rejection:" + why})
		if e != nil {
			return e
		}
		x.stats.Failed++
		x.log(Audit{Stage: "rejected", Handoff: &member.handoff, Decision: &member.decision, Request: member.request, Failure: why})
	}
	return x.err
}

func (x *Executor) Tick(now sim.VTimeInSec) bool {
	if x.err != nil {
		return false
	}
	if msg := x.port.Peek(); msg != nil {
		r, ok := msg.(*vm.PageActionRsp)
		var op *operation
		if ok {
			op = x.findOperation(r.RespondTo)
		}
		if !ok || op == nil || r.Src != x.service || r.RespondTo != op.request.ID || r.DecisionID != op.decision.ID {
			x.stats.RejectedResponses++
			x.port.Retrieve(now)
			return true
		}
		if r.Failure != "" {
			if op.isEvict {
				x.stats.Failed++
				if op.onEvictDone != nil {
					op.onEvictDone()
				}
			} else {
				x.err = x.fail(op, r.Failure)
			}
		} else if op.isEvict {
			if r.Epoch != nil {
				x.stats.Migrations += uint64(r.Epoch.Token.PageCount())
				x.stats.MigrationBytes += r.Epoch.Bytes
			}
			if op.onEvictDone != nil {
				op.onEvictDone()
			}
		} else {
			x.err = x.complete(op, r)
		}
		x.port.Retrieve(now)
		x.removeOperation(op)
		return true
	}
	if x.cfg.SerialActions && x.current != nil {
		return false
	}
	progressed, err := x.resumeWaiting()
	if err != nil {
		x.err = err
		return false
	}
	if !x.canIssue() {
		return progressed
	}
	index := x.issueIndex()
	if index < 0 {
		x.exactBlocked = true
		return progressed
	}
	x.exactBlocked = false
	op := x.queue[index]
	if x.conflictsWithInFlight(op) {
		x.err = fmt.Errorf("conflicting native operations for one logical page")
		return false
	}
	if !x.verifyOpPreflight(op) {
		return true
	}
	logical, known := x.c.PPC.Snapshot(op.decision.Request.Page)
	if !known || logical.Pending == nil || !reflect.DeepEqual(*logical.Pending, op.decision) {
		x.stats.Failed++
		x.log(Audit{Stage: "cancelled_before_issue", Handoff: &op.handoff, Decision: &op.decision, Request: op.request})
		x.removeQueued(index)
		return true
	}
	// A new modeled local count carries its own native monitor lifetime. A
	// current candidate binding cannot revive retired/changed monitor evidence.
	if reason := x.checkOpMonitorAndBinding(op); reason != "" {
		x.err = x.fail(op, reason)
		x.removeQueued(index)
		return true
	}
	x.removeQueued(index)
	// Real timed eviction back to HomeOwner when destination GPU has 0 free frames
	// (T2, T2+Batch, GRIT without compressed pool). Zero phantom DRAM!
	if op.request.Kind == "migrate" && op.decision.EvictVictim != nil && !op.isEvict {
		if avail, ok := x.p.Driver.AvailablePages(int(op.request.Destination)); ok && avail == 0 {
			vic := *op.decision.EvictVictim
			if vp, vb, vfound := x.p.Driver.InspectBinding(vm.PID(vic.PID), vic.VPN*4096); vfound && vp.Valid && vp.Unified && !vp.IsPinned && !vp.IsMigrating && vp.DeviceID == op.request.Destination {
				if vstate, vsok := x.c.PPC.Snapshot(vic); vsok && vstate.HomeOwner != nil && uint64(*vstate.HomeOwner) != op.request.Destination {
					home := uint64(*vstate.HomeOwner)
					evReq := &vm.PageActionReq{
						MsgMeta:             sim.MsgMeta{ID: sim.GetIDGenerator().Generate(), Src: x.port, Dst: x.service, SendTime: now},
						DecisionID:          op.decision.ID + ":evict",
						PredictionRequestID: op.request.PredictionRequestID,
						EventID:             op.request.EventID,
						PID:                 vm.PID(vic.PID),
						VAddr:               vic.VPN * 4096,
						Requester:           home,
						CU:                  op.request.CU,
						Destination:         home,
						Owner:               op.request.Destination,
						Expected:            vb,
						Kind:                "migrate",
					}
					if x.port.Send(evReq) == nil {
						evOp := &operation{
							handoff:  op.handoff,
							decision: ppc.Decision{ID: evReq.DecisionID, Request: ppc.Request{Page: vic}},
							request:  evReq,
							isEvict:  true,
						}
						if x.current == nil {
							x.current = evOp
						} else {
							x.other = append(x.other, evOp)
						}
						x.physicals = append(x.physicals, evOp)
						x.physical = x.physicals[0]
						x.queue = append([]*operation{op}, x.queue...)
						return true
					}
				}
			}
		}
	}
	// Ensure destination GPU has a free physical frame inside strict F-frame budget
	// via real local pool demotion (T3-Unified) before issuing a migrate request.
	// Keep 1 swap frame (needed=2) inside F so pool_resident pages can always promote.
	if op.request.Kind == "migrate" && x.cfg.EnsureDestFrame != nil && !op.isEvict {
		if !x.cfg.EnsureDestFrame(op.request.Destination, op.decision.Request.Page, op.decision.DemoteVictim, 2, func() {
			x.waitingForFrame = false
			x.TickLater(x.p.Engine.CurrentTime())
		}) {
			x.waitingForFrame = true
			x.queue = append([]*operation{op}, x.queue...)
			return false
		}
		x.waitingForFrame = false
		if avail, ok := x.p.Driver.AvailablePages(int(op.request.Destination)); ok && avail <= 1 {
			// No compressible victim remained in U; preserve the final swap frame
			// inside F for local pool promotions and fall back cleanly to remote RDMA.
			x.err = x.fail(op, "dest_swap_frame_reserved")
			return true
		}
	}
	// Wire-budgeted 64 KiB-fragment coalescing of already-queued Migrate decisions.
	if x.cfg.EnableBatching && op.request.Kind == "migrate" && x.c.PPC != nil {
		op = x.coalesceFragmentBatch(op)
	}
	if x.cfg.EnableBatching && op.request.Kind == "migrate" && x.p.MigrationEpochs != nil && len(op.request.Participants) == 0 {
		op.request.Participants = x.p.MigrationEpochs.ScopedParticipants(op.request.Owner, op.request.Destination, op.request.PID, op.request.TargetVAddrs())
	}
	op.request.SendTime = now
	if x.port.Send(op.request) != nil {
		// Re-queue if the control link is momentarily full.
		x.queue = append([]*operation{op}, x.queue...)
		if op.decision.Action == ppc.MapRemotePTEOnly {
			x.queuedMaps++
		}
		for _, comp := range op.companions {
			x.queue = append(x.queue, comp)
		}
		op.companions = nil
		op.request.VAddrs = nil
		op.request.PageMask = 0
		return false
	}
	if x.current == nil {
		x.current = op
	} else {
		x.other = append(x.other, op)
	}
	if op.request.Kind == "migrate" {
		x.physicals = append(x.physicals, op)
		x.physical = x.physicals[0]
		if uint64(len(x.physicals)) > x.stats.PeakConcurrentMigrations {
			x.stats.PeakConcurrentMigrations = uint64(len(x.physicals))
		}
	}
	x.stats.Issued++
	// Send has accepted an irrevocable control message into the native link.
	// A monitor may retire before the MMU next ticks; keep this exact proposal
	// until its real rejection/completion instead of orphaning an in-flight request.
	all := append([]*operation{op}, op.companions...)
	for _, member := range all {
		if err := x.c.PhysicalAdmission(member.decision.Request.Page, member.decision.ID, op.request.ID, *member.decision.From, member.decision.To, x.cause(member.decision.ID+":issued")); err != nil {
			x.err = err
			return false
		}
		x.log(Audit{Stage: "issued", RequesterEvidence: member.requesterProof, Handoff: &member.handoff, Decision: &member.decision, Request: op.request})
	}
	return true
}

func (x *Executor) verifyOpPreflight(op *operation) bool { return op != nil }

func (x *Executor) conflictsWithInFlight(op *operation) bool {
	if x.current != nil && opCoversPage(x.current, op.decision.Request.Page.PID, op.decision.Request.Page.VPN) {
		return true
	}
	for _, in := range x.other {
		if opCoversPage(in, op.decision.Request.Page.PID, op.decision.Request.Page.VPN) {
			return true
		}
	}
	return false
}

func (x *Executor) checkOpMonitorAndBinding(op *operation) string {
	proofs := []*mmp.MonitorEvidence{op.requesterProof}
	if op.decision.UsedSourceEvidence != nil {
		proofs = append(proofs, op.decision.UsedSourceEvidence.Monitor)
	}
	for _, proof := range proofs {
		if proof != nil && proof.Label.NativeLocal() {
			t := proof.Token
			page, identity, ok := x.p.Driver.InspectBinding(vm.PID(t.PID), t.VPN*4096)
			if !x.c.MMP.MonitorValid(t) || !ok || !page.Valid || page.IsMigrating || page.DeviceID != uint64(t.GPU) || identity.Allocation != t.Allocation || identity.Version != t.Mapping {
				return "stale_local_counter_monitor"
			}
		}
	}
	p, b, found := x.p.Driver.InspectBinding(x.cfg.PID, op.request.VAddr)
	if !found || b != op.request.Expected || p.DeviceID != op.request.Owner || p.IsMigrating {
		return "stale_before_issue"
	}
	return ""
}

// RequestPoolEvict issues a real timed eviction of a cold active U page back
// to its HomeOwner so a blocked pool_resident promote can reclaim 1 frame in U
// without phantom DRAM. Returns true iff the eviction request was sent.
func (x *Executor) RequestPoolEvict(gpu uint64, vic ppc.PageKey, home uint64, onDone func()) bool {
	if x == nil || home == 0 || home == gpu || len(x.physicals) >= x.maxConcurrent() {
		return false
	}
	vp, vb, vfound := x.p.Driver.InspectBinding(vm.PID(vic.PID), vic.VPN*4096)
	if !vfound || !vp.Valid || !vp.Unified || vp.IsPinned || vp.IsMigrating || vp.DeviceID != gpu {
		return false
	}
	if x.p.DemandVisibility != nil && (x.p.DemandVisibility.IsPoolHeld(vm.PID(vic.PID), vic.VPN*4096) || x.p.DemandVisibility.HasPendingWaiter(vm.PID(vic.PID), vic.VPN*4096)) {
		return false
	}
	now := x.p.Engine.CurrentTime()
	evReq := &vm.PageActionReq{
		MsgMeta:     sim.MsgMeta{ID: sim.GetIDGenerator().Generate(), Src: x.port, Dst: x.service, SendTime: now},
		DecisionID:  fmt.Sprintf("pool_evict_%d_%d", vic.PID, vic.VPN),
		PID:         vm.PID(vic.PID),
		VAddr:       vic.VPN * 4096,
		Requester:   home,
		Destination: home,
		Owner:       gpu,
		Expected:    vb,
		Kind:        "migrate",
	}
	if x.port.Send(evReq) != nil {
		return false
	}
	evOp := &operation{
		decision:    ppc.Decision{ID: evReq.DecisionID, Request: ppc.Request{Page: vic}},
		request:     evReq,
		isEvict:     true,
		onEvictDone: onDone,
	}
	if x.current == nil {
		x.current = evOp
	} else {
		x.other = append(x.other, evOp)
	}
	x.physicals = append(x.physicals, evOp)
	x.physical = x.physicals[0]
	x.TickLater(now)
	return true
}

func (x *Executor) coalesceFragmentBatch(anchor *operation) *operation {
	frag := anchor.decision.Request.Page.VPN >> 4
	candIdx := map[ppc.PageKey]int{}
	var cands []ppc.PageKey
	for i, qop := range x.queue {
		if qop.request.Kind != "migrate" {
			continue
		}
		if qop.request.PID != anchor.request.PID ||
			(qop.decision.Request.Page.VPN>>4) != frag ||
			qop.request.Owner != anchor.request.Owner ||
			qop.request.Destination != anchor.request.Destination ||
			qop.request.Requester != anchor.request.Requester {
			continue
		}
		if x.conflictsWithInFlight(qop) {
			continue
		}
		logical, known := x.c.PPC.Snapshot(qop.decision.Request.Page)
		if !known || logical.Pending == nil || !reflect.DeepEqual(*logical.Pending, qop.decision) {
			continue
		}
		if reason := x.checkOpMonitorAndBinding(qop); reason != "" {
			continue
		}
		pk := qop.decision.Request.Page
		if _, dup := candIdx[pk]; dup || pk == anchor.decision.Request.Page {
			continue
		}
		candIdx[pk] = i
		cands = append(cands, pk)
	}
	if len(cands) == 0 {
		return anchor
	}
	batch := x.c.PPC.PlanFragmentBatch(anchor.decision.Request.Page, cands)
	if batch.BatchSize <= 1 || len(batch.Pages) <= 1 {
		return anchor
	}
	selected := map[ppc.PageKey]bool{}
	for _, pk := range batch.Pages {
		selected[pk] = true
	}
	// Remove selected companions from x.queue in descending index order.
	var members []*operation
	members = append(members, anchor)
	var removeIndices []int
	for pk, idx := range candIdx {
		if selected[pk] {
			removeIndices = append(removeIndices, idx)
			members = append(members, x.queue[idx])
		}
	}
	// Sort descending to delete safely.
	for i := 0; i < len(removeIndices); i++ {
		for j := i + 1; j < len(removeIndices); j++ {
			if removeIndices[j] > removeIndices[i] {
				removeIndices[i], removeIndices[j] = removeIndices[j], removeIndices[i]
			}
		}
	}
	for _, idx := range removeIndices {
		x.removeQueued(idx)
	}
	// Sort members ascending by VAddr so members[0] matches MigrationToken.VAddr == batchVAddrs[0].
	for i := 0; i < len(members); i++ {
		for j := i + 1; j < len(members); j++ {
			if members[j].request.VAddr < members[i].request.VAddr {
				members[i], members[j] = members[j], members[i]
			}
		}
	}
	// Require strictly contiguous VAddrs so physical/virtual page-fence range checks
	// (SourcePA..SourcePA+PageBytes and VAddr..VAddr+PageBytes) remain 100% exact.
	contiguous := true
	for i := 1; i < len(members); i++ {
		if members[i].request.VAddr != members[i-1].request.VAddr+4096 {
			contiguous = false
			break
		}
	}
	if !contiguous {
		for _, m := range members {
			if m != anchor {
				x.queue = append(x.queue, m)
			}
		}
		return anchor
	}
	// When the compressed HBM pool is active inside strict F=U+P, never let a
	// batch consume the final reserved swap frame needed for local promotions.
	if x.cfg.EnsureDestFrame != nil {
		if avail, ok := x.p.Driver.AvailablePages(int(anchor.request.Destination)); ok {
			maxAllowed := 1
			if avail > 2 {
				maxAllowed = int(avail - 1)
			}
			if len(members) > maxAllowed {
				for _, m := range members[maxAllowed:] {
					if m != anchor {
						x.queue = append(x.queue, m)
					}
				}
				members = members[:maxAllowed]
				anchorPresent := false
				for _, m := range members {
					if m == anchor {
						anchorPresent = true
						break
					}
				}
				if !anchorPresent {
					for _, m := range members {
						x.queue = append(x.queue, m)
					}
					return anchor
				}
			}
		}
	}
	vaddrs := make([]uint64, len(members))
	for i, m := range members {
		vaddrs[i] = m.request.VAddr
	}
	_, mask, err := vm.FragmentPageMask(vaddrs)
	if err != nil {
		// Fallback cleanly: put companions back in queue and issue anchor solo.
		for _, m := range members {
			if m != anchor {
				x.queue = append(x.queue, m)
			}
		}
		return anchor
	}
	head := members[0]
	head.companions = members[1:]
	head.request.VAddrs = vaddrs
	head.request.PageMask = mask
	if x.p.MigrationEpochs != nil {
		head.request.Participants = x.p.MigrationEpochs.ScopedParticipants(head.request.Owner, head.request.Destination, head.request.PID, vaddrs)
	}
	return head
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
		wantBytes := uint64(len(q.TargetVAddrs())) * 4096
		if s == nil || s.ActionID != q.DecisionID || s.Token.RequestID != q.ID || s.Token.PID != q.PID || s.Token.VAddr != q.VAddr || s.Token.SourceGPU != q.Owner || s.Token.DestinationGPU != q.Destination || s.Token.Allocation != q.Expected.Allocation || s.Token.Mapping != q.Expected.Version || s.Stage != "complete" || s.Bytes != wantBytes || s.Committed != p || p.DeviceID != q.Destination || (!x.cfg.LegacyProtocol && (!s.SourceReleased || !s.SourceRetired || s.SourceRetained || p.IsPinned)) || s.ValidateEvidence(float64(x.p.Engine.CurrentTime())) != nil {
			return fmt.Errorf("fatal: unverified migration completion")
		}
		if q.Destination != q.Requester && (x.p.DemandVisibility == nil || !x.p.DemandVisibility.Validate(&vm.TranslationReq{PID: q.PID, VAddr: q.VAddr, DeviceID: q.Requester}, r.Visibility)) {
			return fmt.Errorf("fatal: unverified coordinated requester mapping")
		}
		if len(op.companions) > 0 {
			for _, comp := range op.companions {
				cp, _, cfound := x.p.Driver.InspectBinding(comp.request.PID, comp.request.VAddr)
				if !cfound || !cp.Valid || cp.DeviceID != q.Destination {
					return fmt.Errorf("fatal: unverified batch companion migration completion")
				}
			}
		}
	}
	all := append([]*operation{op}, op.companions...)
	for _, member := range all {
		o := ppc.Outcome{DecisionID: member.decision.ID, Page: member.decision.Request.Page, From: *member.decision.From, To: member.decision.To, Status: "success", Cause: x.cause(member.decision.ID + ":success"), Evidence: "timed_mgpusim_native_ack:" + r.ID, SourceReleased: r.Epoch != nil && r.Epoch.SourceReleased, RequesterMapped: q.Kind == "map" || q.Requester != q.Destination}
		if q.Kind == "migrate" && x.cfg.LookupPageCompBytes != nil {
			o.CompressedBytes = x.cfg.LookupPageCompBytes(member.request.PID, member.request.VAddr)
		}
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
		}
		x.log(Audit{Stage: "confirmed", RequesterEvidence: member.requesterProof, Handoff: &member.handoff, Decision: &member.decision, Request: q, Response: r})
	}
	if q.Kind == "migrate" {
		x.stats.Migrations += uint64(r.Epoch.Token.PageCount())
		x.stats.MigrationBytes += r.Epoch.Bytes
		if r.Epoch.Token.PageCount() > 1 {
			x.stats.BatchEpochs++
		}
	}
	return x.err
}
func (x *Executor) Stats() Stats { return x.stats }
func (x *Executor) Check() error {
	if x.err != nil {
		return x.err
	}
	if x.current != nil || len(x.other) != 0 || len(x.physicals) != 0 || x.physical != nil || len(x.queue) > 0 || x.queuedMaps != 0 {
		return fmt.Errorf("fatal/incomplete active operation; no retry or reclamation")
	}
	if x.resumeReady() {
		return fmt.Errorf("incomplete eligible PPC waiting disposition")
	}
	return x.p.Driver.CheckMemoryFailures()
}
func (x *Executor) RunChecked() error {
	// Host-side controlled admission/cancellation can occur between engine runs.
	// Wake existing work once; never poll an unchanged deferred condition.
	if x.ready() && x.err == nil {
		x.TickLater(x.p.Engine.CurrentTime())
	}
	if e := x.p.Engine.Run(); e != nil {
		return e
	}
	return x.Check()
}

// The native MMU supports independent mapping services while its one migration
// resource is occupied. Select only by that existing native readiness: preserve
// FIFO within mappings and within migrations, and PPC's per-page pending order.
// No future use, benefit ranking, second queue or concurrent migration is added.
func (x *Executor) maxConcurrent() int {
	if x.p.MigrationEpochs != nil {
		if m := x.p.MigrationEpochs.MaxConcurrentEpochs(); m > 0 {
			return m
		}
	}
	return 1
}

// pairMask is an O(1) zero-alloc bitmask for fast-path HookPosAfterEvent checks.
// Exact ScopedParticipants disjointness is verified in Tick() before issuing.
func opPairMask(op *operation) uint64 {
	return (uint64(1) << op.request.Owner) | (uint64(1) << op.request.Destination)
}

func (x *Executor) inFlightMigrations() []*operation {
	if len(x.physicals) > 0 {
		return x.physicals
	}
	if x.physical != nil {
		return []*operation{x.physical}
	}
	return nil
}

func (x *Executor) canIssueOpFast(op *operation, inFlight []*operation, maxConc int) bool {
	if op.request.Kind == "map" {
		return true
	}
	if len(inFlight) >= maxConc || x.exactBlocked {
		return false
	}
	if len(inFlight) == 0 {
		return true
	}
	candMask := opPairMask(op)
	for _, in := range inFlight {
		if candMask&opPairMask(in) != 0 {
			return false
		}
		if in.request.PID == op.request.PID && in.request.VAddr == op.request.VAddr {
			return false
		}
	}
	return true
}

func (x *Executor) canIssueOpExact(op *operation, inFlight []*operation, maxConc int) bool {
	if !x.canIssueOpFast(op, inFlight, maxConc) {
		return false
	}
	if op.request.Kind == "map" || len(inFlight) == 0 {
		return true
	}
	candParts := x.p.MigrationEpochs.ScopedParticipants(op.request.Owner, op.request.Destination, op.request.PID, op.request.TargetVAddrs())
	for _, in := range inFlight {
		inParts := in.request.Participants
		if len(inParts) == 0 {
			inParts = x.p.MigrationEpochs.ScopedParticipants(in.request.Owner, in.request.Destination, in.request.PID, in.request.TargetVAddrs())
		}
		for _, cp := range candParts {
			for _, ip := range inParts {
				if cp == ip {
					return false
				}
			}
		}
		if in.request.PID == op.request.PID {
			for _, cva := range op.request.TargetVAddrs() {
				for _, iva := range in.request.TargetVAddrs() {
					if cva == iva {
						return false
					}
				}
			}
		}
	}
	return true
}

func (x *Executor) canIssue() bool {
	if len(x.queue) == 0 {
		return false
	}
	if x.cfg.SerialActions {
		return x.current == nil
	}
	if x.current != nil && len(x.other)+1 >= 16 {
		return false
	}
	if x.queuedMaps > 0 {
		return true
	}
	if x.waitingForFrame {
		return false
	}
	inFlight := x.inFlightMigrations()
	maxConc := x.maxConcurrent()
	if len(inFlight) == 0 {
		return true
	}
	if len(inFlight) >= maxConc || x.exactBlocked {
		return false
	}
	for _, op := range x.queue {
		if x.canIssueOpFast(op, inFlight, maxConc) {
			return true
		}
	}
	return false
}
func (x *Executor) issueIndex() int {
	inFlight := x.inFlightMigrations()
	if x.cfg.SerialActions || len(inFlight) == 0 {
		return 0
	}
	maxConc := x.maxConcurrent()
	for i, op := range x.queue {
		if x.canIssueOpExact(op, inFlight, maxConc) {
			return i
		}
	}
	return -1
}
func (x *Executor) removeQueued(i int) {
	// A native guard may reject a changed wire request at Send. Queue
	// accounting belongs to the immutable admitted PPC decision, not that
	// mutable message. A real rejection must release exactly its own slot.
	if x.queue[i].decision.Action == ppc.MapRemotePTEOnly {
		x.queuedMaps--
	}
	copy(x.queue[i:], x.queue[i+1:])
	x.queue[len(x.queue)-1] = nil
	x.queue = x.queue[:len(x.queue)-1]
}
func (x *Executor) ready() bool {
	// Real response delivery wakes Tick, which resumes page-local waiters even
	// while other operations remain in flight. Do not scan all waiting pages
	// after every unrelated engine event under known native backpressure.
	return x.canIssue() || (x.current == nil && x.resumeReady())
}
func (x *Executor) findOperation(id string) *operation {
	if x.current != nil && x.current.request.ID == id {
		return x.current
	}
	for _, op := range x.other {
		if op.request.ID == id {
			return op
		}
	}
	return nil
}
func (x *Executor) removeOperation(op *operation) {
	x.exactBlocked = false
	x.waitingForFrame = false
	x.hasLastResume = false
	for i, p := range x.physicals {
		if p == op {
			x.physicals = append(x.physicals[:i], x.physicals[i+1:]...)
			break
		}
	}
	if len(x.physicals) > 0 {
		x.physical = x.physicals[0]
	} else {
		x.physical = nil
	}
	if x.current == op {
		x.current = nil
		if len(x.other) > 0 {
			x.current = x.other[0]
			x.other = x.other[1:]
		}
		return
	}
	for i, p := range x.other {
		if p == op {
			x.other = append(x.other[:i], x.other[i+1:]...)
			return
		}
	}
	panic("completed operation missing native correlation")
}
