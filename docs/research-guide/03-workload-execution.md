# 3. From a benchmark to instructions

[Guide index](README.md) · Previous: [Foundations](02-simulation-foundations.md) · Next: [GPU architecture](04-gpu-architecture.md)

## 3.1 Entry points and control flow

Follow these files in order:

1. [samples/fir/fir.go](../../mgpusim/samples/fir/fir.go): parse flags, initialize runner, create/configure FIR, add it, run.
2. [samples/runner/runner.go](../../mgpusim/samples/runner/runner.go): choose timing versus emulation, build platform, select devices, attach metrics, run benchmarks.
3. [benchmarks/heteromark/fir/fir.go](../../mgpusim/benchmarks/heteromark/fir/fir.go): create data, allocate device memory, copy data, enqueue kernels, drain queues, verify results.
4. [driver/api.go](../../mgpusim/driver/api.go), [driver/kernel.go](../../mgpusim/driver/kernel.go), and [driver/driver.go](../../mgpusim/driver/driver.go): transform host API calls into commands and simulator messages.
5. [timing/cp/commandprocessor.go](../../mgpusim/timing/cp/commandprocessor.go): route commands and dispatch work.
6. [timing/cu/computeunit.go](../../mgpusim/timing/cu/computeunit.go): execute wavefront pipelines and process memory responses.

The runner calls the driver's `Run`, launches a Go goroutine per benchmark, waits for benchmark completion, terminates the driver, and reports statistics. Those goroutines represent the host workload submission logic, not the hardware pipeline timing.

## 3.2 Workload representation

An existing benchmark contains a Go host wrapper and an AMD GPU code object, typically `kernels.hsaco`. Some retain `.cl` source or assembly. `//go:embed` packages the binary into the executable. [kernels/loadprogram.go](../../mgpusim/kernels/loadprogram.go) extracts a named kernel; [insts/hsaco.go](../../mgpusim/insts/hsaco.go) represents its code and metadata.

MGPUSim's documented execution target for this path is AMD GCN3, commonly `gfx803`. It is instruction-executing GPU simulation rather than a replay of runtime traces for the AMD samples. It does not accept an arbitrary modern CUDA executable through this API.

The separate [accelsim_tracing](../../mgpusim/accelsim_tracing) tree contains an NVIDIA trace-oriented path. It is not selected by the AMD FIR runner. Its existence does not establish feature parity, validation, or compatibility with your intended NVIDIA experiment.

## 3.3 Contexts, pointers, and queues

`Driver.Init()` creates a simulated context with a PID and device-selection state. `driver.Ptr` is a numeric device pointer (`uint64`), not a Go pointer. `driver.LocalPtr` identifies local/LDS argument allocation.

`SelectGPU(ctx, id)` selects the context's device for subsequent operations. `CreateCommandQueue(ctx)` binds submission to a device. Enqueue APIs append commands; `DrainCommandQueue` blocks the **host caller** until the queue finishes simulated work. A blocking `LaunchKernel` creates a queue, enqueues a launch, and drains it.

Do not assume changing the context's selected GPU retroactively retargets an existing queue. Inspect queue GPUID and allocation location. Shared contexts also require care when host goroutines mutate selection.

## 3.4 Preparing a kernel launch

[driver/kernel.go](../../mgpusim/driver/kernel.go) allocates storage for code, serialized arguments, and an HSA dispatch packet, and enqueues copies. The packet contains grid dimensions, work-group dimensions, code-object address, and argument address. A `LaunchKernelCommand` becomes a `LaunchKernelReq` for the target GPU's command processor.

The Go argument struct is part of the ABI. Use fixed-size scalars and `driver.Ptr`, preserve field order and required padding, and match the code object's argument layout. FIR includes three hidden global offsets. Do not invent them for a binary whose ABI differs. Use metadata/disassembly and an existing compatible benchmark to verify offsets.

Kernel code and argument copies also generate activity. A study that claims to exclude launch/copy overhead must define its measurement interval rather than assuming kernel preparation is free.

## 3.5 Grid, work-group, wavefront, lane

[kernels/grid.go](../../mgpusim/kernels/grid.go) and [gridbuilder.go](../../mgpusim/kernels/gridbuilder.go) define logical launch geometry:

- A **grid** is one kernel invocation over work-items.
- A **work-group** is the placement/synchronization unit assigned to a CU.
- A **wavefront** groups up to 64 work-items for GCN execution.
- A **lane/work-item** has an individual index and vector-register values.

Work-group residency consumes VGPRs, SGPRs, LDS, and wavefront slots. A policy that changes placement must reserve all required resources, not merely choose a CU with a small queue.

The CP uses [internal/dispatching](../../mgpusim/timing/cp/internal/dispatching) to select work and [internal/resource](../../mgpusim/timing/cp/internal/resource) to reserve/free CU resources. Its builder defaults to the `partition` algorithm; it also accepts `round-robin` and `greedy`. The dispatcher sends `MapWGReq` and waits for work-group completion messages.

## 3.6 CU execution

[timing/cu/cubuilder.go](../../mgpusim/timing/cu/cubuilder.go) assembles the CU. [scheduler.go](../../mgpusim/timing/cu/scheduler.go), [fetcharbiter.go](../../mgpusim/timing/cu/fetcharbiter.go), and [issuearbiter.go](../../mgpusim/timing/cu/issuearbiter.go) choose instruction fetches and ready wavefront issue. Decoders direct instructions toward scalar, vector, branch, LDS, or vector-memory units.

Timing subunits reuse the functional [emu ALU](../../mgpusim/emu/alu.go). [scratchpadpreparer.go](../../mgpusim/timing/cu/scratchpadpreparer.go) reads operands into an instruction scratchpad and commits results to architectural registers. That scratchpad is an operand-staging abstraction; it is not synonymous with GPU LDS/shared memory.

The execution mask determines active lanes. Branches, barriers, and wait counters affect readiness. A wavefront cannot retire a dependent operation just because its ALU operation is functionally computed; timing and outstanding accesses still matter.

A useful division for changes:

- Change instruction semantics in `insts/` and `emu/` (plus operand preparation/commit if needed).
- Change issue, hazard, or scheduling behavior in `timing/cu/`.
- Change work-group placement in CP dispatching/resource logic.
- Change inter-GPU work partitioning in host/driver launch logic.

## 3.7 A vector memory instruction becomes transactions

[defaultcoalescer.go](../../mgpusim/timing/cu/defaultcoalescer.go) groups active lane accesses into cache-line transactions. A 64-lane instruction is not necessarily 64 memory requests: addresses can collapse into a few lines or spread widely.

[vectormemoryunit.go](../../mgpusim/timing/cu/vectormemoryunit.go) computes accesses, moves them through instruction/transaction pipelines, sets routing metadata, and sends through `ToVectorMem`. Masked stores carry line data plus a per-byte dirty mask. [memaccessinfo.go](../../mgpusim/timing/cu/memaccessinfo.go) retains information needed to place returned bytes in lane registers and track completion.

[computeunit.go](../../mgpusim/timing/cu/computeunit.go) matches responses to inflight accesses. Only after all required transactions complete can the instruction's outstanding state be retired correctly. A speculative prefetch must not masquerade as a normal instruction-owned inflight access.

## 3.8 Completion returns up the hierarchy

```text
Memory responses -> CU inflight bookkeeping -> wavefront completion
  -> work-group completion -> dispatcher frees resources
  -> CP launch response -> driver launch command completes
  -> command queue drains -> benchmark reads/checks output
```

Correct correlation IDs and exactly-once completion are as important as correct returned bytes. A dropped response can hang a run; a duplicate can release resources too early; a stale response after a flush can corrupt resumed work.

## 3.9 Functional versus timing execution

[emu/computeunit.go](../../mgpusim/emu/computeunit.go) executes functionality with a much simpler model. [samples/runner/emuplatform.go](../../mgpusim/samples/runner/emuplatform.go) and [emugpubuilder.go](../../mgpusim/samples/runner/emugpubuilder.go) assemble that platform.

Use emulation to establish binary/argument/output correctness quickly. Use `-timing` to evaluate architectural performance and contention. Passing functional verification does not validate new queue timing or bandwidth assumptions; passing timing verification does not establish agreement with measured physical hardware.
