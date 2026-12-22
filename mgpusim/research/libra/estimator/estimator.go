// Package estimator implements a labeled functional approximation of local
// access-counter sampling and native GPU-page lookup registers. It creates no
// interrupts or simulator operations.
package estimator

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

// Config exposes assumptions, not paper hardware cadence/threshold claims.
type Config struct {
	GPUs                   []int
	CUs                    int
	MaxVPN                 uint64
	Label                  mmp.EvidenceLabel
	DeferGPUReports        bool // explicit runtime backpressure fixture; production drains at real event boundaries
	Threshold              uint64
	MaxMonitors, MaxEvents int
	MaxDelta, MaxPending   uint64
	AgeShift               uint
	ClearResidualOnAge     bool
}

// DefaultConfig samples explicit synthetic observations; proxy mode is opt-in.
func DefaultConfig() Config {
	return Config{GPUs: []int{1, 2}, CUs: 64, MaxVPN: (1 << 36) - 1, Label: mmp.SyntheticThreshold, Threshold: 4, MaxMonitors: 4096, MaxEvents: 1000000, MaxDelta: 1 << 20, MaxPending: 1 << 30, AgeShift: 1, ClearResidualOnAge: true}
}
func (c Config) validate() error {
	if !c.Label.Valid() || c.CUs < 1 || c.MaxMonitors < 1 || c.MaxEvents < 1 || c.Threshold == 0 || c.Threshold > c.MaxPending || c.MaxDelta == 0 || c.AgeShift > 63 || len(c.GPUs) == 0 {
		return fmt.Errorf("invalid estimator config")
	}
	if c.MaxDelta > math.MaxUint64/uint64(c.MaxMonitors)/uint64(c.MaxEvents) {
		return fmt.Errorf("unsafe observation accounting bounds")
	}
	seen := map[int]bool{}
	for _, g := range c.GPUs {
		if g < 1 || seen[g] {
			return fmt.Errorf("invalid GPU set")
		}
		seen[g] = true
	}
	return nil
}

// Page distinguishes per-GPU physical access evidence from CU learning context.
type Page struct {
	PID uint64
	GPU int
	VPN uint64
}

// Observation counts native lookup/completion units or explicit synthetic
// accesses, never predictions. Owner=nil or a different owner prevents local
// admission; the evidence label fixes the population for this instance.
type Observation struct {
	LogicalID string `json:"logical_request_id,omitempty"` // canonical native root, GPU-page mode only
	Page      Page
	Origin    mmp.Source
	Cause     mmp.Cause
	Delta     uint64
	Owner     *int
	Label     mmp.EvidenceLabel
	Lifetime  *mmp.PageLifetime `json:"native_lifetime,omitempty"`
}

// Result is an explicit admitted/ignored/rejected outcome with live MMP receipt.
type Result struct {
	Token     *mmp.MonitorToken `json:"subscriber,omitempty"`
	GPUReport *GPUReport        `json:"gpu_page_report,omitempty"`
	Status    string            `json:"status"`
	Routed    uint64            `json:"routed"`
	Update    *mmp.UpdateResult `json:"mmp_update,omitempty"`
}

// Stats separates physical observations from fanout observation units.
type Stats struct {
	Observations, Admitted, UnknownOwner, Remote, Unmonitored, Duplicate, Rejected      uint64
	InputUnits, RoutedUnits, SampledUnits, PendingUnits, DroppedUnits, OverflowUnits    uint64
	Samples, EarlySamples, StaleSamples, DuplicateSamples, AppliedDelta, SaturationLost uint64
	SampleInputs, SampleRejected                                                        uint64
}
type scopeWay struct {
	mmp.Source
	Way int
}
type binding struct {
	Token   mmp.MonitorToken
	Pending uint64
}
type seen struct {
	Fingerprint string
	PID         uint64
}

// Estimator stores residuals/subscriptions only. MMAT owns the live estimates.
type Estimator struct {
	gpuRegisters map[gpuKey]*gpuRegister
	gpuSerial    uint64
	gpuStats     GPUStats
	mu           sync.Mutex
	cfg          Config
	p            *mmp.Predictor
	bindings     map[mmp.MonitorToken]*binding
	ways         map[scopeWay]mmp.MonitorToken
	seen         map[string]seen
	last         *mmp.Cause
	stats        Stats
	pteHints     map[pteHintKey]uint8
	pdeHints     map[pdeHintKey]uint8
	compStats    CompressibilityStats
}

// New binds the estimator to the actual existing predictor instance.
func New(c Config, p *mmp.Predictor) (*Estimator, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	if p == nil {
		return nil, fmt.Errorf("nil predictor")
	}
	c.GPUs = append([]int(nil), c.GPUs...)
	return &Estimator{cfg: c, p: p, bindings: map[mmp.MonitorToken]*binding{}, ways: map[scopeWay]mmp.MonitorToken{}, seen: map[string]seen{}}, nil
}

// EvidenceLabel identifies this instance's configured source; it cannot upgrade
// a proxy or synthetic source to modeled hardware evidence after construction.
func (e *Estimator) EvidenceLabel() mmp.EvidenceLabel { return e.cfg.Label }
func (e *Estimator) gpu(g int) bool {
	for _, v := range e.cfg.GPUs {
		if v == g {
			return true
		}
	}
	return false
}
func fingerprint(v interface{}) string { b, _ := json.Marshal(v); return string(b) }
func (e *Estimator) order(c mmp.Cause) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if e.last != nil && (c.Sequence < e.last.Sequence || c.TimeS < e.last.TimeS) {
		return fmt.Errorf("estimator order decreases")
	}
	return nil
}
func (e *Estimator) drop(t mmp.MonitorToken) {
	if b := e.bindings[t]; b != nil {
		e.gpuUnbind(t)
		e.stats.DroppedUnits += b.Pending
		delete(e.bindings, t)
		delete(e.ways, scopeWay{t.Source, t.Way})
	}
}
func (e *Estimator) tokens() []mmp.MonitorToken {
	out := []mmp.MonitorToken{}
	for t := range e.bindings {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Generation < out[j].Generation })
	return out
}

// Bind selects the first learned page, or explicitly replaces a monitored page.
// Residuals of a retired token cannot leak into a fresh monitoring generation.
func (e *Estimator) Bind(s mmp.Source, way int, vpn uint64, c mmp.Cause, lifetime ...mmp.PageLifetime) (mmp.MonitorToken, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.order(c); err != nil {
		return mmp.MonitorToken{}, err
	}
	if !e.gpu(s.GPU) || s.PID == 0 || s.CU < 0 || s.CU >= e.cfg.CUs || vpn > e.cfg.MaxVPN {
		return mmp.MonitorToken{}, fmt.Errorf("invalid monitor source/page")
	}
	k := scopeWay{s, way}
	old, exists := e.ways[k]
	if !exists && len(e.bindings) >= e.cfg.MaxMonitors {
		return mmp.MonitorToken{}, fmt.Errorf("monitor capacity exhausted")
	}
	if e.cfg.Label == mmp.NativeGPUPageLookups && len(lifetime) == 1 && e.gpuRegisters[gpuKey{Page{PID: s.PID, GPU: s.GPU, VPN: vpn}, lifetime[0]}] == nil && e.gpuSerial == math.MaxUint64 {
		return mmp.MonitorToken{}, fmt.Errorf("native GPU generation exhausted")
	}
	t, err := e.p.RegisterMonitor(s, way, vpn, c, e.cfg.Label, lifetime...)
	if err != nil {
		return t, err
	}
	if exists && old != t {
		e.drop(old)
	}
	if e.bindings[t] == nil {
		e.bindings[t] = &binding{Token: t}
		e.ways[k] = t
	}
	if e.cfg.Label == mmp.NativeGPUPageLookups && t.Allocation != 0 {
		e.gpuBind(t)
	}
	e.last = &c
	return t, nil
}

// Ensure keeps the first selected page until the underlying way is replaced.
func (e *Estimator) Ensure(s mmp.Source, way int, c mmp.Cause) (mmp.MonitorToken, error) {
	state, ok := e.p.Snapshot(s)
	if !ok || way < 0 || way >= len(state.Ways) || !state.Ways[way].Valid {
		return mmp.MonitorToken{}, fmt.Errorf("missing learned way")
	}
	vpn := state.Ways[way].LastVPN
	if state.Ways[way].MonitoringVPN != nil {
		vpn = *state.Ways[way].MonitoringVPN
	}
	e.mu.Lock()
	t, exists := e.ways[scopeWay{s, way}]
	e.mu.Unlock()
	if exists && e.p.MonitorValid(t) && t.Allocation != 0 && t.Mapping != 0 {
		return e.Bind(s, way, vpn, c, mmp.PageLifetime{Allocation: t.Allocation, Mapping: t.Mapping})
	}
	return e.Bind(s, way, vpn, c)
}

// Retire drops an obsolete monitor and accounts residuals, without touching
// learning. The next eligible local observation can acquire a new generation.
func (e *Estimator) Retire(t mmp.MonitorToken, c mmp.Cause) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.order(c); err != nil {
		return err
	}
	if _, err := e.p.ReleaseMonitor(t, c, e.cfg.Label); err != nil {
		return err
	}
	e.drop(t)
	e.last = &c
	return nil
}

// Observe admits only proven local evidence and routes units to current monitors.
func (e *Estimator) Observe(o Observation) (Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stats.Observations++
	reject := func(err error) (Result, error) { e.stats.Rejected++; return Result{Status: "rejected"}, err }
	if err := o.Cause.Validate(); err != nil {
		return reject(err)
	}
	if o.Label.NativeLocal() && (o.Lifetime == nil || o.Lifetime.Allocation == 0 || o.Lifetime.Mapping == 0) {
		return reject(fmt.Errorf("modeled local count lacks native lifetime"))
	}
	if !e.gpu(o.Page.GPU) || o.Page.PID == 0 || o.Page.VPN > e.cfg.MaxVPN || o.Origin.GPU != o.Page.GPU || o.Origin.PID != o.Page.PID || o.Origin.CU < 0 || o.Origin.CU >= e.cfg.CUs || o.Delta == 0 || o.Delta > e.cfg.MaxDelta || o.Label != e.cfg.Label {
		return reject(fmt.Errorf("invalid local observation"))
	}
	if o.Owner != nil && *o.Owner != 0 && !e.gpu(*o.Owner) {
		return reject(fmt.Errorf("invalid owner evidence"))
	}
	if e.cfg.Label == mmp.NativeGPUPageLookups {
		return e.observeGPU(o)
	}
	id := "obs:" + o.Cause.ID
	fp := fingerprint(o)
	if prev, ok := e.seen[id]; ok {
		if prev.Fingerprint != fp {
			return reject(fmt.Errorf("observation ID reused"))
		}
		e.stats.Duplicate++
		return Result{Status: "ignored_duplicate"}, nil
	}
	if err := e.order(o.Cause); err != nil {
		return reject(err)
	}
	if len(e.seen) >= e.cfg.MaxEvents {
		return reject(fmt.Errorf("estimator event ledger exhausted"))
	}
	// Process reset frees identities/subscriptions, not workload-wide totals.
	// Check cumulative accounting as well as per-configuration products.
	var fanout uint64
	if o.Owner != nil && *o.Owner == o.Page.GPU {
		for _, t := range e.tokens() {
			if e.matches(t, o) && e.p.MonitorValid(t) {
				fanout++
			}
		}
	}
	if fanout > 0 && (o.Delta > math.MaxUint64-e.stats.InputUnits || o.Delta*fanout > math.MaxUint64-e.stats.RoutedUnits) {
		return reject(fmt.Errorf("workload accounting capacity exhausted; explicit workload reset required"))
	}
	e.seen[id] = seen{fp, o.Page.PID}
	e.last = &o.Cause
	if o.Owner == nil {
		e.stats.UnknownOwner++
		return Result{Status: "ignored_unknown_owner"}, nil
	}
	if *o.Owner != o.Page.GPU {
		e.stats.Remote++
		return Result{Status: "ignored_remote"}, nil
	}
	var routed uint64
	for _, t := range e.tokens() {
		if !e.matches(t, o) {
			continue
		}
		if !e.p.MonitorValid(t) {
			e.drop(t)
			continue
		}
		b := e.bindings[t]
		add := o.Delta
		if add > e.cfg.MaxPending-b.Pending {
			add = e.cfg.MaxPending - b.Pending
		}
		b.Pending += add
		e.stats.OverflowUnits += o.Delta - add
		routed += o.Delta
	}
	if routed == 0 {
		e.stats.Unmonitored++
		return Result{Status: "ignored_unmonitored"}, nil
	}
	e.stats.Admitted++
	e.stats.InputUnits += o.Delta
	e.stats.RoutedUnits += routed
	return Result{Status: "admitted", Routed: routed}, nil
}

func (e *Estimator) matches(t mmp.MonitorToken, o Observation) bool {
	if t.PID != o.Page.PID || t.GPU != o.Page.GPU || t.VPN != o.Page.VPN {
		return false
	}
	if !o.Label.NativeLocal() {
		return true
	} // Existing explicit P5 proxy fanout.
	return t.Source == o.Origin && o.Lifetime != nil && t.Allocation == o.Lifetime.Allocation && t.Mapping == o.Lifetime.Mapping
}

// Sample consumes exactly one threshold after enough causal observations.
func (e *Estimator) Sample(t mmp.MonitorToken, c mmp.Cause) (Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cfg.Label == mmp.NativeGPUPageLookups {
		return Result{}, fmt.Errorf("GPU page reports require shared drain")
	}
	e.stats.SampleInputs++
	id := "sample:" + c.ID
	fp := fingerprint(struct {
		Token mmp.MonitorToken
		Cause mmp.Cause
	}{t, c})
	reject := func(err error) (Result, error) { e.stats.SampleRejected++; return Result{Status: "rejected"}, err }
	if err := c.Validate(); err != nil {
		return reject(err)
	}
	if old, ok := e.seen[id]; ok {
		if old.Fingerprint != fp {
			return reject(fmt.Errorf("sample ID reused"))
		}
		e.stats.DuplicateSamples++
		return Result{Status: "ignored_duplicate"}, nil
	}
	if err := e.order(c); err != nil {
		return reject(err)
	}
	if len(e.seen) >= e.cfg.MaxEvents {
		return reject(fmt.Errorf("estimator event ledger exhausted"))
	}
	b := e.bindings[t]
	if b == nil || !e.p.MonitorValid(t) {
		e.drop(t)
		e.stats.StaleSamples++
		e.seen[id] = seen{fp, t.PID}
		e.last = &c
		return Result{Status: "ignored_stale"}, nil
	}
	if b.Pending < e.cfg.Threshold {
		e.stats.EarlySamples++
		e.seen[id] = seen{fp, t.PID}
		e.last = &c
		return Result{Status: "ignored_below_threshold"}, nil
	}
	u, err := e.p.ApplyAccessUpdate(mmp.AccessUpdate{Token: t, Cause: c, Kind: mmp.Increment, Delta: e.cfg.Threshold, Label: e.cfg.Label})
	if err != nil {
		return reject(err)
	}
	e.seen[id] = seen{fp, t.PID}
	e.last = &c
	if u.Status != "applied" {
		if u.Status == "ignored_stale" {
			e.drop(t)
			e.stats.StaleSamples++
		} else {
			e.stats.DuplicateSamples++
		}
		return Result{Status: u.Status, Update: &u}, nil
	}
	b.Pending -= e.cfg.Threshold
	e.stats.Samples++
	e.stats.SampledUnits += e.cfg.Threshold
	e.stats.AppliedDelta += u.AppliedDelta
	e.stats.SaturationLost += u.SaturationLost
	return Result{Status: "applied", Update: &u}, nil
}

// Drain emits explicit derived sample calls in generation order, not Go-map order.
func (e *Estimator) Drain(c mmp.Cause) ([]Result, error) {
	e.mu.Lock()
	if e.cfg.Label == mmp.NativeGPUPageLookups {
		defer e.mu.Unlock()
		return e.drainGPU(c)
	}
	tokens := e.tokens()
	e.mu.Unlock()
	out := []Result{}
	for _, t := range tokens {
		for n := 0; ; n++ {
			e.mu.Lock()
			b := e.bindings[t]
			ready := b != nil && b.Pending >= e.cfg.Threshold
			e.mu.Unlock()
			if !ready {
				break
			}
			stamp := c
			stamp.ID = fmt.Sprintf("%s:sample:%d:%d", c.ID, t.Generation, n)
			r, err := e.Sample(t, stamp)
			if err != nil {
				return out, err
			}
			out = append(out, r)
			if r.Status != "applied" {
				break
			}
		}
	}
	return out, nil
}

// Snapshot reconciles routed observation units without exposing mutable state.
func (e *Estimator) Snapshot() Stats {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.stats
	for _, b := range e.bindings {
		s.PendingUnits += b.Pending
	}
	return s
}

// Maintenance explicitly ages live MMAT counts. Unknown stays unknown; residual
// clearing is a named policy and accounts discarded units separately.
func (e *Estimator) Maintenance(c mmp.Cause, clearMonitors bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.order(c); err != nil {
		return err
	}
	if err := e.checkMaintenance(c); err != nil {
		return err
	}
	for _, t := range e.tokens() {
		if !e.p.MonitorValid(t) {
			e.drop(t)
			continue
		}
		stamp := c
		stamp.ID = fmt.Sprintf("%s:age:%d", c.ID, t.Generation)
		if _, err := e.p.ApplyAccessUpdate(mmp.AccessUpdate{Token: t, Cause: stamp, Kind: mmp.Age, Shift: e.cfg.AgeShift, Label: e.cfg.Label}); err != nil {
			return err
		}
		if e.cfg.ClearResidualOnAge {
			e.stats.DroppedUnits += e.bindings[t].Pending
			e.bindings[t].Pending = 0
		}
		if clearMonitors {
			stamp.ID = fmt.Sprintf("%s:release:%d", c.ID, t.Generation)
			if _, err := e.p.ReleaseMonitor(t, stamp, e.cfg.Label); err != nil {
				return err
			}
			e.drop(t)
		}
	}
	if e.cfg.Label == mmp.NativeGPUPageLookups && e.cfg.ClearResidualOnAge {
		for _, r := range e.gpuRegisters {
			e.gpuStats.DroppedUnits += r.Total - r.Reported
			r.Reported = r.Total
			r.Ends = nil
			for t := range r.Subs {
				r.Subs[t] = r.Total
			}
		}
	}
	e.last = &c
	return nil
}

func (e *Estimator) checkMaintenance(c mmp.Cause) error {
	updates := []mmp.AccessUpdate{}
	for _, t := range e.tokens() {
		if e.p.MonitorValid(t) {
			stamp := c
			stamp.ID = fmt.Sprintf("%s:age:%d", c.ID, t.Generation)
			updates = append(updates, mmp.AccessUpdate{Token: t, Cause: stamp, Kind: mmp.Age, Shift: e.cfg.AgeShift, Label: e.cfg.Label})
		}
	}
	return e.p.CheckAccessUpdates(updates)
}

// CheckMaintenance rejects invalid order/capacity before any count is aged.
func (e *Estimator) CheckMaintenance(c mmp.Cause) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.order(c); err != nil {
		return err
	}
	return e.checkMaintenance(c)
}

// ResetProcess releases only that PID's subscriptions; it does not reset MMP
// learning. The composition layer separately resets its learning/coordinator.
func (e *Estimator) ResetProcess(pid uint64, c mmp.Cause) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if pid == 0 {
		return fmt.Errorf("invalid PID")
	}
	if err := e.order(c); err != nil {
		return err
	}
	if err := e.p.CheckMonitorCause(c); err != nil {
		return err
	}
	for _, t := range e.tokens() {
		if t.PID == pid {
			if e.p.MonitorValid(t) {
				stamp := c
				stamp.ID = fmt.Sprintf("%s:reset:%d", c.ID, t.Generation)
				if _, err := e.p.ReleaseMonitor(t, stamp, e.cfg.Label); err != nil {
					return err
				}
			}
			e.drop(t)
		}
	}
	for id, v := range e.seen {
		if v.PID == pid {
			delete(e.seen, id)
		}
	}
	for k := range e.pteHints {
		if k.PID == pid {
			delete(e.pteHints, k)
		}
	}
	for k := range e.pdeHints {
		if k.PID == pid {
			delete(e.pdeHints, k)
		}
	}
	e.last = &c
	return nil
}

// ClearMonitors retires subscriptions without a second aging operation.
func (e *Estimator) ClearMonitors(c mmp.Cause) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.order(c); err != nil {
		return err
	}
	for _, t := range e.tokens() {
		if e.p.MonitorValid(t) {
			s := c
			s.ID = fmt.Sprintf("%s:clear:%d", c.ID, t.Generation)
			if _, err := e.p.ReleaseMonitor(t, s, e.cfg.Label); err != nil {
				return err
			}
		}
		e.drop(t)
	}
	e.last = &c
	return nil
}

// Reset is an explicit workload boundary; the caller resets MMP learning too.
func (e *Estimator) Reset(c mmp.Cause) error {
	if err := e.ClearMonitors(c); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seen = map[string]seen{}
	e.last = nil
	e.stats = Stats{}
	e.gpuStats = GPUStats{}
	e.pteHints = nil
	e.pdeHints = nil
	e.compStats = CompressibilityStats{}
	// Keep generation serial monotonic across workload boundaries.
	return nil
}
