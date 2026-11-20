package estimator

import (
	"fmt"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"math"
	"sort"
)

// A native register counts GPU-page lookup units, not subscriber notifications.
// The existing estimator owns these registers; MMAT still owns every estimate.
type gpuKey struct {
	Page
	mmp.PageLifetime
}
type gpuRegister struct {
	Key                         gpuKey
	Generation, Total, Reported uint64
	Last                        mmp.Cause
	Ends                        []mmp.Cause
	Subs                        map[mmp.MonitorToken]uint64 // first eligible native position at registration
}
type GPUStats struct{ Counted, Reports, DroppedUnits, Unregistered uint64 }
type GPURegisterState struct {
	Page                        Page
	Lifetime                    mmp.PageLifetime
	Generation, Total, Reported uint64
	Last                        mmp.Cause
	Ends                        []mmp.Cause
	Subscribers                 []GPUSubscriber
}
type GPUSubscriber struct {
	Token mmp.MonitorToken
	Since uint64
}
type GPUState struct {
	Stats     GPUStats
	Serial    uint64
	Registers []GPURegisterState
}
type GPUReport struct {
	Page                   Page
	Lifetime               mmp.PageLifetime
	Generation, Begin, End uint64
	InputThrough           mmp.Cause
	Delivery               mmp.Cause
}

func keyGPU(t mmp.MonitorToken) gpuKey {
	return gpuKey{Page{PID: t.PID, GPU: t.GPU, VPN: t.VPN}, mmp.PageLifetime{Allocation: t.Allocation, Mapping: t.Mapping}}
}
func (e *Estimator) gpuBind(t mmp.MonitorToken) {
	if e.gpuRegisters == nil {
		e.gpuRegisters = map[gpuKey]*gpuRegister{}
	}
	k := keyGPU(t)
	r := e.gpuRegisters[k]
	if r == nil {
		e.gpuSerial++
		r = &gpuRegister{Key: k, Generation: e.gpuSerial, Subs: map[mmp.MonitorToken]uint64{}}
		e.gpuRegisters[k] = r
	}
	if _, ok := r.Subs[t]; !ok {
		r.Subs[t] = r.Total
	}
}
func (e *Estimator) gpuUnbind(t mmp.MonitorToken) {
	r := e.gpuRegisters[keyGPU(t)]
	if r == nil {
		return
	}
	delete(r.Subs, t)
	if len(r.Subs) == 0 {
		e.gpuStats.DroppedUnits += r.Total - r.Reported
		delete(e.gpuRegisters, r.Key)
	}
}

// Called under the estimator lock after the same native scope validation as
// Tier1. Origin remains the actual CU; only the hardware register has GPU scope.
func (e *Estimator) observeGPU(o Observation) (Result, error) {
	if o.LogicalID == "" || o.Delta != 1 {
		return Result{}, fmt.Errorf("GPU counter requires one native logical lookup")
	}
	if err := e.order(o.Cause); err != nil {
		return Result{}, err
	}
	id := fmt.Sprintf("gpu-lookup:%d:%s", o.Page.PID, o.LogicalID)
	fp := fingerprint(struct {
		Page   Page
		Origin mmp.Source
	}{o.Page, o.Origin})
	if old, ok := e.seen[id]; ok {
		if old.Fingerprint != fp {
			return Result{}, fmt.Errorf("native root reused by another source/page")
		}
		e.stats.Duplicate++
		return Result{Status: "ignored_duplicate"}, nil
	}
	if len(e.seen) >= e.cfg.MaxEvents {
		return Result{}, fmt.Errorf("GPU counter root ledger exhausted")
	}
	// Backpressure rejects admission without consuming the native logical root.
	// A real retained lookup may be delivered after the existing queue is drained.
	r := e.gpuRegisters[gpuKey{o.Page, *o.Lifetime}]
	if o.Owner != nil && *o.Owner == o.Page.GPU && r != nil {
		if r.Total-r.Reported >= e.cfg.MaxPending {
			return Result{}, fmt.Errorf("native GPU report backpressure bound")
		}
		if r.Total == math.MaxUint64 || e.gpuStats.Counted == math.MaxUint64 || e.stats.InputUnits == math.MaxUint64 {
			return Result{}, fmt.Errorf("native GPU input accounting exhausted")
		}
		if uint64(len(r.Subs)) > math.MaxUint64-e.stats.RoutedUnits {
			return Result{}, fmt.Errorf("native GPU fanout accounting exhausted")
		}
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
	if r == nil {
		e.stats.Unmonitored++
		e.gpuStats.Unregistered++
		return Result{Status: "ignored_unregistered_gpu_page"}, nil
	}
	r.Total++
	r.Last = o.Cause
	e.gpuStats.Counted++
	e.stats.InputUnits++
	if (r.Total-r.Reported)%e.cfg.Threshold == 0 {
		r.Ends = append(r.Ends, o.Cause)
	}
	var fanout uint64
	for t := range r.Subs {
		if e.p.MonitorValid(t) {
			e.bindings[t].Pending++
			fanout++
		}
	}
	e.stats.RoutedUnits += fanout
	e.stats.Admitted++
	return Result{Status: "admitted", Routed: fanout}, nil
}

func (e *Estimator) drainGPU(c mmp.Cause) ([]Result, error) {
	if err := e.order(c); err != nil {
		return nil, err
	}
	// Replacement cannot receive a retained report. Remove stale subscriptions
	// before taking a stable register list; no accepted input is re-created.
	for _, t := range e.tokens() {
		if !e.p.MonitorValid(t) {
			e.drop(t)
		}
	}
	regs := make([]*gpuRegister, 0, len(e.gpuRegisters))
	for _, r := range e.gpuRegisters {
		regs = append(regs, r)
	}
	sort.Slice(regs, func(i, j int) bool { return regs[i].Generation < regs[j].Generation })
	out := []Result{}
	for _, r := range regs {
		for r.Total-r.Reported >= e.cfg.Threshold {
			begin, end := r.Reported, r.Reported+e.cfg.Threshold
			if len(r.Ends) == 0 {
				return nil, fmt.Errorf("native threshold lacks input boundary")
			}
			report := GPUReport{r.Key.Page, r.Key.PageLifetime, r.Generation, begin, end, r.Ends[0], c}
			tokens := make([]mmp.MonitorToken, 0, len(r.Subs))
			for t := range r.Subs {
				tokens = append(tokens, t)
			}
			sort.Slice(tokens, func(i, j int) bool { return tokens[i].Generation < tokens[j].Generation })
			delivered := false
			for _, t := range tokens {
				b := e.bindings[t]
				if r.Subs[t] > begin {
					// This report includes inputs older than the subscription. Do not
					// backfill them or change MMAT's threshold-sized increment rule.
					if r.Subs[t] < end {
						n := end - r.Subs[t]
						if n > b.Pending {
							return nil, fmt.Errorf("native partial window mismatch")
						}
						e.stats.DroppedUnits += n
						b.Pending -= n
					}
					continue
				}
				if b.Pending < e.cfg.Threshold {
					return nil, fmt.Errorf("native report/subscriber accounting mismatch")
				}
				stamp := c
				stamp.ID = fmt.Sprintf("%s:gpu:%d:window:%d:subscriber:%d", c.ID, r.Generation, end, t.Generation)
				u, err := e.p.ApplyAccessUpdate(mmp.AccessUpdate{Token: t, Cause: stamp, Kind: mmp.Increment, Delta: e.cfg.Threshold, Label: e.cfg.Label})
				if err != nil {
					return nil, err
				}
				if u.Status != "applied" {
					return nil, fmt.Errorf("native report lost subscriber: %s", u.Status)
				}
				b.Pending -= e.cfg.Threshold
				e.stats.SampleInputs++
				e.stats.Samples++
				e.stats.SampledUnits += e.cfg.Threshold
				e.stats.AppliedDelta += u.AppliedDelta
				e.stats.SaturationLost += u.SaturationLost
				token := t
				receipt := report
				delivered = true
				out = append(out, Result{Status: "applied", Update: &u, Token: &token, GPUReport: &receipt})
			}
			if !delivered {
				receipt := report
				out = append(out, Result{Status: "reported_without_eligible_subscriber", GPUReport: &receipt})
			}
			r.Reported = end
			r.Ends = r.Ends[1:]
			e.gpuStats.Reports++
		}
	}
	e.last = &c
	return out, nil
}

// NativeGPUState is deterministic and includes residual/register/subscriber
// generations for full live/offline equivalence, not just summary counts.
func (e *Estimator) NativeGPUState() *GPUState {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cfg.Label != mmp.NativeGPUPageLookups {
		return nil
	}
	s := &GPUState{Stats: e.gpuStats, Serial: e.gpuSerial, Registers: []GPURegisterState{}}
	for _, r := range e.gpuRegisters {
		x := GPURegisterState{r.Key.Page, r.Key.PageLifetime, r.Generation, r.Total, r.Reported, r.Last, append([]mmp.Cause(nil), r.Ends...), []GPUSubscriber{}}
		for t, n := range r.Subs {
			x.Subscribers = append(x.Subscribers, GPUSubscriber{t, n})
		}
		sort.Slice(x.Subscribers, func(i, j int) bool { return x.Subscribers[i].Token.Generation < x.Subscribers[j].Token.Generation })
		s.Registers = append(s.Registers, x)
	}
	sort.Slice(s.Registers, func(i, j int) bool { return s.Registers[i].Generation < s.Registers[j].Generation })
	return s
}

func (e *Estimator) DeferredGPUReports() bool {
	return e.cfg.Label == mmp.NativeGPUPageLookups && e.cfg.DeferGPUReports
}
