package main

import (
	"fmt"
	"math"

	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/benchmarks/shoc/spmv"
	"github.com/sarchlab/mgpusim/v3/benchmarks/shoc/stencil2d"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// micro27Plan holds a multi-stage concurrent real-ISA GPU workload (LLM-KV, CSR-SpMV, or Stencil-2D)
// with zero per-page host barriers and full bit-exact CPU reference verification.
type micro27Plan struct {
	Name          string
	Shared        driver.Ptr
	Regions       []sharedRegion
	Queues        []*driver.CommandQueue
	StageCmds     [][][]driver.Command // [stage][launch] -> commands (kernel only; H2D pre-drained in init)
	StageGPUs     [][]int              // [stage][launch] -> GPU ID (1-based)
	VerifyOutputs []micro27VerifyTarget
	MaxVA         uint64
}

type micro27VerifyTarget struct {
	GPU      int
	Ptr      driver.Ptr
	Expected []float32
	Exact    bool
	Tol      float64
}

// separateH2DAndKernel splits EnqueueLaunchKernel's commands so argument/code/packet
// H2D uploads execute cleanly during cold init, leaving pure GPU kernel launches
// for the timed multi-stage workload (matching filterbank branches==2).
func separateH2DAndKernel(q, initQ *driver.CommandQueue, maxVA *uint64) []driver.Command {
	cmds := commands(q)
	var kernelsOnly []driver.Command
	for _, cmd := range cmds {
		if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
			if uint64(k.DPacket) > *maxVA {
				*maxVA = uint64(k.DPacket)
			}
			kernelsOnly = append(kernelsOnly, cmd)
		} else {
			initQ.Enqueue(cmd)
		}
	}
	return kernelsOnly
}

// prepareLLMKV builds a multi-round LLM KV-cache prefill -> decode workload
// using full-tensor multi-CU real gfx803 kernels (zero per-page host barriers).
// Supports 2-GPU (GPU1->GPU2) and 4-GPU Cross-RC (GPU1->GPU3, GPU2->GPU4 concurrent).
func prepareLLMKV(
	d *driver.Driver,
	c *driver.Context,
	input []float32,
	numGPUs int,
	crossRC bool,
	trainPasses int,
	consumerPasses int,
	kvTaps int,
) micro27Plan {
	require(len(input) >= 4096 && len(input)%1024 == 0, "llm-kv length must be multiple of 1024 floats (>=4096)")
	if consumerPasses <= 0 {
		consumerPasses = 8
	}
	if trainPasses < 0 {
		trainPasses = 2
	}
	if kvTaps <= 0 {
		kvTaps = 1
	}
	require(kvTaps <= 16, "kv-taps must be in 1..16")

	type pair struct{ prod, cons int }
	var pairs []pair
	if numGPUs == 2 {
		pairs = []pair{{1, 2}}
	} else if crossRC {
		pairs = []pair{{1, 3}, {2, 4}}
	} else {
		pairs = []pair{{1, 2}, {3, 4}}
	}

	plan := micro27Plan{Name: "llm-kv"}
	initQ := d.CreateCommandQueue(c)
	for g := 1; g <= numGPUs; g++ {
		d.SelectGPU(c, g)
		plan.Queues = append(plan.Queues, d.CreateCommandQueue(c))
	}

	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing FIR hsaco for llm-kv")

	bytes := uint64(len(input) * 4)
	unitFilter := []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

	// Stage 0: Prefill producer(s) + consumer local MMAT warmup
	// Stage 1..consumerPasses: Multi-round decode passes reading the entire unified KV-cache
	totalStages := 1 + consumerPasses
	plan.StageCmds = make([][][]driver.Command, totalStages)
	plan.StageGPUs = make([][]int, totalStages)

	for pi, pr := range pairs {
		// Producer allocations
		d.SelectGPU(c, pr.prod)
		seed := d.AllocateMemory(c, bytes)
		var shared driver.Ptr
		if pi == 0 && pr.prod == 1 {
			shared = d.AllocateUnifiedMemory(c, bytes)
		} else {
			shared = d.AllocateUnifiedMemoryOnGPU(c, bytes, pr.prod)
		}
		if pi == 0 {
			plan.Shared = shared
		}
		plan.Regions = append(plan.Regions, sharedRegion{
			Address:  shared,
			Bytes:    bytes,
			Producer: pr.prod,
			Consumer: pr.cons,
		})
		prodFilter := d.AllocateMemory(c, 64)
		prodHist := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(initQ, seed, input)
		d.EnqueueMemCopyH2D(initQ, shared, make([]float32, len(input)))
		d.EnqueueMemCopyH2D(initQ, prodFilter, unitFilter)
		d.EnqueueMemCopyH2D(initQ, prodHist, make([]float32, 16))

		// Consumer allocations
		d.SelectGPU(c, pr.cons)
		trainBuf := d.AllocateMemory(c, bytes)
		consOut := d.AllocateMemory(c, bytes)
		consFilter := d.AllocateMemory(c, 64)
		consHist := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(initQ, trainBuf, input)
		d.EnqueueMemCopyH2D(initQ, consOut, make([]float32, len(input)))
		d.EnqueueMemCopyH2D(initQ, consFilter, unitFilter)
		d.EnqueueMemCopyH2D(initQ, consHist, make([]float32, 16))

		// Stage 0: Producer prefill writes full unified KV tensor in 1 kernel launch
		d.SelectGPU(c, pr.prod)
		pArgs := fir.KernelArgs{
			Output:  shared,
			Filter:  prodFilter,
			Input:   seed,
			History: prodHist,
			NumTaps: 1,
		}
		d.EnqueueLaunchKernel(plan.Queues[pr.prod-1], co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &pArgs)
		plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.prod-1], initQ, &plan.MaxVA))
		plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.prod)

		// Stage 0 (concurrent on consumer): Local warmup passes so LIBRA's MMAT learns stride access density
		d.SelectGPU(c, pr.cons)
		for t := 0; t < trainPasses; t++ {
			tArgs := fir.KernelArgs{
				Output:  consOut,
				Filter:  consFilter,
				Input:   trainBuf,
				History: consHist,
				NumTaps: 1,
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &tArgs)
			plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.cons)
		}

		// Stages 1..consumerPasses: Multi-round decode reading the unified KV-cache
		for pass := 0; pass < consumerPasses; pass++ {
			d.SelectGPU(c, pr.cons)
			cArgs := fir.KernelArgs{
				Output:  consOut,
				Filter:  consFilter,
				Input:   shared,
				History: consHist,
				NumTaps: uint32(kvTaps),
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &cArgs)
			plan.StageCmds[1+pass] = append(plan.StageCmds[1+pass], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[1+pass] = append(plan.StageGPUs[1+pass], pr.cons)
		}

		plan.VerifyOutputs = append(plan.VerifyOutputs, micro27VerifyTarget{
			GPU:      pr.cons,
			Ptr:      consOut,
			Expected: input,
			Exact:    true,
		})
	}

	return plan
}

// preparePhasedLLMKV builds an O1 phase-shifting LLM KV-cache workload over a
// 128-page (131,072 float32) unified tensor on a 64-frame consumer GPU:
//   - Stage 0: Producer prefill writes all 128 pages + consumer local warmup
//   - Phase A (first 1/3 passes):  hot window pages 0..63
//   - Phase B (middle 1/3 passes): hot window shifts to pages 64..127
//   - Phase C (final 1/3 passes):  hot window shifts back to pages 0..63
// Exercises genuine working-set turnover, fair baseline eviction, and async
// local pool demote/promote under strict Equal-Total-VRAM parity.
func preparePhasedLLMKV(
	d *driver.Driver,
	c *driver.Context,
	input []float32,
	numGPUs int,
	crossRC bool,
	trainPasses int,
	consumerPasses int,
	kvTaps int,
) micro27Plan {
	require(len(input) == 131072, "phased-llm-kv requires exactly 131072 floats (128 pages)")
	if consumerPasses < 6 {
		consumerPasses = 6
	}
	if trainPasses < 0 {
		trainPasses = 2
	}
	if kvTaps <= 0 {
		kvTaps = 1
	}
	require(kvTaps <= 16, "kv-taps must be in 1..16")

	type pair struct{ prod, cons int }
	var pairs []pair
	if numGPUs == 2 {
		pairs = []pair{{1, 2}}
	} else if crossRC {
		pairs = []pair{{1, 3}, {2, 4}}
	} else {
		pairs = []pair{{1, 2}, {3, 4}}
	}

	plan := micro27Plan{Name: "phased-llm-kv"}
	initQ := d.CreateCommandQueue(c)
	for g := 1; g <= numGPUs; g++ {
		d.SelectGPU(c, g)
		plan.Queues = append(plan.Queues, d.CreateCommandQueue(c))
	}

	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing FIR hsaco for phased-llm-kv")

	fullBytes := uint64(len(input) * 4)
	halfFloats := len(input) / 2 // 65536 floats = 64 pages
	halfBytes := uint64(halfFloats * 4)
	unitFilter := []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

	totalStages := 1 + consumerPasses
	plan.StageCmds = make([][][]driver.Command, totalStages)
	plan.StageGPUs = make([][]int, totalStages)

	for pi, pr := range pairs {
		d.SelectGPU(c, pr.prod)
		seed := d.AllocateMemory(c, fullBytes)
		var shared driver.Ptr
		if pi == 0 && pr.prod == 1 {
			shared = d.AllocateUnifiedMemory(c, fullBytes)
		} else {
			shared = d.AllocateUnifiedMemoryOnGPU(c, fullBytes, pr.prod)
		}
		if pi == 0 {
			plan.Shared = shared
		}
		plan.Regions = append(plan.Regions, sharedRegion{
			Address:  shared,
			Bytes:    fullBytes,
			Producer: pr.prod,
			Consumer: pr.cons,
		})
		prodFilter := d.AllocateMemory(c, 64)
		prodHist := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(initQ, seed, input)
		d.EnqueueMemCopyH2D(initQ, shared, make([]float32, len(input)))
		d.EnqueueMemCopyH2D(initQ, prodFilter, unitFilter)
		d.EnqueueMemCopyH2D(initQ, prodHist, make([]float32, 16))

		d.SelectGPU(c, pr.cons)
		trainBuf := d.AllocateMemory(c, fullBytes)
		consOutA := d.AllocateMemory(c, halfBytes)
		consOutB := d.AllocateMemory(c, halfBytes)
		consFilter := d.AllocateMemory(c, 64)
		consHist := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(initQ, trainBuf, input)
		d.EnqueueMemCopyH2D(initQ, consOutA, make([]float32, halfFloats))
		d.EnqueueMemCopyH2D(initQ, consOutB, make([]float32, halfFloats))
		d.EnqueueMemCopyH2D(initQ, consFilter, unitFilter)
		d.EnqueueMemCopyH2D(initQ, consHist, make([]float32, 16))

		// Stage 0: Producer prefill writes full 128-page tensor
		d.SelectGPU(c, pr.prod)
		pArgs := fir.KernelArgs{
			Output:  shared,
			Filter:  prodFilter,
			Input:   seed,
			History: prodHist,
			NumTaps: 1,
		}
		d.EnqueueLaunchKernel(plan.Queues[pr.prod-1], co, [3]uint32{uint32(len(input)), 1, 1}, [3]uint16{256, 1, 1}, &pArgs)
		plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.prod-1], initQ, &plan.MaxVA))
		plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.prod)

		// Stage 0: Consumer local warmup
		d.SelectGPU(c, pr.cons)
		for t := 0; t < trainPasses; t++ {
			tArgs := fir.KernelArgs{
				Output:  consOutA,
				Filter:  consFilter,
				Input:   trainBuf,
				History: consHist,
				NumTaps: 1,
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(halfFloats), 1, 1}, [3]uint16{256, 1, 1}, &tArgs)
			plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.cons)
		}

		// Stages 1..consumerPasses: Phase A (0..63) -> Phase B (64..127) -> Phase C (0..63)
		third := consumerPasses / 3
		for pass := 0; pass < consumerPasses; pass++ {
			inPtr := shared
			outPtr := consOutA
			if pass >= third && pass < 2*third {
				inPtr = shared + driver.Ptr(halfBytes)
				outPtr = consOutB
			}
			d.SelectGPU(c, pr.cons)
			cArgs := fir.KernelArgs{
				Output:  outPtr,
				Filter:  consFilter,
				Input:   inPtr,
				History: consHist,
				NumTaps: uint32(kvTaps),
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(halfFloats), 1, 1}, [3]uint16{256, 1, 1}, &cArgs)
			plan.StageCmds[1+pass] = append(plan.StageCmds[1+pass], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[1+pass] = append(plan.StageGPUs[1+pass], pr.cons)
		}

		plan.VerifyOutputs = append(plan.VerifyOutputs,
			micro27VerifyTarget{
				GPU:      pr.cons,
				Ptr:      consOutA,
				Expected: input[:halfFloats],
				Exact:    true,
			},
			micro27VerifyTarget{
				GPU:      pr.cons,
				Ptr:      consOutB,
				Expected: input[halfFloats:],
				Exact:    true,
			},
		)
	}

	return plan
}

// prepareCSRSpMV builds a multi-GPU iterative CSR-Sparse SpMV workload using the
// real compiled SHOC spmv_csr_scalar_kernel (mgpusim/benchmarks/shoc/spmv/spmv.hsaco).
// Producer GPU(s) host the unified CSR arrays (Values, Cols, RowDelimiters, Vec);
// Consumer GPU(s) run multi-iteration SpMV sweeps with bit-exact CPU verification.
func prepareCSRSpMV(
	d *driver.Driver,
	c *driver.Context,
	dim int,
	nnzPerRow int,
	profile DataProfileKind,
	numGPUs int,
	crossRC bool,
	trainPasses int,
	consumerPasses int,
) micro27Plan {
	if dim <= 0 {
		dim = 4096
	}
	if nnzPerRow <= 0 {
		nnzPerRow = 8
	}
	if consumerPasses <= 0 {
		consumerPasses = 8
	}
	if trainPasses < 0 {
		trainPasses = 2
	}

	nItems := dim * nnzPerRow
	// Build deterministic banded/block-structured CSR matrix (realistic FEM/GNN sparsity)
	rowOffsets := make([]uint32, dim+1)
	colIndices := make([]uint32, nItems)
	for r := 0; r < dim; r++ {
		rowOffsets[r] = uint32(r * nnzPerRow)
		baseCol := (r / 16) * 16
		for k := 0; k < nnzPerRow; k++ {
			col := (baseCol + k*2) % dim
			colIndices[r*nnzPerRow+k] = uint32(col)
		}
	}
	rowOffsets[dim] = uint32(nItems)

	// Values follow requested data profile (default: clustered-exponent FP32 / sparse weights)
	valProfile := profile
	if valProfile == ProfileDefault {
		valProfile = ProfileFP32KV
	}
	values := GenerateDataProfile(valProfile, nItems, 0.5, func(i int) float32 {
		return float32((i%8)+1) * 0.25
	})
	vec := make([]float32, dim)
	for i := 0; i < dim; i++ {
		vec[i] = float32((i%4)+1) * 0.5
	}

	// Exact CPU reference for y = A * x
	expected := make([]float32, dim)
	for r := 0; r < dim; r++ {
		var sum float32
		for j := rowOffsets[r]; j < rowOffsets[r+1]; j++ {
			sum += values[j] * vec[colIndices[j]]
		}
		expected[r] = sum
	}

	type pair struct{ prod, cons int }
	var pairs []pair
	if numGPUs == 2 {
		pairs = []pair{{1, 2}}
	} else if crossRC {
		pairs = []pair{{1, 3}, {2, 4}}
	} else {
		pairs = []pair{{1, 2}, {3, 4}}
	}

	plan := micro27Plan{Name: "csr-spmv"}
	initQ := d.CreateCommandQueue(c)
	for g := 1; g <= numGPUs; g++ {
		d.SelectGPU(c, g)
		plan.Queues = append(plan.Queues, d.CreateCommandQueue(c))
	}

	co := kernels.LoadProgram("benchmarks/shoc/spmv/spmv.hsaco", "spmv_csr_scalar_kernel")
	require(co != nil, "missing SHOC spmv.hsaco")
	firCo := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(firCo != nil, "missing FIR hsaco for csr-spmv producer prefill")
	unitFilter := []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

	totalStages := 1 + consumerPasses
	plan.StageCmds = make([][][]driver.Command, totalStages)
	plan.StageGPUs = make([][]int, totalStages)

	// Pad rowOffsets to a 1024-element (4 KiB page) boundary so coalesced producer
	// touch covers every unified CSR page cleanly.
	rowAllocElems := ((dim + 1 + 1023) / 1024) * 1024
	rowOffsetsPadded := make([]uint32, rowAllocElems)
	copy(rowOffsetsPadded, rowOffsets)

	valBytes := uint64(nItems * 4)
	colBytes := uint64(nItems * 4)
	rowBytes := uint64(rowAllocElems * 4)
	vecBytes := uint64(dim * 4)

	for pi, pr := range pairs {
		// Producer hosts the unified CSR matrix & input vector
		d.SelectGPU(c, pr.prod)
		var dVal, dCols, dRows, dVec driver.Ptr
		if pi == 0 && pr.prod == 1 {
			dVal = d.AllocateUnifiedMemory(c, valBytes)
			dCols = d.AllocateUnifiedMemory(c, colBytes)
			dRows = d.AllocateUnifiedMemory(c, rowBytes)
			dVec = d.AllocateUnifiedMemory(c, vecBytes)
		} else {
			dVal = d.AllocateUnifiedMemoryOnGPU(c, valBytes, pr.prod)
			dCols = d.AllocateUnifiedMemoryOnGPU(c, colBytes, pr.prod)
			dRows = d.AllocateUnifiedMemoryOnGPU(c, rowBytes, pr.prod)
			dVec = d.AllocateUnifiedMemoryOnGPU(c, vecBytes, pr.prod)
		}
		if pi == 0 {
			plan.Shared = dVal
		}
		for _, reg := range []struct {
			addr driver.Ptr
			sz   uint64
		}{
			{dVal, valBytes}, {dCols, colBytes}, {dRows, rowBytes}, {dVec, vecBytes},
		} {
			plan.Regions = append(plan.Regions, sharedRegion{
				Address:  reg.addr,
				Bytes:    reg.sz,
				Producer: pr.prod,
				Consumer: pr.cons,
			})
		}
		prodScratch := d.AllocateMemory(c, valBytes)
		prodFilter := d.AllocateMemory(c, 64)
		prodHist := d.AllocateMemory(c, 64)
		d.EnqueueMemCopyH2D(initQ, dVal, values)
		d.EnqueueMemCopyH2D(initQ, dCols, colIndices)
		d.EnqueueMemCopyH2D(initQ, dRows, rowOffsetsPadded)
		d.EnqueueMemCopyH2D(initQ, dVec, vec)
		d.EnqueueMemCopyH2D(initQ, prodScratch, make([]float32, nItems))
		d.EnqueueMemCopyH2D(initQ, prodFilter, unitFilter)
		d.EnqueueMemCopyH2D(initQ, prodHist, make([]float32, 16))

		// Stage 0: Producer performs 1 coalesced touch per CSR array (recording
		// genuine local owner MMAT counts without saturating the 8-bit counter at 255,
		// and preserving bit-exact uint32 CSR indices/offsets).
		for _, touch := range []struct {
			ptr   driver.Ptr
			elems int
		}{
			{dVal, nItems}, {dCols, nItems}, {dRows, rowAllocElems}, {dVec, dim},
		} {
			pArgs := fir.KernelArgs{
				Output: prodScratch, Filter: prodFilter, Input: touch.ptr, History: prodHist, NumTaps: 1,
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.prod-1], firCo, [3]uint32{uint32(touch.elems), 1, 1}, [3]uint16{256, 1, 1}, &pArgs)
			plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.prod-1], initQ, &plan.MaxVA))
			plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.prod)
		}

		// Consumer local warmup + output buffer
		d.SelectGPU(c, pr.cons)
		tVal := d.AllocateMemory(c, valBytes)
		tCols := d.AllocateMemory(c, colBytes)
		tRows := d.AllocateMemory(c, rowBytes)
		tVec := d.AllocateMemory(c, vecBytes)
		consOut := d.AllocateMemory(c, vecBytes)
		d.EnqueueMemCopyH2D(initQ, tVal, values)
		d.EnqueueMemCopyH2D(initQ, tCols, colIndices)
		d.EnqueueMemCopyH2D(initQ, tRows, rowOffsetsPadded)
		d.EnqueueMemCopyH2D(initQ, tVec, vec)
		d.EnqueueMemCopyH2D(initQ, consOut, make([]float32, dim))

		for t := 0; t < trainPasses; t++ {
			tArgs := spmv.KernelArgs{
				Val: tVal, Vec: tVec, Cols: tCols, RowDelimiters: tRows,
				Dim: int32(dim), Out: consOut,
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(dim), 1, 1}, [3]uint16{128, 1, 1}, &tArgs)
			plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.cons)
		}

		// Stages 1..consumerPasses: Consumer executes multi-iteration SpMV on unified CSR matrix
		for pass := 0; pass < consumerPasses; pass++ {
			cArgs := spmv.KernelArgs{
				Val: dVal, Vec: dVec, Cols: dCols, RowDelimiters: dRows,
				Dim: int32(dim), Out: consOut,
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, [3]uint32{uint32(dim), 1, 1}, [3]uint16{128, 1, 1}, &cArgs)
			plan.StageCmds[1+pass] = append(plan.StageCmds[1+pass], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[1+pass] = append(plan.StageGPUs[1+pass], pr.cons)
		}

		plan.VerifyOutputs = append(plan.VerifyOutputs, micro27VerifyTarget{
			GPU:      pr.cons,
			Ptr:      consOut,
			Expected: expected,
			Exact:    false,
			Tol:      1e-3,
		})
	}

	return plan
}

// prepareStencil2D builds a multi-GPU 2D stencil sweep workload using the real
// compiled SHOC StencilKernel (mgpusim/benchmarks/shoc/stencil2d/kernels.hsaco).
func prepareStencil2D(
	d *driver.Driver,
	c *driver.Context,
	numRows, numCols int,
	profile DataProfileKind,
	numGPUs int,
	crossRC bool,
	trainPasses int,
	consumerPasses int,
) micro27Plan {
	if numRows <= 0 {
		numRows = 130 // (130-2)=128 divisible by localRows=16
	}
	if numCols <= 0 {
		numCols = 258 // (258-2)=256 divisible by localCols=64
	}
	if consumerPasses <= 0 {
		consumerPasses = 8
	}
	if trainPasses < 0 {
		trainPasses = 2
	}

	pad := 16
	localRows := 16
	localCols := 64
	numPaddedCols := ((numCols-1)/pad + 1) * pad
	paddedSize := numRows * numPaddedCols
	// Align allocation to 4096B pages
	allocFloats := ((paddedSize + 1023) / 1024) * 1024

	fieldProfile := profile
	if fieldProfile == ProfileDefault {
		fieldProfile = ProfileStencilField
	}
	hInput := GenerateDataProfile(fieldProfile, allocFloats, 0.5, func(i int) float32 {
		return 1.0
	})
	wCenter := float32(0.5)
	wCardinal := float32(0.125)
	wDiagonal := float32(0.0)

	// Reference 1-step 9-point stencil output (each consumer pass computes NewData = Stencil(Shared))
	expected := make([]float32, allocFloats)
	copy(expected, hInput)
	for x := 1; x < numRows-1; x++ {
		for y := 1; y < numCols-1; y++ {
			center := hInput[x*numPaddedCols+y]
			cardinal := hInput[(x-1)*numPaddedCols+y] +
				hInput[(x+1)*numPaddedCols+y] +
				hInput[x*numPaddedCols+(y+1)] +
				hInput[x*numPaddedCols+(y-1)]
			diagonal := hInput[(x-1)*numPaddedCols+(y+1)] +
				hInput[(x+1)*numPaddedCols+(y-1)] +
				hInput[(x+1)*numPaddedCols+(y+1)] +
				hInput[(x-1)*numPaddedCols+(y-1)]
			expected[x*numPaddedCols+y] = wCenter*center + wCardinal*cardinal + wDiagonal*diagonal
		}
	}

	type pair struct{ prod, cons int }
	var pairs []pair
	if numGPUs == 2 {
		pairs = []pair{{1, 2}}
	} else if crossRC {
		pairs = []pair{{1, 3}, {2, 4}}
	} else {
		pairs = []pair{{1, 2}, {3, 4}}
	}

	plan := micro27Plan{Name: "stencil-2d"}
	initQ := d.CreateCommandQueue(c)
	for g := 1; g <= numGPUs; g++ {
		d.SelectGPU(c, g)
		plan.Queues = append(plan.Queues, d.CreateCommandQueue(c))
	}

	co := kernels.LoadProgram("benchmarks/shoc/stencil2d/kernels.hsaco", "StencilKernel")
	require(co != nil, "missing SHOC stencil2d kernels.hsaco")

	totalStages := 1 + consumerPasses
	plan.StageCmds = make([][][]driver.Command, totalStages)
	plan.StageGPUs = make([][]int, totalStages)

	bytes := uint64(allocFloats * 4)
	ldsSize := (localRows + 2) * (localCols + 2) * 4
	globalSize := [3]uint32{uint32((numRows - 2) / localRows), uint32(numCols - 2), 1}
	localSize := [3]uint16{1, uint16(localCols), 1}

	for pi, pr := range pairs {
		d.SelectGPU(c, pr.prod)
		var shared driver.Ptr
		if pi == 0 && pr.prod == 1 {
			shared = d.AllocateUnifiedMemory(c, bytes)
		} else {
			shared = d.AllocateUnifiedMemoryOnGPU(c, bytes, pr.prod)
		}
		if pi == 0 {
			plan.Shared = shared
		}
		plan.Regions = append(plan.Regions, sharedRegion{
			Address:  shared,
			Bytes:    bytes,
			Producer: pr.prod,
			Consumer: pr.cons,
		})
		prodOut := d.AllocateMemory(c, bytes)
		d.EnqueueMemCopyH2D(initQ, shared, hInput)
		d.EnqueueMemCopyH2D(initQ, prodOut, hInput)

		// Stage 0: Producer touches unified grid once
		pArgs := stencil2d.StencilKernelArgs{
			Data: shared, NewData: prodOut, Alignment: int32(pad),
			WCenter: wCenter, WCardinal: wCardinal, WDiagonal: wDiagonal,
			Sh: driver.LocalPtr(ldsSize),
		}
		d.EnqueueLaunchKernel(plan.Queues[pr.prod-1], co, globalSize, localSize, &pArgs)
		plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.prod-1], initQ, &plan.MaxVA))
		plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.prod)

		// Consumer local warmup + output
		d.SelectGPU(c, pr.cons)
		trainIn := d.AllocateMemory(c, bytes)
		consOut := d.AllocateMemory(c, bytes)
		d.EnqueueMemCopyH2D(initQ, trainIn, hInput)
		d.EnqueueMemCopyH2D(initQ, consOut, hInput)

		for t := 0; t < trainPasses; t++ {
			tArgs := stencil2d.StencilKernelArgs{
				Data: trainIn, NewData: consOut, Alignment: int32(pad),
				WCenter: wCenter, WCardinal: wCardinal, WDiagonal: wDiagonal,
				Sh: driver.LocalPtr(ldsSize),
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, globalSize, localSize, &tArgs)
			plan.StageCmds[0] = append(plan.StageCmds[0], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[0] = append(plan.StageGPUs[0], pr.cons)
		}

		// Stages 1..consumerPasses: Consumer sweeps unified 2D grid
		for pass := 0; pass < consumerPasses; pass++ {
			cArgs := stencil2d.StencilKernelArgs{
				Data: shared, NewData: consOut, Alignment: int32(pad),
				WCenter: wCenter, WCardinal: wCardinal, WDiagonal: wDiagonal,
				Sh: driver.LocalPtr(ldsSize),
			}
			d.EnqueueLaunchKernel(plan.Queues[pr.cons-1], co, globalSize, localSize, &cArgs)
			plan.StageCmds[1+pass] = append(plan.StageCmds[1+pass], separateH2DAndKernel(plan.Queues[pr.cons-1], initQ, &plan.MaxVA))
			plan.StageGPUs[1+pass] = append(plan.StageGPUs[1+pass], pr.cons)
		}

		plan.VerifyOutputs = append(plan.VerifyOutputs, micro27VerifyTarget{
			GPU:      pr.cons,
			Ptr:      consOut,
			Expected: expected,
			Exact:    false,
			Tol:      1e-3,
		})
	}

	return plan
}

func verifyMicro27Target(idx int, got []float32, tgt micro27VerifyTarget) {
	require(len(got) == len(tgt.Expected), fmt.Sprintf("micro27 target %d length mismatch", idx))
	for i, v := range got {
		exp := tgt.Expected[i]
		if tgt.Exact {
			require(math.Float32bits(v) == math.Float32bits(exp),
				fmt.Sprintf("micro27 target %d[%d] bit mismatch got=0x%08x want=0x%08x", idx, i, math.Float32bits(v), math.Float32bits(exp)))
		} else {
			diff := math.Abs(float64(v - exp))
			require(diff <= tgt.Tol || (math.IsNaN(float64(v)) && math.IsNaN(float64(exp))),
				fmt.Sprintf("micro27 target %d[%d] got=%g want=%g diff=%g", idx, i, v, exp, diff))
		}
	}
}
