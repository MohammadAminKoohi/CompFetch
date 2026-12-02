# Validated Multi-GPU Benchmark Design & Configuration Specification

**Project**: CompFetch + LIBRA (`MultiGpu-Simulator`: `akita` & `mgpusim`)  
**Version**: 2.0 (Post-Audit Validated Protocol)  
**Target Architecture**: 2x / 4x AMD Radeon R9 Nano GPUs (GCN3 ISA, 64 CUs/GPU @ 1.0 GHz, 4 GB HBM/GPU, 4 KB pages)  
**Purpose**: Define a scientifically rigorous, reproducible benchmark suite that cleanly isolates **DemandVisibility (RDMA)**, **LIBRA proactive page migration**, and **CompFetch inline DMA compression** without apples-to-apples baseline leaks, migration-count variance confounding, or uncontended mocked codec delays.

---

## 1. Scientific Validity Rules (Non-Negotiable Invariants)

Every published experiment must satisfy all six invariants below. Any run violating an invariant is rejected from headline speedup tables.

### 1.1 Matched Four-Tier Ablation Ladder
Never attribute a jump from `-mode off` directly to LIBRA prefetching or CompFetch compression. Every workload must be evaluated across all four matched tiers under identical `-link-cycles`, `-pcie-version`, and `-data-profile` flags:

| Tier ID | Mechanism Active | Exact `libra-performance` Flags | What the Delta Isolates |
| :--- | :--- | :--- | :--- |
| **`T0`** | Stock MGPUSim on-demand 4 KB page-fault migration | `-mode off` | Reference only (legacy demand paging) |
| **`T1`** | `DemandVisibility` direct remote RDMA reads (no migration policy) | `-mode visibility` | `T0 -> T1`: Pure RDMA / visibility gain (NOT prefetch or compression) |
| **`T2`** | `DemandVisibility` + LIBRA proactive migration, uncompressed | `-mode count-combined -counter-lookups -restart-overlap` | `T1 -> T2`: Pure LIBRA prefetch/migration gain |
| **`T3`** | `DemandVisibility` + LIBRA + CompFetch inline compression | `T2` + `-compression -compression-codec <codec>` | `T2 -> T3`: **Pure CompFetch compression impact** |

> **Hard Attribution Rule**: If `migrations == 0` or `pmc_compressed_chunks == 0` in `T3`, the workload **cannot** be reported as a CompFetch compression speedup (it is classified as an RDMA-dominant or overhead-neutral validation case).

### 1.2 Determinism & Migration-Count Parity
- **Zero-variance check**: Run each configuration for `N = 3` independent executions (or verify bit-exact deterministic replay across runs). Report median, min, max, and relative standard deviation (RSD).
- **Migration parity check**: When comparing `T2` vs. `T3`, record `migrations`, `migration_bytes`, and `pmc_compressed_chunks`.
  - If `migrations(T3) != migrations(T2)`, the timing delta includes **policy-feedback drift** (different pages migrated), not just wire compression. Report both raw end-to-end speedup and normalized **per-migrated-page service latency** (`migration_total_ns / migrations`).
  - Any `T2` vs. `T3(0% compressible)` pair must agree within `<= 2%` in `migrations`; otherwise the run is flagged as confounded by simulator non-determinism.

### 1.3 Post-Producer Compressibility Verification
In multi-stage pipelines (such as 16-tap FIR in `filterbank.go`), the data migrated over PCIe is the **producer kernel's output**, not the raw host seed.
- **Known bug to avoid**: Element-strided sparsity (`i % 8 == 0` in `ProfileSparse` or per-100-element sparsity in `ProfileSensitivity`) gets smeared into dense non-zeros by a 16-tap FIR kernel.
- **Requirement**: Use **block-granular** (contiguous `>= 256`-float / 1 KB zero runs) or **1-tap identity handoff** (`-shared-handoff`, where `seed -> shared` is 1:1) when sweeping compressibility. Always log the **measured wire compression ratio** on the migrated payload:
  $$\text{WireCR} = \frac{\text{TotalUncompressedBytes}}{\text{TotalCompressedBytes} + \text{UncompressedFallbackBytes}}$$

### 1.4 Two Strictly Separated Codec Timing Tracks
Never mix hardware-ASIC codec assumptions with GPU-shader-executed codec measurements:

- **Track A — Dedicated Hardware DMA Codec (`WithPMCCompression` in `pmc.go`)**:
  - Models an inline ASIC compression/decompression engine inside the Page Migration Controller (PMC).
  - **Mandatory prerequisite fix before running Track A**: Replace the uncontended timestamp shift (`WithSendTime(now + 15ns)`) in `mgpusim/timing/pagemigrationcontroller/pmc.go` with a **finite-throughput, queued pipeline stage** parameterized by `(pipeline_latency_ns, engine_throughput_GBps, max_inflight_chunks)` so concurrent 64 B chunks experience realistic queueing and backpressure.
  - Report results explicitly as **"Dedicated PMC Hardware Codec"** with assumed `(latency, throughput)` stated in every table caption.

- **Track B — Instruction-Executed GPU Codec (`WithPhysicalCompression` in `benchmarks/phase2/`)**:
  - Executes actual `gfx803` OpenCL compression, decompression, and CRC32 instructions (`compression/kernels/persistent.cl`) on GPU CUs with the finite DMA frontend (`timing/compression/physical.Controller`).
  - No mocked codec delay; captures real CU instructions, L2/HBM queue traffic, and VRAM overhead.
  - Report results separately as **"GPU-Executed Software Codec"**.

### 1.5 No Ideal Links in Performance Benchmarks
- `-link-cycles 0` (`IsIdeal: true` / `sim.DirectConnection`) is **strictly prohibited** in all performance evaluations.
- Every PCIe run must explicitly specify `-pcie-version` and `-link-cycles > 0`, with 20 B request headers, 16 B response headers, and 4 B IEEE 802.3 CRC32 framing enabled.

### 1.6 Mandatory Verification & Negative Controls
- Every run must emit `"correct": true` and `"complete": true` against CPU golden references and pass CRC32 checks on 100% of compressed chunks.
- Every suite run must include all three negative controls (`N1` owner-continues, `N2` adversarial high-entropy noise, `N3` stationary partitioned).

---

## 2. Pre-Flight Code Prerequisites

Before executing the suite below, apply these three targeted simulator fixes so the measurements are clean:

1. **Deterministic Arbitration & Map Ordering Audit**:
   - Eliminate Go map-iteration non-determinism in LIBRA/PMC/driver scheduling paths that caused identical 0%-compressed Filterbank runs to vary between `4`, `5`, `7`, and `8` migrated pages (`145–200 µs`).
   - Verify with a regression test: 3 back-to-back runs of `W1` and `W4` must produce identical `work_ns` and `migrations`.
2. **Finite-Throughput Codec Pipeline in `pmc.go` (Track A)**:
   - Add CLI/builder parameters:
     - `-codec-latency-ns` (default `15`, sweep `{15, 30}`)
     - `-codec-throughput-gbps` (default `32`, sweep `{16, 32, 64}`)
   - Enforce `nextFreeTime = max(now, engineFreeUntil) + chunkServiceTime` plus pipeline latency `codecLatency` on both compress (source PMC) and decompress (destination PMC) engines, plus a bounded inflight queue.
3. **Block-Granular Sparsity & Sensitivity in `mgpusim/samples/libra-performance/data_profile.go`**:
   - Add `block-sparse` (contiguous 256-float / 1 KB zero blocks at 87.5% zero density so 16-tap FIR preserves >80% zero chunks) and change `sensitivity` to zero whole 64 B (16-float) chunks (or 256-float blocks when `fir-bank` is active) so `ratio` accurately controls post-producer chunk compressibility.

---

## 3. Hardware, Interconnect, and Codec Parameter Profiles

### 3.1 Fixed GPU Hardware Baseline
| Parameter | Value | Simulator Reference |
| :--- | :--- | :--- |
| GPU Architecture | AMD Radeon R9 Nano (GCN3 / `gfx803`) | `samples/runner/timingplatform.go` |
| GPU Count | `2` (pair workloads) or `4` (full topology) | `-num-gpus 2\|4` |
| Compute Units | 64 CUs / GPU @ 1.0 GHz | `R9NanoPlatformBuilder` |
| Memory Subsystem | 4 GB HBM / GPU, 16 DRAM channels/GPU, 2 MB L2/GPU | `akita/mem/dram` |
| Cache Line / DMA Chunk | 64 bytes | `pmc.go` (`onDemandPagingDataTransferSize`) |
| Virtual Page Size | 4,096 bytes (`-log2-page-size 12`, 64 chunks/page) | `main.go` |
| PCIe Switch Latency | 140 ns / switch stage (420 ns across Root Complex) | `pcie.go:WithSwitchLatency(140)` |
| MMU Page Walk Latency | 100 cycles (fixed across all tiers `T0`–`T3`) | `timingplatform.go` |
| TLP Wire Framing | 20 B req header, 16 B rsp header, 4 B CRC32 | `pmcprotocol.go` |

### 3.2 Interconnect Link Profiles
Evaluating multiple bandwidth points exposes the exact **bandwidth-crossover regime** where wire savings exceed codec delay:

| Link Profile ID | Physical Standard | Exact Flags | Effective Link Rate | 64 B Flit Service | Purpose |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **`L_G3_X4`** | PCIe Gen 3 x4 (congested / oversubscribed link) | `-pcie-version 3 -link-cycles 16` | ~4 GB/s | 16 cycles (16 ns) | Bandwidth-bound crossover test |
| **`L_G3_X8`** | PCIe Gen 3 x8 (bifurcated multi-GPU riser) | `-pcie-version 3 -link-cycles 8` | ~8 GB/s | 8 cycles (8 ns) | Mid-bandwidth multi-GPU server |
| **`L_G3_X16`** | PCIe Gen 3 x16 (standard baseline) | `-pcie-version 3 -link-cycles 4` | ~16 GB/s | 4 cycles (4 ns) | Primary Gen 3 evaluation |
| **`L_G4_X16`** | PCIe Gen 4 x16 (modern workstation/server) | `-pcie-version 4 -link-cycles 2` | ~32 GB/s | 2 cycles (2 ns) | High-bandwidth ceiling test |

### 3.3 Track A Codec Engine Profiles (`WithPMCCompression`)
| Codec Profile ID | Algorithm Flag | Pipeline Latency (Comp / Decomp) | Engine Throughput | Role |
| :--- | :--- | :---: | :---: | :--- |
| **`C_ADAPT_FAST`** | `-compression-codec adaptive` | 15 ns / 15 ns | 32 GB/s | Primary ASIC DMA codec target |
| **`C_ADAPT_MOD`** | `-compression-codec adaptive` | 30 ns / 30 ns | 16 GB/s | Conservative ASIC codec sensitivity |
| **`C_ZERO`** | `-compression-codec zero` | 8 ns / 8 ns | 64 GB/s | Ultra-low-latency Zero-Mask hardware |
| **`C_BDI`** | `-compression-codec bdi` | 15 ns / 15 ns | 32 GB/s | Base-Delta-Immediate hardware |
| **`C_LZ4`** | `-compression-codec lz4` | 25 ns / 20 ns | 16 GB/s | Dictionary / repeated-record hardware |

*(Note: If `-codec-latency-ns` and `-codec-throughput-gbps` are not yet split per codec, run `C_ADAPT_FAST` and `C_ADAPT_MOD` uniformly across all codecs first and clearly label the shared timing parameter.)*

---

## 4. Data Compressibility Profiles

All inputs are generated deterministically with fixed seeds so every tier (`T0`–`T3`) processes identical byte streams:

| Profile ID | Flag(s) | Exact Pattern Specification | Target Codec | Expected Wire CR | Survives 16-tap FIR? |
| :--- | :--- | :--- | :--- | :---: | :---: |
| **`P0_DEFAULT`** | `-data-profile default` | Native kernel input (benchmark baseline) | Adaptive | Workload-dependent | Yes |
| **`P1_BLOCK_SPARSE`** | `-data-profile block-sparse` | Contiguous 256-float (1 KB) blocks: 7 of 8 blocks are `0.0`, 1 of 8 is non-zero activations (87.5% zero) | `zero` / `bdi` | ~4.0x–6.0x | **Yes** (>80% chunks zero) |
| **`P2_GRADIENT`** | `-data-profile gradient` | Piecewise smooth float32 gradient `base + (i%16)*0.125` per 64 B chunk | `bdi` | ~2.5x–3.5x | **Yes** (smooth output) |
| **`P3_STRUCTURED`** | `-data-profile structured` | Repeating 16-float (64 B) structured telemetry/record pattern | `lz4` | ~3.0x–8.0x | Partial (use on 1-tap `W1`–`W3`) |
| **`P4_SWEEP`** | `-data-profile sensitivity -compressibility-ratio <r>` | `r ∈ {0.00, 0.25, 0.50, 0.75, 0.90, 1.00}` fraction of whole 256-float blocks set to `0.0`; remainder PRNG (seed `987654321`) | Adaptive | `1.0x` to `~8.0x` | **Yes** (block-granular) |
| **`P5_ADVERSARIAL`** | `-data-profile adversarial` | High-entropy PRNG float32 (seed `123456789`, finite non-NaN), 0% compressible | Raw fallback | **1.00x** (0% expansion) | **Yes** |

---

## 5. Benchmark Workload Suite

### 5.1 Suite 1 — High-Migration Multi-GPU Workloads (Primary Track A Evaluation)
These workloads are specifically chosen because they **actually trigger substantial cross-GPU page migrations** under LIBRA (`migrations >= 16` pages), enabling valid `T2 -> T3` compression measurement.

| Workload ID | Name & Access Pattern | GPUs | Unified Footprint | Exact Base Flags (`libra-performance`) | Preserves Input Profile? | Primary Question Answered |
| :--- | :--- | :---: | :---: | :--- | :---: | :--- |
| **`W1`** | **Shared Handoff (2-GPU Pair)**<br>Producer writes unified buffer (1-tap), consumer trains locally (4x) then consumes unified buffer (4x) | 2 | 128 KiB<br>(32 pages,<br>2,048 chunks) | `-num-gpus 2 -length 32768 -shared-handoff -unified -epoch-visibility` | **Exact 1:1** (`NumTaps=1`) | Cleanest controlled test of `T1 -> T2 -> T3` and compressibility sweep (`P4_SWEEP`) |
| **`W2`** | **Independent-Pair Shared Handoff (4-GPU)**<br>Two concurrent producer->consumer pairs (`GPU1->GPU2`, `GPU3->GPU4`) in pair rounds | 4 | 512 KiB<br>(128 pages,<br>8,192 chunks) | `-num-gpus 4 -length 65536 -shared-handoff -pair-rounds -unified -epoch-visibility` | **Exact 1:1** (`NumTaps=1`) | High-volume multi-pair migration scaling and codec/link contention |
| **`W3`** | **Coordinated Changing Handoff (4-GPU)**<br>Dynamic ownership transfer across 4 GPUs with coordinated epochs | 4 | 128 KiB<br>(32 pages,<br>2,048 chunks) | `-num-gpus 4 -length 32768 -shared-handoff -shared-coordination -changing-handoff -unified -epoch-visibility` | **Exact 1:1** | Behavior under multi-phase ownership churn & epoch barriers |
| **`W4`** | **Large 2-Branch Filterbank (4-GPU Cross-RC)**<br>4-GPU frontend FIR followed by peer branch A (`i^1`, leaf switch) and peer branch B (`i^2`, **Root Complex**) | 4 | **1,024 KiB**<br>(256 pages,<br>16,384 chunks) | `-num-gpus 4 -fir-bank 2 -length 65536 -unified -epoch-visibility` | Block-safe (`P1`, `P2`, `P4`) | Realistic cross-Root-Complex PCIe saturation (1 MiB working set) |

### 5.2 Suite 2 — Application Kernels (RDMA vs. Migration Attribution)
These workloads verify real multi-GPU application behavior and explicitly separate `T0 -> T1` (RDMA) from `T1 -> T2` (LIBRA) and `T2 -> T3` (CompFetch).

| Workload ID | Name & Domain | GPUs | Unified Footprint | Exact Base Flags (`libra-performance`) | Expected Regime |
| :--- | :--- | :---: | :---: | :--- | :--- |
| **`W5`** | **Cascaded FIR 32K** (Two-stage signal pipeline) | 4 | 256 KiB (64 pages) | `-num-gpus 4 -fir-cascade -length 32768 -unified -epoch-visibility` | Check `migrations`; if `0`, report as RDMA-dominant (`T0 -> T1`) |
| **`W6`** | **2D Convolution 126** (Vision halo reads) | 4 | 64 KiB (16 pages) | `-num-gpus 4 -convolution-width 126 -unified -epoch-visibility` | Halo boundary traffic; verify `T1` vs `T2` vs `T3` |
| **`W7`** | **Distributed Unified Transpose 512** (Linear algebra) | 4 | 1,024 KiB (256 pages) | `-num-gpus 4 -transpose-width 512 -unified -epoch-visibility -transpose-distributed-unified` | Large cross-GPU strided traffic (256 pages) |

### 5.3 Suite 3 — Mandatory Negative Controls
Every full benchmark run must execute and pass all three negative controls:

| Control ID | Name | Exact Base Flags (`libra-performance`) | Data Profile | Pass Criterion |
| :--- | :--- | :--- | :--- | :--- |
| **`N1`** | **Owner-Continues** (Active writer stays on owner GPU) | `-num-gpus 4 -length 32768 -shared-handoff -owner-continues -unified -epoch-visibility` | `P1_BLOCK_SPARSE` | LIBRA suppresses unproductive migration; `T3 / T1` runtime within `0.98x–1.02x` |
| **`N2`** | **Adversarial Incompressible Noise** | `W2` and `W4` flags | `P5_ADVERSARIAL` | `pmc_compressed_chunks == 0`, 0% wire byte expansion, `correct == true`, `T3 / T2` overhead bounded & explicitly reported |
| **`N3`** | **Stationary Partitioned FIR** (No unified memory) | `-num-gpus 4 -fir-partitioned -length 4096` | `P0_DEFAULT` | `migrations == 0`, `pmc_compressed_chunks == 0`, `T3 / T0` within `0.99x–1.01x` |

### 5.4 Suite 4 — Track B: Physical GPU-Executed Codec Matrix (`benchmarks/phase2`)
Evaluates real `gfx803` OpenCL codec execution (`persistent.cl`) + finite DMA frontend (`timing/compression/physical.Controller`) without mocked delays:

| Axis | Values |
| :--- | :--- |
| **Runner** | `mgpusim/benchmarks/phase2` (`physical.go` / `scenarios.go`, `WithPhysicalCompression()`) |
| **Codecs** | `raw-dma` (matched control), `Zero-Mask`, `SIMT-BDI`, `Wavefront-BPC`, `Warp-LZ4`, `GDeflate` |
| **Data Profiles** | `A_SparseReLU`, `B_AlternatingSignGradients`, `C_IntegerStencil`, `D_RepeatedRecords`, `E_SkewedSymbols`, `F_CryptoRandom` |
| **Link Bandwidths** | `0.25 GB/s`, `1.0 GB/s`, `4.0 GB/s`, `16.0 GB/s`, `32.0 GB/s` |
| **Page Size / Batch** | 64 KiB page (4 × 16 KiB sub-chunks across 4 CUs/GPU), warm transfer + cold transfer reported separately |
| **Mandatory Metrics** | Warm transfer latency (`µs`), wire bytes transferred, wire CR, GPU CU instructions executed, L2 queue read bytes, VRAM footprint (`AllocatedVRAMBytes`), break-even link bandwidth (`GB/s`) |

---

## 6. Exact Experiment Matrix (Execution Plan)

To keep total simulation wall time tractable while answering every architectural question rigorously, run these **5 focused experiment groups**:

| Group | Goal | Workloads | Tiers | Links | Profiles | Codecs | Runs (`N=1` / `N=3`) |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :---: |
| **E1: Core Ablation** | Isolate `T0 -> T1 -> T2 -> T3` across all workloads | `W1, W2, W3, W4, W5, W6, W7` | `T0, T1, T2, T3` | `L_G3_X16` | `P1_BLOCK_SPARSE` (all), `P2_GRADIENT` (`W2, W4`) | `C_ADAPT_FAST` | 36 / 108 |
| **E2: Bandwidth Crossover** | Find PCIe bandwidth crossover (`4 -> 32 GB/s`) | `W2, W4` | `T1, T2, T3` | `L_G3_X4, L_G3_X8, L_G3_X16, L_G4_X16` | `P1_BLOCK_SPARSE`, `P2_GRADIENT` | `C_ADAPT_FAST` | 48 / 144 |
| **E3: Compressibility Sweep** | Sweep `r ∈ {0.0, 0.25, 0.5, 0.75, 0.9, 1.0}` on 1:1 handoff & 2-branch FIR | `W1, W4` | `T2, T3` | `L_G3_X8, L_G3_X16` | `P4_SWEEP` (6 ratios) | `C_ADAPT_FAST` | 48 / 144 |
| **E4: Codec Architecture Sensitivity** | Compare per-codec & ASIC latency/throughput assumptions | `W2, W4` | `T2, T3` | `L_G3_X8, L_G3_X16` | `P1_BLOCK_SPARSE`, `P2_GRADIENT`, `P3_STRUCTURED` | `C_ADAPT_FAST, C_ADAPT_MOD, C_ZERO, C_BDI, C_LZ4` | 36 / 108 |
| **E5: Negative Controls & Track B** | Prove zero false wins, safe fallback, and physical GPU codec reality | `N1, N2, N3` + `Suite 4` | `T0, T1, T2, T3` (Track A) + Raw vs. 5 Codecs (Track B) | `L_G3_X16, L_G4_X16` (Track A); `0.25–32 GB/s` (Track B) | `P5_ADVERSARIAL`, `P1_BLOCK_SPARSE`, `A–F` | `C_ADAPT_FAST` + 5 physical codecs | 16 (Track A) + 180 (Track B) |

---

## 7. Machine-Readable Configuration Specification

The runner script (`scripts/run_validated_benchmarks.py`, to be implemented from this spec) should consume this exact schema:

```yaml
schema_version: "2.0"
suite_name: "compfetch-libra-validated-evaluation"
repeats: 3
require_deterministic_migrations: true
max_migration_drift_pct: 2.0
forbid_ideal_links: true
binary: "mgpusim/samples/libra-performance"
output_dir: "results/validated-benchmarks"

tiers:
  T0_stock_ondemand:
    flags: ["-mode", "off"]
  T1_rdma_visibility:
    flags: ["-mode", "visibility"]
  T2_libra_prefetch:
    flags: ["-mode", "count-combined", "-counter-lookups", "-restart-overlap"]
  T3_libra_compfetch:
    flags: ["-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-compression"]

links:
  L_G3_X4:  { pcie_version: 3, link_cycles: 16, nominal_gbps: 4.0 }
  L_G3_X8:  { pcie_version: 3, link_cycles: 8,  nominal_gbps: 8.0 }
  L_G3_X16: { pcie_version: 3, link_cycles: 4,  nominal_gbps: 16.0 }
  L_G4_X16: { pcie_version: 4, link_cycles: 2,  nominal_gbps: 32.0 }

codec_profiles:
  C_ADAPT_FAST: { codec: "adaptive", latency_ns: 15, throughput_gbps: 32 }
  C_ADAPT_MOD:  { codec: "adaptive", latency_ns: 30, throughput_gbps: 16 }
  C_ZERO:       { codec: "zero",     latency_ns: 8,  throughput_gbps: 64 }
  C_BDI:        { codec: "bdi",      latency_ns: 15, throughput_gbps: 32 }
  C_LZ4:        { codec: "lz4",      latency_ns: 25, throughput_gbps: 16 }

workloads:
  W1_shared_handoff_2gpu:
    num_gpus: 2
    flags: ["-length", "32768", "-shared-handoff", "-unified", "-epoch-visibility"]
    unified_pages: 32
    preserves_input_1to1: true
  W2_shared_handoff_4gpu_pair:
    num_gpus: 4
    flags: ["-length", "65536", "-shared-handoff", "-pair-rounds", "-unified", "-epoch-visibility"]
    unified_pages: 128
    preserves_input_1to1: true
  W3_shared_coord_changing:
    num_gpus: 4
    flags: ["-length", "32768", "-shared-handoff", "-shared-coordination", "-changing-handoff", "-unified", "-epoch-visibility"]
    unified_pages: 32
    preserves_input_1to1: true
  W4_filterbank_large_2branch:
    num_gpus: 4
    flags: ["-fir-bank", "2", "-length", "65536", "-unified", "-epoch-visibility"]
    unified_pages: 256
    preserves_input_1to1: false
  W5_cascade_fir_32k:
    num_gpus: 4
    flags: ["-fir-cascade", "-length", "32768", "-unified", "-epoch-visibility"]
    unified_pages: 64
    preserves_input_1to1: false
  W6_conv2d_126:
    num_gpus: 4
    flags: ["-convolution-width", "126", "-unified", "-epoch-visibility"]
    unified_pages: 16
    preserves_input_1to1: true
  W7_transpose_512_dist:
    num_gpus: 4
    flags: ["-transpose-width", "512", "-unified", "-epoch-visibility", "-transpose-distributed-unified"]
    unified_pages: 256
    preserves_input_1to1: true
  N1_owner_continues:
    num_gpus: 4
    flags: ["-length", "32768", "-shared-handoff", "-owner-continues", "-unified", "-epoch-visibility"]
    unified_pages: 32
    negative_control: true
  N3_partitioned_stationary:
    num_gpus: 4
    flags: ["-fir-partitioned", "-length", "4096"]
    unified_pages: 0
    negative_control: true
```

---

## 8. Mandatory Output Schema & Reporting Metrics

Every run record saved to `results/validated-benchmarks/summary.json` (and companion `results.csv`) must include all of the following fields so reviewers can audit every speedup claim directly:

```json
{
  "run_id": "W2_T3_L_G3_X16_P1_C_ADAPT_FAST_r1",
  "track": "A_pmc_hardware_codec",
  "workload": "W2_shared_handoff_4gpu_pair",
  "tier": "T3_libra_compfetch",
  "link_profile": "L_G3_X16",
  "data_profile": "P1_BLOCK_SPARSE",
  "compressibility_ratio_input": 0.875,
  "codec_profile": "C_ADAPT_FAST",
  "repeat_index": 1,
  "correct": true,
  "complete": true,
  "work_ns": 0,
  "migrations": 0,
  "migration_bytes": 0,
  "pmc_compressed_chunks": 0,
  "pmc_uncompressed_chunks": 0,
  "pmc_total_compressed_bytes": 0,
  "pmc_total_uncompressed_bytes": 0,
  "measured_wire_cr": 1.0,
  "codec_queue_wait_ns_total": 0,
  "codec_service_ns_total": 0,
  "pcie_flits_sent": 0,
  "cu_completed_requests": 0,
  "cu_replay_stalls": 0,
  "speedup_vs_T0": 1.0,
  "speedup_vs_T1_libra": 1.0,
  "speedup_vs_T2_compfetch": 1.0,
  "migration_count_delta_vs_T2": 0,
  "validity_flags": []
}
```

### Required Summary Tables in the Final Report
1. **Attribution Breakdown Table**: Side-by-side `T0`, `T1`, `T2`, `T3` runtimes with separate columns for:
   - `T0 -> T1` (`DemandVisibility` RDMA gain)
   - `T1 -> T2` (LIBRA migration gain)
   - `T2 -> T3` (CompFetch compression gain)
   - `migrations` count for each tier and `measured_wire_cr`.
2. **Bandwidth Crossover Curve** (`4, 8, 16, 32 GB/s`): Plots `T2` vs. `T3` runtime and per-page migration latency to show the exact PCIe bandwidth below which compression wins and above which codec latency dominates.
3. **Compressibility Break-Even Table** (`r = 0.00 -> 1.00`): Shows the minimum compression ratio required for `T3` to beat `T2` at each PCIe link speed and ASIC codec latency.
4. **Track A vs. Track B Honesty Comparison**: Explicitly contrasts dedicated PMC hardware codec performance (`Track A`) against instruction-executed GPU codec performance (`Track B`), ensuring no paper or presentation conflates the two.
