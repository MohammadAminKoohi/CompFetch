package pipeline

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"testing"
)

func newGPUCounterFixture(t *testing.T) *counterFixture {
	p, e := mmp.New(mmp.DefaultConfig())
	check(t, e)
	ec := estimator.DefaultConfig()
	ec.Label = mmp.NativeGPUPageLookups
	c, e := New(p, DefaultConfig(), ec, ppc.DefaultConfig(), nil)
	check(t, e)
	f := &counterFixture{c: c, pages: map[[2]uint64]vm.Page{}, bindings: map[[2]uint64]vm.MappingIdentity{}}
	f.x, e = NewLocalCounter(c, LocalCounterConfig{GPUPage: true, IncludeMissesAndMerges: true, Enabled: true, MaxRequests: 10000, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		k := [2]uint64{uint64(pid), va / 4096}
		p, ok := f.pages[k]
		return p, f.bindings[k], ok
	}})
	check(t, e)
	return f
}

func TestP10OLargeCounterRecordingCapacity(t *testing.T) {
	f := newGPUCounterFixture(t)
	cfg := f.x.cfg
	cfg.MaxRequests = 3200000
	x, err := NewLocalCounter(f.c, cfg)
	check(t, err)
	if len(x.completed) != 0 || len(x.hits) != 0 || x.Snapshot().Counted != 0 {
		t.Fatal("recording capacity created observations")
	}
	cfg.MaxRequests = 4000001
	if _, err := NewLocalCounter(f.c, cfg); err == nil {
		t.Fatal("unbounded counter recording accepted")
	}
}

func TestP10NOwnerBridgeDoesNotRepublishUnchangedEvidence(t *testing.T) {
	f := newGPUCounterFixture(t)
	a := mmp.Source{GPU: 1, CU: 0, PID: 1}
	b := a
	b.CU = 1
	f.page(1, 100, 1)
	f.learn(t, a, 100)
	for i := 0; i < 300; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", fmt.Sprint(i))))
	}
	if f.x.Snapshot().LocalReports != 64 {
		t.Fatal("identical saturated owner information repeatedly submitted", f.x.Snapshot().LocalReports)
	}
	if f.c.Estimator.NativeGPUState().Stats.Counted != 300 || f.c.Estimator.NativeGPUState().Stats.Reports != 75 {
		t.Fatal("owner dedup removed actual GPU observations/reports")
	}
}

// Failing-first contract: one GPU-page register sees accepted lookups from two
// CUs, even when only CU0 has selected a representative MMAT monitor.
func TestP10NGPUPageLookupPopulation(t *testing.T) {
	f := newGPUCounterFixture(t)
	a := mmp.Source{GPU: 1, CU: 0, PID: 1}
	b := mmp.Source{GPU: 1, CU: 1, PID: 1}
	f.page(1, 100, 1)
	f.learn(t, a, 100)
	for i, s := range []mmp.Source{a, b, a, b} {
		root := []string{"a", "b", "c", "d"}[i]
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", root)))
	}
	// At the fourth actual lookup, before any memory completion, one threshold
	// report should update CU0's selected MMAT way. This is not a sum of reports.
	v, _ := f.c.MMP.Snapshot(a)
	if !v.Ways[0].AccessKnown || v.Ways[0].AccessCount != 4 {
		t.Fatal("GPU-page lookup evidence missing", v.Ways[0])
	}
}

func TestP10NScalarVectorRetryAndMigrationLifetime(t *testing.T) {
	f := newGPUCounterFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.learn(t, s, 100)
	a := lookupRecord(f, s, 100, "tlb_miss", "original")
	a.Path = "scalar"
	check(t, f.x.Process(a))
	retry := f.record(s, 100, "demand_access", "retry", "scalar")
	retry.Class = "coalesced_cu_request"
	retry.RetryOf = &a.RootID
	retry.Component = retry.CUName + ".ToScalarMem"
	check(t, f.x.Process(retry))
	b := lookupRecord(f, s, 100, "tlb_hit", "retry")
	b.Path = "scalar"
	check(t, f.x.Process(b))
	for i := 0; i < 3; i++ {
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", fmt.Sprint(i))))
	}
	if f.x.Snapshot().Counted != 4 || f.x.Snapshot().Duplicate != 1 {
		t.Fatal("retry duplicated lookup", f.x.Snapshot())
	}
	inst := lookupRecord(f, s, 100, "tlb_hit", "instruction")
	inst.Path = "instruction"
	check(t, f.x.Process(inst))
	// A stale trace binding must not match a new authoritative mapping/birth.
	old := lookupRecord(f, s, 100, "tlb_hit", "stale")
	f.bindings[[2]uint64{1, 100}] = vm.MappingIdentity{Allocation: 200, Version: 2}
	check(t, f.x.Process(old))
	if f.x.Snapshot().Counted != 4 || len(f.c.Estimator.NativeGPUState().Registers) != 0 {
		t.Fatal("old mapping survived", f.x.Snapshot())
	}
	for i := 0; i < 4; i++ {
		check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", fmt.Sprint("new", i))))
	}
	p, _ := f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 100})
	if p.Demands[1].Monitor.Token.Allocation != 200 || p.Demands[1].Monitor.Token.Mapping != 2 {
		t.Fatal("old owner evidence survived reuse", p)
	}
	if f.x.Snapshot().Counted != 8 {
		t.Fatal("new lifetime did not count")
	}
	// Ownership becomes remote: a valid mapping is not local evidence.
	page := f.pages[[2]uint64{1, 100}]
	page.DeviceID = 2
	f.pages[[2]uint64{1, 100}] = page
	f.bindings[[2]uint64{1, 100}] = vm.MappingIdentity{Allocation: 200, Version: 3}
	check(t, f.x.Process(lookupRecord(f, s, 100, "tlb_hit", "remote")))
	if f.x.Snapshot().Counted != 8 || len(f.c.Estimator.NativeGPUState().Registers) != 0 {
		t.Fatal("remote count after movement")
	}
}

func TestP10NGPUOwnerReportWithUnknownObserverWay(t *testing.T) {
	f := newGPUCounterFixture(t)
	a := mmp.Source{GPU: 1, CU: 0, PID: 1}
	b := mmp.Source{GPU: 1, CU: 1, PID: 1}
	f.page(1, 100, 1)
	f.page(1, 101, 1)
	f.learn(t, a, 100)
	f.learn(t, b, 101)
	check(t, f.x.Process(lookupRecord(f, a, 100, "tlb_hit", "A0")))
	check(t, f.x.Process(lookupRecord(f, b, 101, "tlb_hit", "B0")))
	for i := 0; i < 3; i++ {
		check(t, f.x.Process(lookupRecord(f, b, 100, "tlb_hit", fmt.Sprint("A", i+1))))
	}
	if v, _ := f.c.MMP.ReadAccessEstimate(b, 0); v != nil {
		t.Fatal("B subscriber was fabricated")
	}
	s, _ := f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 100})
	if s.Owner == nil || s.Demands[1].Value == nil || *s.Demands[1].Value != 4 {
		t.Fatal("real shared GPU-page owner report stranded behind unrelated unknown observer way", s)
	}
	if s.Demands[1].Monitor.Token.CU != 0 {
		t.Fatal("observer borrowed subscriber identity")
	}
}
