# CompFetch-SW Knowledge Base: Literature-to-Architecture Mapping

This knowledge base synthesizes the highest-leverage multi-GPU memory management, prefetching, and compression papers from [`PAPERS/`](../../PAPERS/) to guide **CompFetch-SW**: **Adaptive Software Compression + Feedback-Directed Prefetching + Compressed HBM Retention on Real Multi-GPU Systems with Minimal Hardware Changes**.

## Core Thesis & Hardware Boundary

Real multi-GPU systems do **not** have a dedicated compression ASIC or a fictional "Page Migration Controller (PMC)" hardware block. Instead, they have:
- Programmable Compute Units (CUs/SMs) with idle issue cycles and unused registers/LDS during memory/interconnect stalls (**CABA**, ISCA '15), and
- Existing DMA / Copy Engines (SDMA / CE) that transfer variable-length buffers over PCIe/NVLink.

**Minimal Hardware Boundary**: Only a tiny indirect-length descriptor/ring extension (`~33 KB` SRAM per GPU in `timing/compression/physical.Controller`, zero codec/CRC logic on the DMA engine). All compression, decompression, CRC verification (when enabled), `s_memtime` cost probing, extent allocation, compressed-pool lookup, and prefetch prediction execute as real compiled `gfx803` GCN3 wavefront instructions on GPU CUs.

---

## Architecture-to-Literature Mapping

| CompFetch-SW Component | Primary Literature Basis | Key Adopted Insight | How CompFetch-SW Differs / Advances |
| :--- | :--- | :--- | :--- |
| **Header-Split Pipelined GPU Codecs** (`Zero-Mask`, `BDI`, `FP-Shuffle`) | **CODAG** (arXiv '23), **Gompresso** (arXiv '16), **High-Throughput Comp.** (CF '25), **HyComp** (MICRO '15), **Falcon** (arXiv '25) | Eliminate serialized `s_waitcnt` / barrier stalls; use all-lane warp intrinsics (`ds_bpermute`/`ballot`) without leader-thread bottlenecks; coalesce header reads & prefix-sum offsets; cluster FP exponents. | Runs **100% in GPU wavefronts** on 16 KiB sub-chunks with zero-LDS register shuffles, optional CRC-off fast path (relying on PCIe LCRC/ECRC), and packet-boundary bypass (`>=256 B` savings). |
| **Idle-Resource Execution & Priority Yielding** | **CABA** (ISCA '15) | Memory-bound GPU phases leave compute/register capacity idle; low-priority assist warps must yield to foreground work. | Implemented purely via HSA persistent waves + `s_setprio 3` (demand) vs `s_setprio 0` (speculative/background) on shared CUs (`DedicatedHelperCUs` retained as ablation). |
| **Online `s_memtime` Adaptive Admission & Codec Selection** | **Adaptive Cache Compression** (ISCA '04), **Toggle-Aware** (HPCA '16), **Adaptive Inter-GPU** (IPDPS '19), **HyComp** (MICRO '15) | Never compress blindly: only compress when saved transfer/eviction penalty outweighs codec latency + expansion risk; align metadata contiguously. | Uses real GPU `s_memtime` cycle probes + helper `sample_fast` metrics (`z, d, e`) + 64-B PCIe flit-savings threshold (`<=70%` of 64 KiB) to auto-bypass incompressible streams. |
| **Compressed HBM Victim Retention Pool** | **SMC & SLCP** (ICPP '24), **Base-Victim** (ISCA '16), **Buddy Compression** (ISCA '19), **LCP** (MICRO '13) | Under VRAM oversubscription, retaining compressed read-only pages in local HBM avoids slow PCIe re-fetches; fixed-size/extent packing prevents overflow relocation thrashing. | Uses **4 KiB extent allocation + CLOCK eviction** in GPU2 VRAM and **local HBM-to-HBM GPU decode** (`FLAG_LOCAL_DECODE`, 0 PCIe bytes), compared fairly under **equal total VRAM**. |
| **Feedback-Directed Multi-Stride Prefetching + Demand-First DMA** | **FDP** (HPCA '07), **PADC** (MICRO '08), **HPAC** (MICRO '09), **LIBRA** (ISCA '26), **MIRAGE** (ASPLOS '27 sub.), **Stride-Aware** (ISMM '26) | Dynamically tune prefetch degree (`d=0..4`) from accuracy/lateness/pollution + link congestion; never block demand hits on unrelated prefetches; give demand strict priority over speculative transfers. | Couples prefetch aggressiveness `d` directly to **link congestion telemetry** and **compressed pool residency**, overlapping 4-page pipelined DMA windows without hardware NoC router or MMU changes. |

---

## Sub-Guides

1. [**GPU Software Codecs & Layout Optimizations**](gpu-software-codecs.md)
2. [**Feedback Prefetching & Compressed HBM Retention**](prefetch-and-retention.md)
3. [**Evaluation Methodology, Fairness & Paper Positioning**](evaluation-and-positioning.md)
