# P9B — synchronization validation

P9A reviewed checkpoint: `637c13b138d126bc69eafadbb864ff924f3c1ee5`.
The barrier table and restart-overlap design below were recorded before the
optimization. Validation is reported separately below; the design is not evidence
that unimplemented page-scoped synchronization or lifetime recovery is safe.

The P9A reproduction rebuilt an identical binary, verified2638 evidence hashes
and879 Go source hashes, reproduced21 accounting files byte-for-byte, and ran
32 fresh processes. All five active trials retain34 proposals,31 copies, two
pre-control rejections, one cancellation,14 timely speculative moves and a
complete-workload loss versus stock. Fresh full suites, native/race repeats and
original FIR2/4×five passed before the10-file checkpoint; no bulk data committed.

## Required barriers and their actual protection

| Barrier/source | Protected state | Why it remains |
|---|---|---|
| Epoch Begin/closeEpoch | PID/VA/allocation/source mapping, unique operation, Ready/pending visibility grants | Atomically closes new grants before any control/copy; committed owner remains source. |
| Private destination reservation | Physical capacity, source/destination PA separation and allocation identity | No pending PTE becomes authoritative; source frame is retained. |
| Both RDMA drain ACKs | Existing tracked inside/outside transactions, pause L1 ingress | Native finite drain, not proof of all delayed ingress or physical-frame retirement. |
| CU flush ACKs | Pending virtual operations, wave/pipeline state and replay | Both GPUs remain participants; no requester is omitted merely because a visibility mapping is Absent. |
| AT discard ACKs | Queued/in-flight translations/physical-operation response correlation | Prevent an old translation/fill from surviving this synchronization chain. |
| Dirty cache flush/invalidation ACKs | Source dirty data before copy and destination cache aliases | Entire existing cache scope preserved. Visibility holders alone do not certify destination frame/cache lifetime. |
| TLB flush ACKs | Existing source/current requester mappings and MSHR fills | All original TLB levels/holders still invalidate. Native birth/mapping checks remain active at lookup/fill/reply. |
| PMC full-page copy ACK |64 unique pulls/writes,4096 bytes and exact operation token | No restart optimization is admitted before successful complete copy. |
| GPU restart ACKs | Caches→TLBs→ATs→CUs ready to execute/replay | Keep the existing internal ordered restart chain. |
| RDMA restart ACKs | Native ingress unpaused, parent/child/current epoch matched | Required before owner commit, even if its work overlaps GPU restart. |
| Commit/Finish | Token revalidation, mapping-version increment, owner publication, reopen visibility, waiter release | All synchronization and copy/restart predicates must hold. PPC waits for real native completion. |

## Holder-scoped omission: not proven

`DemandVisibility.ready/holders` records mapping service and grant state, not
all physical references/cache aliases. `MMU.PageAccessedByDeviceID` is VA-only
prior-owner history, not a holder directory. AT-generated physical requests and
RDMA clones lose page-generation identity; `RDMA.fullyDrained` checks local
transaction arrays, not all delayed ingress. There is no certified per-frame
cache/reference lifetime for reused destination frames. The retained-source
late-reference diagnostic remains relevant. No new directory is introduced.

Therefore no GPU, cache, TLB or drain participant is removed in P9B. General
page-scoped synchronization remains BLOCKED on the precise reference proof above.
This does not stop a narrower change that retains every barrier.

## Narrow default-OFF proposal: overlap independent restart tails

After complete copy, issue the existing GPU and RDMA restart commands together.
Keep both exact parent-ID/source-port/epoch ACK sets. Whichever finishes first
waits at a join; neither set alone permits commit. Keep source ownership and
closed grants through the join, then use the existing native commit/Finish/PPC
receipt path. No new controller, event type, delay or policy is needed.

GPU restart mutates cache/TLB/AT/CU readiness; RDMA restart mutates its separate
paused-ingress state. Earlier dirty flush, translation invalidation and copy
completion already precede both. Migrating-page translations remain rejected
by native binding/visibility checks until Finish, including after a CU resumes.
Unrelated existing traffic may progress, but no source frame is freed or reused.
This is a bounded restart-order refinement, not a physical lifetime/recovery proof.

Canonical epoch snapshots retain the original ordered prefix. If RDMA ACKs
finish earlier, `rdma_restarted` records when that readiness predicate can join
the completed GPU restart barrier. Raw existing causal port records retain the
actual earlier RDMA ACK timestamps; no response is synthesized or timing forced.
Missing either ACK set leaves the epoch incomplete and uncommitted.

## Demonstrated correctness defect found before optimizing

`driver.processEpochACK` checked declared Failure only on copy ACKs; a declared
GPU restart failure consumed an expected success ACK. The original failing
reproducer is `results/libra/p09b/restart-failure-reproducer.log`. A narrow repair
rejects declared failure on any current correlated control ACK, retains its
expected parent/reservation, and latches fail-stop against later positive ACKs.
No rollback, retry or resource reclamation is implemented. The initial unit
fixture's missing passive PMC ports and resulting panic are separately preserved
in `restart-failure-before.log`; that was a test-construction error, not the bug.

## Implemented source changes and exact state ownership

| File/function | Change |
|---|---|
| `akita/mem/vm/migrationepoch.go`: `EnableRestartOverlap`, `RestartOverlapEnabled` | One private default-false flag in the existing native authority. Setup is rejected after authority use or repeated enabling. No change to page identity, native configuration layout, stage order or timing constants. |
| `mgpusim/driver/migrationepoch.go`: `processEpochACK`, `queueEpochRDMARestarts`, `completeEpochRestarts` | After successful full-copy ACK, optionally queue both existing restart commands. Preserve independent exact response-ID/source-port/token sets and join them before calling the original allocator commit and MMU terminal path. Reject declared failures on all correlated control stages and latch fail-stop. |
| `mgpusim/timing/cp/migrationepoch.go`: `beginEpochCommand` | With opt-in, permit native RDMA restart at `copy_complete`; otherwise retain the original `gpu_restarted` prerequisite. Reject earlier, stale and duplicate controls. The existing child ACK correlation/backpressure logic is unchanged. |
| `mgpusim/samples/libra-performance/main.go` | Explicit `-restart-overlap` experiment flag; separate `-stage-submit` FIFO experiment. Both default false. No ordinary FIR workload changes. |
| `mgpusim/samples/libra-performance/causal_audit.go` | End the read-only child-message filter after both actual GPU and RDMA response sets, irrespective of their order. Stock restarts only its actual selected GPU. No new simulated events, IDs, memory transactions or trace-schema changes. |

The original `MigrationToken` owns PID, VA, allocation/mapping generations,
source/destination PA/GPU, epoch and native request ID. The driver's existing
`epochDriverState.expected` maps own the actual in-flight ACK sets. No second
owner, mapping-status table or controller was added. Existing MMU
`processMigrationReturn`/native Finish, `DemandVisibility.closeEpoch`/
`reopenEpoch`, allocator `CommitMigration`, TLB `ValidateMapping`/visibility
validation and the executor's physical-completion receipt remain authoritative.
The original Prediction→PPC Decision→PageActionReq is checked by the existing
ledger and same-stream replay, without reconstruction.

```mermaid
flowchart LR
  A[Reserve pending frame] --> B[Both RDMA drains]
  B --> C[Both GPU flush and invalidation chains]
  C --> D[64 acknowledged destination writes]
  D --> E[Both GPU restart chains]
  D --> F[Both RDMA restarts]
  E --> G[Join all exact current-epoch ACKs]
  F --> G
  G --> H[Commit authoritative owner and mapping version]
  H --> I[MMU Finish and reopen visibility]
  I --> J[Release waiters and native PPC receipt]
```

In serial default mode F remains after E. Under overlap neither branch can
commit alone. A missing or declared failed ACK retains source owner, pending
reservation and closed grants; it does not trigger rollback or retry. Existing
`Driver.CheckMemoryFailures` makes the error/incomplete operation visible to
`Platform.RunChecked`. The three unsupported recovery/lifetime capabilities
remain failures, not successful implementations.

## Why earlier RDMA restart is bounded-safe here

The full drain, CU/AT flush, dirty-cache completion, TLB invalidation and complete
copy precede **both** restart branches. The GPU branch orders caches→TLBs→ATs→CUs;
the RDMA branch independently unpauses its own L1 ingress, validates its drain
token and retains its response under backpressure. Neither changes ownership.
Native epoch validation rejects translations for an active page even after a CU
resumes; visibility remains closed until Finish. Pre-existing physical references
are covered by the retained frame and unchanged flush/drain scope, not by an
invented generation on RDMA messages. The new test's delayed original PMC pull
still reads correct retained-source bytes after commit and is rejected as a late
destination-epoch response. This demonstrates the need to retain the source; it
does not establish frame retirement.

This proof and validation cover bounded two-GPU one-shot operations. They do not
justify dropping a participant, early commit, concurrent shared writes, source
reuse, repeated movement or recovery after synchronization has begun. Stock's
2 ns early MMU response is not adopted as a correctness target.

## Focused validation and preserved failure evidence

Environment for commands below: `GOCACHE=/tmp/libra-phase0-go-cache`,
`GOTOOLCHAIN=local`, `GOMAXPROCS=2`. Commands run from `mgpusim/` unless noted.
Exact command metadata is in [focused commands](../../results/libra/p09b/focused-commands.json).

| Test | Assertions and evidence |
|---|---|
| `TestP9BRestartFailureCannotCommit` | Original test FAIL before repair; five race repetitions PASS after fail-stop repair, before optimization. Negative current-parent ACK is not consumed; later success cannot resurrect the operation. |
| `TestP9BRestartJoinAllACKOrders` | All24 permutations of the two GPU/two RDMA ACKs; source owner and reservation retained until the fourth valid response. Wrong epoch and duplicate ACK rejected. Correct final pinned destination and one native terminal response. |
| `TestP9BRestartOverlapMissingACKAndFailure` | Missing/failed RDMA restart cannot commit after both GPU ACKs. Explicit incomplete quiescent check, no destination release/free/terminal response. |
| `TestP9BRestartAdmission` | Default OFF, reject restart before copy, reject stale epoch and duplicate parent, accept only correct post-copy stage with opt-in. |
| `TestP9BNativeRestartOverlap` | Four real native cases: clean/dirty × requester previously Ready/Absent. Original MMP/PPC fixture executes an actual4096-byte/64-write migration. Two genuine CU requests admitted during reservation wait across the closed-grant interval and complete once with correct bytes. Source owner retained through precommit stages; GPU and RDMA ACK sets both observed; final mappings/pin/grants validated. Old source physical pull traverses the actual network/storage after commit without extra PPC confirmation. Full original pipeline replay agrees. |
| `TestP9BWrongEarlyAndDuplicateNativeCompletions` | Actual native copy plus injected wrong-epoch copy ACK, early MMU terminal and duplicate native completion. Rejections observed, single correct real completion/data/copy preserved. |
| `TestP9BIncompleteCopyStillFailStops` | The original incomplete-copy setup/assertions run with opt-in.63 writes/4032 bytes cannot commit, reopen visibility or confirm PPC. No speculative cleanup. |
| Existing `TestP7CChildCorrelationAndParentBackpressure` | Native parent sender backpressure retains the final real child ACK; wrong child source/duplicate cannot consume the expected response. Existing tests preserved. |

Focused commands:

```bash
go test -mod=readonly -race -count=5 -v -run '^TestP9B' ./timing/cp ./driver
go test -mod=readonly -race -count=5 -v -run '^TestP9B' ./research/libra
```

Both PASS. Native cases are explicitly controlled protocol tests using the
existing diagnostic trigger/proxy-training fixture; they are **not** the real
workload performance result. The matched kernel cohort uses genuine observed
visibility faults and causal lookup counts, with zero synthetic trigger/count/
decision injection. Five native race repetitions preserve every result in
`native-five-race.log`; complete last-repeat traces are in `native-focused/`.

Two initial constructions of the new native test are retained transparently.
`native-first.log` issued CUs too late to demonstrate an actual closed-grant
wait; `native-second.log` added unattributed supplemental L2-bottom clients and
failed the CU-completion checks. A separate preserved two-mode diagnostic
(`supplemental-diagnostic.go.txt`/`.log`) reproduces the same loss in the original
guarded path and the overlap path. Both inject new CU-port traffic while the
CUs are paused, outside the native issue contract: `runPipeline` gates issue,
and `TLB.handleTLBRestart` discards queued old traffic before CU replay. The
extra bottom clients also lack P3 ancestry. This is not accepted genuine-CU or
complete-trace evidence, and it is not hidden or called a passing capability. The final native
case instead admits genuine CU requests during reservation, before flush, and
asserts the original strong waiting/completion/data requirements. No production
MMU/TLB change was made to accommodate the test. The preserved P2E/P2R MMU
interface reproducers remain unchanged and are rerun in the complete suite.
`restart-failure-before.log` is the earlier unit-fixture construction panic;
`restart-failure-reproducer.log` is the meaningful original correctness failure.

## Page-scoped synchronization result and next safety boundary

**BLOCKED: participant omission lacks complete physical-reference information.**
Visibility grant holders cannot certify all source/destination cache aliases,
in-flight translations, old physical RDMA/network/DRAM requests or driver copy
references. Existing native ACKs must remain. The delayed-source test proves
continued reachability, not safe reuse. A separately reviewed next design would
need PID/allocation/mapping-aware physical-reference lifetime and holder evidence
at AT, cache/writeback, RDMA/network, DRAM, PMC and outstanding grant boundaries,
with delayed-reference and dirty/invalidation tests before omitting barriers.
P9B implements none of that larger architectural work.

The synchronization improvement is the narrower restart-tail overlap. Its
complete-workload results, all raw times, same-stream equivalence and regression
gate are in [performance results](09B-performance-results.md). Historical P3,
P7C and full Phase8 remain PARTIAL. Frame reclamation, unpinning and recovery
remain unauthorized/unimplemented. STOP after P9B.
