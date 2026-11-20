package libra

import (
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"os"
	"path/filepath"
	"testing"
)

type profileTransfer struct {
	PMCPulls, PMCRspCount int
	PMCRspBytes           uint64
	Kind                  string
	Pages                 int
	Cycles                int
	Payload               uint64
	StartNS, EndNS        float64
	CopyTimes             []map[string]float64
	RemoteTransactions    int
}

// Actual CU/AT/cache/RDMA/DRAM traffic and native driver/PMC copies. This is
// transfer calibration, not synthetic predictor evidence or kernel speedup.
func TestP8UNativeTransfers(t *testing.T) {
	testNativeTransfers(t, 2, 32*1024*1024)
}

// Same real traffic calibration on the four-participant default-capacity
// platform. Link service is changed; no policy constants or DRAM geometry are.
func TestP10HFourGPUNativeTransfers(t *testing.T) {
	testNativeTransfers(t, 4, 0)
}

func testNativeTransfers(t *testing.T, gpus int, quota uint64) {
	var results []profileTransfer
	for _, kind := range []string{"rdma64", "rdma_page", "rdma_burst", "pmc_page", "pmc_pages"} {
		pair := []profileTransfer{}
		for _, cycles := range []int{0, 4} {
			t.Run(fmt.Sprintf("%s_link%d", kind, cycles), func(t *testing.T) {
				migration := kind == "pmc_page" || kind == "pmc_pages"
				pages := 1
				if kind == "rdma_burst" || kind == "pmc_pages" {
					pages = 16
				}
				f := newFixtureGPUs(t, migration, gpus, func(b runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder {
					return b.WithGPUAllocatableBytes(quota).WithPCIeLinkCycles(cycles)
				})
				first := f.addr
				addrs := []driver.Ptr{first}
				q := f.p.Driver.CreateCommandQueue(f.ctx)
				for i := 1; i < pages; i++ {
					var ptr driver.Ptr
					if migration {
						ptr = f.p.Driver.AllocateUnifiedMemory(f.ctx, 4096)
					} else {
						ptr = f.p.Driver.AllocateMemory(f.ctx, 4096)
					}
					addrs = append(addrs, ptr)
					f.p.Driver.EnqueueMemCopyH2D(q, ptr, pattern(1))
				}
				f.p.Driver.TickLater(f.p.Engine.CurrentTime())
				f.run()
				if migration {
					if err := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(gpus)); err != nil {
						t.Fatal(err)
					}
				}
				sourceFree, _ := f.p.Driver.AvailablePages(1)
				destFree, _ := f.p.Driver.AvailablePages(2)
				r := profileTransfer{Kind: kind, Pages: pages, Cycles: cycles, StartNS: f.now()}
				if migration {
					for _, ptr := range addrs {
						f.addr = ptr
						// Real dirty source write followed by actual single-page movement.
						f.access(1, 0, pattern(2)[:64], true)
						f.access(2, 0, pattern(2)[:64], false)
						if f.snapshot().Page.DeviceID != 2 || !f.snapshot().Page.IsPinned {
							t.Fatal("native copy did not commit/pin")
						}
					}
					for _, h := range f.p.MigrationEpochs.History() {
						if h.Stage != "complete" || h.Bytes != 4096 || !h.SourceRetained {
							t.Fatal("incomplete copy", h)
						}
						times := map[string]float64{}
						for k, v := range h.Times {
							times[k] = v * 1e9
						}
						r.CopyTimes = append(r.CopyTimes, times)
						r.Payload += h.Bytes
					}
					n, _ := f.p.Driver.AvailablePages(1)
					m, _ := f.p.Driver.AvailablePages(2)
					if n != sourceFree || m != destFree-uint64(pages) {
						t.Fatal("quota migration accounting did not retain source/reserve destination", n, m)
					}
					// Every byte, including the dirty line, is checked independently.
					for _, ptr := range addrs {
						f.addr = ptr
						expected := pattern(1)
						copy(expected, pattern(2)[:64])
						f.readPage(2, expected)
					}
				} else {
					var ops []*operation
					for _, ptr := range addrs {
						f.addr = ptr
						lines := 64
						if kind == "rdma64" {
							lines = 1
						}
						for line := 0; line < lines; line++ {
							off := uint64(line * 64)
							ops = append(ops, f.issue(2, off, pattern(1)[off:off+64], false, r.StartNS+1))
							r.Payload += 64
						}
					}
					f.run()
					for _, op := range ops {
						f.verifyOp(op)
					}
				}
				r.EndNS = f.now()
				r.RemoteTransactions = len(f.events(0, isRemote))
				r.PMCPulls = len(f.events(0, isPull))
				for _, e := range f.r.Events {
					if e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" {
						r.PMCRspCount++
						r.PMCRspBytes += e.Bytes
					}
				}
				if migration && (r.PMCPulls != pages*64 || r.PMCRspCount != pages*64 || r.PMCRspBytes != uint64(pages*4096)) {
					t.Fatal("copy traffic accounting mismatch", r)
				}
				if !migration && (r.PMCPulls != 0 || r.RemoteTransactions != int(r.Payload/64)) {
					t.Fatal("demand/copy traffic mixed", r)
				}
				f.addr = first
				f.end()
				pair = append(pair, r)
				results = append(results, r)
			})
		}
		if t.Failed() {
			return
		}
		base, reduced := pair[0], pair[1]
		if reduced.Payload != base.Payload || reduced.RemoteTransactions != base.RemoteTransactions || reduced.EndNS-reduced.StartNS <= base.EndNS-base.StartNS {
			t.Fatalf("link did not slow actual %s: base=%+v reduced=%+v", kind, base, reduced)
		}
		if kind == "rdma64" && base.RemoteTransactions != 1 {
			t.Fatal("not one actual demand RDMA")
		}
		t.Logf("%s bytes=%d baseline_ns=%.0f reduced_ns=%.0f", kind, base.Payload, base.EndNS-base.StartNS, reduced.EndNS-reduced.StartNS)
	}
	if out := os.Getenv("LIBRA_P8U_OUT"); out != "" {
		if err := os.MkdirAll(out, 0755); err != nil {
			t.Fatal(err)
		}
		b, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(out, "native-transfers.json"), append(b, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestP8UDefaultOffParity(t *testing.T) {
	var baseline float64
	for _, explicitZero := range []bool{false, true} {
		var edits []func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder
		if explicitZero {
			edits = append(edits, func(b runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder {
				return b.WithGPUAllocatableBytes(0).WithPCIeLinkCycles(0)
			})
		}
		f := newFixtureGPUs(t, false, 2, edits...)
		start := f.now()
		f.access(2, 0, pattern(1)[:64], false)
		if !explicitZero {
			baseline = f.now() - start
		} else if f.now()-start != baseline {
			t.Fatal("zero experimental settings changed deterministic default timing", baseline, f.now()-start)
		}
		n, ok := f.p.Driver.AvailablePages(2)
		if !ok || n != 1048576 || len(f.events(0, isRemote)) != 1 || len(f.events(0, isPull)) != 0 {
			t.Fatal("default capacity or traffic changed", n)
		}
		f.end()
	}
}
