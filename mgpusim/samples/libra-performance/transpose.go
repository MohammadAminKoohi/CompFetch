package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/amdappsdk/matrixtranspose"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// prepareTranspose adapts only host admission for the existing AMD APP SDK ISA
// benchmark. Input bytes, AllocateMemory+Distribute, local storage, two grids
// and X offsets are identical to matrixtranspose.Benchmark. Both real kernels
// are parked before the engine runs, so native visibility can be installed on
// a demonstrably cold hierarchy; no predictor/count/decision is supplied here.
func prepareTranspose(d *driver.Driver, c *driver.Context, input []float32, width int) (driver.Ptr, driver.Ptr, []*driver.CommandQueue, [][]driver.Command, uint64) {
	return prepareTransposeGPUs(d, c, input, width, 2, false)
}

// prepareTransposeGPUs preserves the benchmark's queue partition and allocation
// choices. Unified is its existing, explicitly separate AllocateUnified mode.
func prepareTransposeGPUs(d *driver.Driver, c *driver.Context, input []float32, width, gpus int, unified bool) (driver.Ptr, driver.Ptr, []*driver.CommandQueue, [][]driver.Command, uint64) {
	return prepareTransposePlacement(d, c, input, width, gpus, unified, false)
}

// Distributed-unified is fresh balanced block placement, before H2D or kernel
// admission. It never runs the stationary distributor over a unified buffer.
func prepareTransposePlacement(d *driver.Driver, c *driver.Context, input []float32, width, gpus int, unified, distributed bool) (driver.Ptr, driver.Ptr, []*driver.CommandQueue, [][]driver.Command, uint64) {
	var queues []*driver.CommandQueue
	for gpu := 1; gpu <= gpus; gpu++ {
		d.SelectGPU(c, gpu)
		queues = append(queues, d.CreateCommandQueue(c))
	}
	bytes := uint64(width * width * 4)
	var in, out driver.Ptr
	if distributed {
		ids := make([]int, gpus)
		for i := range ids {
			ids[i] = i + 1
		}
		in, out = d.AllocateUnifiedMemoryDistributed(c, bytes, ids), d.AllocateUnifiedMemoryDistributed(c, bytes, ids)
	} else if unified {
		in, out = d.AllocateUnifiedMemory(c, bytes), d.AllocateUnifiedMemory(c, bytes)
	} else {
		in, out = d.AllocateMemory(c, bytes), d.AllocateMemory(c, bytes)
		ids := make([]int, gpus)
		for i := range ids {
			ids[i] = i + 1
		}
		d.Distribute(c, in, bytes, ids)
		d.Distribute(c, out, bytes, ids)
	}
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, in, input)
	co := kernels.LoadProgram("benchmarks/amdappsdk/matrixtranspose/kernels.hsaco", "matrixTranspose")
	require(co != nil, "missing original Matrix Transpose ISA")
	wi := uint32(width / 4)
	wg := wi / 16
	var parked [][]driver.Command
	var maxVA uint64
	for i, q := range queues {
		args := matrixtranspose.KernelArgs{Output: out, Input: in, Block: driver.LocalPtr(16 * 16 * 4 * 4 * 4), WIWidth: wi, WIHeight: wi, NumWGWidth: wg, GroupXOffset: wg / uint32(gpus) * uint32(i)}
		d.EnqueueLaunchKernel(q, co, [3]uint32{wi / uint32(gpus), wi, 1}, [3]uint16{16, 16, 1}, &args)
		cmds := commands(q)
		for _, cmd := range cmds {
			if k, ok := cmd.(*driver.LaunchKernelCommand); ok && uint64(k.DPacket) > maxVA {
				maxVA = uint64(k.DPacket)
			}
		}
		parked = append(parked, cmds)
	}
	return in, out, queues, parked, maxVA
}
