// Package pipeline is a narrow Phase 5 composition of the actual MMP, functional
// estimator and pure PPC. It executes no simulator events or prefetch operations.
package pipeline

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Config separates full disabling from explicit synthetic-counter/proxy modes.
type Config struct{ Enabled, Monitoring, DemandProxy bool }

// DefaultConfig never pretends P3 sends are hardware counter interrupts.
func DefaultConfig() Config { return Config{Enabled: true, Monitoring: true} }

// Audit is optional caller-owned bounded/streaming evidence, not a message bus.
type Audit struct {
	Kind  string      `json:"kind"`
	Cause mmp.Cause   `json:"cause"`
	Data  interface{} `json:"data"`
}

// Handoff includes the actual unmodified MMP prediction and PPC's per-page receipt.
type Handoff struct {
	Prediction mmp.Prediction `json:"prediction"`
	Batch      *ppc.Batch     `json:"ppc"`
}

// Connection owns only composition/lifecycle, never a duplicate MMAT/page table.
type Connection struct {
	actionSink     func(Handoff) error // nil preserves every standalone/shadow path
	nativeBindings map[ppc.PageKey]vm.MappingIdentity
	MMP            *mmp.Predictor
	Estimator      *estimator.Estimator
	PPC            *ppc.Coordinator
	cfg            Config
	emit           func(Audit) error
	epoch          uint64
}

// New binds all components to the supplied real Phase 4 predictor.
func New(p *mmp.Predictor, cfg Config, ec estimator.Config, pc ppc.Config, emit func(Audit) error) (*Connection, error) {
	if p == nil {
		return nil, fmt.Errorf("nil real MMP")
	}
	a, b := append([]int(nil), ec.GPUs...), append([]int(nil), pc.GPUs...)
	sort.Ints(a)
	sort.Ints(b)
	if !reflect.DeepEqual(a, b) || ec.CUs != pc.CUs || ec.MaxVPN != pc.MaxVPN {
		return nil, fmt.Errorf("component source/address scopes differ")
	}
	if cfg.DemandProxy && ec.Label != mmp.Tier1DemandProxy {
		return nil, fmt.Errorf("proxy requires explicit evidence label")
	}
	e, err := estimator.New(ec, p)
	if err != nil {
		return nil, err
	}
	c, err := ppc.New(pc)
	if err != nil {
		return nil, err
	}
	return &Connection{MMP: p, Estimator: e, PPC: c, cfg: cfg, emit: emit}, nil
}
func (c *Connection) log(kind string, s mmp.Cause, data interface{}) error {
	if c.emit == nil {
		return nil
	}
	return c.emit(Audit{kind, s, data})
}
func fromEvent(e mmp.Event, suffix string) mmp.Cause {
	return mmp.Cause{ID: fmt.Sprintf("event:%d:%s:%s", e.Sequence, e.RequestID, suffix), Sequence: e.Sequence, TimeS: e.TimeS}
}

// Learn performs real stride learning then acquires/retains that way's monitor.
func (c *Connection) Learn(e mmp.Event) (mmp.Learning, error) {
	r, err := c.MMP.ObserveTLBMiss(e)
	if err != nil {
		return r, err
	}
	if err = c.afterLearning(e, r); err != nil {
		return r, err
	}
	return r, nil
}
func (c *Connection) afterLearning(e mmp.Event, r mmp.Learning) error {
	if c.cfg.Enabled && c.cfg.Monitoring && !r.Duplicate {
		t, err := c.Estimator.Ensure(e.Source, r.Way, fromEvent(e, "monitor"))
		if err != nil {
			return err
		}
		if err = c.log("monitor", fromEvent(e, "monitor"), t); err != nil {
			return err
		}
	}
	return c.log("learn", fromEvent(e, "learn"), r)
}

// Observe accepts explicit evidence; candidates never call this interface.
func (c *Connection) Observe(o estimator.Observation) (estimator.Result, error) {
	if !c.cfg.Enabled || !c.cfg.Monitoring {
		return estimator.Result{Status: "disabled"}, nil
	}
	r, err := c.Estimator.Observe(o)
	if logErr := c.log("observation", o.Cause, struct {
		Input  estimator.Observation
		Result estimator.Result
	}{o, r}); logErr != nil {
		return r, logErr
	}
	if err != nil {
		return r, err
	}
	if r.Status == "admitted" && !c.Estimator.DeferredGPUReports() {
		samples, e := c.Estimator.Drain(o.Cause)
		if e != nil {
			return r, e
		}
		if e = c.log("samples", o.Cause, samples); e != nil {
			return r, e
		}
	}
	return r, nil
}

// Trigger calls the existing predictor once and feeds its object directly to PPC.
func (c *Connection) Trigger(t mmp.FaultTrigger, fallback string) (Handoff, error) {
	p, e := c.MMP.TriggerPrediction(t)
	if e != nil {
		return Handoff{}, e
	}
	return c.Handoff(p, fallback)
}

// Handoff accepts an already emitted prediction (e.g. the real traceadapter).
func (c *Connection) Handoff(p mmp.Prediction, fallback string) (Handoff, error) {
	h := Handoff{Prediction: p}
	if c.cfg.Enabled {
		b, e := c.PPC.SubmitPrediction(p, fallback)
		if e != nil {
			return h, e
		}
		h.Batch = &b
	}
	if e := c.log("handoff", fromEvent(p.Event, "handoff"), h); e != nil {
		return h, e
	}
	if c.actionSink != nil {
		return h, c.actionSink(h)
	}
	return h, nil
}

// SetActionSink attaches one explicitly enabled physical consumer to the actual
// original handoff. Shadow/replay never call this method.
func (c *Connection) SetActionSink(sink func(Handoff) error) error {
	if sink == nil || c.actionSink != nil {
		return fmt.Errorf("invalid/repeated action sink")
	}
	c.actionSink = sink
	return nil
}

// Owner and Capacity accept explicit evidence without executing any intention.
func (c *Connection) Owner(o ppc.Ownership) error {
	if !c.cfg.Enabled {
		return nil
	}
	if e := c.PPC.RecordOwner(o); e != nil {
		return e
	}
	return c.log("owner", o.Cause, o)
}

// RecordCompressibilityHint wires causal 2-bit PTE/PDE compressibility feedback
// from the inline SDMA filter into both Estimator (GPU page state) and PPC (Equation 2).
func (c *Connection) RecordCompressibilityHint(page ppc.PageKey, hint uint8) {
	if !c.cfg.Enabled {
		return
	}
	if c.Estimator != nil {
		c.Estimator.RecordPageCompressibilityHint(page.PID, page.VPN, hint)
	}
	if c.PPC != nil {
		c.PPC.RecordCompressibilityHint(page, hint)
	}
}

// PageCompressibilityHint returns the causal 2-bit PTE/PDE compressibility hint
// for a logical page (00=Untested, 01=Incompressible, 10=Moderate, 11=High).
func (c *Connection) PageCompressibilityHint(page ppc.PageKey) uint8 {
	if !c.cfg.Enabled {
		return ppc.HintUntested
	}
	if c.Estimator != nil {
		return c.Estimator.PageCompressibilityHint(page.PID, page.VPN)
	}
	if c.PPC != nil {
		return c.PPC.EffectiveCompressibilityHint(page)
	}
	return ppc.HintUntested
}

// SetObservedLinkBW updates the causally observed effective link bandwidth
// (GB/s) for a GPU inside PPC's unit-fixed link-BW break-even gate.
func (c *Connection) SetObservedLinkBW(gpu int, bwGBps float64) {
	if !c.cfg.Enabled || c.PPC == nil {
		return
	}
	c.PPC.SetObservedLinkBW(gpu, bwGBps)
}

// IsPoolResident reports whether page currently resides compressed in GPU's NoDup pool P.
func (c *Connection) IsPoolResident(gpu int, page ppc.PageKey) bool {
	if !c.cfg.Enabled || c.PPC == nil {
		return false
	}
	return c.PPC.IsPoolResident(gpu, page)
}

// TouchLocalPage refreshes CLOCK/HotBit state for a resident page hit on gpu.
func (c *Connection) TouchLocalPage(gpu int, page ppc.PageKey) {
	if !c.cfg.Enabled || c.PPC == nil {
		return
	}
	c.PPC.TouchLocalPage(gpu, page)
}

// SetPagePinned pins or unpins an active-wave page in GPU's active window U.
func (c *Connection) SetPagePinned(gpu int, page ppc.PageKey, pinned bool) {
	if !c.cfg.Enabled || c.PPC == nil {
		return
	}
	c.PPC.SetPagePinned(gpu, page, pinned)
}

// FormFragmentBatches groups Migrate decisions into contiguous 64 KiB-fragment
// batches within W_max = 16,384 B.
func (c *Connection) FormFragmentBatches(decisions []ppc.Decision) []ppc.MigrationBatch {
	if !c.cfg.Enabled || c.PPC == nil {
		return nil
	}
	return c.PPC.FormFragmentBatches(decisions)
}
func (c *Connection) Capacity(v ppc.Capacity) error {
	if !c.cfg.Enabled {
		return nil
	}
	if e := c.PPC.SetCapacity(v); e != nil {
		return e
	}
	return c.log("capacity", v.Cause, v)
}

// Outcome confirms logical state only; its provenance is never upgraded here.
func (c *Connection) Outcome(o ppc.Outcome) (ppc.OutcomeResult, error) {
	r, e := c.PPC.Resolve(o)
	if e != nil {
		return r, e
	}
	return r, c.log("outcome", o.Cause, struct {
		Input  ppc.Outcome
		Result ppc.OutcomeResult
	}{o, r})
}

// Resume consumes the existing PPC FIFO at an actual availability boundary.
// It emits no prediction and does not replay the request's historical counts.
func (c *Connection) Resume(page ppc.PageKey, cause mmp.Cause) ([]ppc.Decision, error) {
	d, err := c.PPC.Resume(page, cause)
	if err != nil {
		return nil, err
	}
	return d, c.log("native_resume", cause, struct {
		Page      ppc.PageKey
		Decisions []ppc.Decision
	}{page, d})
}

// PhysicalAdmission records actual control-link acceptance or endpoint admission,
// not a proposal or completed operation. The native result remains mandatory.
func (c *Connection) PhysicalAdmission(page ppc.PageKey, decision, native string, from, to int, cause mmp.Cause) error {
	if err := c.PPC.RecordPhysicalAdmission(page, decision, native, from, to, cause); err != nil {
		return err
	}
	return c.log("native_physical_admission", cause, struct {
		Page             ppc.PageKey
		Decision, Native string
		From, To         int
	}{page, decision, native, from, to})
}

// Maintenance applies each logical epoch once: age, PPC flags/eviction, optional
// monitor retirement, then existing Triggered Table maintenance.
func (c *Connection) Maintenance(epoch uint64, s mmp.Cause, clearMonitors, clearTriggers bool) error {
	return c.maintain(epoch, s, clearMonitors, clearTriggers, true)
}

// PPCMaintenance applies the paper's PPC decay/flags/eviction and optional
// Triggered Table clearing, without the legacy approximation of MMAT aging.
// Caller supplies causal logical epochs; no hardware period is implied.
func (c *Connection) PPCMaintenance(epoch uint64, s mmp.Cause, clearTriggers bool) error {
	return c.maintain(epoch, s, false, clearTriggers, false)
}

func (c *Connection) maintain(epoch uint64, s mmp.Cause, clearMonitors, clearTriggers, ageMMAT bool) error {
	if epoch == 0 || epoch < c.epoch {
		return fmt.Errorf("invalid maintenance epoch")
	}
	if epoch == c.epoch {
		return nil
	}
	if err := c.MMP.CheckMaintenanceEpoch(epoch); err != nil {
		return err
	}
	if !ageMMAT {
		if err := c.MMP.CheckMonitorCause(s); err != nil {
			return err
		}
	}
	if c.cfg.Enabled {
		if err := c.PPC.CheckMaintenance(epoch, s); err != nil {
			return err
		}
	}
	if c.cfg.Enabled && c.cfg.Monitoring && ageMMAT {
		if err := c.Estimator.CheckMaintenance(s); err != nil {
			return err
		}
	}
	if c.cfg.Enabled && c.cfg.Monitoring && ageMMAT {
		if e := c.Estimator.Maintenance(s, false); e != nil {
			return e
		}
	}
	if c.cfg.Enabled {
		if e := c.PPC.Maintenance(epoch, s); e != nil {
			return e
		}
	}
	if c.cfg.Enabled && c.cfg.Monitoring && clearMonitors {
		if e := c.Estimator.ClearMonitors(s); e != nil {
			return e
		}
	}
	if e := c.MMP.Maintenance(epoch, clearTriggers); e != nil {
		return e
	}
	c.epoch = epoch
	kind := "maintenance"
	if !ageMMAT {
		kind = "ppc_maintenance"
	}
	return c.log(kind, s, epoch)
}

// MaintenanceAtObservation delivers explicit experimental deadlines at the
// first real record at/after each deadline. It adds no simulator event, latency
// or future input. A zero period disables it. The period is a modeling choice,
// not a value specified by LIBRA. Replay uses exactly the same delivery boundary.
func (c *Connection) MaintenanceAtObservation(r lt.Record, periodNS uint64, ageMMAT bool) error {
	if periodNS == 0 {
		return nil
	}
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Time >= float64(^uint64(0))/1e9 {
		return fmt.Errorf("maintenance time overflow")
	}
	// Correct a single floating-point ULP at an exact boundary, rather than
	// rounding fractional nanoseconds and delivering maintenance prematurely.
	due := uint64(math.Floor(math.Nextafter(r.Time*1e9/float64(periodNS), math.Inf(1))))
	if due < c.epoch || due-c.epoch > 1024 {
		return fmt.Errorf("invalid/excessive maintenance deadline backlog")
	}
	for c.epoch < due {
		next := c.epoch + 1
		cause := mmp.Cause{ID: fmt.Sprintf("observed-maintenance:%d", next), Sequence: r.EventID, TimeS: r.Time}
		var err error
		if ageMMAT {
			err = c.Maintenance(next, cause, false, true)
		} else {
			err = c.PPCMaintenance(next, cause, true)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// ResetProcess is an explicit synchronized logical lifetime boundary.
func (c *Connection) ResetProcess(pid uint64, s mmp.Cause) error {
	if pid == 0 {
		return fmt.Errorf("invalid PID")
	}
	if err := c.MMP.CheckMonitorCause(s); err != nil {
		return err
	}
	if c.cfg.Enabled {
		if err := c.PPC.CheckResetProcess(pid, s); err != nil {
			return err
		}
	}
	if c.cfg.Enabled && c.cfg.Monitoring {
		if e := c.Estimator.ResetProcess(pid, s); e != nil {
			return e
		}
	}
	for key := range c.nativeBindings {
		if key.PID == pid {
			delete(c.nativeBindings, key)
		}
	}
	c.MMP.ResetProcess(pid)
	if c.cfg.Enabled {
		return c.PPC.ResetProcess(pid, s)
	}
	return nil
}

// Reset starts a new workload; counters and owner/capacity evidence are not reused.
func (c *Connection) Reset(s mmp.Cause) error {
	if e := c.Estimator.Reset(s); e != nil {
		return e
	}
	c.nativeBindings = nil
	c.MMP.Reset()
	c.PPC.Reset()
	c.epoch = 0
	return nil
}

// TraceFile reuses the strict Phase 3 parser and actual Phase 4 adapter. Hooks
// interleave causal owner/send observations and monitor selection before trigger.
func (c *Connection) TraceFile(file, manifest, format string, cfg traceadapter.Config, visit func(Handoff) error) (traceadapter.Summary, error) {
	return c.TraceFileWithOptions(file, manifest, format, cfg, TraceOptions{}, visit)
}

// TraceOptions exposes synchronous observation boundaries for offline replay.
// IgnoreObservedOwners is only for explicitly labeled counterfactual runs whose
// hypothetical ownership is supplied independently. It never changes records.
type TraceOptions struct {
	HoldObservedPage     func(lt.Record) bool // Active receipt pending: retain raw observation, defer locality updates.
	IgnoreObservedOwners bool
	// Live observers conservatively withdraw locality evidence at admission,
	// before the queued migration is sent. Default false preserves P6 results.
	InvalidateOnMigrationTrigger bool
	BeforeRecord                 func(lt.Record) error
	AfterLearning                func(lt.Record, mmp.Learning) error
	AfterRecord                  func(lt.Record) error
}

// TraceFileWithOptions retains strict parsing, actual MMP learning/predictions
// and the existing Handoff path. Empty options preserve TraceFile behavior.
func (c *Connection) TraceFileWithOptions(file, manifest, format string, cfg traceadapter.Config, options TraceOptions, visit func(Handoff) error) (traceadapter.Summary, error) {
	return traceadapter.ReplayFileWithHooks(file, manifest, format, c.MMP, cfg, c.traceHooks(options), c.traceVisit(visit))
}

// NewTraceStream connects live records to the identical P4/P5/P6 record path.
func (c *Connection) NewTraceStream(cfg traceadapter.Config, options TraceOptions, visit func(Handoff) error) (*traceadapter.Stream, error) {
	return traceadapter.NewStream(c.MMP, cfg, c.traceHooks(options), c.traceVisit(visit))
}

func (c *Connection) traceHooks(options TraceOptions) traceadapter.Hooks {
	hooks := traceadapter.Hooks{}
	hooks.BeforeRecord = func(r lt.Record) error {
		if s := r.Migration; s != nil && s.ActionID != "" && s.Stage == "admitted" && !strings.HasSuffix(s.ActionID, ":evict") && !strings.HasPrefix(s.ActionID, "pool_evict_") {
			cause := mmp.Cause{ID: "native_admission:" + s.ActionID, Sequence: r.EventID, TimeS: r.Time}
			if err := c.PPC.RecordPhysicalAdmission(ppc.PageKey{PID: uint64(s.Token.PID), VPN: s.Token.VAddr / 4096}, s.ActionID, s.Token.RequestID, int(s.Token.SourceGPU), int(s.Token.DestinationGPU), cause); err != nil {
				return err
			}
		}
		if err := c.observeNativeBinding(r); err != nil {
			return err
		}
		if options.BeforeRecord != nil {
			if err := options.BeforeRecord(r); err != nil {
				return err
			}
		}
		if !c.cfg.Enabled {
			return nil
		}
		if options.HoldObservedPage != nil && options.HoldObservedPage(r) {
			return nil
		}
		e := mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}
		s := fromEvent(e, "observed")
		key := ppc.PageKey{PID: e.PID, VPN: e.VPN}
		if !options.IgnoreObservedOwners && r.Type == "migration_epoch" && r.Migration != nil && (r.Migration.Stage == "committed" || r.Migration.Stage == "aborted" || r.Migration.Stage == "failed") {
			owner := int(r.Migration.Committed.DeviceID)
			return c.Owner(ppc.Ownership{Page: key, Owner: &owner, Cause: s, Evidence: "p3_native_epoch_committed_owner"})
		}
		if !options.IgnoreObservedOwners && r.Type == "visibility_fault" && r.Visibility != nil && r.Visibility.Token != nil {
			owner := int(r.Visibility.Token.Owner)
			return c.Owner(ppc.Ownership{Page: key, Owner: &owner, Cause: s, Evidence: "p3_tier1_visibility_stationary_owner_snapshot"})
		}
		if !options.IgnoreObservedOwners && (r.Type == "pte_map" || r.Type == "migration_complete") && r.OwnerAfter != nil {
			owner := int(*r.OwnerAfter)
			return c.Owner(ppc.Ownership{Page: key, Owner: &owner, Cause: s, Evidence: "p3_" + r.Type + "_owner_snapshot"})
		}
		if !options.IgnoreObservedOwners && (r.Type == "migration_start" || options.InvalidateOnMigrationTrigger && r.Type == "migration_trigger") {
			return c.Owner(ppc.Ownership{Page: key, Cause: s, Evidence: "p3_migration_in_progress_owner_unknown"})
		}
		if c.cfg.Monitoring && c.cfg.DemandProxy && r.Type == "demand_access" && r.Path != "instruction" {
			var owner *int
			if page, ok := c.PPC.Snapshot(key); ok {
				owner = page.Owner
			}
			_, err := c.Observe(estimator.Observation{Page: estimator.Page{PID: e.PID, GPU: e.GPU, VPN: e.VPN}, Origin: e.Source, Cause: s, Delta: 1, Owner: owner, Label: mmp.Tier1DemandProxy})
			return err
		}
		return nil
	}
	hooks.AfterLearning = func(r lt.Record, l mmp.Learning) error {
		if c.cfg.Enabled {
			if err := c.afterLearning(mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}, l); err != nil {
				return err
			}
		}
		if options.AfterLearning != nil {
			return options.AfterLearning(r, l)
		}
		return nil
	}
	hooks.AfterRecord = options.AfterRecord
	return hooks
}

func (c *Connection) traceVisit(visit func(Handoff) error) func(traceadapter.Step) error {
	return func(step traceadapter.Step) error {
		if step.Prediction == nil {
			return nil
		}
		h, e := c.Handoff(*step.Prediction, "")
		if e != nil {
			return e
		}
		if visit != nil {
			return visit(h)
		}
		return nil
	}
}
