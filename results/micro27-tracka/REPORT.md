# MICRO 2027 Track A Evaluation Report: Unified CompFetch-SDMA vs. GRIT & LIBRA

- **Total Verified Runs**: 235 / 235 (`all_correct=True`, `equal_total_vram_parity=True`, IEEE 802.3 CRC32 verified)
- **Unified Hardware Architecture**: Stateless inline 0-SRAM SDMA filter (`Zero-Mask + BDI + BF16/FP16/FP32 Exponent-Byte-Shuffle`, `15 ns / 32 GB/s`, `4,096 B` coalescing, `FlitAwareGate`) + Coupled 89-FF Congestion Gate (`min_pages = 8` in a `1 ms` sliding window on remote candidate evaluations) + Closed-Loop 2-Bit PTE/64 KiB-fragment LIBRA feedback + Local HBM Compressed Victim Pool (`512 B` extents, `16 B`/page metadata + `2`-frame staging charged inside Equal-Total-VRAM quota, real HBM+SDMA local unpack timing, Elastic Reclamation)
- **Uniform Fair Methodology**: `migration_ns = 4648` across ALL workloads and links, `page_selective = True` across ALL `GRIT`/`T2`/`T3*` runs (including `W1–W7` and `M4`), and periodic maintenance `-maintenance-ns 500000` (`500 us`) enabled on ALL `GRIT`, `T2`, and `T3*` runs.
- **Interconnects**: Realistic PCIe Gen 3 x4 (`4 GB/s`), Gen 3 x8 (`8 GB/s`), Gen 3 x16 (`16 GB/s`), Gen 4 x16 (`32 GB/s`)

## 0. Headline Geomean Speedups (Unified `CompFetch-SDMA` across Oversubscribed + Cross-RC Suites)

| Scope | Link | vs. `T1` RDMA | vs. `GRIT` (HPCA '24) | vs. `T2` LIBRA (ISCA '26) | Avg Wire Saved |
| :--- | :---: | :---: | :---: | :---: | :---: |
| Oversubscribed (5 workloads) | 8 GB/s | **1.824x** | **1.220x** | **1.251x** | 23.7% |
| Oversubscribed (5 workloads) | 16 GB/s | **1.533x** | **1.131x** | **1.163x** | 21.6% |
| Oversubscribed (5 workloads) | 32 GB/s | **1.240x** | **1.027x** | **1.033x** | 30.7% |
| 4-GPU Cross-RC (2 workloads) | 4 GB/s | **2.209x** | **0.983x** | **1.067x** | 56.2% |
| 4-GPU Cross-RC (2 workloads) | 8 GB/s | **1.764x** | **1.015x** | **1.047x** | 61.8% |
| 4-GPU Cross-RC (2 workloads) | 16 GB/s | **1.187x** | **1.020x** | **1.022x** | 67.6% |
| 4-GPU Cross-RC (2 workloads) | 32 GB/s | **0.799x** | **1.038x** | **1.009x** | 62.8% |
| **All O1+X1 Combined (7 workloads)** | 8 GB/s | **1.807x** | **1.157x** | **1.189x** | 34.6% |
| **All O1+X1 Combined (7 workloads)** | 16 GB/s | **1.425x** | **1.098x** | **1.121x** | 34.8% |
| **All O1+X1 Combined (7 workloads)** | 32 GB/s | **1.094x** | **1.030x** | **1.026x** | 39.8% |

> **X1 @ 32 GB/s (PCIe Gen 4 x16) Note**: On fast 32 GB/s links with small/moderate contention, direct RDMA (`T1`) can outperform migration-based policies (`T2`/`GRIT`/`T3`). Per-workload ratios — `XRC4_BlockSparse`: vs T1 **0.799x**, vs GRIT **1.028x**, vs T2 **1.012x**; `XRC4_BF16_KV`: vs T1 **0.798x**, vs GRIT **1.048x**, vs T2 **1.006x**.

## 1. O1: Oversubscribed Multi-GPU Suite (`200%–239%` VRAM Oversubscription, Equal-Total-VRAM Parity)

> **Backing-Slots Note (`backing_slots_functional_only`)**: For `O1` `T3_Unified` runs, unmodified MGPUSim CU/L1/L2/MMU/TLB address decompressed virtual pages directly, so the simulator retains up to `4x` functional backing slots solely for functional correctness (NOT modeled as free extra DRAM). PPC strictly enforces `PeakDataBytes + PeakMetaBytes + PeakStagingBytes <= dest_free_pages * 4096` and reports `backing_slots_functional_only: true` in `run.json` / `results.csv`.

| Workload | Link | `T1` RDMA (`ns`) | `GRIT` (`ns`) | `T2` LIBRA (`ns`) | **`T3-Unified` (`ns`)** | **`T3` vs `T1`** | **`T3` vs `GRIT`** | **`T3` vs `T2`** | Mig (`GRIT`/`T2`/`T3`) | Pool (`c`/`u`, Peak/Budget B) | Local Unpacks | Wire Saved |
| :--- | :---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `Oversub_LLMKV_FP32` | 8 GB/s | 3,871,251 | 2,557,991 | 2,594,841 | **2,038,963** | **1.899x** | **1.255x** | **1.273x** | 63/61/90 | 57c/33u (261,120/262,144) | 285 | 17.4% |
| `Oversub_LLMKV_FP32` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | **1,197,758** | **1.671x** | **1.222x** | **1.261x** | 60/54/97 | 71c/26u (261,632/262,144) | 355 | 2.6% |
| `Oversub_LLMKV_FP32` | 32 GB/s | 1,066,448 | 884,454 | 882,749 | **839,148** | **1.271x** | **1.054x** | **1.052x** | 63/62/112 | 101c/11u (262,144/262,144) | 505 | 6.3% |
| `Oversub_LLMKV_BF16` | 8 GB/s | 3,871,251 | 2,557,991 | 2,594,841 | **1,712,608** | **2.260x** | **1.494x** | **1.515x** | 63/61/107 | 91c/16u (261,632/262,144) | 455 | 15.1% |
| `Oversub_LLMKV_BF16` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | **1,194,592** | **1.675x** | **1.225x** | **1.264x** | 60/54/97 | 71c/26u (261,632/262,144) | 355 | 13.9% |
| `Oversub_LLMKV_BF16` | 32 GB/s | 1,066,448 | 884,454 | 882,749 | **836,202** | **1.275x** | **1.058x** | **1.056x** | 63/62/112 | 101c/11u (262,144/262,144) | 505 | 18.1% |
| `Oversub_Stencil2D` | 8 GB/s | 3,361,411 | 2,314,221 | 2,487,647 | **1,906,554** | **1.763x** | **1.214x** | **1.305x** | 51/45/87 | 45c/42u (229,376/229,376) | 495 | 49.0% |
| `Oversub_Stencil2D` | 16 GB/s | 1,809,232 | 1,439,107 | 1,494,716 | **1,324,498** | **1.366x** | **1.087x** | **1.129x** | 44/40/88 | 46c/42u (229,376/229,376) | 506 | 48.6% |
| `Oversub_Stencil2D` | 32 GB/s | 1,032,885 | 930,001 | 975,398 | **1,030,956** | **1.002x** | **0.902x** | **0.946x** | 44/42/90 | 49c/41u (229,376/229,376) | 539 | 52.3% |
| `Oversub_CSR_SpMV` | 8 GB/s | 3,519,397 | 2,368,185 | 2,396,883 | **2,029,801** | **1.734x** | **1.167x** | **1.181x** | 33/32/42 | 12c/30u (147,456/147,456) | 60 | 25.0% |
| `Oversub_CSR_SpMV` | 16 GB/s | 1,817,977 | 1,274,417 | 1,289,086 | **1,126,710** | **1.614x** | **1.131x** | **1.144x** | 33/32/42 | 12c/30u (147,456/147,456) | 60 | 35.1% |
| `Oversub_CSR_SpMV` | 32 GB/s | 967,371 | 732,896 | 723,856 | **661,378** | **1.463x** | **1.108x** | **1.094x** | 33/34/45 | 17c/28u (147,456/147,456) | 85 | 57.7% |
| `Oversub_Mixed` | 8 GB/s | 3,871,251 | 2,557,991 | 2,594,841 | **2,513,203** | **1.540x** | **1.018x** | **1.032x** | 63/61/65 | 5c/60u (261,632/262,144) | 25 | 11.8% |
| `Oversub_Mixed` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | **1,458,300** | **1.372x** | **1.004x** | **1.036x** | 60/54/60 | 0c/60u (245,760/262,144) | 0 | 8.1% |
| `Oversub_Mixed` | 32 GB/s | 1,066,448 | 884,454 | 882,749 | **862,696** | **1.236x** | **1.025x** | **1.023x** | 63/62/76 | 19c/57u (261,632/262,144) | 95 | 18.8% |

## 2. X1: Scaled 4-GPU Cross-RC Contention (`128` Pages, `12` Passes, `GPU1->3` & `GPU2->4`)

| Workload | Link | `T0` UVM (`ns`) | `T1` RDMA (`ns`) | `GRIT` (`ns`) | `T2` LIBRA (`ns`) | **`T3-Unified` (`ns`)** | **`T3` vs `T1`** | **`T3` vs `GRIT`** | **`T3` vs `T2`** | Wire (`GRIT/T2 -> T3`) | **Wire Saved** | Mig (`GRIT`/`T2`/`T3`) |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `XRC4_BlockSparse` | 4 GB/s | — | 3,385,308 | 1,511,493 | 1,503,273 | **1,419,150** | **2.385x** | **1.065x** | **1.059x** | 460,544 -> 113,725 | **75.3%** | 112/112/112 |
| `XRC4_BlockSparse` | 8 GB/s | — | 1,798,788 | 1,038,647 | 1,024,187 | **979,775** | **1.836x** | **1.060x** | **1.045x** | 497,552 -> 119,878 | **75.9%** | 120/121/121 |
| `XRC4_BlockSparse` | 16 GB/s | 1,013,121 | 1,006,796 | 865,901 | 874,594 | **852,687** | **1.181x** | **1.015x** | **1.026x** | 481,104 -> 84,084 | **82.5%** | 124/117/117 |
| `XRC4_BlockSparse` | 32 GB/s | — | 611,327 | 787,062 | 774,416 | **765,410** | **0.799x** | **1.028x** | **1.012x** | 472,880 -> 95,818 | **79.7%** | 121/115/115 |
| `XRC4_BF16_KV` | 4 GB/s | — | 3,368,089 | 1,494,334 | 1,770,104 | **1,646,706** | **2.045x** | **0.907x** | **1.075x** | 390,640 -> 245,818 | **37.1%** | 112/95/100 |
| `XRC4_BF16_KV` | 8 GB/s | — | 1,782,431 | 1,022,383 | 1,102,618 | **1,051,621** | **1.695x** | **0.972x** | **1.048x** | 435,872 -> 227,826 | **47.7%** | 120/106/110 |
| `XRC4_BF16_KV` | 16 GB/s | 998,621 | 990,929 | 850,365 | 845,386 | **830,480** | **1.193x** | **1.024x** | **1.018x** | 497,552 -> 235,032 | **52.8%** | 125/121/122 |
| `XRC4_BF16_KV` | 32 GB/s | — | 595,641 | 782,119 | 750,518 | **746,092** | **0.798x** | **1.048x** | **1.006x** | 435,872 -> 236,028 | **45.8%** | 124/106/109 |

## 3. A1: 6-Tier Progressive Mechanism Ablation (`T1` -> `GRIT` -> `T2` -> `T3-WireOnly` -> `T3+2BitPTE` -> `T3-Unified`)

| Workload | Link | `T1` RDMA (`ns`) | `GRIT` (`ns`) | `T2` LIBRA (`ns`) | `T3-WireOnly` (`ns`) | `T3+2BitPTE` (`ns`) | **`T3-Unified` (`ns`)** | WireOnly vs T2 | +2BitPTE vs T2 | **+HBM Pool vs T2** |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: |
| `Oversub_LLMKV_FP32` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | 1,505,880 | 1,505,880 | **1,197,758** | 1.003x | 1.003x | **1.261x** |
| `Oversub_LLMKV_FP32` | 32 GB/s | 1,066,448 | 884,454 | 882,749 | 880,661 | 880,661 | **839,148** | 1.002x | 1.002x | **1.052x** |
| `Oversub_LLMKV_BF16` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | 1,505,078 | 1,505,078 | **1,194,592** | 1.003x | 1.003x | **1.264x** |
| `Oversub_Stencil2D` | 16 GB/s | 1,809,232 | 1,439,107 | 1,494,716 | 1,488,636 | 1,488,636 | **1,324,498** | 1.004x | 1.004x | **1.129x** |
| `Oversub_CSR_SpMV` | 16 GB/s | 1,817,977 | 1,274,417 | 1,289,086 | 1,286,357 | 1,252,733 | **1,126,710** | 1.002x | 1.029x | **1.144x** |
| `Oversub_Mixed` | 16 GB/s | 2,001,300 | 1,463,752 | 1,510,304 | 1,506,118 | 1,508,650 | **1,458,300** | 1.003x | 1.001x | **1.036x** |
| `XRC4_BF16_KV` | 8 GB/s | 1,782,431 | 1,022,383 | 1,102,618 | 1,077,396 | 1,051,602 | **1,051,621** | 1.023x | 1.049x | **1.048x** |
| `XRC4_BF16_KV` | 4 GB/s | 3,368,089 | 1,494,334 | 1,770,104 | 1,733,304 | 1,646,706 | **1,646,706** | 1.021x | 1.075x | **1.075x** |

## 4. M1 Classic `W1–W7` (16 GB/s PCIe Gen 3 x16, `page_selective=True`, Coupled Congestion Gate)

| Workload | `T0` UVM (`ns`) | `T1` RDMA (`ns`) | `GRIT` (`ns`) | `T2` LIBRA (`ns`) | **`T3-Unified` (`ns`)** | **`T3` vs `T1`** | `T3` vs `GRIT` | `T3` vs `T2` | Mig (`GRIT`/`T2`/`T3`) | Wire (`T2 -> T3`) | Wire Saved |
| :--- | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `W1_shared_2gpu` | 2,008,200 | 1,958,748 | 1,991,620 | 1,991,620 | **1,986,304** | **0.986x** | 1.003x | **1.003x** | 32/32/32 | 131,584 -> 35,273 | 73.2% |
| `W2_shared_4gpu_pair` | 4,933,048 | 4,514,068 | 4,817,160 | 4,817,160 | **4,817,160** | **0.937x** | 1.000x | **1.000x** | 128/128/128 | 526,336 -> 526,336 | 0.0% |
| `W3_shared_coord_changing` | 5,583,552 | 5,535,892 | 5,581,004 | 5,531,748 | **5,519,802** | **1.003x** | 1.011x | **1.002x** | 32/76/77 | 312,512 -> 128,093 | 59.0% |
| `W4a_filterbank_16k` | 376,552 | 68,626 | 309,406 | 98,836 | **98,836** | **0.694x** | 3.130x | **1.000x** | 64/9/9 | 37,008 -> 37,008 | 0.0% |
| `W5_cascade_fir_32k` | 386,200 | 81,348 | 305,176 | 81,430 | **81,430** | **0.999x** | 3.748x | **1.000x** | 60/0/0 | 0 -> 0 | 0.0% |
| `W6_conv2d_126` | 26,776 | 16,294 | 20,608 | 16,278 | **16,278** | **1.001x** | 1.266x | **1.000x** | 3/0/0 | 0 -> 0 | 0.0% |
| `W7_transpose_512_dist` | 2,060,238 | 86,057 | 870,374 | 86,344 | **86,217** | **0.998x** | 10.095x | **1.001x** | 195/0/0 | 0 -> 0 | 0.0% |

## 5. M3: Stateless BF16/FP16/FP32 Exponent-Byte-Shuffle Codec Ablation (`8 GB/s`, Per-Migrated-Page Normalized)

| Data Profile | `T2` Wire (`B/pg`) | `zero` Saved | `bdi` Saved | `lz4` Saved | `fpshuffle` Saved | **`stateless` (0-SRAM) Saved** | `adaptive` Saved | `stateless` Per-Page DMA Speedup |
| :--- | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `bf16-kv` | 4,112 | 0.0% | 0.0% | 0.0% | 26.9% | **26.9%** | 26.9% | **1.083x** |
| `bf16-kv-sparse` | 4,112 | 22.9% | 22.1% | 22.8% | 60.0% | **60.0%** | 60.0% | **1.238x** |
| `fp32-kv` | 4,112 | 0.0% | 0.0% | 0.0% | 52.8% | **52.8%** | 52.8% | **1.199x** |
| `fp16-kv` | 4,112 | 0.0% | 0.0% | 0.0% | 43.8% | **43.8%** | 43.8% | **1.156x** |
| `block-sparse` | 4,112 | 42.7% | 91.7% | 48.7% | 93.4% | **93.4%** | 97.6% | **1.443x** |
| `gradient` | 4,112 | 0.0% | 31.1% | 0.0% | 61.4% | **61.4%** | 61.4% | **1.244x** |
| `structured` | 4,112 | 3.1% | 0.0% | 98.2% | 46.5% | **46.5%** | 98.2% | **1.168x** |
| `adversarial` | 4,112 | 0.0% | 0.0% | 0.0% | 0.0% | **0.0%** | 0.0% | **1.000x** |

## 6. M4: Incompressible, Oversubscribed Adversarial & Stationary Negative Controls (`N1–N3`, `N2_Oversub_Adversarial`)

| Control | Link | `T2` (`ns`) | **`T3-Unified` (`ns`)** | **E2E Overhead** | Pool (`c`/`u`, Meta B) | Local Unpacks | Verdict |
| :--- | :---: | ---: | ---: | :---: | :---: | :---: | :---: |
| `N1_owner_continues` | 16 GB/s | 7,038,714 | **7,038,714** | **+0.0000%** | 0c/0u (0 B) | 0 | **PASS (<=0.1%)** |
| `N3_partitioned_stationary` | 16 GB/s | 12,276 | **12,276** | **+0.0000%** | 0c/0u (0 B) | 0 | **PASS (<=0.1%)** |
| `N2_adversarial_W1` | 8 GB/s | 2,060,060 | **2,060,064** | **+0.0002%** | 0c/32u (0 B) | 0 | **PASS (<=0.1%)** |
| `N2_adversarial_W1` | 16 GB/s | 1,991,620 | **1,991,664** | **+0.0022%** | 0c/32u (0 B) | 0 | **PASS (<=0.1%)** |
| `N2_adversarial_LLMKV` | 8 GB/s | 235,358 | **235,358** | **+0.0000%** | 0c/30u (0 B) | 0 | **PASS (<=0.1%)** |
| `N2_adversarial_LLMKV` | 16 GB/s | 208,038 | **208,032** | **-0.0029%** | 0c/32u (0 B) | 0 | **PASS (<=0.1%)** |
| `N2_Oversub_Adversarial` | 8 GB/s | 1,298,117 | **1,298,007** | **-0.0085%** | 0c/64u (0 B) | 0 | **PASS (<=1.0%)** |
| `N2_Oversub_Adversarial` | 16 GB/s | 863,048 | **843,957** | **-2.2120%** | 0c/64u (0 B) | 0 | **PASS (<=1.0%)** |
| `N2_Oversub_Adversarial` | 32 GB/s | 615,360 | **617,075** | **+0.2787%** | 0c/64u (0 B) | 0 | **PASS (<=1.0%)** |
