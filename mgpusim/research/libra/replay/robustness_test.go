package replay

import (
	"context"
	"encoding/json"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidReferenceCannotBecomeSuccessfulReplay(t *testing.T) {
	f := Fixture{Version: 1, Origin: "synthetic_fixture"}
	o := operation("reference", 1)
	bad := source
	bad.GPU = 0
	o.Event = ptr(eventAt(bad, 1, 100))
	f.Operations = []Operation{o}
	c := fixtureConfig(t, f)
	r, e := Run(context.Background(), c, nil)
	if e == nil || r.Complete {
		t.Fatal("invalid CPU-as-GPU demand accepted")
	}
}
func TestTimeHorizonKeepsUnresolvedEpisodeActive(t *testing.T) {
	c := DefaultConfig()
	c.FutureWindow = 8
	c.FutureTime = 0.5
	s := newScorer(c)
	ev := eventAt(source, 1, 100)
	s.observe(ev)
	s.trigger(mmp.Prediction{Event: ev, Candidates: []mmp.Candidate{{VPN: 101}}})
	ev = eventAt(source, 2, 100)
	ev.TimeS = 0.1
	s.observe(ev)
	ev = eventAt(source, 3, 100)
	ev.TimeS = 0.2
	s.trigger(mmp.Prediction{Event: ev, Candidates: []mmp.Candidate{{VPN: 101}}})
	m, _, e := s.finish(1)
	check(t, e)
	if m["libra"].UniqueEpisodes != 1 || m["libra"].RepeatedOverlaps != 1 {
		t.Fatal("time window closed at last earlier observation", m["libra"])
	}
}
func TestAdditionalValidation(t *testing.T) {
	for _, kind := range []string{"version", "source", "trigger", "budget", "mode", "evidence", "window", "output", "unknown_policy"} {
		t.Run(kind, func(t *testing.T) {
			c := fixtureConfig(t, figureFixture())
			switch kind {
			case "version":
				c.Version = 2
			case "source":
				c.InputOrigin = "fake"
			case "trigger":
				c.Trigger = "far_fault"
			case "budget":
				c.Budget = 0
			case "mode":
				c.Mode = "timed"
			case "evidence":
				c.Evidence = "hardware_counter"
			case "window":
				c.FutureWindow = -1
			case "output":
				c.MaxOutput = 0
			case "unknown_policy":
				c.Policy = "grit"
			}
			if _, e := Run(context.Background(), c, nil); e == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
func TestStrictSidecarJSON(t *testing.T) {
	for _, raw := range []string{`{"version":1,"version":2}`, `{"version":1,"operations":[{"cause":{"id":"a","id":"b"}}]}`, `{} {}`, `{"invented":1}`, `{`} {
		p := filepath.Join(t.TempDir(), "input.json")
		check(t, os.WriteFile(p, []byte(raw), 0644))
		var f Fixture
		if DecodeStrict(p, &f) == nil {
			t.Fatal("bad sidecar accepted", raw)
		}
	}
}
func TestSyntheticMatrixAndEvidence(t *testing.T) {
	scenarios := append(SyntheticScenarios(), AdversarialScenario(), CoordinationScenario())
	for _, s := range scenarios {
		t.Run(s.Name, func(t *testing.T) {
			c := fixtureConfig(t, s.Fixture)
			c.Model = &s.Model
			c.Costs = &s.Costs
			r, _ := runGood(t, c)
			if len(r.Comparators) != 4 || r.OracleCost == nil {
				t.Fatal("missing connected/baseline/oracle comparison", r.OracleStatus, len(r.Comparators))
			}
			for _, x := range r.Comparators {
				if x.Demands != uint64(len(r.References)) || x.Local+x.Remote+x.UnknownOwner != x.Demands || x.Reads+x.Writes != x.Demands || x.MigrationBytes != 4096*x.Migrations || x.Cost == nil {
					t.Fatal(x)
				}
			}
			if strings.Contains(s.Name, "stride16") || strings.Contains(s.Name, "negative4") {
				if r.Scores["libra"].FutureHitFraction == nil || *r.Scores["libra"].FutureHitFraction != 1 {
					t.Fatal("suitable stride not learned", r.Scores)
				}
			}
			if strings.Contains(s.Name, "adversarial") {
				if r.Scores["libra"].FutureHitFraction == nil || *r.Scores["libra"].FutureHitFraction >= *r.Scores["next_page"].FutureHitFraction {
					t.Fatal("adversarial expectation", r.Scores)
				}
			}
			if s.Name == "K-connected-coordination" {
				if r.PPC.Confirmed != 1 || r.PPC.Pending != 0 || r.Comparators["libra"].Migrations != 1 || *r.Comparators["libra"].Cost != "4648" || *r.OracleCost != "4648" {
					t.Fatal(r.PPC, r.Comparators, r.OracleCost)
				}
			}
			save(t, s, r.Scores, r)
			if dir := os.Getenv("LIBRA_P6_OUT"); dir != "" {
				sub := filepath.Join(dir, "fixtures", s.Name)
				check(t, os.MkdirAll(sub, 0755))
				writeJSON(t, filepath.Join(sub, "fixture.json"), s.Fixture)
				writeJSON(t, filepath.Join(sub, "model.json"), s.Model)
				writeJSON(t, filepath.Join(sub, "costs.json"), s.Costs)
			}
		})
	}
}
func TestOracleConstraintsAndIndependence(t *testing.T) {
	s := CoordinationScenario()
	refs := []Reference{}
	for _, o := range s.Fixture.Operations {
		if o.Kind == "reference" {
			refs = append(refs, Reference{Event: *o.Event, Write: o.Write})
		}
	}
	s.Model.Capacity[0].FreePages = 0
	s.Model.Capacity[1].FreePages = 0
	if _, e := OracleCost(refs, s.Model, s.Costs); e == nil {
		t.Fatal("coupled capacity falsely claimed exact")
	}
	if _, _, e := ppc.Equation2(ppc.Costs{}, 0, 1); e == nil {
		t.Fatal("missing costs accepted")
	}
}
func TestPublicationReproducibilityAndFreshPaths(t *testing.T) {
	c := fixtureConfig(t, figureFixture())
	dir := t.TempDir()
	for _, name := range []string{"a", "b"} {
		r, e := Publish(context.Background(), c, filepath.Join(dir, name))
		check(t, e)
		if !r.Complete {
			t.Fatal("incomplete")
		}
	}
	a, e := os.ReadFile(filepath.Join(dir, "a", "metrics.json"))
	check(t, e)
	b, e := os.ReadFile(filepath.Join(dir, "b", "metrics.json"))
	check(t, e)
	if string(a) != string(b) {
		t.Fatal("fresh CLI/library outputs differ")
	}
	if _, e = Publish(context.Background(), c, filepath.Join(dir, "a")); e == nil {
		t.Fatal("existing output overwritten")
	}
	var r Result
	check(t, json.Unmarshal(a, &r))
	if r.Handoffs[0].Prediction.VPN != 0xa2 {
		t.Fatal(r)
	}
}

func TestRemoteMappingIntentionsAreAccounted(t *testing.T) {
	model := ModelConfig{Origin: "synthetic_fixture", Initial: []Placement{{ppc.PageKey{PID: 17, VPN: 101}, 1}}, Capacity: []Space{{1, 20, true}, {2, 20, true}}, Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4}
	s := source
	s.GPU = 2
	refs := []Reference{{Event: eventAt(s, 1, 101)}, {Event: eventAt(s, 2, 101), Write: true}}
	out, e := CompareBaselines(refs, model, *ppc.Tier1DiagnosticCosts())
	check(t, e)
	if out["no_migrate"].MappingIntentions != 1 || out["no_migrate"].Remote != 2 || out["no_migrate"].Migrations != 0 {
		t.Fatal("remote demands lack exactly one reusable logical mapping", out["no_migrate"])
	}
}

func TestEmptyTraceIsInsufficientEvidence(t *testing.T) {
	dir := t.TempDir()
	c := DefaultConfig()
	c.Trace = filepath.Join(dir, "empty.jsonl")
	c.Manifest = filepath.Join(dir, "empty.json")
	check(t, os.WriteFile(c.Trace, nil, 0644))
	writeJSON(t, c.Manifest, map[string]interface{}{"correct": true, "trace_enabled": true, "schema_version": 1, "page_bytes": 4096, "trace": map[string]interface{}{"complete": true, "recorded": 0, "recorded_counts": map[string]int{}}})
	a, e := Hash(c.Trace)
	check(t, e)
	b, e := Hash(c.Manifest)
	check(t, e)
	c.Integrity = &Binding{a, b}
	r, _ := runGood(t, c)
	if r.Status != "INSUFFICIENT_TRIGGER_EVIDENCE" || len(r.Handoffs) != 0 || r.Scores["libra"].FutureHitFraction != nil {
		t.Fatal(r)
	}
}
func TestCensoredEpisodeHasNoInventedEndEvent(t *testing.T) {
	s := newScorer(DefaultConfig())
	ev := eventAt(source, 1, 100)
	s.observe(ev)
	s.trigger(mmp.Prediction{Event: ev, Candidates: []mmp.Candidate{{VPN: 101}}})
	_, episodes, e := s.finish(0)
	check(t, e)
	if episodes[0].EndSequence != nil || !episodes[0].Censored {
		t.Fatal(episodes[0])
	}
}

func TestProcessResetCannotLeakBaselineOrScoringHistory(t *testing.T) {
	f := liveFixture(28)
	o := operation("reset_process", 6)
	o.PID = 17
	f.Operations = append(f.Operations, o)
	o = operation("learn", 7)
	o.Event = ptr(eventAt(source, 7, 102))
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 8)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 8, 102), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	c := fixtureConfig(t, f)
	c.FutureWindow = 1
	r, _ := runGood(t, c)
	for _, f := range r.Forecasts {
		if f.Model == "single_stride" && f.Event.Sequence == 8 && len(f.Candidates) != 0 {
			t.Fatal("baseline learned stride across process reset", f)
		}
	}
	for _, episode := range r.Episodes {
		if episode.Model == "libra" && episode.Event.Sequence == 5 && episode.Hit {
			t.Fatal("old prediction credited to reused PID after reset", episode)
		}
	}
}

func TestWorkloadResetClosesScoringLifetime(t *testing.T) {
	f := liveFixture(28)
	o := operation("reset", 6)
	f.Operations = append(f.Operations, o)
	o = operation("learn", 7)
	o.Event = ptr(eventAt(source, 7, 102))
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 8)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 8, 102), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	c := fixtureConfig(t, f)
	c.FutureWindow = 1
	r, _ := runGood(t, c)
	for _, forecast := range r.Forecasts {
		if forecast.Event.Sequence == 8 && forecast.Model == "single_stride" && (forecast.Epoch != 1 || len(forecast.Candidates) != 0) {
			t.Fatal(forecast)
		}
	}
	for _, episode := range r.Episodes {
		if episode.Model == "libra" && episode.Event.Sequence == 5 && episode.Hit {
			t.Fatal("cross-workload hit", episode)
		}
	}
}
func TestCounterfactualLifetimeBoundaryRequiresFreshRun(t *testing.T) {
	s := CoordinationScenario()
	o := operation("reset", 100)
	s.Fixture.Operations = append(s.Fixture.Operations, o)
	c := fixtureConfig(t, s.Fixture)
	c.Model = &s.Model
	c.Costs = &s.Costs
	r, e := Run(context.Background(), c, nil)
	if e == nil || r.Complete || !strings.Contains(e.Error(), "independent fresh run") {
		t.Fatal("counterfactual reset silently reused initial scenario", e)
	}
}
