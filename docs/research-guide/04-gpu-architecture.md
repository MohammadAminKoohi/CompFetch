# 4. The timing GPU and its memory system

[Guide index](README.md) · Previous: [Execution](03-workload-execution.md) · Next: [Multi-GPU](05-multigpu.md)

## 4.1 Builders define the actual machine

Three files determine most baseline hardware:

- [timingplatform.go](../../mgpusim/samples/runner/timingplatform.go): engine, global storage, driver, MMU, GPUs, PCIe topology, remote address tables.
- [r9nanobuilder.go](../../mgpusim/samples/runner/r9nanobuilder.go): per-GPU CUs/shader arrays, L2 slices, HBM controllers, CP, DMA, RDMA, PMC, L2 TLB, wiring.
- [shaderarray.go](../../mgpusim/samples/runner/shaderarray.go): CUs, per-CU vector hierarchy, shared scalar/instruction hierarchies.

These are Go construction code, not an external configuration file. To change a parameter, follow it from its declaration through builder setters to the component that uses it. A lower-level default may be overridden by the platform.

## 4.2 Effective baseline settings

For the stock timing runner in this checkout:

- GPU type: R9 Nano-style GCN3 timing model; no `-gpu mi300x` selector.
- 16 shader arrays per GPU and four CUs per array: **64 CUs per GPU**.
- GPU/CU default frequency: **1 GHz**. HBM controller frequency: **500 MHz**.
- Cache line: `2^6 = 64` bytes. Page: `2^12 = 4096` bytes.
- Memory: **4 GiB modeled device region per GPU** using `mem.GB`'s binary units.
- L2: **2 MiB total**, divided into 16 slices; 16-way, 64 MSHRs/slice, 16 requests/cycle configured.
- Controller count: 16 per GPU, paired with corresponding L2 slices. These are controller partitions, distinct from the DRAM model's internal banks.
- Interleaving at the platform: `2^7 = 128` consecutive bytes per partition before rotating across the 16 slices.
- L1V: one per CU; 16 KiB, four-way, 16 MSHRs, one bank, bank latency 60 configured cycles.
- L1S: one per shader array; 16 KiB, four-way, bank latency one configured cycle.
- L1I: one per shader array; 32 KiB, four-way, bank latency one configured cycle, four requests/cycle configured.
- L1V TLB: one per CU; one set, 64 ways, four MSHRs, four requests/cycle configured.
- Shared MMU: 1 GHz, page-walking latency 100 configured cycles.

These values are **builder settings**, not standalone observed access latencies or physical product specifications. Directory/pipeline/translation/queue time adds to bank latency. The per-GPU builder's interleaving default is `2^12`; the platform overrides it to `2^7`. This is why documenting only constructor defaults can be misleading.

The L2 TLB builder derives sets as `dramSize / pageSize / 64`, with 64 ways and 1024 requests/cycle configured. For 4 GiB/4 KiB this gives 1,048,576 entries. Treat it as a major modeled translation assumption, not a realistic TLB size inferred from the GPU's name.

## 4.3 Platform topology

```mermaid
flowchart TD
    Host[Go benchmark] --> Driver[Simulated driver]
    Driver <--> Root[PCIe root complex]
    MMU[Shared MMU and page table] <--> Root
    Root <--> S1[Switch: first GPU pair]
    Root <--> S2[Switch: next GPU pair]
    S1 <--> G1[GPU 1]
    S1 <--> G2[GPU 2]
    S2 <--> G3[GPU 3]
    S2 <--> G4[GPU 4]
```

Four GPUs illustrate the construction pattern; the default runner selects one. Odd-indexed GPUs create a switch; the following even-indexed GPU shares it. Driver and MMU ports attach at the root. GPU external ports include CP, RDMA, PMC, and translation ports.

## 4.4 Per-GPU data paths

```text
Vector:
CU -> L1V ROB -> address translator -> L1V cache -> local L2 or RDMA
                  | translation query
                  v
                L1V TLB -> GPU L2 TLB -> shared MMU/page table

Scalar:
CUs -> shared L1S ROB -> address translator -> L1S cache -> local L2 or RDMA
                         | L1S TLB -> GPU L2 TLB -> MMU

Instruction:
CUs -> shared L1I ROB -> L1I cache -> address translator -> local L2 or RDMA
                                    | L1I TLB -> GPU L2 TLB -> MMU

Local L2 slice -> paired HBM controller -> shared backing Storage
DMA/PMC local-memory port -> HBM controller selected by address
```

The instruction cache is **before** the address translator here. Vector and scalar data caches are **after** translation. Consequently an L1I experiment sees virtual-address requests while an L2 experiment sees physical addresses. Do not assume all three L1 hierarchies have identical ordering.

## 4.5 Why there are ROBs

[timing/rob/rob.go](../../mgpusim/timing/rob/rob.go) is a memory reorder buffer between CU requests and downstream components. It keeps request/response associations and governs upstream completion order. It is not a CPU instruction reorder buffer implementing speculative out-of-order retirement.

When inserting a component near an ROB, preserve the original request ID mapping and ordering behavior. A response that is functionally correct but associated with the wrong request can populate the wrong register or deadlock the head entry.

## 4.6 Translation versus routing

An address translator converts `(PID, virtual address)` into a physical address, preserving the within-page offset. TLBs cache translations; MMU/page table supply misses. A **low-module finder** maps the resulting physical address to a component port. These are different functions.

Changing page placement belongs to allocator/page-table/placement logic. Changing which L2 partition services a physical line belongs to routing/interleaving logic. Changing TLB replacement belongs to TLB state. A mapping that routes a request to the right GPU but retains the wrong physical address still accesses incorrect bytes.

## 4.7 Caches and MSHRs

The active cache packages are local Akita's `mem/cache/writearound`, `writethrough`, and `writeback`. Editing these packages affects MGPUSim after rebuilding.

A cache generally parses the request, looks up a directory, handles a hit through the bank pipeline, or allocates an MSHR and fetches a missed line. An MSHR represents an outstanding miss and can merge later accesses to the same line. A merged request is not a normal cache hit: it waits for the line already being fetched.

The v3 L2 writeback pipeline has top parsing, directory, bank, MSHR replay, and write-buffer stages. Dirty eviction and fetch can both use the bottom port. A new replacement policy must respect locks and in-progress victims. A prefetcher must integrate with MSHRs and fills; directly writing a line's bytes into storage skips this machinery.

## 4.8 HBM model and backing storage

The per-GPU timing builder uses the local v3 `dram` model; the emulation assembly uses a simpler ideal controller. It configures HBM, burst length four, 256-bit bus width, 128-bit device width, one channel/controller, command queue size eight, transaction queue size 32, and multiple timing constraints such as TCL, TCWL, TRCDRD, TRCDWR, TRP, and TRAS.

The v3 DRAM package has subtransaction splitting, command creation/queues, address mapping, channel/bank organization, and timed completion. Those layers decide queueing and service behavior. For a controller policy paper, inspect them rather than replacing all memory service with a fixed sleep.

All GPU controllers share one global backing `mem.Storage`. That is functional storage organization, not a statement that GPU memories have zero-latency coherent access. The modeled request path still selects a controller and traverses queues/networks. Cache storage is separate from backing memory and can contain dirty data absent from backing storage until flush/writeback.

## 4.9 Physical device ranges

The platform reserves a 4 GiB bank for host/device-zero addressing, then assigns GPU `i` a region starting at `i * 4 GiB`. GPU 1 therefore begins at 4 GiB, GPU 2 at 8 GiB. Global backing storage is sized `(1 + numGPU) * 4 GiB`.

The local L1-to-L2 finder tests whether a physical address lies in the GPU's region. Local addresses select an interleaved L2 slice. Other addresses route to local RDMA, which chooses a remote GPU from a banked address table.

A new capacity setting must update every coupled assumption: allocator registration, physical offsets, storage size, RDMA/PMC bank size, local range checks, controller organization, and L2 TLB derivation. Merely calling `WithDRAMSize` does not replace hard-coded 4 GiB assumptions throughout this platform.

## 4.10 Control paths are part of correctness

The CP has ports for CUs, caches, TLBs, address translators, DMA, RDMA, and PMC. Flush/restart and migration use these paths. The data path alone is insufficient when stale translations or dirty lines exist.

A new cache, compressor, or speculative queue must have defined behavior under pause, drain, flush, invalidate, and restart. The most dangerous case is an old inflight operation completing after a mapping change and installing obsolete data.
