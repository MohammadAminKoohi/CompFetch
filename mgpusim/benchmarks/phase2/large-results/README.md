# Larger instruction-executed paging experiments

This sweep uses the current protocol-v3 executable GPU codecs, optimized CRC,
shared helper CUs, and one-page stride prefetcher. It changes workload geometry
and peer-link rate, without changing codec timing weights or the GPU binaries.
The two modeled GPUs each have 16 CUs, 4 GiB HBM and 2 MiB L2. Source data is
immutable, destination pages are uncompressed, and paging is managed by the
executing GPU consumer. This is not native UVM or a full application workload.

## Cases

- 32 pages / 2 MiB: sparse memory stream at 16 GB/s, sparse stream with 8192
  useful dependent arithmetic rounds per demand at 16 GB/s, sparse memory
  stream at 0.25 GB/s, and stencil/BDI memory stream at 0.25 GB/s. Each has
  matched raw/codec and prefetch-off/on cases with two resident frames.
- 64 pages / 4 MiB: oversubscription at 0.25 GB/s, 80 demands, 8192 arithmetic
  rounds per demand. Trace is `0..63, 0..7, 0..7`. The allocator reserves all but
  17 x 64 KiB of GPU2's VRAM. Raw uses ten resident frames and codec uses two:
  both allocate exactly 1 MiB including their code, queues, profile buffers and
  scratch, plus the allocator's 64-KiB guard. Raw can exploit its lower runtime
  footprint. This is an equal total-budget comparison, not an equal frame count.
- 256 pages / 16 MiB: sparse demand-only stream at 0.25 GB/s, matched raw and
  Zero-Mask. It exercises 16 complete queue-ring traversals, with no larger DMA window
  or free staging buffers. Result and profiling arrays fit their real allocations.
- 32 pages / 2 MiB: frozen cryptographic-random demand-only stream at 0.25 GB/s,
  raw versus Zero-Mask raw fallback, as a negative control.

Only the 64-page case reserves most of physical VRAM. The other stream cases
have the full 4-GiB aperture available and use two frames as an explicit software
streaming buffer; a 16-MiB input alone does not oversubscribe 4 GiB of HBM.

The 0.25-GB/s cases impose a peer-link bandwidth cap; they do not model a
measured contention share on modern PCIe or NVLink. Every source page is based
on a frozen synthetic profile, with four distinct per-page/sub-chunk canaries.
Larger volume does not imply greater value diversity or a realistic application.

The address table bound was raised from 64 to 256 pages. Its 2048 bytes occupy
root offsets 0xc000..0xc7ff, safely before the trace at 0xd000. Maximum trace
length remains 256: 64 per-lane output words per access fill at most one 64-KiB
result allocation, and 32-byte timestamp records occupy at most 8192 bytes of
the separately allocated profile buffer. No GPU kernel was recompiled.

## Reproduce

From `mgpusim/`:

```
go test ./cmd/scenario-experiment ./benchmarks/phase2 -run 'TestLarge|TestScenarioLargeAddressTableBounds' -v
python3 benchmarks/phase2/run_large.py --workers 2
python3 benchmarks/phase2/analyze_large.py
```

The runner uses two isolated simulator processes by default; selected long
cases were also started ahead of the queue to use additional host cores.
Completed checkpoints are verified and reused rather than rerun. In all cases, all configurations
run a serial Akita engine. Host elapsed time is not the performance metric.
Each case checks application results, final resident bytes, transfer counts,
CRC/codec errors and timestamp ordering. JSON records retain input/code hashes
and the simulator source seal. The analyzer rejects stale or mixed revisions
and exports `comparisons.csv`, `costs.csv` and `summary.json` after all 24 cases
are present. Raw and codec application times include demand publication,
waiting, computation, queue accesses, polling and profile stores. Initial host
provisioning is outside that application ROI. Codec cases execute GPU CRC;
raw DMA has no software CRC.

Use complete application time to assess speedup. Fewer demand-issued requests
with prefetch do not mean fewer total transfers. The HBM counters cover requests
admitted during the ROI and exclude deferred dirty writebacks during validation.
The helper timestamp ring retains only the last 16 transferred pages.

These are single realizations. Small differences need repetitions before being
claimed as performance wins. Previous measurement folders describe different
source revisions and must not be mixed into this sweep's comparisons.

## Completed results (12 November 2026)

All 24 configurations passed; the analyzer validated 637 current source seals,
input/code hashes, counter invariants, profiling ring wrap and all timestamp
records. There are twelve matched raw/codec comparisons.

- Sparse 2-MiB stream at 250 MB/s: raw demand 12.594 ms, Zero-Mask demand
  9.854 ms (1.278x). Raw-prefetch 11.321 ms, Zero-Mask-prefetch 8.578 ms
  (1.320x versus raw-prefetch). Prefetch removes another 13.0% of codec time.
- Sparse 16-MiB demand-only stream at 250 MB/s: raw 100.659 ms, Zero-Mask
  78.659 ms (1.280x). All 256 page transfers and sixteen ring traversals verified.
- Equal-budget 4-MiB oversubscription, 80 accesses: raw demand 72.156 ms,
  codec demand 67.851 ms (1.063x). Raw-prefetch 50.670 ms, codec-prefetch
  51.014 ms; the 0.7% difference does not establish a win for either method.
  Raw transfers 72/73 pages without/with prefetch; codec transfers 80/81.
  With prefetch, each method sends one unused prediction; both are charged.
- Sparse 2-MiB memory stream at 16 GB/s: raw-prefetch 1.892 ms,
  codec-prefetch 5.886 ms. Increasing data volume alone does not remove codec
  service cost. Without prefetch: raw 1.959 ms, codec 7.157 ms.
- Sparse 2-MiB stream plus useful arithmetic at 16 GB/s: codec demand
  24.460 ms falls to 19.751 ms with prefetch; raw-prefetch is 19.195 ms.
  All 29 useful codec prefetches are on time, but raw still finishes sooner.
- Stencil 2-MiB stream at 250 MB/s: BDI demand 13.034 ms versus raw
  12.594 ms; BDI-prefetch 11.767 ms versus raw-prefetch 11.321 ms. Its 67.0%
  DMA-wire reduction is insufficient to offset processing cost in this case.
- Random 2-MiB stream at 250 MB/s: raw 12.594 ms, Zero-Mask fallback
  17.800 ms (41.3% longer), with zero DMA-wire savings.

Sparse streaming saves 76.19% of DMA wire bytes and about 74.0% of total declared
PCIe bytes. Equal-budget oversubscription saves about 73.5% of DMA wire bytes
because codec mode transfers more pages. DRAM-admitted ROI bytes increase
slightly; these results do not demonstrate local HBM traffic reduction.

The useful regime is high sparsity plus limited interconnect bandwidth, rather
than large size by itself. Prefetch hides the codec delay when independent work
exists, but must be compared against raw-prefetch as well. Retaining resident
pages uncompressed leaves the codec runtime with fewer usable frames under
capacity pressure. Adaptive admission, multi-page overlap and compressed local
retention remain unimplemented; no full-application speedup is claimed.

Validation commands completed: targeted Go geometry/comparison tests,
`go vet ./benchmarks/phase2 ./cmd/scenario-experiment`, three Python analyzer
unit checks, all 24 GPU execution scenarios, current-source artifact validation,
and `git diff --check`. The unrelated full repository suite and long standalone
codec cross-calibration were not repeated for this geometry-only change.
