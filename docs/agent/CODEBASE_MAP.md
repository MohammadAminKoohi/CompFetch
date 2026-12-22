# Codebase Map

Complete directory and file atlas of `/Users/amin/Desktop/MultiGpu-Simulator`. See [AGENTS.md](../../AGENTS.md) for invariants and [README.md](README.md) for task routing.

## Top-Level Layout

| Path | Purpose |
| :--- | :--- |
| `AGENTS.md`, `CLAUDE.md` | Hierarchical agent instructions (`mgpusim/AGENTS.md`, `akita/AGENTS.md`, `paper/AGENTS.md`) |
| `.agents/skills/` | Workspace skills (`build-gfx803-kernels`, `run-compfetch-eval`, `debug-mgpusim-hang`, `update-micro-paper`) |
| `.cursor/rules/` | Glob-scoped Cursor/Codex `.mdc` rules |
| `docs/agent/` | Technical maps & guides for agents |
| `docs/knowledge-base/` | Literature-to-architecture knowledge base |
| `docs/research-guide/` | 15-chapter MGPUSim v3 + Akita v3 researcher guide |
| `docs/PAPER_IDEA.md` | High-level research concept note |
| `TEST_INFRA.md` | **PROTECTED** — repo-root sentinel used by `mgpusim/tests/e2e/tier1_features_test.go` |
| `AGENT_HANDOFF.md` | Latest session handoff & verified tables |
| `COMPFETCH_SW_PAPER_REPORT.md` | Track B (`CompFetch-SW`) 56-run report |
| `VALIDATED_BENCHMARK_DESIGN.md` / `VALIDATED_BENCHMARK_REPORT.md` | Track A 4-tier benchmark spec & 134-run report |
| `OPTIMAL_CONFIG_REPORT.md` | Track A 104-run optimization & 4-GPU Cross-RC report |
| `compfetch_sw_architecture.{excalidraw.json,png}` | Editable Excalidraw v2 architecture board + 2× PNG preview |
| `PAPERS/` | **UNTRACKED / IGNORED** local PDF archive (88 MB — never commit) |
| `testdata/libra/` | Compact checksum-verified legacy regression fixtures |
| `presentations/` | Tutorial slide decks and presenter guide |

## `scripts/` — Orchestration & Diagrams

| Script | Role |
| :--- | :--- |
| [run_compfetch_sw_eval.py](../../scripts/run_compfetch_sw_eval.py) | Isolated parallel runner for Track B 56-run equal-VRAM suite (`--workers`, `--timeout`) |
| [run_validated_benchmarks.py](../../scripts/run_validated_benchmarks.py) | Track A 134-run validated benchmark suite |
| [run_config_optimization.py](../../scripts/run_config_optimization.py) | Track A 104-run block-size, gate & Cross-RC optimization suite |
| [generate_compfetch_sw_diagram.py](../../scripts/generate_compfetch_sw_diagram.py) | Generates `compfetch_sw_architecture.{excalidraw.json,png}` with 4 geometry assertions (requires `rsvg-convert`) |
| [libra-test-fixtures.py](../../scripts/libra-test-fixtures.py) | Restores gitignored legacy regression fixtures from `testdata/libra/` |

## `results/` — Verified Machine-Readable Outputs

| Directory | Contents |
| :--- | :--- |
| `results/compfetch-sw/` | Track B 56 isolated run JSONs + `summary.csv` & `summary.json` |
| `results/validated-benchmarks/` | Track A 134-run `summary.json` & `results.csv` |
| `results/config-optimization/` | Track A 104-run `summary.json` & `xrc4_p8.json` |
| `results/libra/` | Historical LIBRA outputs (raw `*.jsonl` dumps are gitignored) |

## `mgpusim/` — GPU Simulator & CompFetch (`github.com/sarchlab/mgpusim/v3`)

| Directory / Key Files | Role |
| :--- | :--- |
| `go.mod` | Pins `go 1.20` and `replace github.com/sarchlab/akita/v3 => ../akita` |
| `compression/` | CPU golden codecs (`codec.go`, `fpshuffle.go`, `gdeflate.go`, `lz4.go`, `page.go`, `policy.go`, `blocks.go`, `dma_chunk.go`, `lookup.go`, `calibration.go`, `characterization.go`), Go/GPU wrapper (`persistent.go`, `persistent_test.go`), `cmd/{phase1,simt-characterize,simt-select}` |
| `compression/kernels/` | Track B `gfx803` codec workers: `persistent.cl`, `persistent_lib.clh`, `persistent_crc.clh`, `codecs.cl`, `optimized.clh`, `gdeflate.clh`, `build_persistent.py`, `build_persistent.sh`, `persistent.hsaco`, `persistent.sha256` |
| `timing/compression/physical/` | Minimal indirect-length SDMA frontend (`controller.go`, `stream.go`, `controller_test.go`): `33,120 B` SRAM streaming, `StreamWindow=1..4`, `HighPrio`, `0xe008` congestion reg |
| `timing/pagemigrationcontroller/` | Track A inline PMC model (`pmc.go`, `pmcprotocol.go`, `migrationepoch.go`, `source_lifetime.go`, `pmc_compression_test.go`, `pmc_test.go`) |
| `benchmarks/phase2/` | Track B harnesses (`scenarios.go`, `scenarios_test.go`, `workloads.go`, `workloads_test.go`, `physical.go`, `physical_test.go`) and analyzers (`analyze_compfetch_sw.py`, `analyze_physical.py`, `analyze_prefetch.py`, `analyze_scenarios.py`, `analyze_costs.py`, `analyze_large.py`) |
| `benchmarks/phase2/gpu/` | Track B GPU paging/retention/prefetch kernel: `scenarios.cl` (`paged_consumer`), `build.sh` (`-opt-bisect-limit=1619`), `scenarios.hsaco`, `scenarios.sha256` |
| `research/libra/` | LIBRA policy modules: `active/` (`executor.go`, `deferred.go`), `estimator/` (`estimator.go`, `gpupage.go`), `shadow/` (`live.go`), `trace/` (`collector.go`, `migration.go`, `schema.go`, `completion.go`) |
| `samples/runner/` | Platform builders: `r9nanobuilder.go` (`WithPhysicalCompression()`), `timingplatform.go`, `platform.go`, `flag.go`, `dmaordering.go`, `earlyrestart.go`, `migrationepoch.go`, `pageselective.go`, `quiescence.go` |
| `samples/libra-performance/` | Track A multi-GPU workloads (`main.go`, `shared.go`, `pair_rounds.go`, `filterbank.go`, `cascade.go`, `convolution.go`, `transpose.go`, `data_profile.go`, `memory_profile.go`, `causal_audit.go`). Note: `dma_lifecycle_test.go:37` has a pre-existing `go vet` failure. |
| `cmd/` | CLI binaries: `compfetch-sw-eval`, `helper-sweep`, `physical-experiment`, `scenario-experiment`, `libra-mmp`, `libra-replay`, `libra-trace-check` |
| `timing/cu/`, `emu/`, `insts/`, `driver/` | Core GCN3 (`gfx803`) CU timing, functional emulator, ISA decoder, and driver (`driver/api.go:360` hosts the pre-existing sequential `DrainCommandQueue` hang) |
| `tests/e2e/` | End-to-end tests (`tier1_features_test.go` checks for `TEST_INFRA.md`) |

## `akita/` — Discrete-Event Engine (`github.com/sarchlab/akita/v3`)

| Package | Role & Notable Custom Files |
| :--- | :--- |
| `sim/` | `Engine`, `TickingComponent`, `Port`, `VTimeInSec`, plus `quiescence.go`, `matchingquiescence.go` |
| `mem/vm/` | Virtual memory, page tables, plus `demandvisibility.go`, `demandvisibility_epoch.go`, `migrationepoch.go`, `migrationlifetime.go`, `pageselective.go`, `pageaction.go`, `coldallocation.go`, `earlyrestart.go`, `physicalquiescence.go` |
| `mem/vm/mmu/` | MMU translation & migration coordination (`mmu.go`, `migrationepoch.go`, `pageaction.go`) |
| `mem/vm/tlb/` | TLB & selective shootdown (`tlb.go`, `tlbmshr.go`, `pageflush.go`, `migrationcut.go`, `quiescence.go`) |
| `mem/vm/addresstranslator/` | Address translator (`addresstranslator.go`, `migrationfence.go`, `quiescence.go`) |
| `mem/cache/{writeback,writethrough,writearound,writeevict}/` | Caches + `isolation.go`, `pageflush.go`, `quiescence.go`, `streaming.go`, `uncacheable.go` |
| `mem/dram/` | HBM controller (`memcontroller.go`, `quiescence.go`, `utilization.go`) |
| `mem/mem/` | Memory protocol messages (`protocol.go`, `accessfault.go`, `retry.go`) |
| `noc/networking/{pcie,switching}/` | Rate-limited PCIe (4–32 GB/s, 64 B flits) & switch endpoint modeling (`pcie.go`, `bandwidth_test.go`, `rate_test.go`, `endpoint.go`) |

## `paper/` — MICRO 2027 Manuscript

| Path | Role |
| :--- | :--- |
| [main.tex](../../paper/main.tex) | ACM `acmart` (`sigconf,screen,review,anonymous`) master file |
| `paper/sections/` | 7 `.tex` sections (`01_abstract_intro.tex` .. `07_related_work_conclusion.tex`) |
| [generate_figures.py](../../paper/generate_figures.py) | Generates `figures/fig1..fig6.{pdf,png}` |
| [references.bib](../../paper/references.bib) | Complete-author bibliography (zero `et al.`) |
| [build.sh](../../paper/build.sh) | Builds figures + `tectonic main.tex` -> `paper/main.pdf` |
