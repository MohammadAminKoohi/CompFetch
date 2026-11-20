# Physical execution contract and correction audit

The old Phase 2 speedups are withdrawn as evidence of physical GPU performance.
They used idealized queues, host functional codec calls with synthetic CU cycle
credits, uncharged scheduling/permission callbacks, and shared migration objects.
On 2026-10-30 the legacy engine, Go queues, analytical pipeline, experiment
CLIs, calibration adapters, analyzers and invalid result datasets were deleted.
The platform no longer exposes a legacy helper constructor or opt-in switch.
The instruction-executed backend below is the only persistent transfer backend.

## What executes in the replacement

`compression/kernels/persistent.cl` compiles to a real gfx803 HSA code object.
One wave64 workgroup owns one queue shard and processes a contiguous 16 KiB
sub-chunk. Four workgroups on four actual CUs process a 64 KiB page. A workgroup
does not span four CUs. CP dispatch, register allocation, LDS allocation,
instruction fetch, scalar/vector execution and memory instructions all use
existing MGPUSim components. There is no `Codec.Estimate` or calibrated service
callback in this path. The five codecs use their existing device bodies; BDI
uses the aligned-16 GPU format, identified by the SMP1 container magic.

Source compression, raw-sub-chunk fallback copies, destination decompression,
CRC32 calculation and verification, queue loads/stores, polling, sleep and
priority instructions execute on those wavefronts. Reference Go codecs and Go
CRC32 are permitted only for test-data generation and validation after the
timed interval. The CRC lookup tables are uploaded through ordinary driver
copies and loaded into actual LDS; their storage and instructions are counted.
Private-memory spills are rejected rather than silently treated as registers.

Each worker has separate outbound and inbound SPSC rings in allocated GPU
global memory. Four workers, sixteen slots per ring, 128-byte commands and a
64-byte control line give 16,896 bytes of ring layout per GPU. The driver
reserves an entire 64 KiB page per GPU for rings and finalized page headers:
128 KiB physical backing across the pair. The reported allocated VRAM footprint
also includes input/output frames, 32-KiB candidate slots, per-job scratch and
CRC-table allocations. `AllocatedVRAMBytes` in run records counts these explicit
buffers: 917,504 bytes across the pair for one page. Normal driver launch also
allocates code (29,500 bytes), arguments (88 bytes) and a 64-byte AQL packet,
each with separate 64-KiB backing per GPU. Codec cases therefore provision
1,310,720 VRAM bytes in total, including 393,216 bytes of kernel backing. The
raw-DMA control allocates no helper launch objects. The analyzer reports this
derived total separately. Unused padding is not claimed as capacity saved.

SPSC ownership removes the need for a fictional host CAS: the DMA producer owns
tail/descriptor publication and its wavefront owns head. All counter accesses
are actual loads/stores. Descriptor stores acknowledge before tail publication;
the worker waits for outstanding stores before publishing completion. The DMA
engine acknowledges consumption before the worker advances head. Capacity is
checked before a batch is admitted. Current batches do not recycle slots while
in flight; oversized batches fail rather than allocate an unbounded host queue.

Queue and payload requests use GLC with normal coherent L2 accesses. They may
allocate in L2 and evict application lines. The previous no-pollution SLC policy
is not represented as stock GCN3 behavior. It is not used by this backend.

## Explicit hardware extension: finite DMA frontend

`timing/compression/physical.Controller` is a new, specified DMA frontend in the
simulator, not a claim that AMD's stock SDMA accepts this protocol. Its FSM
fetches/polls descriptors, moves bytes and assembles metadata; it does not
compress, decode or calculate CRC32. Existing L2 banks, DRAM controllers and
the shared PCIe network service its requests. Its selected architecture is
1 GHz, at most one memory request and one outgoing packet per cycle, with
backpressure from every connected port.

Per GPU, its storage budget is 33,056 bytes:

- 64 job entries of 192 bytes, including a 128-byte descriptor and control state.
- 64 transaction/output slots of 192 bytes, including at most 144 packet bytes.
- 64 memory-return slots of 72 bytes.
- 16 receive slots of 160 bytes.
- 1,312 bytes of page-header records, worker counters and control registers.

The maps/slices implementing those arrays in Go cannot exceed their declared
capacities. They are simulator representations of these resources. Payloads
are transferred in at most 64-byte beats; the frontend never buffers an entire
16 KiB page in an unaccounted Go byte slice. The receive FIFO and transaction
slots are separately budgeted. Hardware setup is an explicit testbench enable
CSR boundary after normal driver provisioning; its first action is a clock
later. Port notifications cannot start DMA before enable.

Every inter-GPU message contains bytes, not `*Migration`, callback, codec
object or shared payload state. A descriptor packet carries a 16-byte envelope
plus 128 command bytes. Data beats carry the same envelope plus at most 64
payload bytes; acknowledgements carry the envelope plus a four-byte status.
All these bytes are included in network serialization. Endpoints in MsgMeta
represent physical network wiring, not transferred application pointers.

The destination assembles the final 64-byte header from GPU-produced lengths,
flags and CRCs, and writes it through the memory hierarchy. No future
sub-chunk lengths or checksums are known in advance. Error status propagates
back over the link. Queue/header traffic uses the physical cache namespace
PID zero, exactly like requests leaving the existing address translator.

These are explicit architecture parameters, not synthesized timing/area or
measurements on silicon. An unmodified AMD GPU cannot be assumed to contain
this custom frontend. The kernel software and the hardware extension must be
reported separately in any paper.

## Corrected results

The 2026-10-30 post-removal run validated all 36 raw/codec/profile combinations (six data
profiles, raw plus all five codecs). A separate 21-case timing matrix tested
raw DMA, Zero-Mask and narrow-delta BDI at 0.25, 1 and 16 GB/s. No compressed
case beat its matched raw-DMA control. For the sparse page, Zero-Mask reduced
wire bytes by 76.20%, but warm transfer latency increased from 330.306 to
680.201 microseconds at 0.25 GB/s, and from 5.470 to 604.687 microseconds at
16 GB/s. BDI on the stencil page reduced wire bytes by 68.20%, but also lost.

These results include actual GPU CRC computation/verification and queue
polling. Plain raw DMA has no software CRC. For sparse Zero-Mask at 16 GB/s,
the two GPUs executed 523,816 instructions and the DMA frontends issued
1,927,864 bytes of queue reads. The queue counter measures requests to the L2
interface, not HBM traffic: cache hits must not be reported as DRAM transfers.
The individual latency shares of CRC, codecs and polling have not been isolated.
None of these transfer-only results establishes an application speedup or
an oversubscription benefit. This implementation should remain experimental.

Datasets, source/binary/corpus fingerprints and comparisons live in
`benchmarks/phase2/physical-results/`. `analyze_physical.py` checks completeness,
byte-exact validation, finite resource limits and provenance before comparing
the matched raw controls. Old analytical results are never included.

All 21 post-removal timing cases retained exactly the same instruction counts
and link bytes as the previous physical backend. Warm transfer times changed
by at most one 1-GHz simulator cycle. The artifacts were regenerated rather
than rewriting the source hashes of old checkpoints.

Verification on 2026-10-30 after deletion passed uncached `go test ./...` in
both modules: 26 MGPUSim packages and 29 Akita packages reported passing tests.
Coverage includes second-page ring reuse, GPU error acknowledgement after wire
corruption, kernel resource/ABI accounting and low-three-bit sleep semantics.
Source/API checks confirmed the legacy package, commands and callbacks are
absent and baseline MMU/TLB/PTE definitions are restored. `go vet` passed the
changed runner, CU, CP and physical CLI packages. The physical artifact analyzer
passed all 36 regenerated validation and 21 timing cases, including 25 current
source fingerprints. Existing external GDeflate fixtures remain part of the
suite; optional live-library interoperability requires `GDEFLATE_LIBRARY`.
No silicon test was performed.

## Corrected execution and control errors

- GCN3 `s_sleep` masks the immediate to its low three bits. The previous full
  16-bit multiplier was wrong. A 512-cycle backoff now executes two `s_sleep 4`
  instructions. Functional and timing models agree with the ISA encoding.
- Helper dispatch now carries a CU mask and role in CP queue context, while
  using the normal resource allocator. It does not receive free CU credits.
- Persistent code, arguments and AQL packets are prepared before either GPU's
  workers launch. A host-copy cache flush must not be introduced while a
  persistent worker is polling forever.
- External DMA writes participate in the driver's dirty-buffer bookkeeping;
  readback performs real cache flushes. CPU validation does not read stale HBM
  behind dirty L2 data.
- Descriptor fetch cannot run during initialization before enable. A regression
  test covers the startup race that previously read uninitialized source data.

## Features removed from physical performance claims

The replacement currently performs explicit-buffer, read-only peer transfers
with fixed helper reservations. It does not claim native UVM demand migration,
lazy TLB shootdown, compressed residency, automatic access-counter placement,
automatic late-demand priority boost, instantaneous elastic CU reclamation, or
an MMIO-readable HBM throttler. The old Go permission-directory, page-replica
overrides, CU-yield callbacks and throttling implementation have been removed.
These features require their own timed
hardware/firmware paths before reintroduction. Existing baseline MMU/TLB/cache
models remain the MGPUSim models, not newly silicon-validated implementations.

## Measurement boundary and reproduction

`cmd/physical-experiment` uses normal driver copies for setup and readback.
`SetupUS` includes provisioning. `ColdPipelineUS` includes worker launch and
initialization. `TransferUS` starts at the first hardware tail publication after
workers report initialized, so queue wakeup, codec work, CRC, memory, packets,
metadata and completion remain charged. `DriverUS` includes kernel termination
and return. Neither transfer latency is an application speedup or a measurement
on a physical GPU. Independent source-file/binary/data hashes reject stale
checkpoints. Old calibrated datasets must not be mixed into these results.

From `mgpusim/`:

```sh
bash compression/kernels/build_persistent.sh
go test ./timing/compression/physical ./timing/cp/internal/resource
go test ./benchmarks/phase2 -run TestPhysical -v -timeout 10m
for codec_id in 0 1 2 3 4 5; do
  go run ./cmd/physical-experiment -mode validate -codec "$codec_id"
done
go run ./cmd/physical-experiment -mode run
```

ISA reference: [AMD GCN3 ISA, revision 1.1](https://gpuopen.com/download/AMD_GCN3_Instruction_Set_Architecture_rev1.1.pdf).
Queue implementation background: [ROCR queue API](https://rocm.docs.amd.com/projects/ROCR-Runtime/en/latest/api-reference/api.html).

## Subsequent GPU demand/interference suite

The [scenario suite](../benchmarks/phase2/scenario-results/README.md) extends this
backend with GPU-executed software demand paging and foreground kernels. Its
optional frontend control-register block adds 64 bytes/GPU and safely recycles
four job slots after acknowledgements; 24-fault runs wrap the VRAM rings. Tags,
traces, address tables, descriptor templates and doorbells occupy driver-backed
VRAM. There are no host access-policy callbacks. GPU 2 executes FIFO lookup,
eviction, remote queue publication, `s_sleep` polling and full-page consumption.
Capacity pressure is an ordinary allocator reservation, with unchanged physical
HBM geometry. This is not native UVM, compressed residency or prefetching.

This work found and fixed a SOP1 commit bug in both emulation paths: committing
an explicit EXEC destination before restoring the saved input EXEC discarded
the write. Explicit destination commit now occurs last; regression tests cover
single-lane, zero and upper-half masks. New scenario artifacts retain fresh
source seals; the earlier transfer-only artifacts above remain historical and
must not have their hashes rewritten to match this revision. The scenario
compiler workaround and timing/traffic limitations are recorded alongside the
new results. No synthesized hardware or silicon validation is implied.

## Minimal GPU page-stride prefetch

The [protocol-v2 stride suite](../benchmarks/phase2/prefetch-results/README.md)
adds a one-page GPU software predictor without changing the DMA frontend.
Two equal nonzero observed page deltas train a prediction. History/counters and
pending state occupy 64 bytes of existing VRAM backing, plus four-byte tags and
flags per resident frame. Two-frame experiments use the same allocations with
prefetch off/on. There is no future-address lookup or Go access callback.
The wavefront publishes the next page before consuming the current one, and
waits for an in-flight request without duplicating migration. Wrong predictions
pay their complete transfer/decode cost before the next lookup.

The current foreground frame is protected from overwrite; previous destination
ready completion gates shared encoded/scratch reuse. Both forward/reverse and
wrong/bounded/ring-wrap GPU regressions passed, as did all 20 fresh four-way
measurements. Natural-width VCC half-register handling and opposite-half
preservation were corrected in both emulator paths when exposed by the new
compiled kernel. The older source-sealed datasets remain historical; no hashes
were rewritten to match protocol v2. The compiler workaround, prototype scope
and native-UVM/silicon exclusions remain explicit in the new method notes.
