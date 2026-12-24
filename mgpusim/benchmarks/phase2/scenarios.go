// Literature Provenance (Track B Consumer, Adaptive Probe, Pool & Prefetch Kernel — gpu/scenarios.cl):
// Note: Placed in this Go loader rather than scenarios.cl because scenarios_test.go enforces
//       SHA-256 parity between embedded scenarios.cl and compiled scenarios.hsaco.
//   - Adaptive Cache Comp. (Alameldeen & Wood, ISCA '04) & Toggle-Aware (Pekhimenko et al., HPCA '16):
//     4-stage adaptive_update() probe ladder & Elastic Pool-to-Frame Reclamation.
//     Ref: docs/references/2004_ISCA_AdaptiveCacheCompression_Alameldeen.pdf,
//          docs/references/2016_HPCA_ToggleAwareCompression_Pekhimenko.pdf
//   - SMC (Nihaal, ICPP '24), Base-Victim (Gaur et al., ISCA '16), Buddy Compression (Choukse et al., ISCA '19)
//     & LCP (Pekhimenko & Mutlu, MICRO '13): 4 KiB-extent Bimodal CLOCK CompressedPool + local decode.
//     Ref: docs/references/2024_ICPP_SMC_Nihaal.pdf, docs/references/2016_ISCA_BaseVictimCompression_Gaur.pdf,
//          docs/references/2019_ISCA_Buddy-Compression_Choukse.pdf, docs/references/2013_MICRO_LCP_Pekhimenko.pdf
//   - FDP (Srinath et al., HPCA '07): feedback-directed stride prefetch degree tuning (d=0..4).
//     Ref: docs/references/2007_HPCA_FeedbackDirectedPrefetching_Srinath.pdf
//   - PADC (Lee et al., MICRO '08): demand-first HighPrio arbitration over speculative prefetches.
//     Ref: docs/references/2008_MICRO_PADC_Lee.pdf
//   - HPAC (Ebrahimi et al., MICRO '09): congestion telemetry throttling (0xe008).
//     Ref: docs/references/2009_MICRO_CoordinatedPrefetching_Ebrahimi.pdf
//   - Comp.-Prefetch Interactions (Alameldeen & Wood, HPCA '07): overlapping SW codecs behind prefetch.
//     Ref: docs/references/2007_HPCA_CompressionPrefetchInteractions_Alameldeen.pdf
package phase2

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"strings"
	"time"

	"github.com/sarchlab/akita/v3/mem/dram"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	codec "github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/compression/physical"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

//go:embed gpu/scenarios.cl
var scenarioSource []byte

//go:embed gpu/scenarios.hsaco
var scenarioCode []byte

//go:embed gpu/scenarios.sha256
var scenarioManifest string

const ScenarioProtocol = "gpu-demand-paging-v3"

type ScenarioOptions struct {
	Name, Mode, Pressure                         string // raw, raw-reserved, zero, bdi, fpshuffle, adaptive; none, stream, compute
	WorkingPages, Frames, ConsumerRounds         int
	StreamWindow                                 int  // 1..4 in-flight pages (0 defaults to 1).
	CompressedPoolExtents                        int  // Number of 4 KiB extents in GPU2 compressed victim pool (0 disables).
	VerifyCRC                                    bool // Default false passes FLAG_SKIP_CRC (8); true checks CRC32.
	DedicatedHelperCUs                           bool // Exclusive reservation ablation; default shares normal CU resources.
	StridePrefetch                               bool // Feedback-directed 2-way stride lookahead.
	Trace                                        []uint32
	LinkGBps                                     float64
	HBMBanks                                     int
	AvailableVRAM                                uint64 // Remaining GPU2 memory; the rest is allocated to an inactive reservation.
	PressureWaves, PressureSteps, PressureRounds int
}

type ScenarioResult struct {
	SourceHelperTimings, DestinationHelperTimings                                                     []HelperTiming
	Options                                                                                           ScenarioOptions
	Protocol, Profile, ProfileSHA256, ConsumerSHA256, CodecSHA256                                     string
	SetupUS, ApplicationUS, DriverUS, BackgroundUS, JointUS, KernelResidentOverlapUS                  float64
	HostSeconds                                                                                       float64
	Misses, Hits, Evictions, SourcePages, DestinationPages                                            uint32
	PrefetchIssued, PrefetchUseful, PrefetchLate, PrefetchUnused                                      uint32
	CompressedPoolHits, CompressedPoolMisses, CompressedPoolEvictions, LocalDecodes                   uint32
	PagingStateBytes                                                                                  int
	PageTimings                                                                                       []PageTiming
	AcquireCycles, PrefetchPublishCycles, ConsumeCycles                                               uint64
	WorkingSetBytes, AvailableVRAM, ReservedVRAM, SourceAllocatedVRAM, DestinationAllocatedVRAM       uint64
	ControllerSRAMBytes                                                                               int
	Source, Destination                                                                               physical.Stats
	HBM                                                                                               codec.HBMStats
	MaxDestinationHBMQueueOccupancy                                                                   float64
	PCIeDeclaredBytes, Instructions, HelperInstructions, ConsumerInstructions, BackgroundInstructions uint64
	ConsumerCUs, BackgroundCUs                                                                        int
	Verified                                                                                          bool
}

// PageTiming contains charged GPU core-clock samples, not host timestamps.
type PageTiming struct{ Begin, Ready, ConsumeBegin, ConsumeEnd uint64 }

// HelperTiming is written by GPU workers into a bounded 64-record profiling ring.
type HelperTiming struct {
	Begin, TransformEnd, CRCEnd uint64
	Reserved                    uint64
	Operation, Sequence, Size   uint32
	Padding                     [5]uint32
}

type consumerArgs struct {
	SourceRoot, DestinationRoot, Backing, Frames, Results, Profile driver.Ptr
	Accesses, Slots, Rounds, Config, Pages, PoolExtents            uint32
	OffsetX, OffsetY, OffsetZ                                      int64
}
type pressureArgs struct {
	Input, Output             driver.Ptr
	Steps, Rounds             uint32
	OffsetX, OffsetY, OffsetZ int64
}

func ScenarioCodeSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(scenarioCode)) }
func ScenarioKernel(name string) (*insts.HsaCo, error) {
	for filename, data := range map[string][]byte{"scenarios.cl": scenarioSource, "scenarios.hsaco": scenarioCode} {
		if !strings.Contains(scenarioManifest, fmt.Sprintf("%x  %s", sha256.Sum256(data), filename)) {
			return nil, fmt.Errorf("stale scenario kernel: rebuild gpu/build.sh")
		}
	}
	k := kernels.LoadProgramFromMemory(scenarioCode, name)
	if k == nil || k.WIPrivateSegmentByteSize != 0 {
		return nil, fmt.Errorf("missing/spilling scenario kernel %s", name)
	}
	return k, nil
}

func validateScenario(o ScenarioOptions, profile codec.DataProfile) error {
	if len(profile.Page) != codec.PageSize || o.WorkingPages < 1 || o.WorkingPages > 256 || o.Frames < 1 || o.Frames > 64 || len(o.Trace) < 1 || len(o.Trace) > 256 || o.ConsumerRounds < 0 || o.ConsumerRounds > 65536 || o.LinkGBps <= 0 || math.IsNaN(o.LinkGBps) || math.IsInf(o.LinkGBps, 0) || o.HBMBanks < 1 || o.HBMBanks > 16 {
		return fmt.Errorf("invalid scenario geometry")
	}
	win := o.StreamWindow
	if win == 0 {
		win = 1
	}
	if win < 1 || win > physical.MaxStreamWindow {
		return fmt.Errorf("invalid stream window")
	}
	if o.CompressedPoolExtents < 0 || o.CompressedPoolExtents > 4096 {
		return fmt.Errorf("invalid compressed pool extents")
	}
	if o.StridePrefetch && o.Frames < 2 {
		return fmt.Errorf("stride prefetch requires at least two resident frames")
	}
	if o.Mode != "raw" && o.Mode != "raw-reserved" && o.Mode != "zero" && o.Mode != "bdi" && o.Mode != "fpshuffle" && o.Mode != "adaptive" {
		return fmt.Errorf("invalid scenario mode")
	}
	if o.CompressedPoolExtents > 0 && (o.Mode == "raw" || o.Mode == "raw-reserved") {
		return fmt.Errorf("compressed pool requires compression mode")
	}
	if o.AvailableVRAM != 0 && (o.AvailableVRAM%65536 != 0 || o.AvailableVRAM > 4*mem.GB) {
		return fmt.Errorf("invalid available VRAM")
	}
	if o.Pressure != "none" && o.Pressure != "stream" && o.Pressure != "compute" {
		return fmt.Errorf("invalid pressure workload")
	}
	if o.Pressure != "none" && (o.PressureWaves < 4 || o.PressureWaves > 48 || o.PressureWaves%4 != 0 || o.PressureSteps < 1 || o.PressureSteps > 4096 || o.PressureRounds < 1 || o.PressureRounds > 65536) {
		return fmt.Errorf("invalid pressure launch")
	}
	for _, page := range o.Trace {
		if int(page) >= o.WorkingPages {
			return fmt.Errorf("trace outside backing allocation")
		}
	}
	return nil
}

// RunScenario executes GPU software paging, not native UVM or trace callbacks.
// The consumer publishes remote VRAM commands and stalls in actual instructions.
func RunScenario(o ScenarioOptions, profile codec.DataProfile) (ScenarioResult, error) {
	r := ScenarioResult{Options: o, Protocol: ScenarioProtocol, Profile: profile.Name, ProfileSHA256: fmt.Sprintf("%x", sha256.Sum256(profile.Page)), ConsumerSHA256: ScenarioCodeSHA256(), CodecSHA256: codec.PersistentCodeSHA256()}
	if err := validateScenario(o, profile); err != nil {
		return r, err
	}
	r.PagingStateBytes = 64 + o.Frames*8
	wall := time.Now()
	consumer, err := ScenarioKernel("paged_consumer")
	if err != nil {
		return r, err
	}
	helper, err := codec.PersistentKernel()
	if err != nil {
		return r, err
	}
	win := o.StreamWindow
	if win == 0 {
		win = 1
	}
	helpers := o.Mode == "zero" || o.Mode == "bdi" || o.Mode == "fpshuffle" || o.Mode == "adaptive"
	id := codec.CodecZeroMask
	var adaptive uint32
	switch o.Mode {
	case "bdi":
		id = codec.CodecSIMTBDI
	case "fpshuffle":
		id = codec.CodecFPShuffle
	case "adaptive":
		id = codec.CodecZeroMask
		adaptive = 1
	case "raw", "raw-reserved":
		id = codec.CodecBypass
	}
	var bgKernel *insts.HsaCo
	if o.Pressure != "none" {
		bgKernel, err = ScenarioKernel("pressure_" + o.Pressure)
		if err != nil {
			return r, err
		}
	}
	available := o.AvailableVRAM
	if available == 0 {
		available = 4 * mem.GB
	}
	required := uint64(o.Frames+3)*65536 + preparedVRAM(consumer)
	if helpers {
		required += uint64(win+2)*65536 + preparedVRAM(helper)
	}
	if o.CompressedPoolExtents > 0 {
		required += roundPage(uint64(o.CompressedPoolExtents) * 4096)
	}
	if bgKernel != nil {
		inputBytes := uint64(o.PressureWaves * o.PressureSteps * 256)
		outputBytes := inputBytes
		if o.Pressure == "compute" {
			outputBytes = uint64(o.PressureWaves * 256)
		}
		required += roundPage(inputBytes) + roundPage(outputBytes) + preparedVRAM(bgKernel)
	}
	// The allocator starts one page beyond the physical aperture base.
	if required+65536 > available {
		return r, fmt.Errorf("scenario needs %d bytes plus allocator guard, available %d", required, available)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithComputeUnitsPerGPU(4, 4).WithMemoryBanksPerGPU(o.HBMBanks).WithPCIeLinkCycles(pcieLinkCyclesForGBps(o.LinkGBps)).WithPCIeBandwidth(uint64(o.LinkGBps * 1e9)).WithGlobalStorage(mem.NewStorage(13 * mem.GB)).WithPhysicalCompression().Build()
	ctx := p.Driver.Init()
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	setup := p.Engine.CurrentTime()
	r.AvailableVRAM = o.AvailableVRAM
	if r.AvailableVRAM == 0 {
		r.AvailableVRAM = 4 * mem.GB
	}
	r.ReservedVRAM = 4*mem.GB - r.AvailableVRAM
	p.Driver.SelectGPU(ctx, 2)
	if r.ReservedVRAM > 0 {
		p.Driver.AllocateMemory(ctx, r.ReservedVRAM)
	}
	alloc := func(gpu int, n uint64) driver.Ptr {
		p.Driver.SelectGPU(ctx, gpu)
		v := p.Driver.AllocateMemory(ctx, n)
		n = (n + 65535) &^ uint64(65535)
		if gpu == 1 {
			r.SourceAllocatedVRAM += n
		} else {
			r.DestinationAllocatedVRAM += n
		}
		pa, e := p.Driver.PhysicalAddress(ctx, v)
		if e != nil {
			panic(e)
		}
		if pa+n > uint64(gpu+1)*4*mem.GB {
			panic("allocation crosses GPU address aperture")
		}
		return v
	}
	pa := func(v driver.Ptr) uint64 {
		x, e := p.Driver.PhysicalAddress(ctx, v)
		if e != nil {
			panic(e)
		}
		return x
	}
	type buffers struct{ root, input, encoded, scratch, crc driver.Ptr }
	a, b := buffers{}, buffers{}
	a.root, b.root = alloc(1, 65536), alloc(2, 65536)
	a.input = alloc(1, uint64(o.WorkingPages)*65536)
	b.input = alloc(2, uint64(o.Frames)*65536)
	resultBuffer := alloc(2, 65536)
	profileBuffer := alloc(2, 65536)
	var poolBuffer driver.Ptr
	if helpers {
		a.encoded, a.scratch, a.crc = alloc(1, uint64(win)*65536), alloc(1, 65536), alloc(1, 65536)
		b.encoded, b.scratch, b.crc = alloc(2, uint64(win)*65536), alloc(2, 65536), alloc(2, 65536)
	}
	if o.CompressedPoolExtents > 0 {
		poolBuffer = alloc(2, uint64(o.CompressedPoolExtents)*4096)
	}
	input := generateWorkingSet(profile, o.WorkingPages)
	for page := 0; page < o.WorkingPages; page++ {
		for k := 0; k < 4; k++ {
			binary.LittleEndian.PutUint32(input[page*65536+(k+1)*16384-4:], uint32(0xcafe0000+page*4+k))
		}
	}
	r.WorkingSetBytes = uint64(len(input))
	scfg := physical.Config{RootPA: pa(a.root), Workers: 4, Depth: 16, Jobs: 4 * win, StreamWindow: win, Source: true, Raw: !helpers, Streaming: true, PollCycles: 64}
	dcfg := scfg
	dcfg.RootPA = pa(b.root)
	dcfg.Source = false
	sa, da := p.GPUs[0].PhysicalDMA, p.GPUs[1].PhysicalDMA
	sa.Peer, da.Peer = da.Link, sa.Link
	if err = sa.Configure(scfg); err != nil {
		return r, err
	}
	if err = da.Configure(dcfg); err != nil {
		return r, err
	}
	sourceRoot, destRoot := make([]byte, 65536), make([]byte, 65536)
	for page := 0; page < o.WorkingPages; page++ {
		binary.LittleEndian.PutUint64(sourceRoot[0xc000+page*8:], pa(a.input+driver.Ptr(page*65536)))
	}
	for frame := 0; frame < o.Frames; frame++ {
		binary.LittleEndian.PutUint64(destRoot[0xc000+frame*8:], pa(b.input+driver.Ptr(frame*65536)))
	}
	maxSlots := o.Frames + o.CompressedPoolExtents/16
	if maxSlots > 64 {
		maxSlots = 64
	}
	for frame := o.Frames; frame < maxSlots; frame++ {
		binary.LittleEndian.PutUint64(destRoot[0xc000+frame*8:], pa(poolBuffer+driver.Ptr((frame-o.Frames)*65536)))
	}
	for i, v := range o.Trace {
		binary.LittleEndian.PutUint32(destRoot[0xd000+i*4:], v)
	}
	binary.LittleEndian.PutUint64(destRoot[0xe020:], uint64(b.encoded))
	binary.LittleEndian.PutUint64(destRoot[0xe028:], uint64(poolBuffer))
	for w := 0; w < 4; w++ {
		var d physical.Descriptor
		d.Set32(4, 1)
		d.Set32(32, uint32(id))
		d.Set32(56, 1)
		d.Set32(44, 4) // Enable charged GPU timestamp writes in the root allocation.
		if helpers {
			d.Set64(16, uint64(a.encoded)+uint64(w*16384))
			d.Set64(24, uint64(a.scratch)+uint64(w*1024))
			d.Set64(72, pa(a.encoded+driver.Ptr(w*16384)))
			d.Set64(80, pa(b.encoded+driver.Ptr(w*16384)))
			d.Set64(104, uint64(b.scratch)+uint64(w*1024))
			d.Set64(120, uint64(b.encoded)+uint64(w*16384))
		}
		copy(sourceRoot[0x9000+w*128:], d[:])
		copy(destRoot[0x9000+w*128:], d[:])
	}
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.MemCopyH2D(ctx, a.root, sourceRoot)
	p.Driver.MemCopyH2D(ctx, a.input, input)
	p.Driver.SelectGPU(ctx, 2)
	p.Driver.MemCopyH2D(ctx, b.root, destRoot)
	if helpers {
		p.Driver.SelectGPU(ctx, 1)
		p.Driver.MemCopyH2D(ctx, a.crc, codec.PersistentCRCTable())
		p.Driver.SelectGPU(ctx, 2)
		p.Driver.MemCopyH2D(ctx, b.crc, codec.PersistentCRCTable())
	}
	var backgroundInput []byte
	var bgInput, bgOutput driver.Ptr
	if o.Pressure != "none" {
		backgroundInput = make([]byte, o.PressureWaves*o.PressureSteps*256)
		for i := range backgroundInput {
			backgroundInput[i] = byte(i*37 + i/251)
		}
		bgInput = alloc(2, uint64(len(backgroundInput)))
		outSize := len(backgroundInput)
		if o.Pressure == "compute" {
			outSize = o.PressureWaves * 256
		}
		bgOutput = alloc(2, uint64(outSize))
		p.Driver.SelectGPU(ctx, 2)
		p.Driver.MemCopyH2D(ctx, bgInput, backgroundInput)
	}
	prepare := func(gpu int, k *insts.HsaCo, grid [3]uint32, wg [3]uint16, args interface{}) (*driver.PreparedKernel, error) {
		p.Driver.SelectGPU(ctx, gpu)
		v, e := p.Driver.PrepareKernel(ctx, k, grid, wg, args)
		n := preparedVRAM(k)
		if gpu == 1 {
			r.SourceAllocatedVRAM += n
		} else {
			r.DestinationAllocatedVRAM += n
		}
		return v, e
	}
	var sk, dk *driver.PreparedKernel
	if helpers {
		x := codec.PersistentArgs{OCQ: a.root, IDQ: a.root + driver.Ptr(scfg.RingBytes()), CRCTable: a.crc, Depth: 16}
		y := codec.PersistentArgs{OCQ: b.root, IDQ: b.root + driver.Ptr(dcfg.RingBytes()), CRCTable: b.crc, Depth: 16}
		sk, err = prepare(1, helper, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &x)
		if err != nil {
			return r, err
		}
		dk, err = prepare(2, helper, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &y)
		if err != nil {
			return r, err
		}
	}
	var bg *driver.PreparedKernel
	if bgKernel != nil {
		x := pressureArgs{Input: bgInput, Output: bgOutput, Steps: uint32(o.PressureSteps), Rounds: uint32(o.PressureRounds)}
		bg, err = prepare(2, bgKernel, [3]uint32{uint32(o.PressureWaves * 64), 1, 1}, [3]uint16{256, 1, 1}, &x)
		if err != nil {
			return r, err
		}
	}
	flagsMask := uint32(8)
	if o.VerifyCRC {
		flagsMask = 0
	}
	var config uint32
	if helpers {
		config |= 1
	}
	if o.StridePrefetch {
		config |= 1 << 1
	}
	config |= uint32(win&7) << 2
	config |= (flagsMask & 15) << 5
	config |= (uint32(id) & 15) << 9
	config |= (adaptive & 1) << 13
	x := consumerArgs{
		SourceRoot: a.root, DestinationRoot: b.root, Backing: a.input, Frames: b.input,
		Results: resultBuffer, Profile: profileBuffer,
		Accesses: uint32(len(o.Trace)), Slots: uint32(o.Frames), Rounds: uint32(o.ConsumerRounds),
		Config: config, Pages: uint32(o.WorkingPages), PoolExtents: uint32(o.CompressedPoolExtents),
	}
	ck, err := prepare(2, consumer, [3]uint32{64, 1, 1}, [3]uint16{64, 1, 1}, &x)
	if err != nil {
		return r, err
	}
	if r.DestinationAllocatedVRAM > r.AvailableVRAM {
		return r, fmt.Errorf("scenario exceeds actual available VRAM")
	}
	r.ControllerSRAMBytes = scfg.SRAMBytes() + dcfg.SRAMBytes()
	r.SetupUS = float64(p.Engine.CurrentTime()-setup) * 1e6
	observer := codec.NewSIMTObserver(p.Engine, 1e9)
	observer.AllowTemporalMemory = true
	hbm := codec.NewSIMTHBMObserver()
	probe := &scenarioProbe{result: &r}
	for gpuIndex, g := range p.GPUs {
		for _, c := range g.CUs {
			c.AcceptHook(observer)
		}
		for _, d := range g.MemControllers {
			d.AcceptHook(hbm)
			if gpuIndex == 1 {
				probe.drams = append(probe.drams, d.(*dram.MemController))
				d.AcceptHook(probe)
			}
		}
		for _, port := range g.Domain.Ports() {
			port.AcceptHook(probe)
		}
	}
	if (helpers && o.DedicatedHelperCUs) || o.Mode == "raw-reserved" {
		for _, g := range p.GPUs {
			for i := 0; i < 4; i++ {
				g.CUs[i].(*cu.ComputeUnit).SetHelperReserved(true)
			}
		}
	}
	queue := func(gpu int, helperRole bool) *driver.CommandQueue {
		p.Driver.SelectGPU(ctx, gpu)
		q := p.Driver.CreateCommandQueue(ctx)
		q.Helper = helperRole
		if helperRole {
			q.CUMask = 15
		} else if (helpers && o.DedicatedHelperCUs) || o.Mode == "raw-reserved" {
			q.CUMask = 0xfff0
		}
		return q
	}
	var sq, dq, bq *driver.CommandQueue
	if helpers {
		sq, dq = queue(1, true), queue(2, true)
	}
	if bg != nil {
		bq = queue(2, false)
	}
	cq := queue(2, false)
	start := p.Engine.CurrentTime()
	hbm.Boundary("scenario", true)
	probe.active = true
	sa.Start(start)
	da.Start(start)
	if helpers {
		if err = p.Driver.EnqueuePreparedKernel(sq, sk); err != nil {
			return r, err
		}
		if err = p.Driver.EnqueuePreparedKernel(dq, dk); err != nil {
			return r, err
		}
	}
	if bg != nil {
		if err = p.Driver.EnqueuePreparedKernel(bq, bg); err != nil {
			return r, err
		}
	}
	if err = p.Driver.EnqueuePreparedKernel(cq, ck); err != nil {
		return r, err
	}
	p.Driver.DrainCommandQueue(cq)
	if helpers {
		p.Driver.DrainCommandQueue(sq)
		p.Driver.DrainCommandQueue(dq)
	} else {
		select {
		case <-sa.Completion:
		case <-time.After(5 * time.Minute):
			return r, fmt.Errorf("raw demand DMA did not quiesce")
		}
		select {
		case <-da.Completion:
		case <-time.After(5 * time.Minute):
			return r, fmt.Errorf("raw demand destination did not quiesce")
		}
	}
	if bg != nil {
		p.Driver.DrainCommandQueue(bq)
	}
	r.DriverUS = float64(p.Engine.CurrentTime()-start) * 1e6
	probe.active = false
	hbm.Boundary("scenario", false)
	r.HBM = hbm.Phases["scenario"]
	if !sa.Done || !da.Done || sa.Err != nil || da.Err != nil {
		return r, fmt.Errorf("demand DMA incomplete: %v / %v", sa.Err, da.Err)
	}
	r.Source, r.Destination = sa.Stats, da.Stats
	r.SourcePages, r.DestinationPages = sa.CompletedPages(), da.CompletedPages()
	consumerCUs, backgroundCUs := map[string]bool{}, map[string]bool{}
	var cfirst, clast, bfirst, blast, dfirst, dlast sim.VTimeInSec
	for _, s := range observer.Snapshot() {
		r.Instructions += s.Instructions
		switch s.Kernel {
		case "paged_consumer":
			r.ConsumerInstructions += s.Instructions
			consumerCUs[s.CU] = true
			cfirst, clast = span(cfirst, clast, s.FirstIssue, s.LastComplete)
		case "persistent_codec":
			r.HelperInstructions += s.Instructions
			if strings.HasPrefix(s.CU, "GPU[2]") {
				dfirst, dlast = span(dfirst, dlast, s.FirstIssue, s.LastComplete)
			}
		default:
			r.BackgroundInstructions += s.Instructions
			backgroundCUs[s.CU] = true
			bfirst, blast = span(bfirst, blast, s.FirstIssue, s.LastComplete)
		}
	}
	r.ConsumerCUs, r.BackgroundCUs = len(consumerCUs), len(backgroundCUs)
	r.ApplicationUS = float64(clast-cfirst) * 1e6
	if bg != nil {
		r.BackgroundUS = float64(blast-bfirst) * 1e6
		lo, hi := math.Max(float64(bfirst), float64(dfirst)), math.Min(float64(blast), float64(dlast))
		if hi > lo {
			r.KernelResidentOverlapUS = (hi - lo) * 1e6
		}
	}
	first, last := cfirst, clast
	if bg != nil {
		if bfirst < first {
			first = bfirst
		}
		if blast > last {
			last = blast
		}
	}
	r.JointUS = float64(last-first) * 1e6
	if r.ConsumerInstructions == 0 || helpers && r.HelperInstructions == 0 || bg != nil && r.BackgroundInstructions == 0 || len(observer.Errors) > 0 {
		return r, fmt.Errorf("missing instruction execution or invalid memory trace: %v", observer.Errors)
	}
	p.Driver.MarkExternalDeviceWrite(ctx)
	got := make([]uint32, len(o.Trace)*64)
	p.Driver.MemCopyD2H(ctx, got, resultBuffer)
	for i, page := range o.Trace {
		for lane := 0; lane < 64; lane++ {
			want := consumerWord(input[int(page)*65536:(int(page)+1)*65536], lane, o.ConsumerRounds)
			if got[i*64+lane] != want {
				return r, fmt.Errorf("paged consumer mismatch access%d page%d lane%d", i, page, lane)
			}
		}
	}
	var counters [20]uint32
	p.Driver.MemCopyD2H(ctx, &counters, b.root+0xe300)
	r.Misses, r.Hits, r.Evictions = counters[0], counters[1], counters[2]
	r.PrefetchIssued, r.PrefetchUseful, r.PrefetchLate, r.PrefetchUnused = counters[4], counters[5], counters[6], counters[7]
	r.CompressedPoolHits, r.CompressedPoolMisses, r.CompressedPoolEvictions, r.LocalDecodes = counters[9], counters[14], counters[15], counters[16]
	if win == 1 && o.CompressedPoolExtents == 0 && o.Mode != "adaptive" {
		want := referenceStridePaging(o.Trace, o.Frames, o.WorkingPages, o.StridePrefetch)
		gotCounts := pagingCounts{r.Misses, r.Hits, r.Evictions, counters[3], r.PrefetchIssued, r.PrefetchUseful, r.PrefetchUnused}
		if gotCounts != want || r.SourcePages != want.Transfers || r.DestinationPages != want.Transfers || r.PrefetchLate > r.PrefetchUseful || counters[8] != 0 {
			return r, fmt.Errorf("paging counts differ: got%+v transfers%d/%d late%d want%+v", gotCounts, r.SourcePages, r.DestinationPages, r.PrefetchLate, want)
		}
	} else {
		if r.SourcePages != counters[3] || r.DestinationPages != counters[3] || r.PrefetchLate > r.PrefetchUseful {
			return r, fmt.Errorf("paging counts mismatch: transfers %d/%d state %d late %d useful %d", r.SourcePages, r.DestinationPages, counters[3], r.PrefetchLate, r.PrefetchUseful)
		}
	}
	tags := make([]uint32, maxSlots)
	resident := make([]byte, o.Frames*65536)
	p.Driver.MemCopyD2H(ctx, tags, b.root+0xe100)
	p.Driver.MemCopyD2H(ctx, resident, b.input)
	var poolMem []byte
	if maxSlots > o.Frames {
		poolMem = make([]byte, (maxSlots-o.Frames)*65536)
		p.Driver.MemCopyD2H(ctx, poolMem, poolBuffer)
	}
	for slot, page := range tags {
		if page == ^uint32(0) {
			continue
		}
		var gotFrame []byte
		if slot < o.Frames {
			gotFrame = resident[slot*65536 : (slot+1)*65536]
		} else {
			off := (slot - o.Frames) * 65536
			gotFrame = poolMem[off : off+65536]
		}
		if int(page) >= o.WorkingPages || !bytes.Equal(gotFrame, input[int(page)*65536:(int(page)+1)*65536]) {
			return r, fmt.Errorf("resident frame mismatch slot%d tag%d", slot, page)
		}
	}
	if bg != nil {
		if err = validatePressure(p.Driver, ctx, o, backgroundInput, bgOutput); err != nil {
			return r, err
		}
	}
	if helpers {
		n := int(r.SourcePages)
		if n > 16 {
			n = 16
		}
		r.SourceHelperTimings = make([]HelperTiming, n*4)
		r.DestinationHelperTimings = make([]HelperTiming, n*4)
		p.Driver.MemCopyD2H(ctx, r.SourceHelperTimings, a.root+0xf000)
		p.Driver.MemCopyD2H(ctx, r.DestinationHelperTimings, b.root+0xf000)
		for _, records := range [][]HelperTiming{r.SourceHelperTimings, r.DestinationHelperTimings} {
			for _, record := range records {
				if record.Operation < 1 || record.Operation > 2 || record.TransformEnd < record.Begin || record.CRCEnd < record.TransformEnd {
					return r, fmt.Errorf("invalid GPU helper timestamps: %+v", record)
				}
			}
		}
	}
	r.PageTimings = make([]PageTiming, len(o.Trace))
	p.Driver.MemCopyD2H(ctx, r.PageTimings, profileBuffer)
	for _, timing := range r.PageTimings {
		if timing.Ready < timing.Begin || timing.ConsumeBegin < timing.Ready || timing.ConsumeEnd <= timing.ConsumeBegin {
			return r, fmt.Errorf("non-monotonic GPU paging timestamps: %+v", timing)
		}
		r.AcquireCycles += timing.Ready - timing.Begin
		r.PrefetchPublishCycles += timing.ConsumeBegin - timing.Ready
		r.ConsumeCycles += timing.ConsumeEnd - timing.ConsumeBegin
	}
	r.Verified = true
	r.HostSeconds = time.Since(wall).Seconds()
	return r, nil
}

func pcieLinkCyclesForGBps(gbps float64) int {
	switch {
	case gbps >= 32:
		return 2 // 64 B / 2 cycles @ 1 GHz = 32 GB/s (PCIe Gen4 x16)
	case gbps >= 16:
		return 4 // 64 B / 4 cycles @ 1 GHz = 16 GB/s (PCIe Gen3 x16)
	case gbps >= 8:
		return 8 // 64 B / 8 cycles @ 1 GHz = 8 GB/s (PCIe Gen3 x8 / contended share)
	default:
		return 16 // 64 B / 16 cycles @ 1 GHz = 4 GB/s (PCIe Gen3 x4 / contended share)
	}
}

func roundPage(n uint64) uint64 { return (n + 65535) &^ uint64(65535) }
func preparedVRAM(k *insts.HsaCo) uint64 {
	return roundPage(uint64(len(k.Data))) + roundPage(k.KernargSegmentByteSize) + 65536
}

func estimateDestinationVRAM(o ScenarioOptions) (uint64, error) {
	consumer, err := ScenarioKernel("paged_consumer")
	if err != nil {
		return 0, err
	}
	win := o.StreamWindow
	if win == 0 {
		win = 1
	}
	total := uint64(o.Frames+3)*65536 + preparedVRAM(consumer)
	helpers := o.Mode == "zero" || o.Mode == "bdi" || o.Mode == "fpshuffle" || o.Mode == "adaptive"
	if helpers {
		helper, err := codec.PersistentKernel()
		if err != nil {
			return 0, err
		}
		total += uint64(win+2)*65536 + preparedVRAM(helper)
	}
	if o.CompressedPoolExtents > 0 {
		total += roundPage(uint64(o.CompressedPoolExtents) * 4096)
	}
	if o.Pressure != "none" && o.Pressure != "" {
		bgKernel, err := ScenarioKernel("pressure_" + o.Pressure)
		if err != nil {
			return 0, err
		}
		inputBytes := uint64(o.PressureWaves * o.PressureSteps * 256)
		outputBytes := inputBytes
		if o.Pressure == "compute" {
			outputBytes = uint64(o.PressureWaves * 256)
		}
		total += roundPage(inputBytes) + roundPage(outputBytes) + preparedVRAM(bgKernel)
	}
	return total, nil
}

// EqualBudgetRawFrames computes the exact DestinationAllocatedVRAM of compOpts
// and returns the number of uncompressed frames a Raw / Raw+Prefetch run can
// fit in the same GPU2 VRAM budget.
func EqualBudgetRawFrames(compOpts ScenarioOptions, profile codec.DataProfile) (int, uint64, error) {
	if err := validateScenario(compOpts, profile); err != nil {
		return 0, 0, err
	}
	compVRAM, err := estimateDestinationVRAM(compOpts)
	if err != nil {
		return 0, 0, err
	}
	rawOpts := compOpts
	rawOpts.Mode = "raw"
	rawOpts.CompressedPoolExtents = 0
	rawOpts.Frames = 0
	rawBase, err := estimateDestinationVRAM(rawOpts)
	if err != nil {
		return 0, 0, err
	}
	if compVRAM <= rawBase+65536 {
		return 1, compVRAM + 65536, nil
	}
	return int((compVRAM - rawBase) / 65536), compVRAM + 65536, nil
}

func span(first, last, a, b sim.VTimeInSec) (sim.VTimeInSec, sim.VTimeInSec) {
	if first == 0 || a < first {
		first = a
	}
	if b > last {
		last = b
	}
	return first, last
}
func consumerWord(page []byte, lane, rounds int) uint32 {
	acc := uint32(lane + 1)
	for s := 0; s < 256; s++ {
		acc = bits.RotateLeft32(acc, 5) + binary.LittleEndian.Uint32(page[s*256+lane*4:])
	}
	for i := 0; i < rounds; i++ {
		acc = bits.RotateLeft32(acc, 5)*1664525 + 1013904223
	}
	return acc
}

// Correctness oracle only; runtime policy executes in scenarios.cl.
type pagingCounts struct{ Misses, Hits, Evictions, Transfers, Issued, Useful, Unused uint32 }

func referencePaging(trace []uint32, frames int) (misses, hits, evictions uint32) {
	r := referenceStridePaging(trace, frames, 0, false)
	return r.Misses, r.Hits, r.Evictions
}
func referenceStridePaging(trace []uint32, frames, pages int, prefetch bool) pagingCounts {
	var r pagingCounts
	tags, flags := make([]int, frames), make([]bool, frames)
	for i := range tags {
		tags[i] = -1
	}
	victim, previous, stride, confidence := 0, -1, 0, 0
	lookup := func(page int) int {
		for i, t := range tags {
			if t == page {
				return i
			}
		}
		return -1
	}
	assign := func(page, protect int, speculative bool) int {
		slot := victim
		if slot == protect {
			slot = (slot + 1) % frames
		}
		victim = (slot + 1) % frames
		if tags[slot] >= 0 {
			r.Evictions++
		}
		if flags[slot] {
			r.Unused++
		}
		tags[slot], flags[slot] = page, speculative
		r.Transfers++
		return slot
	}
	for access, p := range trace {
		page := int(p)
		slot := lookup(page)
		if slot < 0 {
			r.Misses++
			slot = assign(page, -1, false)
		} else {
			r.Hits++
			if flags[slot] {
				r.Useful++
				flags[slot] = false
			}
		}
		if !prefetch {
			continue
		}
		delta, nextConfidence := 0, 0
		if previous >= 0 {
			delta = page - previous
			if delta != 0 {
				nextConfidence = 1
				if delta == stride {
					nextConfidence = confidence + 1
					if nextConfidence > 2 {
						nextConfidence = 2
					}
				}
			}
		}
		previous, stride, confidence = page, delta, nextConfidence
		next := page + delta
		if confidence == 2 && next >= 0 && next < pages && access+1 < len(trace) && lookup(next) < 0 {
			assign(next, slot, true)
			r.Issued++
		}
	}
	for _, f := range flags {
		if f {
			r.Unused++
		}
	}
	return r
}

func validatePressure(d *driver.Driver, ctx *driver.Context, o ScenarioOptions, input []byte, out driver.Ptr) error {
	if o.Pressure == "stream" {
		got := make([]uint32, len(input)/4)
		d.MemCopyD2H(ctx, got, out)
		for i, v := range got {
			if v != bits.RotateLeft32(binary.LittleEndian.Uint32(input[i*4:]), 1)^0x9e3779b9 {
				return fmt.Errorf("stream pressure mismatch word%d", i)
			}
		}
		return nil
	}
	got := make([]uint32, o.PressureWaves*64)
	d.MemCopyD2H(ctx, got, out)
	for wave := 0; wave < o.PressureWaves; wave++ {
		for lane := 0; lane < 64; lane++ {
			acc := uint32(lane + 1)
			for step := 0; step < o.PressureSteps; step++ {
				acc = bits.RotateLeft32(acc, 5) ^ binary.LittleEndian.Uint32(input[(wave*o.PressureSteps+step)*256+lane*4:])
			}
			for i := 0; i < o.PressureRounds; i++ {
				acc = bits.RotateLeft32(acc, 5)*1664525 + 1013904223
			}
			if got[wave*64+lane] != acc {
				return fmt.Errorf("compute pressure mismatch")
			}
		}
	}
	return nil
}

// Read-only instrumentation; these hooks never enqueue work or alter GPU state.
type scenarioProbe struct {
	active bool
	result *ScenarioResult
	drams  []*dram.MemController
}

func (p *scenarioProbe) Func(ctx sim.HookCtx) {
	if !p.active {
		return
	}
	if ctx.Pos == sim.HookPosPortMsgSend {
		p.result.PCIeDeclaredBytes += uint64(ctx.Item.(sim.Msg).Meta().TrafficBytes)
	}
	if ctx.Pos == tracing.HookPosTaskStart {
		var sum float64
		for _, d := range p.drams {
			sum += d.GetHBMUtilization()
		}
		v := sum / float64(len(p.drams))
		if v > p.result.MaxDestinationHBMQueueOccupancy {
			p.result.MaxDestinationHBMQueueOccupancy = v
		}
	}
}
