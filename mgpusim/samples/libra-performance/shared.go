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
	Queues      []*driver.CommandQueue
	Parked      [][]driver.Command
	GPU, Offset []int
	Output      []driver.Ptr
	Phase       []string
	MaxVA       uint64
}

func prepareShared(d *driver.Driver, c *driver.Context, input []float32, ownerContinues bool) sharedCommands {
	require(len(input) == 32768, "shared experiment has fixed32 pages")
	var p sharedCommands
	d.SelectGPU(c, 1)
	seed := d.AllocateMemory(c, uint64(len(input)*4))
	p.Shared = d.AllocateUnifiedMemory(c, uint64(len(input)*4))
	history := d.AllocateMemory(c, 64)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, seed, input)
	d.EnqueueMemCopyH2D(init, p.Shared, make([]float32, len(input)))
	d.EnqueueMemCopyH2D(init, history, make([]float32, 16))
	d.SelectGPU(c, 2)
	training := d.AllocateMemory(c, uint64(len(input)*4))
	d.EnqueueMemCopyH2D(init, training, input)
	filters := make([]driver.Ptr, 2)
	scratch := make([]driver.Ptr, 2)
	for gpu := 1; gpu <= 2; gpu++ {
		d.SelectGPU(c, gpu)
		filters[gpu-1] = d.AllocateMemory(c, 64)
		scratch[gpu-1] = d.AllocateMemory(c, 4096)
		d.EnqueueMemCopyH2D(init, filters[gpu-1], []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(init, scratch[gpu-1], make([]float32, 1024))
		p.Queues = append(p.Queues, d.CreateCommandQueue(c))
	}
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR kernel")
	stage := func(gpu, repetitions int, phase string, src driver.Ptr, produce bool) {
		d.SelectGPU(c, gpu)
		q := p.Queues[gpu-1]
		for pass := 0; pass < repetitions; pass++ {
			for tile := 0; tile < 32; tile++ {
				dest := scratch[gpu-1]
				if produce {
					dest = p.Shared + driver.Ptr(tile*4096)
				}
				args := fir.KernelArgs{Output: dest, Filter: filters[gpu-1], Input: src + driver.Ptr(tile*4096), History: history, NumTaps: 1}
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
	stage(1, 1, "producer", seed, true)
	stage(2, 4, "local_training", training, false)
	if ownerContinues {
		stage(1, 8, "owner_continues", seed, true)
	}
	stage(2, 4, "consumer", p.Shared, false)
	return p
}
