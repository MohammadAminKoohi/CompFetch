package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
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
}

func prepareShared(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool) sharedCommands {
	require(len(input) == 32768, "shared experiment has fixed32 pages")
	return prepareSharedPair(d, c, input, ownerContinues, 1, 2)
}

// prepareSharedFour appends two independent existing producer/training/consumer
// sequences. Host admission remains serial, exactly as in the original pilot;
// this is four useful GPUs, not concurrent four-way sharing of one allocation.
func prepareSharedFour(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool) sharedCommands {
	require(len(input) == 32768 || len(input) == 65536, "fixed four-GPU footprint")
	p := prepareSharedPair(d, c, input, ownerContinues, 1, 2)
	other := prepareSharedPair(d, c, input, ownerContinues, 3, 4)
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

func prepareSharedPair(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool, producer, consumer int) sharedCommands {
	var p sharedCommands
	d.SelectGPU(c, producer)
	seed := d.AllocateMemory(c, uint64(len(input)*4))
	if producer == 1 {
		p.Shared = d.AllocateUnifiedMemory(c, uint64(len(input)*4))
	} else {
		p.Shared = d.AllocateUnifiedMemoryOnGPU(c, uint64(len(input)*4), producer)
	}
	p.Regions = []sharedRegion{{p.Shared, uint64(len(input) * 4), producer, consumer}}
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
	for gpu := producer; gpu <= consumer; gpu++ {
		d.SelectGPU(c, gpu)
		filters[gpu-producer] = d.AllocateMemory(c, 64)
		scratch[gpu-producer] = d.AllocateMemory(c, 4096)
		d.EnqueueMemCopyH2D(init, filters[gpu-producer], []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(init, scratch[gpu-producer], make([]float32, 1024))
		p.Queues = append(p.Queues, d.CreateCommandQueue(c))
	}
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR kernel")
	stage := func(gpu, repetitions int, phase string, src driver.Ptr, produce bool) {
		d.SelectGPU(c, gpu)
		q := p.Queues[gpu-producer]
		for pass := 0; pass < repetitions; pass++ {
			for tile := 0; tile < len(input)/1024; tile++ {
				dest := scratch[gpu-producer]
				if produce {
					dest = p.Shared + driver.Ptr(tile*4096)
				}
				args := fir.KernelArgs{Output: dest, Filter: filters[gpu-producer], Input: src + driver.Ptr(tile*4096), History: history, NumTaps: 1}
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
				p.Output = append(p.Output, dest)
				p.Phase = append(p.Phase, phase)
			}
		}
	}
	stage(producer, 1, "producer", seed, true)
	stage(consumer, 4, "local_training", training, false)
	if ownerContinues {
		stage(producer, 8, "owner_continues", seed, true)
	}
	stage(consumer, 4, "consumer", p.Shared, false)
	return p
}
