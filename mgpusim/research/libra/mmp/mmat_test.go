package mmp

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

var source = Source{GPU: 1, CU: 0, PID: 1}

func model(t *testing.T, c Config) *Predictor {
	t.Helper()
	p, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func event(n, v uint64) Event {
	return Event{Source: source, Sequence: n, RequestID: fmt.Sprintf("r%d", n), VPN: v}
}
func observe(t *testing.T, p *Predictor, e Event) Learning {
	t.Helper()
	r, err := p.ObserveTLBMiss(e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func snapshot(t *testing.T, p *Predictor, s Source) CUState {
	t.Helper()
	r, ok := p.Snapshot(s)
	if !ok {
		t.Fatal("missing context")
	}
	return r
}
func emptyState(c Config, s Source) CUState {
	p, _ := New(c)
	return CUState{Source: s, Ways: p.emptyWays()}
}
func seeded(t *testing.T, c Config, last uint64, strides []int64, counts []uint64) *Predictor {
	t.Helper()
	p := model(t, c)
	state := emptyState(c, source)
	w := &state.Ways[0]
	w.Valid = true
	w.LastVPN = last
	for i, s := range strides {
		w.Strides[i] = StrideSlot{Valid: true, Stride: s, Count: counts[i]}
		w.Total += counts[i]
	}
	if e := p.Restore(state); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestWaySelection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		last     []uint64
		vpn      uint64
		way      int
		allocate bool
	}{
		{"empty", nil, 100, 0, true}, {"one_match", []uint64{100}, 101, 0, false},
		{"two_eligible", []uint64{100, 900}, 600, 1, false}, {"equal_distance", []uint64{100, 900}, 500, 0, false},
		{"no_match", []uint64{100}, 1000, 1, true}, {"distance_511", []uint64{100}, 611, 0, false},
		{"distance_512", []uint64{100}, 612, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			p := model(t, c)
			s := emptyState(c, source)
			for i, v := range tc.last {
				s.Ways[i].Valid = true
				s.Ways[i].LastVPN = v
			}
			if e := p.Restore(s); e != nil {
				t.Fatal(e)
			}
			r := observe(t, p, event(1, tc.vpn))
			if r.Way != tc.way || r.Allocated != tc.allocate {
				t.Fatal(r)
			}
		})
	}
	t.Run("four_occupied_fifth_replaces_lowest_access", func(t *testing.T) {
		c := DefaultConfig()
		p := model(t, c)
		s := emptyState(c, source)
		for i, a := range []uint64{9, 3, 7, 4} {
			s.Ways[i] = Way{Valid: true, LastVPN: uint64(i*1000 + 100), AccessCount: a, AccessKnown: true, Strides: make([]StrideSlot, 4)}
		}
		v := uint64(1100)
		s.Ways[1].MonitoringVPN = &v
		s.Ways[1].Strides[0] = StrideSlot{true, 1, 8}
		s.Ways[1].Total = 8
		if e := p.Restore(s); e != nil {
			t.Fatal(e)
		}
		r := observe(t, p, event(1, 5000))
		w := snapshot(t, p, source).Ways[1]
		if r.Way != 1 || !r.Replaced || !r.Allocated || w.Total != 0 || w.MonitoringVPN != nil || w.AccessKnown || w.AccessCount != 0 || w.LastVPN != 5000 {
			t.Fatal(r, w)
		}
	})
	for _, tie := range []TiePolicy{LowestSlot, HighestSlot} {
		t.Run("replacement_tie_"+string(tie), func(t *testing.T) {
			c := DefaultConfig()
			c.WayTie = tie
			p := model(t, c)
			for i := uint64(0); i < 4; i++ {
				observe(t, p, event(i+1, i*1000+100))
			}
			r := observe(t, p, event(5, 5000))
			want := 0
			if tie == HighestSlot {
				want = 3
			}
			if r.Way != want || !r.Replaced {
				t.Fatal(r)
			}
		})
	}
}
func TestStrideLearning(t *testing.T) {
	for _, stride := range []int64{1, 2, 16, -1, -4} {
		t.Run(fmt.Sprintf("constant_%+d", stride), func(t *testing.T) {
			p := model(t, DefaultConfig())
			v := int64(1000)
			for n := uint64(1); n <= 20; n++ {
				observe(t, p, event(n, uint64(v)))
				v += stride
			}
			w := snapshot(t, p, source).Ways[0]
			if w.Total != 19 || w.Strides[0] != (StrideSlot{true, stride, 19}) || w.AccessKnown || w.AccessCount != 0 {
				t.Fatal(w)
			}
		})
	}
	t.Run("alternating_concurrent_strides", func(t *testing.T) {
		p := model(t, DefaultConfig())
		v := uint64(100)
		observe(t, p, event(1, v))
		for i, s := range []uint64{1, 4, 8, 1, 4, 8, 1, 4, 8} {
			v += s
			observe(t, p, event(uint64(i+2), v))
		}
		w := snapshot(t, p, source).Ways[0]
		if w.Total != 9 {
			t.Fatal(w)
		}
		for i, s := range []int64{1, 4, 8} {
			if w.Strides[i] != (StrideSlot{true, s, 3}) {
				t.Fatal(w)
			}
		}
	})
	for _, tie := range []TiePolicy{LowestSlot, HighestSlot} {
		t.Run("fifth_stride_"+string(tie), func(t *testing.T) {
			c := DefaultConfig()
			c.StrideTie = tie
			p := seeded(t, c, 100, []int64{1, 2, 3, 4}, []uint64{5, 2, 2, 9})
			observe(t, p, event(1, 105))
			w := snapshot(t, p, source).Ways[0]
			index := 1
			if tie == HighestSlot {
				index = 2
			}
			if w.Total != 17 || w.Strides[index] != (StrideSlot{true, 5, 1}) {
				t.Fatal(w)
			}
		})
	}
	t.Run("zero_stride_is_valid", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		observe(t, p, event(2, 100))
		w := snapshot(t, p, source).Ways[0]
		if w.Strides[0] != (StrideSlot{true, 0, 1}) {
			t.Fatal(w)
		}
	})
	t.Run("signed_range_not_truncated", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		r := observe(t, p, event(2, 131))
		if !r.Tracked || r.Stride != 31 {
			t.Fatal(r)
		}
		r = observe(t, p, event(3, 163))
		if r.Skipped != "stride_out_of_range" || r.Tracked {
			t.Fatal(r)
		}
		r = observe(t, p, event(4, 131))
		if !r.Tracked || r.Stride != -32 {
			t.Fatal(r)
		}
		r = observe(t, p, event(5, 98))
		if r.Tracked || r.Skipped == "" {
			t.Fatal(r)
		}
		w := snapshot(t, p, source).Ways[0]
		if w.LastVPN != 98 || w.Total != 2 {
			t.Fatal(w)
		}
	})
	t.Run("unrepresentable_signed_difference", func(t *testing.T) {
		c := DefaultConfig()
		c.MaxVPN = math.MaxUint64
		c.WayDistance = math.MaxUint64
		p := model(t, c)
		observe(t, p, event(1, 0))
		r := observe(t, p, event(2, math.MaxUint64-1))
		if r.Skipped == "" || r.Tracked || snapshot(t, p, source).Ways[0].LastVPN != math.MaxUint64-1 {
			t.Fatal(r)
		}
	})
	t.Run("saturate_no_decay", func(t *testing.T) {
		p := model(t, DefaultConfig())
		var r Learning
		for n := uint64(1); n <= 100; n++ {
			r = observe(t, p, event(n, 100+n))
		}
		w := snapshot(t, p, source).Ways[0]
		if !r.Saturated || w.Total != 63 || w.Strides[0].Count != 63 || w.LastVPN != 200 {
			t.Fatal(r, w)
		}
	})
}

func TestConfiguredMatchingAndRestoreCopies(t *testing.T) {
	c := DefaultConfig()
	c.WayTie = HighestSlot
	p := model(t, c)
	s := emptyState(c, source)
	s.Ways[0].Valid = true
	s.Ways[0].LastVPN = 100
	s.Ways[1].Valid = true
	s.Ways[1].LastVPN = 900
	monitor := uint64(100)
	s.Ways[0].MonitoringVPN = &monitor
	if e := p.Restore(s); e != nil {
		t.Fatal(e)
	}
	monitor = 500
	s.Ways[0].LastVPN = 0
	copy := snapshot(t, p, source)
	if copy.Ways[0].LastVPN != 100 || *copy.Ways[0].MonitoringVPN != 100 {
		t.Fatal("restore aliases input")
	}
	if r := observe(t, p, event(1, 500)); r.Way != 1 {
		t.Fatal("configured closest-way tie failed", r)
	}
	c = DefaultConfig()
	c.WayDistance = 1
	p = model(t, c)
	observe(t, p, event(1, 100))
	if r := observe(t, p, event(2, 101)); !r.Allocated || r.Way != 1 {
		t.Fatal("configured strict threshold failed", r)
	}
}
func TestConfigAndCheckpointValidation(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"zero_ways": func(c *Config) { c.Ways = 0 }, "five_ways": func(c *Config) { c.Ways = 5 }, "five_strides": func(c *Config) { c.Strides = 5 },
		"distance": func(c *Config) { c.WayDistance = 0 }, "zero_depth": func(c *Config) { c.DepthThresholdPercent = 0 }, "depth_101": func(c *Config) { c.DepthThresholdPercent = 101 },
		"range": func(c *Config) { c.MinStride = 9; c.MaxStride = 2 }, "min_int64": func(c *Config) { c.MinStride = math.MinInt64 },
		"counter_wrap": func(c *Config) { c.StrideCounterMax = math.MaxUint64 }, "counter_zero": func(c *Config) { c.StrideCounterMax = 0 },
		"decay": func(c *Config) { c.CounterPolicy = "decay" }, "way_tie": func(c *Config) { c.WayTie = "random" }, "stride_tie": func(c *Config) { c.StrideTie = "random" },
		"vpn": func(c *Config) { c.MinVPN = 100; c.MaxVPN = 99 }, "gpus": func(c *Config) { c.MaxGPUs = 0 }, "cus": func(c *Config) { c.CUsPerGPU = 0 },
		"contexts": func(c *Config) { c.MaxContexts = 0 }, "ledger": func(c *Config) { c.MaxObservedMisses = 0 }, "table": func(c *Config) { c.TriggerCapacity = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			c := DefaultConfig()
			edit(&c)
			if _, e := New(c); e == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
	for name, edit := range map[string]func(*CUState){
		"sum": func(s *CUState) { s.Ways[0].Total++ }, "count": func(s *CUState) { s.Ways[0].Strides[0].Count = 64 },
		"duplicate":        func(s *CUState) { s.Ways[0].Strides[1] = s.Ways[0].Strides[0]; s.Ways[0].Total++ },
		"access":           func(s *CUState) { s.Ways[0].AccessCount = 256; s.Ways[0].AccessKnown = true },
		"unknown_estimate": func(s *CUState) { s.Ways[0].AccessCount = 1 }, "source": func(s *CUState) { s.GPU = 0 },
		"vpn": func(s *CUState) { s.Ways[0].LastVPN = 1 << 36 }, "stride": func(s *CUState) { s.Ways[0].Strides[0].Stride = 32 },
		"ways": func(s *CUState) { s.Ways = s.Ways[:3] }, "slots": func(s *CUState) { s.Ways[0].Strides = nil },
	} {
		t.Run("checkpoint_"+name, func(t *testing.T) {
			p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{1})
			s := snapshot(t, p, source)
			edit(&s)
			if p.Restore(s) == nil {
				t.Fatal("accepted invalid checkpoint")
			}
		})
	}
	t.Run("snapshots_are_copies", func(t *testing.T) {
		p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{8})
		s := snapshot(t, p, source)
		s.Ways[0].Strides[0].Count = 22
		if reflect.DeepEqual(snapshot(t, p, source), s) {
			t.Fatal("snapshot aliases live state")
		}
		observe(t, p, event(1, 101))
		if p.Restore(s) == nil {
			t.Fatal("restored over active history")
		}
	})
}
