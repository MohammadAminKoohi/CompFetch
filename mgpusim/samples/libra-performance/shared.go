package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// sharedCommands is one fixed real-kernel experiment, not another policy path.
// All observations, estimates, decisions and native actions use main's existing
// common wiring. Commands are parked before cold visibility registration.
type sharedCommands struct {
	Shared      driver.Ptr
	Regions     []sharedRegion
	Queues      []*driver.CommandQueue
	Parked      [][]driver.Command
	GPU, Offset []int
	Output      []driver.Ptr
	Phase       []string
	MaxVA       uint64
}

type sharedRegion struct {
	Address            driver.Ptr
	Bytes              uint64
	Producer, Consumer int
	Consumers          []int `json:",omitempty"` // P9G fan-out; nil preserves pair metadata.
}

func (r sharedRegion) allowsOwner(gpu uint64) bool {
	if gpu == uint64(r.Producer) || r.Consumer > 0 && gpu == uint64(r.Consumer) {
		return true
	}
	for _, g := range r.Consumers {
		if gpu == uint64(g) {
			return true
		}
	}
	return false
}

func prepareShared(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool, consumerPasses int) sharedCommands {
	require(len(input) == 32768, "shared experiment has fixed32 pages")
	return prepareSharedPair(d, c, input, ownerContinues, 1, 2, consumerPasses)
}

// prepareSharedFour appends two independent existing producer/training/consumer
// sequences. Host admission remains serial, exactly as in the original pilot;
// this is four useful GPUs, not concurrent four-way sharing of one allocation.
func prepareSharedFour(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool, consumerPasses int, crossRC bool) sharedCommands {
	require(len(input) == 32768 || len(input) == 65536, "fixed four-GPU footprint")
	if crossRC {
		// Cross-Root-Complex pairs: GPU1->GPU3 and GPU2->GPU4 contend on the shared Root Complex switch.
		p := prepareSharedPair(d, c, input, ownerContinues, 1, 3, consumerPasses)
		other := prepareSharedPair(d, c, input, ownerContinues, 2, 4, consumerPasses)
		p.Regions = append(p.Regions, other.Regions...)
		// Reorder Queues so p.Queues[gpu-1] matches GPU ID 1..4 cleanly.
		p.Queues = []*driver.CommandQueue{p.Queues[0], other.Queues[0], p.Queues[1], other.Queues[1]}
		p.Parked = append(p.Parked, other.Parked...)
		p.GPU = append(p.GPU, other.GPU...)
		p.Offset = append(p.Offset, other.Offset...)
		p.Output = append(p.Output, other.Output...)
		p.Phase = append(p.Phase, other.Phase...)
		if other.MaxVA > p.MaxVA {
			p.MaxVA = other.MaxVA
		}
		return p
	}
	p := prepareSharedPair(d, c, input, ownerContinues, 1, 2, consumerPasses)
	other := prepareSharedPair(d, c, input, ownerContinues, 3, 4, consumerPasses)
	p.Regions = append(p.Regions, other.Regions...)
	p.Queues = append(p.Queues, other.Queues...)
	p.Parked = append(p.Parked, other.Parked...)
	p.GPU = append(p.GPU, other.GPU...)
	p.Offset = append(p.Offset, other.Offset...)
	p.Output = append(p.Output, other.Output...)
	p.Phase = append(p.Phase, other.Phase...)
	if other.MaxVA > p.MaxVA {
		p.MaxVA = other.MaxVA
	}
	return p
}

func prepareSharedPair(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool, producer, consumer, consumerPasses int) sharedCommands {
	if consumerPasses <= 0 {
		consumerPasses = 4
	}
	var p sharedCommands
	d.SelectGPU(c, producer)
	seed := d.AllocateMemory(c, uint64(len(input)*4))
	if producer == 1 {
		p.Shared = d.AllocateUnifiedMemory(c, uint64(len(input)*4))
	} else {
		p.Shared = d.AllocateUnifiedMemoryOnGPU(c, uint64(len(input)*4), producer)
	}
	p.Regions = []sharedRegion{{Address: p.Shared, Bytes: uint64(len(input) * 4), Producer: producer, Consumer: consumer}}
	history := d.AllocateMemory(c, 64)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, seed, input)
	d.EnqueueMemCopyH2D(init, p.Shared, make([]float32, len(input)))
	d.EnqueueMemCopyH2D(init, history, make([]float32, 16))
	d.SelectGPU(c, consumer)
	training := d.AllocateMemory(c, uint64(len(input)*4))
	d.EnqueueMemCopyH2D(init, training, input)
	filters := make([]driver.Ptr, 2)
	scratch := make([]driver.Ptr, 2)
	pairGPUs := [2]int{producer, consumer}
	for slot, gpu := range pairGPUs {
		d.SelectGPU(c, gpu)
		filters[slot] = d.AllocateMemory(c, 64)
		scratch[slot] = d.AllocateMemory(c, 4096)
		d.EnqueueMemCopyH2D(init, filters[slot], []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(init, scratch[slot], make([]float32, 1024))
		p.Queues = append(p.Queues, d.CreateCommandQueue(c))
	}
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR kernel")
	stage := func(slot, repetitions int, phase string, src driver.Ptr, produce bool) {
		gpu := pairGPUs[slot]
		d.SelectGPU(c, gpu)
		q := p.Queues[slot]
		for pass := 0; pass < repetitions; pass++ {
			for tile := 0; tile < len(input)/1024; tile++ {
				dest := scratch[slot]
				if produce {
					dest = p.Shared + driver.Ptr(tile*4096)
				}
				args := fir.KernelArgs{Output: dest, Filter: filters[slot], Input: src + driver.Ptr(tile*4096), History: history, NumTaps: 1}
				parkSharedKernel(&p, d, q, co, args, gpu, tile, phase)
			}
		}
	}
	stage(0, 1, "producer", seed, true)
	stage(1, 4, "local_training", training, false)
	if ownerContinues {
		stage(0, 8, "owner_continues", seed, true)
	}
	stage(1, consumerPasses, "consumer", p.Shared, false)
	return p
}

// Same original ISA admission/metadata for the old pairs and the new fan-out.
func parkSharedKernel(p *sharedCommands, d *driver.Driver, q *driver.CommandQueue, co *insts.HsaCo, args fir.KernelArgs, gpu, tile int, phase string) {
	d.EnqueueLaunchKernel(q, co, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &args)
	cmds := commands(q)
	for _, cmd := range cmds {
		if k, ok := cmd.(*driver.LaunchKernelCommand); ok && uint64(k.DPacket) > p.MaxVA {
			p.MaxVA = uint64(k.DPacket)
		}
	}
	p.Parked = append(p.Parked, cmds)
	p.GPU = append(p.GPU, gpu)
	p.Offset = append(p.Offset, tile*1024)
	p.Output = append(p.Output, args.Output)
	p.Phase = append(p.Phase, phase)
}

// prepareSharedCoordination is one fixed producer/fan-out profile, not a new
// predictor or memory policy. Every consumer reads the same unified allocation.
func prepareSharedCoordination(d *driver.Driver, c *driver.Context, input []float32, changing ...bool) sharedCommands {
	require(len(input) == 32768, "fixed32-page multi-requester profile")
	var p sharedCommands
	d.SelectGPU(c, 1)
	seed := d.AllocateMemory(c, uint64(len(input)*4))
	p.Shared = d.AllocateUnifiedMemory(c, uint64(len(input)*4))
	history := d.AllocateMemory(c, 64)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, seed, input)
	d.EnqueueMemCopyH2D(init, p.Shared, make([]float32, len(input)))
	d.EnqueueMemCopyH2D(init, history, make([]float32, 16))
	training := make([]driver.Ptr, 5)
	filters := make([]driver.Ptr, 5)
	scratch := make([]driver.Ptr, 5)
	for gpu := 2; gpu <= 4; gpu++ {
		d.SelectGPU(c, gpu)
		training[gpu] = d.AllocateMemory(c, uint64(len(input)*4))
		d.EnqueueMemCopyH2D(init, training[gpu], input)
	}
	for gpu := 1; gpu <= 4; gpu++ {
		d.SelectGPU(c, gpu)
		filters[gpu] = d.AllocateMemory(c, 64)
		scratch[gpu] = d.AllocateMemory(c, 4096)
		d.EnqueueMemCopyH2D(init, filters[gpu], []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(init, scratch[gpu], make([]float32, 1024))
		p.Queues = append(p.Queues, d.CreateCommandQueue(c))
	}
	p.Regions = []sharedRegion{{Address: p.Shared, Bytes: uint64(len(input) * 4), Producer: 1, Consumers: []int{2, 3, 4}}}
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR kernel")
	launch := func(gpu, tile int, src, dst driver.Ptr, phase string) {
		d.SelectGPU(c, gpu)
		args := fir.KernelArgs{Output: dst, Filter: filters[gpu], Input: src + driver.Ptr(tile*4096), History: history, NumTaps: 1}
		parkSharedKernel(&p, d, p.Queues[gpu-1], co, args, gpu, tile, phase)
	}
	for tile := 0; tile < len(input)/1024; tile++ {
		launch(1, tile, seed, p.Shared+driver.Ptr(tile*4096), "producer")
	}
	for gpu := 2; gpu <= 4; gpu++ {
		for pass := 0; pass < 4; pass++ {
			for tile := 0; tile < len(input)/1024; tile++ {
				launch(gpu, tile, training[gpu], scratch[gpu], "local_training")
			}
		}
	}
	if len(changing) > 0 && changing[0] {
		// Same800 original ISA kernels and inputs as the fan-out control, with
		// fixed successive requester phases. No counter/policy inputs are added.
		for gpu := 2; gpu <= 4; gpu++ {
			for pass := 0; pass < 4; pass++ {
				for tile := 0; tile < len(input)/1024; tile++ {
					launch(gpu, tile, p.Shared, scratch[gpu], "changing_consumer")
				}
			}
		}
		return p
	}
	for pass := 0; pass < 4; pass++ {
		for tile := 0; tile < len(input)/1024; tile++ {
			for gpu := 2; gpu <= 4; gpu++ {
				launch(gpu, tile, p.Shared, scratch[gpu], "shared_consumer")
			}
		}
	}
	return p
}
