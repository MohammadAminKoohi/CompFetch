package libra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

func visibilityFixture(t *testing.T, gpus int, proxy bool, edit func(*vm.DemandVisibilityConfig)) *p7Fixture {
	x := p7New(t, gpus, false, "native", func(c *replay.ShadowConfig) {
		c.Trace.TriggerMode = traceadapter.VisibilityTriggers
		c.Proxy = proxy
		c.Estimator.Label = mmp.Tier1DemandProxy
	}, nil)
	c := vm.DefaultDemandVisibilityConfig(gpus)
	if edit != nil {
		edit(&c)
	}
	if e := x.p.EnableDemandVisibility(c); e != nil {
		t.Fatal(e)
	}
	if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.addr), true); e != nil {
		t.Fatal(e)
	}
	return x
}

func visibilityAssert(t *testing.T, x *p7Fixture, faults, walks, roots int) []lt.Record {
	t.Helper()
	if e := x.p.Driver.CheckMemoryFailures(); e != nil {
		t.Fatal("positive fixture contains failed GPU demand", e)
	}
	out := x.finish(t)
	records := p7Records(t, x)
	s := x.p.DemandVisibility.Snapshot()
	if s.Pending != 0 || s.Waiters != 0 || s.Faults != uint64(faults) || s.Grants != uint64(faults) || out.State.Trace.VisibilityTriggerEvents != uint64(faults) || out.State.PPC.Confirmed != 0 {
		t.Fatal("service/trigger/resource conservation", s, out.State)
	}
	if s.Completed != uint64(walks) {
		t.Fatal("MMU completion count differs from actual downstream walks", s.Completed, walks)
	}
	rawWalks := len(x.events(0, func(e event) bool {
		return e.Port == "MMU.ToTop" && e.Action == "retrieve" && e.Type == "*vm.TranslationReq"
	}))
	if rawWalks != walks || architectureCount(records, "remote_access", "") != len(x.events(0, isRemote)) {
		t.Fatal("trace vs independent port counters mismatch")
	}
	for typ, want := range map[string]int{"visibility_fault": faults, "visibility_grant": faults, "migration_trigger": 0, "migration_start": 0, "page_walk": walks, "demand_access": roots} {
		if n := architectureCount(records, typ, ""); n != want {
			t.Fatalf("%s actual=%d expected=%d", typ, n, want)
		}
	}
	if x.snapshot().Page != x.r.Initial.Page || len(x.events(0, isPull)) != 0 || len(x.events(0, isMigration)) != 0 {
		t.Fatal("shadow/service moved a physical page")
	}
	t.Logf("page4096 owner=%d PA=%#x faults=%d grants=%d roots=%d completed=%d end_ns=%.0f engine_events=%d physical_migrations=0 PMC_bytes=0", x.snapshot().Page.DeviceID, x.snapshot().Page.PAddr, s.Faults, s.Grants, roots, len(x.r.Operations), x.now(), x.engineEvents)
	return records
}

func TestP7B1LocalFirstRemoteSubsequent(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	x.read(1, 0, x.addr, 0)
	x.read(2, 1, x.addr, 64)
	x.read(2, 1, x.addr, 128)
	records := visibilityAssert(t, x, 1, 2, 3)
	var fault, grant lt.Record
	for _, r := range records {
		if r.Type == "visibility_fault" {
			fault = r
		}
		if r.Type == "visibility_grant" {
			grant = r
		}
	}
	if fault.GPU != 2 || fault.CU != 1 || fault.PID != uint32(x.pid) || fault.VPN != uint64(x.addr)/4096 || fault.Visibility.Token.Owner != 1 || grant.RootID != fault.RootID || grant.Time <= fault.Time || grant.Time-fault.Time < 31.9e-9 {
		t.Fatal("authentic source/cycle/correlation lost", fault, grant)
	}
	h := p7Handoffs(t, x)
	if len(h) != 1 || h[0].Prediction.Kind != mmp.Tier1Visibility || !reflect.DeepEqual(h[0].Prediction.Visibility, fault.Visibility) || h[0].Batch.RequestID != fault.RequestID || h[0].Prediction.Initiating.EstimatedAccesses != nil {
		t.Fatal("original native prediction/unknown handoff", h)
	}
}

func TestP7B1SharedCUsAndIndependentGPUs(t *testing.T) {
	x := visibilityFixture(t, 3, false, nil)
	a := p3Issue(x.fixture, 2, 0, x.addr, 0, x.now()+1)
	b := p3Issue(x.fixture, 2, 1, x.addr, 64, x.now()+1)
	x.run()
	x.verifyOp(a)
	x.verifyOp(b)
	x.read(3, 2, x.addr, 128)
	records := visibilityAssert(t, x, 2, 2, 3)
	if architectureCount(records, "tlb_merge", "L2") != 1 || len(x.p.DemandVisibility.Snapshot().Holders) != 2 {
		t.Fatal("merged service or per-GPU holders incorrect")
	}
	roots := map[string]int{}
	for _, r := range records {
		if r.Type == "demand_access" {
			roots[r.RootID] = r.CU
		}
	}
	if v, ok := roots[a.req.Meta().ID]; !ok || v != 0 {
		t.Fatal("CU0 root lost")
	}
	if v, ok := roots[b.req.Meta().ID]; !ok || v != 1 {
		t.Fatal("CU1 root lost")
	}
}

func TestP7B1CountedOriginalHandoff(t *testing.T) {
	x := visibilityFixture(t, 2, true, nil)
	local := p7Alloc(x, 2, 1)
	if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(local), true); e != nil {
		t.Fatal(e)
	}
	for off := uint64(0); off < 320; off += 64 {
		x.read(2, 0, local, off)
	}
	x.read(2, 0, x.addr, 0)
	records := visibilityAssert(t, x, 1, 2, 6)
	h := p7Handoffs(t, x)
	if len(h) != 1 {
		t.Fatal(h)
	}
	p := h[0].Prediction
	if p.Kind != mmp.Tier1Visibility || p.Visibility == nil || p.Initiating == nil || p.Initiating.EstimatedAccesses == nil || *p.Initiating.EstimatedAccesses != 4 || p.Initiating.EstimateEvidence == nil || len(p.Candidates) == 0 {
		t.Fatal("actual estimator/MMAT count missing", p)
	}
	for _, c := range p.Candidates {
		if c.EstimatedAccesses == nil || *c.EstimatedAccesses != 4 || !reflect.DeepEqual(c.EstimateEvidence, p.Initiating.EstimateEvidence) {
			t.Fatal("prediction candidate count/provenance reconstructed", c)
		}
	}
	for _, d := range h[0].Batch.Entries {
		if d.Request.Event.GPU != 2 || d.Request.Event.CU != 0 || d.Request.Event.PID != uint64(x.pid) || d.Request.Event.RequestID == "" || d.UsedRequesterEstimate == nil || *d.UsedRequesterEstimate != 4 {
			t.Fatal("original PPC receipt lost source/estimate", d)
		}
	}
	if architectureCount(records, "far_fault", "") != 0 {
		t.Fatal("Tier1 fault relabeled as paper fault")
	}
}

func TestP7B1FailureAndPermissions(t *testing.T) {
	for _, which := range []string{"global_absent", "unregistered", "permission", "cached_permission"} {
		t.Run(which, func(t *testing.T) {
			x := visibilityFixture(t, 2, false, nil)
			addr := x.addr
			if which == "global_absent" {
				addr += driver.Ptr(4096 * 900)
			}
			if which == "unregistered" {
				addr = p7Alloc(x, 1, 1)
			}
			if which == "permission" || which == "cached_permission" {
				addr = p7Alloc(x, 1, 1)
				if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(addr), false); e != nil {
					t.Fatal(e)
				}
				if which == "cached_permission" {
					x.read(2, 0, addr, 0)
				}
				// Use the actual source CU and write path; no fake translation response.
				base := x.addr
				x.addr = addr
				x.issue(2, 0, pattern(2)[:64], true, x.now()+1)
				x.addr = base
			} else {
				p3Issue(x.fixture, 2, 0, addr, 0, x.now()+1)
			}
			err := x.p.RunChecked()
			if err == nil || !strings.Contains(err.Error(), "GPU demand failed") {
				t.Fatalf("negative demand must terminate explicitly, without panic: %v", err)
			}
			if x.p.GPUs[1].CUs[0].(*cu.ComputeUnit).MemoryFault == nil {
				t.Fatal("root failure correlation lost")
			}
			if x.p.Driver.CheckMemoryFailures() == nil {
				t.Fatal("real driver execution check lost negative completion")
			}
			fault := x.p.GPUs[1].CUs[0].(*cu.ComputeUnit).MemoryFault
			// The original fixture counts terminal responses (including faults),
			// not successful loads. A negative must complete once with zero data.
			last := x.r.Operations[len(x.r.Operations)-1]
			if fault.RespondTo != last.req.Meta().ID || last.Completions != 1 || len(last.Received) != 0 {
				t.Fatal("negative response did not preserve original root, or fabricated success")
			}
			s := x.p.DemandVisibility.Snapshot()
			wantFailures, wantRemote := uint64(1), 0
			if which == "cached_permission" {
				wantFailures = 0
				wantRemote = 1
			}
			if s.Pending != 0 || s.Waiters != 0 || s.Failures != wantFailures || len(x.events(0, isRemote)) != wantRemote || len(x.events(0, isPull)) != 0 {
				t.Fatal("failed service leaked/issued data", s)
			}
			out := x.live.Finish()
			if !out.Complete {
				t.Fatal("incomplete negative observation capture", out)
			}
			if which == "cached_permission" && out.State.Trace.Learned != 1 {
				t.Fatal("cached permission denial fabricated another L2 learning miss")
			}
			var audit bytes.Buffer
			state, e := replay.ReplayShadow(context.Background(), x.cfg, bytes.NewReader(x.trace.Bytes()), bytes.NewReader(x.frames.Bytes()), func(a pipeline.Audit) error { return json.NewEncoder(&audit).Encode(a) })
			if e != nil || !reflect.DeepEqual(state, out.State) || !bytes.Equal(audit.Bytes(), x.audit.Bytes()) {
				t.Fatal("negative full live/replay parity", e)
			}
			x.r.Status = "EXPECTED_NEGATIVE"
			x.r.Metrics["terminal_fault"] = fault
			x.r.Final = x.snapshot()
			x.r.Metrics["final_simulated_ns"] = x.now()
			if x.r.Final.Page != x.r.Initial.Page {
				t.Fatal("negative demand changed reference page ownership/frame")
			}
			if dir := os.Getenv("LIBRA_P7_OUT"); dir != "" {
				p := filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "_"))
				if e := os.MkdirAll(p, 0755); e != nil {
					t.Fatal(e)
				}
				for name, data := range map[string][]byte{"trace.jsonl": x.trace.Bytes(), "frames.jsonl": x.frames.Bytes(), "audit.jsonl": x.audit.Bytes()} {
					if e := os.WriteFile(filepath.Join(p, name), data, 0644); e != nil {
						t.Fatal(e)
					}
				}
				b, _ := json.MarshalIndent(map[string]interface{}{"expected_negative": true, "complete_capture": out.Complete, "fault": fault, "service": s, "physical": x.r}, "", "  ")
				if e := os.WriteFile(filepath.Join(p, "negative.json"), append(b, '\n'), 0644); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestP7B1LifecycleAndColdReset(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	v := x.p.DemandVisibility
	old := v.Snapshot().Tokens[0]
	if e := v.ResetProcess(x.pid); e != nil {
		t.Fatal(e)
	}
	now, e := v.RegisterPage(x.pid, uint64(x.addr), true)
	if e != nil || now.Incarnation == old.Incarnation || now.Generation == old.Generation {
		t.Fatal("cold reset generation", e)
	}
	if v.Validate(vm.TranslationReqBuilder{}.WithPID(x.pid).WithVAddr(uint64(x.addr)).WithDeviceID(1).Build(), &old) {
		t.Fatal("old mapping token accepted")
	}
	if e := x.p.Driver.FreeMemory(x.ctx, x.addr); e == nil {
		t.Fatal("registered page was freed")
	}
	panicSeen := func(fn func()) (p interface{}) { defer func() { p = recover() }(); fn(); return }
	if panicSeen(func() { x.p.Driver.Remap(x.ctx, uint64(x.addr), 4096, 2) }) == nil {
		t.Fatal("registered page remapped")
	}
	x.read(2, 0, x.addr, 0)
	if e := v.ResetProcess(x.pid); e == nil {
		t.Fatal("holder invalidation silently assumed")
	}
	if e := x.p.Driver.FreeMemory(x.ctx, x.addr); e == nil {
		t.Fatal("ready holder frame released")
	}
	visibilityAssert(t, x, 1, 1, 1)
}

func TestP7B1DirtyOwnerWriteRemoteRead(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	p := pattern(3)
	x.access(1, 0, p[:64], true)
	op := p3Issue(x.fixture, 2, 0, x.addr, 0, x.now()+1)
	op.Expected = append([]byte(nil), p[:64]...)
	x.run()
	x.verifyOp(op)
	if !bytes.Equal(op.Received, p[:64]) {
		t.Fatal("remote data stale")
	}
	visibilityAssert(t, x, 1, 2, 2)
}

func TestP7B1OnOffDeterministic(t *testing.T) {
	for _, on := range []bool{false, true} {
		t.Run(fmt.Sprint(on), func(t *testing.T) {
			x := p7New(t, 2, false, "native", nil, nil)
			if on {
				if e := x.p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); e != nil {
					t.Fatal(e)
				}
				if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.addr), true); e != nil {
					t.Fatal(e)
				}
			}
			x.read(2, 0, x.addr, 0)
			x.read(2, 0, x.addr, 64)
			x.finish(t)
			if len(x.events(0, isRemote)) != 2 || len(x.events(0, isPull)) != 0 || x.snapshot().Page != x.r.Initial.Page {
				t.Fatal("physical noninterference")
			}
			if !on && (x.now() != 2298 || x.engineEvents != 1716) {
				t.Fatal("OFF deterministic baseline changed", x.now(), x.engineEvents)
			}
			if on && x.now() <= 2298 {
				t.Fatal("enabled service has no modeled time")
			}
			t.Logf("visibility=%v final_ns=%.0f engine_events=%d remote=2 copy=0", on, x.now(), x.engineEvents)
		})
	}
}

func TestP7B1BackpressureAndUnrelatedProgress(t *testing.T) {
	x := visibilityFixture(t, 3, false, func(c *vm.DemandVisibilityConfig) { c.MaxServices = 1; c.MaxWaiters = 1; c.LatencyCycles = 128 })
	other := p7Alloc(x, 1, 1)
	if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(other), true); e != nil {
		t.Fatal(e)
	}
	at := x.now() + 1
	ops := []*operation{p3Issue(x.fixture, 2, 0, x.addr, 0, at), p3Issue(x.fixture, 2, 1, other, 64, at), p3Issue(x.fixture, 3, 0, x.addr, 128, at), p3Issue(x.fixture, 1, 0, other, 192, at)}
	x.run()
	for _, op := range ops {
		x.verifyOp(op)
	}
	records := visibilityAssert(t, x, 3, 4, 4)
	if x.p.DemandVisibility.Snapshot().Retries == 0 {
		t.Fatal("test did not fill actual service queue")
	}
	var localMap, firstGrant uint64
	for _, r := range records {
		if r.Type == "pte_map" && r.GPU == 1 {
			localMap = r.EventID
		}
		if r.Type == "visibility_grant" && firstGrant == 0 {
			firstGrant = r.EventID
		}
	}
	if localMap == 0 || firstGrant == 0 || localMap >= firstGrant {
		t.Fatal("unrelated local page stalled behind remote service")
	}
}

func TestP7B1ActualCrossPIDEqualVA(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	c2 := x.p.Driver.Init()
	a2 := x.p.Driver.AllocateMemory(c2, 4096)
	p2 := x.p.Driver.InspectMemory(c2, a2).Page
	if a2 != x.addr || p2.PID == x.pid || p2.PAddr == x.r.Initial.Page.PAddr {
		t.Fatal("process identity fixture invalid")
	}
	q := x.p.Driver.CreateCommandQueue(c2)
	x.p.Driver.EnqueueMemCopyH2D(q, a2, pattern(2))
	x.p.Driver.TickLater(x.p.Engine.CurrentTime())
	x.run()
	if _, e := x.p.DemandVisibility.RegisterPage(p2.PID, uint64(a2), true); e != nil {
		t.Fatal(e)
	}
	x.read(2, 0, x.addr, 0)
	pid := x.pid
	x.pid = p2.PID
	op := p3Issue(x.fixture, 2, 1, a2, 64, x.now()+1)
	op.Expected = append([]byte(nil), pattern(2)[64:128]...)
	x.pid = pid
	x.run()
	x.verifyOp(op)
	visibilityAssert(t, x, 2, 2, 2)
	if got := x.p.Driver.InspectMemory(c2, a2).Page; got != p2 {
		t.Fatal("second PID owner/frame changed")
	}
	if len(x.live.State().MMAT) != 2 {
		t.Fatal("policy contexts crossed native PIDs")
	}
}

func TestP7B1PendingLifecycleRejectsWithoutMutation(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	m := x.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	checked := false
	m.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookVisibilityFault || checked {
			return
		}
		checked = true
		s := x.p.DemandVisibility.Snapshot()
		if s.Pending != 1 || s.Waiters != 1 {
			t.Error("test did not observe pending service")
		}
		before := x.snapshot().Page
		if e := x.p.Driver.FreeMemory(x.ctx, x.addr); e == nil {
			t.Error("pending page freed")
		}
		if e := x.p.DemandVisibility.ResetProcess(x.pid); e == nil {
			t.Error("pending process reset")
		}
		caught := func() (p interface{}) {
			defer func() { p = recover() }()
			x.p.Driver.Remap(x.ctx, uint64(x.addr), 4096, 2)
			return
		}
		if caught() == nil {
			t.Error("pending page remapped")
		}
		if x.snapshot().Page != before {
			t.Error("rejected lifecycle changed page")
		}
	}})
	x.read(2, 0, x.addr, 0)
	if !checked {
		t.Fatal("missing actual pending observation")
	}
	visibilityAssert(t, x, 1, 1, 1)
}

func TestP7B1EnabledShadowNoninterference(t *testing.T) {
	var signature []interface{}
	for _, mode := range []string{"off", "trace", "native"} {
		t.Run(mode, func(t *testing.T) {
			x := p7New(t, 2, false, mode, func(c *replay.ShadowConfig) { c.Trace.TriggerMode = traceadapter.VisibilityTriggers }, nil)
			if e := x.p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); e != nil {
				t.Fatal(e)
			}
			if _, e := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.addr), true); e != nil {
				t.Fatal(e)
			}
			x.read(2, 0, x.addr, 0)
			x.read(2, 0, x.addr, 64)
			x.finish(t)
			p := x.snapshot().Page
			p.PID = 0
			now := []interface{}{p, x.now(), x.engineEvents, len(x.events(0, isRemote)), len(x.events(0, isPull)), x.r.Operations[0].Completions, x.r.Operations[1].Completions, x.r.Operations[0].Received, x.r.Operations[1].Received}
			if signature == nil {
				signature = now
			} else if !reflect.DeepEqual(signature, now) {
				t.Fatal("trace/shadow changed enabled memory behavior", signature, now)
			}
			t.Logf("visibility_on mode=%s end_ns=%.0f events=%d RDMA=%d PMC=0", mode, x.now(), x.engineEvents, len(x.events(0, isRemote)))
		})
	}
}
