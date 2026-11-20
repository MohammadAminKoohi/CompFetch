package mmp

import (
	"fmt"
	"math"
)

// Source is an authentic or explicitly synthetic GPU/CU/process identity.
// GPU 0 is CPU bookkeeping in Tier 1 and is not accepted.
type Source struct {
	GPU int    `json:"gpu_id"`
	CU  int    `json:"sm_id"`
	PID uint64 `json:"process_id"`
}

// Event identifies an ordered observed access or logical trigger. Sequence is
// the trace event ID (or explicit synthetic sequence), never an address-derived ID.
type Event struct {
	Source
	Sequence  uint64  `json:"event_id"`
	TimeS     float64 `json:"sim_time_s"`
	RequestID string  `json:"request_id"`
	VPN       uint64  `json:"vpn"`
}

// StrideSlot preserves validity independently of the signed stride value zero.
type StrideSlot struct {
	Valid  bool   `json:"valid"`
	Stride int64  `json:"stride"`
	Count  uint64 `json:"count"`
}

// Way is functional MMAT state. AccessCount is the runtime-provided estimate,
// NOT the number of TLB misses. Unknown estimates have AccessKnown=false.
// Live monitoring updates only these estimate fields through monitor.go.
type Way struct {
	Valid         bool         `json:"valid"`
	LastVPN       uint64       `json:"last_vpn"`
	AccessCount   uint64       `json:"access_count"`
	AccessKnown   bool         `json:"access_known"`
	Strides       []StrideSlot `json:"strides"`
	Total         uint64       `json:"stride_total"`
	MonitoringVPN *uint64      `json:"monitoring_vpn"`
}

// CUState is a deep-copy checkpoint for one GPU/CU/process context.
type CUState struct {
	Source
	Ways []Way `json:"ways"`
}

// Learning describes one admission, including explicitly unrepresentable strides.
type Learning struct {
	Way       int    `json:"way"`
	Allocated bool   `json:"allocated"`
	Replaced  bool   `json:"replaced"`
	Duplicate bool   `json:"duplicate"`
	Stride    int64  `json:"stride"`
	Tracked   bool   `json:"tracked"`
	Saturated bool   `json:"saturated"`
	Skipped   string `json:"skipped,omitempty"`
}

func (p *Predictor) validSource(s Source) error {
	if s.GPU < 1 || s.GPU > p.cfg.MaxGPUs || s.CU < 0 || s.CU >= p.cfg.CUsPerGPU || s.PID == 0 {
		return fmt.Errorf("invalid GPU/CU/process identity: %+v", s)
	}
	return nil
}
func (p *Predictor) validVPN(v uint64) bool { return v >= p.cfg.MinVPN && v <= p.cfg.MaxVPN }
func distance(a, b uint64) uint64 {
	if a >= b {
		return a - b
	}
	return b - a
}
func signedDifference(a, b uint64) (int64, bool) {
	d := distance(a, b)
	if d > math.MaxInt64 {
		return 0, false
	}
	if a < b {
		return -int64(d), true
	}
	return int64(d), true
}
func (p *Predictor) closest(ways []Way, vpn uint64) int {
	best := -1
	var nearest uint64
	for i, w := range ways {
		if !w.Valid {
			continue
		}
		d := distance(vpn, w.LastVPN)
		if d < p.cfg.WayDistance && (best < 0 || d < nearest || (d == nearest && preferred(p.cfg.WayTie, i, best))) {
			best, nearest = i, d
		}
	}
	return best
}

// MatchObservedWay matches an already observed address to existing learning;
// hits neither allocate ways nor change stride/last-VPN state.
func (p *Predictor) MatchObservedWay(s Source, vpn uint64) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.validSource(s) != nil || !p.validVPN(vpn) {
		return -1
	}
	return p.closest(p.contexts[s], vpn)
}
func (p *Predictor) emptyWays() []Way {
	w := make([]Way, p.cfg.Ways)
	for i := range w {
		w[i].Strides = make([]StrideSlot, p.cfg.Strides)
	}
	return w
}
func (p *Predictor) learn(ways []Way, vpn uint64) Learning {
	i := p.closest(ways, vpn)
	if i < 0 {
		for j, w := range ways {
			if !w.Valid && preferred(p.cfg.WayTie, j, i) {
				i = j
			}
		}
		replaced := false
		if i < 0 {
			for j, w := range ways {
				if i < 0 || w.AccessCount < ways[i].AccessCount || (w.AccessCount == ways[i].AccessCount && preferred(p.cfg.WayTie, j, i)) {
					i = j
				}
			}
			replaced = true
		}
		ways[i] = Way{Valid: true, LastVPN: vpn, Strides: make([]StrideSlot, p.cfg.Strides)}
		return Learning{Way: i, Allocated: true, Replaced: replaced}
	}
	w := &ways[i]
	s, ok := signedDifference(vpn, w.LastVPN)
	w.LastVPN = vpn
	r := Learning{Way: i, Stride: s}
	if !ok || s < p.cfg.MinStride || s > p.cfg.MaxStride {
		r.Skipped = "stride_out_of_range"
		return r
	}
	index := -1
	for j, v := range w.Strides {
		if v.Valid && v.Stride == s {
			index = j
			break
		}
	}
	if index >= 0 {
		if w.Strides[index].Count < p.cfg.StrideCounterMax {
			w.Strides[index].Count++
		} else {
			r.Saturated = true
		}
	} else {
		for j, v := range w.Strides {
			if !v.Valid && preferred(p.cfg.StrideTie, j, index) {
				index = j
			}
		}
		if index < 0 {
			for j, v := range w.Strides {
				if index < 0 || v.Count < w.Strides[index].Count || (v.Count == w.Strides[index].Count && preferred(p.cfg.StrideTie, j, index)) {
					index = j
				}
			}
		}
		w.Strides[index] = StrideSlot{Valid: true, Stride: s, Count: 1}
	}
	w.Total = 0
	for _, v := range w.Strides {
		if v.Valid {
			w.Total += v.Count
		}
	}
	r.Tracked = true
	return r
}

func cloneWays(ways []Way) []Way {
	out := append([]Way(nil), ways...)
	for i := range out {
		out[i].Strides = append([]StrideSlot(nil), ways[i].Strides...)
		if ways[i].MonitoringVPN != nil {
			v := *ways[i].MonitoringVPN
			out[i].MonitoringVPN = &v
		}
	}
	return out
}

// Snapshot returns a deep copy; callers cannot mutate live learning state.
func (p *Predictor) Snapshot(s Source) (CUState, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, ok := p.contexts[s]
	return CUState{Source: s, Ways: cloneWays(w)}, ok
}

// Restore initializes a validated checkpoint before the first ordered event.
// It is not an access estimator; supplied access counts must be labeled evidence.
func (p *Predictor) Restore(state CUState) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last != nil {
		return fmt.Errorf("restore requires an unstarted predictor")
	}
	if err := p.validSource(state.Source); err != nil {
		return err
	}
	if len(state.Ways) != p.cfg.Ways {
		return fmt.Errorf("wrong number of ways")
	}
	for _, w := range state.Ways {
		if len(w.Strides) != p.cfg.Strides || w.AccessCount > p.cfg.AccessMax || (!w.AccessKnown && w.AccessCount != 0) {
			return fmt.Errorf("invalid way fields")
		}
		if w.Valid && !p.validVPN(w.LastVPN) {
			return fmt.Errorf("invalid last VPN")
		}
		if w.MonitoringVPN != nil && !p.validVPN(*w.MonitoringVPN) {
			return fmt.Errorf("invalid monitor VPN")
		}
		seen := map[int64]bool{}
		var sum uint64
		for _, s := range w.Strides {
			if !s.Valid {
				if s.Count != 0 {
					return fmt.Errorf("invalid unused stride count")
				}
				continue
			}
			if !w.Valid || s.Stride < p.cfg.MinStride || s.Stride > p.cfg.MaxStride || s.Count > p.cfg.StrideCounterMax || seen[s.Stride] {
				return fmt.Errorf("invalid/duplicate stride")
			}
			seen[s.Stride] = true
			sum += s.Count
		}
		if sum != w.Total {
			return fmt.Errorf("stride total mismatch")
		}
	}
	if _, ok := p.contexts[state.Source]; !ok && len(p.contexts) >= p.cfg.MaxContexts {
		return fmt.Errorf("MMAT context capacity exhausted")
	}
	p.contexts[state.Source] = cloneWays(state.Ways)
	for k := range p.monitors {
		if k.Source == state.Source {
			delete(p.monitors, k)
		}
	}
	return nil
}
