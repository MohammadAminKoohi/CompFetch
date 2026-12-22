# MultiGpu-Simulator (`CompFetch + LIBRA`) — Agent Guide

Multi-GPU unified-memory, prefetching, and compression research simulator built on **MGPUSim v3.0.0** (`mgpusim/`) and local **Akita v3.0.0-alpha.31** (`akita/`, linked via `replace github.com/sarchlab/akita/v3 => ../akita` in [mgpusim/go.mod](mgpusim/go.mod)), targeting **MICRO 2027**.

## Two Strictly Separated Research Tracks

1. **Track B — `CompFetch-SW` (GPU-Executed Software Compression + Retention + Prefetch)**
   - 100% instruction-executed `gfx803` GCN3 kernels ([persistent.cl](mgpusim/compression/kernels/persistent.cl) 4-SIMD `wg=256` codecs and [scenarios.cl](mgpusim/benchmarks/phase2/gpu/scenarios.cl) `paged_consumer`).
   - Minimal hardware frontend: `33,120 B` SRAM indirect-length SDMA ring ([controller.go](mgpusim/timing/compression/physical/controller.go), [stream.go](mgpusim/timing/compression/physical/stream.go)) with **zero codec/CRC ASIC**.
   - **Zero mocked delays**: never use `Codec.Estimate`, host callbacks, synthetic latencies, or uncharged buffers.
   - **Strict Equal-Total-VRAM fairness**: every byte allocated by `CompFetch-SW` (helper `.hsaco`, queues, scratch, root page, `CompressedPool`) is matched by extra uncompressed frames for raw baselines (`EqualBudgetRawFrames`).
2. **Track A — `CompFetch-SDMA` + `LIBRA` (Inline Hardware-Timed SDMA/PMC Model)**
   - Modeled inside [pmc.go](mgpusim/timing/pagemigrationcontroller/pmc.go) (`15 ns / >= Link_BW`, `4,096 B` full-page coalescing, `FlitAwareGate`, `CongestionGate`, stateless exponent-byte-shuffle filter, 2-bit PTE feedback to LIBRA).
   - Strict 4-tier attribution ladder: `T0` (Stock Demand UVM) -> `T1` (Direct RDMA `DemandVisibility`) -> `T2` (Uncompressed LIBRA) -> `T3` (LIBRA + CompFetch PMC).

## Non-Negotiable Integrity Rules

- **Never mix Track A and Track B numbers** in tables, summaries, or paper claims.
- **Label area estimates accurately**: `<0.005%` 7 nm stateless filter area is a **literature estimate**, not synthesized RTL.
- **Realistic links only**: primary evaluations use `4–32 GB/s` PCIe Gen3/Gen4 links (never artificial `< 4 GB/s` crutches).
- **Preserve unmodified GPU semantics in Track B**: do not modify CU, L1, L2, MMU, TLB, or ISA behavior for `CompFetch-SW` claims.
- **No fabricated or unverified numbers**: cite only measured artifacts in `results/compfetch-sw/`, `results/validated-benchmarks/`, and `results/config-optimization/`.

## Repository & Git Invariants

- **Single root git index**: although `mgpusim/` and `akita/` contain nested `.git` directories, this root repository tracks their files directly. Run `git` commands from `/Users/amin/Desktop/MultiGpu-Simulator`.
- **NEVER delete [TEST_INFRA.md](TEST_INFRA.md)** (`mgpusim/tests/e2e/tier1_features_test.go` uses it to locate the repo root).
- **NEVER commit `PAPERS/`** (88 MB local PDF archive) or raw `results/**/*.jsonl` dumps.
- Subdirectory rules apply automatically: [mgpusim/AGENTS.md](mgpusim/AGENTS.md), [akita/AGENTS.md](akita/AGENTS.md), [paper/AGENTS.md](paper/AGENTS.md).

## Task-to-Doc Routing

| Need | Read |
| :--- | :--- |
| Entry point & task routing matrix | [docs/agent/README.md](docs/agent/README.md) |
| Full directory, package, script & result map | [docs/agent/CODEBASE_MAP.md](docs/agent/CODEBASE_MAP.md) |
| Track B 128 B ABI, 64 KiB root page, kernels & fairness | [docs/agent/TRACK_B_ABI_AND_KERNELS.md](docs/agent/TRACK_B_ABI_AND_KERNELS.md) |
| Track A `pmc.go` config, 4-tier ladder & physical laws | [docs/agent/TRACK_A_LIBRA_PMC_MAP.md](docs/agent/TRACK_A_LIBRA_PMC_MAP.md) |
| Verification tiers & pitfall troubleshooting | [docs/agent/WORKFLOWS_AND_PITFALLS.md](docs/agent/WORKFLOWS_AND_PITFALLS.md) |
| Current handoff status & benchmark tables | [AGENT_HANDOFF.md](AGENT_HANDOFF.md) |
| Literature synthesis (CABA, CODAG, LIBRA, MIRAGE, ...) | [docs/knowledge-base/README.md](docs/knowledge-base/README.md) |
| Deep MGPUSim/Akita internals guide | [docs/research-guide/README.md](docs/research-guide/README.md) |
| Published reports | [COMPFETCH_SW_PAPER_REPORT.md](COMPFETCH_SW_PAPER_REPORT.md), [VALIDATED_BENCHMARK_REPORT.md](VALIDATED_BENCHMARK_REPORT.md), [OPTIMAL_CONFIG_REPORT.md](OPTIMAL_CONFIG_REPORT.md) |

## Workspace Skills (`.agents/skills/`)

| Skill | Use When |
| :--- | :--- |
| [build-gfx803-kernels](.agents/skills/build-gfx803-kernels/SKILL.md) | Editing `.cl`/`.clh` kernels or rebuilding `persistent.hsaco` / `scenarios.hsaco` |
| [run-compfetch-eval](.agents/skills/run-compfetch-eval/SKILL.md) | Running Track B 56-run or Track A benchmark/config sweeps & analyzers |
| [debug-mgpusim-hang](.agents/skills/debug-mgpusim-hang/SKILL.md) | Diagnosing simulation hangs, deadlocks, timeouts, or golden mismatches |
| [update-micro-paper](.agents/skills/update-micro-paper/SKILL.md) | Editing `paper/`, regenerating figures/diagrams, or auditing `main.pdf` |

## Quick Verification Commands

```sh
# Fast unit tests
go -C akita test ./...
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1

# Targeted vet (avoids pre-existing samples/libra-performance/dma_lifecycle_test.go error)
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2

# Rebuild gfx803 OpenCL kernels (requires Docker Desktop + rocm/dev-ubuntu-20.04:3.8)
bash mgpusim/compression/kernels/build_persistent.sh
bash mgpusim/benchmarks/phase2/gpu/build.sh

# Isolated evaluation suites
python3 scripts/run_compfetch_sw_eval.py --workers 4 --timeout 360
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
python3 scripts/run_validated_benchmarks.py
python3 scripts/run_config_optimization.py

# Paper figures + PDF (tectonic)
bash paper/build.sh
```

## Top 6 Gotchas

1. **ROCm 3.8 `SI Fold Operands` limit**: [build.sh](mgpusim/benchmarks/phase2/gpu/build.sh) pins `-mllvm -opt-bisect-limit=1619` before pass `1620`. Editing `scenarios.cl` shifts the pass index — re-bisect using the `build-gfx803-kernels` skill.
2. **Unsupported `v_mul_u32_u24_e64` (VOP3a opcode 264)**: MGPUSim does not implement it. Keep `mul24_u32` / `mul_stride` bitshift helpers in `scenarios.cl` instead of `* 24` or `* 2112`.
3. **Sequential `DrainCommandQueue` hang (`driver/api.go:360`)**: Running multiple `RunScenario` tests inside one Go test binary can hang. Run sweeps via isolated CLI processes (`cmd/compfetch-sw-eval`).
4. **Pre-existing `go vet ./...` failure**: `mgpusim/samples/libra-performance/dma_lifecycle_test.go:37` fails on untouched upstream `prepareSharedFour` arg count. Use targeted package lists above.
5. **Protected `TEST_INFRA.md`**: Deleting it breaks repo-root discovery in `mgpusim/tests/e2e/tier1_features_test.go`.
6. **Untracked `PAPERS/`**: Local PDF archive (`88 MB`) must stay ignored and uncommitted.
