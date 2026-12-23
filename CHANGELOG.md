# Changelog

All notable milestones in **MultiGpu-Simulator (`Unified CompFetch + LIBRA`)** are documented in chronological reverse order, grounded directly in repository commits and verified artifacts.

## [2026-12-23] — Literature Provenance, Curated Reference PDFs & 18-Slide Deck Clarity Upgrade

### Added
- **Curated Reference PDFs (`docs/references/`)**: Copied the **22 published peer-reviewed & preprint PDFs** (~20 MB total; excluding the 88 MB local `PAPERS/` archive and anonymous under-review submissions) whose ideas or baselines are implemented in the repository, indexed in [`docs/references/README.md`](docs/references/README.md) alongside root [`LIBRA.pdf`](LIBRA.pdf).
- **Source-Level Paper Provenance Comments** *(comments only — zero logic or `.hsaco` changes)*: Added standardized `Literature Provenance` header profiles referencing `docs/references/<file>.pdf` / `LIBRA.pdf` across:
  - Track A RTL: `hardware/sdma_filter/rtl/{sdma_bdi_enc,sdma_fp_shuffle,sdma_flit_gate,sdma_congestion_gate,sdma_filter_top}.v`.
  - Track A Simulator: `mgpusim/timing/pagemigrationcontroller/{sdma_filter,pmc,local_unpack}.go` and `mgpusim/research/libra/ppc/{coordinator,grit,compressed_pool}.go`.
  - Track B Codecs, Kernel Loaders & Ring: `mgpusim/compression/{fpshuffle,blocks,policy,persistent}.go`, `mgpusim/benchmarks/phase2/scenarios.go`, and `mgpusim/timing/compression/physical/{controller,stream}.go` *(placed in `persistent.go`/`scenarios.go` instead of `.cl` to preserve embedded SHA-256 parity with `.hsaco` binaries)*.

### Changed
- **Presentation Clarity Upgrade (`presentations/compfetch-micro27/`)**: Expanded from 16 to **18 slides** with two new interactive explainers:
  - **Slide 5 (*How We Choose the Codec Dynamically*):** Track A parallel 5-engine race (`sdma_filter_top.v`) + Track B 4-stage `adaptive_update()` runtime probe ladder (`Zero → BDI v2 → FP-Shuffle → Raw + Elastic Reclamation`, re-probing every 32 transfers).
  - **Slide 7 (*How Prefetching & LIBRA Hide Latency*):** Track A inline 3 ns SDMA + LIBRA `0.25× C_mig` hint timeline + interactive Track B `No Prefetch` (`comp-demand`) vs. `With Prefetch` (`StreamWindow=4`) swimlane toggle.
  - Updated `presenter_script.md`, `README.md`, and `docs/README.md` / root `README.md`.

---

## [2026-12-22] — Interactive Presentation, Yosys Synthesis, Docs & Git Sync

### Added
- **MICRO 2027 Interactive HTML5 Presentation (`presentations/compfetch-micro27/`)**:
  - `index.html`: Self-contained, offline-ready 16-slide deck with Nordic Slate dark theme & Soft Studio Paper light toggle, directional View Transitions, floating speaker notes drawer, 16-slide overview modal, and interactive explainers (4-pillar architecture map, 4-codec byte layout explorer, 2-bit PTE & 89-FF gate simulator, 3-mode HBM victim pool animator, live PCIe flit-boundary calculator, and `8/16/32 GB/s` Track A link switcher).
  - `presenter_script.md`: ~18-minute spoken conference script with timing budgets, interaction cues, transitions, and 6-question reviewer Q&A defense bank.
  - `README.md`: Quick-start guide and keyboard shortcuts.
- **Documentation & Explanation Suite**:
  - Updated root `README.md` with strictly separated Track A (`235/235`) and Track B (`77/77`) headline tables, Yosys synthesis metrics, complete artifact index, and full reproduction commands.
  - Added `CHANGELOG.md` and `docs/README.md` unified navigation hub.
  - Added `docs/COMPFETCH_EXPLAINED.md` (plain-English guide to the unified paper and honest disclosures) and `AGENT_HANDOFF.md`.
- **MICRO 2027 Manuscript & Architecture Board (`paper/`, root)**:
  - Complete 12-page LaTeX manuscript (`paper/main.pdf`, `paper/sections/*.tex`, `paper/references.bib`, `paper/generate_figures.py`, `paper/figures/`, `paper/build.sh`).
  - Editable Excalidraw v2 architecture board (`compfetch_sw_architecture.excalidraw.json`), rendered high-res preview (`compfetch_sw_architecture.png`), and generator script (`scripts/generate_compfetch_sw_diagram.py`).
- **Agentic Development Setup**:
  - `AGENTS.md`, `CLAUDE.md`, `mgpusim/AGENTS.md`, `akita/AGENTS.md`, `paper/AGENTS.md`, `docs/agent/*.md`, `.agents/skills/` (`build-gfx803-kernels`, `run-compfetch-eval`, `debug-mgpusim-hang`, `update-micro-paper`), and `.cursor/rules/`.
- **Tracked RTL Synthesis Log**:
  - Updated `.gitignore` to track `hardware/sdma_filter/results/yosys_synth.log` and `sim.log` while ignoring LaTeX build intermediates (`paper/*.aux`, `*.bbl`, `*.blg`, etc.).

### Changed
- **Real `Yosys 0.72+post` Hardware Synthesis (`hardware/sdma_filter/`)**:
  - Executed generic gate-level synthesis verifying **`0` SRAM/memory cells** in Track A's inline filter: **`42,486 GE`** encoder (`1,081` FFs), **`28,399 GE`** decoder (`514` FFs), **`70,885 GE`** bidirectional (`74,061 GE` w/ 256-bit CRC32 allowance).
  - Updated `hardware/sdma_filter/REPORT.md`, `results/micro27-tracka/REPORT.md`, `COMPFETCH_SW_PAPER_REPORT.md`, `docs/knowledge-base/micro27-rebuttal-matrix.md`, `docs/COMPFETCH_EXPLAINED.md`, `AGENT_HANDOFF.md`, and `paper/main.pdf` to replace earlier analytical estimates (`<0.0015%`) with Yosys-backed **`<0.0018%`** 7 nm literature-grounded scaling (incl. 2× SoC margin; NOT post-PnR silicon).

---

## [2026-12-22] — Unified `CompFetch-SDMA` (`235/235`) & Wave-Parallel `CompFetch-SW` (`77/77`)

Commits: `cdccd289`, `df1c5df9`, `82b1ae4f`, `7ad1e5f8`, `d98eef02`, `881c49e7`, `f5ab3d55`, `5e9040fc`, `9eb3c31a`

### Track A — Unified `CompFetch-SDMA`
- Added **Local HBM Compressed Victim Pool** (`512 B` extents, `16 B`/page metadata + `2` staging frames charged inside Equal-Total-VRAM quota), real synchronous `localMemPort` unpacks (`242.7–275.5 ns/op`, `0` PCIe B), and **Elastic Reclamation**.
- Added **Coupled 89-FF Congestion Gate** widened to **`1 ms / min_pages = 8`** on remote candidate evaluations, eliminating `W4a_filterbank_16k` regressions (`2.429×` vs. `T2`) and unblocking bandwidth-starved `XRC4_BF16_KV` (`4–8 GB/s`: `0 → 100–103` migrations, `2.055× / 1.624×` vs. `T2`).
- Added **GRIT** (HPCA '24) baseline, `0-SRAM` `BF16/FP16/FP32` exponent-byte-shuffle filter, strictly causal passive RDMA egress tap, and canonical **2-bit PTE feedback (`00/01/10/11`)** into `LIBRA`.
- Completed **235/235 verified runs** (`results/micro27-tracka/REPORT.md`): `O1` @ `16 GB/s` **`1.640×` vs. `T1` / `1.221×` vs. `GRIT` / `1.245×` vs. `LIBRA`** (**5/5** wins vs. both); `O1` @ `8 GB/s` **`1.919× / 1.298× / 1.317×`**; `M4` negative controls **`9/9 PASS`**.

### Track B — `CompFetch-SW` (`gfx803`)
- Upgraded consumer kernel (`scenarios.cl`) to wave-parallel `ballot`/`first`/`s_lshr_b64` (`66 → 62` VGPRs, `0 B` spills) with 16-wide scan MLP, `4 KiB`-extent Bimodal CLOCK `CompressedPool`, race-free `OCQ`/`IDQ` local HBM decode, Base-Implicit `bdi_v2`, Elastic Pool-to-Frame Reclamation, and rate-limited PCIe links (`4–32 GB/s`).
- Added 3 scaled high-oversubscription / switch-contended regimes; expanded suite to **77/77 verified isolated CLI runs** (`results/compfetch-sw/summary.json`): **9/9 positive wins** beating **both** `Raw-Demand` (`1.315×` geomean, up to `2.207×`) and `Raw-Prefetch` (`1.171×` geomean, up to `1.583×`), cutting **`94.25%–98.35%`** PCIe wire bytes (avg **`96.48%`**), and flipping Gen4 `oversub-llm-32g` positive (`1.009×`).

### Hardware RTL & Literature Knowledge Base
- Added pure Verilog-2001 RTL (`hardware/sdma_filter/rtl/`), `iverilog 13.0` testbench (`364/364` passed, `348/348` round-trip beats), `area_power_analysis.json`, and `docs/knowledge-base/micro27-rebuttal-matrix.md`.

---

## [2026-12-15] — 4-SIMD GPU Codecs & Pipelined DMA (`d21396ee`)
- Upgraded `persistent.cl` (`wg=256`, header-first split layout, register-only `ds_bpermute` prefix sums, `FLAG_SKIP_CRC`, `CodecFPShuffle`), achieving **`7.1×`** faster `Zero-Mask` (`175.3 → 24.86 µs`) and **`4.4×`** faster `BDI` (`222.5 → 50.71 µs`).
- Delivered initial 56-run Equal-Total-VRAM `CompFetch-SW` evaluation over the `33,120 B` indirect-length SDMA ring.

---

## [2026-12-02] — Validated Benchmarks & Optimal Config Phases (`b5e208ed` – `5a915fdb`)
- Published `VALIDATED_BENCHMARK_DESIGN.md`, `VALIDATED_BENCHMARK_REPORT.md` (`134` Track A runs exposing the $\text{TP}_{\text{codec}} \ge \text{Link\_BW}$ queueing cliff at `0.906×`), and `OPTIMAL_CONFIG_REPORT.md` (`104` runs establishing `4,096 B` full-page coalescing, flit-aware bypass gate, congestion gating, and `16`-wave / `4`-CU helper scaling).
- Removed obsolete legacy LIBRA phase artifacts and added Phase 1 compression tutorial presentation (`presentations/compression/`).

---

## [2026-11-20 – 2026-11-21] — Initial CompFetch + LIBRA Integration (`f85323d6` – `e2ea13ef`)
- Implemented `SIMT` and `GDeflate` codecs, merged `LIBRA` branch (`e06fe0af`), integrated CompFetch into PMC/migration/prefetch pipelines (`c8cad2e3`), fixed TLP wire framing & finite PMC codec latency accounting (`625ce36c`), and added initial multi-GPU real-world benchmark suite (`e2ea13ef`).
