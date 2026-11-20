package libra

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"io"
	"testing"
)

// Real CU/ROB/AT/TLB/cache/RDMA/DRAM ports. The controlled memory stimuli are
// not ISA/policy benchmarks; the application pilot separately proves those.
func TestP10NNativeGPUPageCounter(t *testing.T) {
	f := newFixtureGPUs(t, true, 4)
	other := f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 1)
	init := f.p.Driver.CreateCommandQueue(f.ctx)
	f.p.Driver.EnqueueMemCopyH2D(init, other, pattern(9))
	f.p.Driver.TickLater(f.p.Engine.CurrentTime())
	f.run()
	v := vm.DefaultDemandVisibilityConfig(4)
	v.UnifiedEpochs = true
	if e := f.p.EnableDemandVisibility(v); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), true); e != nil {
		t.Fatal(e)
	}
	if _, e := f.p.DemandVisibility.RegisterPage(f.pid, uint64(other), true); e != nil {
		t.Fatal(e)
	}
	predictor, e := mmp.New(mmp.DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	ec := estimator.DefaultConfig()
	ec.GPUs = []int{1, 2, 3, 4}
	ec.Label = mmp.NativeGPUPageLookups
	pc := ppc.DefaultConfig()
	pc.GPUs = ec.GPUs
	var audit bytes.Buffer
	c, e := pipeline.New(predictor, pipeline.DefaultConfig(), ec, pc, func(a pipeline.Audit) error { return json.NewEncoder(&audit).Encode(a) })
	if e != nil {
		t.Fatal(e)
	}
	counter, e := pipeline.NewLocalCounter(c, pipeline.LocalCounterConfig{GPUPage: true, IncludeMissesAndMerges: true, Enabled: true, MaxRequests: 10000, Inspect: f.p.Driver.InspectBinding, UnifiedBinding: f.p.DemandVisibility.CommittedBinding})
	if e != nil {
		t.Fatal(e)
	}
	stream, e := c.NewTraceStream(traceadapter.DefaultConfig(), pipeline.TraceOptions{BeforeRecord: counter.Process}, nil)
	if e != nil {
		t.Fatal(e)
	}
	var records bytes.Buffer
	observedBeforeCompletion := false
	var threshold lt.Record
	col, e := lt.Attach(f.p, lt.Config{Writer: &records, Enabled: true, DemandCompletions: true, PolicyEpochs: true, MaxRecords: 10000, MaxLinks: 10000, OnRecord: func(r lt.Record) error {
		if e := stream.Process(r); e != nil {
			return e
		}
		if r.Level != nil && *r.Level == "L1" && c.Estimator.NativeGPUState().Stats.Reports == 1 && threshold.EventID == 0 {
			threshold = r
			for _, o := range f.r.Operations {
				if o.req.Meta().ID == r.RootID && o.Completions == 0 {
					observedBeforeCompletion = true
				}
			}
		}
		return nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	warm := p3Issue(f, 1, 0, f.addr, 0, f.now()+1)
	f.run()
	f.verifyOp(warm)
	// CU1 learns a different nearby way-monitor page. Its estimate remains
	// unknown while its later A lookup triggers CU0's real shared GPU report.
	for i := 0; i < 2; i++ {
		o := p3Issue(f, 1, 1, other, 0, f.now()+1)
		o.Expected = pattern(9)[:64]
		f.run()
		f.verifyOp(o)
	}
	for _, cu := range []int{0, 1, 0, 1} {
		o := p3Issue(f, 1, cu, f.addr, 0, f.now()+1)
		f.run()
		f.verifyOp(o)
	}
	if !observedBeforeCompletion {
		t.Fatal("hardware count waited for data completion", threshold)
	}
	g := c.Estimator.NativeGPUState()
	if g.Stats.Counted != 5 || g.Stats.Reports != 1 || len(g.Registers) != 2 {
		t.Fatal("GPU page counted per subscriber", g)
	}
	state, _ := predictor.Snapshot(mmp.Source{GPU: 1, CU: 0, PID: uint64(f.pid)})
	if state.Ways[0].AccessCount != 4 {
		t.Fatal(state)
	}
	if value, _ := predictor.ReadAccessEstimate(mmp.Source{GPU: 1, CU: 1, PID: uint64(f.pid)}, 0); value != nil {
		t.Fatal("unknown B observer way received borrowed A evidence")
	}
	owner, ok := c.PPC.Snapshot(ppc.PageKey{PID: uint64(f.pid), VPN: uint64(f.addr) / 4096})
	if !ok || owner.Owner == nil || *owner.Owner != 1 || owner.Demands[1].Value == nil || *owner.Demands[1].Value != 4 || owner.Demands[1].Monitor.Label != mmp.NativeGPUPageLookups {
		t.Fatal("native owner evidence missing", owner)
	}
	for gpu := 2; gpu <= 4; gpu++ {
		o := p3Issue(f, gpu, 0, f.addr, 0, f.now()+1)
		f.run()
		f.verifyOp(o)
	}
	if c.Estimator.NativeGPUState().Stats.Counted != 5 || counter.Snapshot().Remote != 3 {
		t.Fatal("remote reads became local", counter.Snapshot())
	}
	if _, e := col.Finish(); e != nil {
		t.Fatal(e)
	}
	t.Logf("actual threshold event=%d root=%s GPU=%d observer CU=%d source subscriber CU0; before completion=%t; one A GPU report for4 actual local lookups, unrelated B residual1, observer way unknown;3 remote accesses excluded", threshold.EventID, threshold.RootID, threshold.GPU, threshold.CU, observedBeforeCompletion)
}

func TestP10NNativeCounterMigrationGenerations(t *testing.T) {
	for _, mode := range []string{"global", "early", "selective"} {
		for _, dirty := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dirty=%t", mode, dirty), func(t *testing.T) {
				p9jMoves(t, dirty, true, true, true, mode == "early", mode == "selective", true, true)
			})
		}
	}
}

// Add the GPU register architecture to the unchanged real lifecycle fixture:
// copying, stale source pulls, actual reused frames and all original assertions.
func p10nLifecycleCounter(t *testing.T, f *fixture) func(int, []byte) {
	p, e := mmp.New(mmp.DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	ec := estimator.DefaultConfig()
	ec.GPUs = []int{1, 2, 3, 4}
	ec.Label = mmp.NativeGPUPageLookups
	pc := ppc.DefaultConfig()
	pc.GPUs = ec.GPUs
	c, e := pipeline.New(p, pipeline.DefaultConfig(), ec, pc, nil)
	if e != nil {
		t.Fatal(e)
	}
	x, e := pipeline.NewLocalCounter(c, pipeline.LocalCounterConfig{GPUPage: true, IncludeMissesAndMerges: true, Enabled: true, MaxRequests: 100000, Inspect: f.p.Driver.InspectBinding, UnifiedBinding: f.p.DemandVisibility.CommittedBinding})
	if e != nil {
		t.Fatal(e)
	}
	stream, e := c.NewTraceStream(traceadapter.DefaultConfig(), pipeline.TraceOptions{BeforeRecord: x.Process}, nil)
	if e != nil {
		t.Fatal(e)
	}
	col, e := lt.Attach(f.p, lt.Config{Writer: io.Discard, Enabled: true, DemandCompletions: true, PolicyEpochs: true, MaxRecords: 1000000, MaxLinks: 1000000, OnRecord: stream.Process})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := col.Finish(); e != nil {
			t.Error(e)
		}
	})
	return func(dst int, expected []byte) {
		old := x.Snapshot().Counted
		for i := 0; i < 5; i++ {
			o := p3Issue(f, dst, i%2, f.addr, 0, f.now()+1)
			o.Expected = expected[:64]
			f.run()
			f.verifyOp(o)
		}
		if x.Snapshot().Counted <= old {
			t.Fatal("new native owner did not supply local lookup evidence")
		}
		_, binding, ok := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
		if !ok {
			t.Fatal("current binding missing")
		}
		for _, reg := range c.Estimator.NativeGPUState().Registers {
			if reg.Page.VPN == uint64(f.addr)/4096 && (reg.Page.GPU != dst || reg.Lifetime.Allocation != binding.Allocation || reg.Lifetime.Mapping != binding.Version) {
				t.Fatal("stale native register survived migration", reg)
			}
		}
	}
}
