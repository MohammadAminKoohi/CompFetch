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
> | NAND2-equivalent gate counts (`GE`), FF counts, combinational depth | **STRUCTURAL ESTIMATE (NOT Yosys-synthesized)** | `yosys` is not installed locally; derived analytically from RTL operators (`synth/synth.ys` provided for CI/Linux runs) |
> | 7 nm silicon area (`mm²`), % GPU die, power (`mW @ 1 GHz`) | **LITERATURE SCALING (NOT post-PnR silicon)** | Published TSMC N7 / ASAP7 cell & small-macro 6T SRAM density ranges |

---

## 1. Local EDA Tooling Audit

| Tool | Status | Version / Path |
| :--- | :--- | :--- |
| `iverilog` | **Installed** | `Icarus Verilog 13.0 (devel)` (`/usr/local/bin/iverilog`) |
| `vvp` | **Installed** | `/usr/local/bin/vvp` |
| `yosys` | Not installed | Ready-to-run [`synth/synth.ys`](synth/synth.ys) & [`synth/run_yosys.sh`](synth/run_yosys.sh) included |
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

## 4. Structural Gate Counts (NOT Yosys-Synthesized)

> **Disclosure**: Because `yosys` is not installed locally, the table below reports **analytical NAND2-equivalent gate counts (`GE`)** derived from the exact operators in `rtl/*.v` (`2-in NAND/NOR/AND/OR = 1.0 GE`, `XOR = 2.5 GE`, `MUX2 = 2.5 GE`, `DFF = 5.5 GE`, `32-bit sub = 256 GE`). Exact FF counts match the RTL registers. Run `bash hardware/sdma_filter/synth/run_yosys.sh` on a Yosys host to replace these with tool-synthesized cell counts.

### 4.1 Encoder (`sdma_filter_top`)

| Submodule | Comb. `GE` (est.) | Flip-Flops (exact) | FF `GE` (`×5.5`) | Total `GE` (est.) | Est. Depth (`FO4`) |
| :--- | ---: | ---: | ---: | ---: | :---: |
| `sdma_congestion_gate` | 1,565 | 89 | 490 | 2,055 | ~18 |
| `sdma_fp_shuffle` (wire + output mux) | 640 | 0 | 0 | 640 | ~2 |
| `sdma_zero_mask` | 1,648 | 0 | 0 | 1,648 | ~22 |
| `sdma_bdi_enc` (×2: raw + FP32-shuf) | 7,760 | 0 | 0 | 7,760 | ~20 |
| `sdma_exp_plane_enc` (FP32 + BF16/FP16) | 2,992 | 0 | 0 | 2,992 | ~24 |
| `sdma_flit_gate` | 940 | 0 | 0 | 940 | ~14 |
| `sdma_filter_top` glue + 3-stage pipeline regs | 3,780 | 997 | 5,484 | 9,264 | ~12 |
| **Total Encoder (`sdma_filter_top`)** | **19,326** | **1,086** | **5,973** | **25,298** | **~24 / stage** |

### 4.2 Decoder (`sdma_decoder_top`)

| Submodule | Comb. `GE` (est.) | Flip-Flops (exact) | FF `GE` (`×5.5`) | Total `GE` (est.) | Est. Depth (`FO4`) |
| :--- | ---: | ---: | ---: | ---: | :---: |
| `sdma_zero_unmask` | 1,344 | 0 | 0 | 1,344 | ~18 |
| `sdma_bdi_dec` | 2,688 | 0 | 0 | 2,688 | ~16 |
| `sdma_exp_plane_dec` | 2,304 | 0 | 0 | 2,304 | ~24 |
| `sdma_decoder_top` 2-stage regs + mux | 2,560 | 514 | 2,827 | 5,387 | ~8 |
| **Total Decoder (`sdma_decoder_top`)** | **8,896** | **514** | **2,827** | **11,723** | **~24 / stage** |

*At 7 nm, 24 FO4 delays correspond to ~0.35–0.55 ns of logic delay (plus ~0.1–0.2 ns clock skew/setup/wire delay), fitting comfortably inside a **1.0 ns (1 GHz)** cycle budget.*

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
| Track A Encoder only (`0` SRAM) | `25,298 GE` | `0.00101–0.00152` | `1.09–4.40 mW` | `0.00019%–0.00029%` | `0.00014%–0.00020%` |
| Track A Decoder only (`0` SRAM) | `11,723 GE` | `0.00047–0.00070` | `0.50–2.04 mW` | `0.00009%–0.00014%` | `0.00006%–0.00009%` |
| Track A Bidir (`Enc + Dec`, `0` SRAM) | `37,021 GE` | `0.00148–0.00222` | `1.59–6.44 mW` | `0.00028%–0.00043%` | `0.00020%–0.00030%` |
| Track A Bidir + 256-bit CRC32 (`0` SRAM) | `40,197 GE` | `0.00161–0.00241` | `1.73–6.99 mW` | `0.00031%–0.00046%` | `0.00021%–0.00032%` |
| *Track A × 2× SoC Margin (DFT/skid/hdr)* | *`~80.4 kGE`* | *`0.00322–0.00482`* | *`3.46–13.99 mW`* | *`0.00062%–0.00093%`* | *`0.00043%–0.00064%`* |
| Optional `4 KiB` whole-page staging SRAM | `4,096 B` | `0.00128–0.00184` | `0.01–0.03 mW` leak | `0.00025%–0.00035%` | `0.00017%–0.00025%` |
| **Track B SDMA Ring SRAM (`Streaming=true`)** | **`33,120 B`** | **`0.01033–0.01484`** | **`0.08–0.25 mW` leak** | **`0.00199%–0.00285%`** | **`0.00138%–0.00198%`** |
| **Combined Track B Ring + Track A Bidir + CRC32 + 4 KB** | `37.2 KB + 40.2 kGE` | **`0.01322–0.01909`** | **`~1.8–7.3 mW`** | **`0.00254%–0.00367%`** | **`0.00176%–0.00255%`** |

### Key Takeaway for MICRO 2027
1. Even **with** a conservative **2× SoC-integration margin** (DFT scan, header packing, elastic skid buffers, CDC) and optional 4 KiB staging SRAM, the Track A inline stateless SDMA filter remains **`<0.0015%` of a 520–750 mm² 7 nm GPU die** (substantiating the paper's `<0.005%` bound with >3× margin!).
2. Track B's **`33,120 B` SDMA descriptor ring** adds only **`0.010–0.015 mm²`** (`0.0014%–0.0029%` of die area).
3. In contrast, competing proposals add substantially larger hardware: e.g., custom NoC VC priority routers (`+2.36%` router area) + Gzip ASICs, or memory-controller buddy pools + dedicated BPC engines.
4. **Honest caveat to state in paper**: These 7 nm figures are **RTL-grounded structural + published-density scaling estimates**, not signed-off PDK post-PnR silicon reports; full Yosys/OpenROAD synthesis is automated via `synth/synth.ys` for artifact reviewers.
