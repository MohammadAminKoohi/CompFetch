# P7A fault, visibility and lifetime contract

Design only, after verified P7 checkpoint
`8e7e05ee3430498c5b1f97a113a9938eecbede60`. None of the proposed types,
states, endpoints or messages below exists as a new production capability.
Historical P3 remains **PARTIAL**. See the [independent review](07A-phase7-independent-review.md),
[test matrix](07A-architecture-test-matrix.md) and [implementation order](07A-implementation-order.md).

## 1. Current implementation and boundaries

| Source / functions | Actual state or observation | Missing guarantee |
|---|---|---|
| `akita/mem/vm/pagetable.go`: `Page`, `pageTableImpl.getTable/Find/Update` | One process table keyed by native PID, then page-aligned byte VA; no GPU argument. `Page` contains owner/PAddr/unified/migrating/pinned. | GPU-local PTE visibility, permissions, dirty/holder directory, lifetime/generation. A global mapping is not a private GPU PTE. |
| `akita/mem/vm/protocol.go`: `TranslationReq/TranslationRsp`, migration request/response | GPU device ID, native PID/VA and message ID; translation `RespondTo` correlates a level's outstanding request. | CU/incarnation/frame/mapping/migration epochs. Migration response has no epoch/RespondTo field. |
| `akita/mem/vm/mmu/mmu.go`: `finalizePageWalk`, `pageNeedMigrate`, `sendMigrationToDriver`, `pageHasActiveMigration`, `processMigrationReturn` | Global miss panics `page not found`. Non-unified remote page returns an ordinary mapping. Unified non-owner, non-pinned demand may initiate one migration. R1 holds active-page translations by PID/aligned VA independently of queue membership. Completion pins the page. | A genuine local-PTE-absence fault, allocation service, multi-epoch migration service/cancel. `PageAccessedByDeviceID` is VA-only history of migration owners, not all remote translation holders. |
| `akita/mem/vm/tlb/tlb.go`: `lookup`, `fetchBottom`, `parseBottom`, `handleTLBFlush` | Local cache lookup/MSHR merge. R2 validates response against outstanding bottom ID as well as page. Flush/restart exists. | Page/process generation validation across reuse. `RespondTo` is necessary but not a lifetime token. |
| `akita/mem/vm/addresstranslator/addresstranslator.go`: `translate`, `parseTranslation`, `createTranslatedReq` | Virtual request becomes translated physical request. Physical read/write builders use PID 0. | Architectural origin/lifetime metadata at physical consumers; observer correlation alone cannot prevent old-frame reuse. |
| `mgpusim/samples/runner/{timingplatform,r9nanobuilder,shaderarray}.go` | GPU IDs start at 1; device 0 is CPU bookkeeping. 64 CUs/GPU, private L1s, GPU L2 last-level TLBs, shared MMU/page table, 4096-byte pages. | Paper L3/per-GPU GMMUs/host backing/NVLink. |
| `mgpusim/driver/driver.go`: `parseFromMMU`, `initiateRDMADrain`, `sendShootDownReqs`, `processShootdownCompleteRsp`, `preparePageForMigration` | Drain all GPUs' RDMA, shoot down listed accessing GPUs, allocate destination and publish destination owner/PAddr **before copy**. | Committed-owner vs pending-owner representation, complete holder set, epoch-bound physical reservation/failure. |
| Same file: `processPageMigrationRspFromCP`, `prepareGPURestartReqs`, `preparePageMigrationRspToMMU`, `handleGPURestartRsp`, `processRDMARestartRspToDriver` | After copy ACK, enqueue GPU restart and MMU response; later GPU restart ACKs lead to RDMA restart. MMU response is not an all-restart-ACK barrier. | Explicit transaction commit/resume/retire contract for repeated migration and genuine fault waiters. Current bounded tests prove copy-before-demand, not safe retirement. |
| `mgpusim/timing/cp/commandprocessor.go`: `processShootdownCommand`, `processCUPipelineFlushRsp`, `processAddressTranslatorFlushRsp`, `processCacheFlushCausedByTLBShootdown`, `processTLBFlushRsp`, restart handlers | CU/translator/cache/TLB flush and restart ACK chains. | Exhaustive page/epoch/holder accounting for future selective movement. |
| `mgpusim/timing/pagemigrationcontroller/pmc.go`: `processPageMigrationReqFromCtrlPort`, `processDataPullRsp`, `processWriteDoneRspFromMemCtrl`, `sendMigrationCompleteRspToCtrlPort` | 4096/64 = 64 transfers, destination completion after write ACK count reaches zero. | Source-frame retirement token and epoch/cancel-safe late ACK handling. Transfer timer is not full migration critical path. |
| `mgpusim/timing/rdma/comp.go`: `drainRDMA`, `fullyDrained`, request/response forwarding | Drain observes inside/outside transaction lists, pauses local ingress. | Directory-wide reachability proof covering delayed network arrivals, cached translations, copy requests and other ingress. Empty local lists alone do not prove old frame inaccessible. |
| `mgpusim/driver/internal/{memoryallocator,device,devicememstateinterface}.go`: `reservePages`, `allocatePages`, `Remap`, `AllocatePageWithGivenVAddr`, `Free` | R3 atomically reserves batches with rollback for supported regular/buddy states. OOM is a panic. Remap allocates destination; old frame retained. Reverse VA mapping lacks PID. | Physical frame token API, migration admission/cancel, exhaustive process-safe release. `Free(VA)` after remap frees the destination, not the retained source. |

These observations were re-read after the P7 checkpoint. Relevant source and
diagnostic commands are indexed in `results/libra/p07a/`. The P2R repairs remain
necessary and are preserved. No global TLB miss currently proves local PTE absence.

The new bounded `driver/internal/TestArchitectureAllocatorPIDCollisionDiagnostic`
also proves a concrete existing process-lifetime blocker: PID1 and PID2 can each
allocate VA4096 to distinct frames, but the VA-only reverse map retains PID2's entry.
`Free(4096)` removes PID2 even when the caller holds PID1's identically valued pointer.
This is not a P7 regression and was not repaired in this design-only scope. A future
process-aware release API/bookkeeping repair is required before overlapping-VA
multi-process freeing/reuse. Stable allocated-page observation does not establish it.

## 2. Identity and state ownership (proposed)

Proposed logical fields, **not executable declarations**:

```text
ProcessToken = (native PID, process incarnation)
PageToken = (ProcessToken, VPN, allocation generation)
Origin = (GPU >= 1, authentic CU, root demand ID, level translation ID)
FrameToken = (device, physical base, page bytes, frame allocation generation)
MappingToken = (PageToken, committed mapping generation, FrameToken, owner)
ServiceToken = (PageToken, requesting GPU, fault service ID, attempt epoch)
MigrationToken = (PageToken, unique migration attempt epoch, decision ID)
```

VPN is a page number, `VA / page_bytes`. The aligned **byte** address is
`VPN * page_bytes`; current `vm.Page.VAddr` is the latter. Check overflow and
alignment, preserve the actual 4096-byte page size. Never identify a page by
physical address (it moves), VA alone (PID reuse), or GPU+VPN alone.

| Proposed owner | State it alone may change | Readers / validation |
|---|---|---|
| Driver process/allocation registry | Incarnation and allocation generation; allocated byte extent, permissions | MMU/visibility service, allocator, observer. No reuse until old incarnation quiescent. |
| Shared mapping authority (retain baseline MMU OFF) | Committed owner/frame/mapping generation, active migration token, holder membership | GPU-local visibility entries and actions compare the full token. |
| Per-requester visibility service/directory | `absent`, `mapping_pending`, `ready_local`, `ready_remote`, `revoking`; permission and committed token | TLB fills must match ready generation. Directory tracks granted/in-flight grants before visibility becomes usable. |
| Fault service | Bounded waiter IDs/origins, one terminal response per waiter, service admission/order, one trigger cause per coalesced service | Original TranslationReq IDs/RespondTo retained through service; late/duplicate ACKs cannot consume another service. |
| Physical allocator | Reserved/live/quarantined/retired frame tokens and exactly-once reservation release | Capacity is actual available minus reservations, with observation epoch. PPC logical reservation is separate. |
| Migration transaction | Source token, destination reservation, dirty/cache/TLB holders, drain/flush/copy/write ACK sets, commit/restart/retire barriers | Authoritative mapping authority, not observer/PPC, commits physical movement. |
| Existing MMP, estimator, PPC | Existing learning/monitor/estimate/prediction/decision state | They consume typed causal observations; they do not own mappings or frames. |

Every counter/epoch has checked overflow: stop admission and require a quiescent
reset rather than wrap. Mapping generation changes only on committed replacement;
migration epoch changes on **every attempt**, including aborts. Frame generation
changes on physical reuse. None is the logical PPC maintenance epoch. Unknown
ownership, permission, capacity, counters or lifetime evidence remains unknown;
it is never converted to owner 0, zero accesses, or successful ACK.

## 3. Fault definition and state transitions

A genuine Tier-1 visibility fault would require **all** of: an authentic demand
translation, valid global allocation for its process/allocation token, requester
has no usable local visibility entry for that committed generation, and a
correlated service admission. A TLB miss with a ready local/remote PTE is ordinary.
A globally missing page is allocation failure/initial-placement work, not proof of
a remote page or CPU first touch. A remote ready mapping has no new fault merely
because owner differs. Stock migration trigger remains a different event.

```mermaid
stateDiagram-v2
    [*] --> GlobalUnallocated
    GlobalUnallocated --> OwnerLocalReady: explicit allocation and initialization
    OwnerLocalReady --> RequesterAbsent: another GPU view
    RequesterAbsent --> MapPending: admitted demand visibility fault
    MapPending --> RemoteReady: correlated mapping ACK for committed generation
    MapPending --> RequesterAbsent: failure or cancellation after quiescence
    RemoteReady --> Revoking: owner migration admitted
    OwnerLocalReady --> MigrationPending: destination reservation admitted
    MigrationPending --> DrainingFlushing: close grants and record all holders
    Revoking --> DrainingFlushing
    DrainingFlushing --> Copying: all required drain flush invalidate ACKs
    Copying --> Committed: all destination write ACKs and token compare succeed
    Committed --> OwnerLocalReady: required restart ACKs and waiter release
    MigrationPending --> Aborted: reservation failure
    DrainingFlushing --> Aborted: precommit failure after safe cancellation
    Copying --> Aborted: quiesce late operations before rollback
    Aborted --> OwnerLocalReady: restore source visibility and restart
```

`RequesterAbsent` describes a per-GPU view, not deletion of the global allocation.
Several GPU views coexist. `RemoteReady` maps the original physical frame, moves
zero bytes and does not change owner. A TLB fill and a ready PTE are distinct.

Required service rules:

1. Ready PTE + cold TLB follows existing walk/fill timing; no prediction trigger.
2. Missing requester visibility admits one service per page/requester/generation.
   Different CUs retain independent root/level IDs and completions; downstream
   MSHR merge is not fabricated into several downstream faults. Record all origins.
3. During migration, freeze new grants; attach waiters to the active page epoch.
   Unrelated pages progress. Bound waiter/ACK queues; full buffers retain state and
   retry through normal scheduling, with no arbitrary test delay or dropped reply.
4. Source mapping is committed until copy/validation succeeds. Pending destination
   is explicitly unusable. Current early global-PTE publication is protected by R1
   for tested translations; it must not be mistaken for the future commit model.
5. Before commit: drain required request sources, flush dirty caches and wait for
   accepted writes, invalidate **every** recorded translation holder and prevent
   in-flight old-generation fills; finish all copy reads and destination writes.
6. Commit atomically replaces owner/frame/mapping generation. Restart/ingress
   barriers must be explicit and satisfied before granting resumed requests. Later
   demands and fault waiters see only the committed token. Never expose partial copy.
7. Precommit failure leaves owner/source bytes intact. Destination stays quarantined
   until all late writes/requests are drained; rollback reservations exactly once.
   Postcommit restart failure cannot silently roll back to an old source: hold/retry
   the new generation or fail the simulation explicitly. No successful outcome yet.
8. Duplicate terminal messages are idempotent. Stale epoch messages cannot complete
   a current waiter or release a current frame; route/dispose them by retired-token
   state and preserve the current legitimate service for retry.

### Source retirement and concurrency

Retire the explicit old **FrameToken**, never `Free(VA)` after mapping replacement.
Proof requires closed admission for old token; acknowledged invalidation of all
local and remote holders; no old TLB/MSHR/translator/cache result can refill it;
all old physical demands, dirty writebacks, network/DRAM/RDMA and PMC source reads
complete; all destination write ACKs complete; no accepted late operation can
reference it. Track necessary references/ACK sets, not guessed time delays.
Retirement releases once, after commit/quiescence, independently of logical PPC
maintenance. Current protocols lack this complete information, so reclamation and
unpinning remain **BLOCKED**. Pinning stays intact.

Nearly simultaneous faults serialize admission for the same PageToken, retain
observed same-time order and do not issue competing migrations. Read-only shared
requests may merge; writes require defined synchronization/permissions. Delayed
third-GPU old-PA demands are the decisive lifetime test: no reuse until their
accepted references have completed or been explicitly invalidated/retried.
Process exit closes admission, cancels/settles pending operations, invalidates and
quiesces all holders, then resets policy state and advances incarnation. A shadow
`ResetProcess` alone does not invalidate physical TLBs.

## 4. Compatibility with the actual policy chain

Existing path remains `trace.Collector -> traceadapter.Stream -> pipeline.Connection`
with **one** existing MMP/estimator/PPC. Existing public interfaces remain the target:
`ObserveTLBMiss`, `TriggerPrediction`, `Connection.Learn/Observe/Trigger/Handoff`,
`Owner/Capacity/Outcome/Maintenance/ResetProcess`, and `PPC.SubmitPrediction/Resolve`.

Future observation wrapper must carry the original `mmp.Event/Source/Cause`,
root/downstream IDs, PageToken, requesting visibility state, committed owner token,
service token and classification proof. First learn the actual L2 miss exactly once;
then deliver a correlated genuine fault trigger **only when the missing visibility
condition is implemented**. A merged request adds an origin/waiter, not invented
learning transactions. Current `GenuineFarFault` is reserved and rejected: do not
enable it here. A future versioned P3 schema extension must carry this new proof;
never relabel old v1 migration events or edit historical captures.

The estimator continues receiving only observed, properly classified accesses.
Completed-local counter records need owner/frame/monitor generation and actual
completion evidence. Current send proxy is explicitly approximate. Use the original
MMP Prediction, including initiating/candidate roles, count provenance and trigger
kind, unchanged into `Connection.Handoff` and PPC. No reconstruction from VPN lists.

Proposed action envelope (future endpoint, not implemented):

```text
Action = (original ppc.Decision, original Prediction/cause identity,
          PageToken, expected committed MappingToken, MigrationToken/service token,
          requested action, physical reservation token if required)
Admission = accepted/pending/rejected with correlated reason and current evidence
Terminal = success/failure/cancelled + matching action/epoch + barrier evidence
```

An owner-preserving PTE action has no destination-frame reservation or PMC bytes;
its ACK proves a timed, ready requester mapping. A migration action's successful
Outcome follows the defined commit/restart barriers, not proposal or PMC timer.
Native observed stock movement may update ownership evidence, but must not resolve
an unrelated shadow PPC decision. Logical PPC pending timeout/cancel does not
authorize releasing an in-flight physical reservation. Costs/capacity/counters stay
unknown without evidence; executor performs atomic revalidation at admission.

Existing `mmp.Source`/PPC PageKey lack incarnation/allocation-generation fields.
Compatibility therefore requires an external admission/lifecycle registry and
**one active incarnation per native PID**, quiescent reset before reuse. Concurrent
incarnations under one native PID are unsupported. Same-PID/VPN allocation reuse
also needs reset/invalidation of old Triggered Table and PPC state; initially use
quiescent `ResetProcess` rather than invent a second predictor. A later scoped
page-reset/key extension needs its own reviewed tests. Preserve monotone cause
order across resets and reject stale observations before calling policy APIs.

## 5. Proactive mapping, failure and future hooks

No proactive endpoint is implemented. Proposed `MapRequest/MapAck/MapFailure` needs
source/action/cause ID, requester, PageToken, expected mapping/frame generation,
permission, bounded admission, nonzero modeled service and idempotent terminal ACK.
Register the holder before ready ACK. Demand during pending mapping joins the
service or is explicitly retried, not falsely satisfied. Migration cancels/revalidates
an in-flight grant; stale ACK cannot create a ready entry for an old generation.

Future hook locations: `MMU.finalizePageWalk` after validated local-visibility check
and service admission (fault), visibility service committed MapAck (map), migration
transaction commit/restart and terminal outcome (movement), translator/physical
completion points (counter population). Authentic CU/root correlation must use the
existing observation links; physical safety additionally needs protocol lifetime
metadata. Collector callbacks remain observational, serial-engine-only, nonreentrant,
bounded; do not execute memory actions under the collector lock.

Smallest next patch is specified in [implementation order](07A-implementation-order.md).
This document provides contracts, not a claim that genuine faults or timed LIBRA exist.
