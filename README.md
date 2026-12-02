# CompFetch + LIBRA Multi-GPU Simulator

A multi-GPU unified-memory and inline DMA compression research simulator built on **MGPUSim v3** and **Akita v3**, integrating **LIBRA** proactive page migration/prefetching with **CompFetch** multi-granularity compression (`Zero-Mask`, `BDI`, `LZ4`, `Adaptive`, plus physical `gfx803` persistent helper kernels).

---

## Key Reports & Results

| Document | Scope |
| :--- | :--- |
| [VALIDATED_BENCHMARK_DESIGN.md](VALIDATED_BENCHMARK_DESIGN.md) | Post-audit benchmark specification (4-tier `T0 -> T1 -> T2 -> T3` ablation ladder, hardware/link/codec profiles, invariants, YAML/JSON schema) |
| [VALIDATED_BENCHMARK_REPORT.md](VALIDATED_BENCHMARK_REPORT.md) | 134 validated Track A runs + 77 Track B physical GPU-codec runs: attribution separation, bandwidth crossover (`4–32 GB/s`), compressibility break-even, ASIC sizing, negative controls, and repeatability |
| [OPTIMAL_CONFIG_REPORT.md](OPTIMAL_CONFIG_REPORT.md) | 104 configuration-optimization runs: full-page `4,096 B` coalesced compression, flit-aware bypass gate, congestion-aware admission gate, real `gfx803` helper scaling (`4–16` waves & CU co-scheduling), and 4-GPU Cross-Root-Complex heavy vs. light evaluation |

### Optimal System Configuration Highlights
- **Track A (Inline PMC Hardware Codec + LIBRA):** `4,096 B` full-page coalesced block + `adaptive` codec + `FlitAwareGate = true` + `congestion-gated` (`min_pages = 4–8`) + `15 ns / >= Link_BW` codec pipeline.
  - **PCIe Wire Reduction:** **-90.6% to -97.7%** wire bytes, **-93.7% to -97.0%** PCIe flits (`0 ns` codec queue wait).
  - **DMA Migration Speedup:** **1.378x** vs `4 KB` uncompressed (**1.535x** vs stock `64 B`) at PCIe Gen 3 x16 (`16 GB/s`), **1.168x** at PCIe Gen 4 x16 (`32 GB/s`), up to **1.632x** at `4 GB/s`.
  - **End-to-End vs. RDMA (`T1`) at Real 16 GB/s PCIe:** **1.033x** on 4-GPU Cross-Root-Complex (`8` passes, locality `81.1% -> 99.4%`), **1.054x–1.081x** at `16–32` passes, with **0% regression** on light/negative controls.
- **Track B (Physical `gfx803` Persistent Software Helper Kernels):** **`16` persistent `wave64`s packed onto `4 CUs/GPU` (`4 waves/CU`, 6.25% of 64 CUs)** + `8–16` page (`512 KiB–1 MiB`) batches + `PollCycles = 64` -> **6.4x** throughput scaling (`0.378 -> 2.430 GB/s`) at **98.1%** of 16-CU speed while saving 75% of CUs.

---

## Repository Layout

| Directory | Contents |
| :--- | :--- |
| `mgpusim/` | GPU simulator, CompFetch codecs & persistent kernels (`compression/`), PMC (`timing/pagemigrationcontroller/`), physical DMA controller (`timing/compression/physical/`), LIBRA (`research/libra/`), and benchmark harnesses (`samples/libra-performance/`, `cmd/helper-sweep/`, `benchmarks/phase2/`) |
| `akita/` | Discrete-event simulation engine, DRAM, caches, VM/MMU/DemandVisibility, and rate-limited PCIe interconnect |
| `results/validated-benchmarks/` | Machine-readable `summary.json` and `results.csv` for the 134-run validated suite |
| `results/config-optimization/` | Machine-readable `summary.json` and `xrc4_p8.json` for the 104-run optimization & Cross-RC suite |
| `scripts/` | Parallel benchmark runners (`run_validated_benchmarks.py`, `run_config_optimization.py`) and legacy test-fixture restorer (`libra-test-fixtures.py`) |
| `docs/` | Paper concept (`PAPER_IDEA.md`) and simulator research guide (`research-guide/`) |
| `presentations/` | Compression tutorial Beamer/HTML deck and presenter study guide |
| `testdata/libra/` | Compact checksum-verified regression fixtures |

---

## Build, Test, and Reproduce

Requires **Go 1.20+** and **Python 3.9+**.

```sh
# 1. Restore compact legacy regression fixtures (gitignored local paths)
python3 scripts/libra-test-fixtures.py

# 2. Run unit & integration tests
go -C akita test ./...
go -C mgpusim test ./compression ./timing/pagemigrationcontroller ./samples/runner ./research/libra/...

# 3. Reproduce the validated benchmark suite & configuration optimization sweep
python3 scripts/run_validated_benchmarks.py
python3 scripts/run_config_optimization.py
```

Pinned upstream baseline: MGPUSim **v3.0.0** and Akita **v3.0.0-alpha.31**.
