package estimator

import (
	"fmt"
	"math"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

var src = mmp.Source{GPU: 1, CU: 0, PID: 7}

func stamp(id string, n uint64) mmp.Cause { return mmp.Cause{ID: id, Sequence: n} }
func setup(t *testing.T, c Config) (*Estimator, *mmp.Predictor, mmp.MonitorToken) {
	t.Helper()
	p, _ := mmp.New(mmp.DefaultConfig())
	if _, err := p.ObserveTLBMiss(mmp.Event{Source: src, Sequence: 1, RequestID: "miss1", VPN: 100}); err != nil {
		t.Fatal(err)
	}
	e, err := New(c, p)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.Ensure(src, 0, stamp("bind", 1))
	if err != nil {
		t.Fatal(err)
	}
	return e, p, tok
}
func observation(id string, n, delta uint64, label mmp.EvidenceLabel) Observation {
	o := 1
	return Observation{Page: Page{PID: 7, GPU: 1, VPN: 100}, Origin: src, Cause: stamp(id, n), Delta: delta, Owner: &o, Label: label}
}
func count(t *testing.T, p *mmp.Predictor) (uint64, bool) {
	t.Helper()
	s, ok := p.Snapshot(src)
	if !ok {
		t.Fatal("missing way")
	}
	return s.Ways[0].AccessCount, s.Ways[0].AccessKnown
}
func conservation(t *testing.T, s Stats) {
	t.Helper()
	if s.Observations != s.Admitted+s.UnknownOwner+s.Remote+s.Unmonitored+s.Duplicate+s.Rejected {
		t.Fatal("observation conservation", s)
	}
	if s.RoutedUnits != s.PendingUnits+s.SampledUnits+s.DroppedUnits+s.OverflowUnits {
		t.Fatal("unit conservation", s)
	}
	if s.SampledUnits != s.AppliedDelta+s.SaturationLost {
		t.Fatal("sample conservation", s)
	}
	if s.SampleInputs != s.Samples+s.EarlySamples+s.StaleSamples+s.DuplicateSamples+s.SampleRejected {
		t.Fatal("sample operation conservation", s)
	}
}
func TestThresholdResidualAndDuplicate(t *testing.T) {
	e, p, tok := setup(t, DefaultConfig())
	o := observation("obs", 2, 7, mmp.SyntheticThreshold)
	if r, err := e.Observe(o); err != nil || r.Status != "admitted" {
		t.Fatal(r, err)
	}
	r, err := e.Sample(tok, stamp("sample1", 3))
	if err != nil || r.Update.Count != 4 {
		t.Fatal(r, err)
	}
	if r, err = e.Sample(tok, stamp("early", 4)); err != nil || r.Status != "ignored_below_threshold" {
		t.Fatal(r, err)
	}
	if r, err = e.Observe(o); err != nil || r.Status != "ignored_duplicate" {
		t.Fatal(r, err)
	}
	if _, err = e.Observe(observation("more", 5, 1, mmp.SyntheticThreshold)); err != nil {
		t.Fatal(err)
	}
	r, err = e.Sample(tok, stamp("sample2", 6))
	if err != nil || r.Update.Count != 8 {
		t.Fatal(r, err)
	}
	if r, err = e.Sample(tok, stamp("sample2", 6)); err != nil || r.Status != "ignored_duplicate" {
		t.Fatal(r, err)
	}
	if n, known := count(t, p); n != 8 || !known {
		t.Fatal(n, known)
	}
	conservation(t, e.Snapshot())
}
func TestLocalUnknownRemoteAndInvalid(t *testing.T) {
	c := DefaultConfig()
	c.Label = mmp.Tier1DemandProxy
	e, p, _ := setup(t, c)
	o := observation("unknown", 2, 1, c.Label)
	o.Owner = nil
	if r, err := e.Observe(o); err != nil || r.Status != "ignored_unknown_owner" {
		t.Fatal(r, err)
	}
	o = observation("remote", 3, 1, c.Label)
	remote := 2
	o.Owner = &remote
	if r, err := e.Observe(o); err != nil || r.Status != "ignored_remote" {
		t.Fatal(r, err)
	}
	o = observation("unmonitored", 4, 1, c.Label)
	o.Page.VPN = 101
	if r, err := e.Observe(o); err != nil || r.Status != "ignored_unmonitored" {
		t.Fatal(r, err)
	}
	for i, edit := range []func(*Observation){func(o *Observation) { o.Delta = 0 }, func(o *Observation) { o.Page.PID = 0 }, func(o *Observation) { o.Origin.GPU = 2 }, func(o *Observation) { o.Delta = math.MaxUint64 }, func(o *Observation) { o.Label = "invented" }} {
		o = observation(fmt.Sprintf("bad%d", i), uint64(5+i), 1, c.Label)
		edit(&o)
		if _, err := e.Observe(o); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	if _, known := count(t, p); known {
		t.Fatal("absent evidence fabricated zero")
	}
	conservation(t, e.Snapshot())
}
func TestReplacementResetAgingAndSaturation(t *testing.T) {
	t.Run("monitor_replacement", func(t *testing.T) {
		e, p, old := setup(t, DefaultConfig())
		e.Observe(observation("obs", 2, 3, mmp.SyntheticThreshold))
		fresh, err := e.Bind(src, 0, 101, stamp("replace", 3))
		if err != nil || fresh == old {
			t.Fatal(fresh, err)
		}
		if r, err := e.Sample(old, stamp("old", 4)); err != nil || r.Status != "ignored_stale" {
			t.Fatal(r, err)
		}
		if _, known := count(t, p); known {
			t.Fatal("old residual used")
		}
		conservation(t, e.Snapshot())
	})
	t.Run("way_replacement", func(t *testing.T) {
		e, p, tok := setup(t, DefaultConfig())
		e.Observe(observation("obs", 2, 3, mmp.SyntheticThreshold))
		for n := uint64(3); n <= 6; n++ {
			p.ObserveTLBMiss(mmp.Event{Source: src, Sequence: n, RequestID: fmt.Sprint(n), VPN: 1000 * n})
		}
		if r, err := e.Sample(tok, stamp("stale", 7)); err != nil || r.Status != "ignored_stale" {
			t.Fatal(r, err)
		}
		conservation(t, e.Snapshot())
	})
	t.Run("known_zero_and_unknown_aging", func(t *testing.T) {
		c := DefaultConfig()
		c.AgeShift = 3
		e, p, _ := setup(t, c)
		e.Observe(observation("obs", 2, 4, c.Label))
		if _, err := e.Drain(stamp("drain", 3)); err != nil {
			t.Fatal(err)
		}
		if err := e.Maintenance(stamp("age", 4), false); err != nil {
			t.Fatal(err)
		}
		if n, k := count(t, p); n != 0 || !k {
			t.Fatal("known zero lost", n, k)
		}
		if err := e.Maintenance(stamp("release", 5), true); err != nil {
			t.Fatal(err)
		}
		if _, k := count(t, p); k {
			t.Fatal("monitor retained after release")
		}
		conservation(t, e.Snapshot())
	})
	t.Run("hot_saturation", func(t *testing.T) {
		e, p, _ := setup(t, DefaultConfig())
		e.Observe(observation("hot", 2, 300, mmp.SyntheticThreshold))
		if _, err := e.Drain(stamp("drain", 3)); err != nil {
			t.Fatal(err)
		}
		if n, k := count(t, p); n != 255 || !k {
			t.Fatal(n, k)
		}
		if e.Snapshot().SaturationLost != 45 {
			t.Fatal(e.Snapshot())
		}
		conservation(t, e.Snapshot())
	})
	t.Run("pending_overflow", func(t *testing.T) {
		c := DefaultConfig()
		c.MaxPending = 8
		e, _, _ := setup(t, c)
		e.Observe(observation("over", 2, 12, c.Label))
		if e.Snapshot().OverflowUnits != 4 {
			t.Fatal(e.Snapshot())
		}
		conservation(t, e.Snapshot())
	})
	t.Run("process_reset", func(t *testing.T) {
		e, p, tok := setup(t, DefaultConfig())
		e.Observe(observation("obs", 2, 3, mmp.SyntheticThreshold))
		if err := e.ResetProcess(7, stamp("reset", 3)); err != nil {
			t.Fatal(err)
		}
		if p.MonitorValid(tok) {
			t.Fatal("live token survived reset")
		}
		conservation(t, e.Snapshot())
	})
}
func TestFanoutAndConfigBounds(t *testing.T) {
	c := DefaultConfig()
	e, p, _ := setup(t, c)
	other := src
	other.CU = 1
	p.ObserveTLBMiss(mmp.Event{Source: other, Sequence: 2, RequestID: "other", VPN: 100})
	if _, err := e.Ensure(other, 0, stamp("other-bind", 2)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Observe(observation("fanout", 3, 4, c.Label)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Drain(stamp("drain", 4)); err != nil {
		t.Fatal(err)
	}
	s := e.Snapshot()
	if s.InputUnits != 4 || s.RoutedUnits != 8 || s.SampledUnits != 8 {
		t.Fatal(s)
	}
	conservation(t, s)
	for _, edit := range []func(*Config){func(c *Config) { c.Threshold = 0 }, func(c *Config) { c.MaxDelta = math.MaxUint64 }, func(c *Config) { c.GPUs = []int{0} }, func(c *Config) { c.MaxMonitors = 0 }, func(c *Config) { c.AgeShift = 64 }} {
		cfg := c
		edit(&cfg)
		if _, err := New(cfg, p); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}

func TestObservationAccountingCannotWrapAcrossProcessReset(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxMonitors = 1
	cfg.MaxEvents = 1
	cfg.MaxDelta = math.MaxUint64
	cfg.MaxPending = math.MaxUint64
	e, p, _ := setup(t, cfg)
	_, err := e.Observe(observation("first-max", 2, math.MaxUint64, cfg.Label))
	if err != nil {
		t.Fatal(err)
	}
	if err = e.ResetProcess(7, stamp("process-reset", 3)); err != nil {
		t.Fatal(err)
	}
	p.ResetProcess(7)
	_, err = p.ObserveTLBMiss(mmp.Event{Source: src, Sequence: 4, RequestID: "new-work", VPN: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Ensure(src, 0, stamp("new-monitor", 4)); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Observe(observation("second-max", 5, math.MaxUint64, cfg.Label)); err == nil {
		t.Fatal("global accounting wrapped across process reset")
	}
	conservation(t, e.Snapshot())
}
