package libra

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"testing"
)

// Independent native service costs: controlled CU requests, not FIR samples or
// future-policy feedback. Distinct lines separate cache hits from memory service.
func TestP10PIndependentNativeServiceCosts(t *testing.T) {
	for _, uncacheable := range []bool{false, true} {
		for owner := 1; owner <= 4; owner++ {
			t.Run(fmt.Sprintf("uncacheable-%v-owner-%d", uncacheable, owner), func(t *testing.T) {
				f := newFixtureConfigured(t, true, 4, func(p *runner.Platform) {
					if uncacheable {
						if e := p.EnableRemoteUncacheable(); e != nil {
							t.Fatal(e)
						}
					}
				})

				if owner != 1 {
					f.addr = f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, owner)
					q := f.p.Driver.CreateCommandQueue(f.ctx)
					f.p.Driver.EnqueueMemCopyH2D(q, f.addr, pattern(1))
					f.p.Driver.TickLater(f.p.Engine.CurrentTime())
					f.run()
					if q.NumCommand() != 0 {
						t.Fatal("independent owner initialization incomplete")
					}
					f.r.Initial = f.snapshot()
				}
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
				type sample struct {
					GPU                int
					Mode               string
					Offset             uint64
					RequestID          string
					BeginNS, EndNS     float64
					RemoteTransactions int
				}
				var samples []sample
				for gpu := 1; gpu <= 4; gpu++ {
					for i := 0; i < 9; i++ {
						off := uint64(i * 64)
						start := len(f.r.Events)
						op := f.access(gpu, off, pattern(1)[off:off+64], false)
						mode := "warm-translation-distinct-line"
						if i == 0 {
							mode = "cold-translation-first-line"
						}
						samples = append(samples, sample{gpu, mode, off, op.req.Meta().ID, op.AdmitNS, op.CompleteNS, len(f.events(start, isRemote))})
					}
					off := uint64(8 * 64)
					start := len(f.r.Events)
					op := f.access(gpu, off, pattern(1)[off:off+64], false)
					samples = append(samples, sample{gpu, "same-line-repeat", off, op.req.Meta().ID, op.AdmitNS, op.CompleteNS, len(f.events(start, isRemote))})
				}
				// All requests below coexist, with real port backpressure and original IDs.
				var ops []*operation
				begin := len(f.r.Events)
				for gpu := 1; gpu <= 4; gpu++ {
					if gpu == owner {
						continue
					}
					for i := 0; i < 32; i++ {
						off := uint64((i + 16) * 64)
						ops = append(ops, f.issue(gpu, off, pattern(1)[off:off+64], false, f.now()+1))
					}
				}
				f.run()
				for _, op := range ops {
					f.verifyOp(op)
					samples = append(samples, sample{op.GPU, "loaded-distinct-lines", op.Offset, op.req.Meta().ID, op.AdmitNS, op.CompleteNS, 0})
				}
				f.r.Metrics["independent_service_samples"] = samples
				f.r.Metrics["loaded_remote_transactions"] = len(f.events(begin, isRemote))
				f.r.Metrics["remote_uncacheable"] = uncacheable
				f.end()
				t.Logf("memory_profile_uncacheable=%v samples=%d loaded_remote=%d: exact byte/ACK checks pass", uncacheable, len(samples), f.r.Metrics["loaded_remote_transactions"])
			})
		}
	}
}
