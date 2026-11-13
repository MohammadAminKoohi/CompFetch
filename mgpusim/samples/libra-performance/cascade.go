package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// A useful two-stage FIR cascade, duplicated on independent GPU pairs. Each
// stage filters the entire signal with the original 16-tap Hetero-Mark ISA.
// There is no counter-training stage; producer verification precedes consumers.
func prepareCascade(d *driver.Driver, c *driver.Context, input []float32) sharedCommands {
	require(len(input)%256 == 0, "cascade requires full original workgroups")
	var p sharedCommands
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR ISA")
	coeff := make([]float32, 16)
	for i := range coeff {
		coeff[i] = float32(i)
	}
	for producer := 1; producer <= 3; producer += 2 {
		d.SelectGPU(c, producer)
		seed := d.AllocateMemory(c, uint64(len(input)*4))
		shared := d.AllocateUnifiedMemoryOnGPU(c, uint64(len(input)*4), producer)
		if p.Shared == 0 {
			p.Shared = shared
		}
		p.Regions = append(p.Regions, sharedRegion{Address: shared, Bytes: uint64(len(input) * 4), Producer: producer, Consumer: producer + 1})
		init := d.CreateCommandQueue(c)
		d.EnqueueMemCopyH2D(init, seed, input)
		d.EnqueueMemCopyH2D(init, shared, make([]float32, len(input)))
		for gpu := producer; gpu <= producer+1; gpu++ {
			d.SelectGPU(c, gpu)
			q := d.CreateCommandQueue(c)
			p.Queues = append(p.Queues, q)
			filter := d.AllocateMemory(c, 64)
			hist := d.AllocateMemory(c, 64)
			d.EnqueueMemCopyH2D(init, filter, coeff)
			d.EnqueueMemCopyH2D(init, hist, make([]float32, 16))
			src, dst, phase := seed, shared, "producer16"
			if gpu != producer {
				src = shared
				dst = d.AllocateMemory(c, uint64(len(input)*4))
				phase = "consumer16"
				d.EnqueueMemCopyH2D(init, dst, make([]float32, len(input)))
			}
			args := fir.KernelArgs{Output: dst, Input: src, Filter: filter, History: hist, NumTaps: 16}
			d.EnqueueLaunchKernel(q, co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &args)
			cmds := commands(q)
			for _, cmd := range cmds {
				if k, ok := cmd.(*driver.LaunchKernelCommand); ok && uint64(k.DPacket) > p.MaxVA {
					p.MaxVA = uint64(k.DPacket)
				}
			}
			p.Parked = append(p.Parked, cmds)
			p.GPU = append(p.GPU, gpu)
			p.Offset = append(p.Offset, 0)
			p.Output = append(p.Output, dst)
			p.Phase = append(p.Phase, phase)
		}
	}
	return p
}
func cascadeReference(input []float32) []float32 {
	out := make([]float32, len(input))
	for j := range out {
		for k := 0; k < 16 && k <= j; k++ {
			out[j] += float32(k) * input[j-k]
		}
	}
	return out
}
