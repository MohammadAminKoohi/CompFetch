package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

// Pure host history budget. Policy state, equations, requests, native actions
// and hardware queues retain their original semantics and admission bounds.
func bankPPCRecordingConfig(length int) ppc.Config {
	c := ppc.DefaultConfig()
	if length == 65536 {
		c.MaxRequests = 1000000
	}
	return c
}

// Four independent channels: useful frontend filtering on each GPU, followed
// by peer-side filtering. With two branches the peer computes two DISTINCT
// analysis responses from the same frontend signal; neither is training work.
// This composes the existing original FIR ISA, not a new memory generator.
func prepareFilterBank(d *driver.Driver, c *driver.Context, input []float32, branches int) sharedCommands {
	require((len(input) == 16384 || len(input) == 65536 && branches == 2) && (branches == 1 || branches == 2), "declared FIR bank size/branch contract")
	var p sharedCommands
	var seeds, shared [4]driver.Ptr
	for i := 0; i < 4; i++ {
		g := i + 1
		d.SelectGPU(c, g)
		q := d.CreateCommandQueue(c)
		p.Queues = append(p.Queues, q)
		seeds[i] = d.AllocateMemory(c, uint64(len(input)*4))
		shared[i] = d.AllocateUnifiedMemoryOnGPU(c, uint64(len(input)*4), g)
		init := d.CreateCommandQueue(c)
		d.EnqueueMemCopyH2D(init, seeds[i], input)
		d.EnqueueMemCopyH2D(init, shared[i], make([]float32, len(input)))
		p.Regions = append(p.Regions, sharedRegion{Address: shared[i], Bytes: uint64(len(input) * 4), Producer: g, Consumer: (i ^ 1) + 1})
	}
	if branches == 2 {
		for i := range p.Regions {
			p.Regions[i].Consumers = []int{(i ^ 1) + 1, (i ^ 2) + 1}
		}
	}
	p.Shared = shared[0]
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "original FIR ISA")
	for stage := 0; stage <= branches; stage++ {
		for i, q := range p.Queues {
			g := i + 1
			d.SelectGPU(c, g)
			filter := d.AllocateMemory(c, 64)
			hist := d.AllocateMemory(c, 64)
			init := d.CreateCommandQueue(c)
			d.EnqueueMemCopyH2D(init, filter, filterBankCoefficients(stage == 2))
			d.EnqueueMemCopyH2D(init, hist, make([]float32, 16))
			src, dst, phase := seeds[i], shared[i], "frontend16"
			if stage > 0 {
				src = shared[i^1]
				dst = d.AllocateMemory(c, uint64(len(input)*4))
				d.EnqueueMemCopyH2D(init, dst, make([]float32, len(input)))
				phase = "peer_analysis_A16"
				if stage == 2 {
					src = shared[i^2]
					phase = "peer_analysis_B16"
				}
			}
			args := fir.KernelArgs{Input: src, Output: dst, Filter: filter, History: hist, NumTaps: 16}
			d.EnqueueLaunchKernel(q, co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &args)
			cmds := commands(q)
			if branches == 2 {
				var parked []driver.Command
				for _, cmd := range cmds {
					if _, ok := cmd.(*driver.MemCopyH2DCommand); ok {
						init.Enqueue(cmd)
					} else {
						parked = append(parked, cmd)
					}
				}
				cmds = parked
			}
			for _, cmd := range cmds {
				if k, ok := cmd.(*driver.LaunchKernelCommand); ok && uint64(k.DPacket) > p.MaxVA {
					p.MaxVA = uint64(k.DPacket)
				}
			}
			p.Parked = append(p.Parked, cmds)
			p.GPU = append(p.GPU, g)
			p.Offset = append(p.Offset, 0)
			p.Output = append(p.Output, dst)
			p.Phase = append(p.Phase, phase)
		}
	}
	return p
}
func filterBankCoefficients(alternating bool) []float32 {
	c := make([]float32, 16)
	for i := range c {
		c[i] = float32(i)
		if alternating && i%2 == 1 {
			c[i] = -c[i]
		}
	}
	return c
}
func filterBankReference(input []float32, alternating bool) []float32 {
	c := filterBankCoefficients(alternating)
	out := make([]float32, len(input))
	for j := range out {
		for k := 0; k < 16 && k <= j; k++ {
			out[j] += c[k] * input[j-k]
		}
	}
	return out
}
