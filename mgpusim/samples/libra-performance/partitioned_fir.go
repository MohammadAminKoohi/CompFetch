package main

import (
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// Original Hetero-Mark host partition: one distributed input/output, original
// input[i]=i and coefficient[i]=i, 16 taps, and a disjoint global-offset slice
// on each GPU. This is distinct from the preserved P8P replicated FIR profile.
func preparePartitionedFIR(d *driver.Driver, c *driver.Context, input []float32, gpus int) (driver.Ptr, driver.Ptr, []*driver.CommandQueue, [][]driver.Command, uint64) {
	d.SelectGPU(c, 1)
	hist := d.AllocateMemory(c, 64)
	in := d.AllocateMemory(c, uint64(len(input)*4))
	out := d.AllocateMemory(c, uint64(len(input)*4))
	ids := make([]int, gpus)
	for i := range ids {
		ids[i] = i + 1
	}
	d.Distribute(c, in, uint64(len(input)*4), ids)
	d.Distribute(c, out, uint64(len(input)*4), ids)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, in, input)
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR ISA")
	var queues []*driver.CommandQueue
	var parked [][]driver.Command
	var maxVA uint64
	coeff := make([]float32, 16)
	for i := range coeff {
		coeff[i] = float32(i)
	}
	for i := 0; i < gpus; i++ {
		d.SelectGPU(c, i+1)
		q := d.CreateCommandQueue(c)
		filter := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(q, filter, coeff)
		args := fir.KernelArgs{Output: out, Input: in, Filter: filter, History: hist, NumTaps: 16, HiddenGlobalOffsetX: int64(i * len(input) / gpus)}
		d.EnqueueLaunchKernel(q, co, [3]uint32{uint32(len(input) / gpus), 1, 1}, [3]uint16{256, 1, 1}, &args)
		cmds := commands(q)
		for _, cmd := range cmds {
			if k, ok := cmd.(*driver.LaunchKernelCommand); ok && uint64(k.DPacket) > maxVA {
				maxVA = uint64(k.DPacket)
			}
		}
		queues = append(queues, q)
		parked = append(parked, cmds)
	}
	return in, out, queues, parked, maxVA
}
