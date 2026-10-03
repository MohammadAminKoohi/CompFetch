# 12. The Akita v3 code actually linked into MGPUSim

[Guide index](README.md)

This chapter maps the **local Akita v3.0.0-alpha.31 dependency** used by MGPUSim v3. The [Akita source atlas](11-akita-source-atlas.md) inventories all files in that same checkout.

## Locate the dependency

From `mgpusim/`:

```bash
go list -m -f '{{.Dir}}' github.com/sarchlab/akita/v3
go list -deps -f '{{.ImportPath}} {{.Dir}}' ./samples/fir
```

The first result is the root directory for all relative paths below. The second identifies packages compiled into the sample, including both timing and emulation implementations. **Compiled dependency reachability is not proof of runtime use**; the runner's selected mode decides which platform is constructed.

The [versioned Go package reference](https://pkg.go.dev/github.com/sarchlab/akita/v3@v3.0.0-alpha.31) is an external entry point. Read the resolved local sources for exact implementation. The sibling `akita/` is the writable matching source tree; create a branch in this project's root repository and edit it directly.

## Engine and communication: `sim/`

- `event.go`: floating-point seconds, event/handler interfaces, live handler references, primary/secondary classification.
- `eventqueue.go`: priority queue and same-time ordering implementation.
- `serialengine.go`: schedule/run/pause/current time, event hooks, end handlers. This snapshot discards the handler's returned error inside its run loop; do not assume all handler errors propagate to `Run`.
- `parallelengine.go`: host parallel event execution infrastructure; preserve component ownership and validate reproducibility.
- `freq.go`: Hz/cycle conversion and tick-boundary alignment.
- `ticker.go`: tick events, scheduler, ticking base, wakeup on received messages and free ports.
- `component.go`, `portowner.go`, `domain.go`: named component/port inventory and grouping boundaries.
- `msg.go`: string message IDs, port references, send/receive times, traffic size/class, response interface.
- `port.go`: incoming buffers, receive notification, send error propagation, retrieval/free-space notification.
- `connection.go`, `directconnection.go`: communication interface and no-byte-serialization buffered direct forwarding.
- `buffer.go`, `bufferedsender.go`: bounded buffering and retained outgoing work; useful for correct retries.
- `idgenerator.go`, naming/hook/logger files: ID generation, entity names, observation and debug logs.

These files establish the contracts a new v3 component must follow. The `sim` package supplies all of these v3 APIs.

## Pipelines: `pipelining/`

Provides multi-stage pipeline models used by CUs and caches. Read constructors/builders and stage advancement before altering depth or width. A CU transaction pipeline of 60 stages is a modeled timing element even though the Go operation creating the transaction is immediate.

## Shared memory/protocol helpers: `mem/mem/`

- `protocol.go`: `AccessReq`, `ReadReq`, `WriteReq`, `DataReadyRsp`, `WriteDoneRsp`, builders, control messages, and traffic-byte accounting.
- Storage implementation: backing byte reads/writes, independent of request timing.
- Low-module finder implementations: single, interleaved, banked, and address-range-aware routing to ports.
- Address converter implementations: controller/cache indexing conversion, separate from virtual translation.

In this version a read request's default modeled traffic overhead is 12 bytes, write traffic is data length plus 12, data response traffic is data length plus four, and write acknowledgement traffic is four. Those are software-model constants, not a full PCIe packet overhead specification.

## Common cache helpers: `mem/cache/`

Directory/tag/block metadata, MSHR structures, cache control/flush interfaces, and shared utilities. The directory represents cache line residency/locking/replacement, not automatically coherence ownership across GPUs.

## Vector/scalar/instruction L1: `mem/cache/writearound/` and `writethrough/`

These packages build the selected L1 cache policies. Read each builder plus component, directory, bank, fill/response, and control code. The default GPU selects write-around for L1V and write-through for L1S/L1I.

Observe hits/misses, MSHR admission/merge, masked writes, allocation policy, lower-level forwarding, and flush behavior. Edit the matching local cache package for an L1 prefetch/replacement experiment.

## L2: `mem/cache/writeback/`

- `builder.go`: effective cache parameters, buffers, and stage construction.
- `writebackcache.go`: top-level component, tick/control behavior, state.
- `transaction.go`: internal transaction metadata and stage ownership.
- `topparser.go`: upper request admission/transaction creation.
- `directorystage.go`: resident/miss/MSHR lookup, victim choice, line locking, next-stage selection.
- `bankstage.go`: cache data access and fill/eviction stages, response creation.
- `mshrstage.go`: completion/replay of pending miss-associated requests.
- `writebufferstage.go`: lower-level fetch/eviction requests, pending writes, response matching, merge behavior.
- `flusher.go`: drain/flush/invalidate/pause/restart sequence.
- `util.go` and `readme.md`: helpers and the documented transaction lifecycle.

A read miss with dirty victim may visit bank -> write buffer -> bank -> MSHR replay. Reducing that to a single fixed miss penalty loses queueing and eviction competition. The module's README is useful for the lifecycle but the Go code establishes actual transitions.

## DRAM: `mem/dram/`

- `builder.go`: HBM/other protocol configuration, organization, queues, timing, storage injection.
- `memcontroller.go`: parse top, split/address conversion, channel/queue advancement, command issue, completion/response.
- `internal/addressmapping/`: physical/internal address -> channel/rank/bank/row/column.
- `internal/signal/`: transaction, subtransaction, and command records.
- `internal/trans/`: request splitting, FCFS subtransaction queue, close-page command creation, scheduler interfaces.
- `internal/cmdq/`: command queue interface/implementation and eligibility.
- `internal/org/`: bank/channel organization, state transitions, and timing constraints.

For a DRAM scheduler, locate the decision interface and downstream command constraints. For a new address map, prove storage bytes and bank selection remain consistent. This selected version has no newer DRAM preset/oracle-validation suite; validate controller behavior for your intended assumptions.

## Functional platform memory: `mem/idealmemcontroller/`

Simpler storage service used by emulation assembly. Its presence among FIR dependencies does not mean timing HBM requests use it. Follow `buildTimingPlatform` versus `buildEmuPlatform`.

## Virtual memory: `mem/vm/`

Page/PID types, page-table implementation, translation/migration messages. The page table is functional mapping state; timing components decide how much time querying it costs.

- `addresstranslator/`: virtual request forwarding, translation lookup, physical request construction and response/control tracking.
- `tlb/`: translation cache component and builder, hit/miss/merge behavior, invalidation/restart.
- `tlb/internal/`: translation set/replacement helpers.
- `mmu/mmu.go`: page walks/countdowns, translation completion, page ownership/migration condition, migration queue, driver service request.
- `mmu/builder.go`: page size, page table, page-walking latency, and concurrency parameters.

The shared MMU's migration decision and the driver's migration protocol are separate responsibilities. A fixed page-walking latency should not be described as a full memory-traffic page-table walk unless those accesses are explicitly modeled.

## Network: `noc/`

- `noc/messaging/`: network messages/flits and communication abstractions.
- `networking/arbitration/`: selection among competing network requests/outputs.
- `networking/routing/`: route-table lookup and construction support.
- `networking/switching/endpoint.go`: message-to-flit splitting based on `TrafficBytes`, incoming reassembly, sender/receiver service and buffers.
- Other `networking/switching/` files: switches, ports, pipelines, route/forward/send behavior.
- `networking/networkconnector/connector.go`: endpoint/switch/link construction, generic flit-size defaults, topology registration.
- `networking/networkconnector/` routing/Floyd-Warshall files: route establishment.
- `networking/pcie/pcie.go`: PCIe wrapper, nominal version/width/bandwidth, switch latency, root/device assembly.

**Observed implementation concern:** the v3 PCIe wrapper stores `bandwidth`/`flitByteSize` after `WithVersion` or `WithBandwidth`, while the underlying connector uses its own `flitSize` when creating endpoints. Inspection found no propagation from those wrapper fields. Calibrate/fix this path before claiming a physical PCIe bandwidth sweep; a network can be timed and congested while a named parameter is ineffective.

## Instrumentation and tools

- `tracing/`: task start/step/end, request lifecycle, filters, latency/count/busy tracers, SQLite/MySQL/CSV output. Task-type predicates determine the measured population.
- `mem/trace/`: memory tracing support.
- `analysis/`: sampled performance/buffer analysis support wired optionally by the runner.
- `monitoring/`: component/engine registration, live HTTP server/control, state/buffer inspection and profiling.
- `monitoring/web/`: embedded monitor frontend assets.

Source comments/metric names do not substitute for checking the start/end events and filters. Live monitor and trace visualization are debugging tools; turning them on does not add a hardware feature to the model.

## A compact source-reading route

`sim/ticker.go` -> `sim/port.go` -> `sim/directconnection.go` -> `mem/mem/protocol.go` -> selected L1 -> L2 stages -> `vm/addresstranslator`/`tlb`/`mmu` -> DRAM controller/internal queues -> network endpoint/switch/connector -> tracing filters.

Read the corresponding MGPUSim builder alongside each dependency component so you know whether its defaults were overridden and whether it is constructed at runtime.
