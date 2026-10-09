# MGPUSim v3 and local Akita: compression and prefetching source map

This note describes **MGPUSim v3.0.0**, commit `70cf961d78d2b2e8e052fcaadabbd47cd3315c0c`, and **Akita v3.0.0-alpha.31**, commit `64e340f27afa0b8155eb01dbed38c3c451fdb170`. It replaces an older note about a different major-version layout. For the complete architecture and experiment methodology, see the [research guide](../../docs/research-guide/README.md).

## Which code actually runs?

[MGPUSim's go.mod](../go.mod) imports `github.com/sarchlab/akita/v3` and actively uses:

```go
replace github.com/sarchlab/akita/v3 => ../akita
```

The sibling [Akita module](../../akita/go.mod) is the matching v3 source. Both declare Go 1.20. From `mgpusim/`, verify with `go list -m -f '{{.Dir}}' github.com/sarchlab/akita/v3`. Editing this local Akita changes a rebuilt MGPUSim executable.

The AMD sample [FIR main](../samples/fir/fir.go) initializes [Runner](../samples/runner/runner.go), adds a benchmark, and runs it. `-timing` constructs the R9 Nano-style timing platform; otherwise it constructs emulation. This checkout has no `/amd/` directory, MI300X builder, MALL path, or `-gpu` model-selection flag. `-gpus 1,2` selects physical devices; the benchmark defines work partitioning.

## Framework contracts

Akita v3 [sim](../../akita/sim) supplies events, ticking components, ports, connections, clocks and hooks. Time is `sim.VTimeInSec`, floating-point **seconds**. Messages have string IDs and port-object source/destination fields. Memory responses correlate with `GetRspTo()`/`RespondTo`.

A component's `Tick(now)` advances state and returns whether progress occurred. Internal future work must keep ticking or schedule an event; blocked traffic must retain its transaction and retry on availability. `port.Send(msg)` returns a send error; failed admission must not lose a request or response.

[Direct connections](../../akita/sim/directconnection.go) forward messages without modeled per-byte serialization. The [network endpoint](../../akita/noc/networking/switching/endpoint.go) packetizes `TrafficBytes` into flits. A compression ratio cannot reduce an internal direct connection's byte service merely by changing message length metadata.

## Actual timing paths

[Timing platform](../samples/runner/timingplatform.go), [GPU builder](../samples/runner/r9nanobuilder.go), and [shader-array builder](../samples/runner/shaderarray.go) establish these paths:

```text
Vector load/store:
CU -> L1V ROB -> address translator -> L1V write-around cache -> local L2 or RDMA
                     | L1V TLB -> GPU L2 TLB -> shared MMU/page table

Scalar load:
CU -> shared L1S ROB -> address translator -> shared L1S write-through cache -> L2/RDMA

Instruction fetch:
CU -> shared L1I ROB -> shared L1I cache -> address translator -> L2/RDMA

Local memory:
L2 writeback slice -> paired HBM controller -> shared global Storage

Host copy and migration data:
DMA or PMC local-memory port -> HBM controller selected by address

Remote data:
local L1 bottom -> local RDMA -> PCIe-style network -> remote RDMA -> remote L2/HBM
```

There are 64 CUs, 16 L2 slices/controllers, 64-byte lines, 4 KiB pages, and 4 GiB modeled device regions in the stock assembly. The timing builder uses [Akita's v3 DRAM controller](../../akita/mem/dram/memcontroller.go), configured for HBM at 500 MHz, rather than a fixed-latency ideal controller. The instruction cache precedes translation; data caches follow it.

All controllers share [backing Storage](../../akita/mem/mem/storage.go), but this does not provide inter-GPU cache coherence. [Magic memory copies](../driver/memorycopyglobalstorage.go) bypass the modeled copy path; leave `-magic-memory-copy` off when measuring copy/controller/fabric traffic.

## One vector memory request

1. [Coalescer](../timing/cu/defaultcoalescer.go) groups active lanes by line, making read requests or masked writes.
2. [Vector memory unit](../timing/cu/vectormemoryunit.go) sends transactions and retains instruction ownership. [CU response handling](../timing/cu/computeunit.go) completes them and retires outstanding wavefront state.
3. [Memory protocol](../../akita/mem/mem/protocol.go) carries logical address, size/data, PID and dirty mask. Lower layers must preserve those semantics.
4. [ROB](../timing/rob/rob.go), [translator](../../akita/mem/vm/addresstranslator/addresstranslator.go), [TLB](../../akita/mem/vm/tlb/tlb.go), and [MMU](../../akita/mem/vm/mmu/mmu.go) order/translate requests.
5. [L1 write-around directory](../../akita/mem/cache/writearound/directory.go) handles hits/misses/fills; [L2 directory](../../akita/mem/cache/writeback/directorystage.go), [write buffer](../../akita/mem/cache/writeback/writebufferstage.go), [bank](../../akita/mem/cache/writeback/bankstage.go) and [MSHR stage](../../akita/mem/cache/writeback/mshrstage.go) handle miss merging, fetch, dirty eviction and completion.
6. [DRAM](../../akita/mem/dram) admits/splits transactions, creates/issues legal commands, advances banks and returns storage bytes at modeled completion.

## Compression implementation choices

### Implemented software codec layer (9 October 2026)

The user's **Adaptive Compression-Aware Prefetching for Multi-GPU Systems**
proposal executes codecs as background GPU kernels. The implementation is in
[benchmarks/compfetch](../benchmarks/compfetch/README.md), with RAW, BDI, BPC, FPC,
C-Pack+Z, RLE, Delta + Bitpacking, Cascaded, LZ4, Snappy, GDeflate, and
Bitshuffle + LZ4 compression/decompression entry points. It executes real GCN instructions
with a fixed chunk ABI; its [formats](../benchmarks/compfetch/FORMATS.md) and
[validation](../benchmarks/compfetch/VALIDATION.md) document exact choices and
simulator compatibility fixes. Akita remains the locally linked alpha.31 module.

The supplied sample performs sequential kernel round trips. Future runtime work
must schedule and overlap compression, transfer actual encoded bytes and
metadata, decompress before consumption, and measure foreground interference.
No adaptive policy or prefetch/migration pipeline is claimed by the current
implementation. The scalar-per-chunk reference kernels are not production
cooperative GPU codec implementations.

### Alternative modeled hardware mechanisms

**Controller-side logical compression** is a manageable first experiment. Add a bounded component at controller tops or extend controller service. Preserve uncompressed logical bytes initially; track per-line encoded length and explicitly charge codec latency, initiation throughput, metadata cost and transfer service. This studies timing/traffic effects, not real capacity gain.

A component inserted only on L2 bottoms misses direct DMA/PMC accesses. Retarget their low-module finders too if the compressor should cover all device-memory traffic. Test masked-write merge, dirty eviction, H2D/D2H copies, remote accesses and migration.

For **true compressed storage**, define physical allocation/relocation, metadata, fragmentation, overflow, partial-write read-modify-recompress and migration. Returning fewer data bytes to a cache expecting a logical full line is incorrect. Shared storage and any bypass path must agree on representation.

For **inter-GPU compression**, inspect [RDMA request/response cloning](../timing/rdma/comp.go) and network endpoint packetization. Keep logical access/response sizes distinct from encoded wire size, preserve metadata through all clones, and add decode completion before upstream consumers use bytes.

The selected [PCIe wrapper](../../akita/noc/networking/pcie/pcie.go) computes bandwidth/flit fields without visibly propagating them to its [generic connector](../../akita/noc/networking/networkconnector/connector.go). Calibrate effective service before reporting bandwidth savings; the generic connector defaults to 64-byte flits. A nominal link label alone is insufficient.

## Prefetch implementation choices

An **L2 prefetcher** can train on demand accesses at directory/top parsing, retain a bounded speculative queue, and use normal miss/MSHR/fetch/fill machinery. Track origin, pending/resident lines, priority, demand merge and prefetched-line use/eviction. Do not bypass cache line locking or dirty victim handling.

An **L1 data prefetcher** belongs in the selected write-around/write-through stages and must obey the cache's write/allocation policy. A **CU-driven prefetcher** sees virtual accesses but needs independent response ownership: speculative requests must not increment normal instruction outstanding counts or enter `InFlightVectorMemAccess` as if demanded by a retiring instruction.

Count useful, late, useless, duplicate/dropped and pollution effects with explicit definitions. Integrate flush/drain/restart so old speculative responses cannot refill invalidated state after a mapping change.

## Combined experiment and validation

A useful initial boundary is L2 prefetching plus controller-side logical compression. Compare baseline, compression only, prefetching only and both. Specify codec costs, queue limits, prefetch distance/degree, address domain, and traffic population.

Start with a pass-through intervention, verify output, then add one mechanism. Test full/masked writes, read-after-write, dirty eviction, demand/prefetch merge, full buffers/MSHRs, flush/reset, DMA, RDMA and page migration. Existing test files in the linked component directories provide baseline patterns.

Use [the standalone timing experiment](../../docs/research-guide/14-worked-experiment.md) to separate workload end from verification-copy time. The stock metrics include task-filtered times/counts; define an ROI and measure logical bytes, encoded/flit bytes, service/queue delay and stalls independently. See [experiment methodology](../../docs/research-guide/08-experiments-and-metrics.md) for interpretation and reproducibility requirements.
