# Unified CompFetch (MICRO 2027) — Presenter Script (18 Slides)

Companion script for [`index.html`](index.html). Written for a clear, direct **~20-minute conference talk** followed by **5 minutes of Q&A**.

> **Pre-Talk Checklist**
> - Open [`index.html`](index.html) in Chrome/Edge/Safari/Firefox (works 100% offline via `file://`).
> - Press `F` for fullscreen, `T` to toggle **Dark** / **Light** theme, `P` to pause/play ambient SVG packet flows.
> - Press `N` for floating speaker notes, or `G` during Q&A to jump straight to any chart.
> - **Golden Integrity Rule:** Never mix Track A (`CompFetch-SDMA` inline filter) and Track B (`CompFetch-SW` zero-ASIC GPU software) numbers in the same claim.

---

## Pacing Overview (~20:00 Total)

| Slide | Title | Time | Elapsed |
| :---: | :--- | :---: | :---: |
| 1 | Title Hero — Unified CompFetch | `0:45` | `0:45` |
| 2 | The Twin Multi-GPU Walls | `1:00` | `1:45` |
| 3 | Why Prior Approaches Fall Short | `1:15` | `3:00` |
| 4 | Unified CompFetch 4-Pillar Overview | `1:15` | `4:15` |
| **5** | **How We Choose the Codec Dynamically (NEW)** | **`1:30`** | **`5:45`** |
| 6 | Inside the 4 Zero-Dictionary Codecs | `1:15` | `7:00` |
| **7** | **How Prefetching & LIBRA Hide Latency (NEW)** | **`1:30`** | **`8:30`** |
| 8 | Making GPU Software Codecs 7.1× Faster | `1:10` | `9:40` |
| 9 | Prefetching & Closed-Loop Arbitration | `1:10` | `10:50` |
| 10 | Local HBM Compressed Victim Pool | `1:15` | `12:05` |
| 11 | Two Empirical Physical Laws (Flit Explorer) | `1:15` | `13:20` |
| 12 | Real Hardware Cost (Yosys 0.72 & iverilog) | `1:15` | `14:35` |
| 13 | Methodology, Workloads & Strict Fairness | `0:45` | `15:20` |
| 14 | Results — Track A (`CompFetch-SDMA`) | `1:25` | `16:45` |
| 15 | Progressive Ablation (`A1`) & Negative Controls (`M4`) | `1:05` | `17:50` |
| 16 | Results — Track B (`CompFetch-SW`) | `1:20` | `19:10` |
| 17 | Honest Crossovers & Future Directions | `0:55` | `20:05` |
| 18 | Summary & Key Takeaways | `0:40` | `20:45` |

---

## Slide 1 — Title Hero (`0:45`)
> Hello everyone. Modern multi-GPU systems hit two walls at once: narrow PCIe bandwidth and finite HBM capacity. Today I'm presenting **Unified CompFetch** — a minimal-hardware co-design that dynamically compresses transfers, uses prefetching and LIBRA proactive migration to hide latency, and keeps evicted victims compacted inside local HBM.
>
> Track A adds a **0-SRAM inline SDMA filter** under **0.0018% of a 7 nm GPU die** (incl. 2× SoC margin), beating GRIT **1.22×** and LIBRA **1.25×** at 16 GB/s. Track B runs **zero codec ASIC** — 100% compiled `gfx803` GPU instructions — achieving **1.32×** geomean speedup and **96.5%** PCIe wire reduction across **312 verified Equal-Total-VRAM runs**.

---

## Slide 2 — The Twin Multi-GPU Walls (`1:00`)
> Local HBM delivers over **512 GB/s**, while inter-GPU PCIe Gen3/Gen4 links deliver only **4 to 32 GB/s** — a **16× to 128× cliff**. When LLM KV-caches, sparse graphs, or stencils overflow local HBM by **200% to 253%**, raw demand paging stalls compute units and raw prefetching just saturates the link faster. Wire-only compression doesn't expand HBM capacity either — evicted pages still thrash.

---

## Slide 3 — Why Prior Approaches Fall Short (`1:15`)
> - **GRIT** moves raw pages reactively — thrashing **250 migrations** (`37.7×` slower) on `W7 Transpose`.
> - **LIBRA** uses an uncompressed migration cost model — stalling at **0 migrations** on 4–8 GB/s `XRC4_BF16_KV` (`1.62–2.06×` slower than us).
> - **Wire-only compression** stays stuck at the HBM frame limit (`0.98×–1.04×` over LIBRA in `A1`).
> - **Heavyweight ASICs** add SRAM dictionaries and invasive memory-controller edits (`+2.36%` router area literature baseline).
> - **Naive GPU-SW codecs** run `175–223 µs` per 64 KiB page.

---

## Slide 4 — Unified CompFetch 4-Pillar Overview (`1:15`)
> Four mechanisms across two strictly separated tracks:
> - **Track A (`CompFetch-SDMA`):** 0-SRAM inline SDMA filter + 89-FF gated 2-bit PTE feedback into LIBRA + 512 B-extent local HBM victim pool.
> - **Track B (`CompFetch-SW`):** 4-SIMD persistent `gfx803` kernels + 4 KiB Bimodal CLOCK pool over just a `33,120 B` indirect SDMA ring (**zero codec ASIC**).
>
> **Action:** Click Pillar 2 and Pillar 4 briefly.

---

## Slide 5 — How We Choose the Codec Dynamically (`1:30`)
**Goal:** Directly eliminate any ambiguity: **nothing is hardcoded per application.**

**What to Say:**
> First key question: **how do we pick which compression algorithm to run? Is it hardcoded? No.**
>
> On the left — **Track A** (`sdma_filter_top.v`) — we don't even have to guess! Every single 32-byte beat fans out **in parallel** to all 5 stateless hardware engines (`Zero-Mask`, `BDI v2`, `FP32-Shuf+BDI`, `FP32 Exp`, `BF16/FP16 Exp`) plus `RAW 32 B` in **one cycle**. A combinational comparator simply picks the **strictly smallest output** (`best_bytes < 32`). On Sparse CSR, Zero-Mask wins at **9 B**. On Int Stencil, BDI wins at **13 B**. On BF16 KV, Exp-Plane wins at **20 B**. On Random data, RAW Bypass wins at **32 B** (0% expansion), and the 2-bit PTE hint becomes `2'b01` so future transfers skip the compressor in **0 ns**!
>
> On the right — **Track B** (`scenarios.cl` `adaptive_update()`) — a GPU can't cheaply run 5 software codecs on every page in parallel, so it uses a **4-stage runtime probe ladder** against a `53,248 B` threshold (81.3% of 64 KiB):
> - **Stage 0:** Try **Zero-Mask** first (fastest: `24.86 µs`). If `≤ 53,248 B`, lock in!
> - **Stage 1:** Else try **BDI v2** (`50.71 µs`).
> - **Stage 2:** Else try **FP-Shuffle** (`58.70 µs`) — this is what automatically unlocks dense BF16 LLM KV-caches!
> - **Stage 3:** If all three fail on random data, drop to **RAW Bypass (`CODEC=0`)**, trigger **Elastic Reclamation** (returning pool extents back to active uncompressed frames), and automatically **re-probe every 32 transfers** so workload phase changes recover!

**On-Screen Action:** Click `Sparse CSR` → `Int Stencil` → `BF16 KV` → `Random` on the left, then click `Stage 0` → `Stage 1` → `Stage 2` → `Stage 3` on the right.

---

## Slide 6 — Inside the 4 Zero-Dictionary Codecs (`1:15`)
> Now that you know how the winner is chosen dynamically, here is what each beat layout looks like — zero LZ77 dictionaries. Look at the **M3 chart** on the right: on dense `bf16-kv`, `fp32-kv`, and `fp16-kv`, Zero, BDI, and LZ4 all score **0.0%** because mantissa bits look random. Our `stateless` exponent-byte-plane saves **26.9%–52.8%**, and **60.0%** on sparse BF16 KV, with **0.0%** expansion on random data.
>
> **Action:** Click `FP-Shuffle (SW)` and `Exp-Plane (0-SRAM)`.

---

## Slide 7 — How Prefetching & LIBRA Hide Latency (`1:30`)
**Goal:** Directly answer: **are we using LIBRA / prefetching to fetch sooner and hide compression/decompression latency?**

**What to Say:**
> Second key question: **are we using LIBRA or prefetching to fetch sooner and hide compression and decompression latency? YES — in both tracks, in two distinct ways.**
>
> Look at the left — **Track A (`CompFetch-SDMA` + `LIBRA`)**:
> - Our inline RTL runs in just **3 ns** (modeled conservatively at 15 ns), so cutting a 4 KiB transfer from 256 ns down to ~70–90 ns on PCIe already finishes **~150 ns sooner**.
> - **LIBRA** still decides *which* pages to prefetch/migrate proactively ahead of compute demand. Our passive RDMA egress tap sets the 2-bit PTE hint (`2'b11`), lowering LIBRA's `EffectiveMigrationCost` to **`0.25× C_mig`** — unlocking **100–103 proactive migrations** on `XRC4_BF16_KV` at 4–8 GB/s where stock LIBRA migrated **zero**!
>
> Now look at the right — **Track B (`CompFetch-SW`)**:
> - Software encode+decode takes **25–59 µs**! Watch what happens when we click **No Prefetch** (`comp-demand`): every single miss stalls the compute unit waiting for `Enc → PCIe → Dec`. That's why naive GPU-SW compression loses!
> - Now click **With Prefetch** (`StreamWindow=4`): while the CU computes on Page `N`, helper waves encode Page `N+1`, push **96.5% fewer bytes** over PCIe, and decode it *before* the CU finishes Page `N`! On repeat passes, pages hit the local HBM `CompressedPool` for **local decode only (0 PCIe, no encode)**. In our verified Table 2 ablation, prefetching alone delivers **`1.21×–1.82×` speedup over `comp-demand`** across all 9 positive cases!

**On-Screen Action:** Click `No Prefetch` → pause 2 s → click `With Prefetch`.

---

## Slide 8 — Making GPU Software Codecs 7.1× Faster (`1:10`)
> Even with prefetching, slow codecs still hurt. Four `gfx803` optimizations cut `Zero-Mask` **7.1×** (`175.3 → 24.86 µs`) and `BDI v2` **4.4×** (`222.5 → 50.71 µs`): 4-SIMD `wg=256`, header-first layout + register-only `ds_bpermute` prefix sums (`0 B` spills, `62` VGPRs), `FLAG_SKIP_CRC` (`2.48×` fewer dynamic instructions; `1.06×–2.33×` E2E win), and `<256 B` early fallback.

---

## Slide 9 — Prefetching & Closed-Loop Arbitration (`1:10`)
> Track B pairs `adaptive_update()` with 2-way feedback stride prefetching (`d=0..4`), `StreamWindow=4`, demand-first `HighPrio` preemption, and `0xe008` congestion throttling — achieving `212/219` useful prefetches on SpMV and `0/0/0` wasted on `neg-irregular`. Track A gates 2-bit PTE cost-lowering behind 89 flip-flops counting candidate evaluations (8 pages / 1 ms).
>
> **Action:** Toggle `Light Burst (W4a)` vs `Cross-RC (BF16 KV)` and click `2'b01` vs `2'b11`.

---

## Slide 10 — Local HBM Compressed Victim Pool (`1:15`)
> Evicted victims stay compacted in local HBM and promote back with **0 PCIe bytes** (`242.7–275.5 ns` synchronous `localMemPort` unpack in Track A; wave-parallel `OCQ/IDQ` decode in Track B). Random `2'b01` streams trigger **Elastic Reclamation** back to full uncompressed frames with **0 B metadata, 0 staging, 0 unpacks**.
>
> **Action:** Click modes `1 → 2 → 3`.

---

## Slide 11 — Two Empirical Physical Laws (`1:15`)
> **Law 1:** $\text{TP}_{\text{codec}} \ge \text{Link\_BW}$ — dropping inline codec to 8 GB/s on a 16 GB/s link causes queueing collapse (`209.7 µs` wait, **`0.906×`** slowdown). Our `II=1` RTL sustains `32 GB/s`.
> **Law 2:** 64 B lines hit a 50% PCIe flit ceiling (`80 B → 71 B` still uses 2 flits, `0.969×` cliff). Coalescing to `4,096 B` + `FlitAwareGate` cuts flits **`−97.0%`** and wait to **`0 ns`**.
>
> **Action:** Drag the slider from `51 B → 44 B` to flip `BYPASS → ACCEPT`.

---

## Slide 12 — Real Hardware Cost (`1:15`)
> Pure Verilog-2001 RTL passed **`364/364`** assertions (`348/348` round-trip beats) in `iverilog 13.0`. **Yosys 0.72+post** confirms **`0` SRAM/memory cells**: `42,486 GE` enc, `28,399 GE` dec (`70,885 GE` bidir; `74,061 GE` w/ 256-bit CRC32). Gate counts are Yosys-synthesized; the **`<0.0018%`** 7 nm die area (incl. 2× SoC margin) and `3.18–12.89 mW` power are **literature-grounded scaling estimates, NOT post-PnR silicon**. Track B's ring is exact `33,120 B` (`0.0014%–0.0029%`).

---

## Slide 13 — Methodology, Workloads & Fairness (`0:45`)
> Track A (`235/235`) and Track B (`77/77`) are strictly separated. Every metadata byte, staging frame, `.hsaco`, queue, scratch buffer, root page, and pool extent is charged under **Equal-Total-VRAM** parity — **0 / 312 violations**.

---

## Slide 14 — Results: Track A (`CompFetch-SDMA`) (`1:25`)
> `O1` oversubscribed @ `16 GB/s`: **`1.640×` vs `T1` RDMA / `1.221×` vs `GRIT` / `1.245×` vs `LIBRA`** (5/5 wins vs both, `26.8%` wire cut). @ `8 GB/s`: **`1.919× / 1.298× / 1.317×`**. @ `32 GB/s`: **`1.254× / 1.041× / 1.039×`**. Plus `W4a` (`2.429×` vs `T2`) and `W7` (`37.7×` faster than thrashing `GRIT`).
>
> **Action:** Toggle `8 GB/s → 16 GB/s → 32 GB/s`.

---

## Slide 15 — Progressive Ablation (`A1`) & Safety Controls (`M4`) (`1:05`)
> Wire-only compression gets just `0.98×–1.04×` on `O1`. `+2-Bit PTE` unlocks `1.64×–2.06×` on `XRC4_BF16_KV` (`4–8 GB/s`). `+HBM Pool` delivers `1.13×–1.38×` on `O1`. All 9 `M4` negative controls pass: stationary `+0.0000%`, `N2_Oversub_Adv` `-0.02% / -1.42% / +0.19%` (`0c/64u`, `0 B` meta).

---

## Slide 16 — Results: Track B (`CompFetch-SW`) (`1:20`)
> Strictly separate zero-ASIC `gfx803` track (`77/77` runs): **9/9 positive cases beat BOTH `Raw-Demand` (`1.315×` geomean, up to `2.207×`) AND `Raw-Prefetch` (`1.171×` geomean, up to `1.583×`)**, cutting **`94.25%–98.35%`** PCIe wire bytes (avg `96.48%`). `oversub-llm-32g` flips positive (`1.009×`). `CodecFPShuffle` delivers **`1.667× / 1.786×`** vs Zero-Mask/BDI on `contended-llm-4g`. `neg-random-16g` wire Δ = `−0.48%`; `neg-irregular-16g` = `0/0/0` wasted prefetches (`0.676×`).

---

## Slide 17 — Honest Crossovers & Future Directions (`0:55`)
> Boundaries reported openly: `Oversub_Stencil2D @ 32G` (`0.907×` vs `GRIT`), `XRC4_BF16_KV @ 4–8G` (`0.902–0.925×` vs reactive `GRIT`, `2.055×/1.624×` vs `T2`), `neg-irregular-16g` (`0.676×`). Five next steps: dirty-page writeback re-encoding, 512-bit Gen5/Gen6 & NVLink scaling, OpenROAD ASAP7 post-PnR tapeout, multi-GB ROCm/CUDA LLM prototype, and multi-tenant QoS.

---

## Slide 18 — Summary & Key Takeaways (`0:40`)
> Four takeaways: dynamic codec selection (zero hardcoding), prefetch/LIBRA latency hiding, elastic HBM victim retention, and minimal hardware (`<0.0018%` Yosys-backed 7 nm scaling or zero-ASIC `CompFetch-SW`). All 312 runs, RTL, and Yosys logs are reproducible in-repo. Thank you — questions welcome!

---

## Appendix: Anticipated Q&A Defense Bank

1. **Q: How do you pick the compression algorithm dynamically without software overhead?**
   *A:* In Track A (`sdma_filter_top.v`), all 5 stateless engines race in parallel per 32 B beat in 1 cycle (`best_bytes < 32` wins). In Track B (`scenarios.cl`), `adaptive_update()` probes `Zero-Mask → BDI v2 → FP-Shuffle → Raw` against `53,248 B` and locks in immediately on the first codec that compresses well — re-probing every 32 transfers only after a fallback.
2. **Q: Does prefetching / LIBRA actually hide compression & decompression latency?**
   *A:* Yes. On Track A, the inline filter takes 3 ns in RTL so wire savings dominate immediately, and 2-bit PTE hints cut LIBRA's `C_mig` so compressible pages migrate earlier (0 → 100–103 migs on BF16 KV). On Track B, `StreamWindow=4` overlaps SW encode/PCIe/decode behind CU compute, yielding `1.21×–1.82×` over serialized `comp-demand`.
3. **Q: Is `<0.0018%` real post-PnR silicon?**
   *A:* Gate counts (`42,486 GE` enc, `28,399 GE` dec, `0` memory cells) are real **Yosys 0.72+post** outputs; the 7 nm area (`0.0059–0.0089 mm²` incl. 2× margin) is literature-grounded scaling, NOT post-PnR silicon.
4. **Q: Is the victim pool given extra VRAM?**
   *A:* Never — strict Equal-Total-VRAM parity charges every metadata byte, staging frame, `.hsaco`, queue, scratch, root page, and pool extent inside the exact same HBM quota (`0 / 312` violations).
5. **Q: Why does `Oversub_Stencil2D @ 32G` dip to `0.907×` vs `GRIT`?**
   *A:* At 32 GB/s Gen4, 418 real synchronous `localMemPort` unpacks (`111.4 µs`) catch up to wire savings. Pipelined DMA unpack engines directly address this.
6. **Q: What about dirty-page writebacks and Gen5/NVLink?**
   *A:* Dirty writeback re-encoding is #1 future work; widening the `0-SRAM` filter from `256 b` to `512 b` reaches `64 GB/s @ 1 GHz` while staying `<0.004%` of a 7 nm die.
