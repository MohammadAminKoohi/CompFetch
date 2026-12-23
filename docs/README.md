# Documentation Hub — MultiGpu-Simulator (`Unified CompFetch + LIBRA`)

Central index for all explanations, agent guides, literature syntheses, reports, manuscript assets, and presentations in this repository.

## Start Here
- **[README.md](../README.md)** — Repository overview, strictly separated Track A & Track B headline results, Yosys hardware cost, and reproduction commands.
- **[CHANGELOG.md](../CHANGELOG.md)** — Chronological milestone history from initial MGPUSim/LIBRA integration through MICRO 2027.
- **[COMPFETCH_EXPLAINED.md](COMPFETCH_EXPLAINED.md)** — Plain-English guide to our unified thesis, all 4 mechanisms, verified gains, and honest disclosures.
- **[AGENT_HANDOFF.md](../AGENT_HANDOFF.md)** — Current repository handoff summary and active benchmark tables.
- **[PAPER_IDEA.md](PAPER_IDEA.md)** — Original concept document.

## Agentic Development & Architecture Maps (`docs/agent/`)
- **[agent/README.md](agent/README.md)** — Task-to-doc routing matrix and entry point.
- **[agent/CODEBASE_MAP.md](agent/CODEBASE_MAP.md)** — Full directory, Go package, script, and result artifact map.
- **[agent/TRACK_A_LIBRA_PMC_MAP.md](agent/TRACK_A_LIBRA_PMC_MAP.md)** — Track A `pmc.go` configuration, 4-tier attribution ladder (`T0→T1→T2→T3`), and physical laws.
- **[agent/TRACK_B_ABI_AND_KERNELS.md](agent/TRACK_B_ABI_AND_KERNELS.md)** — Track B 128 B ABI, 64 KiB root page, persistent/consumer kernels, and Equal-Total-VRAM rules.
- **[agent/WORKFLOWS_AND_PITFALLS.md](agent/WORKFLOWS_AND_PITFALLS.md)** — Verification tiers, ROCm 3.8 pass-bisect notes, and troubleshooting.

## Literature Knowledge Base & Curated Reference PDFs
- **[references/README.md](references/README.md)** — **22 published reference PDFs** (`docs/references/`) + root [`LIBRA.pdf`](../LIBRA.pdf), mapped 1-to-1 to provenance comments across Go, Verilog-2001 RTL, and OpenCL `.cl` source files.
- **[knowledge-base/README.md](knowledge-base/README.md)** — Entry point and cross-paper takeaways.
- **[knowledge-base/micro27-rebuttal-matrix.md](knowledge-base/micro27-rebuttal-matrix.md)** — Anticipated MICRO 2027 reviewer critiques with verified counters.
- **[knowledge-base/gpu-software-codecs.md](knowledge-base/gpu-software-codecs.md)** — Synthesis of GPU-executed compression literature (`CODAG`, `Gompresso`, etc.).
- **[knowledge-base/prefetch-and-retention.md](knowledge-base/prefetch-and-retention.md)** — Prefetching, UVM placement, and compressed retention (`GRIT`, `LIBRA`, etc.).
- **[knowledge-base/evaluation-and-positioning.md](knowledge-base/evaluation-and-positioning.md)** — Fairness criteria and MICRO positioning.

## MGPUSim v3 & Akita v3 Internals (`docs/research-guide/`)
- **[research-guide/README.md](research-guide/README.md)** — 15-chapter deep-dive series covering simulation foundations, GPU/multi-GPU architecture, Akita framework, source atlases (`10-mgpusim-source-atlas.md`, `11-akita-source-atlas.md`, `12-active-akita-v3-map.md`), worked experiment, and CompFetch reading guide.

## Published Reports, Hardware, Paper & Presentations
- **Track A (235 runs):** [results/micro27-tracka/REPORT.md](../results/micro27-tracka/REPORT.md)
- **Track B (77 runs):** [COMPFETCH_SW_PAPER_REPORT.md](../COMPFETCH_SW_PAPER_REPORT.md)
- **Prior Track A Sweeps:** [VALIDATED_BENCHMARK_DESIGN.md](../VALIDATED_BENCHMARK_DESIGN.md), [VALIDATED_BENCHMARK_REPORT.md](../VALIDATED_BENCHMARK_REPORT.md), [OPTIMAL_CONFIG_REPORT.md](../OPTIMAL_CONFIG_REPORT.md)
- **Hardware RTL & Yosys 0.72:** [hardware/sdma_filter/REPORT.md](../hardware/sdma_filter/REPORT.md)
- **MICRO 2027 Manuscript:** [paper/main.pdf](../paper/main.pdf)
- **Interactive Presentation & Script:** [presentations/compfetch-micro27/index.html](../presentations/compfetch-micro27/index.html) · [presenter_script.md](../presentations/compfetch-micro27/presenter_script.md)
- **Architecture Board:** [compfetch_sw_architecture.png](../compfetch_sw_architecture.png) ([Excalidraw v2](../compfetch_sw_architecture.excalidraw.json))
