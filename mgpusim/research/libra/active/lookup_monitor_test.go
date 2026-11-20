package active

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// This isolated pre-issue lifetime test supplies explicit unit-test observations;
// the separate shared-kernel test supplies the real online migration evidence.
func TestP8VExecutorRechecksBothNativeCounterLabels(t *testing.T) {
	for _, label := range []mmp.EvidenceLabel{mmp.Tier1LocalTLB, mmp.Tier1LocalLookups} {
		for _, freedGPU := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s/freed-monitor-gpu%d", label, freedGPU), func(t *testing.T) {
				check := func(err error) {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
				}
				platform := runner.MakeR9NanoBuilder().WithNumGPU(2).Build()
				d := platform.Driver
				ctx := d.Init()
				d.SelectGPU(ctx, 2)
				requesterMonitor := d.AllocateMemory(ctx, 4096)
				triggerPage := d.AllocateMemory(ctx, 4096)
				d.SelectGPU(ctx, 1)
				candidate := d.AllocateUnifiedMemory(ctx, 4096)
				ownerMonitor := d.AllocateMemory(ctx, 4096)
				check(platform.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)))
				p, err := mmp.New(mmp.DefaultConfig())
				check(err)
				ec := estimator.DefaultConfig()
				ec.Label = label
				pc := ppc.DefaultConfig()
				pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: 370, Unit: "ns"}, Migration: ppc.Duration{Value: 4648, Unit: "ns"}, Evidence: "explicit_unit_costs"}
				c, err := pipeline.New(p, pipeline.DefaultConfig(), ec, pc, nil)
				check(err)
				var audit bytes.Buffer
				x, err := Attach(platform, c, Config{Enabled: true, AllowMigration: true, PID: ctx.ProcessID(), MaxActions: 16, MaxObservations: 100, Audit: &audit})
				check(err)
				seq := uint64(1)
				cause := func() mmp.Cause { seq++; return mmp.Cause{ID: fmt.Sprintf("explicit-unit-%d", seq), Sequence: seq} }
				learn := func(s mmp.Source, vpn uint64) {
					v := cause()
					_, err := c.Learn(mmp.Event{Source: s, Sequence: v.Sequence, RequestID: v.ID, VPN: vpn})
					check(err)
				}
				requester := mmp.Source{GPU: 2, CU: 0, PID: uint64(ctx.ProcessID())}
				owner := mmp.Source{GPU: 1, CU: 0, PID: uint64(ctx.ProcessID())}
				learn(requester, uint64(requesterMonitor)/4096)
				learn(requester, uint64(triggerPage)/4096)
				learn(owner, uint64(ownerMonitor)/4096)
				for _, v := range []struct {
					s     mmp.Source
					va    uint64
					count uint64
				}{{requester, uint64(requesterMonitor), 32}, {owner, uint64(ownerMonitor), 8}} {
					_, b, ok := d.InspectBinding(ctx.ProcessID(), v.va)
					if !ok {
						t.Fatal("missing native monitor")
					}
					_, err := c.Estimator.Bind(v.s, 0, v.va/4096, cause(), mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version})
					check(err)
					gpu := v.s.GPU
					_, err = c.Observe(estimator.Observation{Page: estimator.Page{PID: v.s.PID, GPU: gpu, VPN: v.va / 4096}, Origin: v.s, Cause: cause(), Delta: v.count, Owner: &gpu, Label: label, Lifetime: &mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version}})
					check(err)
				}
				key := ppc.PageKey{PID: uint64(ctx.ProcessID()), VPN: uint64(candidate) / 4096}
				gpu := 1
				check(c.Owner(ppc.Ownership{Page: key, Owner: &gpu, Cause: cause(), Evidence: "explicit_unit_native_owner"}))
				value, proof := p.ReadAccessEstimate(owner, 0)
				if value == nil {
					t.Fatal("missing estimate")
				}
				check(c.PPC.RecordLocalEstimate(key, owner, *value, proof, cause()))
				free, ok := d.AvailablePages(2)
				if !ok {
					t.Fatal("unknown capacity")
				}
				canMap := true
				check(c.Capacity(ppc.Capacity{GPU: 2, FreePages: &free, CanMap: &canMap, Cause: cause(), Evidence: "actual_native_capacity"}))
				page, binding, _ := d.InspectBinding(ctx.ProcessID(), uint64(candidate))
				check(c.RecordNativePage(page, binding, cause()))
				v := cause()
				x.seen[v.ID] = observedOrigin{PID: uint32(ctx.ProcessID()), GPU: 2, CU: 0}
				x.last = lt.Record{EventID: v.Sequence}
				h, err := c.Trigger(mmp.FaultTrigger{Kind: mmp.Synthetic, Event: mmp.Event{Source: requester, Sequence: v.Sequence, RequestID: v.ID, VPN: uint64(triggerPage) / 4096}}, "")
				check(err)
				if h.Batch == nil || len(x.queue) != 1 || x.queue[0].decision.Action != ppc.Migrate {
					t.Fatalf("original policy did not queue migration: %+v queue=%d", h, len(x.queue))
				}
				if freedGPU == 1 {
					check(d.FreeMemory(ctx, ownerMonitor))
				} else {
					check(d.FreeMemory(ctx, requesterMonitor))
				}
				// Leave the logical monitor valid deliberately: issue must recheck
				// native lifetime even when no later observation has retired it.
				x.Tick(0)
				if x.stats.Issued != 0 || x.current != nil || x.stats.Failed != 1 || !bytes.Contains(audit.Bytes(), []byte("stale_local_counter_monitor")) {
					t.Fatalf("stale %s proof escaped native preflight: %+v", label, x.stats)
				}
				if c.PPC.SnapshotStats().Failed != 1 {
					t.Fatal("PPC did not receive actual precontrol rejection")
				}
			})
		}
	}
}
