package phase2

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"hash/crc32"
	"math"
	"time"

	codec "github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/compression/physical"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

type PhysicalResult struct {
	QueueLayoutBytes                                           int
	ProfileSHA256                                              string
	AllocatedVRAMBytes                                         int
	ActualHelperWaves                                          int
	ColdPipelineUS, KernelStartupUS                            float64
	Profile                                                    string
	Codec                                                      codec.CodecID
	Pages                                                      int
	LinkGBps                                                   float64
	Execution                                                  string
	CodeSHA256                                                 string
	SetupUS, DriverUS, TransferUS                              float64
	QueueVRAMBytes, ControllerSRAMBytes                        int
	LDSBytes, VGPRs, SGPRs                                     uint32
	Source, Destination                                        physical.Stats
	Instructions, FlatDwordLoadInstructions, SleepInstructions uint64
	Verified                                                   bool
}

// PhysicalConfig configures an instruction-executed physical peer transfer sweep.
type PhysicalConfig struct {
	Pages      int
	Workers    int    // Persistent wave64 helper workgroups per GPU (4, 8, 16, 32)
	HelperCUs  int    // Number of CUs allocated to helper waves (must be <= TotalCUs)
	TotalCUs   int    // Total CUs per GPU (4, 8, 16, 32, 64)
	Depth      int    // SPSC ring depth per worker (power of 2: 4, 8, 16)
	PollCycles uint64 // DMA controller poll interval in cycles (4, 16, 64)
}

// PhysicalTransfer is an explicit-buffer peer copy, not implicit UVM migration.
// Setup uses the normal driver/DMA path. The measured data path has actual
// persistent HSA workers, VRAM rings, finite DMA buffers and serialized packets.
func PhysicalTransfer(profile codec.DataProfile, id codec.CodecID, link float64, pages int) (PhysicalResult, error) {
	return physicalTransferConfigured(profile, id, link, PhysicalConfig{
		Pages: pages, Workers: 4, HelperCUs: 4, TotalCUs: 16, Depth: 16, PollCycles: 64,
	}, false)
}

// PhysicalTransferConfigured runs an instruction-executed peer transfer with custom
// helper wave count, CU geometry, batch size, and polling interval.
func PhysicalTransferConfigured(profile codec.DataProfile, id codec.CodecID, link float64, cfg PhysicalConfig) (PhysicalResult, error) {
	return physicalTransferConfigured(profile, id, link, cfg, false)
}

func physicalTransfer(profile codec.DataProfile, id codec.CodecID, link float64, pages int, corrupt bool) (PhysicalResult, error) {
	return physicalTransferConfigured(profile, id, link, PhysicalConfig{
		Pages: pages, Workers: 4, HelperCUs: 4, TotalCUs: 16, Depth: 16, PollCycles: 64,
	}, corrupt)
}

func physicalTransferConfigured(profile codec.DataProfile, id codec.CodecID, link float64, cfg PhysicalConfig, corrupt bool) (PhysicalResult, error) {
	pages := cfg.Pages
	workers := cfg.Workers
	if workers <= 0 {
		workers = 4
	}
	helperCUs := cfg.HelperCUs
	if helperCUs <= 0 {
		helperCUs = workers
	}
	totalCUs := cfg.TotalCUs
	if totalCUs <= 0 {
		totalCUs = 16
	}
	if helperCUs > totalCUs {
		helperCUs = totalCUs
	}
	depth := cfg.Depth
	if depth <= 0 {
		switch {
		case workers <= 8:
			depth = 16
		case workers <= 16:
			depth = 8
		default:
			depth = 4
		}
	}
	pollCycles := cfg.PollCycles
	if pollCycles == 0 {
		pollCycles = 64
	}
	r := PhysicalResult{Profile: profile.Name, Codec: id, Pages: pages, LinkGBps: link, Execution: "instruction-executed-persistent-v1", CodeSHA256: codec.PersistentCodeSHA256(), ProfileSHA256: fmt.Sprintf("%x", sha256.Sum256(profile.Page))}
	if len(profile.Page) != codec.PageSize || id > codec.CodecGDeflate || link <= 0 || math.IsNaN(link) || math.IsInf(link, 0) || pages < 1 || pages > 16 || workers < 1 || workers > 32 {
		return r, fmt.Errorf("invalid physical transfer")
	}
	k, err := codec.PersistentKernel()
	if err != nil {
		return r, err
	}
	if id != codec.CodecBypass {
		r.LDSBytes, r.VGPRs, r.SGPRs = k.WGGroupSegmentByteSize, uint32(k.WIVgprCount), uint32(k.WFSgprCount)
	}
	numSA, cuPerSA := 4, 4
	switch totalCUs {
	case 4:
		numSA, cuPerSA = 1, 4
	case 8:
		numSA, cuPerSA = 2, 4
	case 16:
		numSA, cuPerSA = 4, 4
	case 32:
		numSA, cuPerSA = 8, 4
	case 64:
		numSA, cuPerSA = 16, 4
	default:
		return r, fmt.Errorf("unsupported TotalCUs %d (use 4, 8, 16, 32, 64)", totalCUs)
	}
	storage := mem.NewStorage(12 * mem.GB)
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithComputeUnitsPerGPU(numSA, cuPerSA).WithGlobalStorage(storage).WithPCIeBandwidth(uint64(link * 1e9)).WithPhysicalCompression().Build()
	ctx := p.Driver.Init()
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	startSetup := p.Engine.CurrentTime()
	jobs := pages * 4
	raw := id == codec.CodecBypass
	scfg := physical.Config{Workers: workers, Depth: depth, Jobs: jobs, Source: true, Raw: raw, PollCycles: pollCycles}
	dcfg := scfg
	dcfg.Source = false
	type allocation struct{ root, input, encoded, scratch, crc driver.Ptr }
	var a, b allocation
	alloc := func(gpu int) allocation {
		p.Driver.SelectGPU(ctx, gpu)
		return allocation{p.Driver.AllocateMemory(ctx, 65536), p.Driver.AllocateMemory(ctx, uint64(pages*codec.PageSize)), p.Driver.AllocateMemory(ctx, uint64(jobs*codec.SIMTEncodedStride)), p.Driver.AllocateMemory(ctx, uint64(jobs*32768)), p.Driver.AllocateMemory(ctx, 65536)}
	}
	a, b = alloc(1), alloc(2)
	pa := func(v driver.Ptr) uint64 {
		x, e := p.Driver.PhysicalAddress(ctx, v)
		if e != nil {
			panic(e)
		}
		return x
	}
	scfg.RootPA, dcfg.RootPA = pa(a.root), pa(b.root)
	sa, da := p.GPUs[0].PhysicalDMA, p.GPUs[1].PhysicalDMA
	sa.Peer, da.Peer = da.Link, sa.Link
	if corrupt {
		flipped := false
		sa.Link.AcceptHook(physicalWireHook(func(c sim.HookCtx) {
			if c.Pos == sim.HookPosPortMsgSend && !flipped {
				p := c.Item.(*physical.Packet)
				if p.Wire[4] == 2 {
					p.Wire[16] ^= 1
					flipped = true
				}
			}
		}))
	}
	if err = sa.Configure(scfg); err != nil {
		return r, err
	}
	if err = da.Configure(dcfg); err != nil {
		return r, err
	}
	root := make([]byte, 65536)
	for i := 0; i < jobs; i++ {
		var d physical.Descriptor
		d.Set32(0, uint32(i))
		d.Set32(4, 1)
		d.Set32(32, uint32(id))
		d.Set32(56, 1)
		d.Set64(8, uint64(a.input)+uint64(i*16384))
		d.Set64(16, uint64(a.encoded)+uint64(i*32768))
		d.Set64(24, uint64(a.scratch)+uint64(i*32768))
		d.Set64(64, pa(a.input+driver.Ptr(i*16384)))
		d.Set64(72, pa(a.encoded+driver.Ptr(i*32768)))
		d.Set64(80, pa(b.encoded+driver.Ptr(i*32768)))
		d.Set64(88, uint64(b.input)+uint64(i*16384))
		d.Set64(96, pa(b.input+driver.Ptr(i*16384)))
		d.Set64(104, uint64(b.scratch)+uint64(i*32768))
		d.Set64(112, uint64(a.input)+uint64((i/4)*65536))
		d.Set64(120, uint64(b.encoded)+uint64(i*32768))
		offset := scfg.QueueAddress(false, i) - scfg.RootPA
		copy(root[offset:offset+physical.DescriptorBytes], d[:])
	}
	for w := 0; w < workers; w++ {
		offset := uint64(w)*scfg.RingStride() + 4
		if raw {
			root[offset] = byte(jobs / workers)
		}
	}
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.MemCopyH2D(ctx, a.root, root)
	p.Driver.MemCopyH2D(ctx, a.input, bytes.Repeat(profile.Page, pages))
	p.Driver.MemCopyH2D(ctx, a.crc, codec.PersistentCRCTable())
	p.Driver.SelectGPU(ctx, 2)
	p.Driver.MemCopyH2D(ctx, b.root, make([]byte, 65536))
	p.Driver.MemCopyH2D(ctx, b.crc, codec.PersistentCRCTable())
	var sourceKernel, destinationKernel *driver.PreparedKernel
	if !raw {
		x := codec.PersistentArgs{OCQ: a.root, IDQ: a.root + driver.Ptr(scfg.RingBytes()), CRCTable: a.crc, Depth: uint32(depth)}
		y := codec.PersistentArgs{OCQ: b.root, IDQ: b.root + driver.Ptr(dcfg.RingBytes()), CRCTable: b.crc, Depth: uint32(depth)}
		p.Driver.SelectGPU(ctx, 1)
		sourceKernel, err = p.Driver.PrepareKernel(ctx, k, [3]uint32{uint32(workers * 256), 1, 1}, [3]uint16{256, 1, 1}, &x)
		if err != nil {
			return r, err
		}
		p.Driver.SelectGPU(ctx, 2)
		destinationKernel, err = p.Driver.PrepareKernel(ctx, k, [3]uint32{uint32(workers * 256), 1, 1}, [3]uint16{256, 1, 1}, &y)
		if err != nil {
			return r, err
		}
	}
	r.AllocatedVRAMBytes = 2 * (131072 + pages*327680)
	r.QueueVRAMBytes = 2 * 65536
	r.QueueLayoutBytes = int(4 * scfg.RingBytes())
	r.ControllerSRAMBytes = scfg.SRAMBytes() * 2
	r.SetupUS = float64(p.Engine.CurrentTime()-startSetup) * 1e6
	seed, e := storage.Read(pa(a.input), 4)
	if e != nil || !bytes.Equal(seed, profile.Page[:4]) {
		return r, fmt.Errorf("source setup did not reach HBM: %x", seed)
	}
	observer := codec.NewSIMTObserver(p.Engine, 1e9)
	observer.AllowTemporalMemory = true
	for _, g := range p.GPUs {
		for i, c := range g.CUs {
			c.AcceptHook(observer)
			if !raw && i < helperCUs {
				c.(*cu.ComputeUnit).SetHelperReserved(true)
			}
		}
	}
	start := p.Engine.CurrentTime()
	sa.Start(start)
	da.Start(start)
	if !raw {
		var mask uint64
		if helperCUs >= 64 {
			mask = ^uint64(0)
		} else {
			mask = (uint64(1) << uint(helperCUs)) - 1
		}
		p.Driver.SelectGPU(ctx, 1)
		sq := p.Driver.CreateCommandQueue(ctx)
		sq.Helper = true
		sq.CUMask = mask
		p.Driver.SelectGPU(ctx, 2)
		dq := p.Driver.CreateCommandQueue(ctx)
		dq.Helper = true
		dq.CUMask = mask
		if err = p.Driver.EnqueuePreparedKernel(sq, sourceKernel); err != nil {
			return r, err
		}
		if err = p.Driver.EnqueuePreparedKernel(dq, destinationKernel); err != nil {
			return r, err
		}
		p.Driver.DrainCommandQueue(sq)
		p.Driver.DrainCommandQueue(dq)
	} else {
		var kick uint32
		p.Driver.MemCopyD2H(ctx, &kick, b.root)
		select {
		case <-sa.Completion:
		case <-time.After(3 * time.Minute):
			return r, fmt.Errorf("raw physical DMA did not finish")
		}
	}
	r.DriverUS = float64(p.Engine.CurrentTime()-start) * 1e6
	if !sa.Done || !da.Done {
		return r, fmt.Errorf("physical controllers did not quiesce")
	}
	if sa.Err != nil {
		return r, sa.Err
	}
	if da.Err != nil {
		return r, da.Err
	}
	r.TransferUS = float64(da.Completed-sa.WorkStarted) * 1e6
	r.ColdPipelineUS = float64(da.Completed-start) * 1e6
	r.KernelStartupUS = float64(sa.WorkStarted-start) * 1e6
	r.Source, r.Destination = sa.Stats, da.Stats
	for _, s := range observer.Snapshot() {
		r.ActualHelperWaves++
		r.Instructions += s.Instructions
		for name, n := range s.InstructionCounts {
			if name == "s_sleep" {
				r.SleepInstructions += n
			}
			if name == "flat_load_dword" {
				r.FlatDwordLoadInstructions += n
			}
		}
	}
	r.ActualHelperWaves /= 4
	if !raw && r.Instructions == 0 {
		return r, fmt.Errorf("codec execution produced no CU instructions")
	}
	p.Driver.MarkExternalDeviceWrite(ctx)
	got := make([]byte, pages*codec.PageSize)
	p.Driver.MemCopyD2H(ctx, got, b.input)
	if !bytes.Equal(got, bytes.Repeat(profile.Page, pages)) {
		for i, v := range got {
			if v != profile.Page[i%codec.PageSize] {
				return r, fmt.Errorf("physical peer copy mismatch at %d got%02x want%02x", i, v, profile.Page[i%codec.PageSize])
			}
		}
	}
	headers := make([]byte, pages*64)
	p.Driver.MemCopyD2H(ctx, headers, b.root+driver.Ptr(2*dcfg.RingBytes()))
	for page := 0; page < pages; page++ {
		h, e := codec.ParseHeader(headers[page*64:])
		if e != nil {
			return r, e
		}
		if h.CodecID != id || h.Magic != codec.SIMTHeaderMagic {
			return r, fmt.Errorf("physical page header identity")
		}
		if !raw {
			for chunk, want := range h.CRC32Checksums {
				if want != crc32.ChecksumIEEE(profile.Page[chunk*16384:(chunk+1)*16384]) {
					return r, fmt.Errorf("GPU CRC differs from reference")
				}
			}
		}
	}
	if r.Source.MaxMemoryOps > physical.MaxMemoryOps || r.Destination.MaxMemoryOps > physical.MaxMemoryOps {
		return r, fmt.Errorf("DMA resource overflow")
	}
	r.Verified = true
	return r, nil
}

type physicalWireHook func(sim.HookCtx)

func (f physicalWireHook) Func(c sim.HookCtx) { f(c) }
