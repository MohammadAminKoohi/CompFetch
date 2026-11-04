package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Audit carries mode/class on every output record. Data preserves native types.
type Audit struct {
	Version int             `json:"version"`
	Class   string          `json:"evidence_class"`
	Mode    string          `json:"mode"`
	Policy  string          `json:"policy"`
	Kind    string          `json:"kind"`
	Origin  string          `json:"origin"`
	Cause   mmp.Cause       `json:"cause"`
	Data    json.RawMessage `json:"data"`
}

// Result is published only on complete input, successful replay and conservation.
type Result struct {
	ConnectionPolicy string                `json:"connection_policy"`
	Version          int                   `json:"version"`
	Class            string                `json:"evidence_class"`
	Mode             string                `json:"mode"`
	Policy           string                `json:"policy"`
	Status           string                `json:"status"`
	Complete         bool                  `json:"complete"`
	Limitations      []string              `json:"limitations"`
	Config           Config                `json:"config"`
	InputHashes      map[string]string     `json:"input_hashes"`
	Trace            traceadapter.Summary  `json:"trace"`
	Estimator        estimator.Stats       `json:"estimator"`
	PPC              ppc.Stats             `json:"ppc"`
	Handoffs         []pipeline.Handoff    `json:"handoffs"`
	Pages            []ppc.PageState       `json:"pages"`
	MMAT             []mmp.CUState         `json:"mmat"`
	Scores           map[string]Score      `json:"candidate_diagnostics"`
	Episodes         []Episode             `json:"candidate_episodes"`
	Forecasts        []forecast            `json:"causal_forecasts"`
	References       []Reference           `json:"fixed_demand_stream"`
	Comparators      map[string]ModelStats `json:"analytical_policies"`
	OracleCost       *string               `json:"oracle_minimum_cost"`
	OracleStatus     string                `json:"oracle_status"`
	OutputRecords    uint64                `json:"output_records"`
}
type engine struct {
	ctx      context.Context
	cfg      Config
	c        *pipeline.Connection
	scorer   *scorer
	result   Result
	emit     func(Audit) error
	keys     map[ppc.PageKey]bool
	sources  map[mmp.Source]bool
	fixture  Fixture
	used     []bool
	model    *modelState
	lastTime float64
	record   uint64
}

func (e *engine) audit(kind, origin string, cause mmp.Cause, data interface{}) error {
	if err := checkContext(e.ctx); err != nil {
		return err
	}
	if e.result.OutputRecords >= e.cfg.MaxOutput {
		return fmt.Errorf("output record bound exceeded")
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	e.result.OutputRecords++
	if e.emit != nil {
		policy := "libra"
		class := e.cfg.Class()
		if step, ok := data.(AnalyticalStep); ok {
			policy = step.Policy
			class = step.Class
		}
		return e.emit(Audit{Version, class, e.cfg.Mode, policy, kind, origin, cause, b})
	}
	return nil
}
func event(r lt.Record) mmp.Event {
	return mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}
}
func stamp(ev mmp.Event, suffix string) mmp.Cause {
	return mmp.Cause{ID: fmt.Sprintf("replay:%d:%s:%s", ev.Sequence, ev.RequestID, suffix), Sequence: ev.Sequence, TimeS: ev.TimeS}
}
func selected(s traceadapter.Selection, p string) bool {
	return s == traceadapter.All || (s == traceadapter.Data && p != "instruction") || string(s) == p
}
func (e *engine) learn(ev mmp.Event) { e.scorer.observe(ev); e.sources[ev.Source] = true }
func (e *engine) reference(r Reference) error {
	if r.Event.PID == 0 || r.Event.GPU < 1 || r.Event.GPU > 32 || r.Event.CU < 0 || r.Event.CU >= 64 || r.Event.VPN > (1<<36)-1 || r.Event.RequestID == "" || stamp(r.Event, "reference").Validate() != nil {
		return fmt.Errorf("invalid synthetic/observed demand identity")
	}
	e.result.References = append(e.result.References, r)
	if e.model != nil {
		return e.model.reference(r)
	}
	return nil
}
func (e *engine) handoff(h pipeline.Handoff) error {
	e.result.Handoffs = append(e.result.Handoffs, h)
	e.scorer.trigger(h.Prediction)
	if h.Batch == nil {
		return nil
	}
	for _, d := range h.Batch.Entries {
		e.keys[d.Request.Page] = true
		state, _ := e.c.PPC.Snapshot(d.Request.Page)
		type capacityContext struct {
			GPU      int
			Evidence *ppc.Capacity
			Reserved uint64
		}
		spaces := []capacityContext{}
		ids := []int{1, 2}
		if e.cfg.Model != nil {
			ids = nil
			for _, space := range e.cfg.Model.Capacity {
				ids = append(ids, space.GPU)
			}
		}
		sort.Ints(ids)
		for _, g := range ids {
			v, n, ok := e.c.PPC.CapacitySnapshot(g)
			row := capacityContext{GPU: g, Reserved: n}
			if ok {
				row.Evidence = &v
			}
			spaces = append(spaces, row)
		}
		if err := e.audit("decision_context", "existing_phase5_component", d.Cause, struct {
			Decision   ppc.Decision
			State      ppc.PageState
			Capacities []capacityContext
			Costs      *ppc.Costs
		}{d, state, spaces, e.cfg.Costs}); err != nil {
			return err
		}
		if e.model != nil {
			switch d.Action {
			case ppc.Defer:
				e.model.stats.Deferred++
			case ppc.Reject:
				e.model.stats.Rejected++
			case ppc.Migrate, ppc.MapRemotePTEOnly:
				e.model.stats.Proposals++
			}
		}
		if e.model != nil && e.cfg.Mode != "oracle_bound" && d.ID != "" {
			if err := e.confirm(d); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *engine) confirm(d ppc.Decision) error {
	if e.model == nil || d.From == nil {
		return fmt.Errorf("confirmation without hypothetical source state")
	}
	k := d.Request.Page
	status := "success"
	if e.model.owners[k] != *d.From {
		return fmt.Errorf("hypothetical/PPC owner disagreement")
	}
	if d.Action == ppc.Migrate && (e.model.free[d.To] == 0 || !e.model.maps[d.To]) {
		status = "failure"
	}
	c := d.Cause
	c.ID = "offline-outcome:" + d.ID
	o := ppc.Outcome{DecisionID: d.ID, Page: k, Cause: c, Status: status, From: *d.From, To: d.To, Evidence: "analytical_counterfactual_zero_service_after_reference", SourceReleased: e.cfg.Model.Retention == "ideal_reclaim", RequesterMapped: true}
	r, err := e.c.Outcome(o)
	if err != nil {
		return err
	}
	if r.Status == "success" {
		if d.Action == ppc.Migrate {
			if !e.model.move(k, d.To) {
				return fmt.Errorf("confirmed move inconsistent with logical model")
			}
			e.model.mapped[k][d.Request.Event.GPU] = true
		} else {
			e.model.stats.MappingIntentions++
			e.model.stats.PrefetchMappingIntentions++
			if e.model.mapped[k] == nil {
				e.model.mapped[k] = map[int]bool{}
			}
			e.model.mapped[k][d.Request.Event.GPU] = true
		}
	}
	c.ID = "offline-resume:" + d.ID
	resumed, err := e.c.PPC.Resume(k, c)
	if err != nil {
		return err
	}
	if err = e.audit("resume", "analytical_counterfactual", c, resumed); err != nil {
		return err
	}
	for _, next := range resumed {
		if next.ID != "" {
			if err = e.confirm(next); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *engine) apply(o Operation) error {
	if err := o.Cause.Validate(); err != nil {
		return err
	}
	if o.Origin != "synthetic_fixture" {
		return fmt.Errorf("sidecar origin must be synthetic_fixture")
	}
	payloads := 0
	for _, yes := range []bool{o.Event != nil, o.Trigger != nil, o.Observation != nil, o.Owner != nil, o.Capacity != nil, o.Outcome != nil, o.Page != nil} {
		if yes {
			payloads++
		}
	}
	want := 1
	if o.Kind == "maintenance" || o.Kind == "ppc_maintenance" || o.Kind == "reset_process" || o.Kind == "reset" {
		want = 0
	}
	if payloads != want {
		return fmt.Errorf("operation payload mismatch")
	}
	if err := e.audit("fixture_operation", "synthetic_fixture", o.Cause, o); err != nil {
		return err
	}
	switch o.Kind {
	case "learn":
		if o.Event == nil || o.Event.Sequence != o.Cause.Sequence || o.Event.TimeS != o.Cause.TimeS {
			return fmt.Errorf("learning cause mismatch")
		}
		if _, err := e.c.Learn(*o.Event); err != nil {
			return err
		}
		e.learn(*o.Event)
	case "bind":
		if o.Event == nil || o.Event.Sequence != o.Cause.Sequence || o.Event.TimeS != o.Cause.TimeS {
			return fmt.Errorf("monitor selection cause mismatch")
		}
		token, err := e.c.Estimator.Bind(o.Event.Source, o.Way, o.Event.VPN, o.Cause)
		if err != nil {
			return err
		}
		return e.audit("explicit_monitor_selection", "synthetic_fixture", o.Cause, token)
	case "observe":
		if o.Observation == nil || o.Observation.Cause != o.Cause || e.cfg.Evidence != string(o.Observation.Label) {
			return fmt.Errorf("count evidence/cause mismatch")
		}
		_, err := e.c.Observe(*o.Observation)
		return err
	case "trigger":
		if o.Trigger == nil || o.Trigger.Kind != mmp.Synthetic || o.Trigger.Sequence > o.Cause.Sequence || o.Trigger.TimeS > o.Cause.TimeS {
			return fmt.Errorf("synthetic trigger cause mismatch")
		}
		h, err := e.c.Trigger(*o.Trigger, "synthetic_checkpoint")
		if err != nil {
			return err
		}
		return e.handoff(h)
	case "owner":
		if o.Owner == nil || o.Owner.Cause != o.Cause || o.Owner.Evidence != "synthetic_owner" {
			return fmt.Errorf("bad synthetic ownership provenance")
		}
		e.keys[o.Owner.Page] = true
		return e.c.Owner(*o.Owner)
	case "capacity":
		if o.Capacity == nil || o.Capacity.Cause != o.Cause || o.Capacity.Evidence != "synthetic_capacity" {
			return fmt.Errorf("bad synthetic capacity provenance")
		}
		return e.c.Capacity(*o.Capacity)
	case "outcome":
		if o.Outcome == nil || o.Outcome.Cause != o.Cause || o.Outcome.Evidence != "synthetic_fixture" {
			return fmt.Errorf("bad synthetic outcome provenance")
		}
		r, err := e.c.Outcome(*o.Outcome)
		if err != nil {
			return err
		}
		return e.audit("explicit_outcome_result", "synthetic_fixture", o.Cause, r)
	case "resume":
		if o.Page == nil {
			return fmt.Errorf("missing resume page")
		}
		r, err := e.c.PPC.Resume(*o.Page, o.Cause)
		if err != nil {
			return err
		}
		return e.audit("explicit_resume", "synthetic_fixture", o.Cause, r)
	case "maintenance":
		return e.c.Maintenance(o.Epoch, o.Cause, o.ClearMonitors, o.ClearTriggers)
	case "ppc_maintenance":
		if o.ClearMonitors {
			return fmt.Errorf("PPC-only maintenance cannot clear monitors")
		}
		return e.c.PPCMaintenance(o.Epoch, o.Cause, o.ClearTriggers)
	case "reset_process":
		if e.model != nil {
			return fmt.Errorf("counterfactual process lifetime requires an independent fresh run")
		}
		if err := e.c.ResetProcess(o.PID, o.Cause); err != nil {
			return err
		}
		e.scorer.resetProcess(o.PID, o.Cause)
		return nil
	case "reset":
		if e.model != nil {
			return fmt.Errorf("counterfactual workload lifetime requires an independent fresh run")
		}
		if err := e.c.Reset(o.Cause); err != nil {
			return err
		}
		for pid := range e.scorer.epochs {
			e.scorer.resetProcess(pid, o.Cause)
		}
		return nil
	case "reference":
		if o.Event == nil || o.Event.Sequence != o.Cause.Sequence || o.Event.TimeS != o.Cause.TimeS {
			return fmt.Errorf("reference cause mismatch")
		}
		return e.reference(Reference{Event: *o.Event, Write: o.Write})
	default:
		return fmt.Errorf("unknown fixture operation %q", o.Kind)
	}
	return nil
}
func (e *engine) sidecar(r lt.Record, stage string) error {
	for i, o := range e.fixture.Operations {
		if e.used[i] {
			continue
		}
		if o.Cause.Sequence < r.EventID {
			return fmt.Errorf("unconsumed/backdated fixture operation")
		}
		if o.Cause.Sequence == r.EventID && o.Stage == stage {
			if o.Cause.TimeS != r.Time {
				return fmt.Errorf("sidecar timestamp differs from enclosing P3 record")
			}
			if err := e.apply(o); err != nil {
				return err
			}
			e.used[i] = true
		}
	}
	return nil
}
func validateFixture(f Fixture, max uint64) error {
	if f.Version != Version || f.Origin != "synthetic_fixture" || uint64(len(f.Operations)) > max {
		return fmt.Errorf("invalid fixture version/origin/bound")
	}
	var last mmp.Cause
	lastStage := -1
	seen := map[string]bool{}
	for _, o := range f.Operations {
		stage := map[string]int{"before": 0, "after_learning": 1, "after": 2}
		v, ok := stage[o.Stage]
		if !ok || o.Cause.Validate() != nil || o.Origin != "synthetic_fixture" || seen[o.Cause.ID] || o.Cause.Sequence < last.Sequence || o.Cause.TimeS < last.TimeS || (o.Cause.Sequence == last.Sequence && v < lastStage) {
			return fmt.Errorf("invalid fixture order/identity/stage")
		}
		seen[o.Cause.ID] = true
		last = o.Cause
		lastStage = v
	}
	return nil
}

// Run constructs fresh real objects; an error returns an incomplete prefix only.
// Integrity preflight examines bytes/counts, never supplies future addresses to
// the online components. Only finish/scoring/oracle see the completed stream.
func Run(ctx context.Context, cfg Config, emit func(Audit) error) (Result, error) {
	e := &engine{ctx: ctx, cfg: cfg, emit: emit, keys: map[ppc.PageKey]bool{}, sources: map[mmp.Source]bool{}}
	e.result = Result{ConnectionPolicy: "libra", Version: Version, Class: cfg.Class(), Mode: cfg.Mode, Policy: cfg.Policy, Status: "FAIL", Config: cfg, InputHashes: map[string]string{}, Handoffs: []pipeline.Handoff{}, Limitations: []string{"genuine_far_fault_unavailable", "hardware_local_counters_unavailable", "fixed_trace_is_not_policy_timing"}}
	fail := func(err error) (Result, error) { return e.result, err }
	if err := cfg.validate(); err != nil {
		return fail(err)
	}
	if err := checkContext(ctx); err != nil {
		return fail(err)
	}
	mc := mmp.DefaultConfig()
	mc.DepthThresholdPercent = uint64((100 + cfg.Budget - 1) / cfg.Budget)
	p, err := mmp.New(mc)
	if err != nil {
		return fail(err)
	}
	if cfg.Fixture != "" {
		if err = DecodeStrict(cfg.Fixture, &e.fixture); err != nil {
			return fail(err)
		}
		if err = validateFixture(e.fixture, cfg.MaxRecords); err != nil {
			return fail(err)
		}
		e.used = make([]bool, len(e.fixture.Operations))
		for _, s := range e.fixture.Checkpoints {
			if err = p.Restore(s); err != nil {
				return fail(err)
			}
			e.sources[s.Source] = true
		}
		h, err := Hash(cfg.Fixture)
		if err != nil {
			return fail(err)
		}
		e.result.InputHashes["fixture"] = h
	}
	if cfg.Mode != "synthetic_fixture" {
		for name, pair := range map[string][2]string{"trace": {cfg.Trace, cfg.Integrity.TraceSHA256}, "manifest": {cfg.Manifest, cfg.Integrity.ManifestSHA256}} {
			h, er := Hash(pair[0])
			if er != nil {
				return fail(er)
			}
			if h != pair[1] {
				return fail(fmt.Errorf("%s hash binding mismatch", name))
			}
			e.result.InputHashes[name] = h
		}
		cold, _ := mmp.New(mc)
		_, err = traceadapter.ReplayFile(cfg.Trace, cfg.Manifest, cfg.Format, cold, traceadapter.Config{Selection: cfg.Selection, TriggerMode: traceadapter.NoTriggers, MaxRecords: cfg.MaxRecords}, nil)
		if err != nil {
			return fail(err)
		}
	}
	ec := estimator.DefaultConfig()
	ec.Label = mmp.SyntheticThreshold
	if cfg.Evidence == string(mmp.Tier1DemandProxy) {
		ec.Label = mmp.Tier1DemandProxy
	}
	pc := ppc.DefaultConfig()
	pc.Costs = cfg.Costs
	pc.MaxPages = 100000
	pc.MaxRequests = 1000000
	pc.MaxActions = 1000000
	if cfg.Model != nil {
		pc.GPUs = nil
		for _, s := range cfg.Model.Capacity {
			pc.GPUs = append(pc.GPUs, s.GPU)
		}
		ec.GPUs = append([]int(nil), pc.GPUs...)
	}
	componentConfig := ComponentConfig{MMP: mc, Estimator: ec, PPC: pc, Pipeline: pipeline.Config{Enabled: cfg.Enabled, Monitoring: cfg.Evidence != "none", DemandProxy: cfg.Evidence == string(mmp.Tier1DemandProxy)}}
	cfg.Components = &componentConfig
	e.cfg = cfg
	e.result.Config = cfg
	e.scorer = newScorer(cfg)
	e.c, err = pipeline.New(p, pipeline.Config{Enabled: cfg.Enabled, Monitoring: cfg.Evidence != "none", DemandProxy: cfg.Evidence == string(mmp.Tier1DemandProxy)}, ec, pc, func(a pipeline.Audit) error { return e.audit(a.Kind, "existing_phase5_component", a.Cause, a.Data) })
	if err != nil {
		return fail(err)
	}
	if cfg.Model != nil {
		e.model = newModel(*cfg.Model, cfg.Costs)
		for i, s := range cfg.Model.Capacity {
			v, can := s.FreePages, s.CanMap
			c := mmp.Cause{ID: fmt.Sprintf("hypothetical-capacity:%d", i), Sequence: 1}
			if err = e.c.Capacity(ppc.Capacity{GPU: s.GPU, FreePages: &v, CanMap: &can, Cause: c, Evidence: "synthetic_capacity"}); err != nil {
				return fail(err)
			}
		}
		for i, s := range cfg.Model.Initial {
			owner := s.Owner
			c := mmp.Cause{ID: fmt.Sprintf("hypothetical-owner:%d", i), Sequence: 1}
			if err = e.c.Owner(ppc.Ownership{Page: s.Page, Owner: &owner, Cause: c, Evidence: "synthetic_owner"}); err != nil {
				return fail(err)
			}
			e.keys[s.Page] = true
		}
	}
	if cfg.Mode == "synthetic_fixture" {
		for i, o := range e.fixture.Operations {
			if err = checkContext(ctx); err != nil {
				return fail(err)
			}
			if err = e.apply(o); err != nil {
				return fail(fmt.Errorf("fixture operation %d: %w", i+1, err))
			}
			e.lastTime = o.Cause.TimeS
			e.record = o.Cause.Sequence
			e.used[i] = true
		}
		e.result.Trace.Records = uint64(len(e.fixture.Operations))
	} else {
		options := pipeline.TraceOptions{IgnoreObservedOwners: cfg.Mode == "counterfactual" || cfg.Mode == "oracle_bound"}
		options.BeforeRecord = func(r lt.Record) error {
			e.record = r.EventID
			e.lastTime = r.Time
			ev := event(r)
			if err = e.audit("observed_record", cfg.InputOrigin, stamp(ev, "record"), r); err != nil {
				return err
			}
			if err = e.sidecar(r, "before"); err != nil {
				return err
			}
			if r.Type == "demand_access" && selected(cfg.Selection, r.Path) {
				if err = e.reference(Reference{Event: ev, Write: *r.Write}); err != nil {
					return err
				}
			}
			if r.Type == "pte_map" || r.Type == "migration_complete" || r.Type == "migration_start" {
				e.keys[ppc.PageKey{PID: ev.PID, VPN: ev.VPN}] = true
			}
			return nil
		}
		options.AfterLearning = func(r lt.Record, l mmp.Learning) error { e.learn(event(r)); return e.sidecar(r, "after_learning") }
		options.AfterRecord = func(r lt.Record) error { return e.sidecar(r, "after") }
		tc := traceadapter.Config{Selection: cfg.Selection, TriggerMode: cfg.Trigger, MaxRecords: cfg.MaxRecords}
		e.result.Trace, err = e.c.TraceFileWithOptions(cfg.Trace, cfg.Manifest, cfg.Format, tc, options, e.handoff)
		if err != nil {
			return fail(err)
		}
	}
	for i, used := range e.used {
		if !used {
			return fail(fmt.Errorf("unconsumed fixture operation %d", i+1))
		}
	}
	for name, path := range map[string]string{"trace": cfg.Trace, "manifest": cfg.Manifest, "fixture": cfg.Fixture} {
		if path != "" {
			h, er := Hash(path)
			if er != nil {
				return fail(er)
			}
			if h != e.result.InputHashes[name] {
				return fail(fmt.Errorf("input changed during replay"))
			}
		}
	}
	e.result.Estimator = e.c.Estimator.Snapshot()
	e.result.PPC = e.c.PPC.SnapshotStats()
	if err = conservation(e.result.Estimator, e.result.PPC); err != nil {
		return fail(err)
	}
	keys := []ppc.PageKey{}
	for k := range e.keys {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].PID != keys[j].PID {
			return keys[i].PID < keys[j].PID
		}
		return keys[i].VPN < keys[j].VPN
	})
	for _, k := range keys {
		if p, ok := e.c.PPC.Snapshot(k); ok {
			e.result.Pages = append(e.result.Pages, p)
		}
	}
	sources := []mmp.Source{}
	for s := range e.sources {
		sources = append(sources, s)
	}
	sort.Slice(sources, func(i, j int) bool {
		a, b := sources[i], sources[j]
		if a.PID != b.PID {
			return a.PID < b.PID
		}
		if a.GPU != b.GPU {
			return a.GPU < b.GPU
		}
		return a.CU < b.CU
	})
	for _, s := range sources {
		if v, ok := p.Snapshot(s); ok {
			e.result.MMAT = append(e.result.MMAT, v)
		}
	}
	e.result.Scores, e.result.Episodes, err = e.scorer.finish(e.lastTime)
	if err != nil {
		return fail(err)
	}
	e.result.Forecasts = e.scorer.forecasts
	if cfg.Model != nil {
		var steps []AnalyticalStep
		e.result.Comparators, steps, err = CompareBaselinesDetailed(e.result.References, *cfg.Model, *cfg.Costs)
		if err == nil {
			for _, step := range steps {
				if err = e.audit("analytical_baseline_reference", "analytical_counterfactual", stamp(step.Reference.Event, "baseline:"+step.Policy), step); err != nil {
					break
				}
			}
		}
		if err != nil {
			return fail(err)
		}
		if cfg.Mode != "oracle_bound" {
			e.result.Comparators["libra"] = e.model.finish()
		}
		v, er := OracleCost(e.result.References, *cfg.Model, *cfg.Costs)
		if er != nil {
			e.result.OracleStatus = er.Error()
			if cfg.Mode == "oracle_bound" {
				return fail(er)
			}
		} else {
			e.result.OracleCost = &v
			e.result.OracleStatus = "PASS: exact simplified objective, future-aware"
		}
	}
	e.result.Complete = true
	e.result.Status = "PASS"
	if len(e.result.Handoffs) == 0 {
		e.result.Status = "INSUFFICIENT_TRIGGER_EVIDENCE"
	} else if e.result.PPC.Proposals == 0 && cfg.Mode == "observed_shadow" {
		e.result.Status = "INSUFFICIENT_EVIDENCE"
	}
	if cfg.Mode == "oracle_bound" {
		e.result.Status = "PASS"
	}
	return e.result, nil
}
func conservation(e estimator.Stats, p ppc.Stats) error {
	if e.Observations != e.Admitted+e.UnknownOwner+e.Remote+e.Unmonitored+e.Duplicate+e.Rejected || e.RoutedUnits != e.PendingUnits+e.SampledUnits+e.DroppedUnits+e.OverflowUnits || e.SampledUnits != e.AppliedDelta+e.SaturationLost || e.SampleInputs != e.Samples+e.EarlySamples+e.StaleSamples+e.DuplicateSamples+e.SampleRejected {
		return fmt.Errorf("estimator accounting failure")
	}
	if p.Proposals != p.Confirmed+p.Failed+p.TimedOut+p.Cancelled+p.Pending || p.Evaluations != p.Proposals+p.NoOps+p.Defers+p.Rejects {
		return fmt.Errorf("PPC accounting failure")
	}
	return nil
}
