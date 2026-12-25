# Stateless Inline SDMA Filter & Track B Ring SRAM: Hardware Engineering Report

**Status Date**: December 22, 2026  
**RTL Directory**: [`hardware/sdma_filter/rtl/`](rtl/)  
**Testbench**: [`hardware/sdma_filter/tb/tb_sdma_filter.v`](tb/tb_sdma_filter.v)  
**Machine-Readable Outputs**: [`results/sim.log`](results/sim.log), [`results/area_power_analysis.json`](results/area_power_analysis.json)

> **Evidence & Integrity Classification (STRICT — Do Not Conflate Tiers)**
>
> | Quantity | Verification Tier | Tool / Source |
> | :--- | :--- | :--- |
> | Functional correctness, bit-exact round-trip, `II=1` (`32 B/cycle`), congestion & flit gates | **VERIFIED** | `iverilog 13.0` + `vvp` (`364/364` passed, `348/348` round-trip beats) |
> | `0` SRAM arrays in Track A filter RTL; `33,120 B` Track B SDMA ring breakdown | **VERIFIED** | Static RTL audit + `mgpusim/timing/compression/physical/controller.go` |
> | NAND2-equivalent gate counts (`GE`), FF counts, `0` memory cells, generic logic levels | **VERIFIED (Yosys-synthesized)** | `Yosys 0.72+post` (`abc -g NAND,NOR,AND,OR,XOR,XNOR,MUX`, [`results/yosys_synth.log`](results/yosys_synth.log)) |
> | 7 nm silicon area (`mm²`), % GPU die, power (`mW @ 1 GHz`) | **LITERATURE SCALING (NOT post-PnR silicon)** | Published TSMC N7 / ASAP7 cell & small-macro 6T SRAM density ranges applied to Yosys-synthesized GE |

---

## 1. Local EDA Tooling Audit

| Tool | Status | Version / Path |
| :--- | :--- | :--- |
| `iverilog` | **Installed** | `Icarus Verilog 13.0 (devel)` (`/usr/local/bin/iverilog`) |
| `vvp` | **Installed** | `/usr/local/bin/vvp` |
| `yosys` | **Installed** | `Yosys 0.72+post` (`/opt/homebrew/bin/yosys`) — [`results/yosys_synth.log`](results/yosys_synth.log) |
| `verilator`, `abc`, `ghdl`, `slang`, `sv2v` | Not installed | Pure Verilog-2001 RTL compiles cleanly across all standard tools |

Reproduce everything:
```sh
bash hardware/sdma_filter/synth/run_sim.sh
python3 hardware/sdma_filter/synth/analyze_area_power.py
bash hardware/sdma_filter/synth/run_yosys.sh   # runs automatically when yosys is present
```

---

## 2. Track A: Stateless Inline SDMA Filter Architecture (`0` SRAM)

### 2.1 Pipeline & Throughput Specification

- **Datapath Width**: `256 bits/cycle` (`32 B/cycle`)
- **Initiation Interval**: **`II = 1`** → **`32 GB/s` sustained @ `1 GHz`** (matches PCIe Gen4 x16 full-duplex line rate)
- **Fixed Pipeline Latency**:
  - **Encoder (`sdma_filter_top`)**: **`3 cycles` (`3 ns` @ 1 GHz)** — leaves **`12 ns` headroom** inside Track A's conservative `15 ns` inline PMC latency model (`pmc.go`) for framing, CRC32 generation, and elastic skid buffering.
  - **Decoder (`sdma_decoder_top`)**: **`2 cycles` (`2 ns` @ 1 GHz)**.
- **0 SRAM Guarantee**: Static regex audit ([`results/area_power_analysis.json`](results/area_power_analysis.json)) confirms zero memory arrays. The only `reg` array in sequential logic is `buckets[0:7]` (`8 × 8-bit = 64 FFs`) inside `sdma_congestion_gate`.

### 2.2 RTL Module Breakdown

| Module | File | Function |
| :--- | :--- | :--- |
| `sdma_congestion_gate` | [`rtl/sdma_congestion_gate.v`](rtl/sdma_congestion_gate.v) | 0-SRAM sliding-window page-rate gate (`100 µs` @ 1 GHz = 8 buckets × `12,500` cycles, programmable `min_pages = 4..8`). Uses `89 FFs` instead of a timestamp FIFO. |
| `sdma_fp_shuffle` | [`rtl/sdma_fp_shuffle.v`](rtl/sdma_fp_shuffle.v) | Pure wire permutation (**0 logic gates**): FP32 4-lane byte transpose (`fpShuffle4`, involution: encode == decode) & BF16/FP16 byte-plane split. |
| `sdma_exp_plane_enc` / `_dec` | [`rtl/sdma_fp_shuffle.v`](rtl/sdma_fp_shuffle.v) | Stateless exponent-byte-plane encoder/decoder separating sign+exponent MSBs from noisy mantissa LSBs for FP32 (`byte[3]` & optional `byte[2]`) and BF16/FP16 (`byte[1]`). Compresses clustered-exponent floats even with random mantissas! |
| `sdma_zero_mask` / `_unmask` | [`rtl/sdma_zero_mask.v`](rtl/sdma_zero_mask.v) | 8 × 32-bit word zero detector + prefix-sum compactor (`1 B` all-zero tag or `1 B` mask + nonzero words). |
| `sdma_bdi_enc` / `_dec` | [`rtl/sdma_bdi_enc.v`](rtl/sdma_bdi_enc.v) | Parallel `base = word[0]` delta subtractors + sign-extension range checks (`BDI-Zero`: `5 B`, `BDI-8`: `13 B`, `BDI-16`: `21 B`, `Raw`: `32 B`). |
| `sdma_flit_gate` | [`rtl/sdma_flit_gate.v`](rtl/sdma_flit_gate.v) | Exact PCIe 64 B flit formula (`raw = (B+16+63)>>6`, `comp = (B+20+63)>>6`) matching `pmc.go`; outputs `flit_bypass`, `emit_compressed`, and canonical **2-bit PTE hint**. |
| `sdma_filter_top` | [`rtl/sdma_filter_top.v`](rtl/sdma_filter_top.v) | 3-stage pipelined encoder running `Zero-Mask`, `BDI`, `FP32-Shuf+BDI`, `FP32-Exp`, and `BF16/FP16-Exp` in parallel; picks strictly smallest encoding (`< 32 B`) + running 14-bit byte accumulators for 64 B / 4,096 B block-level flit gating. |
| `sdma_decoder_top` | [`rtl/sdma_decoder_top.v`](rtl/sdma_decoder_top.v) | 2-stage pipelined inverse decoder reversing all 6 modes for bit-exact verification and honest bidirectional cost accounting. |

### 2.3 Canonical 2-Bit PTE Compressibility Hint Encoding (Locked)

Matches [`docs/agent/TRACK_A_LIBRA_PMC_MAP.md`](../../docs/agent/TRACK_A_LIBRA_PMC_MAP.md) and `sdma_flit_gate.v` (resolving the mismatch flagged in paper review where a figure draft showed a conflicting mapping):

| Bits | Meaning | Condition in `sdma_flit_gate.v` | LIBRA Policy Action |
| :---: | :--- | :--- | :--- |
| `2'b00` | Untested / Congestion-Bypassed | `!cong_gate_open` | Default uncompressed cost model |
| `2'b01` | Incompressible / Bypass | `flit_bypass` or `comp > 0.75 * raw` | Bypass compressor; favor RDMA unless reuse is extreme |
| `2'b10` | Moderate Compressibility | `0.40 * raw < comp <= 0.75 * raw` (`CR >= 1.33×`) | Engage compression; moderately lower migration threshold |
| `2'b11` | High Compressibility | `comp <= 0.40 * raw` (`CR >= 2.5×`) | Engage compression; aggressively lower migration threshold |

### 2.4 Whole-Page `4,096 B` Flit-Gate Rollback Architecture Note

Because `sdma_filter_top` operates in pure streaming `0-SRAM` mode, the page-level `blk_flit_bypass` signal is finalized on `out_eop` (beat 127 of a 4,096 B page). An SoC wrapper has two realistic options:
1. **Zero-SRAM Option**: Re-stream the raw page from the existing SDMA source queue / L2 cache on rare late bypass events (e.g., pages that appear compressible initially but expand at the tail).
2. **Optional `4,096 B` Staging SRAM**: Buffer the 128 compressed beats locally before emitting TLP headers; quantified separately below (`0.00128–0.00184 mm²`, `0.0002%–0.0003%` of a 7 nm GPU die).

---

## 3. Verified Functional Simulation Results (`iverilog 13.0` + `vvp`)

Full output: [`results/sim.log`](results/sim.log) — **`passed=364 failed=0 (round-trip beats checked=348)` — `OVERALL: PASS`**.

| Test ID | Scenario | Measured RTL Result | Verdict |
| :--- | :--- | :--- | :---: |
| `T1` | All-zero 64 B cacheline (2 beats) | `CODEC_ZERO`, `2 B` total (`64 B -> 2 B`, `2 -> 1` flit), `pte_hint=2'b11` | **PASS** |
| `T1b` | Single 32 B beat (1 flit → 1 flit) | Correctly flags `flit_bypass=1`, `emit_comp=0` (0 flits saved!) | **PASS** |
| `T2` | Sparse CSR-like beat (2/8 nonzero words) | `CODEC_ZERO`, `9 B` (`-71.9%` beat bytes) | **PASS** |
| `T3` | Integer Stencil (`base + int8` deltas) | `CODEC_BDI` (`BDI-8`), `13 B` (`-59.4%`) | **PASS** |
| `T4` | Integer Stencil (`base + int16` deltas) | `CODEC_BDI` (`BDI-16`), `21 B` (`-34.4%`) | **PASS** |
| `T5` | FP32 clustered exp (`0x3F`) + random mantissa | `CODEC_FP32_EXP`, `27 B` (`-15.6%`, beats raw BDI & Zero-Mask!) | **PASS** |
| `T6` | FP32 clustered exp+hi-mant (`0x3F80`) + random lo | `CODEC_FP32_EXP`, `21 B` (`-34.4%`) | **PASS** |
| `T7` | BF16 clustered exp (`0x3F`) + random mantissa | `CODEC_FP16_EXP`, `20 B` (`-37.5%`) | **PASS** |
| `T8` | Incompressible crypto-random beat | `CODEC_RAW`, `32 B` (`0%` expansion), `flit_bypass=1`, `pte_hint=2'b01` | **PASS** |
| `T9a/b/c` | Flit-boundary cliff (`64 B`: `45 B` vs `44 B` vs `51 B`) | `45 B -> 2` flits (**bypass**); `44 B -> 1` flit (**accept**, `hint=10`); `80→71 B` (`51 B` payload) (**bypass**) | **PASS** |
| `T10` | Full `4,096 B` page @ **`II=1` (`128` beats, `32 B/cyc`)** | `raw=4,096 B` (`65` flits) → `comp=1,120 B` (`18` flits, **`-72.7%` bytes / `-72.3%` flits**), `hint=2'b11` | **PASS** |
| `T11a/b/c` | Dynamic Congestion Gate (`min_pages=4`) | Pages 1–3 bypassed (`hint=00`); page 4 engages (`CODEC_ZERO`, `hint=11`); idle decay re-closes gate (`hint=00`) | **PASS** |
| `T12` | 200-beat randomized multi-pattern fuzzing | `200/200` beats bit-exact encoder → decoder round-trip (`348/348` total) | **PASS** |

---

## 4. Yosys-Synthesized Gate Counts (`Yosys 0.72+post` + `abc`)

Full log: [`results/yosys_synth.log`](results/yosys_synth.log) (reproduce via `bash hardware/sdma_filter/synth/run_yosys.sh`).  
Cell weights (textbook CMOS NAND2-equivalents): `NOT = 0.5 GE`, `NAND/NOR = 1.0 GE`, `AND/OR = 1.5 GE`, `XOR/XNOR = 2.5 GE`, `MUX = 2.5 GE`, `DFF = 5.5 GE`, `DFFE = 6.5 GE`. **Zero SRAM / memory cells** (`mem = 0`) were inferred for either top-level module; `buckets[0:7]` synthesized strictly to flip-flops (`89` `$_DFFE_PN0P_`).

### 4.1 Encoder (`sdma_filter_top` — `27,533` cells, `1,081` FFs, `0` mem)

| Submodule | Cells | Comb. `GE` | Flip-Flops | FF `GE` | Total `GE` |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `sdma_congestion_gate` | 651 | 894.0 | 89 | 553.5 | 1,447.5 |
| `sdma_fp_shuffle` | 1,828 | 2,165.5 | 0 | 0.0 | 2,165.5 |
| `sdma_zero_mask` | 2,772 | 3,409.0 | 0 | 0.0 | 3,409.0 |
| `sdma_bdi_enc` (×1; ×2 inst.) | 1,939 | 2,835.5 | 0 | 0.0 | 2,835.5 |
| `sdma_exp_plane_enc` | 14,221 | 19,091.5 | 0 | 0.0 | 19,091.5 |
| `sdma_flit_gate` | 417 | 569.5 | 0 | 0.0 | 569.5 |
| `sdma_filter_top` (glue + 3-stage regs) | 3,766 | 4,651.0 | 992 | 5,481.0 | 10,132.0 |
| **Total Encoder (`design hierarchy`)** | **27,533** | **36,451.5** | **1,081** | **6,034.5** | **42,486.0** |

*Yosys cell breakdown*: `10,657` `$_NAND_`, `646` `$_NOR_`, `484` `$_NOT_`, `9,437` `$_AND_`, `2,319` `$_OR_`, `383` `$_XOR_`, `937` `$_XNOR_`, `1,589` `$_MUX_`, `990` `$_DFF_PN0_`, `2` `$_DFF_PN1_`, `89` `$_DFFE_PN0P_`.

### 4.2 Decoder (`sdma_decoder_top` — `16,937` cells, `514` FFs, `0` mem)

| Submodule | Cells | Comb. `GE` | Flip-Flops | FF `GE` | Total `GE` |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `sdma_zero_unmask` | 1,854 | 3,155.0 | 0 | 0.0 | 3,155.0 |
| `sdma_bdi_dec` | 1,720 | 2,607.5 | 0 | 0.0 | 2,607.5 |
| `sdma_fp_shuffle` | 1,828 | 2,165.5 | 0 | 0.0 | 2,165.5 |
| `sdma_exp_plane_dec` | 8,694 | 14,926.0 | 0 | 0.0 | 14,926.0 |
| `sdma_decoder_top` (2-stage regs + mux) | 2,841 | 2,718.0 | 514 | 2,827.0 | 5,545.0 |
| **Total Decoder (`design hierarchy`)** | **16,937** | **25,572.0** | **514** | **2,827.0** | **28,399.0** |

*Yosys cell breakdown*: `6,524` `$_NAND_`, `265` `$_NOR_`, `261` `$_NOT_`, `3,358` `$_AND_`, `1,422` `$_OR_`, `333` `$_XOR_`, `191` `$_XNOR_`, `4,069` `$_MUX_`, `514` `$_DFF_PN0_`.

*Logic-depth note*: Generic unmapped Yosys `ltp -noff` (no PDK timing library, no delay-aware retiming/CLA mapping) reports `95` 2-input gate levels for `sdma_filter_top` and `62` levels for `sdma_decoder_top`. Both fit well inside Track A's `15 ns` inline PMC latency budget when mapped to a standard 7 nm cell library or split across 3–6 pipeline stages at 1 GHz.
*Comparison vs. earlier analytical estimate*: Yosys synthesis came in higher than our hand estimate (`42,486` vs. `25,298 GE` encoder; `28,399` vs. `11,723 GE` decoder) primarily because dynamic 32-byte compaction/scatter muxing inside `sdma_exp_plane_enc` (`19,092 GE`) and `sdma_exp_plane_dec` (`14,926 GE`) expands more heavily in unoptimized generic `abc` mapping — yet total bidirectional area remains **`< 0.0019%`** of a 7 nm GPU die even with the `+136 FF` Stage 2 control registers and a **2× SoC margin**!

### 4.3 Stage 2 Control Register Breakdown (`+136 FFs`, `0` SRAM — Analytical Allowance)

> **Integrity Tier**: The base datapath (`42,486 GE` encoder, `28,399 GE` decoder, `1,595` FFs, `0` mem) is **Yosys-synthesized**. The `+136` control FFs below (`884 GE` at `6.5 GE/DFFE`, matching the cell weight table above) and the `3,176 GE` 256-bit CRC32 XOR tree are **analytical allowances** (not yet re-synthesized in Yosys).

| Control Extension | Flip-Flops | Est. `GE` (`6.5 GE/FF`) | SRAM | Purpose |
| :--- | :---: | :---: | :---: | :--- |
| 4-entry 2-prio local unpack queue | **`+64 FFs`** | `416.0 GE` | `0` | `Demand > Speculative` async local unpack/compact arbitration (`<=2` spec. in flight), reusing `28.4 kGE` `sdma_decoder_top` |
| 16-bit `64 KiB`-fragment batch mask | **`+24 FFs`** | `156.0 GE` | `0` | Native AMD GCN3 `64 KiB` PTE fragment `PageMask` + burst control per migration context (`W_max = 16 KiB`) |
| Per-link BW telemetry registers | **`+48 FFs`** | `312.0 GE` | `0` | 16-bit flit counter + 16-bit stall counter + 16-bit Q8.8 EWMA `BW_eff` register (causal link-BW gate) |
| **Total Stage 2 Control Registers** | **`+136 FFs`** | **`884.0 GE`** | **`0`** | Added to `70,885 GE` bidir + `3,176 GE` CRC32 = **`74,945 GE` (`~74.9 kGE`, `1,731` FFs, `0` SRAM)** |

---

## 5. Track B SDMA Descriptor Ring SRAM Breakdown (VERIFIED from `controller.go`)

Exact constants parsed directly from [`mgpusim/timing/compression/physical/controller.go`](../../mgpusim/timing/compression/physical/controller.go) (`Config.SRAMBytes()`):

| Storage Array | Formula | Exact Bytes | Share |
| :--- | :--- | ---: | ---: |
| `JobRegisters` | `MaxJobs (64) × 192 B` | `12,288 B` | 37.1% |
| `TransactionSlots` | `MaxMemoryOps (64) × 192 B` | `12,288 B` | 37.1% |
| `MemoryReturnSlots` | `MaxMemoryOps (64) × 72 B` | `4,608 B` | 13.9% |
| `LinkReceiveSlots` | `LinkReceiveEntries (16) × 160 B` | `2,560 B` | 7.7% |
| `ControlRegisters_Base` | `16×64 + 16×8 + 8×4 + 128` | `1,312 B` | 4.0% |
| **Base Total (`Streaming=false`)** | — | **`33,056 B`** | **99.8%** |
| `Streaming_CSRs` | `streamState` demand/slot/congestion regs | `64 B` | 0.2% |
| **Streaming Total (`Streaming=true`)** | — | **`33,120 B`** | **100.0%** |

*Audit note*: `workerTail[32]uint32` (`128 B`) matches the trailing `128 B` term in `ControlRegisterBytes`, and `pageHeaders[16]` (`1,024 B`) matches `16×64`. In Track B, **all** software queues (`OCQ`/`IDQ`), payloads, `POOL_META`, and `CompressedPool` reside in GPU VRAM and are explicitly charged under `EqualBudgetRawFrames`.

---

## 6. Literature-Grounded 7 nm Area & Power Scaling (NOT Post-PnR)

**Assumptions (transparent, calculator-verifiable)**:
- **Logic (TSMC N7 / ASAP7 range)**: `0.024–0.036 µm²/GE` raw cell → **`0.040–0.060 µm²/GE`** including `60%–65%` PnR utilization & routing.
- **Logic Power @ 1 GHz, 0.75 V**: `P_dyn = α · C_eff · V² · f` with `α = 0.15–0.25`, `C_eff = 0.5–1.2 fF/GE` (`0.042–0.169 mW/kGE`) + leakage (`0.001–0.005 mW/kGE`).
- **6T SRAM (small 4–32 KB macro, conservative!)**: raw TSMC N7 bitcell `0.027 µm²/bit` (Wu et al., IEDM 2016) with `50%–70%` small-macro efficiency (decoders, sense amps, wordline drivers, ECC) → **`0.039–0.056 µm²/bit` (`18–26 Mbit/mm²`)**.
- **GPU Die Reference Range (7 nm)**: `520 mm²` (AMD Navi 21) to `750 mm²` (AMD MI100); `826 mm²` (NVIDIA A100) also stored in JSON.

| Hardware Block | Size / `GE` | Area Range (`mm²`) | Est. Power @ 1 GHz | % of `520 mm²` (Navi 21) | % of `750 mm²` (MI100) |
| :--- | :---: | :---: | :---: | :---: | :---: |
| Track A Encoder only (`0` SRAM, Yosys) | `42,486 GE` | `0.00170–0.00255` | `1.83–7.39 mW` | `0.00033%–0.00049%` | `0.00023%–0.00034%` |
| Track A Decoder only (`0` SRAM, Yosys) | `28,399 GE` | `0.00114–0.00170` | `1.22–4.94 mW` | `0.00022%–0.00033%` | `0.00015%–0.00023%` |
| Track A Bidir (`Enc + Dec`, `0` SRAM, Yosys) | `70,885 GE` | `0.00284–0.00425` | `3.05–12.33 mW` | `0.00055%–0.00082%` | `0.00038%–0.00057%` |
| Track A Bidir + 256-bit CRC32$^\ast$ (`0` SRAM) | `74,061 GE` | `0.00296–0.00444` | `3.18–12.89 mW` | `0.00057%–0.00085%` | `0.00039%–0.00059%` |
| **Track A Bidir + CRC32$^\ast$ + `+136 FFs`$^\dagger$ (`0` SRAM)** | **`74,945 GE`** | **`0.00300–0.00450`** | **`3.22–13.04 mW`** | **`0.00058%–0.00087%`** | **`0.00040%–0.00060%`** |
| *Track A × 2× SoC Margin (DFT/skid/hdr)* | *`~149.9 kGE`* | *`0.00600–0.00900`* | *`6.45–26.08 mW`* | *`0.00115%–0.00173%`* | *`0.00080%–0.00120%`* |
| Optional `4 KiB` whole-page staging SRAM | `4,096 B` | `0.00128–0.00184` | `0.01–0.03 mW` leak | `0.00025%–0.00035%` | `0.00017%–0.00025%` |
| **Track B SDMA Ring SRAM (`Streaming=true`)** | **`33,120 B`** | **`0.01033–0.01484`** | **`0.08–0.25 mW` leak** | **`0.00199%–0.00285%`** | **`0.00138%–0.00198%`** |
| **Combined Track B Ring + Track A (`74.9 kGE`) + 4 KB** | `37.2 KB + 74.9 kGE` | **`0.01461–0.02118`** | **`~3.3–13.3 mW`** | **`0.00281%–0.00407%`** | **`0.00195%–0.00283%`** |

*$^\ast$Includes a `3,176 GE` analytical allowance for a 256-bit parallel IEEE 802.3 CRC32 XOR tree.*  
*$^\dagger$Includes an `884 GE` (`+136 FFs` × `6.5 GE/DFFE`) analytical allowance for Stage 2 control registers (`+64 FFs` 4-entry 2-prio local unpack queue, `+24 FFs` 16-bit fragment batch mask, `+48 FFs` per-link BW telemetry registers).*

### Key Takeaway for MICRO 2027
1. Even **with** real **Yosys 0.72** gate-level synthesis, the **`+136 FFs`** Stage 2 control registers (`74.9 kGE`, `0` SRAM), and a conservative **2× SoC-integration margin** (DFT scan, header packing, elastic skid buffers, CDC), the Track A inline stateless SDMA filter remains **`<0.0019%` of a 520–750 mm² 7 nm GPU die** (substantiating the `<0.005%` bound with >2.6× margin!).
2. Track B's **`33,120 B` SDMA descriptor ring** adds only **`0.010–0.015 mm²`** (`0.0014%–0.0029%` of die area); combined maximum including optional `4 KiB` rollback SRAM stays **`<0.0041%`**.
3. In contrast, competing proposals add substantially larger hardware: e.g., custom NoC VC priority routers (`+2.36%` router area) + Gzip ASICs, or memory-controller buddy pools + dedicated BPC engines.
4. **Honest caveat to state in paper**: Gate counts (`42,486 GE` enc, `28,399 GE` dec, `0` memory cells) are **real Yosys 0.72+post synthesized** generic gate-level netlists (`synth/synth.ys`); the 7 nm area/power ranges are **literature-grounded scaling estimates**, not signed-off PDK post-PnR silicon reports.
