package replay

import (
	"fmt"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/diagnostic"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

// Scenario is a labeled synthetic fixture plus explicit common policy assumptions.
type Scenario struct {
	Name    string
	Fixture Fixture
	Model   ModelConfig
	Costs   ppc.Costs
}

func ptr[T any](x T) *T                   { return &x }
func Cause(id string, n uint64) mmp.Cause { return mmp.Cause{ID: id, Sequence: n} }

// SyntheticScenarios retains the established fixed-seed Phase4 patterns and adds
// a shared-page ping-pong case. No event is presented as measured GPU activity.
func SyntheticScenarios() []Scenario {
	patterns := diagnostic.Patterns()
	ping := diagnostic.Pattern{Name: "I-shared-page-ping-pong"}
	for i := 0; i < 64; i++ {
		ping.Events = append(ping.Events, mmp.Event{Source: mmp.Source{GPU: 1 + (i/8)%2, CU: 0, PID: 1}, Sequence: uint64(i + 1), RequestID: fmt.Sprintf("ping:%d", i), VPN: 100})
	}
	patterns = append(patterns, ping)
	out := []Scenario{}
	for _, p := range patterns {
		f := Fixture{Version: 1, Origin: "synthetic_fixture", Seed: p.Seed}
		model := ModelConfig{Origin: "synthetic_fixture", Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4, Capacity: []Space{{1, 10000, true}, {2, 10000, true}}}
		pages := map[ppc.PageKey]bool{}
		monitor := map[mmp.Source]uint64{}
		for i, old := range p.Events {
			ev := old
			ev.Sequence = uint64(i + 2)
			c := Cause(fmt.Sprintf("fixture:%s:%d:reference", p.Name, i), ev.Sequence)
			f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "before", Kind: "reference", Cause: c, Event: ptr(ev), Write: i%7 == 0})
			c.ID = fmt.Sprintf("fixture:%s:%d:learn", p.Name, i)
			f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "after_learning", Kind: "learn", Cause: c, Event: ptr(ev)})
			if _, ok := monitor[ev.Source]; !ok {
				monitor[ev.Source] = ev.VPN
			}
			c.ID = fmt.Sprintf("fixture:%s:%d:counter", p.Name, i)
			o := estimator.Observation{Page: estimator.Page{PID: ev.PID, GPU: ev.GPU, VPN: monitor[ev.Source]}, Origin: ev.Source, Cause: c, Delta: 4, Owner: ptr(1), Label: mmp.SyntheticThreshold}
			f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "after_learning", Kind: "observe", Cause: c, Observation: &o})
			c.ID = fmt.Sprintf("fixture:%s:%d:trigger", p.Name, i)
			f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "after", Kind: "trigger", Cause: c, Trigger: &mmp.FaultTrigger{Event: ev, Kind: mmp.Synthetic}})
			pages[ppc.PageKey{PID: ev.PID, VPN: ev.VPN}] = true
		}
		keys := []ppc.PageKey{}
		for k := range pages {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].VPN < keys[j].VPN })
		for _, k := range keys {
			model.Initial = append(model.Initial, Placement{k, 1})
		}
		out = append(out, Scenario{p.Name, f, model, *ppc.Tier1DiagnosticCosts()})
	}
	return out
}

// CoordinationScenario exercises actual live estimates, MMP candidates, PPC and
// explicit zero-service outcomes before a subsequent fixed GPU2 demand phase.
func CoordinationScenario() Scenario {
	f := Fixture{Version: 1, Origin: "synthetic_fixture"}
	s1 := mmp.Source{GPU: 1, CU: 0, PID: 17}
	s2 := s1
	s2.GPU = 2
	add := func(o Operation) { o.Origin = f.Origin; f.Operations = append(f.Operations, o) }
	step := func(s mmp.Source, n, v uint64, count uint64, monitor uint64, triggerVPN uint64) {
		e := mmp.Event{Source: s, Sequence: n, RequestID: fmt.Sprintf("coord:%d", n), VPN: v}
		c := Cause(fmt.Sprintf("coord:%d:reference", n), n)
		add(Operation{Stage: "before", Kind: "reference", Cause: c, Event: ptr(e)})
		c.ID = fmt.Sprintf("coord:%d:learn", n)
		add(Operation{Stage: "after_learning", Kind: "learn", Cause: c, Event: ptr(e)})
		if count > 0 {
			c.ID = fmt.Sprintf("coord:%d:counter", n)
			o := estimator.Observation{Page: estimator.Page{PID: 17, GPU: s.GPU, VPN: monitor}, Origin: s, Cause: c, Delta: count, Owner: ptr(s.GPU), Label: mmp.SyntheticThreshold}
			add(Operation{Stage: "after_learning", Kind: "observe", Cause: c, Observation: &o})
		}
		c.ID = fmt.Sprintf("coord:%d:trigger", n)
		e.VPN = triggerVPN
		if triggerVPN != v {
			e.Sequence++
			e.RequestID = fmt.Sprintf("coord:independent-trigger:%d", e.Sequence)
			c.Sequence = e.Sequence
			c.ID = fmt.Sprintf("coord:%d:trigger", e.Sequence)
		}
		add(Operation{Stage: "after", Kind: "trigger", Cause: c, Trigger: &mmp.FaultTrigger{Event: e, Kind: mmp.Synthetic}})
	}
	step(s1, 2, 100, 4, 100, 100)
	step(s1, 3, 101, 0, 100, 101)
	step(s2, 4, 200, 28, 200, 200)
	step(s2, 5, 201, 0, 200, 101)
	for i := 0; i < 32; i++ {
		n := uint64(i + 7)
		ev := mmp.Event{Source: s2, Sequence: n, RequestID: fmt.Sprintf("coord:demand:%d", i), VPN: 101}
		add(Operation{Stage: "before", Kind: "reference", Cause: Cause(fmt.Sprintf("coord:demand:%d", i), n), Event: &ev, Write: i%9 == 0})
	}
	model := ModelConfig{Origin: f.Origin, Initial: []Placement{{ppc.PageKey{PID: 17, VPN: 100}, 1}, {ppc.PageKey{PID: 17, VPN: 101}, 1}, {ppc.PageKey{PID: 17, VPN: 200}, 2}, {ppc.PageKey{PID: 17, VPN: 201}, 2}}, Capacity: []Space{{1, 1000, true}, {2, 1000, true}}, Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4}
	return Scenario{"K-connected-coordination", f, model, *ppc.Tier1DiagnosticCosts()}
}

// AdversarialScenario begins with an explicitly supplied stale +16 checkpoint,
// then observes +1 accesses. Next-page can outperform MMP during adaptation.
func AdversarialScenario() Scenario {
	sc := SyntheticScenarios()[0]
	sc.Name = "J-stale-stride-adversarial"
	sc.Fixture.Operations = sc.Fixture.Operations[:48*4]
	sc.Model.Initial = sc.Model.Initial[:48]
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	ways := make([]mmp.Way, 4)
	for i := range ways {
		ways[i].Strides = make([]mmp.StrideSlot, 4)
	}
	ways[0] = mmp.Way{Valid: true, LastVPN: 99, Total: 63, Strides: []mmp.StrideSlot{{Valid: true, Stride: 16, Count: 63}, {}, {}, {}}}
	sc.Fixture.Checkpoints = []mmp.CUState{{Source: s, Ways: ways}}
	return sc
}
