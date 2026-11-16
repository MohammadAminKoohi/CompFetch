package mmp

import (
	"fmt"
	"math"
)

// Cause is an enclosing original/synthetic event plus a separately named derived
// operation. ID is not a fabricated Phase 3 record ID. TimeS is in seconds.
type Cause struct {
	ID       string  `json:"id"`
	Sequence uint64  `json:"event_id"`
	TimeS    float64 `json:"sim_time_s"`
}

// Validate checks a usable causal stamp, without reordering an input stream.
func (c Cause) Validate() error {
	if c.ID == "" || c.Sequence == 0 || c.TimeS < 0 || math.IsNaN(c.TimeS) || math.IsInf(c.TimeS, 0) {
		return fmt.Errorf("invalid causal identity/time")
	}
	return nil
}

// EvidenceLabel distinguishes functional synthetic counters from demand proxies.
type EvidenceLabel string

const (
	SyntheticThreshold   EvidenceLabel = "synthetic_counter_threshold"
	Tier1DemandProxy     EvidenceLabel = "tier1_observed_demand_proxy"
	Tier1LocalTLB        EvidenceLabel = "tier1_modeled_local_tlb_counter"
	Tier1LocalLookups    EvidenceLabel = "tier1_modeled_local_l1_lookup_counter_v1"
	NativeGPUPageLookups EvidenceLabel = "native_gpu_page_local_lookup_counter_v1"
)

func (l EvidenceLabel) Valid() bool {
	return l == SyntheticThreshold || l == Tier1DemandProxy || l.NativeLocal()
}

// NativeLocal requires generation-bound native-local proof. GPU-page lookup
// reports retain a distinct label; their token CU identifies the subscriber.
// Hit-only and expanded lookup evidence retain distinct provenance labels.
func (l EvidenceLabel) NativeLocal() bool {
	return l == Tier1LocalTLB || l == Tier1LocalLookups || l == NativeGPUPageLookups
}

// PageLifetime is native allocation/mapping identity, independent of VM types.
// Zero denotes unavailable identity, never a current native counter lease.
type PageLifetime struct{ Allocation, Mapping uint64 }

type wayKey struct {
	Source
	Way int
}

// MonitorToken prevents a notification for a retired monitor/way being reused.
type MonitorToken struct {
	Source
	Way        int    `json:"way"`
	VPN        uint64 `json:"monitor_vpn"`
	Generation uint64 `json:"generation"`
	Allocation uint64 `json:"allocation_generation,omitempty"`
	Mapping    uint64 `json:"mapping_version,omitempty"`
}

// MonitorEvidence travels with actual MMP candidates when runtime evidence exists.
type MonitorEvidence struct {
	Label EvidenceLabel `json:"label"`
	Token MonitorToken  `json:"token"`
	Cause Cause         `json:"cause"`
}
type monitorState struct {
	Token    MonitorToken
	Label    EvidenceLabel
	Evidence *MonitorEvidence
}

// UpdateKind mutates only live monitoring metadata, never stride learning.
type UpdateKind string

const (
	Increment  UpdateKind = "increment"
	Age        UpdateKind = "age"
	Invalidate UpdateKind = "invalidate"
)

// AccessUpdate is either a positive sampled delta, explicit aging, or unknown.
type AccessUpdate struct {
	Token MonitorToken
	Cause Cause
	Kind  UpdateKind
	Delta uint64
	Shift uint
	Label EvidenceLabel
}

// UpdateResult accounts applied deltas, saturation, stale tokens and retries.
type UpdateResult struct {
	Status         string `json:"status"`
	Known          bool   `json:"known"`
	Count          uint64 `json:"count"`
	AppliedDelta   uint64 `json:"applied_delta"`
	SaturationLost uint64 `json:"saturation_lost"`
}

func (p *Predictor) monitorOrder(c Cause) error {
	if e := c.Validate(); e != nil {
		return e
	}
	if p.monitorWatermark != nil && (c.Sequence < p.monitorWatermark.Sequence || c.TimeS < p.monitorWatermark.TimeS) {
		return fmt.Errorf("monitor order decreases")
	}
	if p.last != nil && (c.Sequence < p.last.Sequence || c.TimeS < p.last.TimeS || (c.Sequence == p.last.Sequence && p.lastStage == 1)) {
		return fmt.Errorf("monitor update must precede same-event trigger")
	}
	return nil
}
func (p *Predictor) invalidateMonitor(s Source, way int) { delete(p.monitors, wayKey{s, way}) }
func (p *Predictor) copyEvidence(e *MonitorEvidence) *MonitorEvidence {
	if e == nil {
		return nil
	}
	v := *e
	return &v
}
func (p *Predictor) monitorEvidence(s Source, way int) *MonitorEvidence {
	m := p.monitors[wayKey{s, way}]
	if m == nil {
		return nil
	}
	return p.copyEvidence(m.Evidence)
}

// RegisterMonitor binds a valid existing way. Same selection is idempotent;
// selecting a different page/evidence class retires the token and resets estimate.
func (p *Predictor) RegisterMonitor(s Source, way int, vpn uint64, c Cause, label EvidenceLabel, lifetime ...PageLifetime) (MonitorToken, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.validSource(s); e != nil {
		return MonitorToken{}, e
	}
	w := p.contexts[s]
	if way < 0 || way >= len(w) || !w[way].Valid || !p.validVPN(vpn) || !label.Valid() {
		return MonitorToken{}, fmt.Errorf("invalid existing way/monitor/evidence")
	}
	if e := p.monitorOrder(c); e != nil {
		return MonitorToken{}, e
	}
	k := wayKey{s, way}
	var life PageLifetime
	if len(lifetime) > 1 {
		return MonitorToken{}, fmt.Errorf("multiple native lifetimes")
	}
	if len(lifetime) == 1 {
		life = lifetime[0]
		if life.Allocation == 0 || life.Mapping == 0 {
			return MonitorToken{}, fmt.Errorf("invalid native lifetime")
		}
	}
	if old := p.monitors[k]; old != nil && old.Token.VPN == vpn && old.Label == label && old.Token.Allocation == life.Allocation && old.Token.Mapping == life.Mapping {
		p.monitorWatermark = &c
		return old.Token, nil
	}
	// Distance constrains acquisition, not an existing monitor's lifetime. A
	// sequential stream can advance arbitrarily far while retaining the same way.
	if distance(vpn, w[way].LastVPN) >= p.cfg.WayDistance {
		return MonitorToken{}, fmt.Errorf("new monitor is outside way distance")
	}
	if p.monitorSerial == math.MaxUint64 {
		return MonitorToken{}, fmt.Errorf("monitor generation exhausted")
	}
	p.monitorSerial++
	token := MonitorToken{Source: s, Way: way, VPN: vpn, Generation: p.monitorSerial, Allocation: life.Allocation, Mapping: life.Mapping}
	if p.monitors == nil {
		p.monitors = map[wayKey]*monitorState{}
	}
	p.monitors[k] = &monitorState{Token: token, Label: label}
	w[way].MonitoringVPN = &vpn
	w[way].AccessKnown = false
	w[way].AccessCount = 0
	p.monitorWatermark = &c
	return token, nil
}

// MonitorValid is a read-only token/lifetime check for observation routing.
func (p *Predictor) MonitorValid(t MonitorToken) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.monitors[wayKey{t.Source, t.Way}]
	return m != nil && m.Token == t
}

// ReadAccessEstimate reads the existing live MMAT estimate without triggering,
// training or manufacturing a prediction. Unknown evidence remains nil.
func (p *Predictor) ReadAccessEstimate(s Source, way int) (*uint64, *MonitorEvidence) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.contexts[s]
	if way < 0 || way >= len(w) || !w[way].Valid || !w[way].AccessKnown {
		return nil, nil
	}
	n := w[way].AccessCount
	return &n, p.monitorEvidence(s, way)
}

// ApplyAccessUpdate applies proven evidence to the authoritative MMAT count.
// It never changes LastVPN, stride slots, trigger tables or miss deduplication.
// A stale token or identical retry is an explicit no-op, even after replacement.
func (p *Predictor) ApplyAccessUpdate(u AccessUpdate) (UpdateResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.applyAccessUpdate(u)
}
func (p *Predictor) validateAccessUpdate(u AccessUpdate) (string, error) {
	if e := u.Cause.Validate(); e != nil {
		return "rejected", e
	}
	if e := p.validSource(u.Token.Source); e != nil {
		return "rejected", e
	}
	if u.Token.Way < 0 || u.Token.Way >= p.cfg.Ways || !p.validVPN(u.Token.VPN) || u.Token.Generation == 0 {
		return "rejected", fmt.Errorf("invalid monitor token")
	}
	if !u.Label.Valid() || (u.Kind != Increment && u.Kind != Age && u.Kind != Invalidate) || (u.Kind == Increment && (u.Delta == 0 || u.Shift != 0)) || (u.Kind != Increment && u.Delta != 0) || u.Shift > 63 {
		return "rejected", fmt.Errorf("invalid access update")
	}
	if u.Label.NativeLocal() && u.Kind == Increment && (u.Token.Allocation == 0 || u.Token.Mapping == 0) {
		return "rejected", fmt.Errorf("modeled counter requires native page lifetime")
	}
	if old, ok := p.monitorUpdates[u.Cause.ID]; ok {
		if old != u {
			return "rejected", fmt.Errorf("access update ID reused")
		}
		return "ignored_duplicate", nil
	}
	m := p.monitors[wayKey{u.Token.Source, u.Token.Way}]
	if m == nil || m.Token != u.Token {
		return "ignored_stale", nil
	}
	if m.Label != u.Label {
		return "rejected", fmt.Errorf("monitor evidence class mismatch")
	}
	if e := p.monitorOrder(u.Cause); e != nil {
		return "rejected", e
	}
	if len(p.monitorUpdates) >= p.cfg.MaxObservedMisses {
		return "rejected", fmt.Errorf("monitor update ledger exhausted")
	}
	return "applied", nil
}
func (p *Predictor) applyAccessUpdate(u AccessUpdate) (UpdateResult, error) {
	status, err := p.validateAccessUpdate(u)
	if err != nil {
		return UpdateResult{Status: "rejected"}, err
	}
	if status != "applied" {
		return UpdateResult{Status: status}, nil
	}
	m := p.monitors[wayKey{u.Token.Source, u.Token.Way}]
	w := &p.contexts[u.Token.Source][u.Token.Way]
	r := UpdateResult{Status: "applied"}
	switch u.Kind {
	case Increment:
		available := p.cfg.AccessMax - w.AccessCount
		applied := u.Delta
		if applied > available {
			applied = available
		}
		w.AccessCount += applied
		w.AccessKnown = true
		r.AppliedDelta = applied
		r.SaturationLost = u.Delta - applied
		m.Evidence = &MonitorEvidence{Label: u.Label, Token: u.Token, Cause: u.Cause}
	case Age:
		if w.AccessKnown {
			w.AccessCount >>= u.Shift
			m.Evidence = &MonitorEvidence{Label: u.Label, Token: u.Token, Cause: u.Cause}
		}
	case Invalidate:
		w.AccessKnown = false
		w.AccessCount = 0
		m.Evidence = nil
	}
	r.Known = w.AccessKnown
	r.Count = w.AccessCount
	if p.monitorUpdates == nil {
		p.monitorUpdates = map[string]AccessUpdate{}
	}
	p.monitorUpdates[u.Cause.ID] = u
	p.monitorWatermark = &u.Cause
	return r, nil
}

// ReleaseMonitor explicitly retires a monitor and its live estimate.
func (p *Predictor) ReleaseMonitor(t MonitorToken, c Cause, label EvidenceLabel) (UpdateResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := c.Validate(); err != nil {
		return UpdateResult{Status: "rejected"}, err
	}
	if err := p.validSource(t.Source); err != nil {
		return UpdateResult{Status: "rejected"}, err
	}
	m := p.monitors[wayKey{t.Source, t.Way}]
	if m == nil || m.Token != t {
		return UpdateResult{Status: "ignored_stale"}, nil
	}
	if label != m.Label {
		return UpdateResult{Status: "rejected"}, fmt.Errorf("monitor evidence class mismatch")
	}
	if err := p.monitorOrder(c); err != nil {
		return UpdateResult{Status: "rejected"}, err
	}
	w := &p.contexts[t.Source][t.Way]
	w.AccessKnown = false
	w.AccessCount = 0
	w.MonitoringVPN = nil
	delete(p.monitors, wayKey{t.Source, t.Way})
	p.monitorWatermark = &c
	return UpdateResult{Status: "applied"}, nil
}

// CheckAccessUpdates preflights a deterministic maintenance batch without changing
// MMAT or consuming ledger capacity. Callers still serialize causal operations.
func (p *Predictor) CheckAccessUpdates(updates []AccessUpdate) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := map[string]AccessUpdate{}
	last := p.monitorWatermark
	for _, u := range updates {
		status, err := p.validateAccessUpdate(u)
		if err != nil {
			return err
		}
		if status != "applied" {
			continue
		}
		if old, ok := fresh[u.Cause.ID]; ok {
			if old != u {
				return fmt.Errorf("batch update identity reused")
			}
			continue
		}
		if last != nil && (u.Cause.Sequence < last.Sequence || u.Cause.TimeS < last.TimeS) {
			return fmt.Errorf("batch monitor order decreases")
		}
		fresh[u.Cause.ID] = u
		c := u.Cause
		last = &c
	}
	if len(p.monitorUpdates)+len(fresh) > p.cfg.MaxObservedMisses {
		return fmt.Errorf("monitor batch ledger exhausted")
	}
	return nil
}

// CheckMaintenanceEpoch validates the existing trigger-maintenance lifecycle.
func (p *Predictor) CheckMaintenanceEpoch(epoch uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if epoch < p.epoch {
		return fmt.Errorf("maintenance epoch decreases")
	}
	return nil
}

// CheckMonitorCause preflights a reset/retirement against learning, triggering
// and live-monitor order without consuming a ledger entry or mutating MMAT.
func (p *Predictor) CheckMonitorCause(c Cause) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.monitorOrder(c)
}
