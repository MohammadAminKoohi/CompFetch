> [Larger scenarios](large-results/README.md): 24 verified protocol-v3 configurations,
> up to 16 MiB per stream, with raw/codec and prefetch comparisons plus an
> equal total-memory-budget oversubscription case.

> Current implementation work: [cost measurement and CRC optimization](../../docs/COMPRESSION_PREFETCH_IMPLEMENTATION.md).
> New protocol-v3 artifacts are in `cost-scan-results/`; earlier datasets below
> retain their original source seals. Compressed retention and the multi-page
> adaptive pipeline remain pending and are not represented by these results.

# Persistent GPU transfer experiments

This directory runs the instruction-executed backend: compiled gfx803 codec
workers, VRAM rings, finite DMA hardware and the normal cache/DRAM/PCIe path.
See the [execution audit](../../docs/PHYSICAL_EXECUTION_AUDIT.md) and
[results and measurement boundaries](physical-results/README.md).

The legacy service-credit engine and its demand/prefetch/co-run experiment
CLIs, calibrators, analyzers and invalid output datasets were deleted on
2026-10-30. The old result directories retain withdrawal notices only. There
is no opt-in switch or compatibility backend.

From `mgpusim/`:

```sh
go test ./benchmarks/phase2 -run TestPhysical -v -timeout 10m
for codec_id in 0 1 2 3 4 5; do
  go run ./cmd/physical-experiment -mode validate -codec "$codec_id"
done
go run ./cmd/physical-experiment -mode run
python3 benchmarks/phase2/analyze_physical.py
```

These are explicit-buffer peer-transfer tests on two discrete simulated GPUs.
They do not establish native oversubscription, demand-migration or application
speedups. The current DMA frontend is specified additional hardware, not stock
AMD SDMA. CPU reference codecs are used for correctness checking, not timed GPU
service. Compression remains experimental: the current sweep found wire-byte
savings but no faster transfer than raw DMA.

## GPU software demand scenarios

The new [scenario suite](scenario-results/README.md) adds executable GPU-managed
paging, bounded real frame reuse, severe link throttling, and matched streaming
and compute co-runs. Its GPU consumer creates demands and queue descriptors via
real memory instructions. It does not restore the deleted legacy runtime.

```sh
go run ./cmd/scenario-experiment
python3 benchmarks/phase2/analyze_scenarios.py
```

These results are separate from the earlier `physical-results` snapshot, whose
source seals predate the explicit-EXEC commit fix and streaming frontend. The
old analyzer correctly rejects it against newer source files; its hashes have
not been rewritten. New results report application microbenchmark and joint
completion time, not just transfer service time.

## Minimal stride prefetch

The [stride-prefetch suite](prefetch-results/README.md) implements one-page
lookahead in GPU software and compares all four raw/compressed × demand/prefetch
combinations. Its replaceable `stride_prediction` function uses only observed
addresses; all state and queue accesses are in modeled VRAM.

```sh
go run ./cmd/scenario-experiment -group stride
python3 benchmarks/phase2/analyze_prefetch.py
```

Protocol-v1 `scenario-results` are now historical snapshots. Fresh protocol-v2
demand baselines are collected with the new binary alongside prefetch-on cases;
the old source seals are preserved.
