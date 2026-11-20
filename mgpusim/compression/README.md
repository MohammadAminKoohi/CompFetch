# Phase 1: five-codec SIMT portfolio

The current end-to-end backend executes the persistent GPU kernel and finite
DMA hardware model. See the [physical execution audit](../docs/PHYSICAL_EXECUTION_AUDIT.md)
and `cmd/physical-experiment`. The earlier Phase 2 service-credit backend and
its experiment tools have been removed. The reference and analytical APIs
below remain useful for correctness tests and explicitly labeled targets.

This package supplies bit-exact CPU functional references, a bounded page
container, the fused Tier-2 sampler, and a configurable SIMT service-time model.
It also includes [compiled parallel gfx803 kernels and measured CU timing](SIMT.md).
That execution path has its own formats and measured lookup; the analytical
tables below remain explicitly labeled specification targets.
The [optimization and measured-cost policy](SIMT.md#optimization-and-measured-cost-policy)
adds fair copy baselines, occupancy and interference experiments, and a selector
that bypasses compression when the complete measured path does not win.
It is independent of the older twelve-codec scalar GCN kernels in
[`benchmarks/compfetch`](../benchmarks/compfetch/README.md). The parallel kernel
extension adds emulator/scheduler support, while the reference page-container
API preserves the original cache representation and physical addressing.

The [persistent transfer backend](../timing/compression/README.md) executes GPU
workers with finite DMA hardware and explicit-buffer peer transfers.

From the `mgpusim` module directory:

```sh
go test -v ./compression/...
go run ./compression/cmd/phase1 -output-dir ./compression
```

Both commands generate `phase1_codec_characterization.csv`,
`phase1_codec_characterization.md`, and `phase1_calibration.json`. The test writes
to the package directory unless `PHASE1_ARTIFACT_DIR` selects another directory.
The report has all 30 codec/profile combinations, validates their page round
trips, includes metadata in ratios, and reports compression/decompression HBM
bytes, single-workgroup latency, four-CU projected latency, clock frequency,
raw-fallback mask, and calibration provenance. A..E use a fixed PRNG seed; F
uses `crypto/rand`, so its sampled metrics can change across runs.

Host implementation performance can be inspected separately:

```sh
go test ./compression -run '^$' -bench BenchmarkPortfolio -benchtime=1x
```

These Go benchmark MB/s values include encoding, decoding, validation and
allocation on the host. They are not the GPU rates in the characterization CSV.

## Exact simulator integration map

The `github.com/sarchlab/mgpusim/v3` module uses the sibling Akita checkout via
`replace github.com/sarchlab/akita/v3 => ../akita`.

- **Engine:** [`akita/sim/engine.go`](../../akita/sim/engine.go) defines `Engine`
  (`Hookable`, `TimeTeller`, `EventScheduler`, `Run`, pause/continue and end
  handlers). `SerialEngine` and `ParallelEngine` implement it.
  `sim.TickingComponent` is embedded in CUs, caches and DRAM controllers.
  Engine events use `sim.VTimeInSec` (seconds); cycles convert at the CU clock,
  independently of the 500 MHz HBM controller clock.
- **Memory protocol:** [`akita/mem/mem/protocol.go`](../../akita/mem/mem/protocol.go)
  defines `ReadReq { sim.MsgMeta; Address, AccessByteSize uint64; PID vm.PID;
  CanWaitForCoalesce bool; Info interface{} }` and
  `WriteReq { sim.MsgMeta; Address uint64; Data []byte; DirtyMask []bool;
  PID vm.PID; CanWaitForCoalesce bool; Info interface{} }`.
  `DataReadyRsp { sim.MsgMeta; RespondTo string; Data []byte }` and
  `WriteDoneRsp { sim.MsgMeta; RespondTo string }` correlate completion with
  request IDs. Builders provide source/destination `sim.Port` and send time.
- **CU and issue:** [`timing/cu.ComputeUnit`](../timing/cu/computeunit.go) embeds
  `*sim.TickingComponent`; it owns `Scheduler`, `SIMDUnit []SubComponent`,
  `LDSUnit`, `VectorMemUnit`, `SRegFile`, `VRegFile`, `ToVectorMem` and
  `InFlightVectorMemAccess`. `SIMDUnit` owns `toExec *wavefront.Wavefront`,
  `cycleLeft int`, `NumSinglePrecisionUnit int`, and `alu emu.ALU`.
  `AcceptWave` starts service and `Run` retires it through the CU. A later
  modeled kernel can charge this package's service cycles here or in an
  explicitly scheduled background CU resource, without retiring demand
  instructions or treating a response as a compressed cache line.
- **Wavefront and emulation:** [`timing/wavefront.Wavefront`](../timing/wavefront/wavefront.go)
  wraps `*kernels.Wavefront`, with `WG *WorkGroup`, `State WfState`,
  `SIMDID`, `VRegOffset`, `SRegOffset`, `LDSOffset`, `PC`, `EXEC`, `VCC`,
  outstanding scalar/vector access counts and an `emu.Scratchpad`.
  [`emu.ALUImpl`](../emu/alu.go) owns LDS and runs `InstEmuState` via `Run`.
  [`insts.Inst`](../insts/inst.go) embeds `*Format` and `*InstType` and holds
  operands, opcode metadata and execution unit. No new instruction is needed
  for the standalone Phase 1 reference.
- **Vector requests:** [`timing/cu/defaultcoalescer.go`](../timing/cu/defaultcoalescer.go)
  emits line-coalesced memory requests. `VectorMemUnit` tracks instruction
  ownership and CU response handling retires the corresponding transactions.
- **L1V:** there is no `timing/caches/l1v` in this checkout.
  [`akita/mem/cache/writearound.Cache`](../../akita/mem/cache/writearound/cache.go)
  embeds `*sim.TickingComponent` and owns top/bottom/control ports, directory,
  MSHR, storage, bank stages, and `mem.LowModuleFinder`.
  [`samples/runner/shaderarray.go`](../samples/runner/shaderarray.go) builds it.
- **L2:** [`akita/mem/cache/writeback.Cache`](../../akita/mem/cache/writeback/writebackcache.go)
  owns top/bottom/control ports, directory, MSHR, write buffer, bank/MSHR stages,
  storage, finder and in-flight transactions.
  [`samples/runner/r9nanobuilder.go`](../samples/runner/r9nanobuilder.go) connects
  its bottom port to the paired HBM controller.
- **HBM:** [`akita/mem/dram.MemController`](../../akita/mem/dram/memcontroller.go)
  embeds `*sim.TickingComponent`; fields include `topPort sim.Port`,
  `storage *mem.Storage`, address mapper, sub-transaction splitter/queue,
  command queue, channel and `inflightTransactions []*signal.Transaction`.
  Its `Tick` admits requests, issues DRAM commands and returns responses.
  DMA/PMC also reach controller tops, so later traffic integration must include
  them. Changing a request's traffic length alone does not model serialization
  on Akita direct connections.

The reference API returns functional payloads and analytical accounting. The
parallel extension executes compiled codec instructions through the real CU
pipelines; see [SIMT execution](SIMT.md) for its measured timing and traffic.
A background prefetch/DMA runtime remains a later phase.

## Sub-chunks and sampler

`MicroSample` loads exactly four 64-byte lines at offsets 0, 16,384, 32,768,
49,152. A `Sample` retains only `[4][16]uint32` in `V0`; the other 48 lanes in
each 64-lane wavefront are inactive during sampling. It reads 256 bytes
(0.390625% of a page) and charges the specified 8-cycle ballot proxy. This is
compute service only, excluding cache miss/HBM access latency.

Z, D and E use 64 active words as denominator. Each wavefront's lane zero has
no predecessor, so D/E qualify at most 60/64 words. D is the signed-16-bit
predicate (the union of the signed-8 and signed-16 predicates); D8 and D16 are
also exposed. Signed differences are widened before subtraction to avoid
classifying opposite `int32` extremes as a narrow wrapped delta. E explicitly
uses `bits.LeadingZeros32((value ^ predecessor) << 1) >= 6` and excludes a zero
current word. No predecessor crosses a sub-chunk boundary.

The adaptive gates are Z >= .50, then D >= .60, then E >= .50. A caller's
Tier-1 LZ-family preference chooses Warp-LZ4 or GDeflate if none match.
The first sampled line is reused by the compression continuation. Aggregate
compression reads are exactly 65,536 bytes, including those 256 sample bytes;
the model does not charge them twice or load a strided 256-byte sample.

## Functional wire formats

All integers are little endian. Codec methods accept exactly 16 KB or 64 KB.
For pages, state resets at each 16 KB sub-chunk; `CompressPage` always calls
the codec separately for the four owners. Direct `Codec.Compress` output is a
codec stream without a page header, CRC or expansion guard; use the page API
for transfer/storage.

- **Zero-Mask:** 256-byte blocks have a u64 nonzero-word bitmap followed by
  the selected original u32 values in lane order.
- **SIMT-BDI:** 256-byte blocks use the first nonzero word as base. A mode/width
  byte, u32 base, and u64 explicit-word bitmap precede signed 1/2/4-byte deltas.
  Mode bit 7 selects implicit zero or implicit base, whichever reduces size.
  This represents zero and repeated-base omissions with one unambiguous mask.
  Four-byte deltas reconstruct modulo 2^32, preserving all bit patterns.
- **Wavefront-BPC:** each 32-word block rotates every word left by one,
  transposes to 32 planes, then XORs plane p with p+1 for p=1..30. Plane 31
  is absolute; plane 0 is sign and never enters that chain. Corresponding
  planes are predicted from the preceding block to turn repeated planes into
  zeros; prediction resets at every sub-chunk. A u32 zero-plane mask and
  ceil(nonzero_planes/4) packed 2-bit tags precede plane payloads: 0=literal
  u32, 1=repeated byte, 2=repeated u16, 3=single run of ones or zeros. Run
  payload is `(start | inverse<<7, length)`; inverse complements the one-run.
  Decoder reconstruction reverses prediction, plane XOR, transpose and rotation.
- **Warp-LZ4:** standard raw LZ4 sequences (token, extended lengths, literals,
  u16 back-reference offset and match) use a 1024-entry int32 hash table,
  exactly 4 KB of modeled LDS. No sub-chunk references another sub-chunk.
  Direct full-page streams prefix each independent block with a u16 encoded
  length; page containers already supply these lengths in their header.
- **GDeflate:** genuine raw GDeflate pages with 32 interleaved packet streams.
  The Go encoder uses greedy LZ77 and a histogram-selected, complete two-tier
  dynamic Huffman tree. The decoder accepts stored, fixed and dynamic blocks,
  including extended matches and multiple blocks. Each page-container owner
  produces an independent 16 KB raw page. The executed gfx803 path provides
  fixed and adaptive Huffman profiles, with bounded cooperative match finding.
  Independent NVIDIA/libdeflate interoperability tests cover both directions;
  see [the implementation and validation record](GDEFLATE.md). The old custom
  4 KB DEFLATE-tile surrogate has been replaced and is not a compatible format.

The alternating-sign regression produces naive E=0, corrected E=.9375 and
BPC page ratio 1.8788x, including header, without altering float bit patterns.
NaNs, infinities, negative zero and subnormals are preserved by every codec.

## 64-byte page header and safety

`Header.MarshalBinary` and `ParseHeader` use fixed byte offsets, independent of
Go struct padding: Magic at 0, CodecID at 4, mask at 5, reserved at 6,
OriginalVA at 8, total size at 16, four u16 lengths at 20, four IEEE CRC32s at
28, and quantized Z/D/E plus 17 padding bytes at 44. Magic is `CMP1`.
`TotalCompressedSize` includes the header. CRCs cover original sub-chunk bytes.

Any encoded sub-chunk with length >=16,384 is stored verbatim and its mask
bit cleared. Its decoder uses bypass rather than the selected codec. The
largest page container is 65,600 bytes. Header validation rejects invalid
flags, lengths, totals and padding before any payload allocation/indexing.
Decoders bound output size and reject trailing/truncated streams. Per-sub-chunk
CRC validation also applies to raw fallback. `PayloadOffset` and
`DecompressSubChunk` allow arbitrary-order cut-through DMA consumption.

## Timing, calibration and accounting

Defaults are the specification's per-CU compression/decompression decimal GB/s:
Zero-Mask 11/14, BDI 7.5/11, BPC 4/5.5, LZ4 2/8, GDeflate .8/3.5. Raw copies
use an explicit 32/32 GB/s assumption. Cycles are
`ceil(original_bytes * frequency_hz / (GBps * 1e9))`; clock defaults to 1 GHz.
No measured hardware or simulator codec traces were supplied, so default
reports label their source `specification-target`. Rates are configurable,
not presented as measurements or instruction-by-instruction SIMT validation.

One four-wavefront workgroup resides on one CU: `WorkgroupCompCycles` sums
four sub-chunk services and adds the sampler once. `FourCUCompCycles` is a
separate four-independent-workgroup projection (maximum sub-chunk service,
plus sampler). A single workgroup cannot occupy four CUs. Decimal GB/s with
65,536 actual bytes also produces slightly larger latency than the approximate
64,000-byte figures in the proposal. Decompression reports omit the sampler.

Compression HBM reads are 65,536 and writes are the actual stored payload
plus 64-byte header. Decompression reads the whole container and writes
65,536. Rejected candidate bytes are modeled as buffered before output; they
are not written to HBM. Raw-fallback encoding still incurs its attempted
codec service; decoding incurs raw-copy service. Staging spills, launches,
metadata compute, cache/DRAM stalls, occupancy/interference, CRC compute,
transfer overlap and link serialization are outside the throughput model.

Fit measurements from per-CU active-cycle traces:

```sh
go run ./compression/cmd/phase1 -trace-csv measured_cycles.csv -output-dir ./compression
```

The input header must be exactly:

```csv
CodecID,OriginalBytes,CompCycles,DecompCycles,FrequencyHz
```

Each measurement supplies codec ID 1..5, original size 16,384 or 65,536,
positive compression/decompression active cycles and positive CU clock.
Exclude sampler/launch time, queueing and memory stalls to avoid charging
those costs twice. The fitter aggregates bytes divided by total service time
and uses a zero-intercept throughput model. Rows for absent codecs retain
specification targets. The report labels overrides `user-calibration`.
The emitted calibration JSON can be reused via `-calibration FILE`; its keys
are codec IDs with `CompGBps`, `DecompGBps`, and `LDSBytes` fields. Pass
`-frequency-hz` to project at another CU clock. The two calibration inputs
are mutually exclusive. GB/s rates must apply at the selected clock; changing
`-frequency-hz` changes time/cycle conversion and sampler duration, not the
assumed GB/s rates. This throughput model does not extrapolate DVFS behavior.
