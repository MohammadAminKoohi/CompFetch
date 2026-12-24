package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

var source = mmp.Source{GPU: 1, CU: 0, PID: 17}

func stamp(id string, n uint64) mmp.Cause { return mmp.Cause{ID: id, Sequence: n} }
func pointer[T any](v T) *T               { return &v }
func ev(s mmp.Source, n, vpn uint64) mmp.Event {
	return mmp.Event{Source: s, Sequence: n, RequestID: fmt.Sprintf("request:%d:%d:%d", s.GPU, s.PID, n), VPN: vpn}
}
func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fresh(t *testing.T, cfg Config) (*Connection, *[]Audit) {
	t.Helper()
	p, e := mmp.New(mmp.DefaultConfig())
	check(t, e)
	ec := estimator.DefaultConfig()
	if cfg.DemandProxy {
		ec.Label = mmp.Tier1DemandProxy
	}
	pc := ppc.DefaultConfig()
	pc.Costs = ppc.Tier1DiagnosticCosts()
	events := []Audit{}
	c, e := New(p, cfg, ec, pc, func(a Audit) error {
		if len(events) >= 200000 {
			return fmt.Errorf("controlled audit bound exceeded")
		}
		events = append(events, a)
		return nil
	})
	check(t, e)
	for _, g := range []int{1, 2} {
		check(t, c.Capacity(ppc.Capacity{GPU: g, FreePages: pointer(uint64(20)), CanMap: pointer(true), Cause: stamp(fmt.Sprintf("capacity:%d", g), 1), Evidence: "synthetic_capacity"}))
	}
	return c, &events
}
func owner(t *testing.T, c *Connection, pid, vpn uint64, g int, n uint64) {
	t.Helper()
	check(t, c.Owner(ppc.Ownership{Page: ppc.PageKey{PID: pid, VPN: vpn}, Owner: pointer(g), Cause: stamp(fmt.Sprintf("owner:%d:%d:%d", pid, vpn, n), n), Evidence: "synthetic_owner_fixture"}))
}
func learn(t *testing.T, c *Connection, s mmp.Source, n, vpn uint64) {
	t.Helper()
	_, e := c.Learn(ev(s, n, vpn))
	check(t, e)
}
func observe(t *testing.T, c *Connection, s mmp.Source, n, vpn, delta uint64) {
	t.Helper()
	_, e := c.Observe(estimator.Observation{Page: estimator.Page{PID: s.PID, GPU: s.GPU, VPN: vpn}, Origin: s, Cause: stamp(fmt.Sprintf("counter:%d:%d:%d", s.GPU, vpn, n), n), Delta: delta, Owner: pointer(s.GPU), Label: mmp.SyntheticThreshold})
	check(t, e)
}
func trigger(t *testing.T, c *Connection, s mmp.Source, n, vpn uint64) Handoff {
	t.Helper()
	h, e := c.Trigger(mmp.FaultTrigger{Event: ev(s, n, vpn), Kind: mmp.Synthetic}, "")
	check(t, e)
	return h
}
func page(t *testing.T, c *Connection, pid, vpn uint64) ppc.PageState {
	t.Helper()
	s, ok := c.PPC.Snapshot(ppc.PageKey{PID: pid, VPN: vpn})
	if !ok {
		t.Fatal("missing PPC page")
	}
	return s
}
func save(t *testing.T, c *Connection, a *[]Audit, extra interface{}) {
	t.Helper()
	if dir := os.Getenv("LIBRA_P5_OUT"); dir != "" {
		if !filepath.IsAbs(dir) {
			t.Fatal("LIBRA_P5_OUT must be absolute")
		}
		check(t, os.MkdirAll(dir, 0755))
		b, e := json.MarshalIndent(struct {
			Events    []Audit
			Estimator estimator.Stats
			PPC       ppc.Stats
			Extra     interface{}
		}{*a, c.Estimator.Snapshot(), c.PPC.SnapshotStats(), extra}, "", "  ")
		check(t, e)
		check(t, os.WriteFile(filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "_")+".json"), append(b, '\n'), 0644))
	}
}
func conserved(t *testing.T, c *Connection) {
	t.Helper()
	e := c.Estimator.Snapshot()
	if e.Observations != e.Admitted+e.UnknownOwner+e.Remote+e.Unmonitored+e.Duplicate+e.Rejected || e.RoutedUnits != e.PendingUnits+e.SampledUnits+e.DroppedUnits+e.OverflowUnits || e.SampledUnits != e.AppliedDelta+e.SaturationLost || e.SampleInputs != e.Samples+e.EarlySamples+e.StaleSamples+e.DuplicateSamples+e.SampleRejected {
		t.Fatal("count conservation", e)
	}
	p := c.PPC.SnapshotStats()
	if p.Proposals != p.Confirmed+p.Failed+p.TimedOut+p.Cancelled+p.Pending || p.Evaluations != p.Proposals+p.NoOps+p.Defers+p.Rejects {
		t.Fatal("proposal conservation", p)
	}
}

func TestConnection01Figure8Bridge(t *testing.T) {
	c, a := fresh(t, DefaultConfig())
	state := mmp.CUState{Source: source, Ways: make([]mmp.Way, 4)}
	for i := range state.Ways {
		state.Ways[i].Strides = make([]mmp.StrideSlot, 4)
	}
	w := &state.Ways[0]
	w.Valid = true
	w.LastVPN = 0xa0
	w.AccessCount = 28
	w.AccessKnown = true
	w.Total = 92
	for i, s := range []int64{2, 1, -2, -4} {
		w.Strides[i] = mmp.StrideSlot{Valid: true, Stride: s, Count: []uint64{48, 32, 5, 7}[i]}
	}
	check(t, c.MMP.Restore(state))
	for _, vpn := range []uint64{0xa2, 0xa3, 0xa4, 0xa6} {
		owner(t, c, 17, vpn, 1, 1)
	}
	h, e := c.Trigger(mmp.FaultTrigger{Event: ev(source, 2, 0xa2), Kind: mmp.Synthetic}, "synthetic_checkpoint")
	check(t, e)
	got := []uint64{}
	for _, v := range h.Prediction.Candidates {
		got = append(got, v.VPN)
		if v.EstimatedAccesses == nil || *v.EstimatedAccesses != 28 {
			t.Fatal(v)
		}
	}
	if !reflect.DeepEqual(got, []uint64{0xa3, 0xa4, 0xa6}) || len(h.Batch.Entries) != 4 || h.Prediction.Initiating.VPN != 0xa2 {
		t.Fatal(h)
	}
	for _, d := range h.Batch.Entries {
		s := page(t, c, 17, d.Request.Page.VPN)
		if *s.Demands[1].Value != 28 || s.Demands[1].Evidence != "synthetic_checkpoint" || d.Request.Event.RequestID != h.Prediction.RequestID || d.Request.Event.Source != source || d.Action != ppc.NoOp || *s.Owner != 1 {
			t.Fatal(d, s)
		}
	}
	conserved(t, c)
	save(t, c, a, h)
}
func live(t *testing.T, delta uint64) (*Connection, *[]Audit, Handoff) {
	t.Helper()
	c, a := fresh(t, DefaultConfig())
	owner(t, c, 17, 100, 1, 1)
	owner(t, c, 17, 101, 1, 1)
	learn(t, c, source, 2, 100)
	learn(t, c, source, 3, 101)
	observe(t, c, source, 4, 100, delta)
	return c, a, trigger(t, c, source, 5, 101)
}
func TestConnection02LiveMonitorPath(t *testing.T) {
	c, a, h := live(t, 28)
	for _, v := range append([]mmp.Candidate{*h.Prediction.Initiating}, h.Prediction.Candidates...) {
		if v.EstimatedAccesses == nil || *v.EstimatedAccesses != 28 || v.EstimateEvidence == nil || v.EstimateEvidence.Token.VPN != 100 || v.EstimateEvidence.Token.PID != 17 || v.EstimateEvidence.Cause.Sequence != 4 {
			t.Fatal(v)
		}
		s := page(t, c, 17, v.VPN)
		if *s.Demands[1].Value != 28 || s.Demands[1].Monitor == nil || s.Demands[1].Cause.Sequence != 5 {
			t.Fatal(s)
		}
	}
	state, _ := c.MMP.Snapshot(source)
	if !state.Ways[0].AccessKnown || state.Ways[0].AccessCount != 28 || *state.Ways[0].MonitoringVPN != 100 || state.Ways[0].LastVPN != 101 {
		t.Fatal(state)
	}
	if c.Estimator.Snapshot().Samples != 7 {
		t.Fatal("threshold not consumed exactly")
	}
	conserved(t, c)
	save(t, c, a, h)
}
func TestConnection03ActualTraceUnknown(t *testing.T) {
	root, e := filepath.Abs("../../../..")
	check(t, e)
	for _, name := range []string{"fir-1-on", "transpose-on", "bfs-on"} {
		t.Run(name, func(t *testing.T) {
			c, a := fresh(t, DefaultConfig())
			cfg := traceadapter.DefaultConfig()
			cfg.TriggerMode = traceadapter.SyntheticFirstMiss
			dir := filepath.Join(root, "results/libra/p03/validated-metadata", name)
			var handoffs []Handoff
			s, e := c.TraceFile(filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "run.json"), "benchmark", cfg, func(h Handoff) error { handoffs = append(handoffs, h); return nil })
			check(t, e)
			want := map[string]uint64{"fir-1-on": 11, "transpose-on": 52, "bfs-on": 29}[name]
			if s.Learned != want || s.StockTriggerEvents != 0 {
				t.Fatal(s)
			}
			for _, h := range handoffs {
				for _, v := range append([]mmp.Candidate{*h.Prediction.Initiating}, h.Prediction.Candidates...) {
					if v.EstimatedAccesses != nil {
						t.Fatal("absent hardware count fabricated")
					}
				}
				for _, d := range h.Batch.Entries {
					validDefer := d.Action == ppc.Defer && (d.Reason == "unknown_owner" || d.Reason == "pending_action")
					validMap := d.Action == ppc.MapRemotePTEOnly && d.Reason == "owner_has_highest_demand"
					validNoOp := d.Action == ppc.NoOp && d.Reason == "already_local:owner_has_highest_demand"
					if d.UsedRequesterEstimate != nil || (!validDefer && !validMap && !validNoOp) {
						t.Fatal(d)
					}
				}
			}
			if c.PPC.SnapshotStats().MigrationProposals != 0 || c.Estimator.Snapshot().Samples != 0 {
				t.Fatal("unknown path issued a migration or fabricated samples")
			}
			conserved(t, c)
			save(t, c, a, struct {
				Summary  traceadapter.Summary
				Handoffs []Handoff
			}{s, handoffs})
		})
	}
}
func cross(t *testing.T, secondCount uint64) (*Connection, *[]Audit, Handoff) {
	t.Helper()
	c, a, _ := live(t, 4)
	other := source
	other.GPU = 2
	owner(t, c, 17, 200, 2, 5)
	learn(t, c, other, 6, 200)
	learn(t, c, other, 7, 201)
	observe(t, c, other, 8, 200, secondCount)
	h := trigger(t, c, other, 9, 101)
	return c, a, h
}
func TestConnection04CrossGPUCoordination(t *testing.T) {
	c, a, h := cross(t, 28)
	s := page(t, c, 17, 101)
	d := h.Batch.Entries[0]
	if *s.Owner != 1 || *s.Demands[1].Value != 4 || *s.Demands[2].Value != 28 || d.Action != ppc.Migrate || d.To != 2 || d.Benefit != "8880" || d.Reason != "benefit_exceeds_cost" {
		t.Fatal(d, s)
	}
	other := source
	other.PID = 18
	owner(t, c, 18, 101, 1, 10)
	learn(t, c, other, 11, 100)
	learn(t, c, other, 12, 101)
	owner(t, c, 18, 100, 1, 12)
	observe(t, c, other, 13, 100, 8)
	trigger(t, c, other, 14, 101)
	if page(t, c, 18, 101).Demands[2].Value != nil || *page(t, c, 17, 101).Demands[2].Value != 28 {
		t.Fatal("same-VPN PID cross-contamination")
	}
	conserved(t, c)
	save(t, c, a, h)
}
func TestConnection05RemotePTEOnly(t *testing.T) {
	c, a, h := cross(t, 8)
	d := h.Batch.Entries[0]
	s := page(t, c, 17, 101)
	if d.Action != ppc.MapRemotePTEOnly || d.Reason != "not_profitable" || d.Benefit != "1480" || *s.Owner != 1 {
		t.Fatal(d, s)
	}
	before, _ := c.MMP.Snapshot(h.Prediction.Source)
	o := ppc.Outcome{DecisionID: d.ID, Page: d.Request.Page, From: 1, To: 1, Status: "success", Cause: stamp("pte-only-confirm", 10), Evidence: "synthetic_offline_mapping_intent_confirmation"}
	_, e := c.Outcome(o)
	check(t, e)
	after, _ := c.MMP.Snapshot(h.Prediction.Source)
	if !reflect.DeepEqual(before, after) || *page(t, c, 17, 101).Owner != 1 {
		t.Fatal("logical mapping changed owner/learning")
	}
	conserved(t, c)
	save(t, c, a, h)
}
func TestConnection06PendingLifecycle(t *testing.T) {
	for _, status := range []string{"success", "failure", "timeout", "cancel"} {
		t.Run(status, func(t *testing.T) {
			c, a, h := cross(t, 100)
			d := h.Batch.Entries[0]
			dup, e := c.Handoff(h.Prediction, "")
			check(t, e)
			if !dup.Batch.Duplicate || c.PPC.SnapshotStats().MigrationProposals != 1 {
				t.Fatal("duplicate migration")
			}
			check(t, c.MMP.Maintenance(1, true))
			other := source
			other.GPU = 2
			wait := trigger(t, c, other, 10, 101)
			if wait.Batch.Entries[0].Reason != "pending_action" {
				t.Fatal(wait)
			}
			check(t, c.Maintenance(2, stamp("maintenance", 11), false, true))
			if page(t, c, 17, 101).Pending == nil || len(page(t, c, 17, 101).Waiting) != 1 {
				t.Fatal("pending/waiter lost")
			}
			o := ppc.Outcome{DecisionID: d.ID, Page: d.Request.Page, From: 1, To: 2, Status: status, Cause: stamp("outcome", 12), Evidence: "synthetic_offline_outcome"}
			r, e := c.Outcome(o)
			check(t, e)
			if r.Status != status {
				t.Fatal(r)
			}
			if r, e = c.Outcome(o); e != nil || r.Status != "ignored_duplicate" {
				t.Fatal(r, e)
			}
			ready, e := c.PPC.Resume(d.Request.Page, stamp("resume", 13))
			check(t, e)
			if len(ready) != 1 || len(page(t, c, 17, 101).Waiting) != 0 || ready[0].Request.Event.RequestID != wait.Prediction.RequestID {
				t.Fatal("legitimate waiter dropped", ready)
			}
			if status == "success" {
				if *page(t, c, 17, 101).Owner != 2 || ready[0].Action != ppc.NoOp {
					t.Fatal(ready)
				}
			} else {
				if *page(t, c, 17, 101).Owner != 1 || ready[0].Action != ppc.Migrate {
					t.Fatal(ready)
				}
			}
			conserved(t, c)
			save(t, c, a, ready)
		})
	}
}
func causal(t *testing.T, future uint64) (*Connection, *[]Audit, []Audit, Handoff) {
	t.Helper()
	c, a := fresh(t, DefaultConfig())
	owner(t, c, 17, 100, 1, 1)
	owner(t, c, 17, 101, 0, 1)
	learn(t, c, source, 2, 100)
	learn(t, c, source, 3, 101)
	observe(t, c, source, 4, 100, 4)
	h := trigger(t, c, source, 5, 101)
	d := h.Batch.Entries[0]
	if d.Action != ppc.Migrate || d.Reason != "cpu_first_touch_logical" {
		t.Fatal(d)
	}
	_, e := c.Outcome(ppc.Outcome{DecisionID: d.ID, Page: d.Request.Page, From: 0, To: 1, Status: "success", Cause: stamp("logical-cpu-confirm", 6), Evidence: "synthetic_offline_cpu_first_touch"})
	check(t, e)
	prefix := append([]Audit(nil), (*a)...)
	learn(t, c, source, 7, 102)
	observe(t, c, source, 8, 100, future)
	trigger(t, c, source, 9, 102)
	conserved(t, c)
	return c, a, prefix, h
}
func TestConnection07CausalityAndRepeatability(t *testing.T) {
	c, a, first, h := causal(t, 4)
	raw, _ := json.Marshal(first)
	for i := 0; i < 5; i++ {
		_, _, same, _ := causal(t, 4)
		b, _ := json.Marshal(same)
		if string(b) != string(raw) {
			t.Fatal("identical stream nondeterministic")
		}
		_, _, different, _ := causal(t, 28)
		b, _ = json.Marshal(different)
		if string(b) != string(raw) {
			t.Fatal("future suffix altered prefix")
		}
	}
	save(t, c, a, struct {
		Prefix   []Audit
		Handoff  Handoff
		Repeated int
	}{first, h, 5})
}
func normalized(s mmp.CUState) mmp.CUState {
	for i := range s.Ways {
		s.Ways[i].AccessKnown = false
		s.Ways[i].AccessCount = 0
		s.Ways[i].MonitoringVPN = nil
	}
	return s
}
func TestConnection08Noninterference(t *testing.T) {
	c, a, h := live(t, 28)
	before, _ := c.MMP.Snapshot(source)
	check(t, c.MMP.Maintenance(1, true))
	observe(t, c, source, 6, 100, 4)
	retry, e := c.Trigger(mmp.FaultTrigger{Event: h.Prediction.Event, Kind: mmp.Synthetic}, "")
	check(t, e)
	if !retry.Prediction.Suppressed || len(retry.Batch.Entries) != 0 {
		t.Fatal("monitor/PPC defeated triggered-table retry")
	}
	after, _ := c.MMP.Snapshot(source)
	if !reflect.DeepEqual(normalized(before), normalized(after)) {
		t.Fatal("learned pattern mutated")
	}
	disabled, _ := fresh(t, Config{})
	baseline, _ := mmp.New(mmp.DefaultConfig())
	for n := uint64(1); n <= 4; n++ {
		e := ev(source, n, 100+n)
		learn(t, disabled, source, n, 100+n)
		_, err := baseline.ObserveTLBMiss(e)
		check(t, err)
	}
	tg := mmp.FaultTrigger{Event: ev(source, 5, 105), Kind: mmp.Synthetic}
	got, err := disabled.Trigger(tg, "")
	check(t, err)
	want, err := baseline.TriggerPrediction(tg)
	check(t, err)
	b1, _ := json.Marshal(got.Prediction)
	b2, _ := json.Marshal(want)
	if string(b1) != string(b2) {
		t.Fatal("disabled adapter differs from Phase 4")
	}
	conserved(t, c)
	save(t, c, a, retry)
}
func TestConnection09MultiCandidate(t *testing.T) {
	c, a := fresh(t, DefaultConfig())
	for _, v := range []struct {
		vpn uint64
		gpu int
	}{{100, 1}, {101, 1}, {102, 0}, {103, 2}, {104, 1}} {
		owner(t, c, 17, v.vpn, v.gpu, 1)
	}
	learn(t, c, source, 2, 100)
	learn(t, c, source, 3, 101)
	observe(t, c, source, 4, 100, 28)
	h := trigger(t, c, source, 5, 101)
	if len(h.Batch.Entries) != 5 {
		t.Fatal(h)
	}
	seen := map[uint64]bool{}
	for i, d := range h.Batch.Entries {
		if seen[d.Request.Page.VPN] || d.Request.Event.RequestID != h.Prediction.RequestID || d.Request.Speculative != (i != 0) {
			t.Fatal(d)
		}
		seen[d.Request.Page.VPN] = true
	}
	if h.Batch.Entries[0].Action != ppc.NoOp || h.Batch.Entries[1].Action != ppc.Migrate || h.Batch.Entries[1].Reason != "cpu_first_touch_logical" || h.Batch.Entries[2].Action != ppc.Migrate || h.Batch.Entries[2].Reason != "benefit_exceeds_cost" || h.Batch.Entries[3].Action != ppc.NoOp || h.Batch.Entries[4].Reason != "unknown_owner" {
		t.Fatal(h.Batch)
	}
	before := c.PPC.SnapshotStats()
	again, e := c.Handoff(h.Prediction, "")
	check(t, e)
	if !again.Batch.Duplicate || c.PPC.SnapshotStats().Proposals != before.Proposals {
		t.Fatal("resent candidates issued duplicate actions")
	}
	conserved(t, c)
	save(t, c, a, h)
}
func TestConnection10AccountingConservation(t *testing.T) {
	c, a, h := live(t, 28)
	o := estimator.Observation{Page: estimator.Page{PID: 17, GPU: 1, VPN: 100}, Origin: source, Cause: stamp("unknown", 6), Delta: 1, Label: mmp.SyntheticThreshold}
	_, e := c.Observe(o)
	check(t, e)
	o.Cause = stamp("remote", 7)
	o.Owner = pointer(2)
	_, e = c.Observe(o)
	check(t, e)
	o.Cause = stamp("bad", 8)
	o.Delta = 0
	if _, e = c.Observe(o); e == nil {
		t.Fatal("impossible delta accepted")
	}
	if _, e = c.PPC.Resolve(ppc.Outcome{DecisionID: "never-proposed", Page: ppc.PageKey{PID: 17, VPN: 101}, Cause: stamp("impossible-outcome", 9), Status: "success", Evidence: "synthetic", From: 1, To: 2}); e != nil {
		t.Fatal(e)
	}
	s := c.Estimator.Snapshot()
	if s.Admitted != 1 || s.UnknownOwner != 1 || s.Remote != 1 || s.Rejected != 1 || s.SampledUnits != 28 || s.AppliedDelta != 28 {
		t.Fatal(s)
	}
	conserved(t, c)
	save(t, c, a, h)
}
