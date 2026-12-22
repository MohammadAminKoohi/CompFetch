# CompFetch-SW: Adaptive GPU-Software Compression, Feedback Prefetching, and Compressed HBM Retention for Multi-GPU Systems

**Last Updated**: December 22, 2026 (Unified-SHA256 77/77 Verified Equal-Total-VRAM Suite)

## 1. Executive Summary

This report documents the end-to-end design, literature foundation, and **100% instruction-executed `gfx803` evaluation** of **CompFetch-SW** (the zero-codec-ASIC GPU-software deployment point of Unified CompFetch) across **77 strict equal-total-VRAM runs** (`11` multi-GPU cases × `7` variants) plus a refreshed 6-run `CodecFPShuffle` LLM-KV ablation and 5 isolated codec microbenchmarks on MGPUSim v3 + Akita v3.

- **Zero Mocked Delays / Minimal Hardware Boundary**: Every codec transform, `s_memtime` adaptive probe, 2-way stride prefetch decision, wave-parallel 6.75 KiB LDS pool lookup, scan-resistant Bimodal CLOCK eviction, Elastic Pool-to-Frame Reclamation, and local HBM decode executes as real compiled `gfx803` GCN3 instructions (`persistent.hsaco` `36,368 B` code; wave-parallel `scenarios.hsaco` `62` VGPRs down from `66`, `104` SGPRs, `6,912 B` LDS, `0 B` private-memory spills) over real rate-limited PCIe links (`WithPCIeLinkCycles(2/4/8/16)` for `32/16/8/4 GB/s`). The only hardware extension is a minimal indirect-length SDMA descriptor/ring frontend (`33,120 B` SRAM per GPU in `mgpusim/timing/compression/physical`, zero codec ASIC, zero CU/L1/L2/MMU/TLB/ISA changes).
- **7.1× GPU Codec Speedup (`persistent_codec`)**: Upgrading from 1-wave/CU (`wg=64`) to **4-SIMD parallel (`wg=256`, 1 wave64 per SIMD)** with header-first split layouts, Base-Implicit `bdi_v2` + early fallback, and `FLAG_SKIP_CRC` reduced 64 KiB `Zero-Mask` latency from `175.3 us` to **`24.86 us`** (`15.23 us` encode + `9.63 us` decode, `51,930` inst — 2.48× fewer dynamic instructions than CRC32), `SIMT-BDI` from `222.5 us` to **`50.71 us`** (**4.4×**), and **`CodecFPShuffle`** executes in **`58.70 us`** (5.33× compression on `ProfileLLMKVCache`).
- **Wave-Parallel Consumer Optimization (`scenarios.cl`)**: Replacing serial `lane==0` `victim()` / `INFLIGHT` / `OCQ_INFLIGHT` loops with 64-lane wave-parallel `ballot`/`first`/`s_lshr_b64`, adding fast-path `pf_hit` skipping, removing redundant `wait_local_decode` stores under `FLAG_LOCAL_DECODE`, and widening consumer scan MLP fairly across all variants (`step+=4 -> step+=16`) lowered VGPR usage (`66 -> 62`, `0 B` spills) and flipped Gen4 `32 GB/s` `oversub-llm-32g` positive (`0.984× -> 1.009×` vs `Raw-D` / `1.006×` vs `Raw-P`).
- **9/9 Positive Wins & 94.3%–98.4% PCIe Wire Reduction**: Across all 9 positive regimes (exact byte-level destination VRAM parity, `0` violations), `CompFetch-SW` achieves **`1.3153×` geomean speedup over `Raw-Demand`** (up to **`2.2068×`** on `contended-spmv-4g`, **`1.5347×`** on `contended-stencil-8g`, **`1.3313×`** on `oversub-spmv-heavy-16g`), **`1.1714×` geomean over `Raw-Prefetch`** (beating **both** `Raw-D` and `Raw-P` on **9/9** positive cases, up to **`1.5834×`** on `contended-spmv-4g`), and cuts PCIe wire bytes by **94.25%–98.35%** (avg **96.48%**, up to **60.8×** fewer PCIe bytes) via **105–224** local HBM decodes (`0` PCIe bytes). Original 6 positive cases improved to **`1.1736×` vs `Raw-D` / `1.1112×` vs `Raw-P`** (up from `1.112× / 1.075×`); the 3 new scaled cases achieve **`1.6520×` / `1.3015×`**.
- **Elastic Pool-to-Frame Reclamation & `CodecFPShuffle` Ablations**: On incompressible `neg-random-16g`, Elastic Reclamation returns 192 pool extents as 12 extra 64 KiB active frames on `CodecBypass`, shrinking wire delta to **`-0.48%`** (`0.946×` vs `Raw-D` / `0.913×` vs `Raw-P`). On `contended-llm-4g`, `CodecFPShuffle` delivers **`1.6672×`** speedup over `Zero-Mask` (`-94.32%` wire) and **`1.7861×`** over `BDI` (`-94.39%` wire, `107` vs `0` pool hits); on `oversub-llm-32g`, **`1.1167×`** / **`1.1673×`** (`-94.96%` wire, `127` vs `0` hits).

---

## 2. Verified 77-Run Equal-Total-VRAM Results (`results/compfetch-sw/summary.csv`, `summary.json`)

All **77/77** isolated CLI runs (`scripts/run_compfetch_sw_eval.py`, `analyze_compfetch_sw.py`) passed `Verified == true` with unified SHA-256 hashes (`ConsumerSHA256=7ed2d90ffed8e006e3b0e98b649dc63bb0fca51f1c5b834e879434149218edab`, `CodecSHA256=a7d5ff48194da821ab38cdeeac680a9056a757efd2a6aab4cd500878b82f7dcb`) and exact destination VRAM parity (`DestinationAllocatedVRAM <= EqualVRAMBudget`, `PoolHits == LocalDecodes` across all 11 cases).

### Table 1: CompFetch-SW vs. Equal-VRAM Raw Baselines

| Case | Regime | Link (GB/s) | RawF / C+P | Raw-Demand (`us`) | Raw-Prefetch (`us`) | CompFetch-SW (`us`) | vs Raw-D | vs Raw-P | PCIe Wire Saved | PoolHits / LocalDec | Prefetch (U/L/Un) |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `contended-spmv-4g`\* | Contended+CoRun | 4 | 19 / 4+96 | 14,520.8 | 10,418.3 | **6,579.9** | **2.207×** | **1.583×** | **98.13%** (`20.79M -> 0.39M`) | 203 / 203 | 212 / 0 / 7 |
| `contended-stencil-8g`\* | Contended+CoRun | 8 | 21 / 4+128 | 10,590.0 | 8,022.5 | **6,900.6** | **1.535×** | **1.163×** | **96.72%** (`20.79M -> 0.68M`) | 205 / 205 | 212 / 1 / 9 |
| `contended-spmv-8g` | Contended+CoRun | 8 | 19 / 4+96 | 6,292.8 | 4,853.0 | **4,222.8** | **1.490×** | **1.149×** | **96.87%** (`12.44M -> 0.39M`) | 105 / 105 | 122 / 0 / 5 |
| `oversub-spmv-heavy-16g`\* | Oversub (253%) | 16 | 15 / 3+80 | 9,276.5 | 8,345.5 | **6,968.2** | **1.331×** | **1.198×** | **98.35%** (`22.46M -> 0.37M`) | 224 / 224 | 227 / 0 / 8 |
| `oversub-spmv-16g` | Oversub | 16 | 19 / 4+96 | 6,427.6 | 5,709.3 | **5,204.2** | **1.235×** | **1.097×** | **96.95%** (`15.28M -> 0.47M`) | 132 / 132 | 161 / 0 / 4 |
| `oversub-stencil-16g` | Oversub | 16 | 21 / 4+128 | 5,846.7 | 5,258.5 | **4,967.4** | **1.177×** | **1.059×** | **95.17%** (`14.11M -> 0.68M`) | 127 / 127 | 142 / 1 / 7 |
| `overlap-spmv-16g` | Compute-Overlap | 16 | 19 / 4+96 | 11,631.6 | 10,913.2 | **10,406.7** | **1.118×** | **1.049×** | **96.95%** (`15.28M -> 0.47M`) | 132 / 132 | 161 / 0 / 4 |
| `contended-llm-4g` | Contended+CoRun | 4 | 21 / 4+128 | 5,101.7 | 6,383.7 | **4,770.8** | **1.069×** | **1.338×** | **94.25%** (`12.44M -> 0.71M`) | 107 / 107 | 122 / 1 / 7 |
| `oversub-llm-32g` | Oversub | 32 | 23 / 4+160 | 5,174.1 | 5,155.3 | **5,127.3** | **1.009×** | **1.006×** | **94.93%** (`14.11M -> 0.71M`) | 127 / 127 | 142 / 1 / 7 |
| **All 9 Positive Geomean / Avg** | — | 4–32 | — | — | — | — | **1.315×** | **1.171×** | **96.48%** | 151 avg | — |
| **Original 6 / New 3 Geomean** | — | 4–32 | — | — | — | — | **1.174× / 1.652×** | **1.111× / 1.302×** | **95.85% / 97.73%** | — | — |
| `neg-random-16g` | Neg-Control | 16 | 25 / 4+192 | 1,018.8 | 983.7 | 1,077.6 | 0.946× | 0.913× | **-0.48%** (`1.34M -> 1.34M`) | 0 / 0 | 13 / 0 / 0 |
| `neg-irregular-16g` | Neg-Control | 16 | 19 / 4+96 | 1,612.0 | 1,657.1 | 2,385.9 | 0.676× | 0.695× | **88.75%** (`2.42M -> 0.27M`) | 16 / 16 | **0 / 0 / 0** |

\*New scaled high-oversubscription / switch-contended regimes added in the December 22, 2026 upgrade.

### Table 2: Component Ablations (`ApplicationUS`)

| Case | `comp-demand` (`us`) | `comp-prefetch` (`us`) | Prefetch Speedup | `compfetch-sw` (`us`) | `compfetch-sw-dedicated` (`us`) | Shared-CU Overhead | `compfetch-sw-crc` (`us`) | Skip-CRC Speedup |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `contended-spmv-4g` | 11,886.5 | 8,603.1 | **1.382×** | 6,579.9 | 6,322.3 | +4.07% | 8,147.9 | 1.238× |
| `contended-stencil-8g` | 16,583.0 | 9,915.3 | **1.672×** | 6,900.6 | 6,542.0 | +5.48% | 8,963.8 | 1.299× |
| `contended-spmv-8g` | 6,831.1 | 5,066.6 | **1.348×** | 4,222.8 | 4,079.1 | +3.52% | 5,741.3 | 1.360× |
| `oversub-spmv-heavy-16g` | 12,083.3 | 8,978.0 | **1.346×** | 6,968.2 | 6,686.6 | +4.21% | 8,700.5 | 1.249× |
| `oversub-spmv-16g` | 8,429.2 | 6,128.1 | **1.376×** | 5,204.2 | 5,018.4 | +3.70% | 6,947.3 | 1.335× |
| `oversub-stencil-16g` | 11,035.5 | 6,401.1 | **1.724×** | 4,967.4 | 4,731.2 | +4.99% | 6,994.7 | 1.408× |
| `overlap-spmv-16g` | 13,658.9 | 11,249.5 | **1.214×** | 10,406.7 | 10,219.2 | +1.83% | 11,026.0 | 1.060× |
| `contended-llm-4g` | 11,454.0 | 6,620.0 | **1.730×** | 4,770.8 | 4,519.7 | +5.55% | 6,983.0 | 1.464× |
| `oversub-llm-32g` | 12,094.6 | 6,645.4 | **1.820×** | 5,127.3 | 4,820.2 | +6.37% | 7,286.4 | 1.421× |
| `neg-random-16g` | 1,801.9 | 1,347.2 | 1.338× | 1,077.6 | 1,065.3 | +1.16% | 1,992.9 | 1.849× |
| `neg-irregular-16g` | 2,407.9 | 2,456.8 | 0.980× | 2,385.9 | 2,359.7 | +1.11% | 5,548.3 | **2.325×** |

### Table 3: Isolated On-CU Codec Microbenchmark (`results/compfetch-sw/codec_microbench.json`) & Refreshed LLM-KV `CodecFPShuffle` Ablation (`ablation_fpshuffle_llmkv.json`)

- **Isolated 64 KiB On-CU Latency**: `ZeroMask_SkipCRC` **`24.86 us`** (`15.23 + 9.63 us`, `51,930` inst vs `128,882` w/ CRC; **7.1×** faster than `175.3 us` `wg=64`), `BDI_SkipCRC` **`50.71 us`** (`33.96 + 16.75 us`, `100,818` inst vs `176,026` w/ CRC; **4.4×** faster than `222.5 us` `wg=64`), `FPShuffle_SkipCRC_Local` **`58.70 us`** (`38.82 + 19.88 us`, `113,058` inst). Note: `TransformEnd` is stamped before CRC32 finalization, so E2E CRC32 savings (`1.060×–2.325×`) appear in Table 2.
- **LLM-KV `CodecFPShuffle` Ablation**: `contended-llm-4g` `4,770.8 us` (`714,872 B`, `107` hits) vs `zero` `7,954.0 us` (`12.58 MB`, `0` hits, **`1.667×`**, **`-94.32%`** wire) & `bdi` `8,521.1 us` (`12.75 MB`, `0` hits, **`1.786×`**, **`-94.39%`** wire); `oversub-llm-32g` `5,127.3 us` (`714,872 B`, `127` hits) vs `zero` `5,725.6 us` (**`1.117×`**, **`-94.96%`** wire) & `bdi` `5,985.2 us` (**`1.167×`**, **`-94.96%`** wire).

---

## 3. Complementary Track A & Hardware RTL References

- **Track A (`Unified CompFetch-SDMA` + Coupled 89-FF Congestion Gate + Closed-Loop 2-Bit PTE `LIBRA` + Local HBM Compressed Victim Pool)**: See [`results/micro27-tracka/REPORT.md`](results/micro27-tracka/REPORT.md) (**235/235** verified real-ISA runs, `0` VRAM violations).
- **Hardware RTL & 7 nm Scaling**: See [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md) (`iverilog 13.0` + `vvp` `364/364` passed, `348/348` round-trip beats, `0` SRAM, `II=1` `32 GB/s @ 1 GHz`; **Yosys 0.72+post**: `70,885 GE` bidir / `74,061 GE` w/ 256-bit CRC32, `0` memory cells; `<0.0018%` 7 nm literature-grounded scaling estimate incl. 2× SoC margin, NOT post-PnR silicon; Track B `33,120 B` ring = `0.010–0.015 mm²`).
- **MICRO 2027 Rebuttal Matrix**: See [`docs/knowledge-base/micro27-rebuttal-matrix.md`](docs/knowledge-base/micro27-rebuttal-matrix.md).
