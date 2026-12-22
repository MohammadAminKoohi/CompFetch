# Track B (`CompFetch-SW`): Binary ABI, Kernels & Fairness

Authoritative technical reference for the **100% instruction-executed `gfx803`** path (`CompFetch-SW`). Do not confuse this with Track A ([TRACK_A_LIBRA_PMC_MAP.md](TRACK_A_LIBRA_PMC_MAP.md)).

## 1. Architecture Summary

1. **4-SIMD GPU Software Codec Workers (`persistent_codec`, `wg=256`)** in [persistent.cl](../../mgpusim/compression/kernels/persistent.cl) and [persistent_lib.clh](../../mgpusim/compression/kernels/persistent_lib.clh):
   - 4 `wave64`s per CU (1 per SIMD across 4 helper CUs): **`0 B` private spills**, `10,912 B` LDS, `125` VGPRs, `104` SGPRs, `36,416 B` code.
   - Only local wave `lw==0` polls `iq+4`/`oq+4`, fills `__local uint desc[40]`, and updates tails while `lw=1..3` synchronize at `BARRIER()`.
   - **Header-First Split Layout**: Contiguous header array at offset `0` per 16 KiB sub-chunk (`512 B` for `Zero-Mask`, `64×8 B`; `1,024 B` for `BDI`/`FP-Shuffle`, `64×16 B`) followed by packed payload. Decode reads headers in coalesced bursts and computes offsets via a 6-step register `ds_bpermute` prefix sum (`0` LDS bank conflicts).
   - **Packet-Boundary Fallback**: Raw copy whenever encoded sub-chunk size `> 16384 - 256` (`< 256 B` / 4-beat savings).
   - **`CodecFPShuffle` (`id=6`)**: Register-only 4-lane byte transpose (`fp_shuffle4`) packing sign+exponent bytes (`byte[3]`), high mantissa (`byte[2]`), and low mantissa (`bytes[1:0]`) before BDI.
   - **Non-Blocking Local Decode (`FLAG_LOCAL_DECODE`, `0x10`)**: Skips the `while(qload(d+56)!=0)` spin in `persistent.cl` so GPU2 `OCQ` local HBM decodes never deadlock `IDQ` remote DMA.

2. **Minimal Indirect-Length SDMA Frontend (`physical.Controller`)** in [controller.go](../../mgpusim/timing/compression/physical/controller.go) and [stream.go](../../mgpusim/timing/compression/physical/stream.go):
   - **SRAM budget**: `33,056 B` base + `64 B` stream control registers = **`33,120 B` (`33.1 KB`) per GPU** when `Streaming == true`. **Zero codec or CRC logic**.
   - **Clock & throughput**: 1 GHz, at most 1 memory request and 1 outgoing packet per cycle, finite backpressure.
   - **`StreamWindow=1..4`**: Up to 4 concurrent 64 KiB pages (`Jobs = 4 * StreamWindow <= 16`, `Workers = 4`, ring depth `16`).
   - **`HighPrio` Arbitration**: Packets with `FLAG_HIGH_PRIO` (`0x2`) and control/ack packets strictly preempt speculative prefetch packets in `sendPacket`.
   - **Congestion Telemetry**: Writes `uint32(len(c.packets)) | (uint32(inflightPages) << 8)` to `RootPA + 0xe008` via real modeled memory writes.

3. **GPU-Side Paging, Retention & Adaptive Prefetch (`paged_consumer`)** in [scenarios.cl](../../mgpusim/benchmarks/phase2/gpu/scenarios.cl):
   - **Race-Free `OCQ`/`IDQ` Split**: Destination SDMA (`Source: false`) only touches `IDQ` (`dest_root + RingBytes`), leaving GPU2's `OCQ` (`dest_root + 0x0000`) exclusively owned by `paged_consumer` for non-blocking local HBM decode (**0 PCIe bytes** on pool hits).
   - **4 KiB-Extent `CompressedPool` (`poolBuffer`)**: Managed by `POOL_META` (`0xe400`, 64 entries), word-wise `POOL_BITMAP` (`0xea00`), and CLOCK eviction. Retains compressed pages with `TotalCompressedSize <= 49152 + 64 B`.
   - **64-Lane Parallel Lookups**: `lookup` (frames) and `pool_lookup` (`POOL_META`) execute across all 64 lanes via `load_async + ready + ballot + first` in one round-trip.
   - **`s_memtime` Adaptive Admission**: Probes `Zero-Mask (1) -> BDI (2) -> FP-Shuffle (6) -> Bypass (0)` against `47186 + 64 B` (no pool) or `53248 + 64 B` (with pool); re-probes every 32 transfers if bypassed.
   - **2-Way Stride Prefetch**: Confidence counters + ping-pong guard tune degree `d ∈ {0..StreamWindow}` every 8 accesses using `Useful/Late/Unused` and `CONGESTION (0xe008)`.

## 2. Locked 128-Byte Descriptor ABI

Keep identical across `persistent.cl`, `scenarios.cl`, `compression/persistent.go`, `timing/compression/physical/`, and `benchmarks/phase2/scenarios.go`.

| Byte Offset | Field | Values / Notes |
| :--- | :--- | :--- |
| `0..3` | `serial` | Monotonic job identifier |
| `4..7` | `op` | `1` = encode, `2` = decode |
| `8..15` | `srcVA` | Source virtual address |
| `16..23` | `dstVA` | Destination virtual address |
| `24..31` | `scratchVA` | Worker scratch virtual address |
| `32..35` | `codecID` | `0`=Bypass, `1`=ZeroMask, `2`=SIMTBDI, `3`=BPC, `4`=LZ4, `5`=GDeflate, `6`=FPShuffle |
| `36..39` | `inSize` | Input byte length |
| `40..43` | `expectedCRC` | Expected CRC32 (skipped when `FLAG_SKIP_CRC` set) |
| `44..47` | `flags` | Bitmask (see below) |
| `48..51` | `outSize` | Output byte length |
| `52..55` | `outCRC` | Computed CRC32 |
| `56..59` | `status` | `0`=free, `1`=submitted, `3`=done |
| `60..63` | `error` | Worker error code (`0` = OK) |
| `64..127` | Extended addresses | `srcPA`, `srcEncodedPA`, `dstEncodedPA`, `dstOutputVA`, `dstOutputPA`, `dstScratchVA`, `originalVA`, `dstEncodedVA` |

**Descriptor Flags (`offset 44`)**:
- `0x01`: `FLAG_COMPRESSED`
- `0x02`: `FLAG_HIGH_PRIO` (demand preemption in SDMA)
- `0x04`: `FLAG_PROFILE`
- `0x08`: `FLAG_SKIP_CRC` (skip SW CRC32; PCIe has LCRC/ECRC)
- `0x10`: `FLAG_LOCAL_DECODE` (non-blocking local HBM decode on GPU2 `OCQ`)
- `0x20`: `FLAG_KEEP_COMPRESSED` (retain encoded page in `CompressedPool`)

## 3. 64 KiB Root Page Layout

| Offset Range | Name | Purpose |
| :--- | :--- | :--- |
| `0x0000..0x41ff` | `OCQ` + `IDQ` | `2 * RingBytes = 16,896 B` (`Workers=4, Depth=16`) |
| `0x9000` | `TEMPLATES` | Descriptor templates copied to **both** `sourceRoot` and `destRoot` |
| `0xc000` | `PHYSICAL_PAGES` | `256 × 8 B` page table |
| `0xd000` | `TRACE` | `256 × 4 B` trace buffer |
| `0xe000` | `DEMAND` | GPU-written demand counter |
| `0xe004` | `READY` | Destination-ready publication |
| `0xe008` | `CONGESTION` | `len(packets) \| (inflightPages << 8)` |
| `0xe010..0xe01f` | `SLOT_READY[4]` | Per-slot completion counters (`StreamWindow=1..4`) |
| `0xe020` / `0xe028` | `dest_encoded` / `pool_base` | Encoded staging and compressed pool base pointers |
| `0xe100` | `TAGS` | Active frame tags |
| `0xe200` | `PREFETCH_FLAGS` | Speculative prefetch metadata |
| `0xe300..0xe3ff` | `STATE` | Consumer state (incl. `OCQ_INFLIGHT_*` at `+192/208/224`) |
| `0xe400` | `POOL_META` | 64-entry extent metadata table |
| `0xea00` | `POOL_BITMAP` | Word-wise 4 KiB extent allocation bitmap |
| `0xf000` | `HelperTiming` | 64-record worker timing ring |

## 4. Equal-Total-VRAM Fairness & 56-Run Evaluation Matrix

Every destination-GPU byte allocated by `CompFetch-SW` (`VRAM_comp`: active frames, `CompressedPool`, encoded staging, 64 KiB root page, `OCQ`/`IDQ` rings, scratch, `36,416 B` `persistent.hsaco`, consumer buffers) is granted to raw baselines as extra uncompressed 64 KiB frames (`EqualBudgetRawFrames`):

```text
AvailableVRAM = VRAM_comp + 64 KiB
N_raw         = max(1, floor((VRAM_comp - VRAM_raw_base) / 64 KiB))
```

Every run in [run_compfetch_sw_eval.py](../../scripts/run_compfetch_sw_eval.py) asserts `DestinationAllocatedVRAM <= AvailableVRAM` and bit-exact golden verification across:
- **8 cases** (in [workloads.go](../../mgpusim/benchmarks/phase2/workloads.go)): `oversub-spmv-16g`, `oversub-stencil-16g`, `oversub-llm-32g`, `contended-spmv-8g`, `contended-llm-4g`, `overlap-spmv-16g`, `neg-irregular-16g`, `neg-random-16g`.
- **7 variants** (`56` runs total): `raw-demand`, `raw-prefetch`, `comp-demand`, `comp-prefetch`, `compfetch-sw`, `compfetch-sw-dedicated`, `compfetch-sw-crc`.
- **4 deterministic profiles**: `ProfileCSRSparse`, `ProfileStencil2D`, `ProfileLLMKVCache`, `ProfileCryptoRandom`.

See [COMPFETCH_SW_PAPER_REPORT.md](../../COMPFETCH_SW_PAPER_REPORT.md) and [results/compfetch-sw/summary.csv](../../results/compfetch-sw/summary.csv) for exact measured tables.
