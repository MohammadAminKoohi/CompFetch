package diagnostic

import (
	"reflect"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

func run(t *testing.T, p Pattern) Result {
	t.Helper()
	cfg := mmp.DefaultConfig()
	predictor, e := mmp.New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	study, e := New(cfg, 8, 1000)
	if e != nil {
		t.Fatal(e)
	}
	for _, event := range p.Events {
		if _, e = predictor.ObserveTLBMiss(event); e != nil {
			t.Fatal(e)
		}
		if e = study.Observe(event); e != nil {
			t.Fatal(e)
		}
		r, err := predictor.TriggerPrediction(mmp.FaultTrigger{Event: event, Kind: mmp.Synthetic})
		if err != nil {
			t.Fatal(err)
		}
		if e = study.Trigger(r); e != nil {
			t.Fatal(e)
		}
	}
	return study.Finish()
}
func TestPatternsAndDiagnostics(t *testing.T) {
	patterns := Patterns()
	if !reflect.DeepEqual(patterns, Patterns()) {
		t.Fatal("synthetic input changes")
	}
	for _, p := range patterns {
		t.Run(p.Name, func(t *testing.T) {
			r := run(t, p)
			if !reflect.DeepEqual(r, run(t, p)) {
				t.Fatal("nondeterministic diagnostics")
			}
			if len(r.Observations) != len(p.Events) || r.Budget != 4 || r.Window != 8 {
				t.Fatal(r)
			}
			for _, d := range r.Decisions {
				if len(d.Prediction.Candidates) > 4 || len(d.NextPage) > 4 || len(d.SingleStride) > 4 {
					t.Fatal("unequal budget")
				}
			}
			m := r.Models["libra_mmp"]
			if m.CandidateInstances == 0 && p.Name != "F-irregular-fixed-seed" {
				t.Fatal("learnable pattern produced nothing")
			}
			if m.ScoredCandidates+m.CensoredCandidates != m.CandidateInstances || m.CorrectFutureCandidates > m.ScoredCandidates {
				t.Fatal("scoring population mismatch")
			}
			if p.Name == "A-sequential" || p.Name == "B-stride16" || p.Name == "C-negative4" || p.Name == "G-multiple-CUs" || p.Name == "H-multiple-GPUs" {
				if m.HitFraction == nil || *m.HitFraction != 1 {
					t.Fatal("fixed per-source stride not learned", m)
				}
			}
			if p.Name == "B-stride16" && *r.Models["next_page"].HitFraction != 0 {
				t.Fatal("next-page baseline should miss stride16")
			}
		})
	}
}
func TestScoringIsAfterGeneration(t *testing.T) {
	p := Patterns()[0]
	r := run(t, p)
	prefix := p
	prefix.Events = p.Events[:20]
	early := run(t, prefix)
	if !reflect.DeepEqual(r.Decisions[:20], early.Decisions) {
		t.Fatal("scoring leaked future into decisions")
	}
	if early.Models["libra_mmp"].CensoredCandidates == 0 {
		t.Fatal("tail was not censored")
	}
}
func TestStudyBoundsAndEmpty(t *testing.T) {
	c := mmp.DefaultConfig()
	if _, e := New(c, 0, 10); e == nil {
		t.Fatal("zero window")
	}
	if _, e := New(c, 8, 0); e == nil {
		t.Fatal("zero bound")
	}
	s, e := New(c, 8, 1)
	if e != nil {
		t.Fatal(e)
	}
	if s.Finish().Models["libra_mmp"].HitFraction != nil {
		t.Fatal("invented empty accuracy")
	}
	event := Patterns()[0].Events[0]
	if e = s.Observe(event); e != nil {
		t.Fatal(e)
	}
	if s.Observe(event) == nil {
		t.Fatal("ignored observation bound")
	}
	p, _ := mmp.New(c)
	r, e := p.TriggerPrediction(mmp.FaultTrigger{Event: event, Kind: mmp.Synthetic})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Trigger(r); e != nil {
		t.Fatal(e)
	}
	if s.Trigger(r) == nil {
		t.Fatal("ignored decision bound")
	}
}

func TestBaselineBoundaryAccounting(t *testing.T) {
	c := mmp.DefaultConfig()
	c.MaxVPN = 10
	s, e := New(c, 8, 10)
	if e != nil {
		t.Fatal(e)
	}
	pos, invalid, zero := s.expand(9, 1)
	if !reflect.DeepEqual(pos, []uint64{10}) || invalid != 3 || zero != 0 {
		t.Fatal(pos, invalid, zero)
	}
	neg, invalid, zero := s.expand(1, -1)
	if !reflect.DeepEqual(neg, []uint64{0}) || invalid != 3 || zero != 0 {
		t.Fatal(neg, invalid, zero)
	}
	_, invalid, zero = s.expand(5, 0)
	if invalid != 0 || zero != 4 {
		t.Fatal(invalid, zero)
	}
}
