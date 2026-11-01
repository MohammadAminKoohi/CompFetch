package pipeline

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

type counterFixture struct {
	c        *Connection
	x        *LocalCounter
	pages    map[[2]uint64]vm.Page
	bindings map[[2]uint64]vm.MappingIdentity
	n        uint64
}

func newCounterFixture(t *testing.T) *counterFixture {
	p, err := mmp.New(mmp.DefaultConfig())
	check(t, err)
	ec := estimator.DefaultConfig()
	ec.Label = mmp.Tier1LocalTLB
	c, err := New(p, Config{Enabled: true, Monitoring: true}, ec, ppc.DefaultConfig(), nil)
	check(t, err)
	f := &counterFixture{c: c, pages: map[[2]uint64]vm.Page{}, bindings: map[[2]uint64]vm.MappingIdentity{}}
	f.x, err = NewLocalCounter(c, LocalCounterConfig{Enabled: true, MaxRequests: 1000, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		k := [2]uint64{uint64(pid), va / 4096}
		p, ok := f.pages[k]
		return p, f.bindings[k], ok
	}})
	check(t, err)
	return f
}
func (f *counterFixture) page(pid, vpn uint64, owner int) {
	k := [2]uint64{pid, vpn}
	f.pages[k] = vm.Page{PID: vm.PID(pid), VAddr: vpn * 4096, PAddr: (vpn + 100) * 4096, PageSize: 4096, DeviceID: uint64(owner), Valid: true}
	f.bindings[k] = vm.MappingIdentity{Allocation: vpn + 1, Version: 1}
}
func (f *counterFixture) learn(t *testing.T, s mmp.Source, vpn uint64) {
	f.n++
	_, err := f.c.Learn(ev(s, f.n, vpn))
	check(t, err)
}
func (f *counterFixture) record(s mmp.Source, vpn uint64, kind, root, path string) lt.Record {
	f.n++
	level := "L1"
	write := false
	b := f.bindings[[2]uint64{s.PID, vpn}]
	r := lt.Record{SchemaVersion: 3, EventID: f.n, GPU: s.GPU, CU: s.CU, CUName: fmt.Sprintf("GPU[%d].SA[%d].CU[%d]", s.GPU, s.CU/4, s.CU%4), PID: uint32(s.PID), RequestID: root, RootID: root, VA: vpn * 4096, VPN: vpn, PageBytes: 4096, Type: kind, Class: "hit", Path: path, Write: &write, Component: "fixture.L1TLB", Mapping: &b}
	if kind == "tlb_hit" {
		r.Level = &level
	} else {
		r.Class = "cu_memory_response_retrieved"
		r.Component = r.CUName + ".ToVectorMem"
	}
	return r
}
func (f *counterFixture) hit(t *testing.T, s mmp.Source, vpn uint64) {
	root := fmt.Sprintf("real-fixture-request-%d", f.n)
	check(t, f.x.Process(f.record(s, vpn, "tlb_hit", root, "vector")))
	check(t, f.x.Process(f.record(s, vpn, "demand_complete", root, "vector")))
}

func TestP8QRemoteFirstLocalRebindThresholdAndRetention(t *testing.T) {
	f := newCounterFixture(t)
	s := mmp.Source{GPU: 2, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.page(1, 101, 2)
	f.page(1, 102, 2)
	f.learn(t, s, 100)
	before, _ := f.c.MMP.Snapshot(s)
	f.hit(t, s, 100)
	state, _ := f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessKnown || f.x.Snapshot().Counted != 0 {
		t.Fatal("remote access became a local estimate")
	}
	for i := 0; i < 4; i++ {
		f.hit(t, s, 101)
	}
	state, _ = f.c.MMP.Snapshot(s)
	w := state.Ways[0]
	if !w.AccessKnown || w.AccessCount != 4 || *w.MonitoringVPN != 101 || w.LastVPN != before.Ways[0].LastVPN || !reflect.DeepEqual(w.Strides, before.Ways[0].Strides) {
		t.Fatalf("rebind damaged learning/count: %+v", w)
	}
	if f.c.Estimator.Snapshot().Samples != 1 || f.x.Snapshot().Rebound != 1 {
		t.Fatal("threshold not applied exactly once")
	}
	for i := 0; i < 3; i++ {
		f.hit(t, s, 101)
	}
	f.hit(t, s, 102) // A valid resident monitor must not rotate to another local page.
	state, _ = f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessCount != 4 || *state.Ways[0].MonitoringVPN != 101 || f.c.Estimator.Snapshot().PendingUnits != 3 {
		t.Fatal("residual/monitor retention changed")
	}
	f.learn(t, s, 103) // New miss must retain the monitor's native lifetime and count.
	state, _ = f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessCount != 4 || *state.Ways[0].MonitoringVPN != 101 {
		t.Fatal("Ensure erased acquired native lifetime")
	}
	f.hit(t, s, 101)
	if f.c.Estimator.Snapshot().Samples != 2 {
		t.Fatal("second exact threshold missing")
	}
}

func TestP8QCounterExclusionsAndLifetimeReuse(t *testing.T) {
	f := newCounterFixture(t)
	s := mmp.Source{GPU: 2, CU: 0, PID: 1}
	f.page(1, 100, 2)
	f.learn(t, s, 100)
	// A completed request without an observed successful L1 hit is excluded.
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "miss-only", "vector")))
	h := f.record(s, 100, "tlb_hit", "L2-only", "vector")
	*h.Level = "L2"
	check(t, f.x.Process(h))
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "L2-only", "vector")))
	h = f.record(s, 100, "tlb_hit", "instruction", "instruction")
	check(t, f.x.Process(h))
	// A hit without completion (failed/superseded request) never counts.
	check(t, f.x.Process(f.record(s, 100, "tlb_hit", "no-response", "vector")))
	if f.c.Estimator.Snapshot().Samples != 0 || f.x.Snapshot().Counted != 0 {
		t.Fatal("excluded attempt counted")
	}
	for i := 0; i < 4; i++ {
		f.hit(t, s, 100)
	}
	state, _ := f.c.MMP.Snapshot(s)
	if !state.Ways[0].AccessKnown {
		t.Fatal("valid count missing")
	}
	var old mmp.MonitorToken
	for token := range f.x.leases {
		old = token
	}
	// Record an in-flight hit, then recycle the allocation before its response.
	check(t, f.x.Process(f.record(s, 100, "tlb_hit", "old-allocation", "vector")))
	k := [2]uint64{1, 100}
	b := f.bindings[k]
	b.Allocation++
	f.bindings[k] = b
	check(t, f.x.Process(f.record(s, 100, "demand_complete", "old-allocation", "vector")))
	state, _ = f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessKnown || f.c.MMP.MonitorValid(old) || f.x.Snapshot().Stale != 1 {
		t.Fatal("allocation reuse retained old count")
	}
	f.n++
	r, err := f.c.Estimator.Sample(old, stamp("stale-notification", f.n))
	check(t, err)
	if r.Status != "ignored_stale" {
		t.Fatal(r)
	}
	for i := 0; i < 4; i++ {
		f.hit(t, s, 100)
	}
	for token := range f.x.leases {
		if token.Generation <= old.Generation || token.Allocation != b.Allocation {
			t.Fatal("lifetime ABA")
		}
	}
	// An ownership change invalidates the live estimate before another trigger.
	p := f.pages[k]
	p.DeviceID = 1
	f.pages[k] = p
	check(t, f.x.Process(f.record(s, 100, "tlb_hit", "remote-now", "vector")))
	state, _ = f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessKnown {
		t.Fatal("owner change retained known count")
	}
}

func TestP8QCounterSourceIsolationAndCausalTrigger(t *testing.T) {
	f := newCounterFixture(t)
	s := mmp.Source{GPU: 2, CU: 0, PID: 1}
	otherCU := mmp.Source{GPU: 2, CU: 1, PID: 1}
	otherPID := mmp.Source{GPU: 2, CU: 0, PID: 2}
	otherGPU := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 2)
	f.page(2, 100, 2)
	for _, source := range []mmp.Source{s, otherCU, otherPID, otherGPU} {
		f.learn(t, source, 100)
	}
	for i := 0; i < 3; i++ {
		f.hit(t, s, 100)
	}
	f.n++
	early, err := f.c.Trigger(mmp.FaultTrigger{Event: ev(s, f.n, 101), Kind: mmp.Synthetic}, "")
	check(t, err)
	if early.Prediction.Initiating.EstimatedAccesses != nil {
		t.Fatal("future fourth count leaked")
	}
	f.hit(t, s, 100)
	f.n++
	late, err := f.c.Trigger(mmp.FaultTrigger{Event: ev(s, f.n, 102), Kind: mmp.Synthetic}, "")
	check(t, err)
	if late.Prediction.Initiating.EstimatedAccesses == nil || *late.Prediction.Initiating.EstimatedAccesses != 4 || late.Prediction.Initiating.EstimateEvidence.Label != mmp.Tier1LocalTLB {
		t.Fatal("actual estimator→MMAT→Prediction count lost")
	}
	for _, source := range []mmp.Source{otherCU, otherPID, otherGPU} {
		state, _ := f.c.MMP.Snapshot(source)
		if state.Ways[0].AccessKnown {
			t.Fatal("borrowed another source's count")
		}
	}
	check(t, f.c.PPC.InvalidateMonitor(late.Prediction.Initiating.EstimateEvidence.Token, stamp("retire-for-ppc", f.n)))
	page, _ := f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 102})
	if page.Demands[2].Value != nil {
		t.Fatal("PPC retained a retired estimate")
	}
}

func TestP8QCounterDisabledAndMalformed(t *testing.T) {
	x, err := NewLocalCounter(nil, LocalCounterConfig{})
	check(t, err)
	if x != nil {
		t.Fatal("OFF allocated state")
	}
	f := newCounterFixture(t)
	if err = f.x.Process(lt.Record{}); err == nil {
		t.Fatal("malformed event accepted")
	}
}

func TestP8QLongResidentMonitorContinuesCounting(t *testing.T) {
	f := newCounterFixture(t)
	s := mmp.Source{GPU: 2, CU: 0, PID: 1}
	f.page(1, 100, 2)
	f.learn(t, s, 100)
	for i := 0; i < 4; i++ {
		f.hit(t, s, 100)
	}
	for vpn := uint64(101); vpn < 800; vpn++ {
		f.learn(t, s, vpn)
	}
	for i := 0; i < 4; i++ {
		f.hit(t, s, 100)
	}
	state, _ := f.c.MMP.Snapshot(s)
	if state.Ways[0].AccessCount != 8 || state.Ways[0].LastVPN != 799 || *state.Ways[0].MonitoringVPN != 100 {
		t.Fatal("resident monitor stopped counting after sequential progression", state.Ways[0])
	}
}

func TestP8QOwnerReportRemainsSeparateAndCausal(t *testing.T) {
	f := newCounterFixture(t)
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	f.page(1, 100, 1)
	f.page(1, 101, 1)
	f.learn(t, s, 100)
	for i := 0; i < 4; i++ {
		f.hit(t, s, 100)
	}
	f.hit(t, s, 101) // A real owner-local access, not an MMP trigger.
	page, ok := f.c.PPC.Snapshot(ppc.PageKey{PID: 1, VPN: 101})
	if !ok || page.Demands[1].Value == nil || *page.Demands[1].Value != 4 || page.Demands[2].Value != nil || f.c.PPC.SnapshotStats().Batches != 0 {
		t.Fatal("owner report forged trigger/requester evidence", page)
	}
	proof := page.Demands[1].Monitor
	f.n++
	cause := stamp("repeat-owner-report", f.n)
	check(t, f.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: 1, VPN: 101}, s, 4, proof, cause))
	check(t, f.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: 1, VPN: 101}, s, 4, proof, cause))
	if f.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: 1, VPN: 101}, s, 8, proof, cause) == nil {
		t.Fatal("conflicting owner report accepted")
	}
	future := *proof
	future.Cause.Sequence = f.n + 10
	if f.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: 1, VPN: 101}, s, 4, &future, stamp("future-report", f.n)) == nil {
		t.Fatal("future owner evidence accepted")
	}
	if f.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: 1, VPN: 102}, s, 4, proof, stamp("unseen-owner-report", f.n)) == nil {
		t.Fatal("unseen owner fabricated")
	}
}
