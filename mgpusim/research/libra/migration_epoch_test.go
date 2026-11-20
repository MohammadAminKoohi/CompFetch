package libra

import (
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	"reflect"
	"testing"
)

// Failing-first observation on the actual driver/CP/PMC path. This assertion
// concerns the authoritative PTE while copy is pending, not merely final bytes.
func TestP7CPendingDestinationHidden(t *testing.T) {
	f := newFixture(t, true)
	if e := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); e != nil {
		t.Fatal(e)
	}
	source := f.snapshot().Page
	seen := false
	f.after = func(e event) {
		if e.Action == "send" && e.Type == "*protocol.PageMigrationReqToCP" {
			seen = true
			p := f.snapshot().Page
			f.check(p.DeviceID == source.DeviceID && p.PAddr == source.PAddr, "copy initiation preserves committed source owner/frame")
		}
	}
	op := f.issue(2, 0, pattern(1)[:64], false, f.now()+1)
	f.run()
	f.after = nil
	f.verifyOp(op)
	f.check(seen, "actual migration copy initiated")
	f.check(f.snapshot().Page.DeviceID == 2, "destination committed eventually")
	f.end()
}

// The remaining tests use the original P7 live consumer and P6 captured replay.

func p7cNew(t *testing.T, n int, mode string, edit func(*replay.ShadowConfig)) *p7Fixture {
	x := p7New(t, n, true, mode, edit, nil)
	if e := x.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(n)); e != nil {
		t.Fatal(e)
	}
	seen := map[string]int{}
	bad := 0
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		if a := x.p.MigrationEpochs.Active(); a != nil {
			seen[a.Stage]++
			actual := x.snapshot().Page
			want := a.Source
			if a.Stage == "committed" {
				want = a.Committed
			}
			if actual.DeviceID != want.DeviceID || actual.PAddr != want.PAddr {
				bad++
			}
		}
	}})
	t.Cleanup(func() {
		x.check(len(seen) > 0 && bad == 0, "actual PTE agrees with committed source until final epoch commit")
		x.r.Metrics["native_epoch_observations"] = seen
		x.r.Metrics["epoch_history"] = x.p.MigrationEpochs.History()
	})
	return x
}
func p7cAssert(t *testing.T, x *p7Fixture) {
	t.Helper()
	if e := x.p.Driver.CheckMemoryFailures(); e != nil {
		t.Fatal(e)
	}
	h := x.p.MigrationEpochs.History()
	if len(h) != 1 || x.p.MigrationEpochs.Active() != nil {
		t.Fatal("native epoch not complete", h)
	}
	s := h[0]
	if s.Stage != "complete" || s.Bytes != 4096 || !s.SourceRetained || s.Source.PAddr == s.Committed.PAddr || s.ProtocolRequestID == "" {
		t.Fatal("epoch evidence", s)
	}
	prev := float64(0)
	for _, name := range []string{"admitted", "reserved", "drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted", "committed", "complete"} {
		v, ok := s.Times[name]
		if !ok || v < prev {
			t.Fatal("missing or reversed actual barrier", name, s)
		}
		prev = v
	}
	if s.Times["committed"] < s.Times["rdma_restarted"] || s.Times["complete"] < s.Times["committed"] {
		t.Fatal("early release")
	}
	for _, g := range x.p.GPUs {
		pulls, writes, _, _ := g.PMC.InspectEpochCopy()
		if pulls != 0 || writes != 0 {
			t.Fatal("PMC requests remain", pulls, writes)
		}
	}
	x.r.Metrics["epoch"] = s
	b, _ := json.Marshal(s)
	t.Logf("actual_native_epoch=%s", b)
}
func TestP7CCleanDirtyAndReadyTLB(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		t.Run(map[bool]string{false: "clean", true: "dirty"}[dirty], func(t *testing.T) {
			x := p7cNew(t, 2, "native", nil)
			x.read(1, 0, x.addr, 0) // Actual source-owner TLB entry, invalidated by the migration.
			expected := pattern(1)
			if dirty {
				expected = pattern(2)
				for off := 0; off < 4096; off += 64 {
					x.access(1, uint64(off), expected[off:off+64], true)
				}
			}
			start := len(x.r.Events)
			op := x.issue(2, 4096-64, expected[4096-64:], false, x.now()+1)
			x.run()
			x.verifyOp(op)
			p7cValidateCopy(t, x, start, expected)
			x.readPage(2, expected)
			// Permanent pinning preserves one physical migration; former owner now reads
			// the committed GPU2 frame remotely through refreshed actual translations.
			x.access(1, 64, expected[64:128], false)
			p7cAssert(t, x)
			out := x.finish(t)
			if out.State.PPC.Confirmed != 0 {
				t.Fatal("shadow confirmed physical action")
			}
			hs := p7Handoffs(t, x)
			if len(hs) != 1 || hs[0].Prediction.Migration == nil {
				t.Fatal("original MMP prediction lost native epoch")
			}
			if !reflect.DeepEqual(hs[0].Prediction.Migration.Token, x.p.MigrationEpochs.History()[0].Token) {
				t.Fatal("epoch changed in handoff")
			}
		})
	}
}
func TestP7CConcurrentOrigins(t *testing.T) {
	x := p7cNew(t, 3, "native", nil)
	at := x.now() + 1
	a := p3Issue(x.fixture, 2, 0, x.addr, 0, at)
	b := p3Issue(x.fixture, 2, 1, x.addr, 64, at)
	c := p3Issue(x.fixture, 3, 0, x.addr, 128, at)
	x.run()
	for _, o := range []*operation{a, b, c} {
		x.verifyOp(o)
	}
	p7cAssert(t, x)
	x.finish(t)
	if len(x.events(0, isMigration)) != 1 {
		t.Fatal("conflicting native migrations")
	}
}
func TestP7CCountedOriginalHandoff(t *testing.T) {
	x := p7cNew(t, 2, "native", func(c *replay.ShadowConfig) { c.Proxy = true; c.Estimator.Label = mmp.Tier1DemandProxy })
	x.p.Driver.SelectGPU(x.ctx, 2)
	q := x.p.Driver.AllocateMemory(x.ctx, 4096)
	queue := x.p.Driver.CreateCommandQueue(x.ctx)
	x.p.Driver.EnqueueMemCopyH2D(queue, q, pattern(1))
	x.p.Driver.TickLater(x.p.Engine.CurrentTime())
	x.run()
	x.read(2, 0, q, 0)
	for i := 1; i <= 4; i++ {
		x.read(2, 0, q, uint64(i*64))
	}
	x.read(2, 0, x.addr, 0)
	p7cAssert(t, x)
	x.finish(t)
	hs := p7Handoffs(t, x)
	if len(hs) != 1 {
		t.Fatal("native trigger handoff count", len(hs))
	}
	h := hs[0]
	if h.Prediction.Migration == nil || h.Prediction.Initiating.EstimatedAccesses == nil || *h.Prediction.Initiating.EstimatedAccesses != 4 || len(h.Prediction.Candidates) == 0 || h.Batch == nil {
		t.Fatal("counted original MMP-to-PPC connection", h)
	}
	for i, c := range append([]mmp.Candidate{*h.Prediction.Initiating}, h.Prediction.Candidates...) {
		if c.EstimatedAccesses == nil || *c.EstimatedAccesses != 4 || c.EstimateEvidence == nil || h.Batch.Entries[i].Request.Reported == nil || *h.Batch.Entries[i].Request.Reported != 4 {
			t.Fatal("count/provenance lost", c)
		}
	}
}
