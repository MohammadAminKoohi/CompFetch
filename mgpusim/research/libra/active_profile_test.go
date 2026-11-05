package libra

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"testing"
)

// Existing positive actual-CU fixture, with an explicitly synthetic trigger.
// This tests physical capability/stale grants for profiles; it is never counted
// as a real-kernel prediction, migration or speedup.
func TestP8UControlledActiveProfiles(t *testing.T) {
	for _, quota := range []uint64{0, 32 * 1024 * 1024} {
		for _, cycles := range []int{0, 4} {
			t.Run(fmt.Sprintf("quota%d_link%d", quota, cycles), func(t *testing.T) {
				x := p8NewPlatform(t, "epoch-counter", []func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder{func(b runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder {
					return b.WithGPUAllocatableBytes(quota).WithPCIeLinkCycles(cycles)
				}})
				x.train(1, 0, x.u, 4, false)
				x.train(2, 0, x.q, 28, false)
				x.read(2, 0, x.stridePage, 0)
				x.read(2, 1, x.u, 0)
				var old *vm.VisibilityToken
				for _, tok := range x.p.DemandVisibility.Snapshot().Tokens {
					if tok.VAddr == uint64(x.u) {
						v := tok
						old = &v
					}
				}
				if old == nil {
					t.Fatal("no actual prior remote visibility grant")
				}
				sourceFree, _ := x.p.Driver.AvailablePages(1)
				destFree, _ := x.p.Driver.AvailablePages(2)
				x.armed = true
				x.armGPU = 2
				x.armCU = 0
				x.armVA = uint64(x.stridePage)
				x.read(2, 0, x.stridePage, 64)
				if x.executor.Stats().Migrations != 1 || x.executor.Stats().MigrationBytes != 4096 || x.c.PPC.SnapshotStats().Confirmed != 1 {
					t.Fatal("original policy/native handoff failed", x.executor.Stats())
				}
				if x.p.DemandVisibility.Validate(&vm.TranslationReq{PID: x.pid, VAddr: uint64(x.u), DeviceID: 2}, old) {
					t.Fatal("old grant accepted after migration")
				}
				n, _ := x.p.Driver.AvailablePages(1)
				m, _ := x.p.Driver.AvailablePages(2)
				if n != sourceFree || m != destFree-1 {
					t.Fatal("quota/source retention accounting", n, m)
				}
				h := x.p.MigrationEpochs.History()[0]
				if h.Stage != "complete" || !h.SourceRetained || !h.Committed.IsPinned || h.Committed.DeviceID != 2 {
					t.Fatal(h)
				}
				remote := len(x.events(0, isRemote))
				x.read(2, 1, x.u, 128)
				if len(x.events(0, isRemote)) != remote {
					t.Fatal("post-commit demand remained remote")
				}
				x.finish()
				assertUnifiedReplay(t, x)
			})
		}
	}
}
