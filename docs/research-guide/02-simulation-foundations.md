# 2. How simulation advances

[Guide index](README.md) · Previous: [Setup](01-versions-and-setup.md) · Next: [Workload execution](03-workload-execution.md)

This chapter uses **Akita v3**, now supplied by the local `akita/` checkout through MGPUSim's replacement directive. Chapter 6 explains component construction in the same API generation.

## 2.1 Three kinds of time

**Host wall time** is the seconds your computer spends running Go. **Simulated time** is the hardware timeline represented by events. **Component cycles** are clock periods of a particular modeled component.

Akita v3 uses `sim.VTimeInSec`, a `float64` measured in seconds. At 1 GHz, a cycle is `1e-9` simulated seconds. At 500 MHz, a cycle is `2e-9` simulated seconds. A seven-cycle HBM timing parameter therefore belongs to the HBM clock; it is not seven CU cycles.

If a run simulates 100 microseconds but takes 20 seconds on the host, an architectural optimization is assessed against the 100 microseconds. A faster event engine reduces the 20 seconds. Do not substitute one measurement for the other.

## 2.2 Discrete-event execution

The engine owns a time-ordered event queue. An event carries a scheduled time and a handler. The serial engine repeatedly chooses the next event, sets current time to that event's time, and invokes its handler. Events may schedule more events. Empty intervals require no per-cycle loop over the whole system.

```text
time 0 ns:     request queued
time 1 ns:     controller tick accepts request
time 2–9 ns:   modeled internal work / waiting
time 10 ns:    response becomes eligible
time 11 ns:    requester consumes response
```

This is an illustrative timeline, not the measured latency of a particular cache. Latency emerges from all visited queues, clock boundaries, pipelines, services, and response paths.

Scheduling an event earlier than current simulated time is invalid. v3 events hold a live handler reference. Same-time primary events precede same-time secondary events; the direct connection uses secondary ticking. Do not design a protocol whose correctness relies on an arbitrary tie order between unrelated primary events.

Run the [v3 event example](examples/event-v3/main.go) from `mgpusim/`:

```bash
go run ../docs/research-guide/examples/event-v3/main.go
```

It schedules events in reverse chronological insertion order and demonstrates execution in time order. Its printed nanoseconds are converted from v3 seconds.

## 2.3 Smart ticking

A typical v3 component embeds `*sim.TickingComponent` and implements:

```go
Tick(now sim.VTimeInSec) bool
```

The base handler calls `Tick`. A `true` result schedules another tick on the next clock boundary. Incoming-message and port-free notifications also wake the component. An idle or externally blocked component can stop receiving ticks until useful activity arrives.

The Boolean is part of the liveness contract. Suppose your model stores an internal countdown and returns false while waiting for it. If no future event or notification exists, the component sleeps forever and the countdown never reaches zero. You must either keep ticking while advancing internal state, or explicitly schedule a wakeup at completion. Conversely, returning true forever while doing no work forces useless events and can prevent completion.

A robust tick routine distinguishes:

- work completed or a pipeline/countdown advanced;
- internal future work that must arrange its own next wakeup;
- blocked output that will receive a capacity notification;
- genuine idle state with no outstanding work.

## 2.4 A component is a state machine

A component contains configuration, mutable state, ports, and transition logic. Examples include a CU, TLB, cache, RDMA engine, and memory controller. Each tick consumes eligible input, advances internal operations, and tries to send output.

Some CU subunits are **not independent event components**: `ComputeUnit.runPipeline` calls their `Run(now)` methods. Adding a goroutine to emulate a hardware execution unit is usually wrong. Modeled concurrency belongs in queues and events; Go concurrency belongs to simulator execution infrastructure.

The order of stage calls matters. The CU generally advances execution units before decoders and scheduling. Reordering methods can create same-cycle shortcuts even if every nominal latency remains unchanged. Read the actual tick order when adding a pipeline stage.

## 2.5 Messages, ports, and connections

A v3 message implements `Meta() *sim.MsgMeta`. Metadata contains a string ID, source and destination `sim.Port` references, send/receive time, traffic class, and traffic bytes. Memory responses expose their request correlation through `GetRspTo()`; that field is not in v3 `MsgMeta`.

A port is a component boundary and incoming buffer. A connection accepts outgoing messages, buffers/routes them, and delivers them to destination ports. Wiring also establishes which ports can communicate. Setting a request destination without plugging the relevant ports into the connection is insufficient.

Port operations you will see:

- `Peek()` observes the incoming head without consuming it.
- `Retrieve(now)` consumes that head and can notify the sender that space is available.
- `Send(msg)` attempts an outgoing send and returns `*sim.SendError` on backpressure.
- `CanSend()` inspects outgoing availability; it is not a reservation.

For a forwarding component, retain the input until the downstream send succeeds or you have safely admitted it into bounded internal storage. Never consume a request, attempt a send, and lose the transaction when sending fails.

Conceptual v3 forwarding pattern:

```go
req := input.Peek()
if req == nil { return false }
forwarded := buildForwardedRequest(req, now)
if err := output.Send(forwarded); err != nil { return false }
input.Retrieve(now)
rememberOriginalAndForwardedIDs(req, forwarded)
return true
```

This omits internal queue limits and retry storage. A real model should retain one pending forwarded request rather than repeatedly rebuilding IDs on each retry, unless that behavior is intentional.

## 2.6 Backpressure creates modeled contention

Finite port buffers, queue limits, MSHRs, and occupied execution units all prevent progress. The resulting waiting time is part of your performance model. Infinite queues or immediate functional calls can erase the bottleneck your paper intends to study.

For each queue, specify capacity, admission rule, service width, arbitration, completion rule, and wakeup source. For example: an encoder might accept two lines per cycle, hold eight transactions, take six cycles of latency, and block admission when all eight entries are occupied. Latency and throughput are different parameters.

## 2.7 Direct connections versus timed networks

v3 `sim.DirectConnection` delivers through buffered forwarding with clock/event ordering but no per-byte link serialization. Its forwarding loop does not charge more time for a 4 KiB message than a small message solely because of `TrafficBytes`.

Network endpoints can split a message into flits using `TrafficBytes`. Switch pipelines, queues, routing, and link settings then determine delivery. This stock MGPUSim uses direct connections within a GPU and a PCIe connector across devices.

**A connector's parameter name is not proof of effective bandwidth.** In the selected v3 PCIe implementation, `WithBandwidth` computes fields on `pcie.Connector`, but source inspection did not find those fields propagated to the underlying generic connector. Chapter 8 explains how to calibrate effective behavior before a bandwidth study.

## 2.8 Functional data versus timing state

The simulator must both produce correct bytes and charge time. `mem.Storage` provides functional backing bytes. A cache or controller determines when an operation reaches those bytes and when a response can be sent.

Calling `Storage.Read` directly may retrieve correct data but bypass translation, caches, remote routing, bandwidth, and service latency. The `-magic-memory-copy` path intentionally bypasses modeled copy traffic. Use it only when that approximation matches the experiment.

## 2.9 Parallel simulation is a host optimization

`-parallel` selects a parallel event engine. It does not mean multiple simulated GPUs; `-gpus` controls selected devices. A serial engine can model many simultaneously active GPUs.

Preserve component-local ownership and communicate through ports. Avoid unsynchronized global state, iteration-dependent routing, and host-time-based random decisions. First establish a serial baseline; then compare correctness and metrics with parallel execution for your workload and changes. Matching engine intent does not eliminate the need to check reproducibility.
