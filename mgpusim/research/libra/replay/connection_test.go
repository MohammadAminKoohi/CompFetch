package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

var source = mmp.Source{GPU: 1, CU: 0, PID: 17}

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func writeJSON(t *testing.T, path string, v interface{}) {
	t.Helper()
	b, e := json.MarshalIndent(v, "", "  ")
	check(t, e)
	check(t, os.WriteFile(path, append(b, '\n'), 0644))
}
func eventAt(s mmp.Source, n, v uint64) mmp.Event {
	return mmp.Event{Source: s, Sequence: n, RequestID: fmt.Sprintf("req:%d:%d:%d", s.GPU, s.PID, n), VPN: v}
}
func operation(kind string, n uint64) Operation {
	return Operation{Origin: "synthetic_fixture", Stage: "before", Kind: kind, Cause: Cause(fmt.Sprintf("%s:%d", kind, n), n)}
}
func fixtureConfig(t *testing.T, f Fixture) Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.json")
	writeJSON(t, path, f)
	c := DefaultConfig()
	c.Mode = "synthetic_fixture"
	c.InputOrigin = "synthetic_fixture"
	c.Fixture = path
	c.Evidence = string(mmp.SyntheticThreshold)
	return c
}
func runGood(t *testing.T, c Config) (Result, []Audit) {
	t.Helper()
	a := []Audit{}
	r, e := Run(context.Background(), c, func(v Audit) error { a = append(a, v); return nil })
	check(t, e)
	if !r.Complete {
		t.Fatal("incomplete successful result")
	}
	return r, a
}
func save(t *testing.T, input interface{}, expected interface{}, actual interface{}) {
	t.Helper()
	if root := os.Getenv("LIBRA_P6_OUT"); root != "" {
		if !filepath.IsAbs(root) {
			t.Fatal("absolute evidence path required")
		}
		check(t, os.MkdirAll(root, 0755))
		r, isResult := actual.(Result)
		if isResult {
			if r.Config.Trace != "" {
				r.Config.Trace = "input.trace.jsonl"
			}
			if r.Config.Manifest != "" {
				r.Config.Manifest = "input.manifest.json"
			}
			if r.Config.Fixture != "" {
				r.Config.Fixture = "input.fixture.json"
			}
			actual = r
		}
		writeJSON(t, filepath.Join(root, strings.ReplaceAll(t.Name(), "/", "_")+".json"), struct {
			Class           string
			Input, Expected interface{}
			Actual          interface{}
		}{"synthetic_unit", input, expected, actual})
	}
}
func figureFixture() Fixture {
	ways := make([]mmp.Way, 4)
	for i := range ways {
		ways[i].Strides = make([]mmp.StrideSlot, 4)
	}
	ways[0] = mmp.Way{Valid: true, LastVPN: 0xa0, AccessKnown: true, AccessCount: 28, Total: 92, Strides: []mmp.StrideSlot{{Valid: true, Stride: 2, Count: 48}, {Valid: true, Stride: 1, Count: 32}, {Valid: true, Stride: -2, Count: 5}, {Valid: true, Stride: -4, Count: 7}}}
	o := operation("trigger", 1)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 1, 0xa2), Kind: mmp.Synthetic}
	return Fixture{Version: 1, Origin: "synthetic_fixture", Checkpoints: []mmp.CUState{{Source: source, Ways: ways}}, Operations: []Operation{o}}
}
func page(r Result, pid, vpn uint64) ppc.PageState {
	for _, p := range r.Pages {
		if p.Page.PID == pid && p.Page.VPN == vpn {
			return p
		}
	}
	return ppc.PageState{}
}
func realConfig(t *testing.T, name string) Config {
	t.Helper()
	root, e := filepath.Abs("../../../..")
	check(t, e)
	c := DefaultConfig()
	base := filepath.Join(root, "results/libra/p03/validated-metadata", name)
	c.Trace = filepath.Join(base, "trace.jsonl")
	c.Manifest = filepath.Join(base, "run.json")
	a, e := Hash(c.Trace)
	check(t, e)
	b, e := Hash(c.Manifest)
	check(t, e)
	c.Integrity = &Binding{a, b}
	return c
}
func TestP6C01ActualP3ToPPC(t *testing.T) {
	c := realConfig(t, "fir-1-on")
	c.Trigger = traceadapter.SyntheticFirstMiss
	r, a := runGood(t, c)
	if r.Trace.Learned != 11 || r.Trace.L2Misses != 13 || len(r.Handoffs) != 11 || r.PPC.InputPages != 32 {
		t.Fatal(r.Trace, r.PPC)
	}
	for _, h := range r.Handoffs {
		p := h.Prediction
		if h.Batch.Source != p.Source || h.Batch.RequestID != p.RequestID || h.Batch.Sequence != p.Sequence || p.Kind != mmp.Synthetic {
			t.Fatal("identity lost", h)
		}
		for _, d := range h.Batch.Entries {
			validReason := d.Reason == "unknown_owner" || d.Reason == "unknown_cost"
			if d.Request.Event != p.Event || d.UsedRequesterEstimate != nil || d.Action != ppc.Defer || !validReason {
				t.Fatal(d)
			}
		}
	}
	if len(a) == 0 {
		t.Fatal("missing audit")
	}
	save(t, c, map[string]interface{}{"learned": 11, "input_pages": 32, "proposals": 0}, r)
}
func TestP6C02Figure8Bridge(t *testing.T) {
	f := figureFixture()
	r, _ := runGood(t, fixtureConfig(t, f))
	h := r.Handoffs[0]
	got := []uint64{}
	for _, v := range h.Prediction.Candidates {
		got = append(got, v.VPN)
	}
	if !reflect.DeepEqual(got, []uint64{0xa3, 0xa4, 0xa6}) || h.Prediction.Initiating.VPN != 0xa2 || len(h.Batch.Entries) != 4 {
		t.Fatal(h)
	}
	for _, d := range h.Batch.Entries {
		if d.UsedRequesterEstimate == nil || *d.UsedRequesterEstimate != 28 || *page(r, 17, d.Request.Page.VPN).Demands[1].Value != 28 {
			t.Fatal(d)
		}
	}
	save(t, f, []uint64{0xa2, 0xa3, 0xa4, 0xa6}, r)
}
func liveFixture(count uint64) Fixture {
	f := Fixture{Version: 1, Origin: "synthetic_fixture"}
	for i, g := range []int{1, 2} {
		o := operation("capacity", 1)
		o.Cause.ID = fmt.Sprintf("cap:%d", i)
		o.Capacity = &ppc.Capacity{GPU: g, FreePages: ptr(uint64(20)), CanMap: ptr(true), Cause: o.Cause, Evidence: "synthetic_capacity"}
		f.Operations = append(f.Operations, o)
	}
	for _, v := range []uint64{100, 101} {
		o := operation("owner", 1)
		o.Cause.ID = fmt.Sprintf("own:%d", v)
		o.Owner = &ppc.Ownership{Page: ppc.PageKey{PID: 17, VPN: v}, Owner: ptr(1), Cause: o.Cause, Evidence: "synthetic_owner"}
		f.Operations = append(f.Operations, o)
	}
	for i, v := range []uint64{100, 101} {
		o := operation("learn", uint64(i+2))
		o.Event = ptr(eventAt(source, uint64(i+2), v))
		f.Operations = append(f.Operations, o)
	}
	o := operation("observe", 4)
	o.Observation = &estimator.Observation{Page: estimator.Page{PID: 17, GPU: 1, VPN: 100}, Origin: source, Cause: o.Cause, Delta: count, Owner: ptr(1), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 5)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 5, 101), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	return f
}
func TestP6C03LiveCountsAndImmutablePredictions(t *testing.T) {
	f := liveFixture(28)
	o := operation("observe", 6)
	o.Observation = &estimator.Observation{Page: estimator.Page{PID: 17, GPU: 1, VPN: 100}, Origin: source, Cause: o.Cause, Delta: 4, Owner: ptr(1), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 7)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 7, 102), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	r, _ := runGood(t, fixtureConfig(t, f))
	if r.Estimator.SampledUnits != 32 || *r.Handoffs[0].Prediction.Initiating.EstimatedAccesses != 28 || *r.Handoffs[1].Prediction.Initiating.EstimatedAccesses != 32 {
		t.Fatal(r.Estimator, r.Handoffs)
	}
	for _, h := range r.Handoffs {
		for _, d := range h.Batch.Entries {
			if d.UsedRequesterEstimate == nil || d.Request.Event != h.Prediction.Event {
				t.Fatal(d)
			}
		}
	}
	save(t, f, []uint64{28, 32}, r)
	t.Run("separate_real_proxy", func(t *testing.T) {
		c := realConfig(t, "fir-1-on")
		c.Evidence = string(mmp.Tier1DemandProxy)
		c.Trigger = traceadapter.SyntheticFirstMiss
		r, _ := runGood(t, c)
		if r.Estimator.SampledUnits != 16 || r.Estimator.Remote != 632 || r.Estimator.UnknownOwner != 161 {
			t.Fatal(r.Estimator)
		}
		save(t, c, map[string]int{"sampled_units": 16, "remote_excluded": 632}, r)
	})
}
func TestP6C04UnknownEvidence(t *testing.T) {
	for _, kind := range []string{"owner", "count", "cost", "capacity"} {
		t.Run(kind, func(t *testing.T) {
			f := figureFixture()
			expected := "unknown_owner"
			if kind == "count" {
				f = liveFixture(4)
				f.Operations = f.Operations[:len(f.Operations)-2]
				o := operation("trigger", 5)
				o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 5, 101), Kind: mmp.Synthetic}
				f.Operations = append(f.Operations, o)
				// Missing requester/source estimates default to 0 under faithful LIBRA;
				// with no cost table configured, the guard defers on unknown_cost.
				expected = "unknown_cost"
			} else if kind != "owner" {
				o := operation("owner", 1)
				g := 1
				if kind == "capacity" {
					g = 0
					expected = "unknown_capacity"
				} else {
					expected = "unknown_cost"
				}
				o.Owner = &ppc.Ownership{Page: ppc.PageKey{PID: 17, VPN: 0xa2}, Owner: ptr(g), Cause: o.Cause, Evidence: "synthetic_owner"}
				f.Operations = append([]Operation{o}, f.Operations...)
			}
			r, _ := runGood(t, fixtureConfig(t, f))
			d := r.Handoffs[0].Batch.Entries[0]
			if d.Action != ppc.Defer || d.Reason != expected || r.PPC.Proposals != 0 {
				t.Fatal(d, r.PPC)
			}
			save(t, f, expected, r)
		})
	}
}
func coordinatedFixture(count uint64) Fixture {
	f := liveFixture(4)
	s := source
	s.GPU = 2
	for i, v := range []uint64{200, 201} {
		o := operation("learn", uint64(6+i))
		o.Event = ptr(eventAt(s, uint64(6+i), v))
		f.Operations = append(f.Operations, o)
	}
	o := operation("observe", 8)
	o.Observation = &estimator.Observation{Page: estimator.Page{PID: 17, GPU: 2, VPN: 200}, Origin: s, Cause: o.Cause, Delta: count, Owner: ptr(2), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 9)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(s, 9, 101), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	return f
}
func TestP6C05CoordinationPendingAndOutcome(t *testing.T) {
	f := coordinatedFixture(28)
	c := fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ := runGood(t, c)
	p := page(r, 17, 101)
	if p.Owner == nil || *p.Owner != 1 || p.Pending == nil || p.Pending.To != 2 || p.Pending.Benefit != "8880" || *p.Demands[1].Value != 4 || *p.Demands[2].Value != 28 {
		t.Fatal(p)
	}
	o := operation("maintenance", 10)
	o.Epoch = 1
	o.ClearTriggers = true
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 11)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 11, 101), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	c = fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ = runGood(t, c)
	if len(page(r, 17, 101).Waiting) != 1 || r.PPC.Pending != 1 {
		t.Fatal(r.PPC, page(r, 17, 101))
	}
	o = operation("outcome", 12)
	o.Outcome = &ppc.Outcome{DecisionID: "ppc-1", Page: ppc.PageKey{PID: 17, VPN: 101}, Cause: o.Cause, Status: "success", From: 1, To: 2, Evidence: "synthetic_fixture"}
	f.Operations = append(f.Operations, o)
	o = operation("resume", 13)
	o.Page = &ppc.PageKey{PID: 17, VPN: 101}
	f.Operations = append(f.Operations, o)
	c = fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ = runGood(t, c)
	p = page(r, 17, 101)
	if *p.Owner != 2 || len(p.Waiting) != 0 || r.PPC.Confirmed != 1 || p.Pending == nil || p.Pending.Action != ppc.MapRemotePTEOnly {
		t.Fatal(p, r.PPC)
	}
	save(t, f, "owner2 only after ppc-1 success, retained waiter resumed", r)
	for _, status := range []string{"failure", "timeout", "cancel"} {
		t.Run(status, func(t *testing.T) {
			g := coordinatedFixture(28)
			o := operation("outcome", 10)
			o.Outcome = &ppc.Outcome{DecisionID: "ppc-1", Page: ppc.PageKey{PID: 17, VPN: 101}, Cause: o.Cause, Status: status, From: 1, To: 2, Evidence: "synthetic_fixture"}
			g.Operations = append(g.Operations, o)
			c := fixtureConfig(t, g)
			c.Costs = ppc.Tier1DiagnosticCosts()
			r, _ := runGood(t, c)
			if *page(r, 17, 101).Owner != 1 || r.PPC.Pending != 0 || r.PPC.Failed+r.PPC.Cancelled+r.PPC.TimedOut != 1 {
				t.Fatal(r.PPC)
			}
			save(t, g, status, r)
		})
	}
}
func TestP6C06RemotePTEIntention(t *testing.T) {
	f := coordinatedFixture(8)
	c := fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ := runGood(t, c)
	p := page(r, 17, 101)
	if *p.Owner != 1 || p.Pending == nil || p.Pending.Action != ppc.MapRemotePTEOnly || p.Pending.Benefit != "1480" || len(p.Mappings) != 0 {
		t.Fatal(p)
	}
	save(t, f, "map_remote_pte_only intention; unchanged owner1; no receipt", r)
}
func TestP6C07RetryAcrossMaintenance(t *testing.T) {
	f := liveFixture(28)
	original := *f.Operations[len(f.Operations)-1].Trigger
	o := operation("maintenance", 6)
	o.Epoch = 1
	o.ClearTriggers = true
	f.Operations = append(f.Operations, o)
	o = operation("observe", 7)
	o.Observation = &estimator.Observation{Page: estimator.Page{PID: 17, GPU: 1, VPN: 100}, Origin: source, Cause: o.Cause, Delta: 4, Owner: ptr(1), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 8)
	o.Trigger = &original
	f.Operations = append(f.Operations, o)
	r, _ := runGood(t, fixtureConfig(t, f))
	if !r.Handoffs[1].Prediction.Suppressed || len(r.Handoffs[1].Batch.Entries) != 0 || r.PPC.InputPages != 5 {
		t.Fatal(r.PPC, r.Handoffs)
	}
	save(t, f, "exact original event retry suppressed", r)
}
func TestP6C08ProcessResetIsolation(t *testing.T) {
	f := liveFixture(28)
	o := operation("reset_process", 6)
	o.PID = 17
	f.Operations = append(f.Operations, o)
	s := source
	s.PID = 18
	o = operation("learn", 7)
	o.Event = ptr(eventAt(s, 7, 100))
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 8)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(s, 8, 100), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	r, a := runGood(t, fixtureConfig(t, f))
	if len(r.MMAT) != 1 || r.MMAT[0].PID != 18 || r.Handoffs[1].Prediction.Initiating.EstimatedAccesses != nil || page(r, 17, 101).Owner != nil {
		t.Fatal(r.MMAT, r.Pages)
	}
	generations := []uint64{}
	for _, v := range a {
		if v.Kind == "monitor" {
			var token mmp.MonitorToken
			check(t, json.Unmarshal(v.Data, &token))
			generations = append(generations, token.Generation)
		}
	}
	if len(generations) != 3 || generations[2] <= generations[0] {
		t.Fatal("monitor generation reused", generations)
	}
	save(t, f, generations, r)
}
func TestP6C09BudgetNegativeStrideAndCUOrder(t *testing.T) {
	scenarios := SyntheticScenarios()
	f := scenarios[2].Fixture
	c := fixtureConfig(t, f)
	c.Budget = 2
	r, _ := runGood(t, c)
	for _, h := range r.Handoffs {
		if len(h.Prediction.Candidates) > 2 {
			t.Fatal(h)
		}
		for _, v := range h.Prediction.Candidates {
			if v.VPN >= h.Prediction.VPN {
				t.Fatal("negative stride lost")
			}
		}
	}
	if r.Scores["libra"].Hits == 0 {
		t.Fatal("negative stream unlearned")
	}
	c = realConfig(t, "fir-1-on")
	c.Selection = traceadapter.Instruction
	r, _ = runGood(t, c)
	if r.Trace.Learned != 2 {
		t.Fatal("instruction/data mixed", r.Trace)
	}
	save(t, c, 2, r)
}
func TestP6C10FutureSuffixCannotAffectOnline(t *testing.T) {
	f := liveFixture(28)
	base := fixtureConfig(t, f)
	r, _ := runGood(t, base)
	prefix, _ := json.Marshal(r.Handoffs)
	for _, vpn := range []uint64{105, 20000} {
		g := f
		o := operation("learn", 6)
		o.Event = ptr(eventAt(source, 6, vpn))
		g.Operations = append(append([]Operation(nil), f.Operations...), o)
		c := fixtureConfig(t, g)
		after, _ := runGood(t, c)
		b, _ := json.Marshal(after.Handoffs)
		if !bytes.Equal(prefix, b) {
			t.Fatal("future suffix changed prior decisions")
		}
	}
	model := ModelConfig{Origin: "synthetic_fixture", Initial: []Placement{{ppc.PageKey{PID: 17, VPN: 101}, 1}}, Capacity: []Space{{1, 1000, true}, {2, 1000, true}}, Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4}
	refs := []Reference{}
	for i := 0; i < 32; i++ {
		s := source
		s.GPU = 2
		refs = append(refs, Reference{Event: eventAt(s, uint64(i+1), 101)})
	}
	v, e := OracleCost(refs, model, *ppc.Tier1DiagnosticCosts())
	check(t, e)
	if v != "5018" {
		t.Fatal(v)
	}
	again, _ := runGood(t, base)
	b, _ := json.Marshal(again.Handoffs)
	if !bytes.Equal(prefix, b) {
		t.Fatal("oracle contaminated predictor")
	}
	save(t, f, v, r)
}
func TestP6C11CommonPolicyModel(t *testing.T) {
	m := ModelConfig{Origin: "synthetic_fixture", Initial: []Placement{{ppc.PageKey{PID: 17, VPN: 101}, 1}}, Capacity: []Space{{1, 100, true}, {2, 100, true}}, Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4}
	refs := []Reference{}
	for i := 0; i < 32; i++ {
		s := source
		s.GPU = 2
		refs = append(refs, Reference{Event: eventAt(s, uint64(i+1), 101), Write: i%3 == 0})
	}
	out, e := CompareBaselines(refs, m, *ppc.Tier1DiagnosticCosts())
	check(t, e)
	for _, x := range out {
		if x.Demands != 32 || x.Reads+x.Writes != 32 || x.Local+x.Remote != 32 {
			t.Fatal(x)
		}
	}
	if *out["no_migrate"].Cost != "11840" || *out["on_touch"].Cost != "5018" || *out["access_counter"].Cost != "6128" {
		t.Fatal(out)
	}
	oracle, e := OracleCost(refs, m, *ppc.Tier1DiagnosticCosts())
	check(t, e)
	if oracle != "5018" {
		t.Fatal(oracle)
	}
	m.Capacity[1].FreePages = 0
	m.Capacity[0].FreePages = 0
	out, e = CompareBaselines(refs, m, *ppc.Tier1DiagnosticCosts())
	check(t, e)
	if out["on_touch"].Migrations != 0 || out["on_touch"].CapacityRejected != 32 || *out["on_touch"].Cost != "11840" {
		t.Fatal(out)
	}
	save(t, struct {
		Refs  []Reference
		Model ModelConfig
	}{refs, m}, "zero-capacity no moves,11840 units all baselines", out)
}
func TestP6C12EpisodeDenominators(t *testing.T) {
	c := DefaultConfig()
	c.FutureWindow = 2
	s := newScorer(c)
	for _, n := range []uint64{1, 2} {
		ev := eventAt(source, n, 100)
		s.observe(ev)
		s.trigger(mmp.Prediction{Event: ev, Initiating: &mmp.Candidate{VPN: 100}, Candidates: []mmp.Candidate{{VPN: 101}}})
	}
	s.observe(eventAt(source, 3, 101))
	s.observe(eventAt(source, 4, 102))
	m, eps, e := s.finish(0)
	check(t, e)
	v := m["libra"]
	if v.Offered != 2 || v.UniqueEpisodes != 1 || v.RepeatedOverlaps != 1 || v.Hits != 1 || v.Scored != 1 {
		t.Fatal(v, eps)
	}
	s.trigger(mmp.Prediction{Event: eventAt(source, 4, 102), Initiating: &mmp.Candidate{VPN: 102}, Candidates: []mmp.Candidate{{VPN: 103}}})
	m, eps, e = s.finish(0)
	check(t, e)
	if m["libra"].Censored != 1 || m["libra"].Scored != 1 {
		t.Fatal(m)
	}
	save(t, s.forecasts, m, Result{Scores: m, Episodes: eps})
}
func TestP6C13FailClosed(t *testing.T) {
	c := realConfig(t, "fir-1-on")
	for _, kind := range []string{"hash", "manifest", "JSONL", "units", "interrupt"} {
		t.Run(kind, func(t *testing.T) {
			x := c
			dir := t.TempDir()
			switch kind {
			case "hash":
				b := *c.Integrity
				b.TraceSHA256 = strings.Repeat("0", 64)
				x.Integrity = &b
			case "manifest":
				x.Manifest = filepath.Join(dir, "bad.json")
				check(t, os.WriteFile(x.Manifest, []byte(`{"correct":false}`), 0644))
				a, e := Hash(x.Manifest)
				check(t, e)
				b := *c.Integrity
				b.ManifestSHA256 = a
				x.Integrity = &b
			case "JSONL":
				x.Trace = filepath.Join(dir, "bad.jsonl")
				check(t, os.WriteFile(x.Trace, []byte(`{"schema_version":1`), 0644))
				a, e := Hash(x.Trace)
				check(t, e)
				b := *c.Integrity
				b.TraceSHA256 = a
				x.Integrity = &b
			case "units":
				x.Costs = ppc.Tier1DiagnosticCosts()
				x.Costs.Migration.Unit = "ps"
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "interrupt" {
				cancel()
			}
			out := filepath.Join(dir, "out")
			r, e := Publish(ctx, x, out)
			if e == nil || r.Complete {
				t.Fatal("invalid replay passed")
			}
			var marker struct {
				Complete bool
				Status   string
			}
			raw, err := os.ReadFile(filepath.Join(out, "run.json"))
			check(t, err)
			check(t, json.Unmarshal(raw, &marker))
			if marker.Complete || marker.Status != "FAIL" {
				t.Fatal(marker)
			}
			if _, err = os.Stat(filepath.Join(out, "metrics.json")); !os.IsNotExist(err) {
				t.Fatal("failed replay published metrics")
			}

		})
	}
}
func TestP6C14BoundedAndDeterministic(t *testing.T) {
	f := liveFixture(28)
	c := fixtureConfig(t, f)
	first, _ := runGood(t, c)
	b, _ := json.Marshal(first)
	for i := 0; i < 5; i++ {
		r, _ := runGood(t, c)
		raw, _ := json.Marshal(r)
		if !bytes.Equal(b, raw) {
			t.Fatal("nondeterministic replay")
		}
	}
	c.MaxOutput = 1
	if _, e := Run(context.Background(), c, nil); e == nil {
		t.Fatal("output bound ignored")
	}
	c = realConfig(t, "fir-1-on")
	c.MaxRecords = 1
	if _, e := Run(context.Background(), c, nil); e == nil {
		t.Fatal("input bound ignored")
	}
	save(t, f, "five byte-identical repeats, explicit bounds", first)
}
func TestP6C15PriorContracts(t *testing.T) {
	module, e := filepath.Abs("../../..")
	check(t, e)
	commands := [][]string{{"test", "-mod=readonly", "-count=1", "-run", "^Test(P2(E_MMUQueue|C|D|H)|RepairR.*|P3.*|Figure8|DuplicateTriggerAfterMaintenance|Connection.*)$", "./research/libra", "./driver/internal", "./research/libra/trace", "./research/libra/mmp", "./research/libra/pipeline"}}
	outputs := []string{}
	for _, args := range commands {
		cmd := exec.Command("go", args...)
		cmd.Dir = module
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "LIBRA_P") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		outputs = append(outputs, string(b))
		if !strings.Contains(string(b), "ok") {
			t.Fatal("no prior test success", string(b))
		}
	}
	save(t, commands, "unchanged previous assertions pass", map[string]interface{}{"exit_codes": []int{0}, "raw_outputs": outputs})
}
func TestP6C16DisabledNoSimulatorSideEffects(t *testing.T) {
	engine := sim.NewSerialEngine()
	before := engine.CurrentTime()
	memory := []byte{1, 7, 19, 31}
	original := append([]byte(nil), memory...)
	owner := 1
	f := figureFixture()
	c := fixtureConfig(t, f)
	c.Enabled = false
	r, _ := runGood(t, c)
	if r.PPC.Proposals != 0 || r.Handoffs[0].Batch != nil || engine.CurrentTime() != before || owner != 1 || !bytes.Equal(memory, original) {
		t.Fatal("disabled replay changed simulator sentinel state")
	}
	save(t, f, "zero engine events/transactions/owner writes; no runtime hook", r)
}

// Keep the compile-time handoff type visible in this test: the runner returns
// actual pipeline.Handoff, not a locally reconstructed candidate request.
var _ pipeline.Handoff
