package mmp

import (
	"math"
	"reflect"
	"testing"
)

func cause(id string, n uint64) Cause { return Cause{ID: id, Sequence: n} }
func bound(t *testing.T, p *Predictor, n uint64) MonitorToken {
	t.Helper()
	tok, e := p.RegisterMonitor(source, 0, 100, cause("bind", n), SyntheticThreshold)
	if e != nil {
		t.Fatal(e)
	}
	return tok
}
func update(t *testing.T, p *Predictor, tok MonitorToken, id string, n, delta uint64) UpdateResult {
	t.Helper()
	r, e := p.ApplyAccessUpdate(AccessUpdate{Token: tok, Cause: cause(id, n), Kind: Increment, Delta: delta, Label: SyntheticThreshold})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func learnedOnly(s CUState) CUState {
	for i := range s.Ways {
		s.Ways[i].AccessKnown = false
		s.Ways[i].AccessCount = 0
		s.Ways[i].MonitoringVPN = nil
	}
	return s
}

func TestLiveMonitorUpdates(t *testing.T) {
	p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{9})
	before := snapshot(t, p, source)
	tok := bound(t, p, 1)
	if snapshot(t, p, source).Ways[0].AccessKnown {
		t.Fatal("binding fabricated count")
	}
	r := update(t, p, tok, "sample", 2, 28)
	if r.Status != "applied" || !r.Known || r.Count != 28 || r.AppliedDelta != 28 {
		t.Fatal(r)
	}
	pred := trigger(t, p, event(3, 101))
	for _, c := range append([]Candidate{*pred.Initiating}, pred.Candidates...) {
		if c.EstimatedAccesses == nil || *c.EstimatedAccesses != 28 || c.EstimateEvidence == nil || c.EstimateEvidence.Token != tok || c.EstimateEvidence.Cause.ID != "sample" {
			t.Fatal(c)
		}
	}
	if !reflect.DeepEqual(learnedOnly(snapshot(t, p, source)), learnedOnly(before)) {
		t.Fatal("monitor changed learned ways/strides")
	}
	if r = update(t, p, tok, "sample", 2, 28); r.Status != "ignored_duplicate" {
		t.Fatal(r)
	}
}
func TestMonitorSaturationAgingAndUnknown(t *testing.T) {
	p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{9})
	tok := bound(t, p, 1)
	r := update(t, p, tok, "large", 2, math.MaxUint64)
	if r.Count != 255 || r.SaturationLost != math.MaxUint64-255 {
		t.Fatal(r)
	}
	u := AccessUpdate{Token: tok, Cause: cause("age", 3), Kind: Age, Shift: 8, Label: SyntheticThreshold}
	r, e := p.ApplyAccessUpdate(u)
	if e != nil || !r.Known || r.Count != 0 {
		t.Fatal(r, e)
	}
	pred := trigger(t, p, event(4, 101))
	if pred.Initiating.EstimatedAccesses == nil || *pred.Initiating.EstimatedAccesses != 0 {
		t.Fatal("known zero became unknown")
	}
	u.Kind = Invalidate
	u.Shift = 0
	u.Cause = cause("unknown", 5)
	r, e = p.ApplyAccessUpdate(u)
	if e != nil || r.Known {
		t.Fatal(r, e)
	}
	pred = trigger(t, p, event(6, 102))
	if pred.Initiating.EstimatedAccesses != nil {
		t.Fatal("unknown became zero")
	}
}
func TestMonitorLifetimeAndOrdering(t *testing.T) {
	t.Run("reselection", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		old := bound(t, p, 1)
		fresh, e := p.RegisterMonitor(source, 0, 101, cause("replace", 2), SyntheticThreshold)
		if e != nil || fresh.Generation == old.Generation {
			t.Fatal(fresh, e)
		}
		if r := update(t, p, old, "old", 3, 4); r.Status != "ignored_stale" {
			t.Fatal(r)
		}
		if snapshot(t, p, source).Ways[0].AccessKnown {
			t.Fatal("stale update applied")
		}
	})
	t.Run("way_replacement", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		tok := bound(t, p, 1)
		for i := uint64(2); i <= 5; i++ {
			observe(t, p, event(i, i*1000))
		}
		if p.MonitorValid(tok) {
			t.Fatal("evicted way kept monitor")
		}
		if r := update(t, p, tok, "stale-way", 6, 4); r.Status != "ignored_stale" {
			t.Fatal(r)
		}
	})
	t.Run("reset_no_ABA", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		old := bound(t, p, 1)
		p.Reset()
		observe(t, p, event(1, 100))
		fresh := bound(t, p, 1)
		if fresh.Generation == old.Generation || p.MonitorValid(old) {
			t.Fatal("reset reused monitor token")
		}
	})
	t.Run("bad_existing_way", func(t *testing.T) {
		p := model(t, DefaultConfig())
		if _, e := p.RegisterMonitor(source, 0, 100, cause("bad", 1), SyntheticThreshold); e == nil {
			t.Fatal("allocated phantom way")
		}
	})
	t.Run("bad_updates", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		tok := bound(t, p, 1)
		for _, u := range []AccessUpdate{{Token: tok, Cause: cause("zero", 2), Kind: Increment, Label: SyntheticThreshold}, {Token: tok, Cause: cause("bad-kind", 2), Kind: "unknown", Label: SyntheticThreshold}, {Token: tok, Cause: cause("bad-evidence", 2), Kind: Increment, Delta: 4, Label: "invented"}} {
			if _, e := p.ApplyAccessUpdate(u); e == nil {
				t.Fatal("invalid update accepted")
			}
		}
		update(t, p, tok, "ok", 3, 4)
		if _, e := p.ApplyAccessUpdate(AccessUpdate{Token: tok, Cause: cause("ok", 3), Kind: Increment, Delta: 8, Label: SyntheticThreshold}); e == nil {
			t.Fatal("reused update identity")
		}
		if _, e := p.ObserveTLBMiss(event(2, 101)); e == nil {
			t.Fatal("fresh input precedes monitor evidence")
		}
	})
}
func TestTriggerRetryAfterMaintenanceAndMonitorUpdate(t *testing.T) {
	p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{9})
	tok := bound(t, p, 1)
	e := event(2, 100)
	trigger(t, p, e)
	if err := p.Maintenance(1, true); err != nil {
		t.Fatal(err)
	}
	update(t, p, tok, "after-trigger", 3, 4)
	if retry := trigger(t, p, e); !retry.Suppressed || retry.Initiating != nil {
		t.Fatal("monitor defeated trigger idempotence")
	}
	if next := trigger(t, p, event(4, 100)); next.Suppressed || *next.Initiating.EstimatedAccesses != 4 {
		t.Fatal(next)
	}
}
