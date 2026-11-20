package main

import (
	"math"

	"github.com/sarchlab/mgpusim/v3/benchmarks/amdappsdk/simpleconvolution"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// Original AMD APP SDK convolution: padded all-one uint input, 3x3 all-one
// float mask, local mask per GPU and the original padded-grid partition.
// The unified variant uses the same contiguous GPU blocks for the read-only input.
func prepareConvolution(d *driver.Driver, c *driver.Context, input []float32, width, gpus int, unified bool) (driver.Ptr, driver.Ptr, []*driver.CommandQueue, [][]driver.Command, uint64) {
	d.SelectGPU(c, 1)
	ids := make([]int, gpus)
	for i := range ids {
		ids[i] = i + 1
	}
	inputBytes := uint64(len(input) * 4)
	var in driver.Ptr
	if unified {
		in = d.AllocateUnifiedMemoryDistributed(c, inputBytes, ids)
	} else {
		in = d.AllocateMemory(c, inputBytes)
	}
	out := d.AllocateMemory(c, uint64(width*width*4))
	if !unified {
		d.Distribute(c, in, inputBytes, ids)
	}
	d.Distribute(c, out, uint64(width*width*4), ids)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, in, input)
	d.EnqueueMemCopyH2D(init, out, make([]uint32, width*width))
	co := kernels.LoadProgram("benchmarks/amdappsdk/simpleconvolution/kernels.hsaco", "simpleNonSeparableConvolution")
	require(co != nil, "missing original Simple Convolution ISA")
	var queues []*driver.CommandQueue
	var parked [][]driver.Command
	var maxVA uint64
	grid := uint32((width + 2) * (width + 2) / gpus)
	for i := 0; i < gpus; i++ {
		d.SelectGPU(c, i+1)
		q := d.CreateCommandQueue(c)
		mask := d.AllocateMemory(c, 36)
		d.EnqueueMemCopyH2D(q, mask, []float32{1, 1, 1, 1, 1, 1, 1, 1, 1})
		args := simpleconvolution.KernelArgs{Input: in, Mask: mask, Output: out,
			InputDimensions: [2]uint32{uint32(width), uint32(width)}, MaskDimensions: [2]uint32{3, 3},
			NExWidth: uint32(width + 2), OffsetX: uint64(grid) * uint64(i)}
		d.EnqueueLaunchKernel(q, co, [3]uint32{grid, 1, 1}, [3]uint16{64, 1, 1}, &args)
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

// Independent spatial CPU reference; integer image bits are not float values.
func convolutionReference(input []float32, width int) []uint32 {
	out := make([]uint32, width*width)
	for y := 0; y < width; y++ {
		for x := 0; x < width; x++ {
			var sum float32
			for dy := 0; dy < 3; dy++ {
				for dx := 0; dx < 3; dx++ {
					sum += float32(math.Float32bits(input[(y+dy)*(width+2)+x+dx]))
				}
			}
			out[y*width+x] = uint32(sum + 0.5)
		}
	}
	return out
}
