# Track A (`CompFetch-SDMA` + `LIBRA`): PMC Model & Physical Laws

Authoritative technical reference for the **inline hardware-timed SDMA/PMC model** (Track A). Do not mix these numbers with Track B ([TRACK_B_ABI_AND_KERNELS.md](TRACK_B_ABI_AND_KERNELS.md)).

## 1. `PageMigrationController` Configuration (`pmc.go`)

Source: [mgpusim/timing/pagemigrationcontroller/pmc.go](../../mgpusim/timing/pagemigrationcontroller/pmc.go) (lines 68–89).

| Struct Field | Type | Role |
| :--- | :--- | :--- |
| `CompressionEnabled` | `bool` | Enables inline PMC compression on page migration transfers |
| `CompressionCodec` | `string` | Codec mode: `"adaptive"`, `"bdi"`, `"zero"`, `"lz4"` |
| `CompressionLatency` | `sim.VTimeInSec` | Fixed source pipeline compression latency (optimal ref: `15 ns`) |
| `DecompressionLatency` | `sim.VTimeInSec` | Fixed destination decompression latency (optimal ref: `15 ns`) |
| `CompressionThroughputGBps` | `float64` | `0` = unlimited; `>0` models finite pipelined initiation interval (`>= Link_BW`) |
| `DecompressionThroughputGBps` | `float64` | Finite destination decompression initiation interval |
| `ChargeFallbackLatency` | `bool` | Charge source compressor pipeline latency/throughput on raw fallback chunks |
| `FlitAwareGate` | `bool` | Bypass compression unless compressed packet strictly saves `>= 1` 64 B PCIe flit |
| `AdmissionPolicy` | `string` | `"always"` (default) or `"congestion-gated"` |
| `CongestionWindowNS` | `float64` | Sliding window for admission gate (e.g., `100 us`) |
| `CongestionMinPages` | `int` | Minimum pages per window to engage compression (e.g., `4–8`) |

**Key Telemetry Fields**: `TotalCompressedBytes`, `TotalUncompressedBytes`, `TotalCompressedChunks`, `TotalUncompressedChunks`, `TotalGatedBypassBlocks`, `TotalFlitBypassBlocks`, `TotalRemotePortStalls`, `TotalWireTrafficBytes`, `TotalWireFlitsSent`, `TotalCodecQueueWaitTime`.

## 2. The 4-Tier Attribution Ladder (Mandatory)

Never conflate direct-RDMA replay-storm elimination with compression or prefetching gains:

| Tier | Configuration | What It Isolates |
| :--- | :--- | :--- |
| **`T0`** | Stock Demand UVM | Baseline with CU page-fault replay storms |
| **`T1`** | Direct RDMA Only (`DemandVisibility`) | Isolates replay-storm elimination (`T0 -> T1`, e.g. `24.96×` on 2D transpose, `5.49×` on Filterbank 16K) |
| **`T2`** | Uncompressed LIBRA Migration | Baseline migration cost with LIBRA active placement/prefetch |
| **`T3`** | LIBRA + CompFetch Inline PMC | True compression + gating + coalescing impact (`T3` vs `T2`, and `T3` vs `T1` RDMA) |

## 3. Core Physical Laws Discovered in Track A

1. **Throughput Law (`TP_codec >= Link_BW`)**:
   - On a 16 GB/s PCIe Gen3 x16 link, `15 ns / 32 GB/s` and `30 ns / 16 GB/s` keep codec queue wait bounded (`0.37–5.32 us`) and deliver `1.197×–1.271×` DMA speedup.
   - Dropping codec throughput to `8 GB/s (50 ns)` triggers queueing collapse: cumulative wait jumps to **`209.7 us`**, turning compression into a **`0.906×` slowdown**.
2. **50% Flit Ceiling vs. `4,096 B` Full-Page Coalescing**:
   - PCIe quantizes transfers into `64 B` flits (plus `20 B` framing). At `64 B` block granularity, flit reduction caps at `50%`.
   - Coalescing to full `4,096 B` OS pages collapses `2,015 -> 61` flits (**`-97.0%`**), cuts wire bytes by **`-97.7%`**, eliminates codec queue wait (**`0 ns`**), and delivers **`1.378×`** DMA speedup vs 4 KB uncompressed (`1.535×` vs stock `64 B`).
3. **64-Byte Flit-Boundary Cliff & `FlitAwareGate`**:
   - On structured data at `64 B` granularity, shrinking `80 B -> 71 B` (`-11.3%`) still consumes **2 PCIe flits**, adding `+892 ns` latency (**`0.969×`** slowdown).
   - `FlitAwareGate = true` requires `compFlits < rawFlits`, bypassing non-flit-saving chunks automatically.
4. **Congestion Gate & 2-Bit PTE Feedback to LIBRA**:
   - `congestion-gated` (`min_pages = 4..8 / 100 us`) bypasses light bursts (`7/7` pages on `Filterbank 16K`) while engaging on `90.5%` of pages during 4-GPU Cross-RC contention.
   - 2-bit PTE compressibility hints (`00`=untested, `01`=bypass, `10`=moderate, `11`=high) lower LIBRA's migration cost threshold.
5. **Stateless Filter Area Disclosure**:
   - Zero-Mask + BDI + combinational BF16/FP16/FP32 exponent-byte-shuffle (`0` SRAM) is cited as a **`<0.005%` 7 nm die-area literature estimate (not synthesized RTL)**.

## 4. Optimal Track A Configuration, Workloads & Runners

- **Optimal Track A config**: `4,096 B` block + `adaptive` codec + `FlitAwareGate = true` + `congestion-gated` (`min_pages = 4–8`) + `15 ns / >= Link_BW` pipeline.
- **Workloads** (`mgpusim/samples/libra-performance/`): `W1` Shared 2-GPU, `W2` Shared 4-GPU, `W3` Coord. Chang., `W4a` Filterbank 16K, `W5` Cascade FIR, `W6` 2D Conv 126, `W7` Transpose 512, negative controls `N1–N3`, and 4-GPU Cross-RC (`GPU1->GPU3` & `GPU2->GPU4`).
- **Runners & Reports**:
  - [run_validated_benchmarks.py](../../scripts/run_validated_benchmarks.py) -> `results/validated-benchmarks/` & [VALIDATED_BENCHMARK_REPORT.md](../../VALIDATED_BENCHMARK_REPORT.md) (134 runs)
  - [run_config_optimization.py](../../scripts/run_config_optimization.py) -> `results/config-optimization/` & [OPTIMAL_CONFIG_REPORT.md](../../OPTIMAL_CONFIG_REPORT.md) (104 runs)
  - Benchmark spec: [VALIDATED_BENCHMARK_DESIGN.md](../../VALIDATED_BENCHMARK_DESIGN.md)
