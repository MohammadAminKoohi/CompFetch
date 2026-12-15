# GPU Software Codecs & Transfer-Path Optimizations

Synthesized from **CABA** (ISCA '15), **CODAG** (arXiv '23), **Gompresso** (arXiv '16), **High-Throughput Compression** (CF '25), **MAG-Aware BDI** (CAL '20), **HyComp** (MICRO '15), **Falcon** (arXiv '25), **Toggle-Aware** (HPCA '16), **Adaptive Inter-GPU** (IPDPS '19), and **FinePack** (HPCA '23).

---

## 1. Why Naive GPU Software Codecs Lose at 16–32 GB/s PCIe

Our baseline `gpu-demand-paging-v3` measurements (`82–128 us` encode + `84–108 us` decode per 64 KiB page) lost to raw DMA (`~4–5 us` warm at 16 GB/s) due to three bottlenecks identified in the literature:
1. **Per-Block Serialized Memory Waits (`s_waitcnt vmcnt(0)`)**: Loading 16 KiB in 64 sequential 256-byte steps with `ready()`/`s_waitcnt` on *every* step serializes HBM latency (`~200–300` cycles per step × 64 steps).
   - **CODAG Fix**: Pipeline bulk `load_async` reads (`2–4` steps ahead) and coalesce output writes to 4 B alignment; avoid leader-thread barriers and `shfl` broadcasts where all lanes can compute offsets directly.
2. **Sequential Metadata-Before-Payload Parsing on Decode**: Interleaving block headers (`mask`, `base`, `width`) with variable-length payloads forces `ld(header) -> wait -> compute ptr -> ld(payload) -> wait` 64 times per sub-chunk.
   - **High-Throughput Compression (CF '25) & Toggle-Aware (HPCA '16) Fix**: **Consolidate metadata into a contiguous header array** at offset `0` (`64 × 8 B = 512 B` for Zero-Mask; `64 × 16 B = 1024 B` for BDI), followed by the dense payload. On decode:
     1. All 64 lanes load all 64 headers in **1–2 coalesced bursts** (`1` `s_waitcnt`).
     2. Compute per-block payload offsets via a **6-step register warp prefix sum** (`ds_bpermute`, zero LDS bank conflicts).
     3. Issue pipelined `load_async` + `store_async` across blocks before a single final `drain()`.
   - Additionally, **Toggle-Aware** shows consolidating metadata reduces wire bit toggles on the interconnect.
3. **Unconditional Software CRC32 Overhead**: Raw DMA relies on PCIe hardware LCRC/ECRC (`0` GPU CU instructions). Running software CRC32 on every encoded/decoded word roughly **doubles** instruction count and register pressure.
   - **Production vs. Verification Split**: Introduce `FLAG_SKIP_CRC` (`flags & 0x8`) for fast PCIe transfers (relying on hardware link CRC), while retaining full GPU CRC32 (`flags & 0x8 == 0`) for corruption-injection and integrity verification tests.

---

## 2. Floating-Point & ML Tensor Compression (`FP-Shuffle + BDI`)

Integer codecs (`BDI`, `Zero-Mask`) struggle on FP32/BF16 weights, activations, and KV-caches because mantissa low bits vary randomly even when exponents are clustered:
- **HyComp (MICRO '15)**: Splits IEEE-754 floats into `(sign, exponent, mantissa-high, mantissa-low)`; finds low-order mantissa bits are incompressible in **45%** of FP blocks, while exponents repeat heavily.
- **Falcon (arXiv '25)**: Uses float-to-integer / bit-plane transposition with adaptive sparse/dense row selection (sparse when zero-bytes `> 16/128 B`, achieving **3.34×** FP CR at **10.8–12.3 GB/s** on RTX 5080).
- **BPC (ISCA '16)**: Achieves **4.1:1** on integers and **1.9:1** on FP via delta + bit-plane XOR (`DBX`).

**CompFetch-SW Design (`CodecFPShuffle`, ID=6)**:
- Within each 64-lane block (256 B = 64 × 32-bit floats), transpose bytes across 4-lane groups in registers (`ds_bpermute` / byte extraction) so:
  - Bytes `[3]` (sign + 7 exponent bits) of all 64 floats pack into lanes `0..15`,
  - Bytes `[2]` (1 exponent LSB + 7 mantissa MSBs) pack into lanes `16..31`,
  - Low mantissa bytes `[1, 0]` pack into lanes `32..63`.
- Apply zero-mask / 1-byte delta (`BDI`) independently to the exponent/high-byte groups while emitting incompressible low-mantissa lanes verbatim if needed. Requires **0 LDS** and only register shuffles.

---

## 3. Granularity Alignment & Adaptive Admission Thresholds

- **MAG-Aware Compression (CAL '20) & High-Throughput Compression (CF '25)**: Compressing a block below the physical transfer burst (e.g., `64 B` cacheline / PCIe beat) saves **zero** wire transactions while still paying decode latency.
  - **Rule**: Enforce a **Packet-Boundary / Effective-Savings Gate**: if `compressed_subchunk_bytes > 16384 - 256` (or page total `> 0.70 * 65536` on non-oversubscribed links), emit raw (`flags &= ~1`).
- **Adaptive Cache Compression (ISCA '04)**: Compression is only net-positive when:
  $$\text{AvoidedMisses} \times \text{MissPenalty} > \text{PenalizedHits} \times \text{DecompLatency}$$
- **Adaptive Inter-GPU Compression (IPDPS '19)**: Uses a sampling-vs-running phase (7 txns sample → 300 txns run) minimizing $P = N + \lambda(L_C + L_D)$.
- **CompFetch-SW Online `s_memtime` Probe**: On the first page of a region (and every 32 pages), time the compressed transfer using GCN3 `s_memtime`. Bypass compression automatically if raw beats compressed latency AND VRAM is not oversubscribed (`~0%` penalty on cryptographic-random negative controls).
