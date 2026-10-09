# 10. MGPUSim v3 source atlas

[Guide index](README.md)

Inventory: **394 Go files**, **287 non-test Go files**, **107 test/mock Go files**, in **102 source directories**.

Package explanations are curated. Per-file declarations and source comments are extracted with the Go parser; short comment excerpts describe author intent and are not independent validation. Every non-test Go file has an entry. Test/mock files are listed separately by package. Symbols shown are selected entry points, not an exhaustive API signature reference.

This atlas includes alternate executables, examples, tooling, and acceptance programs. Presence in the tree does not imply use in the default GPU/platform. Non-Go kernel binaries, datasets, frontends, docs, and build configuration are covered in the support-artifact notes at the end.

Regenerate from the workspace root using the commands documented in [scripts/generate_atlas.py](scripts/generate_atlas.py).

## Source directories

- [accelsim_tracing](#pkg-accelsim-tracing)
- [accelsim_tracing/alu](#pkg-accelsim-tracing-alu)
- [accelsim_tracing/benchmark](#pkg-accelsim-tracing-benchmark)
- [accelsim_tracing/gpc](#pkg-accelsim-tracing-gpc)
- [accelsim_tracing/gpu](#pkg-accelsim-tracing-gpu)
- [accelsim_tracing/nvidia](#pkg-accelsim-tracing-nvidia)
- [accelsim_tracing/sm](#pkg-accelsim-tracing-sm)
- [accelsim_tracing/smunit](#pkg-accelsim-tracing-smunit)
- [accelsim_tracing/trace](#pkg-accelsim-tracing-trace)
- [benchmarks](#pkg-benchmarks)
- [benchmarks/amdappsdk/bitonicsort](#pkg-benchmarks-amdappsdk-bitonicsort)
- [benchmarks/amdappsdk/fastwalshtransform](#pkg-benchmarks-amdappsdk-fastwalshtransform)
- [benchmarks/amdappsdk/floydwarshall](#pkg-benchmarks-amdappsdk-floydwarshall)
- [benchmarks/amdappsdk/matrixmultiplication](#pkg-benchmarks-amdappsdk-matrixmultiplication)
- [benchmarks/amdappsdk/matrixtranspose](#pkg-benchmarks-amdappsdk-matrixtranspose)
- [benchmarks/amdappsdk/nbody](#pkg-benchmarks-amdappsdk-nbody)
- [benchmarks/amdappsdk/simpleconvolution](#pkg-benchmarks-amdappsdk-simpleconvolution)
- [benchmarks/compfetch](#pkg-benchmarks-compfetch)
- [benchmarks/dnn/cpu_only_examples/lenet](#pkg-benchmarks-dnn-cpu-only-examples-lenet)
- [benchmarks/dnn/cpu_only_examples/minerva](#pkg-benchmarks-dnn-cpu-only-examples-minerva)
- [benchmarks/dnn/cpu_only_examples/vgg16](#pkg-benchmarks-dnn-cpu-only-examples-vgg16)
- [benchmarks/dnn/cpu_only_examples/xor](#pkg-benchmarks-dnn-cpu-only-examples-xor)
- [benchmarks/dnn/dataset/cifar10](#pkg-benchmarks-dnn-dataset-cifar10)
- [benchmarks/dnn/dataset/imagenet](#pkg-benchmarks-dnn-dataset-imagenet)
- [benchmarks/dnn/dataset/mnist](#pkg-benchmarks-dnn-dataset-mnist)
- [benchmarks/dnn/gputensor](#pkg-benchmarks-dnn-gputensor)
- [benchmarks/dnn/gputraining](#pkg-benchmarks-dnn-gputraining)
- [benchmarks/dnn/layer_benchmarks/conv2d](#pkg-benchmarks-dnn-layer-benchmarks-conv2d)
- [benchmarks/dnn/layer_benchmarks/im2col](#pkg-benchmarks-dnn-layer-benchmarks-im2col)
- [benchmarks/dnn/layer_benchmarks/relu](#pkg-benchmarks-dnn-layer-benchmarks-relu)
- [benchmarks/dnn/layers](#pkg-benchmarks-dnn-layers)
- [benchmarks/dnn/tensor](#pkg-benchmarks-dnn-tensor)
- [benchmarks/dnn/training](#pkg-benchmarks-dnn-training)
- [benchmarks/dnn/training/optimization](#pkg-benchmarks-dnn-training-optimization)
- [benchmarks/dnn/training_benchmarks/lenet](#pkg-benchmarks-dnn-training-benchmarks-lenet)
- [benchmarks/dnn/training_benchmarks/minerva](#pkg-benchmarks-dnn-training-benchmarks-minerva)
- [benchmarks/dnn/training_benchmarks/vgg16](#pkg-benchmarks-dnn-training-benchmarks-vgg16)
- [benchmarks/dnn/training_benchmarks/xor](#pkg-benchmarks-dnn-training-benchmarks-xor)
- [benchmarks/heteromark/aes](#pkg-benchmarks-heteromark-aes)
- [benchmarks/heteromark/fir](#pkg-benchmarks-heteromark-fir)
- [benchmarks/heteromark/kmeans](#pkg-benchmarks-heteromark-kmeans)
- [benchmarks/heteromark/pagerank](#pkg-benchmarks-heteromark-pagerank)
- [benchmarks/matrix/csr](#pkg-benchmarks-matrix-csr)
- [benchmarks/mccl](#pkg-benchmarks-mccl)
- [benchmarks/polybench/atax](#pkg-benchmarks-polybench-atax)
- [benchmarks/polybench/bicg](#pkg-benchmarks-polybench-bicg)
- [benchmarks/rodinia/nw](#pkg-benchmarks-rodinia-nw)
- [benchmarks/shoc/bfs](#pkg-benchmarks-shoc-bfs)
- [benchmarks/shoc/fft](#pkg-benchmarks-shoc-fft)
- [benchmarks/shoc/spmv](#pkg-benchmarks-shoc-spmv)
- [benchmarks/shoc/stencil2d](#pkg-benchmarks-shoc-stencil2d)
- [bitops](#pkg-bitops)
- [driver](#pkg-driver)
- [driver/internal](#pkg-driver-internal)
- [emu](#pkg-emu)
- [insts](#pkg-insts)
- [insts/gcn3disassembler](#pkg-insts-gcn3disassembler)
- [kernels](#pkg-kernels)
- [protocol](#pkg-protocol)
- [samples/aes](#pkg-samples-aes)
- [samples/atax](#pkg-samples-atax)
- [samples/bfs](#pkg-samples-bfs)
- [samples/bicg](#pkg-samples-bicg)
- [samples/bitonicsort](#pkg-samples-bitonicsort)
- [samples/compfetch](#pkg-samples-compfetch)
- [samples/concurrentkernel](#pkg-samples-concurrentkernel)
- [samples/concurrentworkload](#pkg-samples-concurrentworkload)
- [samples/conv2d](#pkg-samples-conv2d)
- [samples/fastwalshtransform](#pkg-samples-fastwalshtransform)
- [samples/fft](#pkg-samples-fft)
- [samples/fir](#pkg-samples-fir)
- [samples/floydwarshall](#pkg-samples-floydwarshall)
- [samples/im2col](#pkg-samples-im2col)
- [samples/kmeans](#pkg-samples-kmeans)
- [samples/lenet](#pkg-samples-lenet)
- [samples/matrixmultiplication](#pkg-samples-matrixmultiplication)
- [samples/matrixtranspose](#pkg-samples-matrixtranspose)
- [samples/memcopy](#pkg-samples-memcopy)
- [samples/minerva](#pkg-samples-minerva)
- [samples/nbody](#pkg-samples-nbody)
- [samples/nw](#pkg-samples-nw)
- [samples/pagerank](#pkg-samples-pagerank)
- [samples/relu](#pkg-samples-relu)
- [samples/runner](#pkg-samples-runner)
- [samples/server](#pkg-samples-server)
- [samples/simpleconvolution](#pkg-samples-simpleconvolution)
- [samples/spmv](#pkg-samples-spmv)
- [samples/stencil2d](#pkg-samples-stencil2d)
- [samples/vgg16](#pkg-samples-vgg16)
- [samples/xor](#pkg-samples-xor)
- [server](#pkg-server)
- [tests/acceptance](#pkg-tests-acceptance)
- [tests/deterministic/empty_kernel](#pkg-tests-deterministic-empty-kernel)
- [tests/deterministic/memcopy](#pkg-tests-deterministic-memcopy)
- [timing/cp](#pkg-timing-cp)
- [timing/cp/internal/dispatching](#pkg-timing-cp-internal-dispatching)
- [timing/cp/internal/resource](#pkg-timing-cp-internal-resource)
- [timing/cu](#pkg-timing-cu)
- [timing/pagemigrationcontroller](#pkg-timing-pagemigrationcontroller)
- [timing/rdma](#pkg-timing-rdma)
- [timing/rob](#pkg-timing-rob)
- [timing/wavefront](#pkg-timing-wavefront)

<a id="pkg-accelsim-tracing"></a>

## `accelsim_tracing`

Separate NVIDIA/Accel-Sim trace-oriented entry point. It is not selected by the normal AMD sample runner; inspect and validate independently before NVIDIA research.

[Open source directory](../../mgpusim/accelsim_tracing)

- [tracer.go](../../mgpusim/accelsim_tracing/tracer.go) — Executable entry point/setup; inspect main and its called builders/workload.
  types: `inputArguments`; entry points: `getInputArguments`, `buildAmpereGPU`, `main`.

<a id="pkg-accelsim-tracing-alu"></a>

## `accelsim_tracing/alu`

Functional execution helpers for the separate trace path.

[Open source directory](../../mgpusim/accelsim_tracing/alu)

- [alu.go](../../mgpusim/accelsim_tracing/alu/alu.go) — Defines ALU, newALU.
  types: `ALU`; entry points: `newALU`.
- [builder.go](../../mgpusim/accelsim_tracing/alu/builder.go) — Construction/defaults and configuration wiring for this package.
  types: `ALUGroup`, `aluGroupMetaData`; entry points: `NewALUGroup`, `Build`, `Execute`; 2 additional declarations in source.
- [doc.go](../../mgpusim/accelsim_tracing/alu/doc.go) — Package alu contains the ALU implementation
- [int32.go](../../mgpusim/accelsim_tracing/alu/int32.go) — Defines int32ALU, newInt32ALU, withParent, Execute.
  types: `int32ALU`; entry points: `newInt32ALU`, `Execute`; 1 additional declarations in source.

<a id="pkg-accelsim-tracing-benchmark"></a>

## `accelsim_tracing/benchmark`

Benchmark submission wrapper for the separate trace path.

[Open source directory](../../mgpusim/accelsim_tracing/benchmark)

- [build.go](../../mgpusim/accelsim_tracing/benchmark/build.go) — Defines BenchMark, NewBenchMark, WithTraceDirPath, Build.
  types: `BenchMark`; entry points: `NewBenchMark`, `Build`, `Exec`; 1 additional declarations in source.
- [doc.go](../../mgpusim/accelsim_tracing/benchmark/doc.go) — Package benchmark contains the driver which links traces and the simulator

<a id="pkg-accelsim-tracing-gpc"></a>

## `accelsim_tracing/gpc`

Trace-path GPU processing cluster assembly.

[Open source directory](../../mgpusim/accelsim_tracing/gpc)

- [builder.go](../../mgpusim/accelsim_tracing/gpc/builder.go) — Construction/defaults and configuration wiring for this package.
  types: `GPC`, `gpcMetaData`; entry points: `NewGPC`, `Build`, `IsFree`, `Execute`; 11 additional declarations in source.
- [default.go](../../mgpusim/accelsim_tracing/gpc/default.go) — Defines defaultDispatcher, newDefaultDispatcher, withParent, dispatch.
  types: `defaultDispatcher`; entry points: `newDefaultDispatcher`, `dispatch`; 1 additional declarations in source.
- [dispatcher.go](../../mgpusim/accelsim_tracing/gpc/dispatcher.go) — Defines gpcDispatcher, buildDispatcher.
  types: `gpcDispatcher`; entry points: `buildDispatcher`.
- [doc.go](../../mgpusim/accelsim_tracing/gpc/doc.go) — Package gpc implements the simulation components for the GPC Level.

<a id="pkg-accelsim-tracing-gpu"></a>

## `accelsim_tracing/gpu`

Trace-path GPU construction/assembly.

[Open source directory](../../mgpusim/accelsim_tracing/gpu)

- [builder.go](../../mgpusim/accelsim_tracing/gpu/builder.go) — Source comment: RunThreadBlock runs a threadblock on the GPU \[todo\] how to handle the relationship between trace.threadblock and truethreadblock
  types: `GPU`, `gpuMetaData`; entry points: `NewGPU`, `Build`, `RunThreadBlock`; 13 additional declarations in source.
- [default.go](../../mgpusim/accelsim_tracing/gpu/default.go) — Defines defaultDispatcher, newDefaultDispatcher, withParent, dispatch.
  types: `defaultDispatcher`; entry points: `newDefaultDispatcher`, `dispatch`; 1 additional declarations in source.
- [dispatcher.go](../../mgpusim/accelsim_tracing/gpu/dispatcher.go) — Defines gpuDispatcher, buildDispatcher.
  types: `gpuDispatcher`; entry points: `buildDispatcher`.
- [doc.go](../../mgpusim/accelsim_tracing/gpu/doc.go) — Package gpu implements the simulation components for the GPU level.

<a id="pkg-accelsim-tracing-nvidia"></a>

## `accelsim_tracing/nvidia`

NVIDIA instruction/register/type definitions for the separate trace-oriented path.

[Open source directory](../../mgpusim/accelsim_tracing/nvidia)

- [byte.go](../../mgpusim/accelsim_tracing/nvidia/byte.go) — Package constants/variables, registrations, or embedded assets; inspect linked source.
- [dim3.go](../../mgpusim/accelsim_tracing/nvidia/dim3.go) — Defines Dim3.
  types: `Dim3`.
- [doc.go](../../mgpusim/accelsim_tracing/nvidia/doc.go) — Package nvidia includes basic const, types and structs for nvidia tracing
- [opcode.go](../../mgpusim/accelsim_tracing/nvidia/opcode.go) — Source comment: VariableType \[todo\] how to construct these?
  types: `VariableType`, `OpCodeType`, `Opcode`; entry points: `NewOpcode`, `String`, `OpcodeType`, `VariableType`, `init`.
- [register.go](../../mgpusim/accelsim_tracing/nvidia/register.go) — Defines Register, NewRegister, String, ID.
  types: `Register`; entry points: `NewRegister`, `String`, `ID`, `IsZeroRegister`, `init`.
- [thread_block.go](../../mgpusim/accelsim_tracing/nvidia/thread_block.go) — Defines ThreadBlock, Warp, Instruction.
  types: `ThreadBlock`, `Warp`, `Instruction`.

<a id="pkg-accelsim-tracing-sm"></a>

## `accelsim_tracing/sm`

Trace-path streaming multiprocessor assembly.

[Open source directory](../../mgpusim/accelsim_tracing/sm)

- [builder.go](../../mgpusim/accelsim_tracing/sm/builder.go) — Construction/defaults and configuration wiring for this package.
  types: `SM`, `smMetaData`; entry points: `NewSM`, `Build`, `IsFree`, `Execute`; 8 additional declarations in source.
- [default.go](../../mgpusim/accelsim_tracing/sm/default.go) — Defines defaultDispatcher, newDefaultDispatcher, withParent, dispatch.
  types: `defaultDispatcher`; entry points: `newDefaultDispatcher`, `dispatch`; 1 additional declarations in source.
- [dispacther.go](../../mgpusim/accelsim_tracing/sm/dispacther.go) — Defines smDispatcher, buildDispatcher.
  types: `smDispatcher`; entry points: `buildDispatcher`.
- [doc.go](../../mgpusim/accelsim_tracing/sm/doc.go) — Package sm implements the simulation components for the SM level.

<a id="pkg-accelsim-tracing-smunit"></a>

## `accelsim_tracing/smunit`

Trace-path dispatch, register files, execution/memory/branch units, and SM-unit behavior.

[Open source directory](../../mgpusim/accelsim_tracing/smunit)

- [builder.go](../../mgpusim/accelsim_tracing/smunit/builder.go) — Construction/defaults and configuration wiring for this package.
  types: `SMUnit`, `smUnitMetaData`; entry points: `NewSMUnit`, `Build`, `IsFree`, `Execute`; 5 additional declarations in source.
- [default.go](../../mgpusim/accelsim_tracing/smunit/default.go) — Defines defaultDispatcher, newDefaultDispatcher, withParent, dispatch.
  types: `defaultDispatcher`; entry points: `newDefaultDispatcher`, `dispatch`; 1 additional declarations in source.
- [dispatcher.go](../../mgpusim/accelsim_tracing/smunit/dispatcher.go) — Defines smUnitDispatcher, buildDispatcher.
  types: `smUnitDispatcher`; entry points: `buildDispatcher`.
- [doc.go](../../mgpusim/accelsim_tracing/smunit/doc.go) — Package smunit implements the simulation components for the SM Unit level.
- [registerfile.go](../../mgpusim/accelsim_tracing/smunit/registerfile.go) — Defines RegisterFile, Read, Write, buildRegisterFile.
  types: `RegisterFile`; entry points: `Read`, `Write`, `buildRegisterFile`.

<a id="pkg-accelsim-tracing-trace"></a>

## `accelsim_tracing/trace`

Trace input structures, kernels, warps, blocks, memory-copy records, conversion, and execution grouping.

[Open source directory](../../mgpusim/accelsim_tracing/trace)

- [convert.go](../../mgpusim/accelsim_tracing/trace/convert.go) — Defines generateNVThreadBlock, generateNVWarp, generateNVInst.
  entry points: `generateNVThreadBlock`, `generateNVWarp`, `generateNVInst`.
- [doc.go](../../mgpusim/accelsim_tracing/trace/doc.go) — Package trace deals with trace parsing
- [kernel.go](../../mgpusim/accelsim_tracing/trace/kernel.go) — Defines kernel, Type, Execute.
  types: `kernel`; entry points: `Type`, `Execute`.
- [memory_copy.go](../../mgpusim/accelsim_tracing/trace/memory_copy.go) — Defines memCopy, memCopyParent, Type, Execute.
  types: `memCopy`, `memCopyParent`; entry points: `Type`, `Execute`.
- [thread_block.go](../../mgpusim/accelsim_tracing/trace/thread_block.go) — Defines threadBlock, parseThreadBlocks, parseThreadBlockDim.
  types: `threadBlock`; entry points: `parseThreadBlocks`, `parseThreadBlockDim`.
- [trace.go](../../mgpusim/accelsim_tracing/trace/trace.go) — Defines Trace, NewTrace, WithTraceDirPath, Build.
  types: `Trace`; entry points: `NewTrace`, `Build`, `Exec`, `parseKernelsList`; 1 additional declarations in source.
- [trace_execs.go](../../mgpusim/accelsim_tracing/trace/trace_execs.go) — Defines traceExecs, parseTraceExecs.
  types: `traceExecs`; entry points: `parseTraceExecs`.
- [trace_group.go](../../mgpusim/accelsim_tracing/trace/trace_group.go) — Defines traceGroup, NewTraceGroup, WithFilePath, Build.
  types: `traceGroup`; entry points: `NewTraceGroup`, `Build`, `Exec`, `buildFileScanner`, `parseTraceHeader`, `parseThreadBlocks`; 1 additional declarations in source.
- [trace_header.go](../../mgpusim/accelsim_tracing/trace/trace_header.go) — Source comment: Shaoyu: Maybe we can parse the attrs in order and avoid using swicth-case here
  types: `traceHeader`; entry points: `parseHeaderParam`, `updateParam`.
- [warp.go](../../mgpusim/accelsim_tracing/trace/warp.go) — Source comment: \[todo\]: understand memory format
  types: `warp`, `instruction`; entry points: `parseWarp`, `parseInst`, `parseMemory`.

<a id="pkg-benchmarks"></a>

## `benchmarks`

Benchmark interface expected by the sample runner: execution, verification, GPU selection, and unified allocation selection.

[Open source directory](../../mgpusim/benchmarks)

- [benchmark.go](../../mgpusim/benchmarks/benchmark.go) — Package benchmarks defines Benchmark interface.
  types: `Benchmark`.

<a id="pkg-benchmarks-amdappsdk-bitonicsort"></a>

## `benchmarks/amdappsdk/bitonicsort`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/bitonicsort)

- [bitonicsort.go](../../mgpusim/benchmarks/amdappsdk/bitonicsort/bitonicsort.go) — Package bitonicsort implements the bitonicsort benchmark from AMDAPPSDK.
  types: `BitonicKernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `loadProgram`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `initMem`; 4 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-fastwalshtransform"></a>

## `benchmarks/amdappsdk/fastwalshtransform`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/fastwalshtransform)

- [fastwalshtransform.go](../../mgpusim/benchmarks/amdappsdk/fastwalshtransform/fastwalshtransform.go) — Package fastwalshtransform implements the fastwalshtransform benchmark from AMDAPPSDK.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `loadProgram`, `SetUnifiedMemory`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-floydwarshall"></a>

## `benchmarks/amdappsdk/floydwarshall`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/floydwarshall)

- [floydwarshall.go](../../mgpusim/benchmarks/amdappsdk/floydwarshall/floydwarshall.go) — Package floydwarshall implements the Floyd-Warshall benchmark from AMDAPPSDK.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-matrixmultiplication"></a>

## `benchmarks/amdappsdk/matrixmultiplication`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/matrixmultiplication)

- [benchmark.go](../../mgpusim/benchmarks/amdappsdk/matrixmultiplication/benchmark.go) — Package matrixmultiplication implements the matrix multiplication benchmark from AMDAPPSDK.
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `Run`, `SetUnifiedMemory`, `initMem`, `exec`; 1 additional declarations in source.
- [matrix.go](../../mgpusim/benchmarks/amdappsdk/matrixmultiplication/matrix.go) — Source comment: Matrix defines a matrix
  types: `Matrix`; entry points: `NewMatrix`.
- [mm.go](../../mgpusim/benchmarks/amdappsdk/matrixmultiplication/mm.go) — Source comment: A MatrixMultiplier is a service type that can calculate the result of matrix -matrix multiplication.
  types: `MatrixMultiplier`, `GPUMatrixMultiplier`, `KernelArgs`, `CPUMatrixMultiplier`; entry points: `NewGPUMatrixMultiplier`, `SelectGPU`, `Multiply`, `launchKernel`, `initMemory`, `copyDataBackFromGPU`; 2 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-matrixtranspose"></a>

## `benchmarks/amdappsdk/matrixtranspose`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/matrixtranspose)

- [matrixtranspose.go](../../mgpusim/benchmarks/amdappsdk/matrixtranspose/matrixtranspose.go) — Package matrixtranspose implements the matrix transpose benchmark from AMDAPPSDK.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 2 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-nbody"></a>

## `benchmarks/amdappsdk/nbody`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/nbody)

- [nbody.go](../../mgpusim/benchmarks/amdappsdk/nbody/nbody.go) — Package nbody include the benchmark of NBody sample Derived from SDKSample base class
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 5 additional declarations in source.

<a id="pkg-benchmarks-amdappsdk-simpleconvolution"></a>

## `benchmarks/amdappsdk/simpleconvolution`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/amdappsdk/simpleconvolution)

- [simpleconvolution.go](../../mgpusim/benchmarks/amdappsdk/simpleconvolution/simpleconvolution.go) — Package simpleconvolution implements the Simple Convolution benchmark from AMDAPPSDK.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `SetMaskSize`, `Run`; 4 additional declarations in source.

<a id="pkg-benchmarks-compfetch"></a>

## `benchmarks/compfetch`

Twelve lossless OpenCL codec pairs: common chunk ABI, embedded gfx803 kernels, byte-exact round-trip harness, and opt-in functional/timing/interop tests. No adaptive policy or prefetch scheduler.

[Open source directory](../../mgpusim/benchmarks/compfetch)

- [codec.go](../../mgpusim/benchmarks/compfetch/codec.go) — Package compfetch exposes software compression kernels for MGPUSim v3. It implements codecs only; scheduling, adaptation, and migration are external.
  types: `Args`, `Result`; entry points: `Kernel`, `RoundTrip`.

Tests and fixtures: [codec_test.go](../../mgpusim/benchmarks/compfetch/codec_test.go).

<a id="pkg-benchmarks-dnn-cpu-only-examples-lenet"></a>

## `benchmarks/dnn/cpu_only_examples/lenet`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/cpu_only_examples/lenet)

- [main.go](../../mgpusim/benchmarks/dnn/cpu_only_examples/lenet/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `defineNetwork`.

<a id="pkg-benchmarks-dnn-cpu-only-examples-minerva"></a>

## `benchmarks/dnn/cpu_only_examples/minerva`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/cpu_only_examples/minerva)

- [main.go](../../mgpusim/benchmarks/dnn/cpu_only_examples/minerva/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-benchmarks-dnn-cpu-only-examples-vgg16"></a>

## `benchmarks/dnn/cpu_only_examples/vgg16`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/cpu_only_examples/vgg16)

- [main.go](../../mgpusim/benchmarks/dnn/cpu_only_examples/vgg16/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `getNetwork`.

<a id="pkg-benchmarks-dnn-cpu-only-examples-xor"></a>

## `benchmarks/dnn/cpu_only_examples/xor`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/cpu_only_examples/xor)

- [datasource.go](../../mgpusim/benchmarks/dnn/cpu_only_examples/xor/datasource.go) — Source comment: DataSource generate XOR data.
  types: `DataSource`; entry points: `NewDataSource`, `NextBatch`, `Rewind`.
- [xor.go](../../mgpusim/benchmarks/dnn/cpu_only_examples/xor/xor.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-benchmarks-dnn-dataset-cifar10"></a>

## `benchmarks/dnn/dataset/cifar10`

DNN input dataset loading/parsing. These host data utilities determine workload inputs rather than timing hardware service.

[Open source directory](../../mgpusim/benchmarks/dnn/dataset/cifar10)

- [cifar10.go](../../mgpusim/benchmarks/dnn/dataset/cifar10/cifar10.go) — Package cifar10 provides an interface to read the cifar-10 dataset.
  types: `DataSet`; entry points: `initTrain`, `initTest`, `openTrainingFile`, `openTestFile`, `HasNext`, `isFirstChannel`; 4 additional declarations in source.
- [datasource.go](../../mgpusim/benchmarks/dnn/dataset/cifar10/datasource.go) — Source comment: A DataSource provides convenient solution to feed data to neural networks.
  types: `DataSource`; entry points: `NewTrainingDataSource`, `NewTestDataSource`, `loadAllData`, `NextBatch`, `Rewind`.

<a id="pkg-benchmarks-dnn-dataset-imagenet"></a>

## `benchmarks/dnn/dataset/imagenet`

DNN input dataset loading/parsing. These host data utilities determine workload inputs rather than timing hardware service.

[Open source directory](../../mgpusim/benchmarks/dnn/dataset/imagenet)

- [datasource.go](../../mgpusim/benchmarks/dnn/dataset/imagenet/datasource.go) — Source comment: A DataSource provides convenient solution to feed data to neural networks.
  types: `DataSource`; entry points: `NewTrainingDataSource`, `NewTestDataSource`, `NextBatch`, `Rewind`.
- [imagenet.go](../../mgpusim/benchmarks/dnn/dataset/imagenet/imagenet.go) — Package imagenet provides an interface to read the imagenet interface.
  types: `DataSet`; entry points: `NewDataSet`, `HasNext`, `Next`, `Reset`, `getDirPath`, `dieOnErr`.

<a id="pkg-benchmarks-dnn-dataset-mnist"></a>

## `benchmarks/dnn/dataset/mnist`

DNN input dataset loading/parsing. These host data utilities determine workload inputs rather than timing hardware service.

[Open source directory](../../mgpusim/benchmarks/dnn/dataset/mnist)

- [datasource.go](../../mgpusim/benchmarks/dnn/dataset/mnist/datasource.go) — Source comment: A DataSource provides convenient solution to feed data to neural networks.
  types: `DataSource`; entry points: `NewTrainingDataSource`, `NewTestDataSource`, `loadAllData`, `NextBatch`, `Rewind`.
- [mnist.go](../../mgpusim/benchmarks/dnn/dataset/mnist/mnist.go) — Package mnist provides an interface to read the MNIST interface.
  types: `DataSet`; entry points: `OpenTrainingFile`, `OpenTestFile`, `HasNext`, `Next`, `getDirPath`, `openGZip`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-gputensor"></a>

## `benchmarks/dnn/gputensor`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/gputensor)

- [operator.go](../../mgpusim/benchmarks/dnn/gputensor/operator.go) — Source comment: GPUOperator can perform operations on GPU tensors.
  types: `GPUOperator`, `repeatArgs`, `transposeKernelArgs`, `rotateKernelArgs`, `dilateKernelArgs`; entry points: `NewGPUOperator`, `EnableVerification`, `ReportTime`, `gpuTensorToCPUTensor`, `tensorMustMatch`, `descriptorMustMatch`; 64 additional declarations in source.
- [tensor.go](../../mgpusim/benchmarks/dnn/gputensor/tensor.go) — Package gputensor provides GPU tensor and tensor operation implementations.
  types: `Tensor`; entry points: `Dim`, `NumElement`, `Size`, `SetSize`, `Descriptor`, `SetDescriptor`; 2 additional declarations in source.

Tests and fixtures: [operator_test.go](../../mgpusim/benchmarks/dnn/gputensor/operator_test.go); [tensor_suite_test.go](../../mgpusim/benchmarks/dnn/gputensor/tensor_suite_test.go).

<a id="pkg-benchmarks-dnn-gputraining"></a>

## `benchmarks/dnn/gputraining`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/gputraining)

- [dataparallelism.go](../../mgpusim/benchmarks/dnn/gputraining/dataparallelism.go) — Source comment: DataParallelismMultiGPUTrainer can use multiple GPUs to train the DNN model in the data parallelism style.
  types: `DataParallelismMultiGPUTrainer`; entry points: `Train`, `calculateBatchGradientAllGPUs`, `calculateBatchGradientOneGPU`, `forward`, `calculateLoss`, `backward`; 4 additional declarations in source.
- [doc.go](../../mgpusim/benchmarks/dnn/gputraining/doc.go) — Package gputraining defines GPU training process.

<a id="pkg-benchmarks-dnn-layer-benchmarks-conv2d"></a>

## `benchmarks/dnn/layer_benchmarks/conv2d`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/layer_benchmarks/conv2d)

- [benchmark.go](../../mgpusim/benchmarks/dnn/layer_benchmarks/conv2d/benchmark.go) — Package conv2d defines a benchmark for the Convolutional Layer.
  types: `Benchmark`; entry points: `NewBenchmark`, `EnableVerification`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `calculateOutputSize`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-layer-benchmarks-im2col"></a>

## `benchmarks/dnn/layer_benchmarks/im2col`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/layer_benchmarks/im2col)

- [benchmark.go](../../mgpusim/benchmarks/dnn/layer_benchmarks/im2col/benchmark.go) — Package im2col defines a benchmark for the im2col operation.
  types: `Benchmark`; entry points: `NewBenchmark`, `EnableVerification`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `calculateOutputSize`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-layer-benchmarks-relu"></a>

## `benchmarks/dnn/layer_benchmarks/relu`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/layer_benchmarks/relu)

- [main.go](../../mgpusim/benchmarks/dnn/layer_benchmarks/relu/main.go) — Package relu implements the relu algorithm as a benchmark.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `initMem`, `exec`; 1 additional declarations in source.

<a id="pkg-benchmarks-dnn-layers"></a>

## `benchmarks/dnn/layers`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/layers)

- [avgpooling.go](../../mgpusim/benchmarks/dnn/layers/avgpooling.go) — Source comment: AvgPoolingLayer can perform avgpooling forward and backward propagation operations.
  types: `AvgPoolingLayer`; entry points: `NewAvgPoolingLayer`, `Forward`, `Backward`, `Randomize`, `Parameters`, `Gradients`.
- [conv2d.go](../../mgpusim/benchmarks/dnn/layers/conv2d.go) — Source comment: Conv2D is a regular convolutional layer.
  types: `Conv2D`; entry points: `NewConv2D`, `allocateBuffers`, `numParam`, `numWeight`, `numBias`, `Randomize`; 15 additional declarations in source.
- [doc.go](../../mgpusim/benchmarks/dnn/layers/doc.go) — Package layers defines common DNN layers.
- [fullconnectedlayer.go](../../mgpusim/benchmarks/dnn/layers/fullconnectedlayer.go) — Source comment: A FullyConnectedLayer implements a fully connected layer.
  types: `FullyConnectedLayer`; entry points: `NewFullyConnectedLayer`, `Randomize`, `Forward`, `Backward`, `calculateWeightGradients`, `calculateBiasGradients`; 3 additional declarations in source.
- [layer.go](../../mgpusim/benchmarks/dnn/layers/layer.go) — Source comment: A Layer can do both forward and backward propagation.
  types: `Layer`.
- [maxpooling.go](../../mgpusim/benchmarks/dnn/layers/maxpooling.go) — Source comment: MaxPoolingLayer can perform maxpooling forward and backward propagation operations.
  types: `MaxPoolingLayer`; entry points: `NewMaxPoolingLayer`, `Forward`, `Backward`, `Randomize`, `Parameters`, `Gradients`.
- [relulayer.go](../../mgpusim/benchmarks/dnn/layers/relulayer.go) — Source comment: ReluLayer implements a Rectified Linear Unit.
  types: `ReluLayer`; entry points: `NewReluLayer`, `Randomize`, `Forward`, `Backward`, `Parameters`, `Gradients`.

Tests and fixtures: [conv2d_test.go](../../mgpusim/benchmarks/dnn/layers/conv2d_test.go); [fullyconnectedlayer_test.go](../../mgpusim/benchmarks/dnn/layers/fullyconnectedlayer_test.go); [layers_suite_test.go](../../mgpusim/benchmarks/dnn/layers/layers_suite_test.go); [relulayer_test.go](../../mgpusim/benchmarks/dnn/layers/relulayer_test.go).

<a id="pkg-benchmarks-dnn-tensor"></a>

## `benchmarks/dnn/tensor`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/tensor)

- [operator.go](../../mgpusim/benchmarks/dnn/tensor/operator.go) — Source comment: Operator can process tensors
  types: `Operator`, `CPUOperator`; entry points: `Create`, `CreateWithData`, `Free`, `Copy`, `Dump`, `Init`; 35 additional declarations in source.
- [tensor.go](../../mgpusim/benchmarks/dnn/tensor/tensor.go) — Package tensor defines the tensor interface.
  types: `Tensor`, `SimpleTensor`; entry points: `Dim`, `NumElement`, `Size`, `SetSize`, `Vector`, `Descriptor`; 1 additional declarations in source.

Tests and fixtures: [operator_test.go](../../mgpusim/benchmarks/dnn/tensor/operator_test.go); [tensor_suite_test.go](../../mgpusim/benchmarks/dnn/tensor/tensor_suite_test.go).

<a id="pkg-benchmarks-dnn-training"></a>

## `benchmarks/dnn/training`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training)

- [crossentropy.go](../../mgpusim/benchmarks/dnn/training/crossentropy.go) — Source comment: CrossEntropy calculates cross entropy loss function.
  types: `CrossEntropy`; entry points: `NewCrossEntropy`, `Loss`.
- [datasource.go](../../mgpusim/benchmarks/dnn/training/datasource.go) — Source comment: DataSource can provide data for training and testing.
  types: `DataSource`.
- [doc.go](../../mgpusim/benchmarks/dnn/training/doc.go) — Package training implements gradient descent training method.
- [lossfunction.go](../../mgpusim/benchmarks/dnn/training/lossfunction.go) — Source comment: LossFunction defines how loss is calculated.
  types: `LossFunction`.
- [softmaxcrossentropy.go](../../mgpusim/benchmarks/dnn/training/softmaxcrossentropy.go) — Source comment: SoftmaxCrossEntropy can calculate the softmax and cross entropy together.
  types: `SoftmaxCrossEntropy`; entry points: `NewSoftmaxCrossEntropy`, `Loss`.
- [tester.go](../../mgpusim/benchmarks/dnn/training/tester.go) — Source comment: Tester runs a forward propagation and tests the overall accuracy.
  types: `Tester`; entry points: `Test`.
- [trainer.go](../../mgpusim/benchmarks/dnn/training/trainer.go) — Source comment: A Network represents a group of layers and how they are connected.
  types: `Network`, `Trainer`; entry points: `Train`, `forward`, `calculateLoss`, `backward`, `updateParameters`, `test`; 1 additional declarations in source.

Tests and fixtures: [crossentropy_test.go](../../mgpusim/benchmarks/dnn/training/crossentropy_test.go); [mock_layers_test.go](../../mgpusim/benchmarks/dnn/training/mock_layers_test.go); [mock_optimization_test.go](../../mgpusim/benchmarks/dnn/training/mock_optimization_test.go); [mock_tensor_test.go](../../mgpusim/benchmarks/dnn/training/mock_tensor_test.go); [mock_training_test.go](../../mgpusim/benchmarks/dnn/training/mock_training_test.go); [softmaxcrossentropy_test.go](../../mgpusim/benchmarks/dnn/training/softmaxcrossentropy_test.go); [trainer_test.go](../../mgpusim/benchmarks/dnn/training/trainer_test.go); [training_suite_test.go](../../mgpusim/benchmarks/dnn/training/training_suite_test.go).

<a id="pkg-benchmarks-dnn-training-optimization"></a>

## `benchmarks/dnn/training/optimization`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training/optimization)

- [adam.go](../../mgpusim/benchmarks/dnn/training/optimization/adam.go) — Source comment: Adam runs the Adam optimization algorithm.
  types: `Adam`; entry points: `NewAdam`, `UpdateParameters`.
- [alg.go](../../mgpusim/benchmarks/dnn/training/optimization/alg.go) — Source comment: An Alg can uses the gradient to update model parameters.
  types: `Alg`.
- [doc.go](../../mgpusim/benchmarks/dnn/training/optimization/doc.go) — Package optimization defines commonly used optimization algorithms.
- [layer.go](../../mgpusim/benchmarks/dnn/training/optimization/layer.go) — Source comment: Layer define the Layer interface used by the optimization algorithm.
  types: `Layer`.
- [momentum.go](../../mgpusim/benchmarks/dnn/training/optimization/momentum.go) — Source comment: Momentum runs a exponentially weighted averaging over gradients.
  types: `Momentum`; entry points: `NewMomentum`, `UpdateParameters`.
- [rmsprop.go](../../mgpusim/benchmarks/dnn/training/optimization/rmsprop.go) — Source comment: RMSProp runs RMSProp optimization algorithm.
  types: `RMSProp`; entry points: `NewRMSProp`, `UpdateParameters`.
- [sgd.go](../../mgpusim/benchmarks/dnn/training/optimization/sgd.go) — Source comment: SGD is an optimizer that runs SGD algorithm
  types: `SGD`; entry points: `NewSGD`, `UpdateParameters`.

Tests and fixtures: [mock_layers_test.go](../../mgpusim/benchmarks/dnn/training/optimization/mock_layers_test.go); [mock_tensor_test.go](../../mgpusim/benchmarks/dnn/training/optimization/mock_tensor_test.go); [optimization_suite_test.go](../../mgpusim/benchmarks/dnn/training/optimization/optimization_suite_test.go); [sgd_test.go](../../mgpusim/benchmarks/dnn/training/optimization/sgd_test.go).

<a id="pkg-benchmarks-dnn-training-benchmarks-lenet"></a>

## `benchmarks/dnn/training_benchmarks/lenet`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training_benchmarks/lenet)

- [benchmark.go](../../mgpusim/benchmarks/dnn/training_benchmarks/lenet/benchmark.go) — Package lenet implements lenet network training.
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `init`, `defineNetwork`, `createTrainer`, `randomizeParams`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-training-benchmarks-minerva"></a>

## `benchmarks/dnn/training_benchmarks/minerva`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training_benchmarks/minerva)

- [benchmark.go](../../mgpusim/benchmarks/dnn/training_benchmarks/minerva/benchmark.go) — Package minerva implements minerva network training.
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `init`, `defineNetwork`, `createTrainer`, `randomizeParams`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-training-benchmarks-vgg16"></a>

## `benchmarks/dnn/training_benchmarks/vgg16`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training_benchmarks/vgg16)

- [benchmark.go](../../mgpusim/benchmarks/dnn/training_benchmarks/vgg16/benchmark.go) — Package vgg16 implements VGG16 network training.
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `init`, `defineNetwork`, `createTrainer`, `randomizeParams`; 3 additional declarations in source.

<a id="pkg-benchmarks-dnn-training-benchmarks-xor"></a>

## `benchmarks/dnn/training_benchmarks/xor`

DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation.

[Open source directory](../../mgpusim/benchmarks/dnn/training_benchmarks/xor)

- [datasource.go](../../mgpusim/benchmarks/dnn/training_benchmarks/xor/datasource.go) — Source comment: DataSource defines the training dataset for the xor operation.
  types: `DataSource`; entry points: `NewDataSource`, `NextBatch`, `Rewind`.
- [xor.go](../../mgpusim/benchmarks/dnn/training_benchmarks/xor/xor.go) — Package xor implements a extremely simple network that can perform the xor operation.
  types: `Benchmark`; entry points: `NewBenchmark`, `enableLayerVerification`, `SelectGPU`, `Run`, `printLayerParams`, `Verify`; 1 additional declarations in source.

<a id="pkg-benchmarks-heteromark-aes"></a>

## `benchmarks/heteromark/aes`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/heteromark/aes)

- [aes.go](../../mgpusim/benchmarks/heteromark/aes/aes.go) — Package aes implements the AES benchmark form Hetero-Mark.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `initMem`, `Run`; 3 additional declarations in source.

<a id="pkg-benchmarks-heteromark-fir"></a>

## `benchmarks/heteromark/fir`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/heteromark/fir)

- [fir.go](../../mgpusim/benchmarks/heteromark/fir/fir.go) — Package fir implements the FIR benchmark form Hetero-Mark.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `initMem`, `exec`; 1 additional declarations in source.

<a id="pkg-benchmarks-heteromark-kmeans"></a>

## `benchmarks/heteromark/kmeans`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/heteromark/kmeans)

- [kmeans.go](../../mgpusim/benchmarks/heteromark/kmeans/kmeans.go) — Package kmeans implements the Kmeans benchmark form Hetero-Mark.
  types: `SwapArgs`, `ComputeArgs`, `Benchmark`; entry points: `NewBenchmark`, `loadKernels`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `initMem`; 13 additional declarations in source.

<a id="pkg-benchmarks-heteromark-pagerank"></a>

## `benchmarks/heteromark/pagerank`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/heteromark/pagerank)

- [pagerank.go](../../mgpusim/benchmarks/heteromark/pagerank/pagerank.go) — Package pagerank implements the PageRank benchmark form Hetero-Mark.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-matrix-csr"></a>

## `benchmarks/matrix/csr`

CSR sparse-matrix data structures/generation consumed by matrix/graph workloads.

[Open source directory](../../mgpusim/benchmarks/matrix/csr)

- [csrmatrix.go](../../mgpusim/benchmarks/matrix/csr/csrmatrix.go) — Package csr provides a csr matrix definition
  types: `Matrix`.
- [matrixgenerator.go](../../mgpusim/benchmarks/matrix/csr/matrixgenerator.go) — Source comment: MatrixGenerator defines a matrix generator
  types: `MatrixGenerator`; entry points: `MakeMatrixGenerator`, `GenerateMatrix`, `init`, `generateConnections`, `normalize`, `outputCSRFormat`; 7 additional declarations in source.

<a id="pkg-benchmarks-mccl"></a>

## `benchmarks/mccl`

GPU-kernel-based collective helpers (communicators, broadcast, ring all-reduce average). Host queue drains define synchronization and overlap.

[Open source directory](../../mgpusim/benchmarks/mccl)

- [allreduce.go](../../mgpusim/benchmarks/mccl/allreduce.go) — Source comment: AllReduceRing performs AllReduce average operation.
  entry points: `AllReduceRing`, `createCommandQueues`, `allReducePushToBuffer`, `allReduceReduce`, `allReducePushToGPU`.
- [broadcast.go](../../mgpusim/benchmarks/mccl/broadcast.go) — Source comment: BroadcastRing broadcast data from the root to other GPUs.
  entry points: `BroadcastRing`.
- [communicator.go](../../mgpusim/benchmarks/mccl/communicator.go) — Source comment: Communicator is a struct that helps gpu to communicate.
  types: `Communicator`; entry points: `NewCommunicator`, `CommInitAll`, `CommInitAllMultipleContexts`.
- [helper_functions.go](../../mgpusim/benchmarks/mccl/helper_functions.go) — Package mccl provides a collective communication library implementation.
  entry points: `init`, `loadKernel`, `computeGPUDist`, `minUint64`, `min`.
- [struct.go](../../mgpusim/benchmarks/mccl/struct.go) — Defines pushKernelArgs, allReduceReduceKernelArgs.
  types: `pushKernelArgs`, `allReduceReduceKernelArgs`.

Tests and fixtures: [mccl_suite_test.go](../../mgpusim/benchmarks/mccl/mccl_suite_test.go); [mccl_test.go](../../mgpusim/benchmarks/mccl/mccl_test.go).

<a id="pkg-benchmarks-polybench-atax"></a>

## `benchmarks/polybench/atax`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/polybench/atax)

- [benchmark.go](../../mgpusim/benchmarks/polybench/atax/benchmark.go) — Package atax implements the ATAX benchmark from Polybench.
  types: `Kernel1Args`, `Kernel2Args`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-polybench-bicg"></a>

## `benchmarks/polybench/bicg`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/polybench/bicg)

- [benchmark.go](../../mgpusim/benchmarks/polybench/bicg/benchmark.go) — Package bicg implements the bicg benchmark from Polybench.
  types: `Kernel1Args`, `Kernel2Args`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-rodinia-nw"></a>

## `benchmarks/rodinia/nw`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/rodinia/nw)

- [benchmark.go](../../mgpusim/benchmarks/rodinia/nw/benchmark.go) — Package nw defines the Needleman–Wunsch benchmark
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `loadProgram`, `SetLength`, `SetPenalty`, `SelectGPU`, `Run`; 12 additional declarations in source.

<a id="pkg-benchmarks-shoc-bfs"></a>

## `benchmarks/shoc/bfs`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/shoc/bfs)

- [bfs.go](../../mgpusim/benchmarks/shoc/bfs/bfs.go) — Package bfs implements the bfs benchmark from the SHOC suite.
  types: `KernelArg`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.
- [graph.go](../../mgpusim/benchmarks/shoc/bfs/graph.go) — Defines node, graph, generate, loadGraph.
  types: `node`, `graph`; entry points: `generate`, `loadGraph`, `addEdge`, `grow`, `asEdgeList`, `dump`.

<a id="pkg-benchmarks-shoc-fft"></a>

## `benchmarks/shoc/fft`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/shoc/fft)

- [fft.go](../../mgpusim/benchmarks/shoc/fft/fft.go) — Package fft include the benchmark of Fourier
  types: `Float2`, `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 4 additional declarations in source.

<a id="pkg-benchmarks-shoc-spmv"></a>

## `benchmarks/shoc/spmv`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/shoc/spmv)

- [spmv.go](../../mgpusim/benchmarks/shoc/spmv/spmv.go) — Package spmv include the benchmark of sparse matrix-vector matiplication.
  types: `KernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-benchmarks-shoc-stencil2d"></a>

## `benchmarks/shoc/stencil2d`

Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study.

[Open source directory](../../mgpusim/benchmarks/shoc/stencil2d)

- [stencil2d.go](../../mgpusim/benchmarks/shoc/stencil2d/stencil2d.go) — Package stencil2d implements the stencil2d benchmark from the SHOC suite.
  types: `CopyRectKernelArgs`, `StencilKernelArgs`, `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `loadProgram`, `Run`, `initMem`; 3 additional declarations in source.

<a id="pkg-bitops"></a>

## `bitops`

Bit manipulation and numeric conversion support for instruction semantics.

[Open source directory](../../mgpusim/bitops)

- [conversion.go](../../mgpusim/bitops/conversion.go) — Package constants/variables, registrations, or embedded assets; inspect linked source.
- [doc.go](../../mgpusim/bitops/doc.go) — Package bitops defines commonly used bit operations
- [ops.go](../../mgpusim/bitops/ops.go) — Source comment: ExtractBitsFromU64 will get the bits from loInclude to hiInclude.
  entry points: `ExtractBitsFromU64`, `ExtractBitsFromU32`, `SignExt`.

Tests and fixtures: [bitops_suite_test.go](../../mgpusim/bitops/bitops_suite_test.go); [conversion_test.go](../../mgpusim/bitops/conversion_test.go); [ops_test.go](../../mgpusim/bitops/ops_test.go).

<a id="pkg-driver"></a>

## `driver`

Simulated host/device runtime: contexts, command queues, API submission, copies, launches, device registration, and migration orchestration. Modify host policy and command flow here.

[Open source directory](../../mgpusim/driver)

- [api.go](../../mgpusim/driver/api.go) — Public simulated runtime API for contexts, selection, allocations, copies, command queues, and device queries/registration.
  entry points: `Init`, `InitWithExistingPID`, `GetNumGPUs`, `SelectGPU`, `CreateUnifiedGPU`, `mustNotBeAnEmptyList`; 15 additional declarations in source.
- [builder.go](../../mgpusim/driver/builder.go) — Source comment: A Builder can build a driver.
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `createCPU`; 6 additional declarations in source.
- [command.go](../../mgpusim/driver/command.go) — Source comment: A Command is a task to execute later
  types: `Command`, `MemCopyH2DCommand`, `MemCopyD2HCommand`, `LaunchKernelCommand`, `FlushCommand`; entry points: `GetID`, `GetReqs`, `AddReq`, `RemoveReq`, `GetID`, `GetReqs`; 21 additional declarations in source.
- [commandhookinfo.go](../../mgpusim/driver/commandhookinfo.go) — Source comment: CommandHookInfo carries the information provided to hooks that are triggered by Comands.
  types: `CommandHookInfo`.
- [commandqueue.go](../../mgpusim/driver/commandqueue.go) — Source comment: A CommandQueue maintains a queue of command where the commands from the queue will executes in order.
  types: `CommandQueue`, `CommandQueueStatusListener`; entry points: `Subscribe`, `Unsubscribe`, `NotifyAllSubscribers`, `Enqueue`, `Dequeue`, `Peek`; 5 additional declarations in source.
- [context.go](../../mgpusim/driver/context.go) — Source comment: Context is an opaque struct that carries the information used by the driver.
  types: `buffer`, `Context`; entry points: `markAllBuffersDirty`, `markAllBuffersClean`, `removeFreedBuffers`.
- [distributor.go](../../mgpusim/driver/distributor.go) — Remaps page-aligned virtual allocations into contiguous physical page chunks across selected GPUs; remainder behavior matters.
  types: `distributor`, `distributorImpl`; entry points: `newDistributorImpl`, `Distribute`.
- [doc.go](../../mgpusim/driver/doc.go) — Package driver implements a GPU driver that interfaces the benchmarks with the simulator.
- [driver.go](../../mgpusim/driver/driver.go) — Processes queues/responses, tracks launch completion, splits unified launches, and orchestrates migration/drain/shootdown/restart state.
  types: `Driver`, `DeviceProperties`; entry points: `Run`, `Terminate`, `logSimulationStart`, `logSimulationTerminate`, `runAsync`, `runEngine`; 36 additional declarations in source.
- [kernel.go](../../mgpusim/driver/kernel.go) — Serializes/prepares code, arguments, and dispatch packets; enqueues ordinary or unified kernel commands.
  entry points: `EnqueueLaunchKernel`, `allocateGPUMemory`, `prepareLocalMemory`, `LaunchKernel`, `createAQLPacket`, `enqueueLaunchKernelCommand`; 2 additional declarations in source.
- [memcopy_kernel_struct.go](../../mgpusim/driver/memcopy_kernel_struct.go) — Source comment: KernelMemCopyArgs is the kernel struct for MemCopyD2D
  types: `KernelMemCopyArgs`.
- [memory.go](../../mgpusim/driver/memory.go) — Source comment: Ptr is the type that represent a pointer pointing into the GPU memory
  types: `Ptr`, `LocalPtr`.
- [memorycopy.go](../../mgpusim/driver/memorycopy.go) — Source comment: defaultMemoryCopyMiddleware handles memory copy commands and related communication.
  types: `defaultMemoryCopyMiddleware`; entry points: `ProcessCommand`, `processMemCopyH2DCommand`, `processMemCopyD2HCommand`, `needFlushing`, `memRangeOverlap`, `sendFlushRequest`; 5 additional declarations in source.
- [memorycopyglobalstorage.go](../../mgpusim/driver/memorycopyglobalstorage.go) — Magic-copy middleware bypassing modeled memory-copy traffic through direct shared backing storage operations.
  types: `globalStorageMemoryCopyMiddleware`; entry points: `ProcessCommand`, `processMemCopyH2DCommand`, `processMemCopyD2HCommand`, `Tick`.
- [middleware.go](../../mgpusim/driver/middleware.go) — Source comment: A Middleware is a pluggable element of the driver that can take care of the handling of certain types of commands and parts of the driver-GPU communication.
  types: `Middleware`.
- [reqhookinfo.go](../../mgpusim/driver/reqhookinfo.go) — Source comment: ReqHookInfo is the information that the driver send to the request hooks
  types: `ReqHookInfo`.

Tests and fixtures: [api_test.go](../../mgpusim/driver/api_test.go); [distributor_test.go](../../mgpusim/driver/distributor_test.go); [driver_suite_test.go](../../mgpusim/driver/driver_suite_test.go); [driver_test.go](../../mgpusim/driver/driver_test.go); [memcopyd2d_test.go](../../mgpusim/driver/memcopyd2d_test.go); [memorycopy_test.go](../../mgpusim/driver/memorycopy_test.go); [mock_internal_test.go](../../mgpusim/driver/mock_internal_test.go); [mock_sim_test.go](../../mgpusim/driver/mock_sim_test.go); [mock_vm_test.go](../../mgpusim/driver/mock_vm_test.go).

<a id="pkg-driver-internal"></a>

## `driver/internal`

Physical/virtual memory allocation, device state, buddy allocator, and remapping. Modify page placement/allocation here, with page-table and data-movement consistency.

[Open source directory](../../mgpusim/driver/internal)

- [buddystructures.go](../../mgpusim/driver/internal/buddystructures.go) — Defines blockTracker, bitField, removePage, newBitField.
  types: `blockTracker`, `bitField`; entry points: `removePage`, `newBitField`, `updateBit`, `checkBit`.
- [device.go](../../mgpusim/driver/internal/device.go) — Source comment: DeviceType marks the type of a device.
  types: `DeviceType`, `AllocatorType`, `DeviceProperties`, `Device`; entry points: `SetTotalMemSize`, `allocatePage`, `allocateMultiplePages`, `mustHaveSpaceLeft`, `allocateUnifiedGPUPage`, `allocateMultipleUnifiedGPUPages`.
- [devicebuddymemstate.go](../../mgpusim/driver/internal/devicebuddymemstate.go) — Source comment: A deviceBuddyMemoryState implements DeviceMemoryState as a buddy allocator
  types: `deviceBuddyMemoryState`; entry points: `newDeviceBuddyMemoryState`, `setInitialAddress`, `getInitialAddress`, `setStorageSize`, `getStorageSize`, `addSinglePAddr`; 14 additional declarations in source.
- [devicememstateinterface.go](../../mgpusim/driver/internal/devicememstateinterface.go) — Source comment: A DeviceMemoryState handles the internal memory allocation algorithms
  types: `DeviceMemoryState`, `deviceMemoryStateImpl`; entry points: `NewDeviceMemoryState`, `newDeviceRegularMemoryState`, `setInitialAddress`, `getInitialAddress`, `setStorageSize`, `getStorageSize`; 4 additional declarations in source.
- [memoryallocator.go](../../mgpusim/driver/internal/memoryallocator.go) — Package internal provides support for the driver implementation.
  types: `MemoryAllocator`, `processMemoryState`, `memoryAllocatorImpl`; entry points: `NewMemoryAllocator`, `RegisterDevice`, `GetDeviceIDByPAddr`, `deviceIDByPAddr`, `isPAddrOnDevice`, `Allocate`; 9 additional declarations in source.

Tests and fixtures: [buddystructures_test.go](../../mgpusim/driver/internal/buddystructures_test.go); [devicebuddymemstate_test.go](../../mgpusim/driver/internal/devicebuddymemstate_test.go); [devicememstateinterface_test.go](../../mgpusim/driver/internal/devicememstateinterface_test.go); [internal_suite_test.go](../../mgpusim/driver/internal/internal_suite_test.go); [memoryallocator_test.go](../../mgpusim/driver/internal/memoryallocator_test.go); [mock_vm_test.go](../../mgpusim/driver/internal/mock_vm_test.go).

<a id="pkg-emu"></a>

## `emu`

Functional AMD instruction execution and simpler CU execution. Timing units reuse its ALU semantics; pure emulation is not a detailed performance baseline.

[Open source directory](../../mgpusim/emu)

- [alu.go](../../mgpusim/emu/alu.go) — Source comment: ALU does its jobs
  types: `ALU`, `ALUImpl`; entry points: `NewALU`, `SetLDS`, `LDS`, `Run`, `runSMEM`, `runSLOADDWORD`; 15 additional declarations in source.
- [alu_flat.go](../../mgpusim/emu/alu_flat.go) — Defines runFlat, runFlatLoadUByte, runFlatLoadUShort, runFlatLoadDWord.
  entry points: `runFlat`, `runFlatLoadUByte`, `runFlatLoadUShort`, `runFlatLoadDWord`, `runFlatLoadDWordX2`, `runFlatLoadDWordX4`; 5 additional declarations in source.
- [aluds.go](../../mgpusim/emu/aluds.go) — Defines runDS, runDSWRITEB32, runDSWRITE2B32, runDSREADB32.
  entry points: `runDS`, `runDSWRITEB32`, `runDSWRITE2B32`, `runDSREADB32`, `runDSREAD2B32`, `runDSWRITE2B64`; 2 additional declarations in source.
- [alusop1.go](../../mgpusim/emu/alusop1.go) — Defines runSOP1, runSMOVB32, runSMOVB64, runSNOTU32.
  entry points: `runSOP1`, `runSMOVB32`, `runSMOVB64`, `runSNOTU32`, `runSBREVB32`, `runSGETPCB64`; 8 additional declarations in source.
- [alusop2.go](../../mgpusim/emu/alusop2.go) — Defines runSOP2, runSADDU32, runSSUBU32, runSADDI32.
  entry points: `runSOP2`, `runSADDU32`, `runSSUBU32`, `runSADDI32`, `runSSUBI32`, `runSADDCU32`; 20 additional declarations in source.
- [alusopc.go](../../mgpusim/emu/alusopc.go) — Defines runSOPC, runSCMPGTI32, runSCMPLTI32, runSCMPLEI32.
  entry points: `runSOPC`, `runSCMPGTI32`, `runSCMPLTI32`, `runSCMPLEI32`, `runSCMPGEI32`, `runSCMPEQU32`; 3 additional declarations in source.
- [alusopk.go](../../mgpusim/emu/alusopk.go) — Defines runSOPK, runSMOVKI32, runSCMPKLGI32, runSMULKI32.
  entry points: `runSOPK`, `runSMOVKI32`, `runSCMPKLGI32`, `runSMULKI32`.
- [aluvop1.go](../../mgpusim/emu/aluvop1.go) — Defines runVOP1, runVMOVB32, runVREADFIRSTLANEB32, runVCVTF64I32.
  entry points: `runVOP1`, `runVMOVB32`, `runVREADFIRSTLANEB32`, `runVCVTF64I32`, `runVCVTF32I32`, `runVCVTF32U32`; 17 additional declarations in source.
- [aluvop2.go](../../mgpusim/emu/aluvop2.go) — Defines runVOP2, runVCNDMASKB32, runVADDF32, runVSUBF32.
  entry points: `runVOP2`, `runVCNDMASKB32`, `runVADDF32`, `runVSUBF32`, `runVSUBREVF32`, `runVMULF32`; 24 additional declarations in source.
- [aluvop3a.go](../../mgpusim/emu/aluvop3a.go) — Defines runVOP3A, runVBFEU32, runVLSHRREVB64, vop3aPreprocess.
  entry points: `runVOP3A`, `runVBFEU32`, `runVLSHRREVB64`, `vop3aPreprocess`, `vop3aPreProcessAbs`, `vop3aPreProcessNeg`; 45 additional declarations in source.
- [aluvop3b.go](../../mgpusim/emu/aluvop3b.go) — Defines runVOP3B, runVADDU32VOP3b, runVSUBU32VOP3b, runVSUBREVU32VOP3b.
  entry points: `runVOP3B`, `runVADDU32VOP3b`, `runVSUBU32VOP3b`, `runVSUBREVU32VOP3b`, `runVADDCU32VOP3b`, `runVSUBBU32VOP3b`; 2 additional declarations in source.
- [aluvopc.go](../../mgpusim/emu/aluvopc.go) — Defines runVOPC, runVCmpLtF32, runVCmpEqF32, runVCmpLeF32.
  entry points: `runVOPC`, `runVCmpLtF32`, `runVCmpEqF32`, `runVCmpLeF32`, `runVCmpLgF32`, `runVCmpGtF32`; 26 additional declarations in source.
- [computeunit.go](../../mgpusim/emu/computeunit.go) — Source comment: A ComputeUnit in the emu package is a component that omit the pipeline design but can still run the GCN3 instructions. ToDispatcher <=> The port that connect the CU with the dispatcher
  types: `emulationEvent`, `ComputeUnit`; entry points: `ControlPort`, `DispatchingPort`, `WfPoolSizes`, `VRegCounts`, `SRegCount`, `LDSBytes`; 16 additional declarations in source.
- [decoder.go](../../mgpusim/emu/decoder.go) — Source comment: Decoder defines the interface that can convert instruction bytes to instructions
  types: `Decoder`.
- [doc.go](../../mgpusim/emu/doc.go) — Package emu emulates GCN3 instructions. It also implement a emulation-only Compute Unit.
- [inst.go](../../mgpusim/emu/inst.go) — Source comment: InstEmuState is the interface used by the emulator to track the instruction execution status.
  types: `InstEmuState`.
- [isadebugger.go](../../mgpusim/emu/isadebugger.go) — Source comment: ISADebugger is a hook that hooks to a emulator computeunit for each intruction
  types: `ISADebugger`; entry points: `NewISADebugger`, `Func`, `logWholeWf`.
- [scratchpad.go](../../mgpusim/emu/scratchpad.go) — Source comment: Scratchpad is a piece of pure memory that is use for the alu to store input and output data
  types: `Scratchpad`, `SOP1Layout`, `SOP2Layout`, `SOPCLayout`, `SMEMLayout`; entry points: `AsSOP1`, `AsSOP2`, `AsSOPP`, `AsSOPK`, `AsSOPC`, `AsVOP1`; 16 additional declarations in source.
- [scratchpadpreparer.go](../../mgpusim/emu/scratchpadpreparer.go) — Source comment: ScratchpadPreparer is the unit that sets the instruction scratchpad before the instruction can be emulated.
  types: `ScratchpadPreparer`, `ScratchpadPreparerImpl`; entry points: `NewScratchpadPreparerImpl`, `Prepare`, `prepareSOP1`, `prepareSOP2`, `prepareVOP1`, `prepareVOP2`; 27 additional declarations in source.
- [storageaccessor.go](../../mgpusim/emu/storageaccessor.go) — Source comment: NewStorageAccessor creates a storageAccessor, injecting dependencies of the storage and mmu.
  types: `storageAccessor`; entry points: `Read`, `Write`, `newStorageAccessor`.
- [util.go](../../mgpusim/emu/util.go) — Defines asInt16, asInt32, asInt64, asFloat32.
  entry points: `asInt16`, `asInt32`, `asInt64`, `asFloat32`, `asFloat64`, `int16ToBits`; 4 additional declarations in source.
- [wavefront.go](../../mgpusim/emu/wavefront.go) — Source comment: A Wavefront in the emu package is a wrapper for the kernels.Wavefront
  types: `Wavefront`; entry points: `NewWavefront`, `Inst`, `Scratchpad`, `PID`, `SRegValue`, `VRegValue`; 2 additional declarations in source.
- [wgcompleteevent.go](../../mgpusim/emu/wgcompleteevent.go) — Source comment: WGCompleteEvent is an event that marks the completion of a work-group
  types: `WGCompleteEvent`; entry points: `NewWGCompleteEvent`.

Tests and fixtures: [alu_flat_test.go](../../mgpusim/emu/alu_flat_test.go); [alu_test.go](../../mgpusim/emu/alu_test.go); [aluds_test.go](../../mgpusim/emu/aluds_test.go); [alusop1_test.go](../../mgpusim/emu/alusop1_test.go); [alusop2_test.go](../../mgpusim/emu/alusop2_test.go); [alusopc_test.go](../../mgpusim/emu/alusopc_test.go); [alusopk_test.go](../../mgpusim/emu/alusopk_test.go); [aluvop1_test.go](../../mgpusim/emu/aluvop1_test.go); [aluvop2_test.go](../../mgpusim/emu/aluvop2_test.go); [aluvop3a_test.go](../../mgpusim/emu/aluvop3a_test.go); [aluvop3b_test.go](../../mgpusim/emu/aluvop3b_test.go); [aluvopc_test.go](../../mgpusim/emu/aluvopc_test.go); [emu_test.go](../../mgpusim/emu/emu_test.go); [mock_vm_test.go](../../mgpusim/emu/mock_vm_test.go); [scratchpadpreparer_test.go](../../mgpusim/emu/scratchpadpreparer_test.go).

<a id="pkg-insts"></a>

## `insts`

AMD GCN instruction formats, operand/register descriptions, decode tables, disassembler, and HSA code-object metadata. Inspect for unsupported opcode/ABI changes.

[Open source directory](../../mgpusim/insts)

- [decodetable.go](../../mgpusim/insts/decodetable.go) — Defines initializeDecodeTable.
  entry points: `initializeDecodeTable`.
- [disassembler.go](../../mgpusim/insts/disassembler.go) — Source comment: Opcode is the opcode of a GCN3 Instruction
  types: `Opcode`, `decodeTable`, `Disassembler`; entry points: `extractBits`, `extractBit`, `retrieveOpcode`, `newDecodeTable`, `addInstType`, `NewDisassembler`; 26 additional declarations in source.
- [doc.go](../../mgpusim/insts/doc.go) — Package insts provides the definition for GCN3 instructions.
- [format.go](../../mgpusim/insts/format.go) — Source comment: FormatType is a enumeration of all the instruction formats defined by GCN3
  types: `FormatType`, `Format`; entry points: `init`, `initFormatTable`.
- [hsaco.go](../../mgpusim/insts/hsaco.go) — Source comment: An HsaCo is the kernel code to be executed on an AMD GPU
  types: `HsaCo`, `HsaCoHeader`; entry points: `NewHsaCo`, `NewHsaCoFromData`, `InstructionData`, `WorkItemVgprCount`, `WavefrontSgprCount`, `Priority`; 20 additional declarations in source.
- [inst.go](../../mgpusim/insts/inst.go) — Source comment: ExeUnit defines which execution unit should execute the instruction
  types: `ExeUnit`, `InstType`, `Inst`; entry points: `NewInst`, `sop2String`, `vop1String`, `flatString`, `smemString`, `soppString`; 12 additional declarations in source.
- [littleendian.go](../../mgpusim/insts/littleendian.go) — Source comment: Uint8ToBytes returns the bytes representation of a uint32 value
  entry points: `Uint8ToBytes`, `BytesToUint8`, `Uint32ToBytes`, `BytesToUint32`, `Uint64ToBytes`, `BytesToUint64`.
- [operand.go](../../mgpusim/insts/operand.go) — Source comment: OperandType represents the type of an operand. It can be Reg, Float, Int ...
  types: `OperandType`, `Operand`; entry points: `NewRegOperand`, `NewSRegOperand`, `NewVRegOperand`, `NewIntOperand`, `NewFloatOperand`, `String`; 2 additional declarations in source.
- [reg.go](../../mgpusim/insts/reg.go) — Source comment: Reg is the representation of a register
  types: `Reg`, `RegType`; entry points: `VReg`, `SReg`, `IsVReg`, `IsSReg`, `RegIndex`.
- [sdwa.go](../../mgpusim/insts/sdwa.go) — Source comment: SDWASelect defines the sub-dword selection type
  types: `SDWASelect`, `SDWAUnused`; entry points: `sdwaSelectString`, `sdwaUnusedString`.

Tests and fixtures: [disassembler_test.go](../../mgpusim/insts/disassembler_test.go); [reg_test.go](../../mgpusim/insts/reg_test.go).

<a id="pkg-insts-gcn3disassembler"></a>

## `insts/gcn3disassembler`

Standalone disassembler command; useful for inspecting the actual binary submitted to the simulator.

[Open source directory](../../mgpusim/insts/gcn3disassembler)

- [disassembler.go](../../mgpusim/insts/gcn3disassembler/disassembler.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-kernels"></a>

## `kernels`

Code-object loading, HSA dispatch packet, grid/work-group/wavefront geometry, and grid construction.

[Open source directory](../../mgpusim/kernels)

- [doc.go](../../mgpusim/kernels/doc.go) — Package kernels provides basic data definitions related to GPU kernels.
- [grid.go](../../mgpusim/kernels/grid.go) — Source comment: A Grid is a running instance of a kernel.
  types: `Grid`, `WorkGroup`, `Wavefront`, `WorkItem`; entry points: `NewGrid`, `NewWorkGroup`, `NewWavefront`, `FlattenedID`.
- [gridbuilder.go](../../mgpusim/kernels/gridbuilder.go) — Source comment: WGFilterFunc is a filter
  types: `WGFilterFunc`, `KernelLaunchInfo`, `GridBuilder`, `gridBuilderImpl`; entry points: `NewGridBuilder`, `SetKernel`, `Skip`, `countWG`, `NumWG`, `NextWG`; 3 additional declarations in source.
- [hsakerneldispatchpacket.go](../../mgpusim/kernels/hsakerneldispatchpacket.go) — Source comment: An HsaKernelDispatchPacket is an AQL packet for launching a kernel on a GPU.
  types: `HsaKernelDispatchPacket`.
- [loadprogram.go](../../mgpusim/kernels/loadprogram.go) — Source comment: LoadProgram loads program
  entry points: `LoadProgram`, `LoadProgramFromMemory`.

Tests and fixtures: [gridbuilder_test.go](../../mgpusim/kernels/gridbuilder_test.go); [kernels_test.go](../../mgpusim/kernels/kernels_test.go).

<a id="pkg-protocol"></a>

## `protocol`

Driver/CP and CP/CU command/control message contracts, including launch, work-group mapping, flush, shootdown, migration, and restart.

[Open source directory](../../mgpusim/protocol)

- [cuprotocol.go](../../mgpusim/protocol/cuprotocol.go) — Source comment: A CUPipelineRestartReq is a message from CP to ask the CU pipeline to resume after a flush/drain
  types: `CUPipelineRestartReq`, `CUPipelineRestartReqBuilder`, `CUPipelineRestartRsp`, `CUPipelineRestartRspBuilder`, `CUPipelineFlushReq`; entry points: `Meta`, `Build`, `Meta`, `Build`, `Meta`, `Build`; 36 additional declarations in source.
- [doc.go](../../mgpusim/protocol/doc.go) — Package protocol defines the common messages used in MGPUSim
- [driverprotocol.go](../../mgpusim/protocol/driverprotocol.go) — Source comment: FlushReq requests the GPU to flush all the cache to the main memory
  types: `FlushReq`, `LaunchKernelReq`, `LaunchKernelRsp`, `MemCopyH2DReq`, `MemCopyD2HReq`; entry points: `Meta`, `NewFlushReq`, `Meta`, `NewLaunchKernelReq`, `Meta`, `NewLaunchKernelRsp`; 34 additional declarations in source.

<a id="pkg-samples-aes"></a>

## `samples/aes`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/aes)

- [aes.go](../../mgpusim/samples/aes/aes.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-atax"></a>

## `samples/atax`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/atax)

- [main.go](../../mgpusim/samples/atax/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-bfs"></a>

## `samples/bfs`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/bfs)

- [main.go](../../mgpusim/samples/bfs/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `isFlagPassed`.

<a id="pkg-samples-bicg"></a>

## `samples/bicg`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/bicg)

- [main.go](../../mgpusim/samples/bicg/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-bitonicsort"></a>

## `samples/bitonicsort`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/bitonicsort)

- [bitonicsort.go](../../mgpusim/samples/bitonicsort/bitonicsort.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-compfetch"></a>

## `samples/compfetch`

Standalone codec correctness and timing sample with deterministic patterns, chunk/GPU selection, and optional encoded-byte dumps. Builds functional or R9 Nano timing platforms explicitly.

[Open source directory](../../mgpusim/samples/compfetch)

- [main.go](../../mgpusim/samples/compfetch/main.go) — CompFetch kernel-only correctness and latency harness.
  entry points: `main`.

<a id="pkg-samples-concurrentkernel"></a>

## `samples/concurrentkernel`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/concurrentkernel)

- [main.go](../../mgpusim/samples/concurrentkernel/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-concurrentworkload"></a>

## `samples/concurrentworkload`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/concurrentworkload)

- [main.go](../../mgpusim/samples/concurrentworkload/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-conv2d"></a>

## `samples/conv2d`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/conv2d)

- [main.go](../../mgpusim/samples/conv2d/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-fastwalshtransform"></a>

## `samples/fastwalshtransform`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/fastwalshtransform)

- [main.go](../../mgpusim/samples/fastwalshtransform/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-fft"></a>

## `samples/fft`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/fft)

- [main.go](../../mgpusim/samples/fft/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-fir"></a>

## `samples/fir`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/fir)

- [fir.go](../../mgpusim/samples/fir/fir.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

Tests and fixtures: [fir_test.go](../../mgpusim/samples/fir/fir_test.go).

<a id="pkg-samples-floydwarshall"></a>

## `samples/floydwarshall`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/floydwarshall)

- [main.go](../../mgpusim/samples/floydwarshall/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-im2col"></a>

## `samples/im2col`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/im2col)

- [main.go](../../mgpusim/samples/im2col/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-kmeans"></a>

## `samples/kmeans`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/kmeans)

- [kmeans.go](../../mgpusim/samples/kmeans/kmeans.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-lenet"></a>

## `samples/lenet`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/lenet)

- [main.go](../../mgpusim/samples/lenet/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-matrixmultiplication"></a>

## `samples/matrixmultiplication`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/matrixmultiplication)

- [main.go](../../mgpusim/samples/matrixmultiplication/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-matrixtranspose"></a>

## `samples/matrixtranspose`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/matrixtranspose)

- [matrixtranspose.go](../../mgpusim/samples/matrixtranspose/matrixtranspose.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-memcopy"></a>

## `samples/memcopy`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/memcopy)

- [main.go](../../mgpusim/samples/memcopy/main.go) — Source comment: Benchmark defines a benchmark
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `Verify`, `main`.

<a id="pkg-samples-minerva"></a>

## `samples/minerva`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/minerva)

- [main.go](../../mgpusim/samples/minerva/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-nbody"></a>

## `samples/nbody`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/nbody)

- [main.go](../../mgpusim/samples/nbody/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-nw"></a>

## `samples/nw`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/nw)

- [main.go](../../mgpusim/samples/nw/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-pagerank"></a>

## `samples/pagerank`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/pagerank)

- [main.go](../../mgpusim/samples/pagerank/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-relu"></a>

## `samples/relu`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/relu)

- [main.go](../../mgpusim/samples/relu/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-runner"></a>

## `samples/runner`

Main machine construction and run/report orchestration. Read runner, flags, timing platform, per-GPU builder, and shader-array builder first.

[Open source directory](../../mgpusim/samples/runner)

- [dramtracer.go](../../mgpusim/samples/runner/dramtracer.go) — Source comment: dramTracer can trace DRAM activities.
  types: `dramTracer`; entry points: `newDramTracer`, `StartTask`, `StepTask`, `EndTask`.
- [emugpubuilder.go](../../mgpusim/samples/runner/emugpubuilder.go) — Source comment: EmuGPUBuilder provide services to assemble usable GPUs
  types: `EmuGPUBuilder`; entry points: `MakeEmuGPUBuilder`, `Build`, `populateExternalPorts`, `clear`, `buildComputeUnits`, `buildMemory`; 11 additional declarations in source.
- [emuplatform.go](../../mgpusim/samples/runner/emuplatform.go) — Source comment: EmuBuilder can build a platform for emulation purposes.
  types: `EmuBuilder`; entry points: `MakeEmuBuilder`, `Build`, `createGPUBuilder`, `buildGPUDriver`; 7 additional declarations in source.
- [flag.go](../../mgpusim/samples/runner/flag.go) — Declares current CLI options and applies them to Runner. Check actual spelling/defaults here.
  entry points: `ParseFlag`.
- [insttracer.go](../../mgpusim/samples/runner/insttracer.go) — Source comment: instTracer can trace the number of instruction completed.
  types: `instTracer`; entry points: `newInstTracer`, `newInstStopper`, `StartTask`, `StepTask`, `EndTask`.
- [metrics.go](../../mgpusim/samples/runner/metrics.go) — Collects named component/measurement values and writes indexed CSV rows.
  types: `metric`, `collector`; entry points: `Collect`, `CollectHeader`, `Dump`.
- [platform.go](../../mgpusim/samples/runner/platform.go) — Source comment: TraceableComponent is a component that can accept traces
  types: `TraceableComponent`, `Platform`, `GPU`.
- [r9nanobuilder.go](../../mgpusim/samples/runner/r9nanobuilder.go) — Builds/wires each R9 Nano-style timing GPU, including shader arrays, L2 slices, HBM controllers, CP/DMA/RDMA/PMC, and L2 TLB.
  types: `R9NanoGPUBuilder`; entry points: `MakeR9NanoGPUBuilder`, `Build`, `populateExternalPorts`, `createGPU`, `connectCP`, `connectL1ToL2`; 43 additional declarations in source.
- [report.go](../../mgpusim/samples/runner/report.go) — Attaches task-filtered tracers and computes output metrics; inspect filter populations and ROI before interpreting names.
  types: `instCountTracer`, `cacheLatencyTracer`, `cacheHitRateTracer`, `tlbHitRateTracer`, `dramTransactionCountTracer`; entry points: `defineMetrics`, `addKernelTimeTracer`, `addInstCountTracer`, `addCUCPIHook`, `addCacheLatencyTracer`, `addCacheHitRateTracer`; 19 additional declarations in source.
- [runner.go](../../mgpusim/samples/runner/runner.go) — Selects platform/mode/devices, runs workload goroutines through the driver, attaches metrics, and terminates/reports.
  types: `verificationPreEnablingBenchmark`, `Runner`; entry points: `Init`, `buildEmuPlatform`, `buildTimingPlatform`, `setAnalyszer`, `addMaxInstStopper`, `parseGPUFlag`; 7 additional declarations in source.
- [shaderarray.go](../../mgpusim/samples/runner/shaderarray.go) — Builds per-CU vector hierarchies and shared scalar/instruction hierarchies; establishes the different instruction-cache/translator order.
  types: `shaderArray`, `shaderArrayBuilder`; entry points: `makeShaderArrayBuilder`, `Build`, `buildComponents`, `connectComponents`, `connectVectorMem`, `connectScalarMem`; 24 additional declarations in source.
- [timingplatform.go](../../mgpusim/samples/runner/timingplatform.go) — Builds the entire timing system, shared MMU/storage, device ranges, RDMA/PMC lookup tables, and PCIe switch-pair topology.
  types: `R9NanoPlatformBuilder`; entry points: `MakeR9NanoBuilder`, `Build`, `buildGPUDriver`, `setupVisTracing`, `setupPerformanceAnalyzer`, `createGPUs`; 21 additional declarations in source.

<a id="pkg-samples-server"></a>

## `samples/server`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/server)

- [server.go](../../mgpusim/samples/server/server.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-simpleconvolution"></a>

## `samples/simpleconvolution`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/simpleconvolution)

- [simpleconvolution.go](../../mgpusim/samples/simpleconvolution/simpleconvolution.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-spmv"></a>

## `samples/spmv`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/spmv)

- [main.go](../../mgpusim/samples/spmv/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-stencil2d"></a>

## `samples/stencil2d`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/stencil2d)

- [main.go](../../mgpusim/samples/stencil2d/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-vgg16"></a>

## `samples/vgg16`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/vgg16)

- [main.go](../../mgpusim/samples/vgg16/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-samples-xor"></a>

## `samples/xor`

Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit.

[Open source directory](../../mgpusim/samples/xor)

- [main.go](../../mgpusim/samples/xor/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-server"></a>

## `server`

HTTP service facade for device, memory, and kernel operations; this is a host/control interface, not a GPU pipeline stage.

[Open source directory](../../mgpusim/server)

- [device.go](../../mgpusim/server/device.go) — Source comment: DeviceArch represents the features that the device support.
  types: `deviceCountRsp`, `DeviceArch`, `DeviceProperty`; entry points: `handleDeviceCount`, `handleDeviceProperties`, `getDeviceProperty`.
- [kernel.go](../../mgpusim/server/kernel.go) — Defines dim3, launchKernelInput, handleLaunchKernel.
  types: `dim3`, `launchKernelInput`; entry points: `handleLaunchKernel`.
- [mem.go](../../mgpusim/server/mem.go) — Defines mallocInput, mallocOutput, memcopyH2DInput, memcopyD2HInput.
  types: `mallocInput`, `mallocOutput`, `memcopyH2DInput`, `memcopyD2HInput`, `memcopyD2HOutput`; entry points: `handleMalloc`, `handleFree`, `handleMemcopyH2D`, `handleMemcopyD2H`.
- [server.go](../../mgpusim/server/server.go) — Package server defines a server that can receives commands from external applications.
  types: `server`, `Builder`; entry points: `MakeBuilder`, `Build`, `RegisterHandlers`; 1 additional declarations in source.

<a id="pkg-tests-acceptance"></a>

## `tests/acceptance`

End-to-end workload acceptance program and case selection; broader than an individual component unit test.

[Open source directory](../../mgpusim/tests/acceptance)

- [cases.go](../../mgpusim/tests/acceptance/cases.go) — Executable entry point/setup; inspect main and its called builders/workload.
- [main.go](../../mgpusim/tests/acceptance/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  types: `benchmark`, `benchmarkCase`; entry points: `compile`, `runCase`, `populateArgs`, `populateGPUArgs`, `shouldRunBenchmark`, `shouldRunBenchmarkCase`; 2 additional declarations in source.

<a id="pkg-tests-deterministic-empty-kernel"></a>

## `tests/deterministic/empty_kernel`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../mgpusim/tests/deterministic/empty_kernel)

- [main.go](../../mgpusim/tests/deterministic/empty_kernel/main.go) — Source comment: KernelArgs defines kernel arguments
  types: `KernelArgs`, `Benchmark`; entry points: `SelectGPU`, `Run`, `Verify`, `SetUnifiedMemory`, `loadProgram`, `initMem`; 3 additional declarations in source.

<a id="pkg-tests-deterministic-memcopy"></a>

## `tests/deterministic/memcopy`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../mgpusim/tests/deterministic/memcopy)

- [main.go](../../mgpusim/tests/deterministic/memcopy/main.go) — Source comment: Benchmark defines a benchmark
  types: `Benchmark`; entry points: `NewBenchmark`, `SelectGPU`, `SetUnifiedMemory`, `Run`, `Verify`, `run`; 1 additional declarations in source.

<a id="pkg-timing-cp"></a>

## `timing/cp`

GPU command processor plus DMA engine. Routes launch/copy/control operations and coordinates CU/cache/TLB/translator/RDMA/PMC flush and restart.

[Open source directory](../../mgpusim/timing/cp)

- [builder.go](../../mgpusim/timing/cp/builder.go) — Source comment: Builder can build Command Processors
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `createPorts`, `buildDispatchers`; 5 additional declarations in source.
- [commandprocessor.go](../../mgpusim/timing/cp/commandprocessor.go) — Routes launches/copies and coordinates local GPU control state for flush, shootdown, migration, and restart.
  types: `CommandProcessor`, `CUInterfaceForCP`; entry points: `RegisterCU`, `Tick`, `sendMsgsOut`, `sendMsgsOutFromPort`, `tickDispatchers`, `processReqFromDriver`; 38 additional declarations in source.
- [dma.go](../../mgpusim/timing/cp/dma.go) — Source comment: A DMAEngine is responsible for accessing data that does not belongs to the GPU that the DMAEngine works in.
  types: `DMAEngine`; entry points: `SetLocalDataSource`, `Tick`, `send`, `parseFromMem`, `processDataReadyRsp`, `processDoneRsp`; 5 additional declarations in source.
- [doc.go](../../mgpusim/timing/cp/doc.go) — Package cp defines the Command Processor component of a GCN3 GPU

Tests and fixtures: [commandprocessor_test.go](../../mgpusim/timing/cp/commandprocessor_test.go); [cp_suite_test.go](../../mgpusim/timing/cp/cp_suite_test.go); [dma_test.go](../../mgpusim/timing/cp/dma_test.go); [mock_dispatching_test.go](../../mgpusim/timing/cp/mock_dispatching_test.go); [mock_kernels_test.go](../../mgpusim/timing/cp/mock_kernels_test.go); [mock_sim_test.go](../../mgpusim/timing/cp/mock_sim_test.go).

<a id="pkg-timing-cp-internal-dispatching"></a>

## `timing/cp/internal/dispatching`

Work-group dispatch algorithms and lifecycle. Default builder selects partition; alternatives include round-robin and greedy. This schedules work within a GPU.

[Open source directory](../../mgpusim/timing/cp/internal/dispatching)

- [alg.go](../../mgpusim/timing/cp/internal/dispatching/alg.go) — Source comment: algorithm defines the CTA scheduling scheme.
  types: `dispatchLocation`, `algorithm`.
- [builder.go](../../mgpusim/timing/cp/internal/dispatching/builder.go) — Source comment: A Builder can build dispatchers
  types: `Builder`; entry points: `MakeBuilder`, `Build`; 6 additional declarations in source.
- [dispatcher.go](../../mgpusim/timing/cp/internal/dispatching/dispatcher.go) — Source comment: A Dispatcher is a sub-component of a command processor that can dispatch work-groups to compute units.
  types: `Dispatcher`, `DispatcherImpl`; entry points: `Name`, `RegisterCU`, `IsDispatching`, `StartDispatching`, `initializeProgressBar`, `mustNotBeDispatchingAnotherKernel`; 5 additional declarations in source.
- [doc.go](../../mgpusim/timing/cp/internal/dispatching/doc.go) — Package dispatching defines how work-groups and wavefronts are dispatched to compute units.
- [greedy.go](../../mgpusim/timing/cp/internal/dispatching/greedy.go) — Source comment: greedyAlgorithm fills a CU before moving to another GPU.
  types: `greedyAlgorithm`; entry points: `RegisterCU`, `StartNewKernel`, `NumWG`, `HasNext`, `Next`, `FreeResources`.
- [mock_alg.go](../../mgpusim/timing/cp/internal/dispatching/mock_alg.go) — Generated source. Modify the originating generator/artifact rather than treating this as a hand-authored model.
- [partition.go](../../mgpusim/timing/cp/internal/dispatching/partition.go) — Source comment: partitionAlgorithm can dispatch workgroups to CUs in a round robin fasion.
  types: `partition`, `partitionAlgorithm`; entry points: `RegisterCU`, `StartNewKernel`, `NumWG`, `HasNext`, `Next`, `nextWG`; 3 additional declarations in source.
- [roundrobin.go](../../mgpusim/timing/cp/internal/dispatching/roundrobin.go) — Source comment: roundRobinAlgorithm can dispatch workgroups to CUs in a round robin fasion.
  types: `roundRobinAlgorithm`; entry points: `RegisterCU`, `StartNewKernel`, `NumWG`, `HasNext`, `Next`, `FreeResources`.

Tests and fixtures: [dispatcher_test.go](../../mgpusim/timing/cp/internal/dispatching/dispatcher_test.go); [dispatching_suite_test.go](../../mgpusim/timing/cp/internal/dispatching/dispatching_suite_test.go); [greedy_test.go](../../mgpusim/timing/cp/internal/dispatching/greedy_test.go); [mock_kernels_test.go](../../mgpusim/timing/cp/internal/dispatching/mock_kernels_test.go); [mock_resource_test.go](../../mgpusim/timing/cp/internal/dispatching/mock_resource_test.go); [mock_sim_test.go](../../mgpusim/timing/cp/internal/dispatching/mock_sim_test.go); [mock_tracing_test.go](../../mgpusim/timing/cp/internal/dispatching/mock_tracing_test.go); [partition_test.go](../../mgpusim/timing/cp/internal/dispatching/partition_test.go); [roundrobin_test.go](../../mgpusim/timing/cp/internal/dispatching/roundrobin_test.go).

<a id="pkg-timing-cp-internal-resource"></a>

## `timing/cp/internal/resource`

CU resource availability, register/LDS/wavefront reservations, masks, and placement records. Dispatch policy must obey these limits.

[Open source directory](../../mgpusim/timing/cp/internal/resource)

- [curesouce.go](../../mgpusim/timing/cp/internal/resource/curesouce.go) — Source comment: CUResource handle CU resources
  types: `CUResource`.
- [curesourceimpl.go](../../mgpusim/timing/cp/internal/resource/curesourceimpl.go) — Source comment: CUResourceImpl implements CUResource
  types: `CUResourceImpl`; entry points: `DispatchingPort`, `ReserveResourceForWG`, `matchWfWithSIMDs`, `unitsOccupy`, `reserveResources`, `neverReserveTwice`; 4 additional declarations in source.
- [curesourcepool.go](../../mgpusim/timing/cp/internal/resource/curesourcepool.go) — Source comment: DispatchableCU handles dispatch resource
  types: `DispatchableCU`, `CUResourcePool`, `CUResourcePoolImpl`; entry points: `NewCUResourcePool`, `NumCU`, `GetCU`, `RegisterCU`, `createSRegMask`, `createVRegMasks`; 2 additional declarations in source.
- [doc.go](../../mgpusim/timing/cp/internal/resource/doc.go) — Package resource manages the Compute Unit resources
- [resourcemask.go](../../mgpusim/timing/cp/internal/resource/resourcemask.go) — Source comment: allocStatus represents the allocation status of SGPRs, VGPRs, or LDS units
  types: `allocStatus`, `resourceMask`, `unlimitedResourceMask`, `resourceMaskImpl`; entry points: `nextRegion`, `setStatus`, `convertStatus`, `statusCount`, `newResourceMask`, `nextRegion`; 3 additional declarations in source.
- [wflocation.go](../../mgpusim/timing/cp/internal/resource/wflocation.go) — Source comment: WfLocation defines where the wavefront should be placed.
  types: `WfLocation`.

Tests and fixtures: [curesource_test.go](../../mgpusim/timing/cp/internal/resource/curesource_test.go); [resource_suite_test.go](../../mgpusim/timing/cp/internal/resource/resource_suite_test.go); [resourcemask_test.go](../../mgpusim/timing/cp/internal/resource/resourcemask_test.go).

<a id="pkg-timing-cu"></a>

## `timing/cu`

Timing compute unit and called subunits: fetch/issue, decode, scalar/SIMD/branch/LDS/vector memory, coalescing, register staging, response retirement, flush, and tracing.

[Open source directory](../../mgpusim/timing/cu)

- [branchunit.go](../../mgpusim/timing/cu/branchunit.go) — Source comment: A BranchUnit performs branch operations
  types: `BranchUnit`; entry points: `NewBranchUnit`, `CanAcceptWave`, `IsIdle`, `AcceptWave`, `Run`, `runReadStage`; 3 additional declarations in source.
- [coalescer.go](../../mgpusim/timing/cu/coalescer.go) — Source comment: Coalescer can generate memory access instructions from instruction, register values.
  types: `coalescer`.
- [computeunit.go](../../mgpusim/timing/cu/computeunit.go) — CU tick order, input/output processing, inflight response matching, work completion, flush/shadow/restart behavior.
  types: `ComputeUnit`; entry points: `ControlPort`, `DispatchingPort`, `WfPoolSizes`, `VRegCounts`, `SRegCount`, `LDSBytes`; 39 additional declarations in source.
- [cpistacktracer.go](../../mgpusim/timing/cu/cpistacktracer.go) — Source comment: A CPIStackTracer is a hook to the CU that captures what instructions are issued in each cycle. The hook keep track of the state of the wavefronts. The state can be one of the following: - "idle": the wavefront…
  types: `taskType`, `CPIStackTracer`; entry points: `isInst`, `ToString`, `taskTypeFromString`, `separateScalarTask`, `NewCPIStackInstHook`, `totalCycle`; 14 additional declarations in source.
- [cubuilder.go](../../mgpusim/timing/cu/cubuilder.go) — Constructs CU subunits, register files, wavefront pools, and vector-memory pipelines; some nondefault settings require auditing hard-coded counts.
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `equipScheduler`, `equipScalarUnits`, `equipSIMDUnits`, `equipLDSUnit`; 9 additional declarations in source.
- [decodeunit.go](../../mgpusim/timing/cu/decodeunit.go) — Source comment: A DecodeUnit is any type of decode unit that takes one cycle to decode
  types: `DecodeUnit`; entry points: `NewDecodeUnit`, `AddExecutionUnit`, `CanAcceptWave`, `IsIdle`, `AcceptWave`, `Run`; 1 additional declarations in source.
- [defaultcoalescer.go](../../mgpusim/timing/cu/defaultcoalescer.go) — Converts active-lane memory accesses into cache-line read/write transactions, including per-byte dirty masks.
  types: `defaultCoalescer`; entry points: `generateMemTransactions`, `mustBeAFlatLoadOrStore`, `generateReadReqs`, `generateWriteReqs`, `generateReadTransactions`, `generateWriteTransactions`; 10 additional declarations in source.
- [doc.go](../../mgpusim/timing/cu/doc.go) — Package cu provides an implementation of detailed Compute Unit modeling.
- [fetcharbiter.go](../../mgpusim/timing/cu/fetcharbiter.go) — Source comment: A FetchArbiter can decide which wavefront in a scheduler can fetch instructions
  types: `FetchArbiter`; entry points: `Arbitrate`, `canFetchFromWF`.
- [insttracer.go](../../mgpusim/timing/cu/insttracer.go) — Source comment: InstTracer is a tracer that traces the time that VALU instructions take and VMem instructions take
  types: `InstTracer`, `SIMDCPIStack`, `AllInstCPIStack`, `InstTimeManagement`, `InstCountManagement`; entry points: `NewInstTracer`, `newSIMDCPIStack`, `newTotalCPIStack`, `newInstTimeManager`, `newInstCountManager`, `StartTask`; 6 additional declarations in source.
- [isa_debugger.go](../../mgpusim/timing/cu/isa_debugger.go) — Source comment: ISADebugger is a hook that hooks to a emulator computeunit for each intruction
  types: `ISADebugger`; entry points: `NewISADebugger`, `StartTask`, `StepTask`, `EndTask`, `logWholeWf`, `getVRegValue`; 1 additional declarations in source.
- [issuearbiter.go](../../mgpusim/timing/cu/issuearbiter.go) — Source comment: An IssueArbiter decides which wavefront can issue instruction
  types: `IssueArbiter`; entry points: `NewIssueArbiter`, `Arbitrate`, `moveToNextSIMD`, `isAllWfPoolsEmpty`.
- [ldsunit.go](../../mgpusim/timing/cu/ldsunit.go) — Source comment: A LDSUnit performs Scalar operations
  types: `LDSUnit`; entry points: `NewLDSUnit`, `CanAcceptWave`, `IsIdle`, `AcceptWave`, `Run`, `runReadStage`; 3 additional declarations in source.
- [memaccessinfo.go](../../mgpusim/timing/cu/memaccessinfo.go) — Source comment: VectorMemAccessInfo defines access info
  types: `vectorMemAccessLaneInfo`, `VectorMemAccessInfo`, `InstFetchReqInfo`, `ScalarMemAccessInfo`; entry points: `TaskID`.
- [registerfile.go](../../mgpusim/timing/cu/registerfile.go) — Source comment: A RegisterAccess is an incidence of reading or writing the register
  types: `RegisterAccess`, `RegisterFile`, `SimpleRegisterFile`; entry points: `NewSimpleRegisterFile`, `Write`, `Read`, `getRegOffset`.
- [resourcemask.go](../../mgpusim/timing/cu/resourcemask.go) — Source comment: AllocStatus represents the allocation status of SGPRs, VGPRs, or LDS units
  types: `AllocStatus`, `ResourceMask`; entry points: `NewResourceMask`, `NextRegion`, `SetStatus`, `ConvertStatus`, `StatusCount`.
- [scalarunit.go](../../mgpusim/timing/cu/scalarunit.go) — Source comment: A ScalarUnit performs Scalar operations
  types: `ScalarUnit`; entry points: `NewScalarUnit`, `CanAcceptWave`, `IsIdle`, `AcceptWave`, `Run`, `runReadStage`; 8 additional declarations in source.
- [scheduler.go](../../mgpusim/timing/cu/scheduler.go) — Instruction fetch/issue and readiness transitions coordinating CU execution subunits.
  types: `Scheduler`, `SchedulerImpl`; entry points: `NewScheduler`, `Run`, `DecodeNextInst`, `wfHasAtLeast4BytesInInstBuffer`, `DoFetch`, `DoIssue`; 18 additional declarations in source.
- [scratchpadpreparer.go](../../mgpusim/timing/cu/scratchpadpreparer.go) — Stages operands from architectural registers into ALU scratchpads and commits results; this scratchpad is distinct from LDS.
  types: `ScratchpadPreparer`, `ScratchpadPreparerImpl`; entry points: `NewScratchpadPreparerImpl`, `Prepare`, `prepareSOP1`, `prepareSOP2`, `prepareVOP1`, `prepareVOP2`; 31 additional declarations in source.
- [simdunit.go](../../mgpusim/timing/cu/simdunit.go) — Source comment: A SIMDUnit performs branch operations
  types: `SIMDUnit`; entry points: `NewSIMDUnit`, `CanAcceptWave`, `IsIdle`, `AcceptWave`, `Run`, `runExecStage`; 3 additional declarations in source.
- [subcomponent.go](../../mgpusim/timing/cu/subcomponent.go) — Source comment: A SubComponent is an element installed in the compute unit
  types: `SubComponent`.
- [vectormemoryunit.go](../../mgpusim/timing/cu/vectormemoryunit.go) — Issues vector memory instructions through coalescing/pipelines and tracks ownership needed for completion.
  types: `vectorMemInst`, `VectorMemoryUnit`; entry points: `TaskID`, `NewVectorMemoryUnit`, `CanAcceptWave`, `AcceptWave`, `IsIdle`, `Run`; 8 additional declarations in source.
- [wavefrontpool.go](../../mgpusim/timing/cu/wavefrontpool.go) — Source comment: A WavefrontPool holds the wavefronts that will be scheduled in one SIMD unit
  types: `WavefrontPool`; entry points: `NewWavefrontPool`, `AddWf`, `Availability`, `RemoveWf`.
- [wfarbiter.go](../../mgpusim/timing/cu/wfarbiter.go) — Source comment: An WfArbiter can decide which wavefront can take action, in a list of wavefront pools
  types: `WfArbiter`.
- [wfdispatcher.go](../../mgpusim/timing/cu/wfdispatcher.go) — Source comment: A WfDispatcher initialize wavefronts
  types: `WfDispatcher`, `WfDispatcherImpl`; entry points: `NewWfDispatcher`, `DispatchWf`, `setWfInfo`, `initRegisters`.
- [wfdispatchevent.go](../../mgpusim/timing/cu/wfdispatchevent.go) — Source comment: WfDispatchEvent is the event that the dispatcher dispatches a wavefront
  types: `WfDispatchEvent`; entry points: `NewWfDispatchEvent`.

Tests and fixtures: [branchunit_test.go](../../mgpusim/timing/cu/branchunit_test.go); [computeunit_test.go](../../mgpusim/timing/cu/computeunit_test.go); [cu_suite_test.go](../../mgpusim/timing/cu/cu_suite_test.go); [decodeunit_test.go](../../mgpusim/timing/cu/decodeunit_test.go); [defaultcoalescer_test.go](../../mgpusim/timing/cu/defaultcoalescer_test.go); [fetcharbiter_test.go](../../mgpusim/timing/cu/fetcharbiter_test.go); [issuearbiter_test.go](../../mgpusim/timing/cu/issuearbiter_test.go); [ldsunit_test.go](../../mgpusim/timing/cu/ldsunit_test.go); [mock_coalsecer_test.go](../../mgpusim/timing/cu/mock_coalsecer_test.go); [mock_pipelining_test.go](../../mgpusim/timing/cu/mock_pipelining_test.go); [mock_sim_test.go](../../mgpusim/timing/cu/mock_sim_test.go); [mock_subcomponent_test.go](../../mgpusim/timing/cu/mock_subcomponent_test.go); [mock_wfdispatcher_test.go](../../mgpusim/timing/cu/mock_wfdispatcher_test.go); [registerfile_test.go](../../mgpusim/timing/cu/registerfile_test.go); [resourcemask_test.go](../../mgpusim/timing/cu/resourcemask_test.go); [scalarunit_test.go](../../mgpusim/timing/cu/scalarunit_test.go); [scheduler_test.go](../../mgpusim/timing/cu/scheduler_test.go); [scratchpadpreparer_test.go](../../mgpusim/timing/cu/scratchpadpreparer_test.go); [simdunit_test.go](../../mgpusim/timing/cu/simdunit_test.go); [vectormemoryunit_test.go](../../mgpusim/timing/cu/vectormemoryunit_test.go); [wfdispatcher_test.go](../../mgpusim/timing/cu/wfdispatcher_test.go).

<a id="pkg-timing-pagemigrationcontroller"></a>

## `timing/pagemigrationcontroller`

Page data-transfer component and migration messages. Works with driver and CP control; changing page-table entries alone does not move data.

[Open source directory](../../mgpusim/timing/pagemigrationcontroller)

- [doc.go](../../mgpusim/timing/pagemigrationcontroller/doc.go) — Package pagemigrationcontroller provides an implementation of a PageMigrationController.
- [pmc.go](../../mgpusim/timing/pagemigrationcontroller/pmc.go) — Transfers page bytes via remote PMC and local-memory ports and acknowledges migration completion.
  types: `PageMigrationController`; entry points: `Tick`, `processFromOutside`, `processFromCtrlPort`, `handleMigrationReqFromCtrlPort`, `processPageMigrationReqFromCtrlPort`, `sendMigrationReqToAnotherPMC`; 15 additional declarations in source.
- [pmcprotocol.go](../../mgpusim/timing/pagemigrationcontroller/pmcprotocol.go) — Source comment: A PageMigrationReqToPMC asks the local GPU PMC to transfer a given page from another GPU PMC
  types: `PageMigrationReqToPMC`, `PageMigrationReqToPMCBuilder`, `PageMigrationRspFromPMC`, `PageMigrationRspFromPMCBuilder`, `DataPullReq`; entry points: `Meta`, `Build`, `Meta`, `Build`, `Meta`, `Build`; 24 additional declarations in source.

Tests and fixtures: [mock_sim_test.go](../../mgpusim/timing/pagemigrationcontroller/mock_sim_test.go); [pmc_test.go](../../mgpusim/timing/pagemigrationcontroller/pmc_test.go).

<a id="pkg-timing-rdma"></a>

## `timing/rdma`

Remote memory proxy with original/forwarded request mappings, local/remote ports, and drain/restart. Modify remote arbitration or preserve metadata across cloning here.

[Open source directory](../../mgpusim/timing/rdma)

- [builder.go](../../mgpusim/timing/rdma/builder.go) — Source comment: MakeBuilder creates a new builder with default configuration values.
  types: `Builder`; entry points: `MakeBuilder`, `Build`; 5 additional declarations in source.
- [comp.go](../../mgpusim/timing/rdma/comp.go) — Proxies local-to-remote and remote-to-local accesses with cloned requests/responses and correlation tables; handles drain/restart.
  types: `transaction`, `Comp`; entry points: `SetLocalModuleFinder`, `Tick`, `processFromCtrlPort`, `processRDMARestartReq`, `drainRDMA`, `fullyDrained`; 15 additional declarations in source.
- [rdmaprotocol.go](../../mgpusim/timing/rdma/rdmaprotocol.go) — Source comment: DrainReq asks the rdma to stop processing requests from L1 while allowing pending requests to L2 to complete
  types: `DrainReq`, `DrainReqBuilder`, `RestartReq`, `RestartReqBuilder`, `DrainRsp`; entry points: `Meta`, `Build`, `Meta`, `Build`, `Meta`, `Build`; 17 additional declarations in source.

Tests and fixtures: [mock_sim_test.go](../../mgpusim/timing/rdma/mock_sim_test.go); [rdma_test.go](../../mgpusim/timing/rdma/rdma_test.go).

<a id="pkg-timing-rob"></a>

## `timing/rob`

Memory request reorder buffer and response mapping between CUs and memory/translation. This is not a speculative CPU instruction ROB.

[Open source directory](../../mgpusim/timing/rob)

- [builder.go](../../mgpusim/timing/rob/builder.go) — Source comment: A Builder can build ReorderBuffers.
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `createPorts`; 4 additional declarations in source.
- [rob.go](../../mgpusim/timing/rob/rob.go) — Package rob implemented an reorder buffer for memory requests.
  types: `transaction`, `ReorderBuffer`; entry points: `Tick`, `processControlMsg`, `discardTransactions`, `restart`, `runPipeline`, `topDown`; 12 additional declarations in source.

Tests and fixtures: [mock_sim_test.go](../../mgpusim/timing/rob/mock_sim_test.go); [rob_suite_test.go](../../mgpusim/timing/rob/rob_suite_test.go); [rob_test.go](../../mgpusim/timing/rob/rob_test.go).

<a id="pkg-timing-wavefront"></a>

## `timing/wavefront`

Timing-side wavefront/work-group/instruction state, distinct from logical kernel geometry and the functional emulator's state.

[Open source directory](../../mgpusim/timing/wavefront)

- [inst.go](../../mgpusim/timing/wavefront/inst.go) — Package wavefront defines concepts related to a wavefront.
  types: `Inst`; entry points: `NewInst`.
- [wavefront.go](../../mgpusim/timing/wavefront/wavefront.go) — Source comment: WfState marks what state that wavefront it in.
  types: `WfState`, `Wavefront`; entry points: `NewWavefront`, `Inst`, `DynamicInst`, `SetDynamicInst`, `ManagedInst`, `Scratchpad`; 2 additional declarations in source.
- [workgroup.go](../../mgpusim/timing/wavefront/workgroup.go) — Source comment: A WorkGroup is a wrapper for the kernels.WorkGroup
  types: `WorkGroup`; entry points: `NewWorkGroup`.

## Support artifacts beyond Go

- `.cl`, `.asm`, `.hsaco`, and embedded/bindata artifacts under benchmarks/driver: GPU program sources, assembly, compiled code objects, and packaging. Changing a `.cl` file alone does not change an already embedded `.hsaco`; rebuild with a compatible compiler and record its hash.
- [go.mod](../../mgpusim/go.mod) and [go.sum](../../mgpusim/go.sum): selected dependencies and checksums; replacement directives/workspaces determine which source is compiled.
- [doc](../../mgpusim/doc): older tutorials, configuration and multi-GPU placement explanations; several signatures and packaging recipes are historical.
- [docs](../../mgpusim/docs): research notes, including compression/prefetch guidance updated for this local v3 baseline.
- [server/api.md](../../mgpusim/server/api.md): host HTTP service contract.
- [benchmarks/dnn/dataset](../../mgpusim/benchmarks/dnn/dataset): data readers and dataset assets/documentation; ensure inputs and seeds are reproducible.
- [.github](../../mgpusim/.github): CI workflows and contribution/issue automation; these define upstream checks rather than hardware timing.
- [.vscode](../../mgpusim/.vscode): editor launch/configuration support.
