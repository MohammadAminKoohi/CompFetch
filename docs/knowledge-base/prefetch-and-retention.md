# Feedback-Directed Prefetching & Compressed HBM Retention

Synthesized from **FDP** (HPCA '07), **PADC** (MICRO '08), **HPAC** (MICRO '09), **Compression & Prefetching Interactions** (HPCA '07), **LIBRA** (ISCA '26), **MIRAGE** (ASPLOS '27 sub.), **Stride-Aware** (ISMM '26), **Snake** (MICRO '23), **SMC & SLCP** (ICPP '24), **Buddy Compression** (ISCA '19), **LCP** (MICRO '13), and **Base-Victim** (ISCA '16).

---

## 1. Why Compression + Prefetching Need Each Other

- **Alameldeen & Wood (HPCA '07)** proved a **positive synergy (+10–51% speedup; interaction up to +29% at constrained bandwidth)** when combining compression and adaptive prefetching:
  - Prefetching increases memory/link bandwidth demand (`+23%` to `+206%`), which **link compression** absorbs (`-34%` to `-45%` traffic).
  - Conversely, **compressed memory retention** expands effective capacity (`1.36–1.80×`), absorbing prefetched pages without evicting hot demand pages.
  - Without throttling, aggressive prefetching degrades workloads by **-24.5% to -48.2%**.

---

## 2. Feedback-Directed Multi-Stride Prefetching & Demand-First Arbitration

Combining **FDP (HPCA '07)**, **PADC (MICRO '08)**, **LIBRA (ISCA '26)**, **MIRAGE**, and **Stride-Aware (ISMM '26)**:

1. **Multi-Page Pipelined Window (`StreamWindow = 1..4`)**:
   - Single-page lockstep (`Jobs = 4`) leaves the PCIe link idle during CU compression and leaves CUs idle during PCIe transfer.
   - Allowing up to `4` concurrent pages in flight (`Jobs = 16`) pipelines `GPU1 Encode -> PCIe Wire -> GPU2 Decode` across consecutive pages.
2. **Non-Blocking Demand Hits**:
   - Never stall a resident uncompressed frame hit waiting for an unrelated in-flight prefetch! Only stall when the demanded page itself is currently in flight (`Late` prefetch).
3. **Demand-First Arbitration (PADC / MIRAGE)**:
   - MIRAGE showed **50.97%** of demand fetches stall behind speculative traffic without prioritization.
   - Tag demand transfers with `FLAG_HIGH_PRIO` (`bit 1`): GPU helpers execute `s_setprio 3` and the DMA controller strictly drains `HighPrio` packets before speculative prefetch packets.
4. **Feedback-Directed Degree Control (`d ∈ {0, 1, 2, 3, 4}`) (FDP / LIBRA / Snake)**:
   - Track exact GPU VRAM counters: `PrefetchIssued`, `PrefetchUseful`, `PrefetchLate`, `PrefetchUnused` (evicted before use), plus DMA-written **Link Congestion Register**.
   - **Scale up (`d = min(4, d+1)`)**: when accuracy (`Useful / Issued`) `>= 0.75` (FDP `A_high = 0.75`) AND `Late > 0` AND link is not saturated.
   - **Throttle down (`d = max(0, d-1)`)**: when accuracy `< 0.40` (FDP `A_low = 0.40`) OR unused/pollution rate `> 0.25` (FDP `P_high = 0.25`) OR DMA link congestion register flags saturation (MIRAGE `occ >= Θ`, Snake `70% -> 50%` hysteresis).
5. **2-Way Stride Predictor + Ping-Pong Guard (LIBRA / Stride-Aware)**:
   - Track last 2 strides with confidence counters (avoiding thrashing on interleaved streams) and suppress re-prefetching recently evicted ping-pong pages.

---

## 3. GPU-Software Compressed HBM Retention Pool

Drawing directly from **SMC & SLCP (ICPP '24)**, **Base-Victim (ISCA '16)**, and **Buddy Compression (ISCA '19)**:

1. **Why Compressed Retention Converts Bandwidth Savings into E2E Speedup**:
   - At `16–32 GB/s` PCIe, uncompressed 64 KiB page fetches take `~2–4 us`, whereas under **VRAM oversubscription (125%–200%)**, evicting a page forces a full remote PCIe re-fetch on reuse.
   - **SMC-SLCP** achieved **+53% (125% oversub.)** and **+60% (150% oversub.)** over eviction by keeping compressed read-only pages resident in local GPU memory.
2. **Avoiding Variable-Size Relocation Thrashing (SLCP / Buddy)**:
   - Compressing in place with variable page sizes causes fragmentation (`31.9%` wasted space in naive LCP) and overflow relocation storms.
   - **CompFetch-SW Design**:
     - Partition a bounded region of GPU2 VRAM into fixed **4 KiB extents** managed by a lightweight GPU-side free-extent bitmap + CLOCK replacement pointer.
     - **Zero-PCIe Victim Retention**: Keep a page's compressed extents (received via `FLAG_KEEP_COMPRESSED` or compressed on eviction) in the local Compressed Victim Pool (`2×–8×` more resident pages in the same HBM byte budget).
     - **Base-Victim Guarantee**: Uncompressed active frames remain directly addressable by the consumer (`0` decode overhead on hot hits). Only evicted frames enter the compressed pool.
     - **Fast Local HBM Decode (`FLAG_LOCAL_DECODE`)**: On an uncompressed frame miss, the consumer checks the compressed-pool directory in GPU2 VRAM. On a hit, GPU2 helpers decode locally from `512 GB/s` HBM into a target frame—**0 PCIe wire bytes** and **0 cross-socket latency**!
3. **Equal-Total-VRAM Fairness**:
   - Every byte used by `CompFetch-SW` (uncompressed frames + compressed pool + helper code/queues/scratch + consumer) is subtracted from GPU2's budget, and `Raw` / `Raw+Prefetch` baselines are given **all** of that VRAM as extra uncompressed frames.
