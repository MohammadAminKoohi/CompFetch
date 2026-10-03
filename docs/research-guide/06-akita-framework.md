# 6. The local Akita v3 framework

[Guide index](README.md) · Previous: [Multi-GPU](05-multigpu.md) · Next: [Implementing research](07-implementing-research.md)

Both local repositories now use compatible v3 APIs: MGPUSim is at `v3.0.0`; Akita is at `v3.0.0-alpha.31`, commit `64e340f27afa0b8155eb01dbed38c3c451fdb170`. MGPUSim's `replace github.com/sarchlab/akita/v3 => ../akita` makes the code in this directory its active dependency. Both module files declare Go 1.20.

## 6.1 Package responsibilities

- [sim](../../akita/sim): floating-point simulated seconds, events, clocks, serial/parallel engines, ticking components, messages, ports, buffers, direct connections, names, and hooks.
- [pipelining](../../akita/pipelining): bounded staged execution models used by caches/CUs.
- [mem/mem](../../akita/mem/mem): backing storage, read/write/control protocols, physical-address converters, low-module finders.
- [mem/cache](../../akita/mem/cache): directory, MSHR, victim selection, and cache control contracts. Separate subpackages implement write-around, write-through, write-evict, and writeback.
- [mem/dram](../../akita/mem/dram): command-level DRAM controller, internal queues, address mapping, transactions, channel/bank organization and timing.
- [mem/vm](../../akita/mem/vm): page table and translation/migration protocols, translators, TLBs, and MMU.
- [noc](../../akita/noc): traffic/flit abstractions, endpoints, switches, arbitration, routing and topology connectors, including PCIe, mesh, and NVLink-style assembly.
- [tracing](../../akita/tracing): task/request start, step, end, counters, latency/busy-time measurement, database/CSV backends.
- [analysis](../../akita/analysis): sampled performance/buffer/port analysis.
- [monitoring](../../akita/monitoring): live inspection, engine control, and HTTP monitoring frontend.
- [daisen](../../akita/daisen): post-simulation trace visualization server and frontend.

Use [the source atlas](11-akita-source-atlas.md) for each package's files and declarations, and [the active component map](12-active-akita-v3-map.md) for the main execution path.

## 6.2 Component construction

A v3 component generally embeds `*sim.TickingComponent`, holds configuration/runtime fields, creates named ports, and implements `Tick(now sim.VTimeInSec) bool`. Some use the base by value; follow the actual constructor.

[sim/component.go](../../akita/sim/component.go) defines the component interface and base. [sim/ticker.go](../../akita/sim/ticker.go) implements wakeup on messages/free ports and tick rescheduling. There is no generic Spec/State/Resources framework or simulation inventory API in this selected version. Keeping configuration and runtime state conceptually separate remains useful, but it is your model's design rather than a v5 type contract.

Read [mem/idealmemcontroller/builder.go](../../akita/mem/idealmemcontroller/builder.go) and [comp.go](../../akita/mem/idealmemcontroller/comp.go) as a small concrete example:

```go
controller := idealmemcontroller.MakeBuilder().
    WithEngine(engine).
    WithFreq(1 * sim.GHz).
    WithLatency(100).
    WithWidth(1).
    WithStorage(storage).
    Build("Memory")
top := controller.GetPortByName("Top")
```

This is a construction fragment; imports, engine/storage creation, requester, wiring, and engine execution belong to surrounding setup. The controller creates its own Top port and registers it in its port owner. It does not require external v5 `AssignPort` calls.

## 6.3 Ports and wiring

[sim/port.go](../../akita/sim/port.go) implements buffered ports. `sim.NewLimitNumMsgPort(owner, capacity, name)` creates one; `owner.AddPort(logicalName, port)` exposes it. A connection is plugged into port objects.

```go
connection := sim.NewDirectConnection("MemoryConnection", engine, 1*sim.GHz)
connection.PlugIn(requesterPort, 8)
connection.PlugIn(controller.GetPortByName("Top"), 8)
```

The `PlugIn` size is source-side connection buffering; incoming port capacity is a separate setting. Both affect backpressure. A destination must be connected, and `Src`/`Dst` must be actual valid port objects.

`Send` returns a send error when capacity prevents acceptance. Retain pending requests/responses and retry. `Peek` observes input; `Retrieve(now)` consumes it and propagates free-space notifications. A `CanSend` check is not a reservation, so still handle the send result.

## 6.4 Request/response protocols

[mem/mem/protocol.go](../../akita/mem/mem/protocol.go) defines `ReadReq`, `WriteReq`, `DataReadyRsp`, and `WriteDoneRsp`. Builders allocate string IDs from the v3 generator and set traffic-byte estimates.

```go
request := mem.ReadReqBuilder{}.
    WithSendTime(now).
    WithSrc(requesterPort).
    WithDst(controller.GetPortByName("Top")).
    WithAddress(address).
    WithByteSize(64).
    Build()
```

Responses correlate through their `RespondTo`/`GetRspTo`, not a generic `MsgMeta.RspTo` field. A proxy allocating a fresh downstream request ID must retain the upstream association. Copy PID, byte size, masks, origin/priority fields, and all required extension metadata across clones.

Memory and VM protocols live in separate packages. They are ordinary Go message/interface types, not v5 registered protocol-role definitions. Add handling wherever a new message type is parsed; unsupported types can panic.

## 6.5 Runtime state and events

Queues, pending operations, counters, masks, and arbitration state usually reside on component/subunit structs. Events hold live handler references. State transitions must remain local to the handler/component, with other components contacted through messages.

Use `sim.VTimeInSec` for simulated seconds and `Freq.NextTick`/cycle conversion for boundaries. Long-latency work must schedule its own future event or keep its countdown advancing; do not let a component return false with no future wakeup while it owns pending internal work.

The [event example](examples/event-v3/main.go) runs from either module:

```bash
# From akita/ or mgpusim/:
go run ../docs/research-guide/examples/event-v3/main.go
```

It prints one and three nanoseconds in time order. No GPU, HTTP server, or trace database is required.

## 6.6 Memory models

- [writearound](../../akita/mem/cache/writearound) is the baseline L1V policy.
- [writethrough](../../akita/mem/cache/writethrough) is used for scalar/instruction L1 caches.
- [writeback](../../akita/mem/cache/writeback) implements the L2 miss/fetch/dirty-eviction pipeline.
- [writeevict](../../akita/mem/cache/writeevict) is an available separate policy; availability does not mean default platform selection.
- [idealmemcontroller](../../akita/mem/idealmemcontroller) models simpler fixed-latency storage service for emulation or isolated experiments.
- [dram](../../akita/mem/dram) supplies the stock timing GPU's HBM controller model.
- [addresstranslator](../../akita/mem/vm/addresstranslator), [tlb](../../akita/mem/vm/tlb), and [mmu](../../akita/mem/vm/mmu) form the selected translation hierarchy.

This version has no local v5 `simplebankedmemory`, `gmmu`, `mmuCache`, unified `writethroughcache`, or redesigned DRAM preset/oracle packages. A paper needing those features must implement them for this baseline or deliberately migrate the complete simulator stack.

## 6.7 Network models

[noc/networking/switching](../../akita/noc/networking/switching) contains endpoint/switch behavior. [networkconnector](../../akita/noc/networking/networkconnector) assembles topology and routes. [pcie](../../akita/noc/networking/pcie) is the stock platform's wrapper; [nvlink](../../akita/noc/networking/nvlink) is available for alternate fabric experiments.

Direct connections do not serialize traffic by byte count. Endpoints packetize messages using `TrafficBytes`. Inspect effective flit size, admission width, route, queue capacity, and switch latency before claiming a bandwidth/topology model. The selected PCIe bandwidth propagation concern described in chapter 8 still applies to these exact sources.

## 6.8 Tracing and visualization

Attach tracers with `tracing.CollectTrace` to named hookable components. Instrument task/request lifecycles and steps at the behavior boundaries. [sim/hook.go](../../akita/sim/hook.go) supplies the hook interface; [tracing/api.go](../../akita/tracing/api.go) supplies task/request helpers.

The stock runner attaches counts/latency/busy tracers and optionally DB/CSV visualization. Daisen is the matching local visualizer; consult [its README](../../akita/daisen/README.md) for build and trace-file arguments. Monitor APIs are documented in [monitoring/api.md](../../akita/monitoring/api.md). Full trace collection can substantially increase host runtime and output volume.

## 6.9 Checkpointing and version boundaries

This v3 checkout does not contain the v5 serializable component/checkpoint framework. Do not assume a generic save/rebuild/restore API exists here. A checkpoint feature would need explicit capture/reconstruction of engine events, live references, components, storage, mappings, queues, IDs, and workload/driver state, followed by uninterrupted-versus-restored comparison.

Both source trees are tracked in this project's root Git repository. Before implementation, create a development branch at the root, and record the baseline upstream commits plus your patch. Local replacement means your Akita source changes affect MGPUSim immediately after rebuilding; it also means a tag in `require` alone no longer guarantees unchanged dependency source.

## 6.10 Local learning references

Read [event_system.md](../../akita/doc/event_system.md), [component_system.md](../../akita/doc/component_system.md), [connection_system.md](../../akita/doc/connection_system.md), [hook_system.md](../../akita/doc/hook_system.md), and [testing.md](../../akita/doc/testing.md) alongside implementation. Some older documents retain pre-v3 import paths; use `github.com/sarchlab/akita/v3/...` from the actual module.
