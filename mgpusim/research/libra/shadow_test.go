package libra

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	"github.com/sarchlab/mgpusim/v3/research/libra/shadow"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

type p7Fixture struct {
	*fixture
	live                 *shadow.Live
	collector            *lt.Collector
	cfg                  replay.ShadowConfig
	trace, frames, audit bytes.Buffer
	engineEvents         uint64
	active               bool
	callbacks            uint64
}
type p7Writer struct {
	f *p7Fixture
	w io.Writer
}

func (w p7Writer) Write(b []byte) (int, error) {
	if !w.f.active {
		return 0, fmt.Errorf("shadow audit produced outside live engine event")
	}
	return w.w.Write(b)
}

func p7New(t *testing.T, n int, unified bool, mode string, edit func(*replay.ShadowConfig), provider func(*p7Fixture, string, lt.Record) ([]replay.Operation, error)) *p7Fixture {
	x := &p7Fixture{fixture: newFixtureGPUs(t, unified, n)}
	ids := make([]int, n)
	for i := range ids {
		ids[i] = i + 1
	}
	x.cfg = replay.DefaultShadowConfig(ids)
	if mode == "diagnostic" {
		x.cfg.Mode = "controlled_diagnostic"
		x.cfg.Trace.TriggerMode = traceadapter.SyntheticFirstMiss
	}
	if edit != nil {
		edit(&x.cfg)
	}
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosBeforeEvent {
			x.active = true
			x.engineEvents++
		}
		if h.Pos == sim.HookPosAfterEvent {
			x.active = false
		}
	}})
	var err error
	if mode == "trace" {
		x.collector, err = lt.Attach(x.p, lt.Config{Enabled: true, MaxRecords: 100000, MaxLinks: 1000000, Writer: &x.trace})
	} else {
		x.live, err = shadow.Attach(x.p, shadow.Config{Enabled: mode != "off", Runtime: x.cfg, MaxLinks: 1000000, Trace: &x.trace, Frames: &x.frames, Audit: p7Writer{x, &x.audit}, Context: context.Background(), Provider: func(stage string, r lt.Record) ([]replay.Operation, error) {
			if !x.active || r.Time != float64(x.p.Engine.CurrentTime()) {
				return nil, fmt.Errorf("not an authentic live-time callback")
			}
			x.callbacks++
			if provider != nil {
				return provider(x, stage, r)
			}
			return nil, nil
		}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return x
}
func (x *p7Fixture) read(gpu, unit int, addr driver.Ptr, off uint64) {
	op := p3Issue(x.fixture, gpu, unit, addr, off, x.now()+1)
	x.run()
	x.verifyOp(op)
}
func (x *p7Fixture) finish(t *testing.T) shadow.Result {
	t.Helper()
	x.end()
	x.r.Final = x.snapshot()
	x.r.Metrics["final_simulated_ns"] = x.now()
	out := x.live.Finish()
	if x.collector != nil {
		s, e := x.collector.Finish()
		if e != nil || !s.Complete {
			t.Fatal(s, e)
		}
	}
	if out.Enabled {
		if !out.Complete {
			t.Fatalf("incomplete live capture: %+v", out)
		}
		var audit bytes.Buffer
		s, e := replay.ReplayShadow(context.Background(), x.cfg, bytes.NewReader(x.trace.Bytes()), bytes.NewReader(x.frames.Bytes()), func(a pipeline.Audit) error { return json.NewEncoder(&audit).Encode(a) })
		if e != nil || !reflect.DeepEqual(s, out.State) || !bytes.Equal(audit.Bytes(), x.audit.Bytes()) {
			t.Fatalf("exact P6 parity failed: %v\n%+v\n%+v", e, s, out.State)
		}
		if x.callbacks == 0 {
			t.Fatal("offline-only adapter: no live callbacks")
		}
	}
	if path := os.Getenv("LIBRA_P7_OUT"); path != "" {
		dir := filepath.Join(path, strings.ReplaceAll(t.Name(), "/", "_"))
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for name, b := range map[string][]byte{"trace.jsonl": x.trace.Bytes(), "frames.jsonl": x.frames.Bytes(), "audit.jsonl": x.audit.Bytes()} {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
				t.Fatal(err)
			}
		}
		for name, v := range map[string]interface{}{"shadow.json": out, "physical.json": x.r, "config.json": x.cfg, "parity.json": map[string]interface{}{"equal": true, "enabled": out.Enabled, "engine_events": x.engineEvents, "callbacks": x.callbacks, "end_ns": x.now()}} {
			b, _ := json.MarshalIndent(v, "", "  ")
			if err := os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if out.Enabled {
			a, _ := replay.Hash(filepath.Join(dir, "trace.jsonl"))
			b, _ := replay.Hash(filepath.Join(dir, "frames.jsonl"))
			m := replay.ShadowManifest{Version: 1, Complete: true, Config: x.cfg, TraceSHA256: a, FrameSHA256: b, State: out.State}
			v, _ := json.MarshalIndent(m, "", "  ")
			_ = os.WriteFile(filepath.Join(dir, "capture.json"), v, 0644)
			if _, err := replay.VerifyShadowFiles(context.Background(), filepath.Join(dir, "capture.json"), filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "frames.jsonl"), nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out
}
func p7Records(t *testing.T, x *p7Fixture) []lt.Record {
	t.Helper()
	var out []lt.Record
	if e := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error { out = append(out, r); return nil }); e != nil {
		t.Fatal(e)
	}
	return out
}
func p7Handoffs(t *testing.T, x *p7Fixture) []pipeline.Handoff {
	t.Helper()
	var out []pipeline.Handoff
	d := json.NewDecoder(bytes.NewReader(x.audit.Bytes()))
	for d.More() {
		var a struct {
			Kind string
			Data json.RawMessage
		}
		if e := d.Decode(&a); e != nil {
			t.Fatal(e)
		}
		if a.Kind == "handoff" {
			var h pipeline.Handoff
			if e := json.Unmarshal(a.Data, &h); e != nil {
				t.Fatal(e)
			}
			out = append(out, h)
		}
	}
	return out
}

func TestP7S01S17Noninterference(t *testing.T) {
	var base string
	for _, mode := range []string{"off", "trace", "native", "diagnostic"} {
		t.Run(mode, func(t *testing.T) {
			x := p7New(t, 2, false, mode, nil, nil)
			x.read(2, 0, x.addr, 0)
			x.read(2, 0, x.addr, 64)
			r := x.finish(t)
			page := x.snapshot().Page
			page.PID = 0
			data := []interface{}{page, x.now(), x.engineEvents, len(x.events(0, isRemote)), len(x.events(0, isMigration)), len(x.events(0, isPull)), x.r.Metrics}
			b, _ := json.Marshal(data)
			if base == "" {
				base = string(b)
			} else if base != string(b) {
				t.Fatalf("simulator behavior changed: %s vs %s", base, b)
			}
			if mode == "off" && (x.callbacks != 0 || r.Enabled || x.live != nil) {
				t.Fatal("OFF attached shadow")
			}
			if mode == "trace" && x.callbacks != 0 {
				t.Fatal("trace-only invoked pipeline")
			}
		})
	}
}
func TestP7S02S03Classification(t *testing.T) {
	for _, kind := range []string{"cached", "lower_hit", "merge"} {
		t.Run(kind, func(t *testing.T) {
			x := p7New(t, 2, false, "native", nil, nil)
			if kind == "merge" {
				a := p3Issue(x.fixture, 1, 0, x.addr, 0, x.now()+1)
				b := p3Issue(x.fixture, 1, 1, x.addr, 64, x.now()+1)
				x.run()
				x.verifyOp(a)
				x.verifyOp(b)
			} else {
				x.read(1, 0, x.addr, 0)
				unit := 0
				if kind == "lower_hit" {
					unit = 1
				}
				x.read(1, unit, x.addr, 64)
			}
			r := x.finish(t)
			if r.State.Trace.Learned != 1 || r.State.Trace.OfferedTriggers != 0 {
				t.Fatal(r.State.Trace)
			}
			l1hit, l2hit, merge := 0, 0, 0
			for _, v := range p7Records(t, x) {
				if v.Type == "tlb_miss" && v.Level != nil && *v.Level == "L2" {
					if v.GPU != 1 || v.CU != 0 || v.PID != uint32(x.pid) || v.VPN != uint64(x.addr)/4096 || v.RootID == v.RequestID || v.RelatedID == nil {
						t.Fatal(v)
					}
				}
				if v.Type == "tlb_hit" && *v.Level == "L1" {
					l1hit++
				}
				if v.Type == "tlb_hit" && *v.Level == "L2" {
					l2hit++
				}
				if v.Type == "tlb_merge" && *v.Level == "L2" {
					merge++
				}
			}
			if kind == "cached" && l1hit != 1 || kind == "lower_hit" && l2hit != 1 || kind == "merge" && merge != 1 {
				t.Fatal(l1hit, l2hit, merge)
			}
		})
	}
}
func TestP7S06StockTrigger(t *testing.T) {
	x := p7New(t, 2, true, "native", nil, nil)
	from := len(x.r.Events)
	op := x.access(2, 0, pattern(1)[:64], false)
	x.validateMigration(from, pattern(1), op)
	r := x.finish(t)
	if r.State.Trace.StockTriggerEvents != 1 || r.State.Trace.OfferedTriggers != 1 || r.State.Trace.Learned != 1 {
		t.Fatal(r.State.Trace)
	}
	h := p7Handoffs(t, x)
	if len(h) != 1 || h[0].Prediction.Kind != mmp.StockMigration || h[0].Prediction.GPU != 2 || h[0].Prediction.CU != 0 {
		t.Fatal(h)
	}
}
func TestP7S07S08S15LiveHandoffUnknownParity(t *testing.T) {
	x := p7New(t, 2, false, "diagnostic", nil, nil)
	x.read(2, 0, x.addr, 0)
	r := x.finish(t)
	h := p7Handoffs(t, x)
	if len(h) != 1 || h[0].Prediction.Kind != mmp.Synthetic || h[0].Prediction.Initiating.EstimatedAccesses != nil || h[0].Batch == nil || h[0].Batch.Entries[0].Action != "defer" || r.State.PPC.Proposals != 0 || r.State.PPC.Confirmed != 0 {
		t.Fatal(h, r.State.PPC)
	}
	for _, v := range p7Records(t, x) {
		if v.Type == "migration_trigger" || v.Type == "far_fault" {
			t.Fatal("fabricated native trigger")
		}
	}
}
func TestP7S13DirtyBaselineMigration(t *testing.T) {
	var previous []interface{}
	for _, mode := range []string{"off", "native"} {
		t.Run(mode, func(t *testing.T) {
			x := p7New(t, 2, true, mode, nil, nil)
			p := pattern(7)
			for off := 0; off < 4096; off += 64 {
				x.access(1, uint64(off), p[off:off+64], true)
			}
			from := len(x.r.Events)
			op := x.access(2, 0, p[:64], false)
			x.readPage(2, p)
			x.validateMigration(from, p, op)
			r := x.finish(t)
			// The OFF/OFF probe independently reproduces migration control time
			// variation (4614/4660 ns). Compare exact functional/traffic invariants;
			// retain each raw time instead of imposing false determinism here.
			t.Logf("mode=%s end_ns=%.0f migration_control_ns=%v", mode, x.now(), x.r.Metrics["migration_full_control_ns"])
			d := []interface{}{len(x.events(from, isMigration)), x.r.Metrics["migration_copy_bytes"], x.snapshot().Page.PAddr, x.snapshot().Page.DeviceID, len(x.events(from, isRemote)), sha256.Sum256(p)}
			if previous == nil {
				previous = d
			} else if !reflect.DeepEqual(previous, d) {
				t.Fatalf("dirty behavior changed: %+v %+v", previous, d)
			}
			if mode == "native" && (r.State.PPC.Confirmed != 0 || r.State.Trace.StockTriggerEvents != 1) {
				t.Fatal(r.State)
			}
		})
	}
}
func TestP7S14RemoteTwoFourGPUs(t *testing.T) {
	for _, n := range []int{2, 4} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			var base []interface{}
			for _, mode := range []string{"off", "diagnostic"} {
				t.Run(mode, func(t *testing.T) {
					x := p7New(t, n, false, mode, nil, nil)
					for gpu := 2; gpu <= n; gpu++ {
						x.read(gpu, 0, x.addr, uint64((gpu-2)*64))
					}
					x.finish(t)
					p := x.snapshot().Page
					if p != x.r.Initial.Page {
						t.Fatal("remote mapping moved page")
					}
					d := []interface{}{p.PAddr, p.DeviceID, len(x.events(0, isRemote)), len(x.events(0, isMigration)), len(x.r.Operations)}
					if base == nil {
						base = d
					} else if !reflect.DeepEqual(base, d) {
						t.Fatal(base, d)
					}
					if len(x.events(0, isRemote)) != n-1 {
						t.Fatal("missing remote demand")
					}
				})
			}
		})
	}
}

// An observation probe, not a timing-equality requirement: Phase 2R already
// recorded a 38 ns migration control variation without shadow instrumentation.
func TestP7MigrationTimingProbe(t *testing.T) {
	for _, mode := range []string{"off", "native"} {
		for i := 0; i < 5; i++ {
			t.Run(fmt.Sprintf("%s-%d", mode, i), func(t *testing.T) {
				x := p7New(t, 2, true, mode, nil, nil)
				p := pattern(7)
				for off := 0; off < 4096; off += 64 {
					x.access(1, uint64(off), p[off:off+64], true)
				}
				from := len(x.r.Events)
				op := x.access(2, 0, p[:64], false)
				x.readPage(2, p)
				x.validateMigration(from, p, op)
				x.finish(t)
				t.Logf("mode=%s end_ns=%.0f migration_control_ns=%v stages=%v", mode, x.now(), x.r.Metrics["migration_full_control_ns"], x.r.Metrics["protocol_stage_ns"])
			})
		}
	}
}

func p7Alloc(x *p7Fixture, gpu, pages int) driver.Ptr {
	x.p.Driver.SelectGPU(x.ctx, gpu)
	a := x.p.Driver.AllocateMemory(x.ctx, uint64(pages)*4096)
	b := bytes.Repeat(pattern(1), pages)
	q := x.p.Driver.CreateCommandQueue(x.ctx)
	x.p.Driver.EnqueueMemCopyH2D(q, a, b)
	x.p.Driver.TickLater(x.p.Engine.CurrentTime())
	x.run()
	return a
}
func p7Cause(r lt.Record, kind string) mmp.Cause {
	return mmp.Cause{ID: fmt.Sprintf("diagnostic:%d:%s", r.EventID, kind), Sequence: r.EventID, TimeS: r.Time}
}
func p7Owner(x *p7Fixture, r lt.Record) replay.Operation {
	s := x.p.Driver.InspectMemory(x.ctx, driver.Ptr(r.VA))
	var owner *int
	if s.Found && uint32(s.Page.PID) == r.PID && s.Page.Valid && !s.Page.IsMigrating && !s.MigrationActive {
		v := int(s.Page.DeviceID)
		owner = &v
	}
	c := p7Cause(r, "serial_owner")
	return replay.Operation{Origin: "live_serial_snapshot", Stage: "before", Kind: "owner", Cause: c, Owner: &ppc.Ownership{Page: ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}, Owner: owner, Cause: c, Evidence: "serial_driver_InspectMemory_at_callback"}}
}
func p7Lifecycle(r lt.Record, stage, kind string) replay.Operation {
	return replay.Operation{Origin: "shadow_lifecycle", Stage: stage, Kind: kind, Cause: p7Cause(r, kind)}
}

func TestP7S04IsolationAndDedup(t *testing.T) {
	x := p7New(t, 2, false, "diagnostic", nil, func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		if stage == "after" && r.Type == "demand_access" && r.GPU == 2 && r.CU == 1 {
			return []replay.Operation{p7Trigger(r, stage)}, nil
		}
		return nil, nil
	})
	a := p3Issue(x.fixture, 1, 0, x.addr, 0, x.now()+1)
	b := p3Issue(x.fixture, 1, 1, x.addr, 64, x.now()+1)
	x.run()
	x.verifyOp(a)
	x.verifyOp(b)
	x.read(2, 0, x.addr, 128)
	x.read(2, 1, x.addr, 192)
	r := x.finish(t)
	if r.State.Trace.Learned != 2 || len(r.State.MMAT) != 2 || r.State.MMAT[0].Source.GPU != 1 || r.State.MMAT[1].Source.GPU != 2 {
		t.Fatal(r.State)
	}
	h := p7Handoffs(t, x)
	if len(h) != 3 || !h[2].Prediction.Suppressed || h[2].Prediction.CU != 1 || !h[2].Batch.Suppressed {
		t.Fatal("cross-CU trigger dedup failed", h)
	}
	cus := map[string]bool{}
	for _, v := range p7Records(t, x) {
		if v.Type == "demand_access" {
			cus[fmt.Sprintf("%d:%d", v.GPU, v.CU)] = true
		}
	}
	if len(cus) != 4 {
		t.Fatal("lost actual originating CU", cus)
	}
	// Merged and lower-hit CU1 accesses must NOT fabricate MMAT contexts.
	for _, v := range r.State.MMAT {
		if v.Source.CU != 0 {
			t.Fatal(v)
		}
	}
}

func TestP7S05LiveStrideGoldens(t *testing.T) {
	for _, stride := range []int{1, 16, -4} {
		t.Run(fmt.Sprint(stride), func(t *testing.T) {
			x := p7New(t, 2, false, "diagnostic", nil, nil)
			a := p7Alloc(x, 1, 81)
			start := 0
			if stride < 0 {
				start = 64
			}
			for i := 0; i < 5; i++ {
				x.read(1, 0, a+driver.Ptr((start+i*stride)*4096), 0)
			}
			x.finish(t)
			gold, e := mmp.New(mmp.DefaultConfig())
			if e != nil {
				t.Fatal(e)
			}
			var expected []mmp.Prediction
			for _, r := range p7Records(t, x) {
				if r.Type == "tlb_miss" && r.Level != nil && *r.Level == "L2" {
					v := mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}
					if _, e = gold.ObserveTLBMiss(v); e != nil {
						t.Fatal(e)
					}
					p, e := gold.TriggerPrediction(mmp.FaultTrigger{Event: v, Kind: mmp.Synthetic})
					if e != nil {
						t.Fatal(e)
					}
					expected = append(expected, p)
				}
			}
			h := p7Handoffs(t, x)
			if len(h) != 5 {
				t.Fatal(h)
			}
			for i := range h {
				if !reflect.DeepEqual(h[i].Prediction, expected[i]) {
					t.Fatal("actual live prediction differs from standalone", h[i], expected[i])
				}
			}
			last := h[4].Prediction
			if len(last.Candidates) == 0 {
				t.Fatal("no learned stride")
			}
			for _, v := range last.Strides {
				if v.Count > 0 && v.Stride != int64(stride) {
					t.Fatal(last)
				}
			}
		})
	}
}

func TestP7S09LocalProxyGenerations(t *testing.T) {
	clear := false
	x := p7New(t, 2, false, "diagnostic", func(c *replay.ShadowConfig) { c.Proxy = true; c.Estimator.Label = mmp.Tier1DemandProxy }, func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		if clear && stage == "before" {
			clear = false
			o := p7Lifecycle(r, stage, "maintenance")
			o.Epoch = 1
			o.ClearMonitors = true
			o.ClearTriggers = true
			return []replay.Operation{o}, nil
		}
		return nil, nil
	})
	a := p7Alloc(x, 1, 2)
	x.read(1, 0, x.addr, 0)
	for i := 0; i < 6; i++ {
		x.read(1, 0, x.addr, 0)
	} // threshold4 + residual2
	x.read(2, 0, x.addr, 64) // remote evidence excluded
	x.read(1, 0, a, 0)       // next real miss predicts from count4, without backfill
	h := p7Handoffs(t, x)
	p := h[len(h)-1].Prediction
	if p.Initiating.EstimatedAccesses == nil || *p.Initiating.EstimatedAccesses != 4 || p.Initiating.EstimateEvidence == nil || p.Initiating.EstimateEvidence.Label != mmp.Tier1DemandProxy || len(p.Candidates) == 0 {
		t.Fatal(p)
	}
	for _, v := range p.Candidates {
		if v.EstimatedAccesses == nil || *v.EstimatedAccesses != 4 || !reflect.DeepEqual(v.EstimateEvidence, p.Initiating.EstimateEvidence) {
			t.Fatal(v)
		}
	}
	oldGeneration := p.Initiating.EstimateEvidence.Token.Generation
	st := x.live.State().Estimator
	if st.AppliedDelta != 4 || st.PendingUnits != 2 || st.Remote != 1 || st.UnknownOwner == 0 {
		t.Fatal(st)
	}
	clear = true
	x.read(1, 0, a+4096, 0)
	r := x.finish(t)
	if r.State.Estimator.DroppedUnits != 2 || r.State.MMAT[0].Ways[0].AccessKnown {
		t.Fatal(r.State)
	}
	// The acquired replacement monitor has a strictly newer actual token.
	d := json.NewDecoder(bytes.NewReader(x.audit.Bytes()))
	var newest uint64
	for d.More() {
		var v struct {
			Kind string
			Data json.RawMessage
		}
		if e := d.Decode(&v); e != nil {
			t.Fatal(e)
		}
		if v.Kind == "monitor" {
			var token mmp.MonitorToken
			_ = json.Unmarshal(v.Data, &token)
			if token.Generation > newest {
				newest = token.Generation
			}
		}
	}
	if newest <= oldGeneration {
		t.Fatal("monitor generation reused", newest, oldGeneration)
	}
}

func TestP7S10SharedPageActualPrediction(t *testing.T) {
	for _, n := range []int{2, 4} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			monitored := map[int]uint64{}
			x := p7New(t, n, false, "diagnostic", func(c *replay.ShadowConfig) {
				c.PPC.Costs = &ppc.Costs{Remote: ppc.Duration{Value: 370, Unit: "ns"}, Migration: ppc.Duration{Value: 4648, Unit: "ns"}, Evidence: "synthetic_shadow_equation_fixture"}
			}, func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
				var ops []replay.Operation
				if stage == "before" {
					// Explicitly nonexecuted cancel lets four-GPU argmax see both reports.
					if r.Type == "demand_access" && r.GPU == 2 && r.VPN == uint64(x.addr)/4096 && n == 4 {
						for _, v := range x.live.State().Pages {
							if v.Page.VPN == r.VPN && v.Pending != nil {
								d := v.Pending
								o := p7Lifecycle(r, stage, "outcome")
								o.Outcome = &ppc.Outcome{DecisionID: d.ID, Page: v.Page, Cause: o.Cause, Status: "cancel", From: *d.From, To: d.To, Evidence: "shadow_nonexecuted"}
								ops = append(ops, o)
							}
						}
					}
					ops = append(ops, p7Owner(x, r))
					for gpu := 1; r.EventID == 1 && gpu <= n; gpu++ {
						c := p7Cause(r, fmt.Sprintf("synthetic_capacity%d", gpu))
						free := uint64(4)
						can := true
						ops = append(ops, replay.Operation{Origin: "synthetic_fixture", Stage: stage, Kind: "capacity", Cause: c, Capacity: &ppc.Capacity{GPU: gpu, FreePages: &free, CanMap: &can, Cause: c, Evidence: "synthetic_shadow_capacity_not_allocator"}})
					}
				}
				if stage == "after_learning" {
					if _, ok := monitored[r.GPU]; !ok {
						monitored[r.GPU] = r.VPN
						delta := uint64(28)
						if r.GPU == 1 {
							delta = 4
						}
						c := p7Cause(r, "synthetic_threshold")
						owner := r.GPU
						ops = append(ops, replay.Operation{Origin: "synthetic_fixture", Stage: stage, Kind: "observe", Cause: c, Observation: &estimator.Observation{Page: estimator.Page{PID: uint64(r.PID), GPU: r.GPU, VPN: r.VPN}, Origin: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Cause: c, Delta: delta, Owner: &owner, Label: mmp.SyntheticThreshold}})
					}
				}
				return ops, nil
			})
			local2 := p7Alloc(x, 2, 1)
			var local3 driver.Ptr
			if n == 4 {
				local3 = p7Alloc(x, 3, 1)
			}
			x.read(1, 0, x.addr, 0)
			x.read(2, 0, local2, 0)
			if n == 4 {
				x.read(3, 0, local3, 0)
				x.read(3, 0, x.addr, 64)
			}
			x.read(2, 0, x.addr, 128)
			r := x.finish(t)
			h := p7Handoffs(t, x)
			last := h[len(h)-1]
			if last.Prediction.Initiating.EstimatedAccesses == nil || *last.Prediction.Initiating.EstimatedAccesses != 28 || last.Prediction.Initiating.EstimateEvidence == nil || last.Batch == nil {
				t.Fatal(last)
			}
			d := last.Batch.Entries[0]
			if d.Action != ppc.Migrate || d.To != 2 || d.From == nil || *d.From != 1 || d.Benefit != "8880" || *d.UsedRequesterEstimate != 28 {
				t.Fatal("Equation2/tie path incorrect", d)
			}
			if x.snapshot().Page != x.r.Initial.Page || len(x.events(0, isMigration)) != 0 || r.State.PPC.Confirmed != 0 || r.State.PPC.Pending == 0 {
				t.Fatal("shadow executed physical action", r.State.PPC)
			}
			if n == 4 && r.State.PPC.Cancelled != 1 {
				t.Fatal(r.State.PPC)
			}
			if len(last.Prediction.Candidates) == 0 {
				t.Fatal("actual counted candidates never reached PPC")
			}
		})
	}
}

func p7Trigger(r lt.Record, stage string) replay.Operation {
	c := p7Cause(r, "synthetic_trigger")
	return replay.Operation{Origin: "synthetic_fixture", Stage: stage, Kind: "trigger", Cause: c, Trigger: &mmp.FaultTrigger{Event: mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}, Kind: mmp.Synthetic}}
}
func p7Known(extra func(*p7Fixture, string, lt.Record) ([]replay.Operation, error)) func(*p7Fixture, string, lt.Record) ([]replay.Operation, error) {
	monitored := map[int]bool{}
	return func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		var ops []replay.Operation
		if stage == "before" {
			ops = append(ops, p7Owner(x, r))
			if r.EventID == 1 {
				for gpu := 1; gpu <= 2; gpu++ {
					c := p7Cause(r, fmt.Sprintf("known_capacity%d", gpu))
					n := uint64(4)
					yes := true
					ops = append(ops, replay.Operation{Origin: "synthetic_fixture", Stage: stage, Kind: "capacity", Cause: c, Capacity: &ppc.Capacity{GPU: gpu, FreePages: &n, CanMap: &yes, Cause: c, Evidence: "synthetic_capacity_fixture"}})
				}
			}
		}
		if stage == "after_learning" && !monitored[r.GPU] {
			monitored[r.GPU] = true
			delta := uint64(28)
			if r.GPU == 1 {
				delta = 4
			}
			c := p7Cause(r, "known_synthetic_count")
			owner := r.GPU
			ops = append(ops, replay.Operation{Origin: "synthetic_fixture", Stage: stage, Kind: "observe", Cause: c, Observation: &estimator.Observation{Page: estimator.Page{PID: uint64(r.PID), GPU: r.GPU, VPN: r.VPN}, Origin: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Cause: c, Delta: delta, Owner: &owner, Label: mmp.SyntheticThreshold}})
		}
		if extra != nil {
			v, e := extra(x, stage, r)
			if e != nil {
				return nil, e
			}
			ops = append(ops, v...)
		}
		return ops, nil
	}
}
func TestP7S11PendingMaintenanceRetry(t *testing.T) {
	visits := 0
	var old *ppc.Decision
	x := p7New(t, 2, false, "diagnostic", func(c *replay.ShadowConfig) {
		c.PPC.Costs = ppc.Tier1DiagnosticCosts()
		c.PPC.DecayShift = 0
		c.Estimator.AgeShift = 0
	}, p7Known(func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		if r.GPU != 2 || r.VPN != uint64(x.addr)/4096 {
			return nil, nil
		}
		var ops []replay.Operation
		if stage == "after" && r.Type == "tlb_miss" && r.Level != nil && *r.Level == "L2" {
			return []replay.Operation{p7Trigger(r, stage)}, nil
		} // exact latest trigger retry
		if stage == "before" && r.Type == "demand_access" {
			visits++
			if visits >= 2 {
				m := p7Lifecycle(r, stage, "maintenance")
				m.Epoch = uint64(visits - 1)
				m.ClearTriggers = true
				ops = append(ops, m)
			}
			if visits == 3 {
				for _, p := range x.live.State().Pages {
					if p.Page.VPN == r.VPN && p.Pending != nil {
						v := *p.Pending
						old = &v
						o := p7Lifecycle(r, stage, "outcome")
						o.Outcome = &ppc.Outcome{DecisionID: v.ID, Page: p.Page, Cause: o.Cause, Status: "timeout", From: *v.From, To: v.To, Evidence: "shadow_nonexecuted"}
						ops = append(ops, o)
						resume := p7Lifecycle(r, stage, "resume")
						page := p.Page // Go 1.20 range variables are reused.
						resume.Page = &page
						ops = append(ops, resume)
					}
				}
			}
			if visits == 4 && old != nil {
				o := p7Lifecycle(r, stage, "outcome")
				o.Outcome = &ppc.Outcome{DecisionID: old.ID, Page: old.Request.Page, Cause: o.Cause, Status: "timeout", From: *old.From, To: old.To, Evidence: "shadow_nonexecuted"}
				ops = append(ops, o)
			}
		}
		if stage == "after" && r.Type == "demand_access" && visits == 2 {
			ops = append(ops, p7Trigger(r, stage))
		}
		return ops, nil
	}))
	a := p7Alloc(x, 2, 1)
	x.read(1, 0, x.addr, 0)
	x.read(2, 0, a, 0)
	for i := 0; i < 4; i++ {
		x.read(2, 0, x.addr, uint64(i*64))
	}
	r := x.finish(t)
	s := r.State.PPC
	if s.Pending != 1 || s.TimedOut != 1 || s.StaleOutcomes != 1 || s.Resumed != 1 || s.Confirmed != 0 || s.SuppressedBatches != 1 || s.Waiting != 0 {
		t.Fatal(s)
	}
	if old == nil {
		t.Fatal("no original proposal")
	}
	for _, v := range r.State.Pages {
		if v.Page.VPN == uint64(x.addr)/4096 {
			if v.Pending == nil || v.Pending.ID == old.ID || *v.Owner != 1 {
				t.Fatal(v)
			}
		}
	}
	if x.snapshot().Page != x.r.Initial.Page || len(x.events(0, isMigration)) != 0 {
		t.Fatal("logical lifecycle moved real memory")
	}
}
func TestP7S12ProcessAndWorkloadReset(t *testing.T) {
	reset := ""
	x := p7New(t, 2, false, "diagnostic", func(c *replay.ShadowConfig) { c.Proxy = true; c.Estimator.Label = mmp.Tier1DemandProxy }, func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		if reset != "" && stage == "before" {
			o := p7Lifecycle(r, stage, reset)
			o.PID = uint64(r.PID)
			reset = ""
			return []replay.Operation{o}, nil
		}
		return nil, nil
	})
	a := p7Alloc(x, 1, 3)
	x.read(1, 0, x.addr, 0)
	for i := 0; i < 4; i++ {
		x.read(1, 0, x.addr, 0)
	}
	before := x.live.State()
	if before.Estimator.AppliedDelta != 4 {
		t.Fatal(before)
	}
	reset = "reset_process"
	x.read(1, 0, a, 0)
	middle := x.live.State()
	if middle.Incarnations[uint64(x.pid)] != 2 || len(middle.MMAT) != 1 || middle.MMAT[0].Ways[0].AccessKnown || len(middle.Pages) != 1 || middle.Pages[0].Page.VPN != uint64(a)/4096 || middle.PPC.Pending != 0 {
		t.Fatal("same-PID lifetime leaked", middle)
	}
	reset = "reset"
	x.read(1, 0, a+4096, 0)
	r := x.finish(t)
	if r.State.Incarnations[uint64(x.pid)] != 3 || r.State.Estimator.AppliedDelta != 0 || r.State.MMAT[0].Ways[0].AccessKnown || len(r.State.Pages) != 1 {
		t.Fatal(r.State)
	}
	// Native demand roots/PID remain authentic across the explicit logical boundaries.
	for _, v := range p7Records(t, x) {
		if v.PID != uint32(x.pid) {
			t.Fatal(v)
		}
	}
}

type p7FailWriter struct{}

func (p7FailWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("injected sink failure") }
func TestP7S16IncompletePreservesSimulation(t *testing.T) {
	for _, kind := range []string{"records", "audit_limit", "provider", "trace_writer", "frame_writer", "audit_writer", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, false)
			cfg := replay.DefaultShadowConfig([]int{1, 2})
			cfg.Mode = "controlled_diagnostic"
			cfg.Trace.TriggerMode = traceadapter.SyntheticFirstMiss
			if kind == "records" {
				cfg.Trace.MaxRecords = 2
			}
			if kind == "audit_limit" {
				cfg.MaxAudit = 1
			}
			var tr, fr, au bytes.Buffer
			var tw, fw, aw io.Writer = &tr, &fr, &au
			if kind == "trace_writer" {
				tw = p7FailWriter{}
			}
			if kind == "frame_writer" {
				fw = p7FailWriter{}
			}
			if kind == "audit_writer" {
				aw = p7FailWriter{}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel" {
				cancel()
			}
			l, e := shadow.Attach(f.p, shadow.Config{Enabled: true, Runtime: cfg, MaxLinks: 100000, Trace: tw, Frames: fw, Audit: aw, Context: ctx, Provider: func(string, lt.Record) ([]replay.Operation, error) {
				if kind == "provider" {
					return nil, fmt.Errorf("diagnostic unavailable")
				}
				return nil, nil
			}})
			if e != nil {
				t.Fatal(e)
			}
			f.access(2, 0, pattern(1)[:64], false)
			f.end()
			f.r.Final = f.snapshot()
			f.r.Metrics["final_simulated_ns"] = f.now()
			r := l.Finish()
			if r.Complete || !r.Trace.Truncated || f.snapshot().Page != f.r.Initial.Page || len(f.events(0, isMigration)) != 0 || len(f.events(0, isRemote)) != 1 {
				t.Fatal("observer failure changed simulation or hid incompleteness", r)
			}
			if kind != "records" && r.Error == "" {
				t.Fatal("missing error", r)
			}
			if path := os.Getenv("LIBRA_P7_OUT"); path != "" {
				dir := filepath.Join(path, strings.ReplaceAll(t.Name(), "/", "_"))
				_ = os.MkdirAll(dir, 0755)
				for name, v := range map[string]interface{}{"shadow.json": r, "physical.json": f.r} {
					b, _ := json.MarshalIndent(v, "", "  ")
					_ = os.WriteFile(filepath.Join(dir, name), b, 0644)
				}
			}
		})
	}
}

func TestP7S12TwoActualFIRKernels(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithLog2PageSize(12).Build()
	cfg := replay.DefaultShadowConfig([]int{1, 2})
	cfg.Mode = "controlled_diagnostic"
	cfg.Trace.TriggerMode = traceadapter.SyntheticFirstMiss
	var tr, fr, au bytes.Buffer
	var reset atomic.Bool
	l, e := shadow.Attach(p, shadow.Config{Enabled: true, Runtime: cfg, MaxLinks: 1000000, Trace: &tr, Frames: &fr, Audit: &au, Context: context.Background(), Provider: func(stage string, r lt.Record) ([]replay.Operation, error) {
		if stage == "before" && reset.CompareAndSwap(true, false) {
			o := p7Lifecycle(r, stage, "reset_process")
			o.PID = uint64(r.PID)
			return []replay.Operation{o}, nil
		}
		return nil, nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	b := fir.NewBenchmark(p.Driver)
	b.Length = 1024
	b.SelectGPU([]int{1, 2})
	p.Driver.Run()
	b.Run()
	first := p.Engine.CurrentTime()
	b.Verify()
	firstVerified := p.Engine.CurrentTime()
	reset.Store(true)
	b.Run()
	second := p.Engine.CurrentTime()
	b.Verify()
	end := p.Engine.CurrentTime()
	p.Driver.Terminate()
	p.Engine.Finished()
	if e = p.Engine.Run(); e != nil {
		t.Fatal(e)
	}
	r := l.Finish()
	if !r.Complete || reset.Load() {
		t.Fatal(r)
	}
	if len(r.State.Incarnations) != 1 {
		t.Fatal(r.State.Incarnations)
	}
	for _, n := range r.State.Incarnations {
		if n != 2 {
			t.Fatal("PID incarnation not advanced")
		}
	}
	var replayAudit bytes.Buffer
	s, e := replay.ReplayShadow(context.Background(), cfg, bytes.NewReader(tr.Bytes()), bytes.NewReader(fr.Bytes()), func(a pipeline.Audit) error { return json.NewEncoder(&replayAudit).Encode(a) })
	if e != nil || !reflect.DeepEqual(s, r.State) || !bytes.Equal(replayAudit.Bytes(), au.Bytes()) {
		t.Fatal("two-kernel/reset parity", e)
	}
	if r.State.Trace.Learned < 11 || r.State.PPC.Confirmed != 0 {
		t.Fatal(r.State)
	}
	if path := os.Getenv("LIBRA_P7_OUT"); path != "" {
		dir := filepath.Join(path, t.Name())
		if e = os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		for name, data := range map[string][]byte{"trace.jsonl": tr.Bytes(), "frames.jsonl": fr.Bytes(), "audit.jsonl": au.Bytes()} {
			if e = os.WriteFile(filepath.Join(dir, name), data, 0644); e != nil {
				t.Fatal(e)
			}
		}
		for name, data := range map[string]interface{}{"shadow.json": r, "times.json": map[string]float64{"first_workload_end_ns": float64(first) * 1e9, "first_verified_ns": float64(firstVerified) * 1e9, "second_workload_end_ns": float64(second) * 1e9, "final_ns": float64(end) * 1e9}} {
			v, _ := json.MarshalIndent(data, "", "  ")
			if e = os.WriteFile(filepath.Join(dir, name), v, 0644); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestP7PendingOwnerUnknownAtTrigger(t *testing.T) {
	seen := false
	x := p7New(t, 2, true, "native", nil, func(x *p7Fixture, stage string, r lt.Record) ([]replay.Operation, error) {
		if stage == "after" && r.Type == "migration_trigger" {
			seen = true
			for _, p := range x.live.State().Pages {
				if p.Page.VPN == r.VPN && p.Owner != nil {
					return nil, fmt.Errorf("unsafe owner evidence retained during migration admission")
				}
			}
		}
		return nil, nil
	})
	x.read(1, 0, x.addr, 0)
	x.read(2, 0, x.addr, 64)
	r := x.live.Finish()
	if !seen || !r.Complete {
		t.Fatalf("pending owner not invalidated: %+v", r)
	}
	x.finish(t)
}
