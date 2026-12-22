# Agent Documentation Index (`docs/agent/`)

Quick routing hub for agents working on **MultiGpu-Simulator (`CompFetch + LIBRA`)**. Read root [AGENTS.md](../../AGENTS.md) first for non-negotiable constraints.

## Start Here by Task

| Task | Primary Guide | Skill | Primary Source Files |
| :--- | :--- | :--- | :--- |
| Orient to the whole repo | [CODEBASE_MAP.md](CODEBASE_MAP.md) | — | [AGENTS.md](../../AGENTS.md), [README.md](../../README.md) |
| Edit Track B GPU codecs (`Zero-Mask`, `BDI`, `FP-Shuffle`, etc.) | [TRACK_B_ABI_AND_KERNELS.md](TRACK_B_ABI_AND_KERNELS.md) | [build-gfx803-kernels](../../.agents/skills/build-gfx803-kernels/SKILL.md) | [persistent.cl](../../mgpusim/compression/kernels/persistent.cl), [persistent_lib.clh](../../mgpusim/compression/kernels/persistent_lib.clh), [codec.go](../../mgpusim/compression/codec.go) |
| Edit `paged_consumer`, `CompressedPool`, or stride prefetcher | [TRACK_B_ABI_AND_KERNELS.md](TRACK_B_ABI_AND_KERNELS.md) | [build-gfx803-kernels](../../.agents/skills/build-gfx803-kernels/SKILL.md) | [scenarios.cl](../../mgpusim/benchmarks/phase2/gpu/scenarios.cl), [scenarios.go](../../mgpusim/benchmarks/phase2/scenarios.go) |
| Modify minimal SDMA frontend (`StreamWindow`, `HighPrio`, `0xe008`) | [TRACK_B_ABI_AND_KERNELS.md](TRACK_B_ABI_AND_KERNELS.md) | [debug-mgpusim-hang](../../.agents/skills/debug-mgpusim-hang/SKILL.md) | [controller.go](../../mgpusim/timing/compression/physical/controller.go), [stream.go](../../mgpusim/timing/compression/physical/stream.go) |
| Run or analyze Track B 56-run equal-VRAM suite | [WORKFLOWS_AND_PITFALLS.md](WORKFLOWS_AND_PITFALLS.md) | [run-compfetch-eval](../../.agents/skills/run-compfetch-eval/SKILL.md) | [run_compfetch_sw_eval.py](../../scripts/run_compfetch_sw_eval.py), [analyze_compfetch_sw.py](../../mgpusim/benchmarks/phase2/analyze_compfetch_sw.py) |
| Modify Track A inline PMC codec or admission gates | [TRACK_A_LIBRA_PMC_MAP.md](TRACK_A_LIBRA_PMC_MAP.md) | [run-compfetch-eval](../../.agents/skills/run-compfetch-eval/SKILL.md) | [pmc.go](../../mgpusim/timing/pagemigrationcontroller/pmc.go), [r9nanobuilder.go](../../mgpusim/samples/runner/r9nanobuilder.go) |
| Run Track A validated or config-optimization sweeps | [TRACK_A_LIBRA_PMC_MAP.md](TRACK_A_LIBRA_PMC_MAP.md) | [run-compfetch-eval](../../.agents/skills/run-compfetch-eval/SKILL.md) | [run_validated_benchmarks.py](../../scripts/run_validated_benchmarks.py), [run_config_optimization.py](../../scripts/run_config_optimization.py) |
| Debug hangs, deadlocks, or ROCm 3.8 compiler faults | [WORKFLOWS_AND_PITFALLS.md](WORKFLOWS_AND_PITFALLS.md) | [debug-mgpusim-hang](../../.agents/skills/debug-mgpusim-hang/SKILL.md) | [build.sh](../../mgpusim/benchmarks/phase2/gpu/build.sh), [persistent.cl](../../mgpusim/compression/kernels/persistent.cl) |
| Touch Akita discrete-event engine, VM/MMU, caches, or PCIe | [CODEBASE_MAP.md](CODEBASE_MAP.md) | [debug-mgpusim-hang](../../.agents/skills/debug-mgpusim-hang/SKILL.md) | [akita/AGENTS.md](../../akita/AGENTS.md), [research-guide](../research-guide/README.md) |
| Update MICRO 2027 paper, figures, or Excalidraw diagram | [WORKFLOWS_AND_PITFALLS.md](WORKFLOWS_AND_PITFALLS.md) | [update-micro-paper](../../.agents/skills/update-micro-paper/SKILL.md) | [main.tex](../../paper/main.tex), [generate_figures.py](../../paper/generate_figures.py), [generate_compfetch_sw_diagram.py](../../scripts/generate_compfetch_sw_diagram.py) |

## Complementary Human-Facing Docs (Do Not Duplicate)

- [AGENT_HANDOFF.md](../../AGENT_HANDOFF.md) — Current handoff snapshot, verified tables, and recommended next steps.
- [docs/knowledge-base/README.md](../knowledge-base/README.md) — Literature-to-architecture synthesis (CABA, CODAG, Gompresso, CF'25, HyComp, Falcon, SMC/SLCP, Buddy, Base-Victim, FDP, PADC, HPAC, LIBRA, MIRAGE, GRIT, OASIS).
- [docs/research-guide/README.md](../research-guide/README.md) — 15-chapter deep walkthrough of MGPUSim v3 and Akita v3 internals.
- [COMPFETCH_SW_PAPER_REPORT.md](../../COMPFETCH_SW_PAPER_REPORT.md) — Track B (`CompFetch-SW`) verified report.
- [VALIDATED_BENCHMARK_DESIGN.md](../../VALIDATED_BENCHMARK_DESIGN.md) & [VALIDATED_BENCHMARK_REPORT.md](../../VALIDATED_BENCHMARK_REPORT.md) — Track A 4-tier benchmark design and 134-run report.
- [OPTIMAL_CONFIG_REPORT.md](../../OPTIMAL_CONFIG_REPORT.md) — Track A 104-run config optimization & Cross-RC report.
