# Akita and MGPUSim: a researcher's guide

**Purpose:** understand the simulator well enough to design, implement, debug, and defend a multi-GPU architecture experiment.

**Baseline snapshot:** 28 September 2026. MGPUSim `70cf961d78d2b2e8e052fcaadabbd47cd3315c0c`; local Akita `64e340f27afa0b8155eb01dbed38c3c451fdb170`. The 9 October CompFetch extension adds software codec kernels and tested MGPUSim instruction/timing fixes on top of these versions; see the [codec documentation](../../mgpusim/benchmarks/compfetch/README.md) and its [validation record](../../mgpusim/benchmarks/compfetch/VALIDATION.md).

## Read this first

For the project's research objective, start with the [paper idea summary](../PAPER_IDEA.md).

**The bundled source trees form a compatible, linked v3 baseline.** [MGPUSim's go.mod](../../mgpusim/go.mod) requires **Akita v3.0.0-alpha.31** and replaces that module with `../akita`. The MGPUSim source is from **v3.0.0**; [the local Akita module](../../akita/go.mod) is from **v3.0.0-alpha.31**. Both declare Go 1.20. Editing local Akita affects MGPUSim after rebuilding.

Start with [01 — Versions and first runs](01-versions-and-setup.md), including dependency-resolution checks and development branches.

## How to use this documentation

Read chapters 1–5 in order for a coherent understanding. Then use chapters 7–9 while implementing. Chapter 6 explains the **local Akita v3 component framework**. The source atlas is a lookup reference, not required sequential reading.

1. [Versions, dependencies, setup, and verified first runs](01-versions-and-setup.md)
2. [Discrete events, simulated time, ticks, ports, and backpressure](02-simulation-foundations.md)
3. [From a benchmark to GPU instructions and completion](03-workload-execution.md)
4. [The timing GPU: CUs, caches, translation, HBM, and wiring](04-gpu-architecture.md)
5. [Multi-GPU execution, placement, remote access, and migration](05-multigpu.md)
6. [The local Akita v3 framework and component library](06-akita-framework.md)
7. [Where to implement research ideas and how to extend models](07-implementing-research.md)
8. [Experiments, metrics, validation, and reproducibility](08-experiments-and-metrics.md)
9. [Debugging, source-reading workflow, and learning exercises](09-debugging-and-learning.md)
10. [MGPUSim package and file atlas](10-mgpusim-source-atlas.md)
11. [Akita v3 package and file atlas](11-akita-source-atlas.md)
12. [Active Akita v3 dependency map](12-active-akita-v3-map.md)
13. [Glossary and primary references](13-glossary-and-references.md)
14. [A complete worked timing experiment](14-worked-experiment.md)
15. [Verification record](VERIFICATION.md)
16. [Implemented CompFetch OpenCL compression kernels](../../mgpusim/benchmarks/compfetch/README.md)
17. [Ordered reading guide for every CompFetch change](15-compfetch-reading-guide.md)

The runnable [event example](examples/event-v3/main.go) demonstrates Akita v3 event ordering and simulated time without GPU complexity. Run it from either local module.

The [standalone research baseline](examples/research-baseline-v3/main.go) builds a timing platform explicitly, runs and verifies two-GPU FIR, and separates verification-copy time from the workload end timestamp. Its [walkthrough](14-worked-experiment.md) shows how to start an experiment without the stock runner's monitoring server.

## What you should be able to answer afterward

- Which code actually executes, including dependency versions?
- Where does simulated time come from, and why can a component stop ticking?
- How does a kernel become work-groups, wavefronts, instructions, and memory transactions?
- Which components handle data, translation, remote traffic, and migration?
- Where should a placement policy, scheduler, cache policy, interconnect change, compressor, or prefetcher live?
- How will you establish correctness, measure the intended mechanism, and avoid misleading speedup claims?

## Scope and evidence

Architecture statements link to local implementation files. Akita implementation details are linked to the local `akita/` tree used by MGPUSim. Chapter 12 maps the active dependency packages and gives commands to verify resolution. Upstream primary references provide context; they do not override local source evidence.

Examples marked **conceptual** are design sketches. They are not claims that a proposed hardware mechanism already exists. A modeled GPU is a configurable approximation; matching the name of a hardware product does not establish fidelity to every feature of that product.

The [compression/prefetch note](../../mgpusim/docs/compression-prefetch-architecture.md) has also been updated to the current v3 paths, controller model, and local dependency linkage.
