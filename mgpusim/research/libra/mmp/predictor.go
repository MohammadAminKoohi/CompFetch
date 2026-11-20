package mmp

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"math"
	"sort"
	"sync"
)

// TriggerKind preserves the scientific meaning of each logical trigger source.
type TriggerKind string

// ValidateTriggerEvidence keeps Tier-1 mapping absence separate from synthetic,
// stock migration and the still-unimplemented paper far fault. No engine call.
func ValidateTriggerEvidence(e Event, kind TriggerKind, proof *vm.VisibilityProof) error {
	if kind == Tier1Visibility {
		if proof == nil || e.PID > uint64(^uint32(0)) {
			return fmt.Errorf("missing visibility proof")
		}
		return proof.ValidateFault(vm.PID(e.PID), e.VPN, uint64(e.GPU), e.RequestID)
	}
	if (kind != Synthetic && kind != StockMigration) || proof != nil {
		return fmt.Errorf("unsupported trigger source %q: paper-equivalent genuine far faults unavailable", kind)
	}
	return nil
}

const (
	Synthetic       TriggerKind = "synthetic"
	StockMigration  TriggerKind = "stock_migration_trigger_proxy"
	GenuineFarFault TriggerKind = "genuine_far_fault_unavailable"
	Tier1Visibility TriggerKind = "tier1_demand_visibility_fault"
)

// FaultTrigger is independent of the MMU. UnavailableVPNs is an optional current
// resident/pending snapshot supplied by the caller, never inferred from predictions.
type FaultTrigger struct {
	Migration  *vm.MigrationSnapshot `json:"migration,omitempty"`
	Visibility *vm.VisibilityProof   `json:"visibility,omitempty"`
	Event
	Kind            TriggerKind `json:"trigger_source"`
	UnavailableVPNs []uint64    `json:"unavailable_vpns,omitempty"`
}

// Candidate is a proposal, never a completed/prefetched/migrated page.
// EstimatedAccesses=nil means the Phase 5 runtime estimate is unavailable.
type Candidate struct {
	VPN               uint64           `json:"vpn"`
	EstimatedAccesses *uint64          `json:"estimated_accesses"`
	EstimateEvidence  *MonitorEvidence `json:"estimate_evidence,omitempty"`
}

// StridePrediction retains exact probability operands as well as display value.
type StridePrediction struct {
	Stride      int64   `json:"stride"`
	Count       uint64  `json:"count"`
	Total       uint64  `json:"total"`
	Probability float64 `json:"probability"`
	Depth       uint64  `json:"depth"`
}

// Prediction keeps the initiating page separate from canonical ascending future
// candidates. A suppressed trigger has no initiating request or candidates.
type Prediction struct {
	Migration  *vm.MigrationSnapshot `json:"migration,omitempty"`
	Visibility *vm.VisibilityProof   `json:"visibility,omitempty"`
	Event
	Kind                                      TriggerKind        `json:"trigger_source"`
	Initiating                                *Candidate         `json:"initiating"`
	Candidates                                []Candidate        `json:"candidates"`
	Way                                       *int               `json:"way"`
	Strides                                   []StridePrediction `json:"stride_predictions"`
	Suppressed                                bool               `json:"suppressed"`
	TriggerEvicted                            bool               `json:"trigger_entry_evicted"`
	Invalid, Duplicates, ZeroStride, Filtered uint64
}
type missKey struct {
	Source
	Request string
}

// Predictor serializes state access for race safety. Callers must still provide
// causal input order: racing goroutines do not establish deterministic order.
type Predictor struct {
	mu               sync.Mutex
	cfg              Config
	contexts         map[Source][]Way
	tables           map[int]*triggeredTable
	seen             map[missKey]uint64
	last             *Event
	lastStage        int
	epoch            uint64
	monitors         map[wayKey]*monitorState
	monitorWatermark *Cause
	monitorSerial    uint64
	monitorUpdates   map[string]AccessUpdate
}

// New validates the immutable configuration and creates an empty predictor.
func New(cfg Config) (*Predictor, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Predictor{cfg: cfg, contexts: map[Source][]Way{}, tables: map[int]*triggeredTable{}, seen: map[missKey]uint64{}}, nil
}

func (p *Predictor) order(e Event, stage int) error {
	if err := p.validSource(e.Source); err != nil {
		return err
	}
	if e.Sequence == 0 || e.RequestID == "" || !p.validVPN(e.VPN) || math.IsNaN(e.TimeS) || math.IsInf(e.TimeS, 0) || e.TimeS < 0 {
		return fmt.Errorf("malformed event")
	}
	if p.last != nil {
		if e.Sequence < p.last.Sequence || e.TimeS < p.last.TimeS {
			return fmt.Errorf("event order decreases")
		}
		if e.Sequence == p.last.Sequence && (e != *p.last || stage < p.lastStage) {
			return fmt.Errorf("inconsistent or reversed same-event order")
		}
	}
	// Monitor calls do not replace the last learning/trigger identity. The
	// latest completed trigger may be retried after a later monitor update:
	// it is suppressed without regenerating output from newer evidence.
	retry := stage == 1 && p.last != nil && e == *p.last && p.lastStage == 1
	if !retry && p.monitorWatermark != nil && (e.Sequence < p.monitorWatermark.Sequence || e.TimeS < p.monitorWatermark.TimeS) {
		return fmt.Errorf("event precedes monitor evidence")
	}
	return nil
}
func (p *Predictor) commit(e Event, stage int) { p.last = &e; p.lastStage = stage }

// ObserveTLBMiss learns exactly once per source/request identity. It does not
// invoke prediction or fabricate runtime access estimates. Same-event triggers
// may follow learning; reverse same-event order is rejected.
func (p *Predictor) ObserveTLBMiss(e Event) (Learning, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.order(e, 0); err != nil {
		return Learning{}, err
	}
	k := missKey{Source: e.Source, Request: e.RequestID}
	if vpn, ok := p.seen[k]; ok {
		if vpn != e.VPN {
			return Learning{}, fmt.Errorf("request identity reused for a different VPN")
		}
		p.commit(e, 0)
		return Learning{Duplicate: true}, nil
	}
	if len(p.seen) >= p.cfg.MaxObservedMisses {
		return Learning{}, fmt.Errorf("observed request ledger exhausted; explicit workload reset required")
	}
	w, exists := p.contexts[e.Source]
	if !exists {
		if len(p.contexts) >= p.cfg.MaxContexts {
			return Learning{}, fmt.Errorf("MMAT context capacity exhausted")
		}
		w = p.emptyWays()
		p.contexts[e.Source] = w
	}
	r := p.learn(w, e.VPN)
	if r.Allocated {
		p.invalidateMonitor(e.Source, r.Way)
	}
	p.seen[k] = e.VPN
	p.commit(e, 0)
	return r, nil
}

// TriggerPrediction consults the GPU/PID/VPN Triggered Table, then reads MMAT.
// It never learns from the trigger or from the resulting candidate pages.
func (p *Predictor) TriggerPrediction(t FaultTrigger) (Prediction, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := Prediction{Event: t.Event, Kind: t.Kind, Candidates: []Candidate{}, Strides: []StridePrediction{}}
	if err := ValidateTriggerEvidence(t.Event, t.Kind, t.Visibility); err != nil {
		return r, err
	}
	if t.Migration != nil {
		if err := ValidateMigrationCause(t.Event, t.Kind, t.Migration); err != nil {
			return r, err
		}
		proof := t.Migration.Clone()
		r.Migration = &proof
	}
	if t.Visibility != nil {
		copy := *t.Visibility
		token := *copy.Token
		copy.Token = &token
		r.Visibility = &copy
	}
	if err := p.order(t.Event, 1); err != nil {
		return r, err
	}
	excluded := map[uint64]bool{}
	for _, v := range t.UnavailableVPNs {
		if !p.validVPN(v) {
			return r, fmt.Errorf("invalid unavailable VPN")
		}
		excluded[v] = true
	}
	// Ordered-event idempotence is independent of the periodically cleared
	// page table. Retrying the latest trigger must not generate a new request
	// or repopulate that table after maintenance. A subsequent fault needs a
	// new event identity and may legitimately trigger again after clearing.
	if p.last != nil && t.Event == *p.last && p.lastStage == 1 {
		r.Suppressed = true
		return r, nil
	}
	r.Suppressed, r.TriggerEvicted = p.triggered(t.GPU, pageKey{t.PID, t.VPN})
	p.commit(t.Event, 1)
	if r.Suppressed {
		return r, nil
	}
	var estimate *uint64
	w := p.contexts[t.Source]
	i := p.closest(w, t.VPN)
	if i >= 0 {
		r.Way = &i
		if w[i].AccessKnown {
			v := w[i].AccessCount
			estimate = &v
		}
	}
	var proof *MonitorEvidence
	if i >= 0 && estimate != nil {
		proof = p.monitorEvidence(t.Source, i)
	}
	r.Initiating = &Candidate{VPN: t.VPN, EstimatedAccesses: estimate, EstimateEvidence: proof}
	if i < 0 || w[i].Total == 0 {
		return r, nil
	}
	seen := map[uint64]bool{t.VPN: true}
	for _, s := range w[i].Strides {
		if !s.Valid {
			continue
		}
		depth := s.Count * 100 / (w[i].Total * p.cfg.DepthThresholdPercent)
		r.Strides = append(r.Strides, StridePrediction{Stride: s.Stride, Count: s.Count, Total: w[i].Total, Probability: float64(s.Count) / float64(w[i].Total), Depth: depth})
		if s.Stride == 0 {
			r.ZeroStride += depth
			continue
		}
		v := t.VPN
		for step := uint64(0); step < depth; step++ {
			next, ok := advance(v, s.Stride, p.cfg.MinVPN, p.cfg.MaxVPN)
			if !ok {
				r.Invalid += depth - step
				break
			}
			v = next
			if seen[v] {
				r.Duplicates++
				continue
			}
			seen[v] = true
			if excluded[v] {
				r.Filtered++
				continue
			}
			var access *uint64
			if estimate != nil {
				n := *estimate
				access = &n
			}
			r.Candidates = append(r.Candidates, Candidate{VPN: v, EstimatedAccesses: access, EstimateEvidence: p.copyEvidence(proof)})
		}
	}
	sort.Slice(r.Candidates, func(i, j int) bool { return r.Candidates[i].VPN < r.Candidates[j].VPN })
	return r, nil
}

func advance(v uint64, s int64, min, max uint64) (uint64, bool) {
	if s > 0 {
		d := uint64(s)
		if d > max || v > max-d {
			return 0, false
		}
		return v + d, true
	}
	d := uint64(-s)
	if v < d || v-d < min {
		return 0, false
	}
	return v - d, true
}

// ValidateMigrationCause accepts only an actual admitted stock demand epoch,
// independently of stationary visibility and the unavailable paper far fault.
func ValidateMigrationCause(e Event, k TriggerKind, s *vm.MigrationSnapshot) error {
	if s == nil {
		return nil
	}
	if k != StockMigration || s.Stage != "admitted" || uint64(s.Token.PID) != e.PID || s.Token.VAddr/4096 != e.VPN || s.Token.RequestID != e.RequestID || s.Token.DestinationGPU != uint64(e.GPU) {
		return fmt.Errorf("invalid native migration cause")
	}
	return s.ValidateEvidence(e.TimeS)
}
