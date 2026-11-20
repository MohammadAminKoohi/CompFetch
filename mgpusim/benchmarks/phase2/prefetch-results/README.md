# Minimal GPU stride-prefetch experiment

This suite compares **raw demand, raw stride-prefetch, compressed demand and
compressed stride-prefetch** on fresh versions of the same simulated platform.
It uses the existing physically mapped backend and executes actual gfx803
instructions. Earlier `scenario-results` records are historical protocol-v1
snapshots; their timings/hashes are not mixed into these protocol-v2 records.

## Measured outcome

All 20 configurations passed. The analyzer checked 628 matching source seals,
code objects and frozen inputs. Fresh matched results are:

- `stride-sparse-16`: codec demand **10.584 ms → 7.669 ms** with stride prefetch (27.5% less time). Raw-prefetch is 5.834 ms; codec-prefetch speedup against it is 0.761×.

- `stride-memory-16`: codec demand **6.259 ms → 6.046 ms** with stride prefetch (3.4% less time). Raw-prefetch is 1.508 ms; codec-prefetch speedup against it is 0.249×.

- `stride-stencil-16`: codec demand **11.156 ms → 8.241 ms** with stride prefetch (26.1% less time). Raw-prefetch is 5.834 ms; codec-prefetch speedup against it is 0.708×.

- `stride-sparse-0.025`: codec demand **26.145 ms → 23.227 ms** with stride prefetch (11.2% less time). Raw-prefetch is 38.583 ms; codec-prefetch speedup against it is 1.661×.

- `stride-oversub`: codec demand **31.714 ms → 21.215 ms** with stride prefetch (33.1% less time). Raw-prefetch is 17.467 ms; codec-prefetch speedup against it is 0.823×.


Prefetch reduces the codec path's time in all five comparisons. It does not
make compression preferable on the fast link: raw-prefetch still wins there.
At the extreme 25 MB/s throttle, compressed-prefetch beats raw-prefetch by
1.66× and saves another 11.2% relative to compressed demand migration.

All correct compressed prefetches were still late at their next readiness
check. They nevertheless hid part of the work: the codec cases with arithmetic
save about 0.58 ms per useful prefetch, calculated as the total latency
difference divided by useful prefetches; the memory-only case saves about
0.042 ms. This is an end-to-end derived figure, not an isolated stage-time
measurement. No additional pages or payload bytes were avoided.

Raw fast-link changes below one percent are not treated as established wins
from these single realizations. The 25 MB/s raw path improves by about 7% with
prefetch, which is why raw-prefetch is the relevant comparison for compression.

## The simple policy

`gpu/scenarios.cl:stride_prediction` is the replaceable policy function. It sees
only the current and previously observed demand page IDs. After **two matching
nonzero deltas** (three observed accesses), it predicts `current + stride`.
Negative strides are supported; zero strides and out-of-allocation predictions
are suppressed. The predictor never reads the next trace address. The loop's
known trip count suppresses a new prefetch on the final access.

Only one speculative page can be outstanding. Once the current demanded page
is ready, lane 0 publishes the predicted page through the existing remote
VRAM queues, targeting the other resident frame, **before** the wavefront
consumes the current page. That consumption and its optional arithmetic overlap
the asynchronous compression / transfer / decompression path. The current frame
is protected from replacement. A matching in-flight prefetch is waited for
without issuing a duplicate transfer.

For simplicity, the previous speculative request is drained before the next
lookup even after a wrong prediction. Incorrect prefetches therefore pay their
full real transfer/decode cost and can delay unrelated hits. This conservative
one-page mechanism can stay fixed while the predictor function is replaced;
more outstanding requests or cancellation would require additional buffer and
queue-lifetime work, not just a policy substitution.

## Physical storage and execution

No new hardware storage or host access callbacks were added. A 64-byte GPU
software state line at destination root `+0xe300` contains counters, pending
sequence/page, previous page, stride, confidence and FIFO victim. Tags at
`+0xe100` and prefetch flags at `+0xe200` use four bytes each per frame. For two
frames this is **80 bytes of software state** within the already allocated
64-KiB control page. Every access is a real coherent GLC load/store. The same
two 64-KiB resident frames are used with prefetch off and on; no free staging
frame is provided. No additional VRAM allocation is needed by this predictor.

Descriptors, doorbells and completion counters follow the existing finite DMA
frontend protocol. A next page is issued only after the previous destination
ready acknowledgement, so shared encoded/scratch slots cannot be overwritten
while old payloads are being read or decoded. Final speculative work drains
before the stop doorbell and validation. The frontend remains **33,120 bytes
SRAM per GPU**, with one in-flight page and four 16-KiB sub-chunks.

Codec, CRC, data movement, predictor lookups, queue publication, polling and
`s_sleep` are timed. Reference Go paging logic is only an after-ROI correctness
oracle. Source pages are immutable; this is software-managed read-only paging,
not native UVM, PTE migration or a stock AMD SDMA capability.

## Five matched four-way comparisons

Each comparison uses two discrete simulated GPUs, 16 CUs and 4 GiB HBM per GPU,
16 HBM/L2 partitions, and 2 MiB total L2. Compressed cases reserve four helper
CUs on each GPU. The foreground consumer occupies one real wavefront/CU.

- **Sparse, 16 GB/s:** eight 64-KiB pages, 8,192 dependent arithmetic rounds per
  page; Zero-Mask. This supplies independent useful work to overlap prefetch.
- **Sparse memory stream, 16 GB/s:** the same eight pages with zero additional
  arithmetic rounds, exposing the limited overlap in a memory-heavy consumer.
- **Stencil, 16 GB/s:** eight pages and 8,192 rounds; SIMT-BDI.
- **Sparse, 25 MB/s:** eight pages and 8,192 rounds; Zero-Mask. This is an extreme
  imposed peer-link throttle, not normal PCIe capability.
- **Oversubscribed sparse:** 20 backing pages (1.25 MiB), two resident frames,
  trace `0..19,0,1,2,3`, 8,192 rounds, 16 GB/s. The existing allocator reserves
  all but 1 MiB of destination VRAM. Prefetch does not enlarge the uncompressed
  resident cache. Codec destination allocation is 960 KiB plus the allocator's
  64-KiB aperture guard; prefetch uses the same allocation.

These are deliberately predictable stride streams. They measure an executable
simple policy's opportunity, not prediction accuracy on irregular applications.
Separate GPU tests exercise reversed streams, changed/incorrect strides, zero
strides, bounds, unused prefetches, and ring wrap beyond 16 transfers.

`ConsumerRounds` represents fixed useful dependent integer arithmetic, not an
inserted sleep or synthetic timing credit. The consumer always reads every
word of every requested page; both the per-lane answer and final resident-frame
bytes are verified. Raw DMA has no software CRC; compressed transfers execute
GPU CRC just as in the previous experiments.

## Reading the counters and timings

`ApplicationUS` spans first consumer instruction to last completion, including
training, lookup, publication, waits, computation, and final drain/stop work.
Provisioning and host verification are outside the ROI. Read `comparisons.csv`
for four absolute times and three relevant comparisons: prefetch vs demand
within each mode, and compressed-prefetch vs **raw-prefetch**.

`Misses` now means **demand-initiated fetches**. `Hits` includes a matching
prefetched page even when it is still arriving; it does not imply zero wait.
`PrefetchLate` counts correct predictions whose ready counter was incomplete
at the next access's readiness check. A late prefetch can still hide much of
the delay. Useful plus unused equals issued; total transferred pages equals
demand fetches plus issued prefetches. Fewer demand fetches alone are not a
performance improvement or a reduction in total migrations.

For these streams, prefetch-on issues five useful prefetches out of eight page
transfers, or eighteen out of twenty-four in oversubscription. Total transferred
pages, payload bytes, evictions and physical frame allocation match the
prefetch-off counterpart. Prefetch changes *when* the bytes move.

These are single simulation realizations; small differences are not statistically
established wins. Asynchronous host enqueueing can cause slight timing jitter.
The existing ROI/DRAM-writeback limitations apply: DRAM counters count admitted
requests during the ROI, excluding dirty writebacks deferred until validation.

## Reproduction and validation

From `mgpusim/`:

```sh
benchmarks/phase2/gpu/build.sh
go test ./emu ./timing/cu ./timing/compression/physical ./cmd/scenario-experiment
go test ./benchmarks/phase2 -run 'TestStride|TestScenario' -v -timeout 4m
go run ./cmd/scenario-experiment -group stride
python3 benchmarks/phase2/analyze_prefetch.py
```

Use `-case NAME` to run one configuration and `-out DIRECTORY` for a new source
revision. The analyzer accepts `--out DIRECTORY`. Current source, code-object
and frozen-input seals must match; stale checkpoints are rejected.

The compiler workaround is retained: the O2 IR pipeline executes, while optional
machine passes stop immediately before SI Fold Operands (`-opt-bisect-limit=537`
for this source). The script checks the expected first Fold pass number (538)
and rejects an enabled Fold pass. The consumer uses 34 VGPRs, 104 SGPRs, zero
LDS and zero private spills. All four modes use the same consumer binary; the
absolute timings still describe this prototype, not optimized production code.

Compilation exposed the existing VCC half-register aliases with natural width
(`RegCount=0`). Both emulator paths now accept that encoding and preserve the
opposite half on 32-bit writes; previous half-write masks were reversed.
Regressions cover both explicit and natural widths. No new free timing service
or legacy backend was introduced.

## Checks completed for this change

- GPU forward/reverse, wrong-stride, bounds and 20-page ring-wrap regressions
  passed; a wrong prediction transfers and validates an extra page and is
  counted unused. Standalone GPU checks also passed stride +2 and suppression
  of an already-resident predicted target.
- GPU Zero-Mask prefetch and unchanged demand-only raw/Zero-Mask frame reuse
  passed. CPU paging oracles cover six stride/bounds cases after the ROI.
- Full emulation, CU, physical-frontend and CLI package tests passed. Existing
  physical transfer/corruption/allocator regressions passed. All six data
  profiles passed functional Zero-Mask and SIMT-BDI GPU regression tests.
- `go vet` passed the changed packages; `git diff --check` passed. All 20
  measured configurations passed output, frame and counter checks, and the
  artifact analyzer validated the fresh four-way comparisons.
- The complete repository suite and long timing cross-calibration were not
  repeated for this change; full application/native UVM/silicon validation
  remains outside this microbenchmark.
