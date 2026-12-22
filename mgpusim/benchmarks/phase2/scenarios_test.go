package phase2

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	codec "github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestScenarioKernelsAndFIFOOracle(t *testing.T) {
	for _, name := range []string{"paged_consumer", "pressure_stream", "pressure_compute"} {
		k, err := ScenarioKernel(name)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s registers %d/%d LDS%d private%d", name, k.WIVgprCount, k.WFSgprCount, k.WGGroupSegmentByteSize, k.WIPrivateSegmentByteSize)
	}
	m, h, e := referencePaging([]uint32{0, 0, 1, 0}, 1)
	if m != 3 || h != 1 || e != 2 {
		t.Fatal("bad FIFO reference")
	}
}

func TestScenarioRawDemandFrameReuse(t *testing.T) {
	p := codec.DataProfile{Name: "sparse-reuse", Page: make([]byte, 65536)}
	o := ScenarioOptions{Name: "test-reuse", Mode: "raw", Pressure: "none", WorkingPages: 2, Frames: 1, Trace: []uint32{0, 0, 1, 0}, LinkGBps: 16, HBMBanks: 16}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.Misses != 3 || r.Hits != 1 || r.Evictions != 2 || r.HelperInstructions != 0 {
		t.Fatalf("invalid raw paging result: %+v", r)
	}
	if len(r.PageTimings) != len(o.Trace) || r.AcquireCycles == 0 || r.ConsumeCycles == 0 {
		t.Fatal("missing charged GPU clock records")
	}
	t.Logf("raw demand app%.3fus faults%d evictions%d PCIe%d", r.ApplicationUS, r.Misses, r.Evictions, r.PCIeDeclaredBytes)
}

func TestScenarioZeroDemandFrameReuse(t *testing.T) {
	p := codec.DataProfile{Name: "sparse-reuse", Page: make([]byte, 65536)}
	o := ScenarioOptions{Name: "test-reuse", Mode: "zero", Pressure: "none", WorkingPages: 2, Frames: 1, Trace: []uint32{0, 0, 1, 0}, LinkGBps: 16, HBMBanks: 16}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.Misses != 3 || r.Hits != 1 || r.Evictions != 2 || r.HelperInstructions == 0 {
		t.Fatal("persistent helper paging did not execute")
	}
	if len(r.SourceHelperTimings) != int(r.SourcePages)*4 || len(r.DestinationHelperTimings) != int(r.SourcePages)*4 {
		t.Fatal("missing helper clock records")
	}
	t.Logf("zero demand app%.3fus faults%d evictions%d helper instructions%d", r.ApplicationUS, r.Misses, r.Evictions, r.HelperInstructions)
}

func TestActualAllocatorRejectsOversizedResidentWorkingSet(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(1).WithComputeUnitsPerGPU(1, 4).WithPhysicalCompression().Build()
	defer p.Engine.Finished()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.AllocateMemory(ctx, 4*mem.GB-mem.MB)
	defer func() {
		v := recover()
		if v == nil || !strings.Contains(fmt.Sprint(v), "out of memory") {
			t.Fatalf("working set exceeded real available VRAM without OOM: %v", v)
		}
	}()
	p.Driver.AllocateMemory(ctx, 20*65536)
}

func TestScenarioRejectsInsufficientPhysicalBudget(t *testing.T) {
	p := codec.DataProfile{Name: "budget", Page: make([]byte, 65536)}
	o := ScenarioOptions{Mode: "zero", Pressure: "none", WorkingPages: 20, Frames: 2, Trace: []uint32{0}, LinkGBps: 16, HBMBanks: 16, AvailableVRAM: 512 * 1024}
	_, err := RunScenario(o, p)
	if err == nil || !strings.Contains(err.Error(), "scenario needs") {
		t.Fatalf("invalid budget admitted: %v", err)
	}
	o.Mode = "raw"
	o.Trace = []uint32{20}
	if err = validateScenario(o, p); err == nil {
		t.Fatal("out-of-range trace admitted")
	}
}

func TestStridePrefetchOracle(t *testing.T) {
	cases := []struct {
		name  string
		trace []uint32
		pages int
		want  pagingCounts
	}{
		{"forward", []uint32{0, 1, 2, 3, 4, 5, 6, 7}, 8, pagingCounts{3, 5, 6, 8, 5, 5, 0}},
		{"reverse", []uint32{6, 5, 4, 3, 2, 1, 0}, 7, pagingCounts{3, 4, 5, 7, 4, 4, 0}},
		{"wrong", []uint32{0, 1, 2, 0}, 4, pagingCounts{4, 0, 3, 5, 1, 0, 1}},
		{"zero-stride", []uint32{0, 0, 0}, 1, pagingCounts{1, 2, 0, 1, 0, 0, 0}},
		{"upper-bound", []uint32{0, 1, 2, 2}, 3, pagingCounts{3, 1, 1, 3, 0, 0, 0}},
		{"lower-bound", []uint32{2, 1, 0, 0}, 3, pagingCounts{3, 1, 1, 3, 0, 0, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := referenceStridePaging(c.trace, 2, c.pages, true); got != c.want {
				t.Fatalf("got%+v want%+v", got, c.want)
			}
		})
	}
}

func TestStridePrefetchRawGPU(t *testing.T) {
	forward := make([]uint32, 20)
	for i := range forward {
		forward[i] = uint32(i)
	}
	for _, c := range []struct {
		name  string
		pages int
		trace []uint32
	}{
		{"ring-wrap", 20, forward}, {"wrong", 4, []uint32{0, 1, 2, 0}},
		{"reverse", 7, []uint32{6, 5, 4, 3, 2, 1, 0}},
		{"bounds", 3, []uint32{0, 1, 2, 2, 1, 0, 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := ScenarioOptions{Name: c.name, Mode: "raw", Pressure: "none", WorkingPages: c.pages, Frames: 2, Trace: c.trace, LinkGBps: 16, HBMBanks: 16, StridePrefetch: true}
			r, err := RunScenario(o, codec.DataProfile{Name: "stride-test", Page: make([]byte, 65536)})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("GPU stride app%.3fus transfers%d demand%d useful%d late%d unused%d", r.ApplicationUS, r.SourcePages, r.Misses, r.PrefetchUseful, r.PrefetchLate, r.PrefetchUnused)
		})
	}
}

func TestStridePrefetchZeroGPU(t *testing.T) {
	o := ScenarioOptions{Name: "zero-stride", Mode: "zero", Pressure: "none", WorkingPages: 6, Frames: 2, Trace: []uint32{0, 1, 2, 3, 4, 5}, LinkGBps: 16, HBMBanks: 16, StridePrefetch: true, ConsumerRounds: 8192}
	r, err := RunScenario(o, codec.DataProfile{Name: "stride-zero", Page: make([]byte, 65536)})
	if err != nil {
		t.Fatal(err)
	}
	if r.PrefetchIssued != 3 || r.PrefetchUseful != 3 || r.HelperInstructions == 0 {
		t.Fatalf("GPU prefetch did not execute: %+v", r)
	}
	t.Logf("GPU zero stride app%.3fus useful%d late%d", r.ApplicationUS, r.PrefetchUseful, r.PrefetchLate)
	o.Frames = 1
	if err = validateScenario(o, codec.DataProfile{Page: make([]byte, 65536)}); err == nil {
		t.Fatal("single-frame prefetch accepted")
	}
}

func TestScenarioLargeAddressTableBounds(t *testing.T) {
	o := ScenarioOptions{Mode: "raw", Pressure: "none", WorkingPages: 256, Frames: 2, Trace: []uint32{255}, LinkGBps: 16, HBMBanks: 16}
	p := codec.DataProfile{Page: make([]byte, 65536)}
	if err := validateScenario(o, p); err != nil {
		t.Fatal(err)
	}
	// 256 physical addresses end at 0xc800, before the trace at 0xd000.
	if 0xc000+o.WorkingPages*8 > 0xd000 {
		t.Fatal("page table overlaps trace")
	}
	o.WorkingPages = 257
	if err := validateScenario(o, p); err == nil {
		t.Fatal("oversized page table admitted")
	}
}

func TestCompFetchSWStreamWindow4(t *testing.T) {
	p := codec.DataProfile{Name: "sparse-win4", Page: make([]byte, 65536)}
	o := ScenarioOptions{
		Name: "win4-zero", Mode: "zero", Pressure: "none",
		WorkingPages: 8, Frames: 4, StreamWindow: 4,
		StridePrefetch: true, ConsumerRounds: 1024,
		Trace:    []uint32{0, 1, 2, 3, 4, 5, 6, 7},
		LinkGBps: 16, HBMBanks: 16,
	}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.PrefetchIssued == 0 || r.PrefetchUseful == 0 || r.SourcePages != r.DestinationPages {
		t.Fatalf("StreamWindow=4 pipelining failed: %+v", r)
	}
	t.Logf("StreamWindow=4 app%.3fus transfers%d issued%d useful%d late%d", r.ApplicationUS, r.SourcePages, r.PrefetchIssued, r.PrefetchUseful, r.PrefetchLate)
}

func TestCompFetchSWCompressedPoolLocalDecode(t *testing.T) {
	p := codec.DataProfile{Name: "sparse-pool", Page: make([]byte, 65536)}
	o := ScenarioOptions{
		Name: "pool-local-decode", Mode: "zero", Pressure: "none",
		WorkingPages: 4, Frames: 1, CompressedPoolExtents: 16,
		Trace:    []uint32{0, 1, 0, 1},
		LinkGBps: 16, HBMBanks: 16,
	}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.CompressedPoolHits != 2 || r.LocalDecodes != 2 || r.SourcePages != 2 || r.DestinationPages != 2 {
		t.Fatalf("CompressedPool local decode failed: %+v", r)
	}
	t.Logf("CompressedPool app%.3fus poolHits%d localDecodes%d pcieTransfers%d pcieBytes%d", r.ApplicationUS, r.CompressedPoolHits, r.LocalDecodes, r.SourcePages, r.PCIeDeclaredBytes)
}

func TestCompFetchSWAdaptiveBypass(t *testing.T) {
	page := make([]byte, 65536)
	x := uint32(0x12345678)
	for i := 0; i < len(page); i += 4 {
		x = x*1664525 + 1013904223
		page[i] = byte(x)
		page[i+1] = byte(x >> 8)
		page[i+2] = byte(x >> 16)
		page[i+3] = byte(x >> 24)
	}
	p := codec.DataProfile{Name: "random-incompressible", Page: page}
	o := ScenarioOptions{
		Name: "adaptive-random", Mode: "adaptive", Pressure: "none",
		WorkingPages: 8, Frames: 2, StreamWindow: 2,
		Trace:    []uint32{0, 1, 2, 3, 4, 5, 6, 7},
		LinkGBps: 16, HBMBanks: 16,
	}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.SourcePages != 8 || r.DestinationPages != 8 {
		t.Fatalf("Adaptive bypass failed: %+v", r)
	}
	// Raw 8 pages = ~660,608 declared PCIe bytes (64B payload + 16B CDM1 header per packet).
	// Adaptive bypass should match raw within packet/header overhead (~690-710 KB), with 0% wire expansion.
	if r.PCIeDeclaredBytes > 720000 {
		t.Fatalf("Adaptive mode expanded incompressible data: PCIeDeclaredBytes=%d", r.PCIeDeclaredBytes)
	}
	t.Logf("Adaptive random app%.3fus pcieBytes%d", r.ApplicationUS, r.PCIeDeclaredBytes)
}

func TestCompFetchSWEqualVRAMComparison(t *testing.T) {
	p := codec.DataProfile{Name: "sparse-equal-vram", Page: make([]byte, 65536)}
	compOpts := ScenarioOptions{
		Name: "compfetch-sw", Mode: "adaptive", Pressure: "none",
		WorkingPages: 8, Frames: 2, StreamWindow: 4, CompressedPoolExtents: 16,
		StridePrefetch: true,
		Trace:          []uint32{0, 1, 2, 3, 0, 1, 2, 3},
		LinkGBps:       16, HBMBanks: 16,
	}
	rawFrames, budget, err := EqualBudgetRawFrames(compOpts, p)
	if err != nil {
		t.Fatal(err)
	}
	compOpts.AvailableVRAM = budget
	rComp, err := RunScenario(compOpts, p)
	if err != nil {
		t.Fatal(err)
	}
	rawOpts := compOpts
	rawOpts.Name = "raw-prefetch"
	rawOpts.Mode = "raw"
	rawOpts.Frames = rawFrames
	rawOpts.CompressedPoolExtents = 0
	rRaw, err := RunScenario(rawOpts, p)
	if err != nil {
		t.Fatal(err)
	}
	if !rComp.Verified || !rRaw.Verified || rComp.DestinationAllocatedVRAM > budget || rRaw.DestinationAllocatedVRAM > budget {
		t.Fatalf("Equal-VRAM comparison failed: comp=%+v raw=%+v budget=%d", rComp, rRaw, budget)
	}
	t.Logf("Equal-VRAM budget=%d CompFetch(frames=2,pool=16): app%.3fus pcie%d poolHits%d | Raw(frames=%d): app%.3fus pcie%d",
		budget, rComp.ApplicationUS, rComp.PCIeDeclaredBytes, rComp.CompressedPoolHits, rawFrames, rRaw.ApplicationUS, rRaw.PCIeDeclaredBytes)
}

func TestCompFetchSWElasticReclamation(t *testing.T) {
	p := ProfileCryptoRandom()
	o := ScenarioOptions{
		Name: "elastic-reclaim-random", Mode: "adaptive", Pressure: "none",
		WorkingPages: 6, Frames: 2, StreamWindow: 2, CompressedPoolExtents: 64,
		StridePrefetch: false,
		Trace:          []uint32{0, 1, 2, 3, 4, 5, 0, 1, 2, 3, 4, 5},
		LinkGBps:       16, HBMBanks: 16,
	}
	r, err := RunScenario(o, p)
	if err != nil {
		t.Fatal(err)
	}
	// With Frames=2 and PoolExtents=64 (4 reclaimed frames -> 6 active frames),
	// adaptive bypass after probing pages 0..2 reclaims poolBuffer so all 6 pages
	// fit in GPU2 VRAM: Pass 2 hits 6/6 in reclaimed frames -> SourcePages <= 7.
	if !r.Verified || r.SourcePages > 7 || r.Hits < 5 || r.CompressedPoolHits != 0 {
		t.Fatalf("Elastic pool-to-frame reclamation did not trigger: transfers=%d hits=%d poolHits=%d verified=%v",
			r.SourcePages, r.Hits, r.CompressedPoolHits, r.Verified)
	}
	t.Logf("Elastic reclamation: app=%.3fus transfers=%d hits=%d misses=%d pcie=%d",
		r.ApplicationUS, r.SourcePages, r.Hits, r.Misses, r.PCIeDeclaredBytes)
}
