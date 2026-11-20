# Executed gfx803 SIMT kernels

These are standalone codec measurements, not end-to-end persistent-transfer
results. The historical `glc slc` kernels use the simulator's explicit streaming
cache extension; SLC does not provide this no-pollution behavior on stock GCN3.
The replacement [physical backend](../docs/PHYSICAL_EXECUTION_AUDIT.md) uses
coherent GLC-only accesses and separately measures queues, CRC and DMA.

`kernels/codecs.cl` compiles to the embedded legacy-HSA `kernels/codecs.hsaco`
using ROCm 3.8 clang 11, `gfx803`, `-O2`, and disabled loop unrolling/SDWA
peepholes. The build records SHA-256 of source and code object in
`kernels/codecs.sha256`. Kernel loading rejects stale source/binary pairs and
private-memory spills. All five codecs use real decoded GCN3 instructions;
there is no host codec substitution inside the GPU execution path.

```sh
# From mgpusim/; Docker is needed only when rebuilding the embedded code object.
bash compression/kernels/build.sh --docker
go test ./emu ./insts ./timing/cu
go test -v ./compression/... -count=1 -timeout=30m
```

The last command runs the CPU references, all 30 parallel functional cases,
and all 60 measured timing cases (five codecs, six pages, two geometries), plus
optimized variants, external GDeflate fixtures, and high-occupancy stress tests.
It normally takes several minutes on a workstation. The focused measured
suite is `go test -v ./compression/simt -run TestSIMTCrossCalibration -count=1 -timeout=15m`.
It writes artifacts to `compression/`, or `PHASE1_ARTIFACT_DIR` when set.
Filtering subtests produces only the selected rows; regenerate the full suite
before using an artifact as a complete lookup.

## Instruction audit and extensions

This checkout is MGPUSim v3: paths are `emu/`, `insts/`, and `timing/cu/`, not
`amd/emu` or uppercase per-format files. The sibling Akita module is still used.
GCN semantics were checked against the [AMD GCN3 ISA reference](https://docs.amd.com/v/u/en-US/gcn3-instruction-set-architecture)
and AMD's [cross-lane operations description](https://gpuopen.com/learn/amd-gcn-assembly-cross-lane-operations/).

- `emu/aluvop3a.go`: MBCNT low/high count the masked bits strictly below the
  lane and **add SRC1**. Low counts all 32 low bits for lanes >=32; high counts
  no bits for lanes <=32. Chaining low then high yields a 64-lane exclusive
  compaction rank. Vector BCNT is implemented too. Inactive destinations stay
  untouched. Decode metadata now lists the actual two operands.
- `emu/alusop1.go`: scalar BCNT0/BCNT1 use the correct 32/64-bit widths and set
  SCC according to a nonzero count; scalar FF1 supports the base broadcast.
  Decode metadata for the 64-bit variants reads both source registers.
- `emu/aluvop1.go`: unsigned FFBH already existed; signed FFBH is added.
  Signed negative inputs count leading zeros of the complement. Both forms
  return `0xffffffff` when no differing/set bit exists (signed: zero or -1).
  Kernel comparisons treat that sentinel as qualifying for narrow deltas or
  identical exponents, rather than incorrectly requiring a literal count 32.
- `emu/aluds.go`: BPERMUTE gathers through byte-address bits [7:2], including
  wrapping and immediate offset. SWIZZLE implements quad and 32-lane bit-mask
  patterns. Inactive source lanes contribute zero; inactive destinations stay
  unchanged. No LDS storage allocation/read/write occurs for either shuffle.
  Decode metadata preserves their source and destination VGPRs.
- `emu/alu.go`, scratchpad preparation, and wavefront state handle sleep and
  priority. `timing/cu/scheduler.go` charges `64*(imm16&7)` sleep
  cycles, keeps the component ticking, prevents issue from the sleeping wave,
  and advances PC on wake. The functional emulator records the delay but does
  not claim timing. SETPRIO retains the low two bits, advances PC, and influences
  issue arbitration across ready wavefronts. Equal-priority waves retain the
  existing pool order/SIMD arbitration; a non-ready high-priority wave cannot
  block a ready lower-priority one. Dispatch initializes code-object priority.
- `timing/cu/simdunit.go` assigns one execution-service cycle to MBCNT/BCNT.
  Scalar popcount uses the existing one-cycle scalar execute stage.
  `timing/cu/ldsunit.go` assigns four execution-service cycles to shuffles.
  Decode, issue, read/write stages, dependencies and memory stalls are additional
  measured costs. Other vector ALU operations retain the stock SIMD16 timing.
  These requested service weights are explicit model assumptions;
  the resulting execution is simulator calibration, not silicon measurement.
- Real execution exposed another correctness issue: VOPC 64-bit comparisons
  ignored operand widths, silently disabling the upper 32 lanes in mask tests.
  `insts/disassembler.go` now reads both registers. SOPC 64-bit comparisons and
  their operand widths are supported as emitted by clang. Machine-code decoder
  regressions cover both paths, alongside 64-lane functional and CU timing tests.

## Geometry, sampler and codec algorithms

The default launch is exactly one 256-item workgroup: four wave64 owners at
sub-page offsets 0, 16,384, 32,768, and 49,152. Each wavefront consumes 64
consecutive 256-byte iterations. The sampler activates only lanes 0..15,
loading one 64-byte line per owner and retaining those values for iteration
zero. The remaining 48 lanes then load the other three lines; later iterations
use full wave64 loads. No sampled line is loaded twice. Z/D/E match the Go
sampler, including signed subtraction overflow protection, sign-bit-stripped
exponent XOR and the common 64-word denominator. Standalone sampler timing
tests assert exactly four total data-line reads (256 bytes).

Zero-Mask uses a u64 nonzero bitmap, MBCNT compaction, scalar population count,
and packed nonzero words. BDI broadcasts the first nonzero base with BPERMUTE,
votes signed delta widths, and uses MBCNT rank. Dense 1/2-byte deltas pack with
adjacent-lane SWIZZLE; sparse blocks scatter compacted values. The header is
13 bytes: width, u32 base, u64 explicit-word mask. An eight-byte header cannot
hold those fields losslessly. Byte stores serialize the packed values safely
across the header's unaligned boundary. Go's BDI decoder cross-validates them.

BPC rotates sign to bit zero, transposes two half-wavefront 32x32 tiles using
32 ballot steps, differences only planes 1..30, and compacts nonzero planes.
Decode expands planes with MBCNT, reverses the XOR chain with the five-step
cross-lane scan, transposes, and rotates back. Its literal-plane format follows
this parallel-kernel specification; it does **not** claim the better ratio of
the earlier CPU reference's inter-block prediction and RLE format.

LZ4 uses exactly 2 KiB per wavefront: 1024 u16 positions packed into 512 LDS
dwords. Wave64 clears it in parallel. Candidates hash 4-byte prefixes in
parallel, extend word-aligned matches cooperatively, reduce longest length and
vote the earliest winner. Dictionary commits serialize lane ownership to resolve
hash collisions deterministically. Each 256-byte mini emits a legal independent
raw LZ4 block with at most one match. A 64*u16 length directory permits parallel
token lookup without guessing variable token boundaries. Decode uses lane-parallel
literal gathers and LDS history; overlapping matches repeat their literal seed
period before the full 256-byte non-temporal-qualified output store. Go's raw LZ4
decoder independently checks every mini. The encoded mini container differs from
the earlier whole-sub-page raw LZ4 reference and has different ratios and costs.

`SIMTRoundTrip` exposes compiled kernels to a future runtime and verifies original
bytes, per-sub-page CRC32, independent Go cross-decoding, and sampler equality.
It returns the actual encoded candidates without the CPU page wrapper's raw
fallback or 64-byte macro header. Kernel payload ratios therefore exclude that
header and must not be substituted for the older framed-page ratios. Untrusted
device input decoding is not exposed as a general-purpose kernel parser: the
GPU decoders consume validated encoder output from this harness; the Go oracles
perform bounded stream validation.

## Measured lookup and traffic definitions

`phase1_simt_characterization.csv` is the executed-kernel lookup for subsequent
runtime work. It records each of the four sub-page compression/decompression
cycle spans, the whole-page span, per-CU throughput, target comparisons, encoded
payload ratio, sampled metrics, exact CU transaction/byte totals, geometry,
frequency, format name, source label, and code-object SHA-256.
`phase1_simt_wavefronts.json` retains the underlying per-wavefront counts,
instruction totals, issue/retirement timestamps and profile labels.

The measured platform has one shader array with four stock R9Nano CUs, a
1 GHz CU clock, and the normal cache/TLB/HBM path. No analytical rates drive
the measured completion times. CU spans run from first instruction issue to
final instruction retirement, include fetch/pipeline/memory stalls and the
fused sampler, and exclude driver enqueue and host verification copies.
The cycle count is `round((last-first)*1GHz)+1`. Per-CU GB/s divides original
bytes by the sum of each used CU's observed span; it is not the mean of four
wavefront rates sharing one CU.

Two geometries are reported explicitly:

- `LocalSize=256, CUs=1`: the required four-wavefront workgroup. A workgroup
  cannot spread across CUs; its measured whole-page time uses one CU.
- `LocalSize=64, CUs=4`: four independently dispatched one-wavefront workgroups
  process the same four contiguous sub-pages. This separately measures a 64 KB
  page on four CUs. The tests verify four distinct CU names rather than dividing
  the one-CU measurement by four.

`timing/cu/vectoraccess.go` provides an admitted-transaction hook. Tests verify
63 full 256-byte loads per owner plus one sampler line and three continuation
lines in the reference profiles, and 64 full output stores per decoder owner.
Adaptive GDeflate additionally reads 63 full blocks for its encoding pass,
retaining iteration zero across the histogram pass. Every full iteration makes
four aligned 64-byte requests. Encoded gather/scatter and header accesses are
counted too, but do not inherently span four cache lines. `GLC` and `SLC` are
checked on the decoded instruction and propagated both in `Info` and explicit
memory-request fields. The Phase 2 cache extension enforces non-allocating L1V
GLC reads and coherent, non-allocating L2 SLC misses. Dirty L2 hits still serve
current data without LRU promotion; streaming therefore does not imply every
request reaches HBM. Accordingly these are **CU-boundary traffic counts**,
not relabeled HBM-controller byte measurements. Read/write transaction byte
totals include the serviced 64-byte lines; `DirtyBytes` counts written payload
bytes. Driver copies, instruction fetches and scalar kernarg traffic are excluded.

Measured results are substantially slower than the earlier specification-target
table, particularly for byte-stream BDI and the deterministic LZ4 dictionary.
Correctness and traffic invariants pass; that does not validate the proposed
GB/s targets. Use the measured lookup for these kernels and formats. Retain the
original `phase1_codec_characterization.csv` as an explicitly target-derived
functional-reference report, not evidence of GPU performance. The standalone
sampler's actual instructions/memory latency also exceed the analytical 8-cycle
ballot proxy; it is never charged only eight cycles in the measured table.

## Optimization and measured-cost policy

The original kernels remain available as `SIMTReference`. `SIMTOptimized`
selects the variants in `kernels/optimized.clh`:

- Zero-Mask issues the next iteration's load after sampling completes, overlaps
  it with current-block compaction, coalesces bitmap/metric stores across lanes,
  and drains stores before publishing sizes. Profiling still loads only the
  first 64-byte line per owner; lookahead starts in the continuation phase.
- Aligned BDI uses a versioned 16-byte header, a collision-free DS permutation
  into dense lane order, and aligned packed dword stores. The extra three header
  bytes replace the original unaligned byte-store path. Padding is zero and
  independently checked by the Go decoder.
- BPC replaces each 32-ballot transpose with five butterfly shuffle stages.
  Its literal-plane format and sign-plane isolation are unchanged.
- Warp-LZ4 elects unique dictionary writers with a cooperative bitonic sort,
  uses actual u16 LDS entries, and exits match extension when no lane remains
  live. Highly repetitive data can still execute long match searches. This is
  the documented indexed-mini format, not an unrestricted whole-page LZ4 parser.

Raw-copy kernels use the same geometry, sampler and GLC/SLC qualifiers. Their
bytes are verified too. Optimized decoders retain explicit load dependency waits;
the optimization does not assume that all waits can be removed. Compilation and
validation also required `s_not_b64`, `v_cmp_ge_f32`, `ds_permute_b32`, and u16 LDS
reads/writes. The scalar popcount assembly helper now declares its SCC clobber.
Memory-free wait assembly avoids a ROCm 3.8 inline-assembly clause-bundling crash.
Instruction service weights were not adjusted to improve the results.

Run the reproducible experiments from `mgpusim/`:

```sh
go run ./compression/cmd/simt-characterize -mode all -out compression/results
go run ./compression/cmd/simt-characterize -mode codecs -local 64 -inputs compression/results -out compression/results/fourcu
go test -v ./compression/... -count=1 -timeout=30m
```

`results/phase1_all.csv` contains 72 isolated codec/copy cases, 16 occupancy
cases and four primitive probes. The occupancy sweep submits 1, 2, 4 and 8
workgroups per CU; reported peak and time-weighted mean residency come from
actual mapping/completion events. Batch throughput uses original bytes divided
by the measured dispatch span and number of used CUs. It is a finite-batch rate,
not an assumed asymptotic steady-state bandwidth. `results/fourcu/phase1_codecs.csv`
contains the 72 matching one-wavefront-workgroup cases. These are separate page
geometries, not a division of one team's latency by four. Primitive probes report
cycles and verified outputs, with no fictitious input-processing bandwidth.

Each case starts with a fresh 1-SA/4-CU R9Nano platform at 1 GHz. Its decoder
immediately follows its encoder, before verification copies. The explicit
`CalibrationProtocol` identifies this cold-launch/warm-decoder condition.
Inputs are frozen as six 64-KiB `.bin` files, including the initial crypto-random
page; subsequent runs reuse them. Rows include their SHA-256 and the code-object
SHA-256. The original pre-optimization measurements are preserved in `testdata/`.

In addition to CU traffic, `CompHBM*`/`DecompHBM*` count actual DRAM-controller
admissions during each driver launch interval. They include instruction/kernarg
misses and writebacks admitted then. Deferred writebacks outside that interval
are not attributed. Per-wave JSON files include opcode counts and summed
issue-to-retirement latencies. Those overlapping latency sums are diagnostic;
they are not an additive critical-path cycle stack. Silicon calibration still
requires hardware traces; the primitive probes independently exercise the model.

`results/phase1_interference.csv` measures a four-page foreground copy with
Zero-Mask background batches on separate command queues, in both queue-creation
orders. Positive residency intersections prove overlap on the same CUs. Both
outputs are checked. This is a foreground-copy proxy, not a prediction for every
application. Requesting too much background occupancy can significantly delay
foreground completion.

`ReadMeasuredLookup` and `ChooseMeasuredCodec` select from observed encode time,
framed transfer bytes, effective link bandwidth and observed decode time. They
require matching binary, protocol, profile, batch and geometry; target-derived
entries are ineligible. Genuine GDeflate measurements are now candidates. They retain raw bypass unless
the complete cost wins, and enforce deadline and foreground-delay budgets. No
unmeasured overlap is subtracted. Additional framing/staging cost is supplied
with `CompressionOverheadSeconds`. With active foreground work, unknown
interference costs reject compression. `ApplyCopyInterference` attaches the worst
queue-order penalty only for its matching sparse Zero-Mask/copy-proxy cases.

```sh
go run ./compression/cmd/simt-select -link-gbps 32
go run ./compression/cmd/simt-select -link-gbps 0.1
```

These are policy evaluations using measured kernel costs and a supplied link
bandwidth, not executed multi-GPU DMA transfers. The
[persistent transfer backend](../timing/compression/README.md) executes compiled
GPU workers with VRAM queues and a finite DMA hardware extension over the
cache/DRAM/PCIe path. It uses no calibrated codec service callbacks. The wider
Phase 3–4 policy is outside this Phase 1 package.

`FrameSIMTPage` provides the 64-byte header, four original-data CRC32s, and raw
fallback for every expanding sub-chunk. Its `SMP1` magic distinguishes optimized
GPU formats from the reference `CMP1` formats. `DecompressSIMTPage` validates the
container, and the CPU reference decoder rejects this different format. Framed
size never exceeds 65,600 bytes. GPU scratch candidates can expand before that
guard; host framing, CRC generation and fallback copying are not silently charged
as measured GPU work. Lookup candidates needing a fallback are excluded until
that route is measured. Other metadata/staging overhead must be budgeted before
claiming end-to-end speedup.

One earlier long-lived mixed-case sweep produced an intermittent high-occupancy
Zero-Mask round-trip mismatch. A complete rerun, an independent occupancy sweep,
and six repeated 32-wave-per-CU reference/optimized stress cases passed; the
cause remains unresolved. The accepted lookup uses isolated per-case platforms
and cannot certify arbitrary long-lived runtime state. The stress reproducer is
`TestSIMTHighOccupancyZero`. Race instrumentation of that large simulation hit a
10-minute timeout, so it is not reported as a race-detector pass.

## Genuine GDeflate and the borrow-mask fix

[`GDEFLATE.md`](GDEFLATE.md) records the raw-page format, fixed/adaptive encoder
profiles, global decode-history traffic, independent interoperability checks,
and reproduction commands. The instruction decoder previously declared
`v_subb_u32_e64` without its third operand. This dropped the explicit 64-bit
borrow mask and produced off-by-one canonical Huffman codes. Its `SRC2Width` is
now 64. An exact machine-code regression checks the aliased input/output scalar
pair, and 64-lane ALU tests cover low/high borrow bits and inactive lanes. Both
functional and timing execution share the corrected instruction metadata.
No instruction cycle weights were changed. Kernel hashes identify code objects;
recalibrate after changes to emulator or timing semantics as well.
