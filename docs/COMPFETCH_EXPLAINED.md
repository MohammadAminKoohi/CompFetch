# CompFetch Explained: A Complete Guide to Our MICRO 2027 Paper

This guide explains **our paper's unified core idea, why it beats GRIT, LIBRA, and Raw baselines on both bandwidth and VRAM capacity, and exactly how every mechanism works**—written so you can explain and defend every piece of the paper clearly.

---

## 1. The 30-Second Elevator Pitch

Modern multi-GPU servers suffer from a massive **bandwidth wall** *and* a **VRAM capacity wall**:
- **Local GPU memory (HBM)**: `> 512 GB/s`
- **Inter-GPU PCIe Gen3/Gen4 links**: only `4–32 GB/s` (and even lower under cross-root-complex contention).

When an LLM KV-cache, sparse graph (SpMV), or scientific stencil oversubscribes local VRAM (200%–253%) or migrates across GPUs under Unified Virtual Memory (UVM), fetching raw pages over PCIe stalls compute units (CUs) and saturates the interconnect.

**Why existing solutions fail:**
1. **Uncompressed UVM & Prefetching (`GRIT`, `OASIS`, `LIBRA`)** push raw uncompressed pages over PCIe and consume full HBM frames. Cost-aware prefetchers like **LIBRA** reject migrating compressible KV-cache pages on 4–8 GB/s links, while reactive **GRIT** burns 2×–15× more traffic and thrashes catastrophically on distributed 2D transpose (`37.7×` slower).
2. **Wire-Only Compression** shrinks PCIe bytes—yet leaves oversubscribed GPUs trapped at the **exact same uncompressed HBM frame wall** (only `0.98×–1.04×` speedup).
3. **Heavyweight Hardware Compression (`SMC-SLCP`, `Buddy Compression`)** embeds large LZ/BPC ASICs and SRAM history buffers inside memory controllers or caches—invasive die changes absent from commodity GPUs.
4. **Naive GPU Software Compression (`CODAG`, `Gompresso`)** runs slowly (`175–223 µs` per 64 KiB page) due to serialized memory waits, interleaved headers, and software CRC32.

**Our Unified Thesis (`CompFetch`):**
We co-design **four synergistic mechanisms** across the minimal-hardware spectrum:
1. **0-SRAM Stateless Inline SDMA Filter** (`II=1`, `32 GB/s @ 1 GHz`, `3-cycle` enc / `2-cycle` dec, `4 KiB` full-page coalescing, `Flit-Aware Bypass Gate`, `<0.0018%` 7 nm die-area scaling estimate incl. 2× SoC margin; `364/364` `iverilog` checks + Yosys 0.72 synthesis).
2. **Coupled 89-FF Congestion Gate + Closed-Loop 2-Bit PTE Feedback into `LIBRA`** (`1 ms` sliding window, `min_pages = 8` on remote candidate evaluations) — eliminates light-burst regressions (`W4a`: `2.429×` vs. `LIBRA`) and unblocks bandwidth-starved 4–8 GB/s Cross-RC migrations (`2.055×` vs. `LIBRA`).
3. **Local HBM Compressed Victim Pool + Elastic Reclamation** (`512 B` extents in Track A, `4 KiB` extents in Track B, strict Equal-Total-VRAM parity, real synchronous local HBM+SDMA unpack timing of `243–276 ns/op` with `0` PCIe bytes) — breaks the VRAM oversubscription wall!
4. **`CompFetch-SW` — Zero-Codec-ASIC Software Deployment Point** — runs 100% as real compiled `gfx803` GCN3 instructions (zero mocked delays, zero codec ASIC) over a `33.1 KB` indirect-length SDMA ring.

**Headline Verified Results (Strictly Separated Tracks):**
- **Unified `CompFetch-SDMA` (`235/235` verified runs, `0` VRAM violations)**:
  - **200%–239% Oversubscribed Suite (`O1`)**: **16 GB/s (Gen3 x16)**: **`1.640×` vs. `T1` RDMA / `1.221×` vs. `GRIT` / `1.245×` vs. `LIBRA`** (`26.8%` wire saved vs. `T2`, `33.8%` vs. `GRIT`, **5/5** wins vs. both); **8 GB/s**: **`1.919× / 1.298× / 1.317×`**; **32 GB/s (Gen4 x16)**: **`1.254× / 1.041× / 1.039×`** (`40.4%` wire saved).
  - **Combined `O1+X1` (7 workloads)**: **8G** `1.853× / 1.194× / 1.312×`, **16G** `1.494× / 1.158× / 1.176×`, **32G** `1.097× / 1.036× / 1.024×`.
  - **Negative Controls (`M4`)**: Stationary `N1`/`N3` **`+0.0000%`**, `N2_W1`/`N2_LLMKV` **`≤ 0.0022%`**, and incompressible oversubscribed **`N2_Oversub_Adversarial`**: **`-0.0176%` (8G), `-1.4206%` (16G), `+0.1917%` (32G)** (`0` metadata, `0` staging, `0` unpacks).
- **`CompFetch-SW` (`77/77` verified 100% `gfx803` runs, `0` VRAM violations, `0 B` spills)**:
  - **9/9 positive regimes beat BOTH `Raw-Demand` and `Raw-Prefetch`**: **`1.315×` geomean vs. `Raw-D`** (up to **`2.207×`** on `contended-spmv-4g`) and **`1.171×` vs. `Raw-P`** (up to **`1.583×`**), cutting PCIe wire traffic by **`94.3%–98.4%`** (avg **`96.48%`**).

---

## 2. How Each of the 4 Mechanisms Works

### Mechanism 1: 0-SRAM Stateless Inline SDMA Filter (Verified Verilog-2001 RTL)
Instead of 32–64 KB LZ77 SRAM dictionaries, our filter processes **256 bits (32 B) per cycle at 1 GHz (`II=1` = `32 GB/s`)** with **0 bytes of SRAM** (`hardware/sdma_filter/REPORT.md`):
- Runs parallel `Zero-Mask`, `BDI` (0/8/16-bit deltas), pure-wire `FP32` 4-lane shuffle + `BDI`, and stateless `FP32/BF16/FP16` exponent-byte-plane encoders; picks the strictly smallest encoding per beat (`< 32 B`) in **3 cycles enc / 2 cycles dec**.
- On dense `BF16/FP16/FP32` KV-caches where `zero`/`bdi`/`lz4` all get **`0.0%`**, our 0-SRAM filter saves **`26.9%–60.0%`** of PCIe wire bytes.
- **Two Empirical Physical Laws**:
  1. **Throughput Law ($\text{TP}_{\text{codec}} \ge \text{Link\_BW}$)**: At 16 GB/s PCIe, dropping codec throughput to 8 GB/s causes queueing collapse (`209.7 µs` wait -> **`0.906×` slowdown**).
  2. **4 KiB Coalescing + Flit-Aware Bypass Gate**: 64 B transfers hit a **50% PCIe flit ceiling** and a flit-boundary cliff (`80 B -> 71 B` still uses 2 flits -> `0.969×` slowdown). Full-page `4,096 B` coalescing cuts flits by **`-97.0%`**, wire bytes by **`-97.7%`**, and queue wait to **`0 ns`**.
- **Transparent Area Accounting**: `364/364` `iverilog 13.0` checks (`348/348` round-trip beats), **`0` SRAM/memory cells** verified by **Yosys 0.72+post** (`42,486 GE` enc / `28,399 GE` dec = `70,885 GE` bidir; `74,061 GE` incl. 3,176 GE CRC32 allowance). Literature-grounded 7 nm scaling (**not post-PnR silicon**): **`0.0059–0.0089 mm²`** (**`<0.0018%`** die area even with 2× SoC integration margin).

### Mechanism 2: Coupled 89-FF Congestion Gate + Closed-Loop 2-Bit PTE Feedback
Canonical **2-bit PTE compressibility hint** per 64 KiB fragment (`vpn >> 4`), populated **strictly causally** by a passive 0-SRAM RDMA egress tap inspecting the first two returning 64 B `DataReadyRsp` cachelines:
- `00` (Untested / congestion-bypassed): `1.00× C_mig`
- `01` (Incompressible / bypass): `0 ns` PMC bypass + RDMA bias
- `10` (Moderate, CR ≥ 1.33×): `0.50× C_mig`
- `11` (High, CR ≥ 2.5×): `0.25× C_mig`

Gating 2-bit PTE cost-lowering behind the **89-FF Congestion Gate** driven by **remote candidate page evaluations** (`1 ms` window, `min_pages = 8`) solves two subtle bugs at once:
1. On short bursts (`W4a_filterbank_16k`), it blocks premature cost-lowering -> **`95.2 µs` (2 migs, `2.429×` vs. `T2` / `1.191×` vs. `GRIT`, `0%` regression)**.
2. On bandwidth-starved 4–8 GB/s Cross-RC links (`XRC4_BF16_KV`) where uncompressed `LIBRA` migrates `0` pages, counting *candidate evaluations* (not admitted migrations) avoids bootstrap deadlock -> unlocks `100–103` migrations (**`2.055× / 1.624×` vs. `T2`**).

### Mechanism 3: Local HBM Compressed Victim Pool + Elastic Reclamation
In the **`A1` progressive ablation**, `T3-WireOnly` yields only `0.982×–1.041×` vs. `T2`, and `+2-Bit PTE` yields `1.002×–1.049×` on `O1` — **the local HBM compressed victim pool is what unlocks `1.065×–1.384×`!**
- **Strict Equal-Total-VRAM**: Uses the identical `-dest-free-pages` physical HBM quota as `GRIT` and `LIBRA`, explicitly charging actual lossless `512 B` extents + `16 B` header/page + `16 B`/page metadata + `2` real driver-allocated HBM staging frames (`8,192 B`). `0/235` VRAM violations!
- **Real Synchronous Unpack Timing (NO free magic!)**: Every promotion/compaction traverses `localMemPort` via real HBM DRAM packets and `scheduleCodec` (`15 ns / 32 GB/s`, `0` PCIe bytes), measuring **`242.7–275.5 ns/op`** (e.g., `Oversub_Stencil2D 16G`: `561` unpacks = `146.9 µs`). Note for transparency: `local_unpack.go` sends timing-only `64 B` DRAM packets while keeping real data in backing slots for unmodified CU/L1/L2/MMU/TLB semantics.
- **Elastic Reclamation**: When pages are incompressible (`01`), the pool falls back to `1.0` full uncompressed frame per page with **`0 B` metadata, `0` staging frames, and `0` unpacks** — keeping `N2_Oversub_Adversarial` overhead at `-0.02% / -1.42% / +0.19%` (`<= +1.0%`).

### Mechanism 4: `CompFetch-SW` (Zero-Codec-ASIC GPU-Software Deployment Point)
For commodity GPUs without even the 0-SRAM inline filter, **CompFetch-SW** executes 100% as real compiled `gfx803` GCN3 instructions over a minimal `33,120 B` indirect-length SDMA ring (`StreamWindow=4`, `HighPrio` demand-first arbitration, `0xe008` congestion register):
- **4-SIMD Persistent Codecs (`persistent.hsaco`, `wg=256`, `0 B` spills)**: Header-first split layout + register `ds_bpermute` prefix sum + Base-Implicit `bdi_v2` + register-only `CodecFPShuffle` (`5.33×` on LLM-KV) + `FLAG_SKIP_CRC` -> **`7.1×`** faster `Zero-Mask` (`175.3 -> 24.86 µs`), **`4.4×`** faster `BDI` (`222.5 -> 50.71 µs`), `FPShuffle` **`58.70 µs`**.
- **Wave-Parallel Consumer (`scenarios.hsaco`, `62` VGPRs, `6,912 B` LDS, `0 B` spills)**: Replaces serial `lane==0` loops with 64-lane `ballot`/`first`/`s_lshr_b64`, 16-wide scan MLP (applied fairly to all variants), `4 KiB`-extent Bimodal CLOCK `CompressedPool`, race-free `OCQ` vs. `IDQ` local HBM decode (`FLAG_LOCAL_DECODE`), Elastic Pool-to-Frame Reclamation (`-0.48%` wire delta on `neg-random-16g`), and 2-way stride prefetching (`0/0/0` useless prefetches on `neg-irregular-16g`).
- **Results (`77/77` verified)**: **`1.315×` geomean vs. `Raw-Demand` / `1.171×` vs. `Raw-Prefetch`** across all 9 positive regimes (**9/9 beat BOTH**, up to **`2.207× / 1.583×`** on `contended-spmv-4g`, **`1.535× / 1.163×`** on `contended-stencil-8g`, **`1.331× / 1.198×`** on 253%-oversubscribed `oversub-spmv-heavy-16g`, and Gen4 `oversub-llm-32g` **`1.009× / 1.006×`**). On LLM-KV, `CodecFPShuffle` delivers **`1.667×`** vs. `Zero-Mask` and **`1.786×`** vs. `BDI` at 4 GB/s (`-94.3% to -95.0%` wire).

---

## 3. Honest Disclosures & Crossover Boundaries (MICRO Reviewer Armor)

1. **Strict Track Separation**: Track A (`235/235` inline hardware-timed `pmc.go`) and Track B (`77/77` 100% instruction-executed `gfx803`) are **never** mixed in tables or claims.
2. **Real Crossovers Reported Openly**:
   - Track A `Oversub_Stencil2D @ 32 GB/s`: `0.907×` vs. `GRIT` / `0.948×` vs. `T2` (`418` real local HBM unpacks = `111.4 µs` outweigh Gen4 wire savings).
   - Track A `XRC4_BF16_KV @ 4G/8G`: `2.055× / 1.624×` vs. `T2` (`100–103` unlocked migs) but `0.902× / 0.925×` vs. reactive `GRIT` (saves `56.6%–59.0%` wire vs. `GRIT`); `@ 32G`: `1.042×` vs. `GRIT` / `0.970×` vs. `T2`.
   - Track A `Oversub_LLMKV_FP32 @ 16G`: `-0.9%` wire vs. `T2` because `T3-Unified` retains and migrates `98` vs. `50` pages (`+13.0%` wire saved vs. `GRIT`).
   - Track B `neg-random-16g` (`0.946× / 0.913×`, `-0.48%` wire) and `neg-irregular-16g` (`0.676× / 0.695×`, `PrefetchIssued=0`, `88.75%` wire saved) honestly show software codec probing/decode cost (contrast Track A's inline `≤ 0.19%`!).
3. **Wire-Saved Denominator Clarity**: On `XRC4_BF16_KV` 4G/8G (where `T2` migrated `0` pages), wire-saved uses `GRIT` as denominator; `XRC4_BlockSparse` 4G/8G vs. `T2` is `75.4% / 75.1%`.
4. **Area & Synthesis Labeling**: `70,885 GE` bidirectional (`42,486` enc + `28,399` dec, `0` memory cells) is synthesized with **Yosys 0.72+post** (`synth/synth.ys`); `<0.0018%` 7 nm die area is literature-grounded scaling (not post-PnR silicon).
5. **Local Unpack Packet Semantics**: `local_unpack.go` sends timing-only `64 B` DRAM packets via `localMemPort` while retaining data in backing slots so CU/L1/L2/MMU/TLB remain unmodified.
