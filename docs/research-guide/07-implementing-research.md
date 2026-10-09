# 7. Implementing a research idea

[Guide index](README.md) · Previous: [Akita v3](06-akita-framework.md) · Next: [Experiments](08-experiments-and-metrics.md)

The recipes in this chapter are **proposed implementation workflows**, not features already present in the stock platform. File paths refer to the matching local MGPUSim/Akita v3 baseline.

## 7.1 Translate a hypothesis into a model contract

Before editing, write a short specification:

```text
Hypothesis: the mechanism reduces a particular bottleneck.
Observer: which request/event provides the information it uses?
Decision: what action does it choose, and when?
State: tables, queue capacities, replacement/arbitration state.
Cost: latency, initiation rate, bytes, metadata, control traffic.
Scope: addresses/devices/requests it affects.
Correctness: ordering, data visibility, flush/migration interactions.
Evidence: counters and microbenchmarks that expose the intended effect.
```

For example, a placement policy may observe page accesses, decide migration after a threshold, retain per-page counts, pay migration/control costs, and report local/remote accesses plus migrated bytes. A policy driven by instantaneous future knowledge is an oracle; label it accordingly and compare against implementable designs.

## 7.2 Configuration change or behavioral change?

A capacity, frequency, queue size, or service latency may be a builder change. A new scheduling algorithm, admission rule, message flow, or state transition is behavioral. A new connectivity structure is a topology change. New instruction semantics span decode/functional/timing layers.

Trace a parameter all the way into the transition logic. A setter that writes an unused field does not change the model. Log or export effective configuration after construction, and use a microbenchmark that should respond to the change.

## 7.3 Preserve a baseline and isolate the intervention

Keep original code, buildable changes, and outputs distinguishable. An experiment can copy the relevant runner/builders into a dedicated package and wire a new component explicitly, or maintain a research fork with feature flags. Avoid silently changing global defaults for unrelated experiments.

Useful organization, conceptual:

```text
research-project/
  cmd/experiment/        host entry point and flags
  platform/              explicit baseline/modified assembly
  model/                 new hardware component or policy
  workloads/             wrappers and compiled kernel artifacts
  experiments/           manifests and sweep definitions
  results/               one directory per immutable run
  analysis/              parsers and plotting scripts
```

Pin both local repositories and record their patches. For memory/network changes, edit the sibling `akita/` tree: MGPUSim now uses it through the local replacement.

## 7.4 Scheduling research

**Inter-GPU workload scheduling:** inspect unified launch distribution in [driver.go](../../mgpusim/driver/driver.go), or explicit partitioning in the benchmark. Add an interface for a policy that returns work-group ranges/filters or host partitions. Record assigned work, completion time, locality, and load balance. Account for decision cost when it is part of the proposed hardware/software path.

**Work-group-to-CU placement:** inspect [dispatching/alg.go](../../mgpusim/timing/cp/internal/dispatching/alg.go), [dispatcher.go](../../mgpusim/timing/cp/internal/dispatching/dispatcher.go), the policy files, and the resource pool. A placement succeeds only when register/LDS/wavefront resources can be reserved. Resource accounting must be released exactly once.

**Wavefront issue:** inspect [issuearbiter.go](../../mgpusim/timing/cu/issuearbiter.go), [scheduler.go](../../mgpusim/timing/cu/scheduler.go), and readiness/wait logic. Preserve hazards, barriers, active masks, and execution-unit acceptance limits. Separate throughput improvements from changing functional work.

Changing SIMD count also requires auditing hard-coded pool counts and resource descriptions. The CU builder currently creates four wavefront pools independently of its SIMD-count setting; a nondefault value requires more than one setter.

## 7.5 Page placement and migration research

For static placement, extend [driver/distributor.go](../../mgpusim/driver/distributor.go) or allocator remapping with an explicit policy. Export ownership counts and virtual-to-physical placement so experiments can prove the intended layout.

For dynamic migration, implement detection/policy at the MMU/driver boundary and preserve the existing drain/shootdown/PMC/restart protocol. Start with one page and two GPUs. Validate dirty-write preservation, access during migration, pending translations, repeated migration, destination capacity, and failure to make progress.

A useful first comparison is fixed placement versus remote access versus migration with identical work assignment. Add hysteresis or cooldown only after measuring whether your policy causes page ping-pong. Report migration count/bytes and control stalls, not just final kernel time.

## 7.6 Interconnect and QoS research

Modify [timingplatform.go](../../mgpusim/samples/runner/timingplatform.go) for topology; inspect active Akita v3 `networkconnector`, endpoint, switch, routing, and link code for service/arbitration. The default platform couples GPUs in switch pairs. A pair-local versus cross-pair traffic experiment distinguishes route effects.

Before a bandwidth sweep, calibrate the connector-to-endpoint parameter path. The selected PCIe `WithBandwidth` fields are not visibly forwarded to the generic connector; its default flit size is therefore a critical effective setting. If you repair/extend propagation, record that as a baseline change and use direct traffic tests to verify the new bandwidth relation.

For QoS, decide traffic classification, scheduling boundary, queue partitioning, starvation prevention, and measured fairness. Ensure priorities survive request/response cloning. Count logical transactions and wire/flit bytes separately. Requests and data responses have different traffic sizes.

## 7.7 Cache and prefetch research

First select the observation/fill boundary: CU virtual accesses, physical L1 data cache, L2 misses, or memory controller. The boundary changes available address context, translation cost, pollution, and remote behavior.

For a basic L2 prefetcher:

1. Train on demand accesses at the active v3 writeback directory/top parser.
2. Generate bounded predictions with an explicit prefetch origin.
3. Deduplicate resident, pending, and already prefetched lines.
4. Use normal miss/MSHR/fetch machinery and retain priority/admission limits.
5. Mark completed prefetched lines, then count demand use before eviction.
6. Merge a later demand with the pending prefetch without duplicate completion.
7. Cancel/drain speculative work correctly on flush, reset, and migration.

Count issued, admitted, dropped, useful, late, useless, and polluted lines. Define each precisely. Prefetch coverage is demand misses avoided relative to a suitable baseline; accuracy is useful prefetches divided by a stated prefetch population. A prefetch arriving after demand is late, not necessarily useless. Extra traffic can decrease performance even with high prediction accuracy.

Do not append speculative reads to `ComputeUnit.InFlightVectorMemAccess` as if they belonged to a retired instruction. That path controls wavefront completion. Use separate ownership/response handling or a cache-owned prefetch path.

For replacement research, change victim selection while preserving locked/pending line handling. For larger cache lines, audit coalescing, bank/interleaving mapping, dirty masks, fills, MSHRs, alignment, and cross-page accesses rather than changing only `Log2BlockSize`.

## 7.8 Compression research

**The current CompFetch research direction uses software GPU kernels.** The
[implemented codec package](../../mgpusim/benchmarks/compfetch/README.md) supplies
twelve compression/decompression pairs, a common chunk ABI, actual compiled
GCN instructions, and functional/timing validation. Start there for the proposed
adaptive compression-aware prefetching framework. Compression runs on the source
GPU and decompression on the consumer GPU in the intended future pipeline;
profiling, adaptive selection, prefetching, migration, and overlap scheduling are
not yet implemented. The present kernels are sequential within a chunk and
parallel across chunks, with explicitly documented codec profiles.

The controller-side model below is an alternative architectural experiment,
not the implementation or cost model of those software kernels.

Choose what is compressed: inter-GPU traffic, device-memory storage, cache capacity, or checkpoint/trace files. Those are different mechanisms.

**A manageable first model:** controller-side logical compression. Preserve logical uncompressed bytes in backing storage. Track per-line encoded length; charge codec latency, bounded codec initiation throughput, metadata access, and memory-transfer cost. This can study timing/traffic effects but does **not** model capacity gain or physical relocation.

For true compressed storage, define allocation, line relocation, metadata locations, partial-write read/modify/recompress, fragmentation, overflow, dirty eviction, and migration. A line-sized masked store is not a full overwrite. Compression must merge unchanged bytes before measuring/encoding the new line.

In the current GPU, DMA and PMC access controllers directly, while RDMA terminates at remote L2. A compressor added only to the local L2 bottom path may miss DMA/PMC traffic. Either insert at each controller top and retarget all clients, or explicitly state exclusions and validate them.

Inter-GPU compression fits near RDMA/network endpoints. Preserve logical response length while modeling encoded wire bytes; make requests and responses decode correctly. Changing `TrafficBytes` affects a packetizing endpoint but not an internal direct connection's byte service. RDMA response builders also recompute traffic size, so metadata must survive cloning.

A real codec executed by Go adds host CPU cost; it does not automatically add simulated hardware latency. Explicitly model latency and initiation width independently of host implementation speed.

## 7.9 Coherence research

Specify protocol invariants before adding messages: single-writer ownership or timestamp rules, valid readers, dirty owner location, ordering, and transient states. Define what happens when a read/write races with eviction, migration, invalidation, or a pending grant.

Likely changes span cache directory/state, new control/message protocol, remote controllers, and platform wiring. Add small litmus workloads with known expected outcomes. Validate data and legal state transitions under simultaneous accesses and capacity pressure. A performance run with disjoint buffers does not exercise coherence.

## 7.10 A new transparent forwarding component

Start with a pass-through component, then add modeled costs. Embed `sim.TickingComponent`, create and expose `Top`/`Bottom` ports, retain bounded transactions, and implement tick processing using the local v3 APIs.

The component should retain: original request ID/source, downstream request ID, address/size/data/mask, pending stage, ready time or cycles, response, and any control epoch. An epoch can reject old responses after reset if the protocol permits cancellation; it is not a substitute for draining when writes must complete.

Conceptual request/response algorithm:

```text
admit upstream request only if internal capacity is available
clone -> assign downstream ID -> retain original association
wait modeled service -> send downstream, retry if blocked
match downstream response -> restore original correlation
wait modeled return service -> send upstream, retry if blocked
free transaction only after successful completion/defined cancellation
```

Wire all destinations through the new boundary and update low-module finders. Register it for monitoring/tracing/reporting. Prove it is active by observing a known request and nonzero counters. A compiled but unconnected component changes nothing.

## 7.11 New instruction or workload

For an unsupported instruction, locate its format/opcode decoding in [insts](../../mgpusim/insts), functional behavior in [emu](../../mgpusim/emu), operand staging/commit in timing CU, and timing-unit routing/latency. Test active masks, widths, flags, special registers, edge numeric behavior, and required memory semantics.

For a new benchmark, follow current FIR's host interface and embedded binary loading. A conceptual host flow is:

```text
load named compatible HSACO kernel
create context and choose GPU
allocate memory -> populate input -> copy to device
build ABI-correct argument struct
enqueue kernel(s) on queue(s) -> drain
copy output -> compare to independent CPU reference
```

The local tutorial's legacy command is `clang-ocl -mcpu=gfx803 kernels.cl -o kernels.hsaco`. Treat this as a historical compiler recipe requiring a compatible ROCm/ABI environment, not a guarantee that a current ROCm installation emits a supported binary. Existing code objects are a stable starting point; record compiler/target/flags/hash when regenerating them.

## 7.12 Implementation sequence that preserves interpretability

1. Save a verified baseline with sources and metrics.
2. Add policy configuration, instrumentation, and an effective-config record.
3. Add a behaviorally equivalent/pass-through path and verify again.
4. Add one mechanism and its explicit costs.
5. Exercise correctness and backpressure/control cases.
6. Run a small mechanism-specific performance test with a predicted outcome.
7. Add representative workloads, ablations, and sensitivity sweeps.

If the predicted microbenchmark response does not appear, investigate wiring/parameter propagation before collecting a large results suite.
