# Phase8 active Tier-1 pilot — P8 PARTIAL

Authorization is incremental and bounded; historical P3 and P7C remain PARTIAL.
P7C checkpoint: `233983a` (exact SHA in p08/checkpoint.json), parent37eb8c.
Fresh P7C focused/full suites and FIR2/4 passed before the checkpoint.

## A: asynchronous buffer metadata

The original MCCL race reproduces before repair. One Context.buffersMutex now
guards allocation plus metadata publication, all dirty-state updates, copy-flush
checks, freed-buffer compaction and freeing. Free retains locks through actual
allocator release and marking freed; its existing engine/queue/dirty checks stay.
The engine lock excludes driver execution during Free; registry order fixes
multiple same-PID context lock ordering. Metadata operations do not retain naked
buffer pointers after unlocking. Host code must still synchronize uses of the
same allocation with Free and GPU selection/context lifetime.

The new failing-first test also exposed index-shifting during freed-buffer removal;
stable compaction fixes adjacent frees and releases stale slice references.
Original MCCL race, five focused repetitions, real concurrent timed copies and
disjoint allocation/free pass under race. Full Akita/MGPUSim suites and FIR2/4
pass at this boundary. Evidence: results/libra/p08/a/. No scheduler/timing change.

## B/C/D pilot interface and ordering

One default-OFF executor receives the **original** pipeline.Handoff and validates
each original Decision against the existing PPC pending entry. It preserves the
whole Prediction/estimates/provenance in its causal audit, then queues a typed
MMU action request carrying decision ID, originating event/request/GPU/CU/PID,
VPN, expected allocation/mapping version and owner. There is no second policy.

P3 callbacks remain observation-only: queue decisions there; issue native packets
from a ticking executor after the enclosing simulator event returns. The MMU
endpoint uses a real bounded control port/connection and native ticks. Map-only
operations reuse P7B1 pending services/holder registration, merge with demand,
and return typed ACKs after readiness; they neither migrate nor masquerade as
demand faults/TLB misses. Migration reuses the P7C queue/driver/CP/PMC path,
with retained sources and pins, never direct page-table publication.

Pilot scope: serial engine, two actual GPUs, one process,4KiB GPU-resident pages;
stationary non-unified registered pages for mapping, unified unpinned pages for
one-shot movement. Moving registrations, CPU pages, repeated movement and unsafe
post-control retry/reclamation are rejected. Unknown evidence keeps existing
PPC deferral semantics. A post-control incomplete operation is fatal/incomplete,
never acknowledged as success. Native outcomes are separate from old shadow
capture: shadow remains read-only. Any active trace/audit extensions must identify
real service/copy evidence and never fabricate genuine far faults/counters.

## Gate and scientific scope

**A–E: P8 PROTOTYPE PASS in controlled Tier-1 integration tests. F: BLOCKED.**
Overall **P8 PARTIAL**, never FULL TIER1 PASS. P7C is checkpointed as PARTIAL;
historical P3 remains PARTIAL for paper-equivalent faults. Stop after this review.

These are actual timed simulator operations, initiated by original MMP/PPC
objects, with controlled synthetic triggers and explicitly labeled local-demand
proxy counts. They are not authentic hardware-counter interrupts, genuine LIBRA
far faults, an ISA-level fault-recovery demonstration, or paper results. The tests
submit real CU memory requests using the established P2/P3 fixture; those requests
traverse real ROB/address-translator/L1/L2/MMU/cache/RDMA/DRAM components. They do
not execute a new prediction algorithm or fabricate physical completions.

No ordinary benchmark enables this pilot automatically. The real caller is
`research/libra/active_test.go`, using the public `active.Attach` interface. All
three features (visibility, epochs, active executor) require explicit setup.
`active.Config{}` returns nil without changing ports, hooks, policies or events.

## Complete source and state contract

| Component / files (relative to module) | State and real caller |
|---|---|
| Existing P3 `research/libra/trace`, P4 `mmp`, P5 `estimator/pipeline/ppc` | Authentic record → existing trace stream; actual L2 data misses train original MMAT. Owner-known local sends update original estimator and monitored MMAT. Tests explicitly trigger on a later actual L1 hit; the hit is not falsely trained as an L2 miss. |
| `pipeline/pipeline.go:Handoff/SetActionSink` | Original Prediction and original Batch are audited, then passed intact to a single optional sink. Nil preserves old shadow/replay behavior. |
| New `research/libra/active/executor.go:Attach/Observe/enqueue/Tick/complete/RunChecked` | Finite origin ledger, original handoff and pending-decision validation, immutable serialized snapshot of the whole handoff, bounded queue, exactly one in-flight native action. No new MMP, estimator or PPC. |
| New Akita `mem/vm/pageaction.go` | Typed request/response containing original decision ID, prediction request/event IDs, GPU/CU/PID, aligned VA, destination/expected owner, native allocation birth and mapping version. Full prediction/monitor/count/provenance stay in the associated original handoff. Responses correlate via RespondTo and actual source port. |
| New `mem/vm/mmu/pageaction.go`, modified `mmu.go` | Explicit bounded control endpoint on the same shared MMU. Revalidates 4KiB pages, IDs, native generation/version, owner and supported mode. Map invokes existing DemandVisibility.Admit; migrate joins existing migrationQueue. |
| `mem/vm/demandvisibility.go` | Same existing Absent→Pending→Ready service and demand waiters. Counts new proactive services separately from ordinary visibility faults. No page copy. |
| `mem/vm/mmu/migrationepoch.go`, `mem/vm/migrationepoch.go` | Original P7C operation, with ActionID bound to the original PPC decision. Private reservation, real child/control ACKs, commit, finish, typed response. Permanent pin and retained source preserved. |
| New `driver/pageinspection.go`, `driver/internal/capacityinspection.go` | Current native page binding and locked regular/buddy free-page snapshot. Snapshot is evidence, not reservation. Actual P7C allocator reservation is still required. Unknown allocator/device stays unknown. |
| `research/libra/trace/migration.go` | Policy epochs do not appear as stock demand triggers or synthetic CU accesses. Actual action/service/copy/commit evidence is in actions.jsonl. Strict P3 schema remains valid and rejects policy epochs mislabeled as demand. |

State ownership: native page table/allocator own physical mappings and reservations;
P7C owns migration epochs/barriers; P7B1 owns stationary requester mappings;
existing PPC owns logical proposals; executor owns only dispatch and receipt
correlation. A proposal never publishes a mapping. Mapping birth/version come from the existing pipeline observed-binding ledger,
are compared to native authority at proposal receipt, and are checked again at
issue and MMU admission. Fresh authority cannot silently replace old observation
evidence after an unobserved candidate remap. Full epoch
proof and version are checked at completion. No after-use process/PID recycling
is supported by the pilot. Native allocation identity and original estimator
monitor-generation evidence are distinct and both retained.

The executor's origin request ID joins the exact P3 record, whose root ID/source
CU remain in trace.jsonl. Audit retains the original synthetic trigger label,
prediction event, candidate VPN/count/monitor token, original logical proposal
ID, native request ID and epoch. Predictions are never reconstructed from VPNs.

## Scheduling, completion and bounded resources

P3 callbacks observe and enqueue only. An after-event hook schedules the executor
outside collector/component locks; its real ticking port sends a request over a
new explicit CPU/MMU direct control connection (1GHz,16-entry ports). This is a
Tier-1 control-bus assumption, not a new paper NVLink model or fitted latency.
Existing GPU/network/service timing parameters and scheduler are unchanged.

MMU advances the existing visibility service before admitting new actions, so a
new mapping receives all32 configured MMU cycles. Responses use a bounded16-entry
sender, gated before consuming a ready waiter. Map and demand share the pending
entry; only one holder grant occurs. Native malformed/stale/wrong-process or full
service admissions return a negative response. Destination capacity for migration
is reserved by the existing driver/allocator, not by trusting a stale PPC snapshot.

Executor bounds: ≤256 distinct decisions, ≤100000 distinct observed request IDs,
one physical action in flight. The caller supplies smaller test limits32/10000.
Native action ledger exhaustion is explicit fatal behavior, never silent eviction
or speculative retry. No general long-running process reset/recycling is claimed.

Logical owner/local-send proxy updates for the current active page are held until
the correlated receipt, while raw observations and MMP learning are retained.
This prevents an ordinary PTE observation from canceling the original proposal
before its true ACK. Existing native-binding tracking still runs. Other pages
continue through the existing stream. Before issue, a canceled pending proposal
is rejected without physical traffic. Cancellation after issue is unsupported.

Success requires real owner/frame/version validation and either a current Ready
visibility token, or P7C complete epoch,4096 unique copied bytes, retained source,
pin, correct destination, and validated barrier evidence. Only then does the
executor call original `Connection.Outcome` with the actual response ID. Mapping
confirms requester mapping; migration confirms owner change without pretending a
stationary P7B1 grant. SourceReleased is always false. Duplicate handoffs and late
duplicate receipts cannot create another action or confirmation.

Checked termination is mandatory: call `RunChecked()` or `Check()` after engine
quiescence. A pending/incomplete operation is an error. Corrupting one actual copy
ACK leaves4032 acknowledged bytes, one write and the PPC proposal pending, owner1,
retained resources and zero success confirmations. No retry, frame release or
unsafe GPU restart is attempted. Engine quiescence alone is not experiment success.

## Milestone/test matrix

Exact commands, environments, exits and raw logs: `results/libra/p08/validated/commands.json`.
Run from root: `python3 scripts/libra-phase8.py --out <new-directory> --final --lifecycle`.
The runner never suppresses unexpected failures; the three tagged future tests
must exit1 and are reported as unavailable capabilities.

| Milestone | Explicit assertions / named tests | Result |
|---|---|---|
| A race | Original `go test -race ... ./benchmarks/mccl`; `TestP8ABufferMetadataConcurrency`, `TestP8ARemoveAdjacentFreedBuffers`, `TestP8AConcurrentRealCopiesAndDisjointFree` | PASS within stated host synchronization scope; original race and compaction failure preserved |
| B before demand | `TestP8BActualPPCMapBeforeDemand`: real candidate VPN4,count4 → original map decision → native32-cycle service → real ACK → later correct remote access; owner/frame unchanged, no new demand visibility fault, zero PMC traffic | PASS |
| B overlap | `TestP8BDemandJoinsProactivePending`: actual demand walk joins already pending proactive service; two waiters, one grant/service, data correct, zero copy | PASS; late candidate, not timely coverage |
| B guards | `TestP8BNativeIdentityAndDuplicateGuards`: stale allocation birth, wrong PID, moving registration, GPU0 rejection; duplicate original handoff and duplicate actual ACK | PASS; one operation/confirmation maximum |
| B owner change | `TestP8BOwnerTransitionDuringPendingIsRejected`: actual registered-page remap/free rejected while pending; original frame/owner preserved | PASS protection; moving registration remains BLOCKED |
| B capacity | Akita `TestP8BMappingServiceCapacity`: one-entry service full, negative second admission, first completes; regular/buddy `TestP8CapacityInspection` | PASS focused native boundary plus actual PPC callers separately |
| C conservative evidence | `TestP8CUnknownEvidenceNeverExecutes`, `TestP8CCancelBeforeIssuePreventsPhysicalAction`; prior P5 unknown-owner/capacity/cost and lifecycle scenarios | PASS; unknowns defer, preissue cancellation executes nothing |
| C observed generation | `TestP8CChangedObservedGenerationRejectsAction`: actual quiescent native remap changes version1→2 without a new candidate observation; original estimate remains linked to observed version1 | PASS after failing-first repair: zero native issues/confirmation; original proposal fails explicitly |
| C OFF | `TestP8BDisabledExecutorDoesNothing`; original P7/P7C OFF and shadow tests | PASS; no active hooks/ports/actions in OFF mode |
| D dirty migration | `TestP8DOriginalPPCDirtyMigration`:64 actual dirty-cache writes, original count/provenance → cost-aware PPC migration → native barriers,64 chunks/4096bytes and full payload hashes → commit → ACK → PPC confirmation. Every destination byte and former owner CU1's refreshed translation checked | PASS one-shot; source retained, owner2 pinned |
| D failure | `TestP8DIncompleteCopyIsFatalDiagnostic`: corrupt one real write ACK; checked run fails closed without premature commit/confirmation | PASS fail-stop assertions; recovery BLOCKED |
| E combined | `TestP8EOnePredictionMapsAndMigrates`: one original Prediction with two candidates, each estimate28, produces map(P) and migrate(U), two actual completions, two confirmations. P stays remote/owner1; U becomes local/owner2 | PASS actual combined connection |
| F physical lifetime | `TestP8FSourceFrameReachabilityDiagnostic` + tagged `TestP8FRequireRetiredPhysicalReferences` | Diagnostic PASS; retirement capability FAIL/BLOCKED |
| F repeated movement | tagged `TestP8FRequireRepeatedMigration` | FAIL/BLOCKED: former owner reads remotely, owner2/pin remains, one actual migration |
| F recovery | tagged `TestP8FRequirePostControlRecovery` | FAIL/BLOCKED: copy_started remains pending; no cancellation/cleanup service |

Tests use the same existing P2/P7C copy assertions. The only shared test helper
change factors the response-release predicate: old callers still demand the
original MMU TranslationRsp; active callers require the actual PageActionRsp for
the exact native epoch request. Data/chunk/hash/barrier assertions are unchanged.

## Correctness bugs and failing-first evidence

1. Original Context.buffers data race and adjacent-freed compaction panic:
   `a/mccl-before.log`, `a/focused-before.log`; coherent lock/compaction repair,
   after logs and final driver/MCCL race pass. No unrestricted concurrent lifetime claim.
2. New duplicate-handoff statistic initially failed its explicit assertion:
   `b-guards-first.log`; corrected accounting without adding operations.
3. New proactive service initially advanced on admission tick (31ns instead of32):
   `b-latency-before.log`; admission moved after existing visibility Tick, same
   configured latency; `b-latency-fixed.log` and five final repetitions verify32ns.
4. Development-only harness field shadowing and old helper's demand-response
   assumption: compile/endpoint assertion logs `b-first.log`, `d-first.log`,
   `d-second.log` preserved. Corrected fixture names and explicit native-response
   correlation; no simulator protocol weakened. Early `b-second` physical.json
   incorrectly serialized a pointer because of field shadowing; it is not
   authoritative. Final captures contain full physical events.
5. The first E-boundary capacity command had a misspelled test filter and ran no
   tests. It is not capacity evidence. Corrected final native-capacity/native-service
   commands and full suites execute both real tests.

6. Final source review reproduced stale observed-generation dispatch after a
   native remap (mapping version1→2). Before repair, the executor used fresh
   version2 with old observation evidence and sent a request which the native
   MMU rejected. There was no false PPC success, but dispatch was insufficiently
   conservative. `observed-generation-before.log` preserves the failing assertion.
   The actor now uses the **existing** pipeline.NativeBindings ledger and rejects
   a mismatch before issue. `TestP8CChangedObservedGenerationRejectsAction` passes
   five focused repeats; the complete `validated/` cohort reruns all integration,
   race, full suites and FIR checks after this repair. `final/` is retained as the
   earlier pre-review cohort, not substituted for repaired-source validation.

Development logs are not substituted for final repaired runs. A/B/C-D/E boundary
commands and final cohort remain separate; existing historical evidence is intact.

## F stopping invariant and precise next task

The delayed-reference diagnostic captures an actual PMC.DataPullReq, completes
the original migration, then replays that old physical request over the actual
PMC/network/DRAM path. Source returns the old64 bytes; destination rejects the
late response with no active matching copy. Current retention is safe. This is a
controlled old-reference injection, not proof that ordinary coherent demand
bypasses invalidation. It disproves treating copy/commit as a source reference-
retirement certificate. No source frame is released or reused by these tests.

| Lifetime domain / actual sources | Missing proof and required next test |
|---|---|
| `akita/mem/vm/{tlb,addresstranslator}` | Translation generation protects fills, not every later physical transaction. AT read/write creation uses PID0. Need frame-lifetime identity plus grant/fill/translation-reference retirement; delay old translation and old physical demand separately. |
| `akita/mem/cache/writeback/{flusher,writebufferstage}.go` and caches | Flush tracks local transactions/writebacks; no shared frame generation or global holder retirement certificate. Delay a dirty eviction across commit and eventual frame reuse with distinct bytes. |
| `mgpusim/timing/rdma/comp.go:fullyDrained`, Akita interconnect | Empty local queues do not prove no late in-network ingress. Need acknowledged admission closure/retired reference accounting; delay remote read/write and stale replies. |
| `akita/mem/dram/memcontroller.go`, `mem/mem/protocol.go` | Inflight physical reads/writes have no frame allocation epoch. Need completion/retirement linkage before physical reuse; delay a DRAM write/read across attempted retirement. |
| `mgpusim/timing/pagemigrationcontroller/{pmc,pmcprotocol}.go` | Destination validates expected copy IDs, source accepts old physical pull without epoch/lifetime proof. Actual late-probe failure saved. Add source-side epoch/frame-bound acceptance and retirement proof before reuse. |
| `driver/internal/{memoryallocator,migrationreservation}.go`, native visibility and epochs | Private reservations and retained source exist, but no complete holder/reference quarantine→retire API. Never use Free(VA) on the remapped VA to release old frame. First validate free+reserved+live+quarantined conservation and late read/write/grant tests. |

The smallest next task is a reviewed frame-token/reference admission and retirement
contract, starting with the reproduced source-PMC late-request boundary and tests,
while retaining frames/pins. A source-only filter is insufficient proof for caches,
RDMA, DRAM or delayed grants. Only after all lifetime gates pass can bounded source
retirement and GPU1→2→1 be considered. Post-control cancellation additionally needs
ACKed admission closure, late-copy/write cleanup, restart/rollback barriers and
exactly-once capacity accounting. F implementation stops at this missing invariant.

## Preservation, results and file inventory

P7C checkpoint exact SHA: `233983aae27f1fa17dfdf626b97e855f7311edbb`, parent
`37eb8c99622ac04ede52d0a2b4d85599ad8296c3`. No Phase8 commit. Both existing v3
modules, sibling Akita replace and dependency hashes unchanged. No scheduler,
TLB hierarchy/replacement, GPU architecture, migration policy, latency/bandwidth
parameter, pin or source-release change. The new explicit control link is enabled
only for the bounded actor. Original shadow decisions still cause no actions.

Full Go suites preserve all existing repair/parser/CU/MMAT/Figure8/maintenance/
estimator/PPC/replay/live-shadow assertions. Original two-/four-GPU FIR runs use
length1024,page4096,serial engine. New physical action audit is separate from P3
demand traces; original P6/P7 shadow equivalence remains tested, not a claim that
P6 can execute active physical actions. Timing and raw repeats are documented in
[08-timing-validation.md](08-timing-validation.md).

Final results:22 successful command groups,3 explicit blocked future-capability
failures; separate full Akita28/MGPUSim31 test packages pass. All12 top-level
active tests pass in each of five fresh runs and under the race detector.
Regular/buddy capacity inspection and native service-full tests both execute
and pass. All ten original FIR verification runs pass. Frozen853 Go/module
file hashes match before/after final execution; all four go.mod/go.sum files
match the checkpoint.

Every changed production/test/script/documentation path and source hash is listed
in [files-changed.json](../../results/libra/p08/files-changed.json). Final raw
commands, logs, complete P3 traces, whole original handoffs, actual action ACKs,
epoch histories, byte hashes and physical event accounting are in
[results/libra/p08/validated/](../../results/libra/p08/validated/). See its analysis.json
for individual measurements, not averages or analytical GPU speedups.
Large task-generated physical/incomplete JSON captures are losslessly stored as
`.json.gz`; their uncompressed byte hashes and compression verification are in
`results/libra/p08/compact-physical.json`. JSONL traces/audits remain complete plain
text. The analyzer accepts both forms; no historical P2–P7C evidence was compacted
or discarded. Total P8 evidence is approximately38MiB.

Paper fidelity still lacks genuine far-fault hardware, authentic local-completion
counters/interrupts, CPU first-touch, paper-equivalent L3/per-GPU GMMUs/NVLink/SM
configuration and matched timed evaluation. No final paper evaluation was run.
