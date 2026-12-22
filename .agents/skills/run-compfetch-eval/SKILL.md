---
name: run-compfetch-eval
description: >-
  Use this skill when running Track B (CompFetch-SW 56-run equal-VRAM) or
  Track A (CompFetch-SDMA / LIBRA) benchmark suites, ablations, or single-case
  evaluations and verifying invariants in MultiGpu-Simulator.
---

# Run CompFetch Evaluations (Track B & Track A)

Keep Track B (100% instruction-executed `gfx803`) and Track A (inline `pmc.go` model) strictly separated in all runs and reports.

## Track B — `CompFetch-SW` (Isolated CLI Processes)

Always run multi-case sweeps via isolated CLI invocations to avoid the pre-existing `driver/api.go:360` sequential `DrainCommandQueue` hang.

1. **Single case sanity check**:
   ```sh
   go -C mgpusim run ./cmd/compfetch-sw-eval -help
   ```
2. **Full 56-run equal-total-VRAM suite (8 cases × 7 variants)**:
   ```sh
   python3 scripts/run_compfetch_sw_eval.py --workers 4 --timeout 360
   ```
3. **Invariant verification & summary generation**:
   ```sh
   python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
   ```
   Confirm:
   - `56/56` runs report `Verified == true` (`0` failures, `0` timeouts).
   - Every run satisfies `DestinationAllocatedVRAM <= EqualVRAMBudget` (`AvailableVRAM`).
   - Summary written to [results/compfetch-sw/summary.csv](../../../results/compfetch-sw/summary.csv).

## Track A — `CompFetch-SDMA` + `LIBRA`

1. **Restore legacy regression fixtures (if missing)**:
   ```sh
   python3 scripts/libra-test-fixtures.py
   ```
2. **Run the 134-run validated suite (4-tier `T0 -> T1 -> T2 -> T3` ladder)**:
   ```sh
   python3 scripts/run_validated_benchmarks.py
   ```
   Output: `results/validated-benchmarks/`.
3. **Run the 104-run config optimization & 4-GPU Cross-RC suite**:
   ```sh
   python3 scripts/run_config_optimization.py
   ```
   Output: `results/config-optimization/`.

## Reporting Checklist

- Never compare Track A DMA times directly as if they were Track B GPU-SW times.
- Always report `T0 -> T1` (RDMA replay-storm elimination) separately from `T2 -> T3` (compression/prefetch).
- Do not commit raw `results/**/*.jsonl` dumps (keep them gitignored).
