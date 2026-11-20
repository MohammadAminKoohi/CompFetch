# Phase 1 — memory-system feasibility audit

Date: 2026-10-29. Branch: LIBRA. Audited commit:
b3687632a033ed1e823cc1adde022b6e6600c930.

**Gate: PASS for a bounded, GPU-resident Tier-1 feasibility investigation.**
The essential owner, remote-access, and GPU-to-GPU copy paths exist and have
small, identifiable validation boundaries. This satisfies the first alternative
in the roadmap's P1 gate; it does **not** assert P2 correctness or approve repairs.
**Tier 2: NO-GO / BLOCKED on the current architecture.**
**Phase 2 is NOT STARTED and requires explicit user approval.**

The main C/D issues are present before any LIBRA policy is added:

| Issue | Classification | Consequence |
| --- | --- | --- |
| No timed CPU-resident first-touch migration endpoint | **C — major substrate change** | The stock unified allocator starts on GPU 1. CPU allocation bookkeeping is not a functioning CPU→GPU fault/migration path. |
| Shared MMU/page table, two-level TLB hierarchy | **C** | No per-GPU page-table miss/far-fault semantics, GPC/TPC hierarchy, L3, or multilevel walker model equivalent to the paper. |
| Capacity pressure and eviction | **C** for paper-equivalent oversubscription | Fixed physical ranges, panic on exhaustion, no eviction/fallback protocol, and unreclaimed source frames cannot support the paper's capacity experiment as-is. |
| Migration correctness under overlapping requests | **D — unverified**, with bounded repair candidates | Unit tests pass, but publication of a new mapping, invalidation, replay, and restart have not been validated together. |
| Exact timing repeatability | **D** cause; repeat check **FAIL** | Two identical baseline runs differed by 36 ns. Performance comparisons require diagnosis. |
| Paper page granularity and exact reproduction inputs/patches | **D** | Table III does not establish an unambiguous simulation-wide page size; a 64 KB TBNP block is not automatically a LIBRA translation page. Original architecture/baseline implementations are unavailable here. |

## Scope and evidence

Phase 0 passed; the current user request explicitly authorizes Phase 1 only.
The roadmap was read completely, along with current STATUS, the Phase 0 audit,
the four required research-guide chapters, and the source cited below. The local
paper is [LIBRA.pdf](../../LIBRA.pdf), especially Section II-A, Section IV-B/C,
and Section V/Table III (PDF page 9). Paper statements and simulator observations
are kept separate.

No simulator, dependency, kernel, benchmark, architecture setting, or baseline
source was edited. No branch switch, commit, GRIT import, new policy, or new
migration microbenchmark was performed. Source references are to the audited
LIBRA commit, not an imagined newer version. The GRIT reference remains
90b9a290e013678fc37f6df92d7e82c1af402ee4. A read-only diff of its VM, driver,
runner, RDMA and PMC directories against LIBRA is empty; its analytical model
does not supply a different migration substrate.

Evidence is [checks.json](../../results/libra/p01/checks.json),
[provenance.json](../../results/libra/p01/provenance.json), and
[commands.json](../../results/libra/p01/commands.json). Phase 0 evidence remains
unchanged in [audit/](../../results/libra/audit/).

Classification used throughout:

- **A:** existing behavior/configuration, available for focused validation.
- **B:** bounded extension or repair on existing components.
- **C:** substantial new architecture/protocol work; separate authorization needed.
- **D:** not established by available source/specification/tests.

A means a path exists, not that every concurrency case passed. B estimates below
are rough change-surface estimates, not approved edits or elapsed-time promises.
A row can separate an A primitive from a B integration and a C fidelity change.

## Actual request, response, and migration paths

1. **Origin and virtual request.** A vector load/store is coalesced and given the
   CU's source port and process ID in
   [vectormemoryunit.go:178](../../mgpusim/timing/cu/vectormemoryunit.go#L178).
   It goes through CU → L1V ROB → address translator → physical L1V cache.
   Scalar CUs share an L1S ROB/translator/cache within a shader array.
   Instruction fetch follows CU → shared L1I ROB → virtual L1I cache →
   translator. These distinct orderings are wired in
   [shaderarray.go:156](../../mgpusim/samples/runner/shaderarray.go#L156).
   Actual GPUs use IDs **1..N**; device 0 is CPU bookkeeping. A future test's
   conceptual GPU0/GPU1 must be explicitly mapped to simulator IDs 1/2.

2. **Translation and origin loss.** The translator aligns the virtual address,
   creates a new request with PID, aligned VA, and its GPU ID, and sends it to
   L1 TLB:
   [addresstranslator.go:122](../../akita/mem/vm/addresstranslator/addresstranslator.go#L122).
   Its “page ID” is a page-aligned byte address, not a numerical VPN index.
   All L1 TLBs feed a single GPU L2 TLB, which forwards misses to the shared MMU:
   [r9nanobuilder.go:361](../../mgpusim/samples/runner/r9nanobuilder.go#L361).
   TranslationReq contains no original CU/SM ID or access/prefetch kind:
   [protocol.go:9](../../akita/mem/vm/protocol.go#L9).
   Each TLB makes another request with its own source port:
   [tlb.go:196](../../akita/mem/vm/tlb/tlb.go#L196).
   GPU identity survives; original CU identity does not survive in the protocol.
   The ROB also drops generic Info during cloning:
   [rob.go:253](../../mgpusim/timing/rob/rob.go#L253).
   Tracing parent IDs offer offline ancestry, but are not an already available
   runtime per-SM metadata contract.

3. **Walk and owner decision.** The MMU counts down one fixed walk latency, then
   looks in the shared PID/VA table. An absent page panics; it does not allocate
   a CPU page on demand:
   [mmu.go:57](../../akita/mem/vm/mmu/mmu.go#L57).
   Allocation normally created a valid mapping before execution.
   Migration is considered only when requester != owner, Unified is true, and
   IsPinned is false:
   [mmu.go:121](../../akita/mem/vm/mmu/mmu.go#L121).
   Existing non-unified or pinned remote pages return their current physical
   mapping without moving. This is not the paper's per-GPU page-table far fault.

4. **Local or remote data service.** The translator adds the within-page offset
   to Page.PAddr, associates responses with original requests, and retries blocked
   sends:
   [addresstranslator.go:184](../../akita/mem/vm/addresstranslator/addresstranslator.go#L184).
   Physical requests use PID 0. The L1 low-module finder selects local L2 or RDMA
   by physical address range:
   [r9nanobuilder.go:296](../../mgpusim/samples/runner/r9nanobuilder.go#L296).
   RDMA forwards through the network to the owner's RDMA and local L2/DRAM;
   transaction records map both response hops back to the original request:
   [rdma/comp.go:198](../../mgpusim/timing/rdma/comp.go#L198).
   Physical address routing, not Page.DeviceID alone, determines the data path.
   L2, DMA and PMC ultimately use the modeled DRAM controllers with common
   backing storage. That storage does not make private caches coherent.

5. **Movement and visibility.** MMU queues a migration; driver drains all GPUs'
   RDMAs, then shoots down the listed accessing GPUs:
   [driver.go:538](../../mgpusim/driver/driver.go#L538).
   CP pauses/flushes CUs, discards translator/ROB transactions, flushes caches,
   then invalidates TLBs:
   [commandprocessor.go:348](../../mgpusim/timing/cp/commandprocessor.go#L348).
   CUs retain shadow requests for replay:
   [computeunit.go:249](../../mgpusim/timing/cu/computeunit.go#L249).
   Dirty L2 lines are evicted and write-buffer completion is checked:
   [writeback/flusher.go:49](../../akita/mem/cache/writeback/flusher.go#L49).
   The driver allocates and publishes the destination PAddr/owner **before**
   copying, with IsMigrating set:
   [driver.go:689](../../mgpusim/driver/driver.go#L689).
   Thus safe visibility depends on the surrounding protocol; table.Update alone
   is not an atomic migration commit.

6. **Timed copy and restart.** The destination PMC pulls 64-byte chunks from the
   source PMC, which reads source DRAM. Returned data is written through the
   destination memory controller; completion waits for all write acknowledgements:
   [pmc.go:123](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L123),
   [pmc.go:336](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L336),
   [pmc.go:398](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L398).
   Demand RDMA and PMC traffic share the platform network; PMC/DMA bypass L2
   and share DRAM service, whereas remote demand accesses enter remote L2.
   On copy completion, the driver prepares GPU restart and the MMU response
   together, before all GPU/RDMA restart acknowledgements:
   [driver.go:732](../../mgpusim/driver/driver.go#L732).
   MMU then pins the page:
   [mmu.go:261](../../akita/mem/vm/mmu/mmu.go#L261).
   No normal unpin path was found. Stock behavior is one migration followed by
   remote accesses, not a repeat-on-touch or LIBRA baseline.

## LIBRA feasibility matrix

“Probe” means future work after approval unless a result is explicitly reported
in the validation section. No probe below was silently implemented in this audit.

| LIBRA feature | Existing implementation and file:line | Probe needed | Missing behavior | Risk | Implementation estimate / decision |
| --- | --- | --- | --- | --- | --- |
| Timed local and remote read/write | [mgpusim/samples/runner/r9nanobuilder.go:296](../../mgpusim/samples/runner/r9nanobuilder.go#L296); [mgpusim/timing/rdma/comp.go:198](../../mgpusim/timing/rdma/comp.go#L198) | One page, IDs 1/2: CPU-reference data, unchanged owner, positive remote traffic/time | No complete owner/traffic assertion in the smoke harness | Medium | **A** primitive; ~1–2 harness files for P2. |
| Original GPU and CU/SM identity | [akita/mem/vm/protocol.go:9](../../akita/mem/vm/protocol.go#L9); [mgpusim/timing/rob/rob.go:253](../../mgpusim/timing/rob/rob.go#L253) | Two CUs, vector and shared scalar paths, same-page merge and replay | CU metadata, request class, cloning/merging rules | High: false training attribution | **B**, roughly 5–8 boundary/protocol files plus tests in P3; use real GCN CU identity as a labeled SM proxy. |
| Last-level TLB miss stream | [akita/mem/vm/tlb/tlb.go:141](../../akita/mem/vm/tlb/tlb.go#L141); [mgpusim/samples/runner/report.go:221](../../mgpusim/samples/runner/report.go#L221) | Cold miss, resident hit, merged miss, blocked admission | Versioned per-origin event export; explicit training treatment of merged requests | High: biased counts | **A** miss/hit/mshr-hit trace steps; **B** exporter/metadata. Current L2 is the last-level proxy, never renamed L3. |
| Distinct far faults | [akita/mem/vm/mmu/mmu.go:81](../../akita/mem/vm/mmu/mmu.go#L81) | Local last-level miss, unmapped remote view, pinned remote hit, in-progress move | Per-GPU mapping validity and a distinct fault event | High | **B** abstract per-GPU visibility/fault adapter for Tier 1, subject to design review; **C** exact local page tables/GMMUs. Current migration queue entries are not authentic paper far faults. |
| Page ownership and migration state | [akita/mem/vm/pagetable.go:13](../../akita/mem/vm/pagetable.go#L13); [mgpusim/driver/internal/memoryallocator.go:227](../../mgpusim/driver/internal/memoryallocator.go#L227) | Check PID/VA/PAddr/owner before, during, after movement | Valid requester/sharer set, committed vs transient ownership, physical frame release | High | **A** owner record; **B** ~3–5 files for scoped bookkeeping/commit repair if a reproducer requires it. |
| No-migrate remote mapping | [akita/mem/vm/mmu/mmu.go:121](../../akita/mem/vm/mmu/mmu.go#L121) | Remote non-unified/pinned page, unchanged PAddr/owner and nonzero translation service | Per-request policy decision rather than global pin/Unified mutation | High | **A** demand remote translation; **B** explicit policy adapter. Necessary for PPC; cannot be replaced by free owner changes. |
| Proactive PTE-only prefetch | [akita/mem/vm/protocol.go:9](../../akita/mem/vm/protocol.go#L9); [akita/mem/vm/tlb/tlb.go:220](../../akita/mem/vm/tlb/tlb.go#L220) | Requester gains valid remote map, no payload move, separately timed completion; later TLB miss uses that map | Separate prefetch initiator/completion, per-GPU map state, admission, invalidation/merge contract | High | **B** bounded Tier-1 logical mapping service on existing transport, likely several components; validate demand no-migrate first in P2, active prefetch remains P8. A TLB fill alone is not PTE prefetch. |
| GPU→GPU data migration | [mgpusim/driver/driver.go:617](../../mgpusim/driver/driver.go#L617); [mgpusim/timing/pagemigrationcontroller/pmc.go:123](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L123) | Move one 4 KiB page; assert 64 chunks, exact bytes, one owner change, completion after writes | End-to-end validation; migration latency/byte accounting including control phases | High | **A** serialized path; **B** minimal observation and reproduced repairs. No new copy engine indicated for this scoped test. |
| Repeated/on-touch migration | [akita/mem/vm/mmu/mmu.go:289](../../akita/mem/vm/mmu/mmu.go#L289) | Alternate ID 1/2 accesses with transfer/owner history | Stock pinning prevents repeated movement | High | **B** explicit default-off policy control plus safe frame reclamation; do not describe stock as on-touch. Repair/policy switch needs separate approval in P2. |
| Dirty writes, pending requests, shootdown/restart | [mgpusim/timing/cp/commandprocessor.go:348](../../mgpusim/timing/cp/commandprocessor.go#L348); [akita/mem/vm/tlb/tlb.go:259](../../akita/mem/vm/tlb/tlb.go#L259) | Dirty source, pending translations, blocked control responses, stale responses after restart | Integrated ordering proof; see risk table | High | **A** mechanisms, **D** complete correctness; **B** narrow repair candidates only after failing tests. |
| Concurrent GPUs and prefetch traffic | [akita/mem/vm/mmu/mmu.go:185](../../akita/mem/vm/mmu/mmu.go#L185); [mgpusim/timing/pagemigrationcontroller/pmc.go:189](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L189) | Two requesters for one page; demand during copy; pair-local/cross-pair traffic | Defined deduplication, bounded speculative queues, requester-specific ownership/visibility | High | Preserve single active migration initially. **B** serialized admission; concurrent independent migrations require a larger design review. PMC uses one requestingPMCtrlPort, not per-request reply destinations. |
| CPU first touch | [mgpusim/driver/internal/memoryallocator.go:115](../../mgpusim/driver/internal/memoryallocator.go#L115); [mgpusim/samples/runner/timingplatform.go:270](../../mgpusim/samples/runner/timingplatform.go#L270) | CPU owner 0 → GPU, real transfer/latency and data preservation | CPU memory service/PMC route, safe owner-0 indexing, fault-driven placement | High | **C / NO-GO** for current stock path. Tier 1 must explicitly start GPU-resident; host H2D copy is not CPU first-touch fault resolution. |
| Capacity / oversubscription | [mgpusim/driver/internal/device.go:48](../../mgpusim/driver/internal/device.go#L48); [mgpusim/driver/internal/devicememstateinterface.go:67](../../mgpusim/driver/internal/devicememstateinterface.go#L67) | Tiny full-destination allocator fixture, rejected move and unchanged live mapping | Reservation/rollback, eviction/fallback, source frame reclamation; batch allocation is not atomic | High | **B** fail-safe bounded capacity/reclamation tests; **C** paper oversubscription service. Do not allocate actual 4 GiB just to reach the edge. |
| Access counts used for prediction | [mgpusim/samples/runner/report.go:221](../../mgpusim/samples/runner/report.go#L221); [akita/mem/vm/addresstranslator/addresstranslator.go:122](../../akita/mem/vm/addresstranslator/addresstranslator.go#L122) | Repeated hits vs misses; each accepted demand counted once despite stalls/replay | Per-page access-counter sampling/threshold events; local counts are not last-level misses | Medium/high | **B** observer plus counter state; **D** exact sampling/granularity parameters where paper does not specify them. Later phase only. |
| Trace / ROI / cost collection | [mgpusim/samples/runner/report.go:71](../../mgpusim/samples/runner/report.go#L71); [mgpusim/samples/runner/metrics.go:36](../../mgpusim/samples/runner/metrics.go#L36) | Kernel interval, setup, verification traffic, copy/control phases recorded separately | ROI-aware policy counters, migration bytes and critical-path cost, reproducible event schedule | Medium/high | **A** engine time and trace hooks; **B** ~1–3 harness/tracer files. PMC TotalDataTransferTime excludes driver drain/shootdown/restart and is not total migration overhead. |
| Offline GRIT comparison | [Phase 0 GRIT audit](00-repo-audit.md) and read-only GRIT tree | Later repeat analytical fixtures with explicit costs | No timed GRIT policy; incomplete source-SM/fault traces and missing committed CSV fixture | High if called a paper baseline | **A** analytical reference only; import individual validated model files later if approved. Timed GRIT is separate work. |

## Experiment realism versus Table III

“Available setting” does not imply a measured effective latency or bandwidth.
Paper units are transcribed as printed; local mem.KB/MB/GB are binary units.

| Dimension | LIBRA paper | Actual active v3 build and source | Classification / decision |
| --- | --- | --- | --- |
| GPUs | 4 | Builder supports N and defaults to 4: [timingplatform.go:47](../../mgpusim/samples/runner/timingplatform.go#L47). Existing 2-/4-GPU smoke passes. | **A** count; default sample runner may select fewer, so record chosen IDs. |
| Core frequency | 1.0 GHz | GPU/CU 1 GHz: [r9nanobuilder.go:84](../../mgpusim/samples/runner/r9nanobuilder.go#L84). HBM controllers use 500 MHz. | **A** GPU clock. |
| SM count / organization | 108 SM/GPU | 16 shader arrays × 4 GCN CUs = 64 CUs: [timingplatform.go:49](../../mgpusim/samples/runner/timingplatform.go#L49). | **B** count parameter exposure; **C/D** SM/TPC/GPC and ISA/resource equivalence. Setting 108 CUs would not establish NVIDIA-equivalent execution. |
| L1 D-cache | 64 KB, 4-way | Per-CU L1V 16 KiB, 4-way, configured bank latency 60; separate shared scalar 16 KiB: [shaderarray.go:350](../../mgpusim/samples/runner/shaderarray.go#L350). | **B** size/configuration; retain GCN path in Tier 1. |
| L1 I-cache | 32 KB, 4-way | 32 KiB, 4-way, shared per shader array and before translation: [shaderarray.go:218](../../mgpusim/samples/runner/shaderarray.go#L218), [shaderarray.go:500](../../mgpusim/samples/runner/shaderarray.go#L500). | **A** size/ways; **C/D** exact hierarchy/sharing equivalence. |
| L2 cache | 2 MB, 8-way | 2 MiB total, 16 slices, 16-way: [r9nanobuilder.go:511](../../mgpusim/samples/runner/r9nanobuilder.go#L511). | **B** ways; **D** paper slice/interleaving detail. |
| L1 TLB | 16 entries, 16-way, 1-cycle, TPC shared, LRU | Each vector CU has 64-entry fully associative L1; scalar/instruction TLBs shared per shader array: [shaderarray.go:330](../../mgpusim/samples/runner/shaderarray.go#L330). | **B** entry count; **C** paper sharing topology. Existing tick lookup is not an independently specified lookup-latency pipeline. |
| L2 TLB | 128 entries, 8-way, 16 subentries, 10 cycles, GPC shared, LRU | One per GPU; 64-way; sets = DRAM/page/64 → **1,048,576 entries** at 4 GiB/4 KiB; 64 MSHRs, configured 1024 requests/cycle: [r9nanobuilder.go:817](../../mgpusim/samples/runner/r9nanobuilder.go#L817). | **B** capacity; **C** subentries, topology and timing semantics. Current huge capacity strongly changes the predictor's training stream. |
| L3 TLB | 1024 entries, 8-way, 16 subentries, 40 cycles, GPU shared, LRU | No active L3. L1 connects directly to L2, then shared MMU: [r9nanobuilder.go:361](../../mgpusim/samples/runner/r9nanobuilder.go#L361). | **C / NO-GO** for exact hierarchy. Tier 1 explicitly uses L2 as last-level proxy. |
| TLB latency/replacement | 1/10/40-cycle lookups; LRU | [tlb.go:46](../../akita/mem/vm/tlb/tlb.go#L46) processes lookup/response in ticks; builder has no lookup-latency/subentry parameters. [internal/set.go:81](../../akita/mem/vm/tlb/internal/set.go#L81) implements recency-based eviction. | **A** LRU-style replacement; **B** latency primitive alone; **C** whole paper hierarchy. Do not equate requests/cycle with lookup latency. |
| GMMU / page walkers | Per GPU; 8 shared walkers, 100 cycles per level | One platform MMU, 16 concurrent walks, one flat 100-cycle countdown: [timingplatform.go:325](../../mgpusim/samples/runner/timingplatform.go#L325), [mmu/builder.go:20](../../akita/mem/vm/mmu/builder.go#L20). | **C** per-GPU page tables and multilevel walk/fault path; changing 16 to 8 is insufficient. |
| GPU-GPU fabric | NVLink 3.0, 300 GB/s | All external ports share paired-switch PCIe-style network: [timingplatform.go:250](../../mgpusim/samples/runner/timingplatform.go#L250). | **B** separately configured fabric using existing network primitives; **D** effective paper-equivalent topology/throughput until calibrated. Existing Akita NVLink connector is available but not wired into this platform. |
| CPU-GPU fabric | PCIe v4, 32 GB/s | Platform requests version 3 ×16 and 140-cycle switch latency: [timingplatform.go:292](../../mgpusim/samples/runner/timingplatform.go#L292). [pcie.go:59](../../akita/noc/networking/pcie/pcie.go#L59) calculates wrapper bandwidth/flit fields without forwarding them to its generic connector. Generic default remains 64-byte flits at 1 GHz: [connector.go:79](../../akita/noc/networking/networkconnector/connector.go#L79). | **B** propagation/unit/routing calibration; **D** measured effective rate. The version label establishes neither 32 nor 300 GB/s. |
| DRAM capacity | 70% of application memory footprint | Fixed 4 GiB/GPU registration, region spacing and routing; DRAM organization also hardcodes 4 GiB: [timingplatform.go:406](../../mgpusim/samples/runner/timingplatform.go#L406), [r9nanobuilder.go:569](../../mgpusim/samples/runner/r9nanobuilder.go#L569). | **B** coupled capacity configuration; **C** meaningful oversubscription/eviction; **D** exact per-application footprint accounting. WithDRAMSize alone is insufficient. |
| Allocation / translation / transfer granularity | Table III has no explicit page-size row; background TBNP uses 2 MB regions and 64 KB logical blocks, with 4 KB accesses in Fig. 2 | Default 4 KiB allocations and translations; 64-byte cache lines and PMC chunks: [memoryallocator.go:131](../../mgpusim/driver/internal/memoryallocator.go#L131), [pmc.go:476](../../mgpusim/timing/pagemigrationcontroller/pmc.go#L476). | **A** default 4 KiB Tier-1 experiment; **D** paper-wide page size. **B** nondefault page-size audit: L1 TLB builders retain default 4096; buddy allocator hardcodes 4096; PMC divides by chunk size without remainder handling. |
| Ownership and initial placement | CPU first touch, local GPU page tables, remote PTEs, coordinated movement | Shared global valid Page; unified allocations hardcode GPU 1; remote demand mapping and serialized GPU copy exist. | **A** GPU owner/copy primitives; **B** Tier-1 requester visibility; **C** full CPU/GPU UVM architecture. |
| Workloads and baselines | 23 apps, paper inputs and seven related policies | Current FIR smoke is length 1024; GRIT branch is an analytical comparator. accelsim_tracing is a separate frontend, not selected by this runner and not evidence of a wired GMMU/L3. | **D** comparable binaries/inputs and baseline implementations. No figure or end-to-end paper-speedup claim. |

The unused [Akita NVLink connector](../../akita/noc/networking/nvlink/connector.go#L90)
does propagate flit configuration and supports NVLink links. Its existence lowers
the likely fabric implementation effort; it does not solve CPU page service,
per-GPU translation, or establish the paper's effective link bandwidth.

## Correctness risks to resolve before active migration/prefetch

These are source observations and test gaps, not claims that every listed
failure occurred in a full simulation.

| Risk | Source evidence and status | Smallest focused probe / limited follow-up |
| --- | --- | --- |
| New mapping visible before copy completion | Driver publishes destination mapping at [driver.go:689](../../mgpusim/driver/driver.go#L689). Queued MMU requests whose device equals the new owner can return at [mmu.go:177](../../akita/mem/vm/mmu/mmu.go#L177), before the isDoingMigration guard. It may also clear IsMigrating based only on queued PAddr matches. **Source-inferred early-visibility risk.** | Hold a destination write completion while issuing another translation to that page. Assert no usable new mapping before data is ready. If reproduced, add a bounded commit/visibility guard with a regression test. |
| Incomplete invalidation population | [mmu.go:195](../../akita/mem/vm/mmu/mmu.go#L195) appends current owners to PageAccessedByDeviceID, keyed only by VA. It does not track all requesters that cached a remote mapping; separate PIDs can collide. **Observed structure; unverified system effect.** | Cache a remote mapping on a third GPU, then move the page; inspect every holder. Use one PID initially, then test PID isolation. Define sharers or conservatively invalidate before changing movement policy. |
| Control request lost on backpressure | TLB retrieves control request before attempting response ([tlb.go:259](../../akita/mem/vm/tlb/tlb.go#L259)); failed response returns without retaining it. RDMA similarly retrieves restart before attempting ACK ([comp.go:63](../../mgpusim/timing/rdma/comp.go#L63)). **Concrete conditional failure paths; not reproduced under live network load here.** | Make the first control Send fail once. Require retry and exactly one ACK. Candidate repair is request retention/retry in those handlers only. |
| Stale TLB response after flush/restart | Flush resets MSHR but not respondingMSHREntry; bottom responses match PID/VA rather than outstanding request ID ([tlb.go:220](../../akita/mem/vm/tlb/tlb.go#L220), [tlb.go:284](../../akita/mem/vm/tlb/tlb.go#L284)). **Source-inferred hazard.** | Stall a response, flush/restart, request the same VA, then release an old response. Check ownership epoch and exactly-once completion. |
| Dirty/in-flight writes and replay | CP discards in-flight state; CU shadow buffers replay; L2 flusher writes dirty blocks. These exist individually. Driver responds to MMU before complete restart; RDMA drain checks transaction lists, not all ingress queues. **Combined ordering unverified.** | Dirty source, blocked data/control ports, request during migration, then verify latest bytes and all completions. Do not infer correctness from a page-table assertion alone. |
| Repeated movement/capacity leak | MMU pins after the first migration. [memoryallocator.go:227](../../mgpusim/driver/internal/memoryallocator.go#L227) allocates a new frame and overwrites the live mapping without releasing the old frame; driver migration completion has no source-frame release. **Source-confirmed behavior.** | Record free-frame counts for one move and a bounded ping-pong test. Any later unpin policy must include release after quiescence and safe allocation failure. |
| CPU owner 0 unsupported | CPU device exists in [builder.go:108](../../mgpusim/driver/builder.go#L108), but RDMA/PMC bank zero is nil and [driver.go:625](../../mgpusim/driver/driver.go#L625) indexes source PMC with owner−1. [api.go:150](../../mgpusim/driver/api.go#L150) says unified allocation is on CPU; allocator code contradicts that comment. | Treat as a Tier-2 architectural blocker. Do not relabel GPU 1 as CPU or use host memcpy as a first-touch timing model. |
| Multiple migrations and chunk edge cases | Global serialization protects PMC's single current request/reply destination. PageSize / 64 truncates; zero chunks never produce the normal completion. | Keep one migration and 4 KiB pages initially. If concurrency or new granularities are introduced, add separate protocol/admission tests first. |
| Unchecked response enqueue | [mmu.go:242](../../akita/mem/vm/mmu/mmu.go#L242) queues the fast-path response without checking sender capacity; ordinary hit/return paths check it. | Fill the top sender, then exercise queued same-owner/pinned fast path. Require bounded backpressure, not unlimited buffering. |
| Unequal baseline repetitions | Observed two-GPU workload ends 12,523 ns and 12,559 ns, both data-correct. | Reproducer: run the exact two-GPU smoke command twice. Candidate layer: asynchronous host queue submission/event ordering ([driver.go:65](../../mgpusim/driver/driver.go#L65)); cause **not established**. Next limited action: controlled command admission and event-order capture in the approved P2 harness. No averaging away or broad engine rewrite. |

No inter-GPU directory coherence protocol is wired into this platform. A pilot
must use read-only sharing or explicit synchronization/flush ordering for writes.
Arbitrary concurrent shared writes would need their own protocol specification;
correct FIR output does not establish such support.

## Validation performed in Phase 1

Go 1.22.2 linux/amd64; both module files still declare Go 1.20 and MGPUSim still
resolves Akita v3.0.0-alpha.31 through ../akita. Tests use the existing writable
Go cache, force local toolchain, forbid module-file updates, and bypass test-result
caching with count=1. Independent module suites were run concurrently; wall times
are development measurements, not GPU performance.

~~~bash
# From akita/
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go test -mod=readonly -count=1 -timeout=10m \
  -coverprofile=/tmp/libra-phase1-akita.cover ./...

# From mgpusim/
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go test -mod=readonly -count=1 -timeout=10m \
  -coverprofile=/tmp/libra-phase1-mgpusim.cover ./...

# From mgpusim/: existing harness, twice with 2 GPUs and once with 4
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go \
  -num-gpus 2 -length 1024 -page-bits 12
# Repeat exactly; then use -num-gpus 4.
~~~

| Check | Exact result | Interpretation |
| --- | --- | --- |
| Akita full Go suite | **PASS**, exit 0; 28 ok packages, 21 without test execution; wall 5.71 s | Includes VM/TLB/MMU, caches, DRAM and network/sim tests. |
| MGPUSim full Go suite | **PASS**, exit 0; 20 ok packages, including FIR with no tests to run; 80 without test execution; wall 8.86 s | Includes driver/allocator, CU/CP, RDMA, PMC and ROB tests. |
| Two-GPU FIR run 2a | **PASS** data/exit 0; workload end 0.000012523000 s, verification copy 0.000000872000 s, final 0.000013395000 s; wall 0.88 s | Timed workload smoke. |
| Identical two-GPU FIR run 2b | **PASS** data/exit 0; workload end 0.000012559000 s, verification copy 0.000000872000 s, final 0.000013431000 s; wall 0.89 s | Exact repeat check **FAIL**: +36 ns workload/final, no verification-interval difference. |
| Four-GPU FIR run 4a | **PASS** data/exit 0; workload end 0.000015459000 s, verification copy 0.000000872000 s, final 0.000016331000 s; wall 1.18 s | Four-GPU startup/workload supported; no speedup or repeatability conclusion. |
| Source/dependency/Phase 0 preservation | **PASS** via Git diff and SHA-256 verification | Only Phase 1 docs/evidence and STATUS changed. |
| P2 local/remote/migration/dirty/pending/ping-pong/concurrency/capacity/no-migrate suite | **NOT RUN — not authorized in P1** | No P2 gate claim. |

The FIR harness uses serial timing, 4 KiB pages, fixed index-based input,
non-unified allocations, ordinary copy middleware, no magic copy, and no monitor.
At length 1024 its input/output are one page each; distribution can keep these
pages on the first GPU while work executes on all selected GPUs. The runs have
no per-page owner/remote/migration assertions. Workload-end time includes setup
and copies; verification-copy time is separately reported; kernel-only time was
not measured. These runs are **timed MGPUSim correctness smokes**, not proof of
migration or comparable performance under the paper's workload.

Coverage explains why a green full suite is insufficient:

| Package / function | Measured coverage | What remains missing |
| --- | --- | --- |
| Akita MMU / TLB / translator | 87.2% / 87.6% / 67.0% package statements | Per-GPU fault semantics, genuine origin, and complete migration sequence. |
| MGPUSim driver / allocator internal package | 70.2% / 78.2% | Actual AllocatePageWithGivenVAddr and allocatePageWithGivenVAddr each **0.0%** in their package suite; migration driver test substitutes a mock allocator. |
| PMC / RDMA | 78.7% / 81.1% | Their Tick methods each **0.0%** in package coverage; tests predominantly exercise handlers using mocked ports. |
| CU / CP | 62.2% / 55.0% | CU Tick/doFlush have **0.0%** in package coverage; whole-system replay ordering is not covered by direct helper tests. |
| Platform runner | 0.0% under go test | Standalone smoke exercises platform wiring, but was not coverage-instrumented. |

These are per-package coverage figures, including generated code, not whole-system
coverage percentages. Source evidence: the driver migration fixture mocks its
allocator at [driver_test.go:29](../../mgpusim/driver/driver_test.go#L29);
its restart/MMU reply expectation is at
[driver_test.go:509](../../mgpusim/driver/driver_test.go#L509).
TLB's “miss after shootdown” integration test is commented out at
[tlb_test.go:445](../../akita/mem/vm/tlb/tlb_test.go#L445).
The cited TLB flush/restart and RDMA restart tests cover successful ACKs but
not those handlers' failed-send paths.
All existing Go tests were run; standalone acceptance executables, race-detector
runs, stress sweeps and new protocol microbenchmarks were not run.

ROI hooks are available, but stock report total_time includes activity through
verification. Its driver kernel tracer matches ordinary LaunchKernelCommand,
not the different unified-launch command. RDMA transaction counts omit PMC
migration bytes. The existing memory tracer accepts mem.AccessReq, not a
versioned origin-aware translation/far-fault event. These distinctions must be
maintained in later measurement work.

## Tier decision and bounded next step

| Tier | Decision now | Required scope and remaining gates |
| --- | --- | --- |
| **Tier 1 — LIBRA policy on existing v3 timing** | **Conditional GO for validation only; P1 PASS** | GPU-resident initialization, 4 KiB pages, 64-CU GCN GPUs, current two-level translation/shared MMU and current fabric explicitly labeled. Keep existing serialized page-transfer machinery. Prove P2 invariants/costs and timing repeatability, then P3 origin/fault visibility. Later implement faithful predictor/PPC logic with explicit Tier-1 substrate assumptions. |
| **Tier 2 — paper-matched reproduction** | **NO-GO / BLOCKED now** | CPU first touch, per-GPU page tables/GMMUs, real three-level TLB semantics/subentries/latencies, capacity/eviction, calibrated fabric and comparable baselines/inputs need separately authorized architecture work or author patches. No claim of exact reproduction is supported. |

Unavoidable functional integration work, even for Tier 1, is genuine origin and
request-kind propagation, a distinct fault/visibility contract, timed
owner-preserving mapping decisions, policy-controlled movement rather than
permanent global pinning, demand/prefetch arbitration and completion accounting,
and any demonstrated ordering/reclamation repairs. Predictor/MMAT/PPC implementation
remains in its later roadmap phases. Exact SM/TPC/GPC modeling, CPU initial
placement, multilevel walkers, paper fabric/capacity and full related-work
baselines are additional Tier-2 fidelity work.

**Smallest next experiment, proposed only:** one PID, one initialized 4 KiB page
on actual GPU 1, one synchronized read from actual GPU 2 using the existing
non-unified no-migrate path. Assert CPU-reference bytes, identical PID/VA/PAddr/
owner before and after, zero PMC transfers, positive remote demand traffic,
exactly-once completion and nonzero simulated translation/data latency. Record
submission and completion times and repeat the controlled schedule.

Once that passes, use a fresh unified page to exercise a single GPU1→GPU2 move
through MMU→driver→CP→PMC and verify all 4096 bytes, write completion, ownership
commit, invalidation and subsequent local service. This progression begins the
roadmap's P2 suite; it does not replace the remaining dirty/pending/ping-pong/
concurrent/capacity/no-migrate tests. Extend to four GPUs only after the two-GPU
invariants pass. The initial harness can remain separate from simulator code.
Any necessary shared-component repair needs a failing reproducer, a bounded
proposal, and the specific approval required by P2; none is approved by this audit.

The six immediate user decisions are:

1. **Stock movement / CPU first touch / no-migrate:** GPU copy and demand remote
   mapping primitives exist; complete timed correctness is unproven. CPU first
   touch and proactive PTE-only prefetch are absent.
2. **Authentic training:** true current last-level miss steps exist; original
   per-CU identity and paper-equivalent distinct far faults do not.
3. **Changes:** bounded origin/visibility/policy/ordering work for functional
   Tier 1; substantial UVM/TLB/walker/capacity work for Tier 2.
4. **GRIT:** useful offline analytical comparator; not a timed GRIT baseline.
5. **Pilot:** a bounded GPU-resident 2-/4-GPU investigation is feasible without
   replacing the GPU copy engine; safe migration is a P2 result still to earn.
6. **First proof:** the one-page remote read with unchanged owner and measured
   traffic/time described above.

**Recommendation: REQUEST APPROVAL FOR NEXT PHASE, then STOP.**
Recommended choice is the labeled Tier-1 P2 validation scope above. Alternatives
are to obtain the authors' architecture/baseline patches before Tier 2, or stop.
No architecture patch, policy implementation, Phase 2 file, or Phase 2 run has
been started.

