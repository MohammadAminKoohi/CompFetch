# Unified CompFetch (`CompFetch-SDMA` + `CompFetch-SW`) — Multi-GPU Simulator

A multi-GPU unified-memory, prefetching, compression, and compressed-retention research simulator built on **MGPUSim v3.0.0** (`mgpusim/`) and **Akita v3.0.0-alpha.31** (`akita/`), targeting **MICRO 2027**.

Unified CompFetch breaks both the **interconnect bandwidth wall** (`>512 GB/s` local HBM vs. `4–32 GB/s` PCIe Gen3/Gen4) and the **VRAM capacity wall** (`200%–253%` oversubscription) across two **strictly separated** minimal-hardware deployment tracks:

1. **Track A — Unified `CompFetch-SDMA` + `LIBRA` (Hardware-Timed Inline Model, `235/235` verified runs)**
   - **0-SRAM stateless inline SDMA filter** (`II=1`, `32 GB/s @ 1 GHz`, `3-cycle` enc / `2-cycle` dec, `4,096 B` full-page coalescing, `FlitAwareGate`, `Zero-Mask + BDI + BF16/FP16/FP32` exponent-byte-plane shuffle).
   - **Coupled 89-FF Congestion Gate (`1 ms / min_pages = 8` on remote candidate evaluations)** + strictly causal passive RDMA egress tap populating canonical **2-bit PTE compressibility hints (`00/01/10/11`)** into `LIBRA`.
   - **Local HBM Compressed Victim Pool + Elastic Reclamation** (`512 B` extents, `16 B`/page metadata + `2` staging frames charged inside Equal-Total-VRAM quota, real synchronous `localMemPort` unpack timing of `242.7–275.5 ns/op`, `0` PCIe bytes on local unpack).
2. **Track B — `CompFetch-SW` (Zero-Codec-ASIC GPU Software, `77/77` verified 100% `gfx803` runs)**
   - 100% instruction-executed `gfx803` GCN3 persistent codecs (`persistent.hsaco`, 4-SIMD `wg=256`, header-first layout, register-only `ds_bpermute` prefix sums, Base-Implicit `bdi_v2`, register-only `CodecFPShuffle`, `FLAG_SKIP_CRC`, `<256 B` early fallback) and wave-parallel consumer (`scenarios.hsaco`, `62` VGPRs, `0 B` spills).
   - Minimal hardware frontend: **`33,120 B` SRAM** indirect-length SDMA ring (`StreamWindow=4`, demand-first `HighPrio`, `0xe008` congestion register), **zero codec ASIC**, and **zero CU/L1/L2/MMU/TLB/ISA changes**.
   - **Strict Equal-Total-VRAM fairness**: every byte allocated by `CompFetch-SW` (`.hsaco`, queues, scratch, root page, `CompressedPool`) is matched by extra uncompressed frames for raw baselines (`0` violations).

> **Integrity Rule:** Track A and Track B numbers are **never** mixed across tables, charts, or claims. All `results/micro27-tracka/` and `results/compfetch-sw/` metrics are reproduced from verified simulator outputs; generic gate counts are synthesized by **Yosys 0.72+post**, while 7 nm die-area/power percentages are explicitly labeled **literature-grounded scaling estimates (not post-PnR silicon)**.

---

## Headline Verified Results

### Track A — Unified `CompFetch-SDMA` (`235/235` Verified Runs, `0` VRAM Violations)

Full report: [results/micro27-tracka/REPORT.md](results/micro27-tracka/REPORT.md) · Machine-readable: [results/micro27-tracka/summary.json](results/micro27-tracka/summary.json)

| Scope | PCIe Link | vs. `T1` RDMA | vs. `GRIT` (HPCA '24) | vs. `T2` LIBRA (ISCA '26) | Avg Wire Saved |
| :--- | :---: | :---: | :---: | :---: | :---: |
| **`O1` Oversubscribed (5 workloads, 200%–239%)** | `8 GB/s` | **1.919×** | **1.298×** | **1.317×** | `31.5%` |
| **`O1` Oversubscribed (5 workloads, 200%–239%)** | `16 GB/s` (Gen3 x16) | **1.640×** | **1.221×** | **1.245×** | `26.8%` |
| **`O1` Oversubscribed (5 workloads, 200%–239%)** | `32 GB/s` (Gen4 x16) | **1.254×** | **1.041×** | **1.039×** | `40.4%` |
| **`X1` 4-GPU Cross-RC (2 workloads, 128 pages)** | `4 GB/s` | **2.214×** | `0.983×` | **1.471×** | `66.0%` |
| **`X1` 4-GPU Cross-RC (2 workloads, 128 pages)** | `8 GB/s` | **1.697×** | `0.968×` | **1.298×** | `67.0%` |
| **`X1` 4-GPU Cross-RC (2 workloads, 128 pages)** | `16 GB/s` | **1.184×** | **1.016×** | **1.019×** | `64.3%` |
| **`X1` 4-GPU Cross-RC (2 workloads, 128 pages)** | `32 GB/s` | `0.785×` | **1.023×** | `0.987×` | `62.0%` |
| **Combined `O1+X1` (7 workloads)** | `8 / 16 / 32 GB/s` | **1.853× / 1.494× / 1.097×** | **1.194× / 1.158× / 1.036×** | **1.312× / 1.176× / 1.024×** | `41.6% / 37.5% / 46.6%` |

- **`O1` Highlight (`16 GB/s`):** Beats **both** `GRIT` and `LIBRA` on **5/5** workloads (up to `1.384×` vs. `T2` on `Oversub_LLMKV_BF16`, `1.320×` vs. `GRIT` on `Oversub_CSR_SpMV`). Honest crossover at `32 GB/s`: `Oversub_Stencil2D` = `0.907×` vs. `GRIT` / `0.948×` vs. `T2`.
- **`A1` Progressive Ablation:** `T3-WireOnly` yields `0.982×–1.041×` vs. `T2`; `+2-Bit PTE` unlocks **`1.643×–2.055×`** on starved `XRC4_BF16_KV` (`4–8 GB/s`, `0 → 100–103` migrations); `+HBM Victim Pool` delivers **`1.065×–1.384×`** on oversubscribed `O1`.
- **`M1` Classic `W1–W7` (`16 GB/s`):** `W4a_filterbank_16k` **`2.429×`** vs. `T2` / **`1.191×`** vs. `GRIT` (`80.0%` wire saved); `W7` Transpose **`37.7×`** faster than thrashing `GRIT` (`85.0 µs` vs. `3,202.6 µs`).
- **`M3` Stateless Codec (`8 GB/s`):** `zero`/`bdi`/`lz4` save **`0.0%`** on dense `bf16-kv`/`fp32-kv`/`fp16-kv`, whereas our `0-SRAM` `stateless` exponent-byte-shuffle saves **`26.9%`** (`bf16-kv`), **`60.0%`** (`bf16-kv-sparse`), **`52.8%`** (`fp32-kv`), **`43.8%`** (`fp16-kv`), **`61.4%`** (`gradient`), **`93.3%`** (`block-sparse`), and **`0.0%`** expansion (`adversarial`).
- **`M4` Negative Controls (9/9 PASS):** `N1`/`N3` **`+0.0000%`**, `N2_W1`/`N2_LLMKV` **`≤ +0.0022%`**, and `N2_Oversub_Adversarial` **`-0.0176%` (`8G`) / `-1.4206%` (`16G`) / `+0.1917%` (`32G`)** (`0c/64u`, `0 B` metadata, `0` staging, `0` unpacks).
- **Two Physical Laws:** (1) $\text{TP}_{\text{codec}} \ge \text{Link\_BW}$ (`8 GB/s` inline codec on `16 GB/s` link collapses to **`0.906×`**, `209.7 µs` wait); (2) `4,096 B` full-page coalescing + `FlitAwareGate` eliminates the `64 B` cliff (`0.969×`), cutting flits **`-97.0%`**, wire **`-97.7%`**, and wait to **`0 ns`**.

### Track B — Zero-Codec-ASIC `CompFetch-SW` (`77/77` Verified `gfx803` Runs, `0` Violations)

Full report: [COMPFETCH_SW_PAPER_REPORT.md](COMPFETCH_SW_PAPER_REPORT.md) · Machine-readable: [results/compfetch-sw/summary.json](results/compfetch-sw/summary.json)

| Metric | Value | Notes |
| :--- | :---: | :--- |
| **Positive Cases Beating Both Raw Baselines** | **9 / 9** | `11` total cases (`9` positive + `2` negative controls) × `7` isolated CLI variants |
| **Geomean Speedup vs. `Raw-Demand`** | **1.315×** | Up to **`2.207×`** (`contended-spmv-4g`), **`1.535×`** (`contended-stencil-8g`), **`1.331×`** (`oversub-spmv-heavy-16g`, 253%) |
| **Geomean Speedup vs. `Raw-Prefetch`** | **1.171×** | Up to **`1.583×`** (`contended-spmv-4g`); Gen4 `oversub-llm-32g` = **`1.009× / 1.006×`** |
| **PCIe Wire Reduction (9 Positive Cases)** | **94.25%–98.35%** | Average **`96.48%`** (up to `60.8×` fewer bytes) via `105–224` local HBM decodes (`0` PCIe B) |
| **4-SIMD Codec Latency (`persistent.hsaco`)** | **`24.86 / 50.71 / 58.70 µs`** | `Zero-Mask` (**7.1×** vs `175.3 µs`), `BDI v2` (**4.4×** vs `222.5 µs`), `FP-Shuffle` |
| **`CodecFPShuffle` LLM-KV Ablation (`4 GB/s`)** | **`1.667× / 1.786×`** | vs. `Zero-Mask` / `BDI` (`-94.3%` to `-95.0%` wire; `107` vs `0` pool hits) |
| **Negative Controls (`16 GB/s`)** | Honest reporting | `neg-random-16g`: **`-0.48%`** wire Δ (`0.946× / 0.913×`); `neg-irregular-16g`: **`0/0/0`** wasted prefetches, `88.75%` wire saved (`0.676× / 0.695×`) |

### Hardware RTL Verification & `Yosys 0.72+post` Synthesis

Full report: [hardware/sdma_filter/REPORT.md](hardware/sdma_filter/REPORT.md) · Log: [hardware/sdma_filter/results/yosys_synth.log](hardware/sdma_filter/results/yosys_synth.log)

| Block | Verification Tier | Size / Gates | 7 nm Scaling Area (`520–750 mm²`)* | % Die* |
| :--- | :--- | :---: | :---: | :---: |
| Track A Encoder (`sdma_filter_top`, 3c) | `Yosys 0.72+post` (`0` mem) | `42,486 GE` (`1,081` FFs) | `0.00170–0.00255 mm²` | `0.00023%–0.00049%` |
| Track A Decoder (`sdma_decoder_top`, 2c) | `Yosys 0.72+post` (`0` mem) | `28,399 GE` (`514` FFs) | `0.00114–0.00170 mm²` | `0.00015%–0.00033%` |
| Track A Bidir + 256-bit CRC32 allowance | `Yosys` + analytical CRC | `74,061 GE` (`0` SRAM) | `0.00296–0.00444 mm²` | `0.00039%–0.00085%` |
| *Track A × 2× SoC Margin (DFT/skid/hdr)* | *Conservative margin* | *`~148.1 kGE`* | *`0.00592–0.00889 mm²`* | ***`<0.0018%`*** |
| Track B SDMA Ring (`Streaming=true`) | Exact (`controller.go`) | `33,120 B` SRAM | `0.01033–0.01484 mm²` | `0.00138%–0.00285%` |
| Combined Max (+ optional `4 KiB` SRAM) | Combined upper bound | `37.2 KB + 74.1 kGE` | `0.01457–0.02112 mm²` | `0.00194%–0.00406%` |

*\*`iverilog 13.0` + `vvp`: **`364/364`** assertions PASS (`348/348` round-trip beats). Gate counts and `0` SRAM cells are **Yosys-synthesized**; 7 nm area and power (`3.18–12.89 mW @ 1 GHz, 0.75 V`) are **literature-grounded scaling estimates, NOT signed-off post-PnR silicon**.*

---

## Documentation, Paper & Presentation Index

| Resource | Description |
| :--- | :--- |
| [CHANGELOG.md](CHANGELOG.md) | Chronological milestone & release history |
| [docs/README.md](docs/README.md) | Unified documentation navigation hub |
| [docs/COMPFETCH_EXPLAINED.md](docs/COMPFETCH_EXPLAINED.md) | Plain-English walkthrough of the unified idea, mechanisms, and honest disclosures |
| [paper/main.pdf](paper/main.pdf) | MICRO 2027 LaTeX manuscript (12 pages, generated figures & bibliography) |
| [presentations/compfetch-micro27/index.html](presentations/compfetch-micro27/index.html) | Interactive 18-slide HTML5 presentation (offline-ready, dark/light themes, dynamic codec chooser & latency-hiding timelines) |
| [presentations/compfetch-micro27/presenter_script.md](presentations/compfetch-micro27/presenter_script.md) | Companion ~20-min speaker script with timing, interaction cues, and Q&A defenses |
| [compfetch_sw_architecture.png](compfetch_sw_architecture.png) | High-res `CompFetch-SW` architecture board ([editable Excalidraw v2](compfetch_sw_architecture.excalidraw.json)) |
| [results/micro27-tracka/REPORT.md](results/micro27-tracka/REPORT.md) | Track A 235-run evaluation report (`O1`, `X1`, `A1`, `M1`, `M3`, `M4`) |
| [COMPFETCH_SW_PAPER_REPORT.md](COMPFETCH_SW_PAPER_REPORT.md) | Track B 77-run Equal-Total-VRAM report & `CodecFPShuffle` ablation |
| [hardware/sdma_filter/REPORT.md](hardware/sdma_filter/REPORT.md) | Verilog-2001 RTL, `iverilog 13.0` simulation & `Yosys 0.72+post` synthesis report |
| [VALIDATED_BENCHMARK_REPORT.md](VALIDATED_BENCHMARK_REPORT.md) | Prior 134-run Track A validation & attribution audit |
| [OPTIMAL_CONFIG_REPORT.md](OPTIMAL_CONFIG_REPORT.md) | Prior 104-run optimization & Cross-RC sweep |
| [AGENT_HANDOFF.md](AGENT_HANDOFF.md) | Current repository handoff status & benchmark summary |
| [AGENTS.md](AGENTS.md) | Agent rules, invariants, task-to-doc routing, and workspace skills (`.agents/skills/`) |
| [docs/references/README.md](docs/references/README.md) | **22 curated published PDFs** (+ root [LIBRA.pdf](LIBRA.pdf)) mapped to code-level provenance comments |
| [docs/knowledge-base/README.md](docs/knowledge-base/README.md) | Literature synthesis (CABA, CODAG, LIBRA, GRIT, etc.) & [rebuttal matrix](docs/knowledge-base/micro27-rebuttal-matrix.md) |
| [docs/research-guide/README.md](docs/research-guide/README.md) | Deep MGPUSim v3 / Akita v3 internals guide & source atlases |

---

## Repository Layout

| Directory | Contents |
| :--- | :--- |
| `mgpusim/` | GPU simulator, CompFetch codecs & persistent kernels (`compression/`), PMC (`timing/pagemigrationcontroller/`), physical SDMA ring (`timing/compression/physical/`), LIBRA (`research/libra/`), and Phase 2 / Track A runners |
| `akita/` | Discrete-event simulation engine, DRAM, caches, VM/MMU/DemandVisibility, and rate-limited PCIe interconnect |
| `hardware/sdma_filter/` | Synthesizable Verilog-2001 RTL (`rtl/`), testbench (`tb/`), `iverilog` & `Yosys` scripts (`synth/`), and logs (`results/`) |
| `results/` | Curated machine-readable CSV/JSON summaries (`micro27-tracka/`, `compfetch-sw/`, `validated-benchmarks/`, `config-optimization/`) |
| `paper/` | MICRO 2027 LaTeX manuscript, `generate_figures.py`, `figures/`, `references.bib`, and `build.sh` |
| `presentations/` | Interactive MICRO 2027 HTML5 deck (`compfetch-micro27/`) and earlier compression tutorial (`compression/`) |
| `scripts/` | Evaluation suites, Excalidraw generator (`generate_compfetch_sw_diagram.py`), and fixture restorer |
| `docs/` | Explanations, agent maps (`agent/`), literature KB (`knowledge-base/`), and internals guide (`research-guide/`) |
| `.agents/` / `.cursor/` | Repo-local skills (`build-gfx803-kernels`, `run-compfetch-eval`, `debug-mgpusim-hang`, `update-micro-paper`) & rules |
| `testdata/libra/` | Compact checksum-verified regression fixtures |

---

## Build, Test, and Reproduce

Requires **Go 1.20+** and **Python 3.9+** (`Docker Desktop` for `.cl → .hsaco` rebuilds; `iverilog` + `yosys` for RTL; `tectonic` for paper PDF).

```sh
# 1. Restore compact legacy regression fixtures (gitignored local paths)
python3 scripts/libra-test-fixtures.py

# 2. Run fast unit tests & targeted vet
go -C akita test ./...
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2

# 3. Rebuild gfx803 OpenCL kernels (Docker + rocm/dev-ubuntu-20.04:3.8)
bash mgpusim/compression/kernels/build_persistent.sh
bash mgpusim/benchmarks/phase2/gpu/build.sh

# 4. Run evaluation suites (isolated CLI processes)
python3 scripts/run_compfetch_sw_eval.py --workers 4 --timeout 360
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
python3 scripts/run_validated_benchmarks.py
python3 scripts/run_config_optimization.py

# 5. Verify RTL simulation, area/power analysis & Yosys synthesis
bash hardware/sdma_filter/synth/run_sim.sh
python3 hardware/sdma_filter/synth/analyze_area_power.py
bash hardware/sdma_filter/synth/run_yosys.sh

# 6. Rebuild MICRO 2027 figures & PDF (tectonic)
bash paper/build.sh
```

> **Note:** Do **not** delete [TEST_INFRA.md](TEST_INFRA.md) (`mgpusim/tests/e2e/tier1_features_test.go` uses it to locate the repo root), and never commit `PAPERS/` or raw `results/**/*.jsonl` dumps.

Pinned upstream baseline: **MGPUSim v3.0.0** and **Akita v3.0.0-alpha.31**.
