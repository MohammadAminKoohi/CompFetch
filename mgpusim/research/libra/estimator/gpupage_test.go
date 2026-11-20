package estimator

import (
	"fmt"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"testing"
)

type gpuFixture struct {
	t *testing.T
	e *Estimator
	p *mmp.Predictor
	n uint64
}

func (f *gpuFixture) cause() mmp.Cause {
	f.n++
	return mmp.Cause{ID: fmt.Sprintf("native-fixture-%d", f.n), Sequence: f.n, TimeS: float64(f.n)}
}
func newGPUFixture(t *testing.T) *gpuFixture {
	p, e := mmp.New(mmp.DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	cfg := DefaultConfig()
	cfg.Label = mmp.NativeGPUPageLookups
	x, e := New(cfg, p)
	if e != nil {
		t.Fatal(e)
	}
	f := &gpuFixture{t: t, e: x, p: p}
	for cu := 0; cu < 3; cu++ {
		c := f.cause()
		_, e = p.ObserveTLBMiss(mmp.Event{Source: mmp.Source{GPU: 1, CU: cu, PID: 1}, VPN: 100, Sequence: c.Sequence, TimeS: c.TimeS, RequestID: c.ID})
		if e != nil {
			t.Fatal(e)
		}
	}
	return f
}
func (f *gpuFixture) bind(cu int) mmp.MonitorToken {
	t, e := f.e.Bind(mmp.Source{GPU: 1, CU: cu, PID: 1}, 0, 100, f.cause(), mmp.PageLifetime{Allocation: 10, Mapping: 1})
	if e != nil {
		f.t.Fatal(e)
	}
	return t
}
func (f *gpuFixture) observe(cu int, id string) Result {
	owner := 1
	r, e := f.e.Observe(Observation{LogicalID: id, Page: Page{PID: 1, GPU: 1, VPN: 100}, Origin: mmp.Source{GPU: 1, CU: cu, PID: 1}, Cause: f.cause(), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: 10, Mapping: 1}})
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func (f *gpuFixture) count(t mmp.MonitorToken) uint64 {
	v, _ := f.p.ReadAccessEstimate(t.Source, t.Way)
	if v == nil {
		f.t.Fatal("unknown subscriber estimate")
	}
	return *v
}
func (f *gpuFixture) drain() []Result {
	r, e := f.e.Drain(f.cause())
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func (f *gpuFixture) conservation() {
	s := f.e.Snapshot()
	if s.RoutedUnits != s.SampledUnits+s.PendingUnits+s.DroppedUnits+s.OverflowUnits || s.SampledUnits != s.AppliedDelta+s.SaturationLost {
		f.t.Fatal("subscriber conservation", s)
	}
	g := f.e.NativeGPUState()
	var pending uint64
	for _, r := range g.Registers {
		pending += r.Total - r.Reported
	}
	if g.Stats.Counted != g.Stats.Reports*4+g.Stats.DroppedUnits+pending {
		f.t.Fatal("hardware conservation", g)
	}
}
func TestP10NOneNativeRegisterMultipleSubscribers(t *testing.T) {
	f := newGPUFixture(t)
	a, b := f.bind(0), f.bind(1)
	for i := 0; i < 4; i++ {
		f.observe(i%3, fmt.Sprint(i))
	}
	r := f.drain()
	if len(r) != 2 || f.count(a) != 4 || f.count(b) != 4 {
		t.Fatal(r)
	}
	g := f.e.NativeGPUState()
	if len(g.Registers) != 1 || g.Stats.Counted != 4 || g.Stats.Reports != 1 || f.e.Snapshot().RoutedUnits != 8 {
		t.Fatal("double-counted hardware", g)
	}
	if r[0].GPUReport.Generation != r[1].GPUReport.Generation || r[0].GPUReport.Begin != 0 || r[0].GPUReport.End != 4 {
		t.Fatal("different physical reports")
	}
	f.conservation()
}
func TestP10NRegistrationRetryAndStaleGeneration(t *testing.T) {
	f := newGPUFixture(t)
	if f.observe(0, "before").Status != "ignored_unregistered_gpu_page" {
		t.Fatal("retro registration")
	}
	a := f.bind(0)
	if f.observe(0, "before").Status != "ignored_duplicate" {
		t.Fatal("retried pre-registration root backfilled")
	}
	f.observe(0, "a")
	f.observe(1, "b")
	gen := f.e.NativeGPUState().Registers[0].Generation
	if e := f.e.Retire(a, f.cause()); e != nil {
		t.Fatal(e)
	}
	if len(f.drain()) != 0 || f.p.MonitorValid(a) {
		t.Fatal("retired report survived")
	}
	b := f.bind(0)
	if b.Generation == a.Generation || f.e.NativeGPUState().Registers[0].Generation == gen {
		t.Fatal("register generation reused")
	}
	for i := 0; i < 4; i++ {
		f.observe(i%2, fmt.Sprint("new", i))
	}
	f.drain()
	if f.count(b) != 4 {
		t.Fatal("old residual leaked")
	}
	f.conservation()
}
func TestP10NDeferredDeliveryAndLateSubscriber(t *testing.T) {
	f := newGPUFixture(t)
	a := f.bind(0)
	f.observe(0, "0")
	f.observe(2, "1")
	b := f.bind(1)
	for i := 2; i < 10; i++ {
		f.observe(i%3, fmt.Sprint(i))
	}
	r := f.drain()
	if len(r) != 3 || f.count(a) != 8 || f.count(b) != 4 {
		t.Fatal("partial subscription backfilled", r)
	}
	if f.e.Snapshot().PendingUnits != 4 || f.e.Snapshot().DroppedUnits != 2 {
		t.Fatal("residual/discard accounting", f.e.Snapshot())
	}
	for _, x := range r {
		if x.GPUReport.InputThrough.Sequence > x.GPUReport.Delivery.Sequence || x.GPUReport.End-x.GPUReport.Begin != 4 {
			t.Fatal("future report")
		}
	}
	f.conservation()
}
func TestP10NSaturationAndRemoteExclusion(t *testing.T) {
	f := newGPUFixture(t)
	a := f.bind(0)
	for i := 0; i < 260; i++ {
		f.observe(i%3, fmt.Sprint(i))
	}
	f.drain()
	if f.count(a) != 255 || f.e.Snapshot().SaturationLost != 5 {
		t.Fatal("eight-bit saturation changed")
	}
	owner := 2
	c := f.cause()
	r, e := f.e.Observe(Observation{LogicalID: "remote", Page: Page{PID: 1, GPU: 1, VPN: 100}, Origin: a.Source, Cause: c, Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: 10, Mapping: 1}})
	if e != nil || r.Status != "ignored_remote" || f.e.NativeGPUState().Stats.Counted != 260 {
		t.Fatal("remote counted local", r, e)
	}
	if _, e = f.e.Sample(a, f.cause()); e == nil {
		t.Fatal("subscriber bypassed common hardware threshold")
	}
	f.conservation()
}

func TestP10NReportBackpressureDoesNotConsumeLookup(t *testing.T) {
	f := newGPUFixture(t)
	f.e.cfg.MaxPending = 4
	a := f.bind(0)
	for i := 0; i < 4; i++ {
		f.observe(0, fmt.Sprint(i))
	}
	owner := 1
	input := Observation{LogicalID: "held", Page: Page{PID: 1, GPU: 1, VPN: 100}, Origin: a.Source, Cause: f.cause(), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: 10, Mapping: 1}}
	if _, err := f.e.Observe(input); err == nil {
		t.Fatal("bound ignored")
	}
	f.drain()
	input.Cause = f.cause()
	r, err := f.e.Observe(input)
	if err != nil || r.Status != "admitted" {
		t.Fatal("backpressure consumed a genuine lookup", r, err)
	}
	if f.e.NativeGPUState().Stats.Counted != 5 {
		t.Fatal("held lookup lost")
	}
	f.conservation()
}
func TestP10NWorkloadResetClearsNativeCounterState(t *testing.T) {
	f := newGPUFixture(t)
	f.bind(0)
	f.observe(0, "a")
	f.observe(1, "b")
	if err := f.e.Reset(f.cause()); err != nil {
		t.Fatal(err)
	}
	g := f.e.NativeGPUState()
	if g.Stats.Counted != 0 || len(g.Registers) != 0 {
		t.Fatal("workload state leaked", g)
	}
	f.bind(0)
	f.observe(0, "a")
	f.conservation()
}

func TestP10NIndependentPageBirthMappingAndProcess(t *testing.T) {
	f := newGPUFixture(t)
	a := f.bind(0)
	c := f.cause()
	_, err := f.p.ObserveTLBMiss(mmp.Event{Source: mmp.Source{GPU: 1, CU: 1, PID: 1}, VPN: 1000, Sequence: c.Sequence, TimeS: c.TimeS, RequestID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.e.Bind(mmp.Source{GPU: 1, CU: 1, PID: 1}, 1, 1000, f.cause(), mmp.PageLifetime{Allocation: 20, Mapping: 2})
	if err != nil {
		t.Fatal(err)
	}
	owner := 1
	for i := 0; i < 4; i++ {
		f.observe(2, fmt.Sprint("A", i))
		_, err = f.e.Observe(Observation{LogicalID: fmt.Sprint("B", i), Page: Page{PID: 1, GPU: 1, VPN: 1000}, Origin: b.Source, Cause: f.cause(), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: 20, Mapping: 2}})
		if err != nil {
			t.Fatal(err)
		}
	}
	f.drain()
	if f.count(a) != 4 || f.count(b) != 4 || len(f.e.NativeGPUState().Registers) != 2 {
		t.Fatal("independent register leakage")
	}
	for i, life := range []mmp.PageLifetime{{Allocation: 11, Mapping: 1}, {Allocation: 10, Mapping: 2}} {
		r, err := f.e.Observe(Observation{LogicalID: fmt.Sprint("stale", i), Page: Page{PID: 1, GPU: 1, VPN: 100}, Origin: a.Source, Cause: f.cause(), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &life})
		if err != nil || r.Status != "ignored_unregistered_gpu_page" {
			t.Fatal(r, err)
		}
	}
	o := Observation{LogicalID: "wrongPID", Page: Page{PID: 2, GPU: 1, VPN: 100}, Origin: a.Source, Cause: f.cause(), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: 10, Mapping: 1}}
	if _, err = f.e.Observe(o); err == nil {
		t.Fatal("wrong process accepted")
	}
	f.conservation()
}
func TestP10NReplacementAndDeferredMaintenance(t *testing.T) {
	f := newGPUFixture(t)
	a, b := f.bind(0), f.bind(1)
	for i := 0; i < 6; i++ {
		f.observe(2, fmt.Sprint(i))
	}
	if err := f.e.Retire(a, f.cause()); err != nil {
		t.Fatal(err)
	}
	r := f.drain()
	if len(r) != 1 || r[0].Token == nil || *r[0].Token != b || f.count(b) != 4 {
		t.Fatal("retired subscriber received deferred report", r)
	}
	if err := f.e.Maintenance(f.cause(), false); err != nil {
		t.Fatal(err)
	}
	if f.count(b) != 2 {
		t.Fatal("original aging changed")
	}
	f.conservation()
	for i := 0; i < 4; i++ {
		f.observe(2, fmt.Sprint("after-age", i))
	}
	f.drain()
	if f.count(b) != 6 {
		t.Fatal("pre-age residual leaked")
	}
	f.conservation()
	if err := f.e.ResetProcess(1, f.cause()); err != nil {
		t.Fatal(err)
	}
	if len(f.e.NativeGPUState().Registers) != 0 || f.p.MonitorValid(b) {
		t.Fatal("process retirement left live register")
	}
	f.conservation()
}
func TestP10NConcurrentSubscriberReplacement(t *testing.T) {
	f := newGPUFixture(t)
	f.bind(0)
	f.bind(1)
	for i := 0; i < 4; i++ {
		f.observe(2, fmt.Sprint(i))
	}
	// MMP can replace a way before runtime drains its retained hardware report.
	if _, err := f.p.ReleaseMonitor(f.e.tokens()[0], f.cause(), mmp.NativeGPUPageLookups); err != nil {
		t.Fatal(err)
	}
	r := f.drain()
	if len(r) != 1 {
		t.Fatal("stale subscriber consumed report", r)
	}
	f.conservation()
}

func TestP10NLateOnlySubscriberRetainsReportIdentity(t *testing.T) {
	f := newGPUFixture(t)
	a := f.bind(0)
	f.observe(0, "a")
	f.observe(0, "b")
	b := f.bind(1)
	if err := f.e.Retire(a, f.cause()); err != nil {
		t.Fatal(err)
	}
	f.observe(2, "c")
	f.observe(2, "d")
	r := f.drain()
	if len(r) != 1 || r[0].Status != "reported_without_eligible_subscriber" || r[0].GPUReport == nil || r[0].GPUReport.End != 4 {
		t.Fatal("hardware report disappeared", r)
	}
	if v, _ := f.p.ReadAccessEstimate(b.Source, b.Way); v != nil {
		t.Fatal("partial window invented count")
	}
	f.conservation()
	for i := 0; i < 4; i++ {
		f.observe(2, fmt.Sprint("new", i))
	}
	f.drain()
	if f.count(b) != 4 {
		t.Fatal("late subscriber starved")
	}
	f.conservation()
}
