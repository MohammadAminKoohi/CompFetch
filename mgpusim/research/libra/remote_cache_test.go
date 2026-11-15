package libra

import (
	"bytes"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"testing"
)

// Controlled source-CU requests through the real ROB/AT/TLB/L1/RDMA/home-L2/DRAM.
// No kernel or policy-generated prediction is claimed by this fixture.
func TestP10MRemoteReadRetention(t *testing.T) {
	f := p10mFixture(t)
	v := vm.DefaultDemandVisibilityConfig(4)
	v.UnifiedEpochs = true
	if err := f.p.EnableDemandVisibility(v); err != nil {
		t.Fatal(err)
	}
	if err := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), true); err != nil {
		t.Fatal(err)
	}
	for _, gpu := range []int{1, 2, 3, 4} {
		steps := map[string]int{}
		f.p.GPUs[gpu-1].L1VCaches[0].AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == tracing.HookPosTaskStep {
				for _, s := range h.Item.(tracing.Task).Steps {
					steps[s.What]++
				}
			}
		}})
		start := len(f.r.Events)
		for i := 0; i < 2; i++ {
			o := p3Issue(f, gpu, 0, f.addr, 0, f.now()+1)
			f.run()
			f.verifyOp(o)
		}
		n := 0
		for _, e := range f.r.Events[start:] {
			if e.Action == "retrieve" && e.Type == "*mem.ReadReq" && e.Port == f.p.GPUs[gpu-1].RDMAEngine.ToL1.Name() {
				n++
			}
		}
		want := 2
		if gpu == 1 {
			want = 0
		}
		t.Logf("gpu=%d actual_remote_services=%d expected=%d", gpu, n, want)
		if n != want {
			t.Errorf("requester retained remote data: GPU%d services=%d want=%d", gpu, n, want)
		}
		if gpu == 1 && (steps["read-hit"] != 1 || steps["read-miss"] != 1) {
			t.Fatal("local caching changed", steps)
		}
		if gpu != 1 && (steps["remote-uncacheable"] != 2 || steps["read-hit"] != 0 || steps["read-miss"] != 0) {
			t.Fatal("remote requester filled/hit", steps)
		}
	}
}

func TestP10MRemoteConcurrentTraffic(t *testing.T) {
	f := p10mFixture(t)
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
	var ops []*operation
	start := len(f.r.Events)
	for gpu := 2; gpu <= 4; gpu++ {
		for i := 0; i < 128; i++ {
			off := uint64(i % 32 * 64)
			ops = append(ops, f.issue(gpu, off, pattern(1)[off:off+64], false, f.now()+1))
		}
	}
	// Disjoint writes coexist with reads; no invented ordering for data races.
	for i := 0; i < 32; i++ {
		off := uint64(2048 + i*64)
		ops = append(ops, f.issue(2+i%3, off, pattern(7)[off:off+64], true, f.now()+1))
	}
	f.run()
	for _, o := range ops {
		f.verifyOp(o)
	}
	services := 0
	for _, e := range f.r.Events[start:] {
		for gpu := 2; gpu <= 4; gpu++ {
			if e.Action == "retrieve" && e.Port == f.p.GPUs[gpu-1].RDMAEngine.ToL1.Name() && e.Type == "*mem.ReadReq" {
				services++
			}
		}
	}
	if services <= 96 || services > 384 {
		t.Fatal("remote retained or duplicated requests", services)
	}
	for i := 0; i < 32; i++ {
		off := uint64(2048 + i*64)
		o := f.issue(4, off, pattern(7)[off:off+64], false, f.now()+1)
		f.run()
		f.verifyOp(o)
	}
	f.end()
	t.Logf("controlled concurrent original read roots=384 write roots=32 real remote read services=%d; all exactly once", services)
}

func TestP10MRemoteWritesAndColdSelection(t *testing.T) {
	f := p10mFixture(t)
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
	for _, gpu := range []int{2, 3, 4} {
		expected := pattern(gpu)[:64]
		w := f.issue(gpu, 0, expected, true, f.now()+1)
		f.run()
		f.verifyOp(w)
		for _, reader := range []int{2, 3, 4} {
			o := f.issue(reader, 0, expected, false, f.now()+1)
			f.run()
			f.verifyOp(o)
			if !bytes.Equal(o.Received, expected) {
				t.Fatal("remote read-after-ACK", gpu, reader)
			}
		}
	}
	if e := f.p.EnableRemoteUncacheable(); e == nil {
		t.Fatal("duplicate/hot selection accepted")
	}
	// A different warm default platform must reject without partial mutation.
	h := newFixtureGPUs(t, true, 4)
	o := p3Issue(h, 1, 0, h.addr, 0, h.now()+1)
	h.run()
	h.verifyOp(o)
	if e := h.p.EnableRemoteUncacheable(); e == nil {
		t.Fatal("warm cache accepted")
	}
}

func TestP10MNativeLifetime(t *testing.T) {
	for _, mode := range []string{"global", "early", "selective"} {
		for _, dirty := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dirty=%t", mode, dirty), func(t *testing.T) {
				p9jMoves(t, dirty, true, true, true, mode == "early", mode == "selective", true)
			})
		}
	}
}

func p10mFixture(t *testing.T) *fixture {
	return newFixtureConfigured(t, true, 4, func(p *runner.Platform) {
		if e := p.EnableRemoteUncacheable(); e != nil {
			t.Fatal(e)
		}
	})
}
