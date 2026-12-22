# Unified CompFetch (MICRO 2027) — Presenter Script

Companion script for [`index.html`](index.html). Written for a natural, engaging **18-minute conference talk** followed by **5 minutes of Q&A**.

> **Pre-Talk Checklist**
> - Open [`index.html`](index.html) in Chrome/Edge/Safari/Firefox (works 100% offline via `file://`).
> - Press `F` for fullscreen, `T` to pick **Dark** (dim auditorium) or **Light** (bright room), `P` if you want to pause ambient packet animations.
> - Press `N` if you want compact floating speaker notes on a secondary screen, or `G` during Q&A to jump directly to any chart.
> - **Golden Integrity Rule:** Never mix Track A (`CompFetch-SDMA` inline filter) and Track B (`CompFetch-SW` zero-ASIC GPU software) numbers in the same claim.

---

## Pacing Overview (~18:00 Total)

| Slide | Title | Time | Elapsed |
| :---: | :--- | :---: | :---: |
| 1 | Title Hero — Unified CompFetch | `0:45` | `0:45` |
| 2 | The Twin Multi-GPU Walls | `1:00` | `1:45` |
| 3 | Why Prior Approaches Fall Short | `1:15` | `3:00` |
| 4 | Unified CompFetch 4-Pillar Overview | `1:15` | `4:15` |
| 5 | Compression Algorithms Deep Dive (Interactive) | `1:30` | `5:45` |
| 6 | Making GPU Software Codecs 7.1× Faster | `1:15` | `7:00` |
| 7 | Prefetching & Closed-Loop Arbitration | `1:15` | `8:15` |
| 8 | Local HBM Compressed Victim Pool | `1:15` | `9:30` |
| 9 | Two Empirical Physical Laws (Flit Explorer) | `1:15` | `10:45` |
| 10 | Real Hardware Cost (Yosys 0.72 & iverilog) | `1:15` | `12:00` |
| 11 | Methodology, Workloads & Strict Fairness | `0:50` | `12:50` |
| 12 | Results — Track A (`CompFetch-SDMA`) | `1:30` | `14:20` |
| 13 | Progressive Ablation (`A1`) & Negative Controls (`M4`) | `1:10` | `15:30` |
| 14 | Results — Track B (`CompFetch-SW`) | `1:25` | `16:55` |
| 15 | Honest Crossovers & Future Directions | `1:00` | `17:55` |
| 16 | Summary & Key Takeaways | `0:45` | `18:40` |

---

## Slide 1 — Title Hero (`0:45`)
**Goal:** Hook the audience with the dual problem and our minimal-hardware promise.

**What to Say:**
> Hello everyone. Modern multi-GPU systems hit two walls at once: narrow PCIe bandwidth and finite HBM capacity. Today I'm presenting **Unified CompFetch** — a minimal-hardware co-design that compresses transfers, closes the loop with placement and prefetching, and keeps evicted victims compacted inside local HBM.
>
> We evaluate two strictly separated deployment points. First, **Track A** adds a **0-SRAM inline SDMA filter** under **0.0018% of a 7 nm GPU die** (including a 2× SoC margin), beating GRIT by **1.22×** and LIBRA by **1.25×** at 16 GB/s. Second, **Track B** runs **zero codec ASIC** — 100% compiled `gfx803` GPU instructions — achieving **1.32×** geomean speedup and cutting **96.5%** of PCIe wire bytes. All **312 runs** enforce strict Equal-Total-VRAM fairness.

**On-Screen Action:** Pause briefly so the audience sees the animated dual-GPU flow (raw 65-flit wire vs. compressed stream and 2-bit PTE feedback).

**Transition:** *Let's look at why both walls matter together.*

---

## Slide 2 — The Twin Multi-GPU Walls (`1:00`)
**Goal:** Make the 16×–128× bandwidth gap and 200%–253% oversubscription visceral.

**What to Say:**
> Look at the asymmetry on the left. Local HBM feeds compute units at over **512 GB/s**, while inter-GPU PCIe Gen3 and Gen4 links carry only **4 to 32 GB/s** — that's **16× to 128× narrower**, and even worse across root complexes.
>
> When an LLM KV-cache, sparse graph, or scientific stencil exceeds local HBM by **200% to 253%**, demand paging stalls compute behind raw transfers, and even a good prefetcher saturates PCIe moving uncompressed bytes. Worse, shrinking only the wire doesn't help capacity — evicted pages still overflow HBM and get re-fetched over and over.

**On-Screen Action:** Gesture from the wide teal HBM bar down to the thin coral 4–8 GB/s bar, then point to the striped `153% overflows HBM` region.

**Transition:** *So why haven't existing proposals already solved this?*

---

## Slide 3 — Why Prior Approaches Fall Short (`1:15`)
**Goal:** Ground each gap in exact measured evidence rather than hand-waving.

**What to Say:**
> We tested and analyzed five existing directions, and each misses at least one piece:
> - **GRIT** migrates raw uncompressed pages reactively. It wastes up to 498 KB on Cross-RC, and on **W7 Transpose** it thrashes catastrophically — 250 migrations, **37.7× slower** than staying put.
> - **LIBRA** uses an uncompressed migration cost model. On narrow 4–8 GB/s Cross-RC links, it actually refuses to migrate compressible BF16 KV pages — **zero migrations** — running **1.62× to 2.06× slower** than CompFetch.
> - **Wire-only compression** trims PCIe bytes, yet leaves oversubscribed GPUs stuck at the same HBM frame wall, delivering only **0.98× to 1.04×** over LIBRA.
> - **Heavyweight ASICs** like SMC-SLCP or Buddy Compression embed SRAM history buffers and invasive memory-controller edits — expensive on commodity dies (literature cites **+2.36%** router area alone for custom NoC VCs).
> - **Naive GPU software codecs** serialize waves, interleave headers, and burn cycles on software CRC32, taking **175 to 223 µs** per 64 KiB page.

**On-Screen Action:** Trace down the highlighted bottom row of the comparison matrix — all green checkmarks at `<0.0018%` / `0 ASIC`.

**Transition:** *Here is how Unified CompFetch puts all five pieces together.*

---

## Slide 4 — Unified CompFetch 4-Pillar Overview (`1:15`)
**Goal:** Give the mental map of the two strictly separated tracks and four pillars.

**What to Say:**
> Unified CompFetch organizes four mechanisms across the minimal-hardware spectrum.
>
> Along the top lane — **Track A**, `CompFetch-SDMA` — we combine: **(1)** a **0-SRAM stateless inline SDMA filter** running at 32 GB/s line rate, **(2)** an **89-flip-flop congestion gate** feeding **2-bit PTE compressibility hints** into LIBRA, and **(3)** a **512 B-extent local HBM compressed victim pool** with Elastic Reclamation.
>
> Along the bottom lane — **Track B**, `CompFetch-SW` — we ask: *what if you can't add even a tiny codec filter?* It runs **100% compiled `gfx803` persistent kernels** with a **4 KiB Bimodal CLOCK pool** over just a **33,120-byte** indirect SDMA ring. Crucially, we keep Track A and Track B strictly separated in every table and claim.

**On-Screen Action:** Click **Pillar 2** and **Pillar 4** buttons briefly so the diagram highlights both lanes and the inspector panel updates.

**Transition:** *Let's zoom into the compression algorithms themselves.*

---

## Slide 5 — Compression Algorithms Deep Dive (`1:30`)
**Goal:** Show how zero-dictionary codecs beat Zero/BDI/LZ4 on dense LLM FP/BF16 tensors.

**What to Say:**
> We deliberately avoided LZ77 history dictionaries so we need zero SRAM. On the left, you can inspect our four lightweight beat-level codecs:
> - **Zero-Mask** packs only nonzero words behind a 1-byte bitmap — turning a sparse 32-byte beat into **9 bytes** (and all-zero beats into 1 byte).
> - **Base-Implicit BDI v2** uses `word[0]` as the base and checks 8- and 16-bit deltas in parallel — cutting smooth stencil beats to **13 bytes**.
> - Now look at LLM KV-caches. Dense BF16, FP16, and FP32 floats have *noisy random mantissas* — so Zero, BDI, and even LZ4 all score **0.0%**! Look at the **M3 chart** on the right.
> - Our **FP-Shuffle** (Track B software, using register-only `ds_bpermute`) and **Stateless Exp-Plane** (Track A 0-SRAM RTL) separate sign+exponent MSBs from mantissa LSBs — unlocking **26.9%** on dense BF16, **43.8%** on FP16, **52.8%** on FP32, and **60.0%** on sparse BF16 KV, with **0.0% expansion** on random adversarial data.

**On-Screen Action:** Click **BDI v2**, then **FP-Shuffle (SW)**, then **Exp-Plane (0-SRAM)** tabs; hover over the `bf16-kv` and `fp32-kv` bars in the M3 chart.

**Transition:** *Running these codecs in hardware is fast — how do we make them fast in GPU software too?*

---

## Slide 6 — Making GPU Software Codecs 7.1× Faster (`1:15`)
**Goal:** Explain the 4 GPU micro-architectural optimizations in `persistent.cl`.

**What to Say:**
> Naive single-wave GPU codecs stall for 175 to 223 µs per 64 KiB page. We engineered four optimizations in real `gfx803` OpenCL:
> 1. **4-SIMD parallel workgroups (`wg=256`)** — one wave64 per SIMD to hide HBM latency.
> 2. **Header-first split layout with register-only `ds_bpermute` prefix sums** — eliminating serialized lanes and leaving **zero bytes of private-memory spill**, even dropping VGPRs from 66 to 62 in the consumer kernel.
> 3. **`FLAG_SKIP_CRC`** — instead of burning ALU cycles on software CRC32, we reuse PCIe's hardware link ECRC, cutting dynamic instructions **2.48×** (`128,882 → 51,930`).
> 4. **Early `<256 B` fallback** — aborting encoding on incompressible pages immediately.
>
> Result: **Zero-Mask drops 7.1×** (`175.3 → 24.86 µs`) and **BDI drops 4.4×** (`222.5 → 50.71 µs`). Note for rigor: `TransformEnd` is stamped before CRC finalization, so the microbench isolates kernel transform time while E2E apps show the full **1.06×–2.33×** Skip-CRC win.

**On-Screen Action:** Trace the top-vs-bottom bar pairs on the horizontal latency chart.

**Transition:** *Fast codecs alone aren't enough — they must coordinate with prefetching and placement.*

---

## Slide 7 — Prefetching & Closed-Loop Arbitration (`1:15`)
**Goal:** Explain both Track B's GPU prefetcher and Track A's 89-FF gate + 2-bit PTE loop.

**What to Say:**
> On the left — **Track B** — the GPU drives its own prefetching without host callbacks. It probes live fetch latency using `s_memtime`, runs a **2-way feedback stride prefetcher (`d=0..4`)**, keeps `StreamWindow=4` with **demand-first `HighPrio` preemption**, and watches the `0xe008` SDMA congestion register. On SpMV, **212 of 219** prefetches are useful with zero late; on irregular random access, it issues **zero** wasted prefetches.
>
> On the right — **Track A** — we close the loop with LIBRA using a **canonical 2-bit PTE compressibility hint** populated strictly causally by a passive 0-SRAM RDMA egress tap inspecting the first two returning 64 B lines. Gating that hint behind an **89-flip-flop congestion gate** (counting remote *candidate evaluations*, 8 pages in 1 ms) solves two subtle bugs at once: it blocks premature migrations on short bursts (**W4a: 2.43× vs LIBRA**), and prevents bootstrap deadlock on starved 4–8 GB/s Cross-RC links (**unlocking 100–103 migrations, 2.06× vs LIBRA**).

**On-Screen Action:** Toggle **Light Burst (W4a)** → **Cross-RC (BF16 KV)**, and click **2'b01** (RDMA bias) vs **2'b11** (0.25× C_mig).

**Transition:** *Now let's break the second wall — HBM capacity.*

---

## Slide 8 — Local HBM Compressed Victim Pool (`1:15`)
**Goal:** Make zero-PCIe victim hits and Elastic Reclamation crystal clear.

**What to Say:**
> Remember: wire-only compression unpacks back into full HBM frames, so oversubscribed workloads still thrash. Our **local HBM compressed victim pool** keeps evicted victims compacted inside local HBM.
>
> When a compute unit re-accesses an evicted page, it hits the pool, unpacks **locally** — **243 to 276 ns** over real `localMemPort` packets in Track A, or wave-parallel `OCQ/IDQ` decode in Track B — transferring **zero PCIe bytes**.
>
> And what if the workload is completely random and incompressible (`2'b01`)? **Elastic Reclamation** immediately hands those pool extents back as full 1.0× uncompressed frames — **zero metadata, zero staging frames, zero unpacks**! Every single byte is accounted for under Equal-Total-VRAM parity with **0 violations across 312 runs**.

**On-Screen Action:** Click **1. Active HBM Hit** → **2. Compressed Pool Hit** → **3. Elastic Reclamation** to animate all three paths.

**Transition:** *Before showing benchmarks, let's share two physical laws we uncovered.*

---

## Slide 9 — Two Empirical Physical Laws (`1:15`)
**Goal:** Deliver the memorable systems insight behind our RTL width and 4 KiB coalescing.

**What to Say:**
> Sweeping inline codec parameters revealed two sharp physical cliffs.
>
> **Law 1 — Throughput Floor:** Inline codec throughput must be at least link bandwidth (`TP_codec ≥ Link_BW`). On a 16 GB/s PCIe Gen3 x16 link, dropping the codec to 8 GB/s causes queueing collapse: wait explodes to **209.7 µs**, turning compression into a **0.906× slowdown**! Our `II=1` RTL delivers **32 GB/s at 1 GHz**, staying well above line rate.
>
> **Law 2 — PCIe Flit Granularity:** PCIe transfers quantize into **64 B flits** with 16 B raw or 20 B compressed framing. Look at this live calculator: shrinking a 64 B cacheline from 80 B to 71 B (51 B payload) still consumes **2 flits** — saving zero transactions while adding latency (**0.969× cliff**)! Coalescing to a full **4,096 B page** plus our **Flit-Aware Bypass Gate** collapses 2,015 flits down to **61 flits (−97.0%)** with **0 ns** queue wait.

**On-Screen Action:** Drag the **Compressed Payload** slider from `51 B` down to `44 B` to watch `BYPASS` flip to `ACCEPT`, then click **4,096 B Page**.

**Transition:** *How much silicon does a 32 GB/s filter actually cost? We synthesized it to find out.*

---

## Slide 10 — Real Hardware Cost (`1:15`)
**Goal:** Present Yosys synthesis cleanly while maintaining strict academic honesty about 7 nm scaling.

**What to Say:**
> We implemented the complete Track A stateless filter in pure Verilog-2001 and passed **364/364 functional assertions** (including 348 bit-exact round-trip beats) in `iverilog 13.0`.
>
> We then ran real gate-level synthesis with **Yosys 0.72+post**. It confirmed **zero SRAM or memory cells** in the filter: **42,486 GE** encoder (`1,081` FFs including the 89-FF gate) and **28,399 GE** decoder (`514` FFs) — **70,885 GE bidirectional**, or **74,061 GE** including a 256-bit CRC32 allowance.
>
> Now, to be strictly transparent: the gate counts and 0-SRAM audit are **Yosys-synthesized**, while the **7 nm die area** (`0.0059–0.0089 mm²`, **`<0.0018%`** of a 520–750 mm² die even with a **2× SoC integration margin**) and `3.18–12.89 mW` power are **literature-grounded scaling estimates**, *not* signed-off post-PnR silicon. Track B's indirect SDMA ring is an exact **33,120 bytes** from `controller.go` (`0.0014%–0.0029%`).

**On-Screen Action:** Hover over `exp_plane_enc` (`19,091.5 GE`) to show where most gates live, and nod to the amber Evidence Honesty note.

**Transition:** *Let's briefly review our methodology before diving into the numbers.*

---

## Slide 11 — Methodology, Workloads & Fairness (`0:50`)
**Goal:** Pre-empt fairness objections before showing results.

**What to Say:**
> Three invariants govern our evaluation:
> 1. **Strict track separation:** Track A (`235/235` inline hardware-timed runs) and Track B (`77/77` 100% instruction-executed `gfx803` runs) are never mixed.
> 2. **Attribution ladder:** Track A compares `T0` Stock UVM, `T1` Direct RDMA, `T2` Uncompressed LIBRA and GRIT, against `T3-Unified` across oversubscribed (`O1`), 4-GPU Cross-RC (`X1`), progressive ablation (`A1`), classic `W1–W7` (`M1`), codec profiles (`M3`), and safety controls (`M4`).
> 3. **Equal-Total-VRAM parity:** Every single byte CompFetch touches — metadata, staging frames, `.hsaco`, queues, scratch, root page, and compressed pool — is matched by extra uncompressed frames for raw, GRIT, and LIBRA baselines. **Zero violations.**

**On-Screen Action:** Gesture left (Track A) vs. right (Track B), then the green Equal-Total-VRAM strip at the bottom.

**Transition:** *Let's look at Track A results first.*

---

## Slide 12 — Results: Track A (`CompFetch-SDMA`) (`1:30`)
**Goal:** Show consistent multi-baseline wins and link-rate scaling.

**What to Say:**
> On **200%–239% oversubscribed workloads** at **PCIe Gen3 x16 (16 GB/s)**, Unified CompFetch-SDMA achieves **1.640×** geomean over RDMA, **1.221×** over GRIT, and **1.245×** over LIBRA — winning **5 out of 5** workloads against both, while saving **26.8%** wire bytes.
>
> Watch what happens when we switch to **8 GB/s**: gains jump to **1.919× / 1.298× / 1.317×** (`LLMKV_FP32` hits **2.315×** vs RDMA!). On **32 GB/s Gen4**, geomean remains positive (**1.254× / 1.041× / 1.039×**), cutting **40.4%** wire bytes.
>
> And on the right: on 4-GPU Cross-RC, `XRC4_BlockSparse` beats both baselines across all 4 links (**75–82%** wire cut), and `XRC4_BF16_KV` unlocks 100–103 migrations for **2.06× / 1.62× vs LIBRA**. On classic `W4a` burst, we beat LIBRA **2.43×** — and stay **37.7× faster** than thrashing GRIT on `W7 Transpose`.

**On-Screen Action:** Click **8 GB/s**, pause 2 seconds, click **16 GB/s**, then **32 GB/s** (briefly noting Stencil2D crosses over to 0.907× — previewing Slide 15).

**Transition:** *Where exactly does each piece of that speedup come from?*

---

## Slide 13 — Progressive Ablation (`A1`) & Safety Controls (`M4`) (`1:10`)
**Goal:** Prove mechanism synergy and zero harm on negative controls.

**What to Say:**
> Slide 13 answers the #1 reviewer question: *how much comes from wire compression vs. PTE feedback vs. the HBM pool?*
>
> Look at the gray bars — **WireOnly** gives just **0.98× to 1.04×** over LIBRA on oversubscribed `O1`. Adding **2-bit PTE feedback** (amber) immediately unlocks **1.64× to 2.06×** on starved `XRC4_BF16_KV` at 4–8 GB/s. And adding the **local HBM victim pool** (teal) delivers the full **1.13× to 1.38×** jump on `O1`!
>
> On the right, all **9 negative controls (`M4`) pass**: stationary `N1` and `N3` show literally **`+0.0000%`**, and even 128 fully random pages over 64 frames (`N2_Oversub_Adv`) trigger **0 compressed pages, 0 B metadata, and 0 unpacks** — staying within `+0.19%` (and even `−1.42%` faster at 16G).

**On-Screen Action:** Point at `XRC-KV (4G)` amber jump, then `BF16 (16G)` teal jump, then the green `N2_Oversub_Adv` rows.

**Transition:** *Now let's switch strictly to Track B — what if we have zero codec ASIC at all?*

---

## Slide 14 — Results: Track B (`CompFetch-SW`) (`1:25`)
**Goal:** Show that even pure GPU software achieves 9/9 positive wins under Equal-Total-VRAM.

**What to Say:**
> Keeping Track B strictly separate: **CompFetch-SW** uses **zero codec ASIC** — 100% compiled `gfx803` instructions across **77/77 verified runs**.
>
> Across **all 9 positive regimes**, CompFetch-SW beats **both** `Raw-Demand` (**1.315× geomean**, up to **2.207×** on `contended-spmv-4g`) **and** `Raw-Prefetch` (**1.171× geomean**, up to **1.583×**), while cutting PCIe wire traffic by **94.25% to 98.35%** — **96.48% on average**, up to **60.8× fewer bytes**! Even at **32 GB/s PCIe Gen4**, our wave-parallel consumer pushes `oversub-llm-32g` positive at **1.009×**.
>
> Notice the ablation on the right: on `contended-llm-4g`, `CodecFPShuffle` achieves **1.667× over Zero-Mask** and **1.786× over BDI** because Zero-Mask and BDI score **0 pool hits** on BF16 KV tensors. And on our negative controls, Elastic Reclamation holds `neg-random-16g` wire delta to **−0.48%**, while `neg-irregular-16g` wastes **0/0/0 prefetches** (though honestly paying software probe latency: `0.676×`).

**On-Screen Action:** Hover over `spmv-4g*` (`2.207×`) and `llm-32g` (`1.009×`) to show interactive tooltips.

**Transition:** *Let's wrap up with honest boundaries and where this work goes next.*

---

## Slide 15 — Honest Crossovers & Future Directions (`1:00`)
**Goal:** Build reviewer trust with transparent limits and a concrete 5-item roadmap.

**What to Say:**
> Every real system has operating boundaries, and we report ours openly. On Track A at **32 GB/s**, `Oversub_Stencil2D` dips to **0.907× vs GRIT** because 418 synchronous local unpacks catch up to Gen4 wire savings. On `XRC4_BF16_KV` at 4–8 GB/s, we double LIBRA but trail reactive GRIT by 7–10% due to LIBRA's delayed evaluation interval. And on Track B's `neg-irregular-16g`, software probing costs CU cycles where inline hardware stays within `0.19%`.
>
> Those exact bottlenecks point to five high-impact next steps:
> 1. **Dirty-page writeback re-encoding** inside the compressed pool.
> 2. **512-bit PCIe Gen5/Gen6 & NVLink scaling** (64–128 GB/s, still `<0.004%` die) plus pipelined DMA unpacks.
> 3. **OpenROAD ASAP7 post-PnR tapeout** to replace literature scaling with signed-off silicon timing and power.
> 4. **Multi-GB LLM KV-cache prototype** on real ROCm/CUDA GPUs (MI250X / H100).
> 5. **Multi-tenant QoS** dynamically sizing pool quotas via live 2-bit PTE histograms.

**Transition:** *To leave you with four clear takeaways…*

---

## Slide 16 — Summary & Key Takeaways (`0:45`)
**Goal:** Land cleanly and open Q&A with a crisp 4-pillar summary.

**What to Say:**
> Four takeaways:
> - **Minimal silicon:** Our 0-SRAM inline filter synthesizes to **70,885 GE / 0 memory cells** in Yosys (**`<0.0018%`** 7 nm scaling incl. 2× margin).
> - **Co-designed control:** Respecting `TP ≥ Link_BW`, 4 KiB coalescing (`−97.0%` flits), and the 89-FF gated 2-bit PTE loop eliminates bursts and unlocks starved KV migrations.
> - **Capacity beats wire alone:** Elastic local HBM victim retention is what delivers **1.22× / 1.25×** over GRIT/LIBRA at 16 GB/s with ≤`+0.19%` random-data overhead.
> - **Commodity-ready software:** Even with zero codec ASIC, `CompFetch-SW` wins **9/9 positive regimes** (`1.32×` vs Raw-D, `96.5%` wire cut).
>
> All **312 runs, RTL, and Yosys logs** are reproducible in our repository. Thank you — I'm happy to answer your questions!

---

## Appendix: Anticipated Q&A Defense Bank

1. **Q: Is `<0.0018%` real taped-out silicon?**
   *A:* Gate counts (`42,486 GE` enc, `28,399 GE` dec, `0` memory cells) and functional tests (`364/364`) are real **Yosys 0.72+post** and **iverilog 13.0** outputs. The 7 nm area (`0.0059–0.0089 mm²` incl. 2× SoC margin) and power (`3.18–12.89 mW @ 1 GHz`) are **literature-grounded scaling estimates** over 520–750 mm² dies, *not* post-PnR silicon. OpenROAD ASAP7 PnR is our #3 next step.

2. **Q: Why not just use wire-only compression or just GPU software?**
   *A:* Wire-only hits the exact same HBM frame wall (`0.98×–1.04×` in `A1`). Pure GPU software (`CompFetch-SW`) works brilliantly with zero ASIC on 4–16 GB/s links and oversubscription (`1.315×`), *but* peaks around 2.4 GB/s per 16 waves — so uncontended 16–32 GB/s links benefit from the tiny `0-SRAM` inline filter (`II=1`, `32 GB/s`).

3. **Q: Is your HBM victim pool comparison fair — aren't you getting extra memory?**
   *A:* Zero extra memory. Under **Equal-Total-VRAM parity**, every byte of metadata, staging frames (`2 × 4 KiB`), `.hsaco` code, queues, scratch, root page, and compressed extents is charged inside the exact same destination HBM quota as Raw/GRIT/LIBRA baselines (**0 / 312 violations**).

4. **Q: Why did `Oversub_Stencil2D` slow down to `0.907×` vs GRIT at 32 GB/s?**
   *A:* We model real synchronous `localMemPort` unpack latency (`242.7–275.5 ns/op`). At 32 GB/s PCIe Gen4, wire transfer gets fast enough that 418 local unpacks (`111.4 µs`) slightly outweigh the 58.8% wire savings. Pipelined DMA unpack engines or bypassing the pool on fast Gen4+ links for low-CR pages resolves this.

5. **Q: How do you handle dirty-page writebacks in the compressed victim pool?**
   *A:* Currently our pool targets clean / read-mostly victims (such as LLM KV-caches, CSR matrices, and read-phase stencil halos). Extending it to dirty writebacks via incremental re-encoding on eviction is our #1 future work item.

6. **Q: Can this scale to PCIe Gen5/Gen6 (64–128 GB/s) or NVLink?**
   *A:* Yes — because the filter is pure combinational + 3-stage pipelined with **0 SRAM**, widening the datapath from `256 b` to `512 b` reaches `64 GB/s @ 1 GHz` while staying `<0.004%` of a 7 nm die. For `900 GB/s` NVLink, we expect bypass gating to engage aggressively except under severe capacity oversubscription.
