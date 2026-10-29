package mmp

import (
	"encoding/json"
	"math"
	"math/big"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func trigger(t *testing.T, p *Predictor, e Event) Prediction {
	t.Helper()
	r, err := p.TriggerPrediction(FaultTrigger{Event: e, Kind: Synthetic})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func vpns(r Prediction) []uint64 {
	out := []uint64{}
	for _, c := range r.Candidates {
		out = append(out, c.VPN)
	}
	return out
}
func TestFigure8(t *testing.T) {
	c := DefaultConfig()
	p := seeded(t, c, 0xa0, []int64{2, 1, -2, -4}, []uint64{48, 32, 5, 7})
	s := snapshot(t, p, source)
	s.Ways[0].AccessCount = 28
	s.Ways[0].AccessKnown = true
	if e := p.Restore(s); e != nil {
		t.Fatal(e)
	}
	r := trigger(t, p, event(1, 0xa2))
	if r.Way == nil || *r.Way != 0 || r.Initiating == nil || r.Initiating.VPN != 0xa2 || !reflect.DeepEqual(vpns(r), []uint64{0xa3, 0xa4, 0xa6}) {
		t.Fatalf("Figure 8 mismatch: %+v", r)
	}
	for i, depth := range []uint64{2, 1, 0, 0} {
		if r.Strides[i].Depth != depth || r.Strides[i].Total != 92 || math.Abs(r.Strides[i].Probability-float64([]int{48, 32, 5, 7}[i])/92) > 1e-15 {
			t.Fatal(r.Strides)
		}
	}
	for _, v := range append([]Candidate{*r.Initiating}, r.Candidates...) {
		if v.EstimatedAccesses == nil || *v.EstimatedAccesses != 28 {
			t.Fatal(v)
		}
	}
	if r.Duplicates != 0 || r.Invalid != 0 || r.Suppressed {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(snapshot(t, p, source), s) {
		t.Fatal("trigger learned from its own candidates")
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	t.Logf("exact Figure 8 output:\n%s", b)
	if dir := os.Getenv("LIBRA_P4_OUT"); dir != "" {
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "figure8.json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
}
func TestPredictionCases(t *testing.T) {
	for _, tc := range []struct {
		name      string
		strides   []int64
		counts    []uint64
		threshold uint64
		want      []uint64
	}{
		{"dominant", []int64{1}, []uint64{10}, 25, []uint64{101, 102, 103, 104}},
		{"multiple_dominant", []int64{1, 4}, []uint64{6, 4}, 25, []uint64{101, 102, 104}},
		{"equal", []int64{1, 2, 3, 4}, []uint64{1, 1, 1, 1}, 25, []uint64{101, 102, 103, 104}},
		{"zero_counters", []int64{1, 2}, []uint64{0, 0}, 25, []uint64{}},
		{"overlapping_candidates", []int64{1, 2}, []uint64{3, 1}, 25, []uint64{101, 102, 103}},
		{"zero_stride", []int64{0}, []uint64{10}, 25, []uint64{}},
		{"threshold_50", []int64{1}, []uint64{10}, 50, []uint64{101, 102}},
		{"threshold_30_floor", []int64{1}, []uint64{10}, 30, []uint64{101, 102, 103}},
		{"negative", []int64{-4}, []uint64{10}, 25, []uint64{84, 88, 92, 96}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			c.DepthThresholdPercent = tc.threshold
			p := seeded(t, c, 100, tc.strides, tc.counts)
			r := trigger(t, p, event(1, 100))
			if !reflect.DeepEqual(vpns(r), tc.want) {
				t.Fatal(r)
			}
			if tc.name == "overlapping_candidates" && r.Duplicates != 1 {
				t.Fatal(r)
			}
			if tc.name == "zero_stride" && r.ZeroStride != 4 {
				t.Fatal(r)
			}
			if r.Initiating.EstimatedAccesses != nil {
				t.Fatal("invented runtime estimate")
			}
		})
	}
	t.Run("no_history", func(t *testing.T) {
		p := model(t, DefaultConfig())
		r := trigger(t, p, event(1, 100))
		if r.Way != nil || r.Initiating == nil || len(r.Candidates) != 0 {
			t.Fatal(r)
		}
		if _, ok := p.Snapshot(source); ok {
			t.Fatal("trigger allocated a learning way")
		}
	})
	t.Run("no_matching_history", func(t *testing.T) {
		p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{9})
		r := trigger(t, p, event(1, 612))
		if r.Way != nil || len(r.Candidates) > 0 {
			t.Fatal(r)
		}
	})
	t.Run("resident_pending_filter", func(t *testing.T) {
		p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{9})
		r, e := p.TriggerPrediction(FaultTrigger{Event: event(1, 100), Kind: Synthetic, UnavailableVPNs: []uint64{101, 103}})
		if e != nil || !reflect.DeepEqual(vpns(r), []uint64{102, 104}) || r.Filtered != 2 {
			t.Fatal(r, e)
		}
	})
}
func TestAddressAndDepthArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name        string
		min, max, v uint64
		s           int64
		want        []uint64
		invalid     uint64
	}{
		{"underflow", 0, 100, 1, -1, []uint64{0}, 3},
		{"overflow", 0, math.MaxUint64, math.MaxUint64 - 1, 1, []uint64{math.MaxUint64}, 3},
		{"configured_lower", 100, 200, 101, -1, []uint64{100}, 3},
		{"configured_upper", 100, 200, 199, 1, []uint64{200}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			c.MinVPN = tc.min
			c.MaxVPN = tc.max
			p := seeded(t, c, tc.v, []int64{tc.s}, []uint64{63})
			r := trigger(t, p, event(1, tc.v))
			if !reflect.DeepEqual(vpns(r), tc.want) || r.Invalid != tc.invalid {
				t.Fatal(r)
			}
		})
	}
	t.Run("independent_big_integer_reference", func(t *testing.T) {
		rng := rand.New(rand.NewSource(407))
		for i := 0; i < 500; i++ {
			v := rng.Uint64()
			s := rng.Int63()
			if i%2 == 0 {
				s = -s
			}
			got, ok := advance(v, s, 0, math.MaxUint64)
			expected := new(big.Int).Add(new(big.Int).SetUint64(v), big.NewInt(s))
			valid := expected.Sign() >= 0 && expected.BitLen() <= 64
			if ok != valid || (ok && got != expected.Uint64()) {
				t.Fatal(v, s, got, ok, expected)
			}
		}
	})
	t.Run("rational_depth_reference", func(t *testing.T) {
		rng := rand.New(rand.NewSource(408))
		for n := 0; n < 100; n++ {
			c := DefaultConfig()
			c.DepthThresholdPercent = uint64(rng.Intn(100) + 1)
			counts := []uint64{uint64(rng.Intn(63) + 1), uint64(rng.Intn(63) + 1)}
			p := seeded(t, c, 100, []int64{1, 2}, counts)
			r := trigger(t, p, event(1, 100))
			for i, s := range r.Strides {
				prob := new(big.Rat).SetFrac(new(big.Int).SetUint64(counts[i]), new(big.Int).SetUint64(counts[0]+counts[1]))
				q := new(big.Rat).Quo(prob, new(big.Rat).SetFrac64(int64(c.DepthThresholdPercent), 100))
				want := new(big.Int).Quo(q.Num(), q.Denom()).Uint64()
				if s.Depth != want {
					t.Fatal(s, want)
				}
			}
		}
	})
}

func TestMaximumSafeCounters(t *testing.T) {
	c := DefaultConfig()
	c.StrideCounterMax = math.MaxUint64 / 400
	p := seeded(t, c, 100, []int64{1, 2}, []uint64{c.StrideCounterMax, c.StrideCounterMax})
	r := observe(t, p, event(1, 101))
	if !r.Saturated {
		t.Fatal("large counter did not saturate", r)
	}
	result := trigger(t, p, event(2, 101))
	for _, s := range result.Strides {
		if s.Depth != 2 || s.Total != 2*c.StrideCounterMax {
			t.Fatal("large exact ratio overflow", s)
		}
	}
}
func TestLearningTriggerOrderingAndRobustness(t *testing.T) {
	t.Run("same_request_not_double_trained", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		e := event(2, 101)
		observe(t, p, e)
		before := snapshot(t, p, source)
		r := observe(t, p, e)
		if !r.Duplicate {
			t.Fatal(r)
		}
		trigger(t, p, e)
		trigger(t, p, e)
		if !reflect.DeepEqual(before, snapshot(t, p, source)) {
			t.Fatal("double learning")
		}
		if _, err := p.ObserveTLBMiss(e); err == nil {
			t.Fatal("accepted learning after same-event trigger")
		}
	})
	t.Run("duplicate_request_new_event", func(t *testing.T) {
		p := model(t, DefaultConfig())
		e := event(1, 100)
		observe(t, p, e)
		e.Sequence = 2
		r := observe(t, p, e)
		if !r.Duplicate || snapshot(t, p, source).Ways[0].Total != 0 {
			t.Fatal(r)
		}
		e.Sequence = 3
		e.VPN++
		if _, err := p.ObserveTLBMiss(e); err == nil {
			t.Fatal("reused request for different page")
		}
	})
	for name, edit := range map[string]func(*Event){
		"gpu0": func(e *Event) { e.GPU = 0 }, "gpu_over": func(e *Event) { e.GPU = 33 }, "cu_negative": func(e *Event) { e.CU = -1 }, "cu_over": func(e *Event) { e.CU = 64 },
		"pid": func(e *Event) { e.PID = 0 }, "id": func(e *Event) { e.RequestID = "" }, "sequence": func(e *Event) { e.Sequence = 0 },
		"vpn": func(e *Event) { e.VPN = math.MaxUint64 }, "time": func(e *Event) { e.TimeS = -1 }, "nan": func(e *Event) { e.TimeS = math.NaN() }, "inf": func(e *Event) { e.TimeS = math.Inf(1) },
	} {
		t.Run(name, func(t *testing.T) {
			p := model(t, DefaultConfig())
			e := event(1, 100)
			edit(&e)
			if _, err := p.ObserveTLBMiss(e); err == nil {
				t.Fatal("accepted malformed miss")
			}
			if _, err := p.TriggerPrediction(FaultTrigger{Event: e, Kind: Synthetic}); err == nil {
				t.Fatal("accepted malformed trigger")
			}
			if p.last != nil || len(p.contexts) != 0 || len(p.tables) != 0 {
				t.Fatal("invalid input modified state")
			}
		})
	}
	t.Run("ordering", func(t *testing.T) {
		p := model(t, DefaultConfig())
		e := event(2, 100)
		e.TimeS = 2
		observe(t, p, e)
		if _, err := p.ObserveTLBMiss(event(1, 101)); err == nil {
			t.Fatal("reordered")
		}
		e = event(3, 101)
		e.TimeS = 1
		if _, err := p.ObserveTLBMiss(e); err == nil {
			t.Fatal("time reversed")
		}
		e = event(2, 101)
		e.TimeS = 2
		if _, err := p.ObserveTLBMiss(e); err == nil {
			t.Fatal("changed same event")
		}
	})
	t.Run("context_bound", func(t *testing.T) {
		c := DefaultConfig()
		c.MaxContexts = 1
		p := model(t, c)
		observe(t, p, event(1, 100))
		e := event(2, 100)
		e.CU = 1
		if _, err := p.ObserveTLBMiss(e); err == nil {
			t.Fatal("unbounded contexts")
		}
		if len(p.seen) != 1 || len(p.contexts) != 1 {
			t.Fatal("failed admission mutated state")
		}
	})
	t.Run("ledger_bound", func(t *testing.T) {
		c := DefaultConfig()
		c.MaxObservedMisses = 1
		p := model(t, c)
		observe(t, p, event(1, 100))
		if _, err := p.ObserveTLBMiss(event(2, 101)); err == nil {
			t.Fatal("unbounded ledger")
		}
		if snapshot(t, p, source).Ways[0].LastVPN != 100 {
			t.Fatal("failed admission learned")
		}
	})
	t.Run("unsupported_genuine_fault", func(t *testing.T) {
		p := model(t, DefaultConfig())
		for _, k := range []TriggerKind{GenuineFarFault, "unknown"} {
			if _, err := p.TriggerPrediction(FaultTrigger{Event: event(1, 100), Kind: k}); err == nil {
				t.Fatal("invented fault support")
			}
		}
		if p.last != nil || len(p.tables) != 0 {
			t.Fatal("rejected source modified state")
		}
	})
}
func TestStateIsolationResetAndDeterminism(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    Source
	}{{"CU", Source{1, 1, 1}}, {"GPU", Source{2, 0, 1}}, {"process", Source{1, 0, 2}}} {
		t.Run(tc.name, func(t *testing.T) {
			p := model(t, DefaultConfig())
			observe(t, p, event(1, 100))
			observe(t, p, event(2, 101))
			e := event(3, 100)
			e.Source = tc.s
			observe(t, p, e)
			e = event(4, 116)
			e.Source = tc.s
			observe(t, p, e)
			if snapshot(t, p, source).Ways[0].Strides[0].Stride != 1 || snapshot(t, p, tc.s).Ways[0].Strides[0].Stride != 16 {
				t.Fatal("mixed state")
			}
		})
	}
	t.Run("process_reset_and_workload_reset", func(t *testing.T) {
		p := model(t, DefaultConfig())
		observe(t, p, event(1, 100))
		e := event(2, 100)
		e.PID = 2
		observe(t, p, e)
		p.ResetProcess(1)
		if _, ok := p.Snapshot(source); ok {
			t.Fatal("process survived reset")
		}
		if _, ok := p.Snapshot(e.Source); !ok {
			t.Fatal("unrelated process removed")
		}
		p.Reset()
		observe(t, p, event(1, 100))
		if snapshot(t, p, source).Ways[0].Total != 0 {
			t.Fatal("workload state survived")
		}
	})
	t.Run("repeated_identical_order", func(t *testing.T) {
		var reference []Prediction
		for run := 0; run < 5; run++ {
			p := model(t, DefaultConfig())
			var out []Prediction
			for n := uint64(1); n < 40; n++ {
				e := event(n, 100+n)
				observe(t, p, e)
				out = append(out, trigger(t, p, e))
			}
			if run == 0 {
				reference = out
			} else if !reflect.DeepEqual(reference, out) {
				t.Fatal("nondeterministic prediction output")
			}
		}
	})
	t.Run("race_safe_snapshots", func(t *testing.T) {
		p := model(t, DefaultConfig())
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 100; i++ {
					p.Snapshot(source)
				}
			}()
		}
		for n := uint64(1); n <= 100; n++ {
			observe(t, p, event(n, 100+n))
		}
		wg.Wait()
	})
}
