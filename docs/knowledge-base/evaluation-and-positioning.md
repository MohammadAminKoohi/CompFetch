# Evaluation Methodology, Fairness & Paper Positioning

Synthesized from **LIBRA** (ISCA '26), **MIRAGE** (ASPLOS '27 sub.), **GRIT** (HPCA '24), **OASIS** (HPCA '25), **SMC** (ICPP '24), **High-Throughput Compression** (CF '25), and **Toggle-Aware** (HPCA '16).

---

## 1. Realistic System Regimes (No Artificial `0.25 GB/s` Crutches)

Prior `phase2/large-results` experiments only beat Raw-Prefetch at an artificial `0.25 GB/s` link cap. To meet **MICRO/ISCA/HPCA** standards, evaluation MUST demonstrate gains on realistic multi-GPU interconnects:
1. **PCIe Gen 3 x16 (`16 GB/s`) & Gen 4 x16 (`32 GB/s`) under VRAM Oversubscription (`125%`, `150%`, `200%`)**:
   - Models multi-GPU LLM KV-cache, SpMV/GNN, and scientific stencil working sets exceeding per-GPU frame capacity (matching **LIBRA** `70%` DRAM capacity / **SMC** `125%–150%` oversubscription).
2. **Shared / Contended Multi-GPU PCIe Links (`4 GB/s` & `8 GB/s` effective per-pair share)**:
   - Models 4-GPU / 8-GPU PCIe switch contention where multiple GPU pairs share a `16–32 GB/s` root complex link, plus concurrent `pressure_stream` / `pressure_compute` background kernels on shared CUs.
3. **Compute-Overlap Application Kernels**:
   - SpMV-style sparse dot-product and Stencil/GEMM-style compute loops on real paged 64 KiB tiles, proving software helper CUs do not starve foreground compute.
4. **Mandatory Negative Controls**:
   - **Incompressible Random Data at `16 GB/s`**: Online `s_memtime` / savings probe must auto-bypass compression with `~0%` wire expansion and `<= 3%` E2E overhead.
   - **Irregular Non-Strided Trace**: Feedback prefetcher must auto-throttle (`d -> 0`) without polluting HBM or links.
   - **Fits-in-VRAM Workload**: Must incur near-zero overhead when oversubscription is absent.

---

## 2. Required Baselines & Ablations

To isolate every contribution cleanly (avoiding the unattributed claims critiqued in `PHYSICAL_EXECUTION_AUDIT.md`):
- **Baselines (All Equal-Total-VRAM)**:
  1. `Raw-Demand`: Uncompressed DMA, all freed VRAM converted into extra uncompressed frames.
  2. `Raw-Prefetch`: `Raw-Demand` + adaptive multi-stride prefetching.
  3. `Comp-Demand`: Upgraded fast GPU SW codec only (no prefetch, no compressed retention).
  4. `Comp-Prefetch`: Upgraded fast GPU SW codec + adaptive prefetch (no compressed retention).
  5. `CompFetch-SW`: Full system (Fast GPU SW codec + `s_memtime` adaptive admission + feedback multi-stride prefetch + compressed HBM retention + demand-first DMA).
- **Hardware & Integrity Ablations**:
  - `Shared-CU` vs. `Dedicated-CU` helper placement (proving **CABA**-style idle-resource sharing works without dedicated CUs).
  - `CRC-off Fast Path` (relying on PCIe LCRC/ECRC, matching Raw DMA) vs. `CRC-on Verified Path`.

---

## 3. Positioning Against Concurrent Multi-GPU Literature

| System | Hardware Changes Required | Codec Location | Handles VRAM Oversubscription? | Key Limitation Addressed by CompFetch-SW |
| :--- | :--- | :--- | :--- | :--- |
| **GRIT** (HPCA '24) | PA-Cache (`352 B`), PTE bits, fault counters | None | Reactive migration/duplication only | Pays full uncompressed link & fault latency; no compression or prefetching. |
| **OASIS** (HPCA '25) | O-Table (`24 B`), pointer `Obj_ID` bits | None | Reactive object policy only | No bandwidth reduction or predictive hiding. |
| **LIBRA** (ISCA '26) | Per-SM MMAT (`6.5 KB/GPU`), L3 TLB SM-ID, CPU PPC | None | Cost-aware migration (`>200` access threshold) | Moves full uncompressed 4 KiB pages; no bandwidth/capacity compression. |
| **MIRAGE** (ASPLOS '27 sub.) | **Custom Gzip HW**, NoC VC priority routers (`+2.36%` router area), Shadow Region HW | Dedicated Gzip ASIC (`192 ns / 4 ns`) | Read-only Shadow Region (`1024` pages) | Requires **substantial GPU/NoC silicon changes** (Gzip ASIC + router VCs). |
| **SMC-SLCP** (ICPP '24) | Write-bitmap, MC buddy pools, PTE `compressed` bit, BPC ASIC | Dedicated BPC ASIC (`11` DRAM cyc) | Yes (single-GPU UVM) | Single-GPU only; requires dedicated MC hardware + BPC ASIC. |
| **CompFetch-SW (Ours)** | **Minimal SDMA indirect-length descriptor only** (`~33 KB` SRAM, zero codec ASIC, zero CU/NoC/MMU/TLB changes) | **Real GPU Wavefront Software** | **Yes** (GPU-SW 4 KiB extent pool + local HBM decode) | Achieves **both** E2E speedup and `-50%` to `-85%` PCIe wire reduction with minimal hardware changes. |
