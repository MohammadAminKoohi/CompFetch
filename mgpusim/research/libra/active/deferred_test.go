package active

import (
	"bytes"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"testing"
)

// Controlled composition/protocol fixture. Explicit synthetic local samples and
// triggers exercise the ORIGINAL MMP/estimator/PPC, never a fabricated decision.
// Native PTE operations use actual MMU queues/ports. Real ISA experiments are separate.
type deferFixture struct {
	t             *testing.T
	p             *runner.Platform
	c             *pipeline.Connection
	x             *Executor
	ctx           *driver.Context
	pages         []driver.Ptr
	train         []driver.Ptr
	seq           uint64
	audit, policy bytes.Buffer
}

func (f *deferFixture) check(e error) {
	f.t.Helper()
	if e != nil {
		f.t.Fatal(e)
	}
}
func (f *deferFixture) cause() mmp.Cause {
	f.seq++
	if f.x != nil {
		f.x.last.EventID = f.seq
	}
	return mmp.Cause{ID: fmt.Sprintf("controlled-%d", f.seq), Sequence: f.seq, TimeS: float64(f.p.Engine.CurrentTime())}
}
func deferredFixture(t *testing.T, register bool, observationBudget ...int) *deferFixture {
	f := &deferFixture{t: t, p: runner.MakeR9NanoBuilder().WithNumGPU(4).Build()}
	d := f.p.Driver
	f.ctx = d.Init()
	for i := 0; i < 2; i++ {
		f.pages = append(f.pages, d.AllocateUnifiedMemory(f.ctx, 4096))
	}
	for g := 1; g <= 4; g++ {
		d.SelectGPU(f.ctx, g)
		f.train = append(f.train, d.AllocateMemory(f.ctx, 4096))
	}
	cfg := vm.DefaultDemandVisibilityConfig(4)
	cfg.UnifiedEpochs = true
	f.check(f.p.EnableDemandVisibility(cfg))
	f.check(f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)))
	if register {
		for _, a := range f.pages {
			_, e := f.p.DemandVisibility.RegisterPage(f.ctx.ProcessID(), uint64(a), true)
			f.check(e)
		}
	}
	pred, e := mmp.New(mmp.DefaultConfig())
	f.check(e)
	ec := estimator.DefaultConfig()
	ec.GPUs = []int{1, 2, 3, 4}
	pc := ppc.DefaultConfig()
	pc.GPUs = ec.GPUs
	pc.Costs = ppc.Tier1DiagnosticCosts()
	f.c, e = pipeline.New(pred, pipeline.DefaultConfig(), ec, pc, nil)
	f.check(e)
	maxObservations := 1000
	if len(observationBudget) > 0 {
		maxObservations = observationBudget[0]
	}
	f.x, e = Attach(f.p, f.c, Config{Enabled: true, PID: f.ctx.ProcessID(), MaxActions: 64, MaxObservations: maxObservations, Audit: &f.audit})
	f.check(e)
	for g := 1; g <= 4; g++ {
		n, ok := d.AvailablePages(g)
		if !ok {
			t.Fatal("unknown native capacity")
		}
		can := true
		f.check(f.c.Capacity(ppc.Capacity{GPU: g, FreePages: &n, CanMap: &can, Cause: f.cause(), Evidence: "actual controlled native capacity"}))
	}
	for _, a := range append(append([]driver.Ptr{}, f.pages...), f.train...) {
		p, b, ok := d.InspectBinding(f.ctx.ProcessID(), uint64(a))
		if !ok {
			t.Fatal("missing native page")
		}
		f.check(f.c.RecordNativePage(p, b, f.cause()))
	}
	for g := 1; g <= 4; g++ {
		src := mmp.Source{GPU: g, CU: 0, PID: uint64(f.ctx.ProcessID())}
		v := f.cause()
		_, e := f.c.Learn(mmp.Event{Source: src, Sequence: v.Sequence, TimeS: v.TimeS, RequestID: v.ID, VPN: uint64(f.train[g-1]) / 4096})
		f.check(e)
		_, e = f.c.Observe(estimator.Observation{Page: estimator.Page{PID: src.PID, GPU: g, VPN: uint64(f.train[g-1]) / 4096}, Origin: src, Cause: f.cause(), Delta: 8, Owner: &g, Label: mmp.SyntheticThreshold})
		f.check(e)
	}
	for _, a := range f.pages {
		f.trigger(1, a)
	} // existing owner estimates; no physical action
	return f
}
func (f *deferFixture) trigger(g int, a driver.Ptr) pipeline.Handoff {
	v := f.cause()
	f.x.seen[v.ID] = observedOrigin{PID: uint32(f.ctx.ProcessID()), GPU: g, CU: 0}
	f.x.last = lt.Record{EventID: v.Sequence}
	h, e := f.c.Trigger(mmp.FaultTrigger{Kind: mmp.Synthetic, Event: mmp.Event{Source: mmp.Source{GPU: g, CU: 0, PID: uint64(f.ctx.ProcessID())}, Sequence: v.Sequence, TimeS: v.TimeS, RequestID: v.ID, VPN: uint64(a) / 4096}}, "")
	f.check(e)
	return h
}
func (f *deferFixture) run() {
	f.t.Helper()
	f.check(f.x.RunChecked())
}
func TestP10DMappingCompletionResumesOriginalFIFO(t *testing.T) {
	f := deferredFixture(t, true)
	a, b := f.pages[0], f.pages[1]
	first := f.trigger(2, a)
	f.check(f.c.PPCMaintenance(1, f.cause(), true)) // existing explicit maintenance; pending FIFO survives
	f.trigger(2, a)                                 // same requester, valid new controlled prediction after maintenance
	f.trigger(3, a)
	f.trigger(4, a)
	f.trigger(2, b)
	_, e := f.c.Handoff(first.Prediction, "")
	f.check(e) // exact duplicate, no extra waiter/service
	if f.c.PPC.SnapshotStats().Waiting != 3 {
		t.Fatal("fixture did not queue all original waiters")
	}
	batches := f.c.PPC.SnapshotStats().Batches
	f.run()
	if f.c.PPC.SnapshotStats().Batches != batches {
		t.Fatal("Resume fabricated a prediction/handoff")
	}
	s := f.c.PPC.SnapshotStats()
	if s.Waiting != 0 || s.Resumed != 3 || s.Pending != 0 || s.Confirmed != 4 || f.x.Stats().MapCompleted != 4 {
		t.Fatalf("completed native maps stranded FIFO: ppc=%+v executor=%+v", s, f.x.Stats())
	}
	for _, a := range f.pages {
		p, _, _ := f.p.Driver.InspectBinding(f.ctx.ProcessID(), uint64(a))
		if p.DeviceID != 1 {
			t.Fatal("PTE action changed physical owner")
		}
	}
}
func TestP10DPrecontrolRejectionAndCancellationReleaseWaiters(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprint(cancel), func(t *testing.T) {
			f := deferredFixture(t, cancel)
			h := f.trigger(2, f.pages[0])
			f.trigger(3, f.pages[0])
			f.trigger(4, f.pages[0])
			if cancel {
				d := h.Batch.Entries[0]
				_, e := f.c.Outcome(ppc.Outcome{DecisionID: d.ID, Page: d.Request.Page, From: *d.From, To: d.To, Status: "cancel", Cause: f.cause(), Evidence: "controlled pre-issue cancellation"})
				f.check(e)
			}
			f.run()
			s := f.c.PPC.SnapshotStats()
			if s.Waiting != 0 || s.Resumed != 2 || s.Pending != 0 {
				t.Fatalf("terminal action stranded waiters %+v", s)
			}
			if cancel {
				if s.Confirmed != 2 || s.Cancelled != 1 {
					t.Fatal(s)
				}
			} else if s.Failed != 3 || f.x.Stats().Issued != 3 {
				t.Fatal("each unsupported native map must reject once, without retry loop", s, f.x.Stats())
			}
		})
	}
}

func TestP10DAdmittedMapSurvivesMonitorRetirement(t *testing.T) {
	for _, afterAdmission := range []bool{false, true} {
		t.Run(fmt.Sprint(afterAdmission), func(t *testing.T) {
			f := deferredFixture(t, true)
			f.trigger(2, f.pages[0])
			f.trigger(3, f.pages[0])
			retired := false
			f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosAfterEvent || retired || f.x.current == nil || (afterAdmission && f.x.stats.Admitted == 0) {
					return
				}
				_, proof := f.c.MMP.ReadAccessEstimate(mmp.Source{GPU: 2, CU: 0, PID: uint64(f.ctx.ProcessID())}, 0)
				if proof == nil {
					t.Fatal("missing controlled monitor")
				}
				retired = true
				f.check(f.c.PPC.InvalidateMonitor(proof.Token, f.cause()))
			}})
			f.run()
			s := f.c.PPC.SnapshotStats()
			if !retired || s.Confirmed != 2 || s.Waiting != 0 || s.Cancelled != 0 || f.x.stats.MapCompleted != 2 {
				t.Fatal("accepted native map was cancelled by count retirement", s, f.x.stats)
			}
		})
	}
}
func TestP10DResetAndStaleMappingRetireWaitingOrigins(t *testing.T) {
	for _, reset := range []bool{false, true} {
		t.Run(fmt.Sprint(reset), func(t *testing.T) {
			f := deferredFixture(t, false)
			f.trigger(2, f.pages[0])
			f.trigger(3, f.pages[0])
			if reset {
				f.check(f.c.ResetProcess(uint64(f.ctx.ProcessID()), f.cause()))
			} else {
				// Unregistered native page, before any physical action admission: the
				// existing native Remap changes its version. Old provenance must not rebind.
				f.p.Driver.Remap(f.ctx, uint64(f.pages[0]), 4096, 4)
			}
			f.run()
			s := f.c.PPC.SnapshotStats()
			if s.Waiting != 0 || s.Pending != 0 || f.x.stats.Issued != 0 || f.x.stats.Completed != 0 {
				t.Fatal("old identity issued native work", s, f.x.stats)
			}
			if reset && f.x.stats.RetiredWaiters != 1 {
				t.Fatal("reset left provenance alive", f.x.stats)
			}
		})
	}
}

func TestP10DObsoletePIDCannotUseSameVPNOfAnotherAllocation(t *testing.T) {
	f := deferredFixture(t, false)
	f.trigger(2, f.pages[0])
	f.trigger(3, f.pages[0])
	f.check(f.p.Driver.FreeMemory(f.ctx, f.pages[0]))
	other := f.p.Driver.Init()
	otherVA := f.p.Driver.AllocateUnifiedMemory(other, 4096)
	if otherVA != f.pages[0] {
		t.Fatal("same VPN fixture")
	}
	before, birth, _ := f.p.Driver.InspectBinding(other.ProcessID(), uint64(otherVA))
	f.run()
	after, birthAfter, _ := f.p.Driver.InspectBinding(other.ProcessID(), uint64(otherVA))
	if before != after || birth != birthAfter || f.x.stats.Issued != 0 || f.c.PPC.SnapshotStats().Waiting != 0 {
		t.Fatal("obsolete PID reached another allocation", f.x.stats)
	}
}

func TestP10DUnknownAfterCancellationHasOneDisposition(t *testing.T) {
	f := deferredFixture(t, true)
	f.trigger(2, f.pages[0])
	f.trigger(3, f.pages[0])
	_, proof := f.c.MMP.ReadAccessEstimate(mmp.Source{GPU: 3, CU: 0, PID: uint64(f.ctx.ProcessID())}, 0)
	f.check(f.c.PPC.InvalidateMonitor(proof.Token, f.cause())) // before native admission; conservative cancellation is valid
	f.run()
	s := f.c.PPC.SnapshotStats()
	page, _ := f.c.PPC.Snapshot(ppc.PageKey{PID: uint64(f.ctx.ProcessID()), VPN: uint64(f.pages[0]) / 4096})
	if s.Resumed != 1 || s.Waiting != 0 || s.Pending != 0 || f.x.stats.Issued != 0 || page.Demands[3].Value != nil {
		t.Fatal("unchanged unknown evidence was retried or fabricated", s, f.x.stats)
	}
	f.run()
	if f.c.PPC.SnapshotStats() != s {
		t.Fatal("idle engine re-evaluated unchanged deferred state")
	}
}
