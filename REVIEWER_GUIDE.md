# Reviewer Guide — CompFetch (MICRO 2027 Artifact & Codebase Entrypoint)

Welcome. This document is the **single authoritative entrypoint** for reviewing the CompFetch repository (multi-GPU unified-memory prefetching + inline compression built on **MGPUSim v3.0.0** and local **Akita v3.0.0-alpha.31**, targeting **MICRO 2027**).

---

## 1. Quick Start & Orientation

```sh
git clone https://github.com/MohammadAminKoohi/CompFetch.git
cd CompFetch
git checkout main
```

- **Repository layout**: Single root git index tracking `akita/`, `mgpusim/`, `hardware/`, `scripts/`, `results/`, `docs/`, and `paper/` directly. (`mgpusim/` links local Akita via `replace github.com/sarchlab/akita/v3 => ../akita` in `mgpusim/go.mod`.)
- **Protected invariant**: **Do NOT delete `TEST_INFRA.md`** — `mgpusim/tests/e2e/tier1_features_test.go` uses it to locate the repository root.
- **Untracked local archive**: `PAPERS/` (88 MB) is intentionally gitignored; the curated 22 reference PDFs tracked in-repo live under [`docs/references/`](docs/references/).
- **Pre-existing caveat**: Use the targeted `go vet` package list in Section 5 rather than `go vet ./...`, because untouched upstream `mgpusim/samples/libra-performance/dma_lifecycle_test.go:37` fails to compile.

### Strict Track Separation (Never Mix Numbers)

This repository contains **two strictly separated research tracks**. Never combine Track A and Track B numbers in the same table, speedup claim, or hardware budget:

| Track | Role in Paper | Hardware Model | Authoritative Artifact |
| :--- | :--- | :--- | :--- |
| **Track A — `CompFetch-SDMA` + `LIBRA` (Stage 2B)** | **Primary MICRO 2027 solution** | `0`-SRAM inline stateless SDMA filter + Stage 2 control FFs (`~74,945 GE` total, `0` CU/L1/L2/MMU/ISA changes) | [`results/micro27-tracka/REPORT.md`](results/micro27-tracka/REPORT.md) (`350/350`), [`results/micro27-tracka/results.csv`](results/micro27-tracka/results.csv), [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md) |
| **Track B — `CompFetch-SW`** | **Zero-codec-ASIC limit study / motivation** | 100% instruction-executed `gfx803` GCN3 kernels + `33,120 B` SDMA ring SRAM (`0` codec/CRC ASIC) | [`results/compfetch-sw/summary.csv`](results/compfetch-sw/summary.csv) (`105/105`) |

### Authoritative Ground Truth vs. Stale Documentation

> **Important disclosure for reviewers**: The simulator code, RTL synthesis, and benchmark result files listed on the left were finalized **after** the manuscript draft and several overview markdowns. Do **not** evaluate the project based on the stale pre-Stage-2B docs on the right.

| Status | Files | Notes |
| :--- | :--- | :--- |
| **AUTHORITATIVE (Current)** | [`results/micro27-tracka/REPORT.md`](results/micro27-tracka/REPORT.md), [`results/micro27-tracka/results.csv`](results/micro27-tracka/results.csv), [`results/micro27-tracka/summary.json`](results/micro27-tracka/summary.json) | Final **350/350** Track A Stage 2B runs (`ok=True`, `correct=True`, `0` phantom DRAM, `0` CRC errors) |
| **AUTHORITATIVE (Current)** | [`results/compfetch-sw/summary.csv`](results/compfetch-sw/summary.csv), [`results/compfetch-sw/summary.json`](results/compfetch-sw/summary.json) | Final **105/105** Track B runs (`15` cases × `7` variants, fair Bimodal CLOCK raw baseline) |
| **AUTHORITATIVE (Current)** | [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md), [`hardware/sdma_filter/results/yosys_synth.log`](hardware/sdma_filter/results/yosys_synth.log), [`hardware/sdma_filter/results/sim.log`](hardware/sdma_filter/results/sim.log) | **Yosys 0.72+post** gate synthesis (`70,885 GE`, `0` SRAM) + **364/364** `iverilog` sim |
| **AUTHORITATIVE (Current)** | `akita/`, `mgpusim/`, `hardware/sdma_filter/rtl/`, `scripts/run_micro27_tracka.py` | Actual implemented behavior |
| **STALE (Pre-Stage-2B)** | [`paper/main.tex`](paper/main.tex), [`paper/main.pdf`](paper/main.pdf), [`paper/generate_figures.py`](paper/generate_figures.py) | Still contain pre-Stage-2B numbers (`235/235`, functional `"backing slots"`, old `243–276 ns` unpack, `74,061 GE` missing `+136 FFs`, `1 ms / min_pages=8`, missing `T2_Batch` & `OX1`, old Track B `77/77`) |
| **STALE (Pre-Stage-2B)** | [`README.md`](README.md), [`AGENT_HANDOFF.md`](AGENT_HANDOFF.md), [`COMPFETCH_SW_PAPER_REPORT.md`](COMPFETCH_SW_PAPER_REPORT.md), [`docs/knowledge-base/micro27-rebuttal-matrix.md`](docs/knowledge-base/micro27-rebuttal-matrix.md) | Useful for historical context & narrative, but numbers predate Stage 2B finalization |

---

## 2. Proposed Solution & Hardware Architecture

### 2.1 Track A — `CompFetch-SDMA` + `LIBRA` (Stage 2B, Primary Solution)

CompFetch-SDMA couples LIBRA's stride/visibility-based page prefetching with a tiny, **`0`-SRAM stateless inline filter** sitting inside the System DMA (SDMA) / Page Migration Controller (PMC) datapath — requiring **zero CU, L1, L2, MMU, or ISA modifications**:

1. **Inline Stateless SDMA Filter (`0` SRAM, `256-bit / 32 B/cyc`, `II = 1`, `32 GB/s @ 1 GHz`)** — [`hardware/sdma_filter/rtl/sdma_filter_top.v`](hardware/sdma_filter/rtl/sdma_filter_top.v), [`mgpusim/timing/pagemigrationcontroller/pmc.go`](mgpusim/timing/pagemigrationcontroller/pmc.go)
   - Runs **5 parallel transforms** per 32 B beat: `Zero-Mask`, `BDI` (Zero/8/16-bit deltas), `FP32-Shuf+BDI`, `FP32-Exp` (sign+exponent byte plane), and `BF16/FP16-Exp`. Picks strictly the smallest encoding (`< 32 B`, zero expansion).
   - Fixed pipeline latency: **`3 cycles` (`3 ns`)** encoder / **`2 cycles` (`2 ns`)** decoder @ 1 GHz — fitting inside Track A's conservative **`15 ns`** inline PMC model latency with `12 ns` headroom.
   - **Exact PCIe 64 B `FlitAwareGate`** ([`sdma_flit_gate.v`](hardware/sdma_filter/rtl/sdma_flit_gate.v)): only emits compressed payload if it saves actual 64 B flits (`raw = (B+16+63)>>6`, `comp = (B+20+63)>>6`).
   - **`89`-FF `CongestionGate`** ([`sdma_congestion_gate.v`](hardware/sdma_filter/rtl/sdma_congestion_gate.v)): `100 µs` sliding window (`8 × 8`-bit buckets), `min_pages = 4`. Bypasses compression when the link is idle/uncontended.
2. **Compressibility-Amplified `64 KiB`-Fragment Super-Migration (`+24 FFs`) + `2×` Disjoint-Pair Concurrent Epochs**
   - Native AMD GCN3 `64 KiB` PTE fragment mask (`W_max = 16,384 B`).
   - Allows `CompFetch` (`T3*`) to batch up to **`B <= 16` compressed pages** within the same wire budget, compared against a **fair `T2_Batch` baseline** allowed up to **`B <= 4` uncompressed pages** (`W_max = 16 KiB`).
   - On 4-GPU topologies, enables **2 concurrent disjoint-pair migration epochs** (e.g., `GPU1→3 || GPU2→4`) across **all** contenders (`GRIT`, `T2`, `T2_Batch`, `T3*`).
3. **Closed-Loop 2-Bit PTE Compressibility Hints + `48`-FF Causal Link-BW Telemetry Gate** — [`mgpusim/research/libra/ppc/coordinator.go`](mgpusim/research/libra/ppc/coordinator.go)
   - Canonical 2-bit PTE hint: `2'b00` (untested / congestion-bypassed), `2'b01` (incompressible / bypass), `2'b10` (moderate, `CR >= 1.33×`), `2'b11` (high, `CR >= 2.5×`).
   - `ObservedEffectiveBWGBps()` measures live link BW causally (`16`-bit flit counter + `16`-bit stall counter + `16`-bit Q8.8 EWMA) and compares unit-consistent `C_rem(BW_eff) = 370 * (16 / BW_eff)` vs `C_mig(BW_eff, B, h)`.
   - **Fixed in `1d029cdb`**: `HintUntested` receives **no** phantom `B > 1` or `pairs > 1` discount, and `HintHigh`/`HintModerate` are clamped to `contiguousReadyRun` (eliminating speculative regression on strided/untested workloads like `W7_transpose_512_dist`).
4. **Strict `NoDup F = U + P` Physical Local HBM Victim Pool + MMP Stride-Driven Async Local Unpack (`+64 FFs`, `0` Phantom DRAM)** — [`mgpusim/samples/libra-performance/main.go`](mgpusim/samples/libra-performance/main.go), [`mgpusim/timing/cp/commandprocessor.go`](mgpusim/timing/cp/commandprocessor.go), [`akita/mem/cache/writearound/controlstage.go`](akita/mem/cache/writearound/controlstage.go)
   - Zero phantom DRAM: deleted legacy `backingSlots*4`, unread `stagingPAddr`, and stop-the-world pre-stage unpack barriers. Enforces **`PeakActiveFrames + PeakPoolFrames <= dest_free_pages`** physically.
   - Performs **authentic `mem.Storage` byte compaction/unpack + IEEE 802.3 CRC32 verification** on every pooled page.
   - Reuses `sdma_decoder_top` via a 4-entry, 2-priority local unpack queue (`Demand > Speculative`, `<= 2` speculative ops in flight).
   - **Serialized 4-phase local demote flush** (`101eb2d6`): `TLB → AT.PagePhysicalIdle → L1V/L1S → L2` (fixes frame-reuse bit mismatches).
   - **Fair baseline eviction**: `T2` / `T2_Batch` use cost-aware eviction and `GRIT` uses Bimodal-CLOCK eviction across the same `dest_free_pages` budget.

#### Track A Hardware Cost Summary (Strictly Tiered by Verification Method)

| Block | Verification Tier | Gate Count (`GE`) | FFs | SRAM | 7 nm Scaling (`520–750 mm²` Die) |
| :--- | :--- | :---: | :---: | :---: | :---: |
| `sdma_filter_top` (Encoder) | **Yosys 0.72+post** | `42,486.0 GE` | `1,081` | `0` | `0.00170–0.00255 mm²` |
| `sdma_decoder_top` (Decoder) | **Yosys 0.72+post** | `28,399.0 GE` | `514` | `0` | `0.00114–0.00170 mm²` |
| **Bidirectional RTL Subtotal** | **Yosys 0.72+post** | **`70,885.0 GE`** | **`1,595`** | **`0`** | **`0.00284–0.00425 mm²`** |
| 256-bit parallel IEEE 802.3 CRC32 tree | **Analytical allowance** | `+3,176.0 GE` | — | `0` | — |
| Stage 2 control FFs (`+64` unpack queue, `+24` frag mask, `+48` BW telemetry) | **Analytical allowance** | `+884.0 GE` (`6.5 GE/DFFE`) | `+136` | `0` | — |
| **Total Track A Addition (over stock LIBRA)** | **Yosys + Analytical** | **`74,945.0 GE`** | **`1,731`** | **`0`** | **`0.00300–0.00450 mm²` (`0.00040%–0.00087%`)** |
| *With conservative 2× SoC Margin (DFT/skid/CDC)* | *Literature scaling* | *`~149.9 kGE`* | — | *`0`* | *`0.00600–0.00900 mm²` (`< 0.0019%`)* |

*Note*: The `70,885 GE` figure is synthesized via generic unmapped `Yosys 0.72+post` (`abc -g NAND,NOR,AND,OR,XOR,XNOR,MUX`), **not** signed-off PDK post-PnR silicon. 7 nm area (`0.040–0.060 µm²/GE` incl. 60%–65% PnR util.) and power (`3.22–13.04 mW @ 1 GHz, 0.75 V`) are literature-grounded scaling estimates. See [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md).

### 2.2 Track B — `CompFetch-SW` (Zero-Codec-ASIC Limit Study)

- **Purpose**: Tests whether pure software compression/decompression executed on the GPU itself can outperform prefetching **without** any codec/CRC ASIC.
- **Implementation**: 100% instruction-executed `gfx803` GCN3 kernels ([`persistent.cl`](mgpusim/compression/kernels/persistent.cl) Sign+Exp-Plane BF16/FP32 codecs, [`scenarios.cl`](mgpusim/benchmarks/phase2/gpu/scenarios.cl) `paged_consumer` with `s_memtime` Stage 4/5 profitability gate).
- **Minimal hardware**: **`33,120 B` SDMA descriptor ring SRAM** (`Streaming=true`, verified from [`controller.go`](mgpusim/timing/compression/physical/controller.go)) — `0` codec or CRC hardware (`0.01033–0.01484 mm²`, `0.00138%–0.00285%` of 7 nm die literature scaling).
- **Strict equal-VRAM fairness**: Every byte allocated by `CompFetch-SW` (queues, metadata, `CompressedPool`) is matched by extra uncompressed frames for raw baselines (`EqualBudgetRawFrames`), and Raw baselines use the same fair **Bimodal CLOCK** replacement policy.

---

## 3. Authoritative Ground-Truth Results (Strictly Separated)

### 3.1 Track A — `350 / 350` Verified Runs (`results/micro27-tracka/`)

Verified directly against [`results/micro27-tracka/results.csv`](results/micro27-tracka/results.csv) (`350` rows):
- `ok=True`: **350 / 350** | `correct=True`: **350 / 350**
- `pmc_local_unpack_errors=0`, `pmc_local_unpack_crc_errors=0`
- `backing_slots_functional_only=False`, `backing_slots_pages=0`, `staging_frames_unread=False`
- **Fair baseline controls**: `migration_ns = 4648`, `page_selective = True`, `maintenance_ns = 500000`, `congestion_window = 100 µs / min_pages = 4`, `concurrent_epochs = 2` (4-GPU), `eviction = true` across `GRIT`, `T2(B=1)`, `T2_Batch(B<=4, W_max=16 KiB)`, and `T3*`.
- **Links**: Realistic PCIe Gen3/Gen4 **`4–32 GB/s` only** (no `< 4 GB/s` artificial crutches).

#### Headline Geomean Speedups: `T3_LinkPTE` (Pool OFF) vs `T3_Unified` (Static Pool ON)

| Suite | Link | Variant | vs `T1` RDMA | vs `GRIT` (2p+evict) | vs `T2` (`B=1`, 2p+evict) | vs Fair `T2_Batch` (`B<=4`) | Avg Wire Saved (vs `T2`) |
| :--- | :---: | :--- | :---: | :---: | :---: | :---: | :---: |
| **`O1`** Oversub (6) | 8 GB/s | `T3_Unified` | **1.561×** | **1.043×** | **1.039×** | **1.000×** | 47.1% |
| `O1` Oversub (6) | 8 GB/s | `T3_LinkPTE` | 1.545× | 1.032× | 1.028× | 0.989× | 51.7% |
| **`O1`** Oversub (6) | 16 GB/s | **`T3_LinkPTE`** | **1.460×** | **1.088×** | **1.079×** | **1.018×** | 56.1% |
| `O1` Oversub (6) | 16 GB/s | `T3_Unified` | 1.384× | 1.032× | 1.023× | 0.965× | 51.8% |
| **`O1`** Oversub (6) | 32 GB/s | **`T3_LinkPTE`** | **1.365×** | **1.168×** | **1.199×** | **1.088×** | 54.7% |
| `O1` Oversub (6) | 32 GB/s | `T3_Unified` | 1.136× | 0.972× | 0.998× | 0.905× | 55.2% |
| **`X1`** 4-GPU Cross-RC (2) | 4 GB/s | `T3_Unified` / `T3_LinkPTE` | **3.811×** / 3.797× | **1.338×** / 1.333× | **1.530×** / 1.524× | **1.343×** / 1.338× | 67.0% / 67.1% |
| **`X1`** 4-GPU Cross-RC (2) | 8 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **3.465×** / 3.323× | **1.437×** / 1.378× | **1.536×** / 1.473× | **1.402×** / 1.344× | 69.9% / 69.9% |
| **`X1`** 4-GPU Cross-RC (2) | 16 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **2.413×** / 2.351× | **1.412×** / 1.376× | **1.451×** / 1.414× | **1.224×** / 1.192× | 72.5% / 72.5% |
| **`X1`** 4-GPU Cross-RC (2) | 32 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **1.735×** / 1.682× | **1.520×** / 1.473× | **1.518×** / 1.471× | **1.386×** / 1.343× | 69.1% / 69.4% |
| **`OX1`** 4-GPU Oversub (3) | 16 GB/s | **`T3_Unified`** / `T3_LinkPTE` | **1.588×** / 1.569× | **1.132×** / 1.118× | **1.093×** / 1.080× | **1.044×** / 1.031× | 63.3% / 66.5% |
| **`OX1`** 4-GPU Oversub (3) | 32 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **1.507×** / 1.288× | **1.182×** / 1.010× | **1.156×** / 0.988× | **1.104×** / 0.943× | 70.8% / 67.9% |
| **All `O1+X1+OX1` (11)** | 16 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **1.631×** / 1.582× | **1.150×** / 1.115× | **1.139×** / 1.105× | **1.056×** / 1.025× | — / 58.7% |
| **All `O1+X1+OX1` (11)** | 32 GB/s | **`T3_LinkPTE`** / `T3_Unified` | **1.465×** / 1.262× | **1.229×** / 1.059× | **1.239×** / 1.068× | **1.141×** / 0.983× | — / 61.3% |

**Key Crossover Finding (Critical for Reviewers)**:
- Always-on `T3_Unified` wins at **low bandwidth / high oversubscription** (`O1@8G`, `OX1@16G`, `X1@4G`), where saving PCIe transfers outweighs local HBM unpack/compact cost (`474.7–664.4 ns/unpack`, or `232.9–321.9 ns/op` counting both unpacks and compactions).
- At **16–32 GB/s**, `T3_LinkPTE` (pool OFF) strictly beats static `T3_Unified` because unpack latency dominates PCIe savings at higher link speeds (e.g., `Oversub_Stencil2D@32G`: `T3_Unified` drops to `0.725×` vs `T2_Batch`, while `T3_LinkPTE` holds `1.004×`).
- **Post-hoc `0`-SRAM `R3` Selector Estimate** (*analytical policy selection over the existing measured `T3_Unified` & `T3_LinkPTE` runs — **NOT** yet wired inside `coordinator.go`*): enabling the victim pool iff `BW_eff <= 8 GB/s && unp/mig <= 6` selects `T3_Unified` on `9/32` cells across all 32 `O1+X1+OX1` `(workload, link)` cells and yields **`1.724×` vs `T1`, `1.183×` vs `GRIT`, `1.197×` vs `T2`, `1.110×` vs `T2_Batch`**.

#### Other Track A Suites (Full tables in [`results/micro27-tracka/REPORT.md`](results/micro27-tracka/REPORT.md))

- **`M1` Classic `W1–W7 @ 16 GB/s` (`page_selective=True`)**: `W7_transpose_512_dist` fixed from `540,071 ns` to **`86,344 ns`** (`0` migs, `1.000×` vs `T2`/`T2_Batch`, `10.078×` vs `GRIT`). `W4a_filterbank_16k`: `82,718 ns` (`2.254×` vs `GRIT`, `1.150×` vs `T2`, `1.002×` vs `T2_Batch`, `0.830×` vs `T1` RDMA).
- **`M3` Codec Ablation (`8 GB/s`, 8 profiles)**: `stateless` matches `fpshuffle` across profiles (`26.9%` `bf16-kv`, `52.8%` `fp32-kv`, `60.0%` `bf16-kv-sparse`, `93.2%` `block-sparse`, `0.0%` `adversarial`).
- **`M4` Negative Controls (`0` unpacks on all controls)**: `N1_owner_continues@16G` `+0.0000%`, `N3_partitioned_stationary@16G` `+0.0000%`, `N2_adversarial_W1@16G` `+0.0022%` vs `T2`. On `N2_Oversub_Adversarial@16G`, `T3_LinkPTE` is `+0.09%` and `T3_Unified` is `+4.53%` vs `T2_Batch` (both beat `T2` `B=1` by `-10.47%` to `-14.3%`).

### 3.2 Track B — `105 / 105` Verified Runs (`results/compfetch-sw/summary.csv`)

15 cases × 7 variants (`raw-demand`, `raw-prefetch`, `comp-demand`, `comp-prefetch`, `compfetch-sw`, `compfetch-sw-crc`, `compfetch-sw-dedicated`), all compared against **fair Bimodal CLOCK** raw baselines under strict `EqualBudgetRawFrames`:

- **Best case — `contended-spmv-4g`**: **`1.153×`** vs fair `Raw-Prefetch`, **`1.322×`** vs `Raw-Demand`, **`95.93%` PCIe wire saved**, `198` pool hits.
- **Wire-reduction cases that still lose runtime**: `contended-spmv-8g` (`0.881×`, `92.08%` wire saved), `contended-stencil-8g` (`0.892×`, `95.48%` wire saved), `oversub-stencil-16g` (`0.839×`, `93.65%` wire saved).
- **Known regression (disclosed transparently)**: The `s_memtime` Stage 4/5 profitability gate introduced in `723ff11a` **falsely bypassed `11 / 15` cases to `0` pool hits**, producing `0.435×–0.904×` vs `Raw-Prefetch` (and up to `-188.43%` extra PCIe traffic on `contended-llm-bf16-4g` / `oversub-llm-bf16-8g`). Root cause: helper/queue/metadata buffers consume **`196,608–262,144 B` (`3–4` frames)** in non-co-run cases and **`655,360–720,896 B` (`10–11` frames)** in contended co-run cases (plus `3–4` reserved `CompFrames`), so when bypassed, `CompFetch-SW` effectively runs with fewer usable raw frames than `Raw-Prefetch`.

---

## 4. Complete Repository & Documentation Map

### Guides, Knowledge Base & References
| Path | Description |
| :--- | :--- |
| [`AGENTS.md`](AGENTS.md) | Top-level agent rules, track separation, and quick verification commands |
| [`docs/agent/README.md`](docs/agent/README.md) | Agent entry point & task-to-doc routing matrix |
| [`docs/agent/CODEBASE_MAP.md`](docs/agent/CODEBASE_MAP.md) | Full directory, package, script & result map |
| [`docs/agent/TRACK_A_LIBRA_PMC_MAP.md`](docs/agent/TRACK_A_LIBRA_PMC_MAP.md) | Track A `pmc.go` config, 4-tier ladder & physical laws |
| [`docs/agent/TRACK_B_ABI_AND_KERNELS.md`](docs/agent/TRACK_B_ABI_AND_KERNELS.md) | Track B 128 B ABI, 64 KiB root page, kernels & fairness |
| [`docs/agent/WORKFLOWS_AND_PITFALLS.md`](docs/agent/WORKFLOWS_AND_PITFALLS.md) | Verification tiers & troubleshooting |
| [`docs/COMPFETCH_EXPLAINED.md`](docs/COMPFETCH_EXPLAINED.md), [`docs/PAPER_IDEA.md`](docs/PAPER_IDEA.md) | Narrative overview & core thesis (verify numbers against Section 3) |
| [`docs/knowledge-base/README.md`](docs/knowledge-base/README.md) | Literature synthesis (CABA, CODAG, LIBRA, GRIT, MIRAGE, ...) |
| [`docs/knowledge-base/micro27-rebuttal-matrix.md`](docs/knowledge-base/micro27-rebuttal-matrix.md) | Reviewer objections matrix (*stale pre-Stage-2B numbers*) |
| [`docs/knowledge-base/evaluation-and-positioning.md`](docs/knowledge-base/evaluation-and-positioning.md), [`gpu-software-codecs.md`](docs/knowledge-base/gpu-software-codecs.md), [`prefetch-and-retention.md`](docs/knowledge-base/prefetch-and-retention.md) | Deep-dive literature notes |
| [`docs/references/`](docs/references/) | 22 curated reference PDFs tracked in-repo |
| [`docs/research-guide/README.md`](docs/research-guide/README.md) | MGPUSim/Akita simulator internals guide |

### Track A Source Code (`CompFetch-SDMA` + `LIBRA`)
| Path | Description |
| :--- | :--- |
| [`mgpusim/timing/pagemigrationcontroller/pmc.go`](mgpusim/timing/pagemigrationcontroller/pmc.go) | Inline SDMA filter (`15 ns / >= Link_BW`), flit/congestion gates, stateless codecs, 2-bit PTE feedback |
| [`mgpusim/research/libra/ppc/coordinator.go`](mgpusim/research/libra/ppc/coordinator.go) | `LinkBWGate`, `HintUntested` / `contiguousReadyRun` clamping, `T2_Batch` & `T3*` batching/pool policy |
| [`mgpusim/research/libra/ppc/grit.go`](mgpusim/research/libra/ppc/grit.go) | GRIT baseline implementation (with fair 2p + Bimodal-CLOCK eviction) |
| [`mgpusim/research/libra/pipeline/pipeline.go`](mgpusim/research/libra/pipeline/pipeline.go) | Migration pipeline (`:evict` / `pool_evict_` physical admission skip) |
| [`mgpusim/research/libra/trace/collector.go`](mgpusim/research/libra/trace/collector.go) | Trace attribution collector (cross-GPU `:evict` ancestry fix) |
| [`mgpusim/samples/libra-performance/main.go`](mgpusim/samples/libra-performance/main.go) | Track A runner: `NoDup F=U+P` physical pool, authentic `mem.Storage` compact/unpack + CRC32 |
| [`mgpusim/timing/cp/commandprocessor.go`](mgpusim/timing/cp/commandprocessor.go) | Serialized 4-phase local demote flush (`TLB → AT.PagePhysicalIdle → L1V/L1S → L2`) |
| [`akita/mem/vm/pageaction.go`](akita/mem/vm/pageaction.go), [`akita/mem/vm/mmu/pageaction_limit_test.go`](akita/mem/vm/mmu/pageaction_limit_test.go) | `MaxPageActionHistory = 32768` (raised from `4096` for 4-GPU oversubscribed runs) |
| [`akita/mem/cache/writearound/controlstage.go`](akita/mem/cache/writearound/controlstage.go) | `postCoalesceTransactions` fix for pool promote/demote races |

### Track B Source Code (`CompFetch-SW`)
| Path | Description |
| :--- | :--- |
| [`mgpusim/compression/kernels/persistent.cl`](mgpusim/compression/kernels/persistent.cl), [`build_persistent.sh`](mgpusim/compression/kernels/build_persistent.sh) | 4-SIMD `wg=256` `gfx803` Sign+Exp-Plane BF16/FP32 codecs |
| [`mgpusim/benchmarks/phase2/gpu/scenarios.cl`](mgpusim/benchmarks/phase2/gpu/scenarios.cl), [`build.sh`](mgpusim/benchmarks/phase2/gpu/build.sh) | `paged_consumer`, fair Bimodal CLOCK raw baseline, `s_memtime` gate |
| [`mgpusim/benchmarks/phase2/scenarios.go`](mgpusim/benchmarks/phase2/scenarios.go), [`analyze_compfetch_sw.py`](mgpusim/benchmarks/phase2/analyze_compfetch_sw.py) | Workload harness & Track B analyzer |
| [`mgpusim/timing/compression/physical/controller.go`](mgpusim/timing/compression/physical/controller.go), [`stream.go`](mgpusim/timing/compression/physical/stream.go) | `33,120 B` SDMA descriptor ring SRAM frontend |

### RTL & Yosys Synthesis (`hardware/sdma_filter/`)
| Path | Description |
| :--- | :--- |
| [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md) | Full hardware report, `iverilog` tests, Yosys GE tables & 7 nm scaling assumptions |
| [`hardware/sdma_filter/rtl/`](hardware/sdma_filter/rtl/) | `sdma_filter_top.v`, `sdma_decoder_top.v`, `sdma_congestion_gate.v`, `sdma_fp_shuffle.v`, `sdma_zero_mask.v`, `sdma_bdi_enc.v`, `sdma_flit_gate.v` |
| [`hardware/sdma_filter/tb/tb_sdma_filter.v`](hardware/sdma_filter/tb/tb_sdma_filter.v) | Testbench (`364/364` passed, `348/348` round-trip beats) |
| [`hardware/sdma_filter/synth/run_sim.sh`](hardware/sdma_filter/synth/run_sim.sh), [`run_yosys.sh`](hardware/sdma_filter/synth/run_yosys.sh) | Simulation & Yosys 0.72+post synthesis scripts |
| [`hardware/sdma_filter/results/yosys_synth.log`](hardware/sdma_filter/results/yosys_synth.log), [`sim.log`](hardware/sdma_filter/results/sim.log), [`area_power_analysis.json`](hardware/sdma_filter/results/area_power_analysis.json) | Verified EDA outputs |

### Scripts, Ground-Truth Results & Paper Draft
| Path | Description |
| :--- | :--- |
| [`scripts/run_micro27_tracka.py`](scripts/run_micro27_tracka.py) | Track A 350-run orchestrator (`--dry-run`, `--sample`, `--shard k/N`, `--merge-shards`) |
| [`scripts/run_compfetch_sw_eval.py`](scripts/run_compfetch_sw_eval.py) | Track B 105-run orchestrator |
| [`results/micro27-tracka/REPORT.md`](results/micro27-tracka/REPORT.md), [`results.csv`](results/micro27-tracka/results.csv), [`summary.json`](results/micro27-tracka/summary.json) | **Authoritative** `350/350` Track A outputs |
| [`results/compfetch-sw/summary.csv`](results/compfetch-sw/summary.csv) | **Authoritative** `105/105` Track B summary |
| [`paper/main.tex`](paper/main.tex), [`paper/main.pdf`](paper/main.pdf), [`paper/generate_figures.py`](paper/generate_figures.py), [`paper/build.sh`](paper/build.sh) | MICRO 2027 LaTeX draft (**STALE — pending sync to Stage 2B `350/350` + `105/105`**) |

---

## 5. Exact Verification & Reproduction Commands

For the full executable audit protocol (including automated Tier 2 CSV/JSON assertions, Tier 3 RTL/Yosys checks, non-clobbering Tier 4 live determinism spot-checks, and a structured report template), follow [`VERIFICATION_CHECKLIST.md`](VERIFICATION_CHECKLIST.md).

```sh
# 1. Fast unit tests (Akita + Track A/B Go packages)
go -C akita test ./...
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment
go -C mgpusim test -race ./research/libra/ppc ./research/libra/trace ./research/libra/pipeline
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1

# 2. Targeted go vet (skips untouched upstream dma_lifecycle_test.go:37 compile error)
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2

# 3. Hardware RTL functional simulation (364/364) & Yosys 0.72 synthesis
bash hardware/sdma_filter/synth/run_sim.sh
bash hardware/sdma_filter/synth/run_yosys.sh   # requires yosys

# 4. Track A runner inspection & sample reproduction
python3 scripts/run_micro27_tracka.py --dry-run
python3 scripts/run_micro27_tracka.py --sample

# 5. Track B analyzer (reads committed 105 JSONs)
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
```

*Note on determinism*: Previously non-repeatable runs in `libra-performance` were traced to unsorted map iterations and pool demote/promote races (fixed in `101eb2d6`). `O1__Oversub_LLMKV_FP32__T3_Unified__L_G4_X16` was verified 3/3 with `0 ns` variance.

---

## 6. Known Caveats, Open Gaps & Pre-Existing Issues

1. **Stale Manuscript & Docs (`P0` before submission)**: `paper/*.tex`, `paper/main.pdf`, `paper/generate_figures.py`, `README.md`, `AGENT_HANDOFF.md`, `COMPFETCH_SW_PAPER_REPORT.md`, and `docs/knowledge-base/micro27-rebuttal-matrix.md` have **not yet** been updated to the final Stage 2B `350/350` Track A + `105/105` Track B results (35+ stale claims identified in internal audit).
2. **Track A Static Pool Crossover at `32 GB/s` (`P0/P1`)**: Always-on `T3_Unified` underperforms `T3_LinkPTE` and fair `T2_Batch` on `O1@32G` (`0.905×`) and `OX1@32G` (`0.943×`) due to `474.7–664.4 ns/unpack` local HBM unpack latency. The proposed `0`-SRAM `R3` adaptive pool gate (`BW_eff <= 8 GB/s && unp/mig <= 6`, `1.724× / 1.183× / 1.197× / 1.110×` post-hoc across 32 cells) is **not yet implemented or simulated online** inside `coordinator.go`.
3. **Track B `s_memtime` False-Bypass Regression (`P1`)**: Commit `723ff11a` caused `11/15` Track B cases to bypass to `0` pool hits, exposing the `3–4` / `10–11` helper-frame tax (`196–262 KiB` / `655–721 KiB` + `3–4` reserved `CompFrames`) and yielding `0.435×–0.904×` vs fair `Raw-Prefetch`.
4. **Yosys vs Analytical Hardware Allowances (`P1` disclosure)**: `70,885 GE` (`42,486 GE` enc + `28,399 GE` dec, `1,595` FFs, `0` SRAM) is **Yosys-synthesized**, whereas the 256-bit CRC32 tree (`+3,176 GE`) and Stage 2 control FFs (`+136 FFs` = `+884 GE`) are **analytical allowances**, not yet re-synthesized inside Yosys. Generic unmapped gate depth (`95` / `62` levels) has no PDK timing sign-off.
5. **PCIe Gen5 `64 GB/s` Sensitivity (`P1`)**: All Track A primary evaluations cover realistic `4–32 GB/s` PCIe Gen3/Gen4 links; `64 GB/s` PCIe Gen5 / high-BW NVLink scaling is not yet measured.
6. **Pre-existing Test Caveats**:
   - `mgpusim/samples/libra-performance/dma_lifecycle_test.go:37`: untouched upstream compile error (`prepareSharedFour` arg count).
   - `TestP8AConcurrentRealCopiesAndDisjointFree` & `TestPersistentFastCodecsOnGFX803`: known sequential `DrainCommandQueue` hang (`driver/api.go:360`) when run back-to-back inside one Go test binary.
   - `TestP10DUnknownAfterCancellationHasOneDisposition` (`mgpusim/research/libra/active`): pre-existing failure under faithful LIBRA init-0 behavior.

---

## 7. Suggested Review Checklist (What to Audit)

When reviewing this repository, please stress-test and report findings on:

1. **Baseline Fairness**: Is `T2_Batch` (`B <= 4, W_max = 16 KiB`, 2p, cost-aware eviction) a fair uncompressed peer to `T3*` (`B <= 16` compressed, `W_max = 16 KiB`, 2p)? Are there any remaining asymmetries in `GRIT` (`grit.go`) or `T2` (`coordinator.go`)?
2. **Zero-Phantom-DRAM & Coherence Integrity**: Audit `main.go`, `commandprocessor.go`, and `controlstage.go` to confirm `PeakActiveFrames + PeakPoolFrames <= dest_free_pages`, no hidden scratch VRAM, authentic `mem.Storage` round-trips, and no subtle race remaining in the 4-phase demote flush.
3. **Hardware Realism & Cost Accounting**: Scrutinize `sdma_filter_top.v`, `sdma_decoder_top.v`, the `4,096 B` late-flit-bypass rollback story, the `15 ns` PMC latency model vs unmapped `95`-level Yosys logic depth, and the analytical `+136 FF` / `+3,176 GE` CRC32 allowances.
4. **Online `R3` Pool Gate vs `T3_LinkPTE` Headline**: Should `paper/` lead with `T3_LinkPTE` (already simulated end-to-end, wins cleanly at `16–32 GB/s` across `O1+X1+OX1`) or implement & re-run an online `0`-SRAM `R3` adaptive pool gate before submission?
5. **Track B Framing**: Given the `s_memtime` false-bypass regression on `11/15` cases, should Track B be fixed and re-run, or framed tightly as a negative/motivational limit study proving why a tiny `0`-SRAM SDMA filter beats pure GPU software compression?
6. **MICRO 2027 Acceptance Readiness**: Identify the smallest high-leverage set of fixes (code, experiments, and `paper/*.tex` sync) needed to maximize acceptance probability at MICRO 2027.
