# MICRO 2027 Track A Evaluation Report: Unified CompFetch-SDMA (Stage 2B, Zero Phantom DRAM)

- **Total Verified Runs**: 115 / 115 (`all_correct=True`, `zero_phantom_dram=True`, `crc32_clean=True`, `equal_total_vram_parity=True`)
- **Zero Phantom DRAM Guarantees**: `backing_slots_functional_only: false`, `staging_frames_unread: false`, `PeakActiveFrames + PeakPoolFrames <= dest_free_pages`, authentic `mem.Storage` compact/unpack + IEEE 802.3 CRC32 verification, **no** stop-the-world unpack barrier.
- **Fair Baseline Controls**: `migration_ns = 4648`, `page_selective = True`, `maintenance_ns = 500000`, `congestion_window = 100 us / min_pages = 4`, `concurrent_epochs = 2` (on 4-GPU), `eviction = true` across `GRIT`, `T2(B=1)`, `T2+Batch(B<=4, W_max=16 KiB)`, and `T3*`.

## 0. Headline Geomean Speedups (`T3-Unified` vs. All Baselines, `4–32 GB/s` Only)

| Suite | Link | vs. `T1` RDMA | vs. `GRIT` (2p+evict) | vs. `T2` LIBRA (`B=1`, 2p+evict) | vs. Fair `T2+Batch` (`B<=4`, 2p+evict) | Avg Wire Saved |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `O1` Oversubscribed (6 workloads) | 8 GB/s | **1.561x** | **1.048x** | **1.030x** | **1.006x** | 56.0% |
| `O1` Oversubscribed (6 workloads) | 16 GB/s | **1.380x** | **1.033x** | **1.026x** | **0.962x** | 57.7% |
| `O1` Oversubscribed (6 workloads) | 32 GB/s | **1.232x** | **1.025x** | **1.050x** | **1.005x** | 54.1% |
| **All `O1+X1+OX1` Combined (11 workloads)** | 16 GB/s | **1.380x** | **1.033x** | **1.026x** | **0.962x** | 57.7% |
| **All `O1+X1+OX1` Combined (11 workloads)** | 32 GB/s | **1.232x** | **1.025x** | **1.050x** | **1.005x** | 54.1% |

## 1. `O1`: Oversubscribed Multi-GPU Suite (6 Workloads)

| Workload | Link | `T1` (`ns`) | `GRIT` (`ns`) | `T2(B=1)` (`ns`) | `T2+Batch` (`ns`) | **`T3+LinkPTE` (`ns`)** | **`T3-Unified` (`ns`)** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | `T3+LP` vs `T2B` | Mig (`T2/T3`) | BatchEp (`T2B/T3`) | Unpk/Cmp | Wire Saved |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `Oversub_LLMKV_FP32` | 8 GB/s | 3,871,251 | 2,561,239 | 2,546,234 | 2,512,688 | **2,525,041** | **2,432,512** | 1.591x | 1.053x | 1.047x | **1.033x** | **0.995x** | 64/69 | 2/2 | 321/333 | 40.9% |
| `Oversub_LLMKV_FP32` | 16 GB/s | 2,001,300 | 1,466,886 | 1,434,249 | 1,394,024 | **1,308,674** | **1,393,992** | 1.436x | 1.052x | 1.029x | **1.000x** | **1.065x** | 64/69 | 4/3 | 244/256 | 41.7% |
| `Oversub_LLMKV_BF16` | 8 GB/s | 3,871,251 | 2,561,239 | 2,546,234 | 2,512,688 | **2,522,980** | **2,430,749** | 1.593x | 1.054x | 1.048x | **1.034x** | **0.996x** | 64/69 | 2/2 | 329/341 | 47.5% |
| `Oversub_LLMKV_BF16` | 16 GB/s | 2,001,300 | 1,466,886 | 1,434,249 | 1,394,024 | **1,290,360** | **1,392,661** | 1.437x | 1.053x | 1.030x | **1.001x** | **1.080x** | 64/69 | 4/3 | 238/250 | 48.5% |
| `Oversub_LLMKV_BF16` | 32 GB/s | 1,066,448 | 887,614 | 908,902 | 869,877 | **710,367** | **865,860** | 1.232x | 1.025x | 1.050x | **1.005x** | **1.225x** | 64/69 | 3/7 | 188/200 | 54.1% |
| `Oversub_Phased_LLMKV` | 16 GB/s | 1,065,504 | 831,312 | 884,436 | 795,298 | **842,332** | **795,396** | 1.340x | 1.045x | 1.112x | **1.000x** | **0.944x** | 64/69 | 10/8 | 63/75 | 52.2% |
| `Oversub_Stencil2D` | 8 GB/s | 3,361,411 | 2,316,592 | 2,298,407 | 2,281,678 | **2,163,850** | **2,397,276** | 1.402x | 0.966x | 0.959x | **0.952x** | **1.054x** | 56/75 | 5/8 | 1154/1181 | 71.4% |
| `Oversub_Stencil2D` | 16 GB/s | 1,809,232 | 1,441,416 | 1,427,107 | 1,326,778 | **1,205,648** | **1,628,078** | 1.111x | 0.885x | 0.877x | **0.815x** | **1.100x** | 56/75 | 11/10 | 734/761 | 74.4% |
| `Oversub_CSR_SpMV` | 8 GB/s | 3,519,397 | 2,369,175 | 2,256,790 | 2,121,196 | **2,405,946** | **2,106,045** | 1.671x | 1.125x | 1.072x | **1.007x** | **0.882x** | 36/37 | 7/5 | 58/62 | 64.0% |
| `Oversub_CSR_SpMV` | 16 GB/s | 1,817,977 | 1,275,519 | 1,229,093 | 1,128,013 | **1,265,878** | **1,114,507** | 1.631x | 1.144x | 1.103x | **1.012x** | **0.891x** | 36/38 | 7/5 | 78/84 | 71.6% |

## 2. `X1`: Scaled 4-GPU Cross-RC Contention (2 Workloads)

| Workload | Link | `T1` (`ns`) | `GRIT` (`ns`) | `T2(B=1)` (`ns`) | `T2+Batch` (`ns`) | **`T3+LinkPTE` (`ns`)** | **`T3-Unified` (`ns`)** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | `T3+LP` vs `T2B` | Mig (`T2/T3`) | BatchEp (`T2B/T3`) | Unpk/Cmp | Wire Saved |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |

## 3. `OX1`: 4-GPU Shared-RC + 200%+ Oversubscribed Suite (3 Workloads)

| Workload | Link | `T1` (`ns`) | `GRIT` (`ns`) | `T2(B=1)` (`ns`) | `T2+Batch` (`ns`) | **`T3+LinkPTE` (`ns`)** | **`T3-Unified` (`ns`)** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | `T3+LP` vs `T2B` | Mig (`T2/T3`) | BatchEp (`T2B/T3`) | Unpk/Cmp | Wire Saved |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |

## 4. `A1`: 7-Tier Progressive Mechanism Ablation

| Workload | Link | `T1` | `GRIT` | `T2(B=1)` | `T2+Batch` | `T3-WireSuper` | `T3+LinkPTE` | **`T3-Unified`** | `T3U` vs `T2B` |
| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: |

## 5. `M1` Classic `W1–W7` (`16 GB/s`, `page_selective=True`)

| Workload | `T0` | `T1` | `GRIT` | `T2(B=1)` | `T2+Batch` | **`T3-Unified`** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | Wire Saved |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: |

## 6. `M3`: Stateless `0-SRAM` Codec Ablation (`8 GB/s`, Per-Migrated-Page)

| Data Profile | `T2` (`B/pg`) | `zero` | `bdi` | `lz4` | `fpshuffle` | **`stateless`** | `adaptive` | Per-Page DMA Speedup |
| :--- | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |

## 7. `M4`: Negative Controls (`N1–N3`, `N2_Oversub_Adversarial`)

| Control | Link | `T2` (`ns`) | **`T3-Unified` (`ns`)** | Overhead | Unpacks | Verdict |
| :--- | :---: | ---: | ---: | :---: | :---: | :---: |
