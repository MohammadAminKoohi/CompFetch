# Compression and prefetch implementation status

The approved design is being implemented in dependency order. This document
separates executable changes from work that remains. There is no new simulated
codec service, host-driven prediction, or uncharged compressed cache.

## Implemented: cost measurement and transfer-path optimization

- GCN3 `s_memtime` reads the 64-bit shader-core cycle counter through the scalar
  pipeline in both functional and timing execution. Decoder widths, register
  preparation/commit, and disassembly handle the destination pair. The timing
  path uses normal pipeline stages and generates no memory request. This is a
  model, not a silicon-calibrated clock-read latency.
- The consumer writes four clock samples for each demand into an allocated
  64-KiB VRAM profile buffer: acquisition begin, ready, consumption begin/end.
  All instructions and stores are charged. Acquisition includes lookup, demand
  publication, and any wait. The policy/publication interval includes profiling
  overhead. Consumption includes the actual loads and arithmetic. These are
  disjoint per-access intervals, not separately calibrated stage constants.
- Helpers optionally write beginning, transform end, and CRC end into a bounded
  64-record ring at root + 0xf000. Descriptors carry profiling flag bit 2.
  Records are keyed by transfer sequence, not demanded page ID. After 16 page
  transfers only the final ring contents remain. These records cannot be
  summed as nonoverlapping application time: the four CUs execute concurrently.
- All 64 consumer lanes participate in publication; the first 32 cooperatively
  construct each 128-byte descriptor. Descriptor stores finish before tail and
  doorbell publication. No per-word host callback builds commands.
- Zero-Mask, BDI, and BPC compute CRC from words already in registers on encode
  and decode. The generated library derives its decoder variants from the
  existing codec sources, preserving the standalone reference kernels.
- CRC accumulation advances each lane's running CRC by 256 bytes, then combines
  the 64 lanes once at the end of 16 KiB. The old method combined lanes on every
  256-byte iteration. LZ4/GDeflate still have a separate CRC pass, but use the
  cheaper final combine. Raw fallback retains its original integrity checks.
- Scenario helpers share CUs with foreground work by default, using ordinary
  register/LDS allocation. `DedicatedHelperCUs` retains exclusive reservation
  as an ablation. Four resident sleeping waves still occupy their resources.
- New experiments use `gpu-demand-paging-v3`. Historical source seals and results
  are preserved. The source-dependent compiler workaround now stops before SI
  Fold Operands pass 512; the build fails if that pass is unexpectedly enabled.

Profiling adds one 64-KiB destination allocation. The old 1-MiB aperture cannot
fit the codec experiment with that addition and its allocator guard. New CLI
oversubscription cases use 17 x 64 KiB available VRAM. They are not matched to
historical protocol-v2 measurements. Equal total-budget frame expansion belongs
with the subsequent cache experiment, and is not claimed here.

## Reproduce the current stage

From `mgpusim/`:

```
bash compression/kernels/build_persistent.sh
bash benchmarks/phase2/gpu/build.sh
go test ./compression ./emu ./insts ./timing/cu ./timing/compression/physical ./cmd/scenario-experiment
go test ./benchmarks/phase2 -run 'TestPhysical|TestScenario|TestStride' -v -timeout 12m
go run ./cmd/scenario-experiment -group cost
python3 benchmarks/phase2/analyze_costs.py
```

The six cost cases compare raw, shared-helper codec, and dedicated-helper codec
for sparse and stencil pages, with two compulsory page transfers. Fresh outputs
are `cost-scan-results/`; `cost-results/` is the earlier fused-CRC intermediate
snapshot. The analyzer checks all current source seals, code objects, input
hashes, and timestamp accounting before exporting CSV. Stale snapshots are
expected to reject newer source revisions. Main raw DMA has no software CRC;
compressed transfers retain GPU CRC. Do not describe this as CRC-matched timing.

## Remaining approved work — not implemented yet

1. Per-page completions, bounded one-to-four-page DMA window, independent buffer
   lifetimes, and serving resident hits without draining unrelated speculation.
2. GPU software compressed-page retention, 4-KiB extent allocation, pin/release,
   CLOCK replacement, local decode, and raw baseline use of the same total budget.
3. Online GPU cost estimates, timed cold probes, conservative codec admission,
   deadline-based decode scheduling, and feedback-controlled prefetch lookahead.
4. SpMV and tiled-GEMM integration, shared-link pressure, frozen migration-bound
   cohorts, cold/warm ablations, repeated measurements, and regression targets.

The existing one-page stride mechanism remains the only enabled prefetcher.
Native UVM, writable ownership, new codec hardware, and hardware validation are
outside this implementation stage. No broad application speedup is established.

## Measured current-stage results

Six protocol-v3 cost configurations passed frozen-input and source-seal checks.
The two-page, 16-GB/s cases produced these shared-helper results:

- Sparse Zero-Mask: 466.348 us, compared with 134.385 us raw. The intermediate
  fused-but-per-block-CRC build took 1279.665 us (63.6% reduction).
- Stencil BDI: 605.070 us, compared with 134.375 us raw. The intermediate build
  took 1385.308 us (56.3% reduction).
- Dedicated-helper ablations: 464.541 us Zero-Mask and 602.709 us BDI. No
  background work ran in these cases, so these are not compute-interference
  conclusions. Single realizations do not establish small differences.

The measured four-worker encoding/CRC spans averaged 82.223 us per page for
Zero-Mask and 127.856 us for BDI; decoding/CRC spans averaged 84.199 and
107.750 us. These exclude queueing outside worker execution. They are not sums
of simultaneous CU service and do not replace end-to-end application time.
Both codec paths still lose to raw at this link rate; no broad speedup is claimed.

Tests completed during this stage include all-five-codec physical smoke tests,
corrupted-payload rejection, an independent strided-CRC identity on all six data
profiles, all twelve light-codec/profile GPU round trips, raw and compressed
frame reuse, GPU prefetch/reverse/bounds/wrong-stride/ring-wrap, clock rollover
and register commit, and Akita's full suite (29 packages). The broad MGPUSim run passed
27 packages with `go test ./... -skip '^TestSIMTCrossCalibration$' -count=1
-timeout 12m`. The long standalone cross-calibration and optional external
GDeflate encoder oracle were not repeated. `go vet`, source-seal validation,
and `git diff --check` passed.
