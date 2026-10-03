# 13. Glossary and primary references

[Guide index](README.md)

## Terminology

- **Akita:** architecture-simulation framework with event engine, communication, reusable models, and tooling.
- **MGPUSim:** GPU/multi-GPU simulator assembled using Akita; this checkout's main execution path targets AMD GCN3.
- **Discrete-event simulation (DES):** advance to scheduled events rather than execute a host loop for every time unit.
- **Virtual/simulated time:** modeled hardware time, independent of host wall time.
- **Tick:** one component clock-boundary update; clocks can differ across components.
- **Smart ticking:** arrange ticks while useful work progresses and wake sleeping components through notifications/events.
- **Backpressure:** downstream capacity prevents admission or delivery; upstream retains work and retries.
- **Port:** component communication boundary/buffer. **Connection:** transport/wiring between ports.
- **Handler:** object invoked for an event; this v3 event carries its live handler reference.
- **HSACO:** AMD/HSA GPU code-object artifact containing executable code/metadata used by these benchmark wrappers.
- **GCN3/gfx803:** instruction-family/compiler-target context for the AMD baseline; not a guarantee that all compiler outputs are supported.
- **Grid:** a kernel launch's work-item geometry.
- **Work-group:** group assigned to a CU, sharing local resources and synchronization.
- **Wavefront:** GCN execution group of up to 64 lanes/work-items.
- **Lane:** one work-item's execution position within a wavefront.
- **CU:** compute unit; modeled scheduler, register files, execution units, LDS, and memory issue.
- **Shader array:** collection of CUs and shared scalar/instruction resources in this platform.
- **VGPR/SGPR:** vector/scalar general-purpose registers; allocation affects residency.
- **LDS:** local data share, work-group shared local memory.
- **Scratchpad (ALU helper):** software operand staging for functional execution; distinct from LDS.
- **Coalescing:** merge lane accesses into line/transaction-level memory requests.
- **Dirty mask:** byte-level indication of valid written data in a partially updated transaction/line.
- **Cache directory:** resident line tags/metadata; not automatically a distributed coherence directory.
- **MSHR:** miss-status holding register/entry retaining outstanding miss and merged requests.
- **Writeback:** dirty data propagates on eviction/flush rather than each write.
- **Write-through/write-around:** lower-level write propagation/allocation policies; inspect the selected model's hit/miss behavior.
- **TLB:** cache of virtual-to-physical translations.
- **MMU:** translation service/page-walk/migration decision model.
- **PID:** simulated process identity used with virtual addresses.
- **Low-module finder:** physical-address routing to a lower component port; separate from translation.
- **ROB (here):** memory-request reorder buffer; not a CPU speculative retirement structure.
- **DMA:** modeled memory copy engine driven by CP commands.
- **RDMA (here):** GPU remote-memory proxy; not a complete network verbs stack.
- **PMC:** page migration controller transferring page content.
- **Shootdown:** invalidate obsolete translations with coordinated control actions.
- **Unified GPU:** driver-created logical device spanning physical GPUs.
- **Unified memory:** allocation/migration behavior exposed to a workload; separate from unified GPU selection.
- **Flit:** network transfer fragment; endpoints packetize messages into flits.
- **ROI:** region of interest whose time/traffic/counters an experiment measures.
- **Ablation:** remove individual mechanisms to attribute their effects.
- **Calibration:** measure a model's actual latency/bandwidth/capacity behavior against its intended assumptions.
- **Functional correctness:** returned bytes/state match expected semantics.
- **Timing fidelity:** modeled performance agrees with the intended hardware/abstraction under stated validation.
- **Checkpoint:** saved runtime state restored into a rebuilt topology. This v3 checkout has no generic checkpoint framework; implementing one requires dedicated state/event/reference handling and validation.

## Primary project sources

Use local files first for this snapshot. The [local MGPUSim README](../../mgpusim/README.md) contains the original benchmark list, project citation, and overview. The [local Akita README](../../akita/README.md) introduces this v3 framework. Module files establish actual dependency/toolchain versions.

External authoritative entry points, checked during guide preparation:

- [Akita official overview](https://akitasim.dev/docs/akita/): explains the framework, smart ticking, monitoring, visualization, and first-party models.
- [Akita official repository](https://github.com/sarchlab/akita): current upstream source and version evolution.
- [MGPUSim official repository](https://github.com/sarchlab/mgpusim): current upstream source; its layout differs from this local v3 checkout.
- [Versioned Akita v3 package reference](https://pkg.go.dev/github.com/sarchlab/akita/v3@v3.0.0-alpha.31): dependency generation used here.
- [MGPUSim v3 package reference](https://pkg.go.dev/github.com/sarchlab/mgpusim/v3): older major-version API context.
- [Official lab project overview](https://sarchlab.org/akita): project ecosystem and simulator/framework roles.

Online tutorials may describe other major versions. Do not copy their imports/builders into this workspace without checking module compatibility.

## Research papers and citations

**MGPUSim original paper:** Yifan Sun et al., *MGPUSim: Enabling Multi-GPU Performance Modeling and Optimization*, ISCA 2019, pp. 197–209, DOI [10.1145/3307650.3322230](https://doi.org/10.1145/3307650.3322230). Bibliographic information and the full author list are in [the local README citation](../../mgpusim/README.md). The DOI page did not yield accessible full text during preparation; this guide does not assert paper-specific validation results from unread full text.

Copy the full BibTeX from that README when citing the simulator. Also document your exact revision/configuration/changes; citing a paper alone does not identify your research baseline.

**Akita framework paper:** Sabila Al Jannat et al., *Akita: A High Usability Simulation Framework for Computer Architecture*, [arXiv:2604.28073v2](https://arxiv.org/abs/2604.28073v2), revised July 2026. Its abstract describes the framework/infrastructure split, smart ticking, availability backpropagation, parallel execution, and tracing. Those are conceptual context; local sources establish this workspace's particular APIs and behavior.

## Local documentation worth reading with the code

- MGPUSim [getting started](../../mgpusim/doc/getting_started.md), [platform configuration](../../mgpusim/doc/configure_platform.md), [memory distribution](../../mgpusim/doc/driver/distribute_memory_to_multi_gpus.md), and [L1V guide](../../mgpusim/doc/l1v_cache/l1v_cache.md). Historical APIs require checking.
- Akita [event system](../../akita/doc/event_system.md), [component system](../../akita/doc/component_system.md), [connections](../../akita/doc/connection_system.md), [hooks](../../akita/doc/hook_system.md), and [testing](../../akita/doc/testing.md).
- Akita [writeback lifecycle](../../akita/mem/cache/writeback/readme.md), [Daisen](../../akita/daisen/README.md), and [monitor APIs](../../akita/monitoring/api.md).

This guide distinguishes checked implementation, documented intent, illustrative designs, and untested capabilities. Maintain that distinction in your own experimental methods section.
