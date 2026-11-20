package pipeline

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

func newLookupFixture(t *testing.T) *counterFixture {
	p, err := mmp.New(mmp.DefaultConfig())
	check(t, err)
	ec := estimator.DefaultConfig()
	ec.Label = mmp.Tier1LocalLookups
	c, err := New(p, Config{Enabled: true, Monitoring: true}, ec, ppc.DefaultConfig(), nil)
	check(t, err)
	f := &counterFixture{c: c, pages: map[[2]uint64]vm.Page{}, bindings: map[[2]uint64]vm.MappingIdentity{}}
	f.x, err = NewLocalCounter(c, LocalCounterConfig{Enabled: true, IncludeMissesAndMerges: true, MaxRequests: 10000, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		k := [2]uint64{uint64(pid), va / 4096}
		p, ok := f.pages[k]
		return p, f.bindings[k], ok
	}})
	check(t, err)
	return f
}
func lookupRecord(f *counterFixture, s mmp.Source, vpn uint64, kind, root string) lt.Record {
	r := f.record(s, vpn, "tlb_hit", root, "vector")
	r.Type = kind
	if kind != "tlb_hit" {
		b := "bottom-" + root
		r.RelatedID = &b
		r.Class = "miss"
		if kind == "tlb_merge" {
			r.Class = "mshr-hit"
		}
	}
	return r
}
func TestP8VLookupPopulation(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.learn(t, s, 100)
	for i, kind := range []string{"tlb_miss", "tlb_merge", "tlb_hit", "tlb_merge"} {
		root := []string{"a", "b", "c", "d"}[i]
		check(t, f.x.Process(lookupRecord(f, s, 100, kind, root)))
		check(t, f.x.Process(f.record(s, 100, "demand_complete", root, "vector")))
		if i == 1 && f.x.Snapshot().Counted != 2 {
			t.Fatalf("completed local miss/merge roots not counted: %+v", f.x.Snapshot())
		}
	}
	if f.x.Snapshot().Counted != 4 {
		t.Fatalf("eligible completed local lookups dropped: %+v", f.x.Snapshot())
	}
	w, _ := f.c.MMP.Snapshot(s)
	if !w.Ways[0].AccessKnown || w.Ways[0].AccessCount != 4 {
		t.Fatal("threshold did not reach original MMAT", w)
	}
}

func TestP8VLookupDedupAndWrongSource(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.page(2, 100, 1)
	f.learn(t, s, 100)
	for _, kind := range []string{"tlb_hit", "tlb_miss", "tlb_merge"} {
		h := lookupRecord(f, s, 100, kind, kind)
		check(t, f.x.Process(h))
		duplicate := lookupRecord(f, s, 100, kind, kind)
		check(t, f.x.Process(duplicate))
		lower := lookupRecord(f, s, 100, "tlb_hit", kind)
		*lower.Level = "L2"
		check(t, f.x.Process(lower))
		wrong := f.record(mmp.Source{GPU: 1, CU: 0, PID: 2}, 100, "demand_complete", kind, "vector")
		check(t, f.x.Process(wrong))
		done := f.record(s, 100, "demand_complete", kind, "vector")
		check(t, f.x.Process(done))
		check(t, f.x.Process(done))
	}
	r := f.x.Snapshot()
	if r.Counted != 3 || r.Lookup.WrongSource != 3 || r.Duplicate != 6 || r.Pending != 0 {
		t.Fatal("root correlation consumed or duplicated another request", r)
	}
}

func TestP8VNoRetroactiveMonitorAndActualOwnerReport(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.page(1, 101, 1)
	check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_miss", "before-learning")))
	f.learn(t, s, 100)
	for i := 0; i < 15; i++ {
		root := fmt.Sprintf("merge-%d", i)
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_merge", root)))
		check(t, f.x.Process(f.record(s, 100, "demand_complete", root, "vector")))
	}
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "before-learning", "vector")))
	if f.x.Snapshot().Counted != 15 || f.x.Snapshot().Lookup.NoMonitor != 1 {
		t.Fatal("backfilled an old lookup or lost a valid merge", f.x.Snapshot())
	}
	w, _ := f.c.MMP.Snapshot(s)
	if w.Ways[0].AccessCount != 12 || f.c.Estimator.Snapshot().PendingUnits != 3 {
		t.Fatal("threshold/residual changed", w)
	}
	check(t, f.x.Process(lookupRecord(f, s, 101, "tlb_miss", "actual-write")))
	check(t, f.x.Process(f.record(s, 101, "demand_complete", "actual-write", "vector")))
	page, ok := f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 101})
	if !ok || page.Demands[1].Value == nil || *page.Demands[1].Value != 12 || page.Demands[1].Monitor.Token.VPN != 100 || page.Demands[1].Monitor.Label != mmp.Tier1LocalLookups {
		t.Fatal("owner evidence did not preserve original way/monitor provenance", page)
	}
	if _, ok = f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 102}); ok {
		t.Fatal("invented unseen page estimate")
	}
}

func TestP8VLookupNativeExclusions(t *testing.T) {
	for _, which := range []string{"no_completion", "remote", "invalid", "unmapped", "allocation", "mapping", "physical", "migrating", "no_lookup_proof", "no_completion_proof", "failed", "instruction", "scalar", "visibility_closed"} {
		t.Run(which, func(t *testing.T) {
			f := newLookupFixture(t)
			s := mmp.Source{GPU: 1, CU: 0, PID: 1}
			f.page(1, 100, 1)
			f.learn(t, s, 100)
			k := [2]uint64{1, 100}
			h := lookupRecord(f, s, 100, "tlb_miss", "root")
			if which == "remote" {
				p := f.pages[k]
				p.DeviceID = 2
				f.pages[k] = p
			}
			if which == "no_lookup_proof" {
				h.Mapping = nil
				h.SchemaVersion = 1 // Valid legacy record, without native proof.
			}
			if which == "instruction" || which == "scalar" {
				h.Path = which
				h.Component = h.CUName + map[string]string{"instruction": ".ToInstMem", "scalar": ".ToScalarMem"}[which]
			}
			open := true
			if which == "visibility_closed" {
				p := f.pages[k]
				p.Unified = true
				f.pages[k] = p
				f.x.cfg.UnifiedBinding = func(vm.Page, vm.MappingIdentity) bool { return open }
			}
			check(t, f.x.Process(h))
			if which == "no_completion" {
				if f.x.Snapshot().Counted != 0 {
					t.Fatal("counted before completion")
				}
				return
			}
			p, b := f.pages[k], f.bindings[k]
			switch which {
			case "invalid":
				p.Valid = false
			case "unmapped":
				delete(f.pages, k)
			case "allocation":
				b.Allocation++
			case "mapping":
				b.Version++
			case "physical":
				p.PAddr += 4096
			case "migrating":
				p.IsMigrating = true
			case "visibility_closed":
				open = false
			}
			if which != "unmapped" {
				f.pages[k] = p
			}
			f.bindings[k] = b
			done := f.record(s, 100, "demand_complete", "root", "vector")
			if which == "no_completion_proof" {
				done.Mapping = nil
				done.SchemaVersion = 1
			}
			if which == "failed" {
				fault := "write_permission"
				done.Class = "cu_memory_fault_retrieved"
				done.Fault = &fault
			}
			if which == "instruction" || which == "scalar" {
				done.Path = which
				done.Component = h.Component
			}
			check(t, f.x.Process(done))
			if f.x.Snapshot().Counted != 0 || f.c.Estimator.Snapshot().Admitted != 0 {
				t.Fatal("unproven/remote/failed access became local evidence", which, f.x.Snapshot())
			}
		})
	}
}

func TestP8VLookupMonitorGenerationAndSaturation(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.page(1, 101, 1)
	f.learn(t, s, 100)
	for i := 0; i < 270; i++ {
		root := fmt.Sprintf("valid-%d", i)
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_merge", root)))
		check(t, f.x.Process(f.record(s, 100, "demand_complete", root, "vector")))
	}
	w, _ := f.c.MMP.Snapshot(s)
	if w.Ways[0].AccessCount != 255 || f.c.Estimator.Snapshot().SaturationLost != 13 || f.c.Estimator.Snapshot().PendingUnits != 2 {
		t.Fatal("counter wrapped/decayed", w, f.c.Estimator.Snapshot())
	}
	check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_miss", "old-monitor")))
	f.n++
	_, err := f.c.Estimator.Bind(s, 0, 101, stamp("replace", f.n), mmp.PageLifetime{Allocation: 102, Mapping: 1})
	check(t, err)
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "old-monitor", "vector")))
	if f.x.Snapshot().Counted != 270 || f.x.Snapshot().Lookup.StaleMonitor != 1 {
		t.Fatal("old monitor response counted in new generation", f.x.Snapshot())
	}
}

func TestP8VNativeLookupLabelCannotDowngradeProof(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.learn(t, s, 100)
	owner := 1
	_, err := f.c.Estimator.Observe(estimator.Observation{Page: estimator.Page{PID: 1, GPU: 1, VPN: 100}, Origin: s, Cause: stamp("unproven", 2), Delta: 1, Owner: &owner, Label: mmp.Tier1LocalLookups})
	if err == nil {
		t.Fatal("expanded evidence accepted without native lifetime")
	}
	// Another CU's successful lookup does not borrow this CU's learned MMAT way.
	other := mmp.Source{GPU: 1, CU: 1, PID: 1}
	check(t, f.x.Process(lookupRecord(f, other, 100, "tlb_merge", "other-cu")))
	check(t, f.x.Process(f.record(other, 100, "demand_complete", "other-cu", "vector")))
	if f.x.Snapshot().Counted != 0 || f.x.Snapshot().Lookup.NoMonitor != 1 {
		t.Fatal("borrowed another CU's way")
	}
	// Three samples may not borrow the later fourth observation during prediction.
	for i := 0; i < 3; i++ {
		root := fmt.Sprintf("causal-%d", i)
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", root)))
		check(t, f.x.Process(f.record(s, 100, "demand_complete", root, "vector")))
	}
	f.n++
	h, err := f.c.Trigger(mmp.FaultTrigger{Event: ev(s, f.n, 101), Kind: mmp.Synthetic}, "")
	check(t, err)
	if h.Prediction.Initiating.EstimatedAccesses != nil {
		t.Fatal("future threshold leaked into current prediction")
	}
}

func TestP8VLookupSourcesRemainIsolated(t *testing.T) {
	f := newLookupFixture(t)
	f.page(1, 100, 1)
	f.page(2, 100, 2)
	sources := []mmp.Source{{GPU: 1, CU: 0, PID: 1}, {GPU: 1, CU: 1, PID: 1}, {GPU: 2, CU: 0, PID: 1}, {GPU: 2, CU: 0, PID: 2}}
	for _, s := range sources {
		f.learn(t, s, 100)
	}
	for j, s := range sources {
		for i := 0; i < 4; i++ {
			root := fmt.Sprintf("source-%d-%d", j, i)
			check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_merge", root)))
			check(t, f.x.Process(f.record(s, 100, "demand_complete", root, "vector")))
		}
	}
	for j, s := range sources {
		w, _ := f.c.MMP.Snapshot(s)
		if j == 2 {
			if w.Ways[0].AccessKnown {
				t.Fatal("remote GPU counted as local")
			}
		} else if !w.Ways[0].AccessKnown || w.Ways[0].AccessCount != 4 {
			t.Fatal("GPU/CU/PID count isolation", s, w)
		}
	}
	if f.x.Snapshot().Counted != 12 || f.c.Estimator.Snapshot().Samples != 3 {
		t.Fatal("local units incorrectly fanned out", f.x.Snapshot(), f.c.Estimator.Snapshot())
	}
}

func TestP8VLookupBoundAndConfiguration(t *testing.T) {
	f := newLookupFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.learn(t, s, 100)
	f.x.cfg.MaxRequests = 1
	check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_miss", "held")))
	if f.x.Process(lookupRecord(f, s, 100, "tlb_merge", "too-many")) == nil {
		t.Fatal("unbounded pending correlation")
	}
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "held", "vector")))
	check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_merge", "later")))
	if f.x.Process(f.record(s, 100, "demand_complete", "later", "vector")) == nil {
		t.Fatal("unbounded completion ledger")
	}
	if f.x.Snapshot().Counted != 1 {
		t.Fatal("exhaustion silently counted/dropped accesses", f.x.Snapshot())
	}
	cfg := f.x.cfg
	cfg.IncludeMissesAndMerges = false
	if _, err := NewLocalCounter(f.c, cfg); err == nil {
		t.Fatal("expanded label silently accepted as hit-only")
	}
	if err := f.x.Process(lt.Record{}); err == nil {
		t.Fatal("malformed event accepted")
	}
}
