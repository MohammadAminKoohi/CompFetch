# CompFetch Multi-GPU Simulator — Agent Handoff & Complete Technical Reference

**Last Updated**: 2026-12-22 (Unified CompFetch Phase 3 Merged & Verified)  
**Target Venue**: MICRO 2027  
**Repository**: `git@github.com:MohammadAminKoohi/CompFetch.git` (branch `main`, merged verified `7ad1e5f8` + `df1c5df9` incl. `82b1ae4f`)  
**Workspace**: `/Users/amin/Desktop/MultiGpu-Simulator`

---

## 1. Mission & Verified Architecture Summary

**Unified CompFetch** co-designs four synergistic mechanisms to break both the PCIe interconnect bandwidth wall (`4–32 GB/s`) and the GPU HBM VRAM capacity wall (`200%–253%` oversubscription) with minimal hardware overhead:
1. **0-SRAM Stateless Inline SDMA Filter** (`hardware/sdma_filter/rtl/`): `II=1`, `32 B/cyc` = `32 GB/s @ 1 GHz`, 3-cycle enc / 2-cycle dec (`Zero-Mask + BDI + BF16/FP16/FP32` exponent-byte-plane), `4,096 B` full-page coalescing, `Flit-Aware Bypass Gate` (`364/364` `iverilog` checks, `348/348` round-trip beats, `<0.0018%` 7 nm die scaling estimate incl. 2× SoC margin — **Yosys 0.72+post synthesized**, `70.9 kGE` bidir, `0` mem cells, **not** post-PnR silicon).
2. **Coupled 89-FF Congestion Gate + Closed-Loop 2-Bit PTE Feedback into `LIBRA`** (`mgpusim/research/libra/ppc/coordinator.go`): Driven by **remote candidate page evaluations** (`CongestionWindowS=1e-3` [1 ms], `CongestionMinPages=8`), eliminating both light-burst regressions (`W4a_filterbank_16k`: `231.3 -> 95.2 us = 2.429x` vs `T2`) and bootstrap deadlocks on bandwidth-starved 4–8 GB/s Cross-RC links (`XRC4_BF16_KV`: `12 -> 100` / `15 -> 103` migs).
3. **Local HBM Compressed Victim Pool + Elastic Reclamation** (`ppc/compressed_pool.go`, `pmc/local_unpack.go`): `512 B` extents charged strictly inside `-dest-free-pages` Equal-Total-VRAM quota (`16 B` header/page + `16 B`/page metadata + `2` real driver-allocated HBM staging frames = `8,192 B`), synchronous `localMemPort` HBM+SDMA unpack timing (`242.7–275.5 ns/op`, `0` PCIe bytes), and zero-overhead Elastic Reclamation fallback (`0 B` meta, `0` staging, `0` unpacks on incompressible `01` pages).
4. **`CompFetch-SW` Zero-Codec-ASIC Software Deployment Point** (`mgpusim/compression/kernels/persistent.cl`, `mgpusim/benchmarks/phase2/gpu/scenarios.cl`): 100% instruction-executed `gfx803` GCN3 kernels (`0 B` spills, `62` VGPRs in `scenarios.hsaco`, wave-parallel `ballot`/`first`/`s_lshr_b64` lookups + 16-wide scan MLP) over a minimal `33,120 B` indirect-length SDMA ring (`physical.Controller`).

---

## 2. Non-Negotiable Constraints

- **Never mix Track A (`235/235` inline hardware-timed) and Track B (`77/77` pure `gfx803` software-executed) numbers.**
- **Zero mocked delays in Track B**: no `Codec.Estimate`, host callbacks, or synthetic delays.
- **Strict Equal-Total-VRAM parity** on both tracks (`0/235` Track A violations, `0/77` Track B violations).
- **Label area estimates accurately**: `<0.0018%` 7 nm stateless filter area is **Yosys 0.72-synthesized generic GE (`70,885 GE` bidir, `0` mem cells)** scaled via *literature-grounded 7 nm densities (not post-PnR silicon)*.
- **Realistic PCIe links only**: `4–32 GB/s` (never `< 4 GB/s` crutches).
- **Protected file**: **NEVER delete `TEST_INFRA.md`**. **NEVER commit `PAPERS/`** or raw `.jsonl` dumps.

---

## 3. Verified Benchmark Results (December 22, 2026 — Merged & Audited)

### 3.1 Track A — Unified `CompFetch-SDMA` (`results/micro27-tracka/REPORT.md`, **235/235** Verified)
- **`O1_oversub` (5 workloads, 200%–239% VRAM oversubscription, Equal-Total-VRAM)**:
  - **8 GB/s**: **`1.919x`** vs `T1` / **`1.298x`** vs `GRIT` / **`1.317x`** vs `T2` (`31.5%` avg wire saved vs `T2`)
  - **16 GB/s (Gen3 x16)**: **`1.640x`** vs `T1` / **`1.221x`** vs `GRIT` / **`1.245x`** vs `T2` (`26.8%` wire saved vs `T2`, `33.8%` vs `GRIT`; **5/5** wins vs both `GRIT` & `T2`)
  - **32 GB/s (Gen4 x16)**: **`1.254x`** vs `T1` / **`1.041x`** vs `GRIT` / **`1.039x`** vs `T2` (`40.4%` wire saved; honest crossover: `Oversub_Stencil2D @ 32G` = `0.907x GRIT / 0.948x T2`)
- **Combined `O1+X1` (7 workloads)**: **8G** `1.853x / 1.194x / 1.312x`, **16G** `1.494x / 1.158x / 1.176x`, **32G** `1.097x / 1.036x / 1.024x`.
- **`X1_xrc4` (4-GPU Cross-RC, 128p, 12 passes)**: `XRC4_BlockSparse` wins all 4 links (**4G** `1.071x/1.053x`, **16G** `1.027x/1.021x`, `75.1%–82.9%` wire saved vs `GRIT`); `XRC4_BF16_KV` @ **16G** `1.006x/1.018x`, **4G/8G** `2.055x/1.624x` vs `T2` (`100–103` unlocked migs, `0.902x/0.925x` vs `GRIT`).
- **`A1_progressive`**: Isolates `T3_WireOnly` (`0.982x–1.041x` vs `T2`) -> `T3_PTE` (`1.002x–1.049x` on `O1`, `1.643x–2.055x` on `XRC4_BF16_KV` 4G/8G) -> `T3_Unified (+HBM Pool)` (`1.065x–1.384x` vs `T2` on `O1`).
- **`M1_classic_w1_w7` (16 GB/s)**: `W4a_filterbank_16k` **`95.2 us` (`2.429x` vs `T2`, `1.191x` vs `GRIT`, `0%` regression)**; `W7` **`85.0 us` (`37.7x` faster than `GRIT`'s `3,202.6 us`)**.
- **`M4_neg_controls`**: `N1`/`N3` `+0.0000%`, `N2_W1` `+0.0002%/+0.0022%`, `N2_LLMKV` `+0.0000%/-0.0029%` (all `<=0.1%`); `N2_Oversub_Adversarial`: **8G `-0.0176%`**, **16G `-1.4206%`**, **32G `+0.1917%`** (all `<=+1.0%`, `0c/64u`, `0 B` meta, `0` staging, `0` unpacks).

### 3.2 Track B — `CompFetch-SW` (`COMPFETCH_SW_PAPER_REPORT.md`, **77/77** Verified)
- **Unified SHA-256**: `ConsumerSHA256=7ed2d90ffed8e006...`, `CodecSHA256=a7d5ff48194da821...`, `0` VRAM violations, `PoolHits == LocalDecodes` on all 11 cases.
- **All 9 positive regimes**: geomean **`1.3153x`** vs `Raw-Demand` / **`1.1714x`** vs `Raw-Prefetch`, **`94.25%–98.35%`** wire saved (avg **`96.48%`**); **9/9 beat BOTH `Raw-D` and `Raw-P`** (incl. `oversub-llm-32g` `1.009x / 1.006x`).
- **Original 6 / New 3 geomeans**: **`1.1736x / 1.1112x`** (orig 6) and **`1.6520x / 1.3015x`** (new 3: `contended-spmv-4g` `2.207x/1.583x`, `contended-stencil-8g` `1.535x/1.163x`, `oversub-spmv-heavy-16g` `1.331x/1.198x`).
- **FPShuffle ablation**: `contended-llm-4g` **`1.667x`** vs `Zero-Mask` (`-94.32%` wire) / **`1.786x`** vs `BDI` (`-94.39%`); `oversub-llm-32g` **`1.117x / 1.167x`** (`-94.96%`).
- **Negative controls**: `neg-random-16g` `0.946x / 0.913x` (`-0.48%` wire, Elastic Reclamation intact); `neg-irregular-16g` `0.676x / 0.695x` (`PrefetchIssued=0`, `88.75%` wire saved).

---

## 4. Build & Verification Commands

```sh
# Fast unit tests & targeted vet
go -C akita test ./...
go -C mgpusim test -count=1 ./timing/compression/physical ./timing/pagemigrationcontroller ./research/libra/... ./timing/cu ./emu ./insts ./cmd/scenario-experiment ./samples/runner
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds|TestCompFetchSWElasticReclamation|TestScenarioRawDemandFrameReuse' -count=1
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/pagemigrationcontroller ./research/libra/... ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2

# Rebuild gfx803 OpenCL kernels (ROCm 3.8 Docker; scenarios.cl currently pinned at -opt-bisect-limit=1321)
bash mgpusim/compression/kernels/build_persistent.sh
bash mgpusim/benchmarks/phase2/gpu/build.sh

# Isolated evaluation sweeps
python3 scripts/run_compfetch_sw_eval.py --workers 4 --timeout 1200
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
python3 scripts/run_micro27_tracka.py

# Paper figures + PDF (tectonic)
bash paper/build.sh
```

## 5. Key Gotchas
1. **ROCm 3.8 `SI Fold Operands` pass limit (`build.sh`)**: Currently pinned to `-mllvm -opt-bisect-limit=1321` (before pass `1322` `SI Fold Operands` on `paged_consumer`). Re-bisect after any `scenarios.cl` edit.
2. **Pre-existing `go vet ./...` failure**: `mgpusim/samples/libra-performance/dma_lifecycle_test.go:37` (`prepareSharedFour` arg count). Use targeted package lists above.
3. **Sequential `DrainCommandQueue` hang**: Run sweeps via isolated CLI processes (`compfetch-sw-eval`, `libra-perf-micro27`).
4. **Track A `local_unpack.go` disclosure**: Sends timing-only `64 B` DRAM packets to `localMemPort` while leaving real data in backing slots for unmodified CU/L1/L2/MMU/TLB semantics.
5. **Track B `victim_wave` assumption**: Assumes `stream_window <= 4` and `slots <= 64` (holds for all 11 cases; guard if scaling higher later).
