# 5. Multi-GPU execution and memory

[Guide index](README.md) · Previous: [Architecture](04-gpu-architecture.md) · Next: [Local Akita v3](06-akita-framework.md)

## 5.1 Four independent decisions

A multi-GPU experiment must specify:

1. **Work placement:** which GPU executes each part of the computation?
2. **Data placement:** which device owns each physical page?
3. **Communication:** remote load/store, explicit copy, collective, or migration?
4. **Consistency/synchronization:** when are updates visible and what ordering is required?

Selecting multiple GPU IDs only addresses device selection. It does not automatically answer the other three questions.

## 5.2 Explicit multi-GPU benchmarks

With `-gpus 1,2`, [FIR](../../mgpusim/benchmarks/heteromark/fir/fir.go) constructs per-GPU command queues, replicates filter coefficients, distributes input/output allocations, and divides work-item ranges with hidden global offsets. The host wrapper defines the parallel algorithm.

This is useful for studying application-controlled partitioning. Change the benchmark's work split to test uneven partitioning or overlap. Change data distribution separately to test remote traffic. If both change simultaneously, you cannot attribute a speedup to one mechanism.

For irregular dimensions, handle remainders explicitly. The supplied FIR wrapper divides length by device count; use divisible problem sizes for its baseline, and implement/verify tail coverage if extending it.

## 5.3 A unified logical GPU is different

`-unified-gpus 1,2` creates a logical device spanning physical GPUs and sets the benchmark's selection to that device. It cannot coexist with `-gpus`.

Inspect [driver/api.go](../../mgpusim/driver/api.go), [driver/kernel.go](../../mgpusim/driver/kernel.go), and `processUnifiedMultiGPULaunchKernelCommand`/`distributeWGToGPUs` in [driver.go](../../mgpusim/driver/driver.go). The driver prepares launches for member GPUs and uses work-group filters for assigned ranges. The distribution derives work-groups-per-CU with ceiling division, so small grids can be heavily concentrated on early GPUs; it is not automatically perfect equal balancing.

This is the right starting point for an inter-GPU launch scheduler. It is distinct from the CP's policy for selecting CUs inside one GPU. Check metric filtering too: the runner's driver kernel-time tracer matches ordinary `LaunchKernelCommand`; a unified launch has a different command type. Do not assume that metric covers unified launches without verifying or extending its filter.

## 5.4 Unified memory is a separate option

`-use-unified-memory` asks the benchmark to use unified allocations. `-unified-gpus` defines a logical execution device. Either concept can exist without the other.

Unified allocations interact with migration handling in the MMU and driver. The presence of unified addressing does not establish transparent cache coherence, zero-cost page movement, or correct fine-grained shared-write behavior for arbitrary kernels. Validate the access patterns your research needs.

## 5.5 Allocation and distribution

[driver/internal/memoryallocator.go](../../mgpusim/driver/internal/memoryallocator.go) manages address allocation/remapping and page-table entries. [driver/internal/devicebuddymemstate.go](../../mgpusim/driver/internal/devicebuddymemstate.go) provides device physical allocation structures. [driver/distributor.go](../../mgpusim/driver/distributor.go) remaps a page-aligned virtual region across GPUs.

`Distribute` is a placement operation. It should not be treated as a timed runtime page migration. Use it during initialization before populating data unless you deliberately define and implement data movement/invalidation for a populated region.

The current distributor assigns contiguous page chunks. Its remainder handling gives extra pages to `lastAllocatedGPU`; it is not a generic round-robin page policy. When pages are fewer than devices, this behavior can keep placement on the first selected GPU. Read the algorithm and count actual page owners for each problem size.

Physical locality operates at page granularity for distribution and line/transaction granularity for access. A small workload that fits in a few pages can fail to exercise a supposedly distributed layout.

## 5.6 Remote accesses through RDMA

```mermaid
sequenceDiagram
    participant A as GPU A L1
    participant RA as GPU A RDMA
    participant N as PCIe-style network
    participant RB as GPU B RDMA
    participant B as GPU B L2/HBM
    A->>RA: Request for nonlocal physical address
    RA->>N: Clone request with remote ID
    N->>RB: Deliver
    RB->>B: Clone request for local hierarchy
    B-->>RB: Response to local clone
    RB-->>N: Response to remote clone
    N-->>RA: Deliver
    RA-->>A: Response to original request
```

[timing/rdma/comp.go](../../mgpusim/timing/rdma/comp.go) exposes `ToL1`, `ToL2`, `ToOutside`, and `CtrlPort`. It retains separate transaction lists for inside-out and outside-in traffic. Every forwarding boundary changes IDs/routing and retains a mapping back to the original requester.

RDMA is a memory-request proxy here; it is not a full software verbs, reliable transport, or modern NIC model. If your idea requires packet retry, ordering domains, atomics, credits, QoS, or NIC offload, explicitly model the relevant mechanisms.

An extension must audit cloning: the current request clone builders copy address/size/data/mask, but do not visibly preserve every possible request field such as PID and `Info`. Any added priority, prefetch origin, compression metadata, or tenant field must survive **all** forwarding layers where it is needed. A field added to the original request is ineffective if an intermediate clone drops it.

## 5.7 Migration is a distributed control operation

The driver holds migration state and acknowledgement counts. The broad sequence in [driver/driver.go](../../mgpusim/driver/driver.go) is:

1. Accept an MMU migration request.
2. Ask GPUs to drain RDMA; wait for drain acknowledgements.
3. Send shootdown commands to relevant accessing GPUs.
4. CP coordinates CU/translator/cache/TLB flush and pause actions.
5. Prepare new page mappings and send migration commands to CP/PMC.
6. PMC transfers page content through remote PMC and local memory ports.
7. Wait for page-transfer completion; prepare GPU restart and MMU response.
8. Process GPU/RDMA restart acknowledgements and clear migration state.

This list explains responsibilities; use the code's actual acknowledgement ordering when changing the protocol. The MMU response and restart preparation are not necessarily a single atomic event.

[timing/pagemigrationcontroller/pmc.go](../../mgpusim/timing/pagemigrationcontroller/pmc.go) implements the transfer side. [timing/cp/commandprocessor.go](../../mgpusim/timing/cp/commandprocessor.go) orchestrates local control. [protocol/driverprotocol.go](../../mgpusim/protocol/driverprotocol.go) defines cross-layer messages.

Changing a page's PAddr alone is not migration. Dirty data must be made available, inflight operations reconciled, cached translations invalidated, new mappings installed, and blocked requesters resumed safely.

## 5.8 Coherence and shared writes

The stock assembly has private caches, an L2 hierarchy per GPU, remote accesses, and flush/shootdown coordination. It does not wire a directory-based inter-GPU cache-coherence protocol into the default builder. Shared backing storage cannot itself make cached copies coherent.

For a coherence paper, define line ownership/sharer state, invalidation/update messages, transient states, races, memory ordering, and interactions with migration and host copies. Test two GPUs accessing the same line with deliberate overlapping writes/reads. Disjoint-output FIR passing is not evidence that arbitrary shared-write synchronization is supported.

## 5.9 Collectives

[benchmarks/mccl](../../mgpusim/benchmarks/mccl) includes communicator, broadcast, and ring all-reduce code. The all-reduce implementation is documented as **average**, not necessarily sum, and uses push/reduction kernels plus queue drains between phases. This host/kernel structure determines overlap and synchronization cost.

A collective scheduling project may begin here, but NCCL/RCCL API equivalence or network-fabric fidelity should not be assumed. State reduction semantics, chunk size, buffer size, number of GPUs, topology, and synchronization points. Tail chunks and sizes smaller than GPU count deserve specific correctness tests.

## 5.10 Which boundary to modify

- Application partitioning: benchmark host wrapper and per-GPU queues.
- Logical multi-GPU scheduling: driver unified launch/distribution.
- Intra-GPU work-group scheduling: CP dispatching/resource pool.
- Page placement: allocator and distributor; observe page table ownership.
- Migration policy: MMU decision logic plus driver/CP/PMC protocol.
- Remote arbitration/traffic reduction: RDMA and network endpoints.
- Fabric topology: platform PCIe construction and network connector.
- Coherence: new protocol/controllers plus caches and control paths.

For any proposed mechanism, trace one complete request and one complete response through the affected boundary before implementing it.
