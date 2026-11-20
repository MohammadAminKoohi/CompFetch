// Package diagnostic supplies bounded Phase 4 prediction diagnostics, not a
// prefetch simulator, cost model, or Phase 6 policy-comparison framework.
package diagnostic

import (
	"fmt"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

type lastAccess struct {
	VPN    uint64
	Stride int64
	Valid  bool
}

// Decision stores only candidates computed from the prefix at trigger time.
type Decision struct {
	Prediction        mmp.Prediction `json:"mmp"`
	ObservationPrefix int            `json:"observation_prefix"`
	NextPage          []uint64       `json:"next_page"`
	SingleStride      []uint64       `json:"single_stride"`
	NextInvalid       uint64         `json:"next_page_invalid"`
	SingleInvalid     uint64         `json:"single_stride_invalid"`
	SingleZero        uint64         `json:"single_stride_zero_skipped"`
}

// Study separates causal generation from subsequent future-window scoring.
// All models share MMP's trigger admissions and an equal maximum page budget.
type Study struct {
	cfg                       mmp.Config
	window, budget, maxEvents int
	last                      map[mmp.Source]lastAccess
	observations              []mmp.Event
	decisions                 []Decision
	triggerCount              uint64
}

// New fixes the scoring window before observations arrive. The candidate budget
// is floor(100/threshold), the maximum possible sum of dynamic stride depths.
func New(cfg mmp.Config, window, maxEvents int) (*Study, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if window < 1 || maxEvents < 1 {
		return nil, fmt.Errorf("positive future window and event bound required")
	}
	return &Study{cfg: cfg, window: window, budget: int(100 / cfg.DepthThresholdPercent), maxEvents: maxEvents, last: map[mmp.Source]lastAccess{}}, nil
}

// Observe receives only actual past/present learning events. It does not score.
func (s *Study) Observe(e mmp.Event) error {
	if len(s.observations) >= s.maxEvents {
		return fmt.Errorf("diagnostic observation bound exceeded")
	}
	last, ok := s.last[e.Source]
	next := lastAccess{VPN: e.VPN}
	if ok {
		var diff uint64
		if e.VPN >= last.VPN {
			diff = e.VPN - last.VPN
		} else {
			diff = last.VPN - e.VPN
		}
		if diff <= uint64(1<<63-1) {
			next.Stride = int64(diff)
			if e.VPN < last.VPN {
				next.Stride = -next.Stride
			}
			next.Valid = next.Stride >= s.cfg.MinStride && next.Stride <= s.cfg.MaxStride
		}
	}
	s.last[e.Source] = next
	s.observations = append(s.observations, e)
	return nil
}

// Trigger compares candidates using the exact same accepted triggering instance.
// It cannot access future observations; scoring happens only in Finish.
func (s *Study) Trigger(p mmp.Prediction) error {
	if len(s.decisions) >= s.maxEvents {
		return fmt.Errorf("diagnostic decision bound exceeded")
	}
	s.triggerCount++
	d := Decision{Prediction: p, ObservationPrefix: len(s.observations), NextPage: []uint64{}, SingleStride: []uint64{}}
	if !p.Suppressed {
		d.NextPage, d.NextInvalid, _ = s.expand(p.VPN, 1)
		if last, ok := s.last[p.Source]; ok && last.Valid {
			d.SingleStride, d.SingleInvalid, d.SingleZero = s.expand(p.VPN, last.Stride)
		}
	}
	s.decisions = append(s.decisions, d)
	return nil
}
func (s *Study) expand(v uint64, stride int64) ([]uint64, uint64, uint64) {
	out := []uint64{}
	if stride == 0 {
		return out, 0, uint64(s.budget)
	}
	for i := 0; i < s.budget; i++ {
		if stride > 0 {
			d := uint64(stride)
			if d > s.cfg.MaxVPN || v > s.cfg.MaxVPN-d {
				return out, uint64(s.budget - i), 0
			}
			v += d
		} else {
			d := uint64(-stride)
			if v < d || v-d < s.cfg.MinVPN {
				sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
				return out, uint64(s.budget - i), 0
			}
			v -= d
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, 0, 0
}

// Metrics counts future candidate instances, excluding initiating pages. Hit
// fraction scores only triggers with a full window of subsequent same-source
// observations. Tail candidates are censored explicitly, never guessed unused.
type Metrics struct {
	ObservedLearningEvents  int            `json:"observed_learning_events"`
	Triggers                uint64         `json:"triggers"`
	Requests                uint64         `json:"prediction_requests"`
	Suppressed              uint64         `json:"suppressed"`
	CandidateInstances      uint64         `json:"candidate_instances"`
	UniqueSourcePages       int            `json:"unique_source_pages"`
	InvalidPredictions      uint64         `json:"invalid_predictions"`
	DuplicatePredictions    uint64         `json:"duplicate_predictions"`
	ZeroStrideSkipped       uint64         `json:"zero_stride_steps_skipped"`
	DepthDistribution       map[int]uint64 `json:"candidate_depth_distribution"`
	ScoredCandidates        uint64         `json:"scored_candidates"`
	CorrectFutureCandidates uint64         `json:"correct_future_candidates"`
	CensoredCandidates      uint64         `json:"censored_tail_candidates"`
	HitFraction             *float64       `json:"full_window_prediction_hit_fraction"`
}

// Result contains descriptive diagnostics, not prefetch accuracy/coverage.
type Result struct {
	Window       int                `json:"future_same_source_observation_window"`
	Budget       int                `json:"maximum_future_candidates_per_trigger"`
	Models       map[string]Metrics `json:"models"`
	Observations []mmp.Event        `json:"observations"`
	Decisions    []Decision         `json:"decisions"`
}

// Finish scores already fixed decisions. Future events are used only here;
// this method never calls a predictor or changes previously generated output.
func (s *Study) Finish() Result {
	out := Result{Window: s.window, Budget: s.budget, Models: map[string]Metrics{}, Observations: s.observations, Decisions: s.decisions}
	for _, name := range []string{"next_page", "single_stride", "libra_mmp"} {
		m := Metrics{ObservedLearningEvents: len(s.observations), Triggers: s.triggerCount, DepthDistribution: map[int]uint64{}}
		type sourcePage struct {
			mmp.Source
			VPN uint64
		}
		unique := map[sourcePage]bool{}
		for _, d := range s.decisions {
			p := d.Prediction
			if p.Suppressed {
				m.Suppressed++
				continue
			}
			m.Requests++
			var candidates []uint64
			switch name {
			case "next_page":
				candidates = d.NextPage
				m.InvalidPredictions += d.NextInvalid
			case "single_stride":
				candidates = d.SingleStride
				m.InvalidPredictions += d.SingleInvalid
				m.ZeroStrideSkipped += d.SingleZero
			case "libra_mmp":
				for _, c := range p.Candidates {
					candidates = append(candidates, c.VPN)
				}
				m.InvalidPredictions += p.Invalid
				m.DuplicatePredictions += p.Duplicates
				m.ZeroStrideSkipped += p.ZeroStride
			}
			m.CandidateInstances += uint64(len(candidates))
			m.DepthDistribution[len(candidates)]++
			for _, v := range candidates {
				unique[sourcePage{p.Source, v}] = true
			}
			future := map[uint64]bool{}
			n := 0
			for _, e := range s.observations[d.ObservationPrefix:] {
				if e.Source != p.Source {
					continue
				}
				future[e.VPN] = true
				n++
				if n == s.window {
					break
				}
			}
			if n < s.window {
				m.CensoredCandidates += uint64(len(candidates))
				continue
			}
			m.ScoredCandidates += uint64(len(candidates))
			for _, v := range candidates {
				if future[v] {
					m.CorrectFutureCandidates++
				}
			}
		}
		m.UniqueSourcePages = len(unique)
		if m.ScoredCandidates > 0 {
			v := float64(m.CorrectFutureCandidates) / float64(m.ScoredCandidates)
			m.HitFraction = &v
		}
		out.Models[name] = m
	}
	return out
}
