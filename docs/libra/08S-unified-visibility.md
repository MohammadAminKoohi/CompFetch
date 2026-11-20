# P8S unified visibility — pre-implementation contract

P8R was independently revalidated and checkpointed as PARTIAL (exact SHA in
`results/libra/p08s/checkpoint/`). No lifecycle capability was relabeled PASS.

Call graph: CU→ROB/AT→L1/L2 TLB→shared MMU. Today `finalizePageWalk` sends
non-unified pages to DemandVisibility, but unified pages bypass it and trigger
stock migration. `parsePageAction` maps stationary pages or queues unified
migration. P7C Begin→driver reservation→drain→cache/TLB invalidation→PMC copy→
GPU/RDMA restart→Commit→MMU Finish owns the real migration. PPC owns proposals,
never the native owner. Native page table owns birth/version/owner/PA; visibility
owns requester grants; MMU owns translation waiters; driver/PMC own ACK barriers.

Add one default-false `UnifiedEpochs` option to the existing visibility config.
Only explicitly registered native unified pages use the new service; unregistered
unified pages keep the old path. Registration requires the existing migration
authority. No live conversion of stationary allocations or extra page table.

Extend that same authority with a direct reference to visibility. Begin closes
grants atomically before marking migration active; existing queued demand waits
retain IDs. Native TLB validation denies old binding/token use while closed.
Pre-control abort restores the source view. Success reopens only at Finish,
after all commit barriers and clearing IsMigrating, with new owner/PA/version and
epoch-bound token. Source frames stay retained and the destination stays pinned.
No service timer runs through closure; no incomplete destination is observable.

Pending demand grants may rebase across the completed native epoch, carrying
old-token plus complete epoch proof in the existing trace envelope. Old proactive
requests retain their expected binding and receive explicit failure if stale;
they cannot be falsely acknowledged using a different page version. Reopening
does not turn a demand join into a proactive prefetch. Late old tokens/fills and
copy/control responses remain rejected through native identity checks.

The existing counter may count registered unified pages only with current
committed visibility/epoch eligibility. Admission retires leases and old residuals;
new owner rebinding requires a later real local hit/completion. Accepted physical
decisions retain their frozen admission evidence; retirement must withdraw counts
without canceling an already-issued operation. Add only minimal issued-state
accounting to the existing PPC if the failing integration reproducer requires it.
No threshold, Equation2, stride or maintenance cadence change is planned.

The unchanged stationary streaming FIR remains the primary comparison; original
inputs, striped placement and memory types are retained. Bounded unified tests
prove the new migration capability separately. If online estimates still favor
the owner, report zero migrations and a causal timeline; do not change allocation
semantics or force decisions to produce a migration performance result.

No frame reclamation, repeated movement, post-control recovery, CPU first touch,
cache/DRAM-size/scheduler change or new hardware component. Post-control errors
remain explicit fail-stop. Three original lifecycle capability failures remain.

## Implemented contract and evidence

Reviewed P8R checkpoint: `63e23a5f75801981c196e1cfd40dba1ef52457cc`,
parent `b437b17a2d6bf782cd9503e95067c475668a0751`, branch `LIBRA`.
`checkpoint/review.json`, `p8r-command.json`, `checkpoint-paths.json` and
`checkpoint/regressions/commands.json` preserve the independent source/hash,
analysis-repeat and fresh full-suite/FIR review. P8R remains historically PARTIAL.
Only intended code/docs/compact metadata were committed; no archives/binaries.
P8S changes are uncommitted. The pre-implementation contract above is retained.

### Native lifecycle and state ownership

`DemandVisibilityConfig.UnifiedEpochs` is false by default. Registration of a
unified page requires two GPUs, an existing native epoch authority, valid
unpinned GPU backing and an allocation/version-1 native binding. No live
conversion of stationary pages is allowed. The physical executor remains bound
to one PID; cross-PID tests check rejection/isolation, not arbitrary process
teardown safety. Unregistered unified pages still use the stock epoch path.

```text
Absent -> PendingGrant -> Ready
                   native Begin
Ready/PendingGrant -> ClosingForMigration -> PendingMigration
    source remains committed; old Ready unusable; service clocks frozen
    private destination reservation -> real drain -> cache/TLB invalidation
    -> PMC copy and all writes acknowledged -> GPU/RDMA restart
    -> native Commit -> MMU Finish -> ReopeningCommitted -> Ready/new grants
```

`MigrationEpochs.Begin` calls visibility closure atomically before active
publication. Its token is PID/aligned VA/allocation birth/source mapping version/
source owner/PA/destination/epoch/request ID. The native table remains the sole
owner/PA/version authority; the added pointer references the existing visibility
service, not another page table. Lock order is epoch -> visibility -> native
table; visibility never acquires the epoch lock. No scheduler events are added
for closure, proof validation, observation or counter bookkeeping.

At native `Finish`, only actual completed barriers and a matching committed
binding reopen grants. Ready state is replaced by the new owner's Ready state;
former owners must obtain the new remote binding. Pending demand identities
remain in the same bounded service queue, with the full existing mapping-service
latency restarted against the new version. An old demand fault can complete
with a `previous_token` and complete native epoch proof. A proactive operation
whose expected version became stale receives a correlated failure. Compatible
demands merge; no duplicate success, fictitious fault or optimistic PPC receipt
is emitted. Admission during closing is held, not granted the source token.

Every unified TLB lookup/fill/response now checks both native mapping identity
and requester visibility. Retained source storage never makes an old token
valid. Old mapping/grant fills cannot consume a correctly correlated outstanding
MSHR. Permissions and requester IDs are checked even while closed.

Pre-control rejection restores source visibility through the existing Abort/
Finish path. Incomplete post-control copy leaves the epoch and grants closed;
it does not commit, restart speculatively or acknowledge PPC success. Source
frames remain retained and destination pinning is unchanged. Late source-frame
physical reachability remains a **blocked retirement capability**, not a newly
claimed rejection guarantee. Destination-copy, control, mapping and grant stale
responses are checked separately. General after-use free/reuse remains blocked;
cold reset/reallocation changes birth and incarnation and rejects old evidence.

### Counts and original policy connection

`LocalCounter.current` accepts a unified page only through the same service's
read-only `CommittedBinding` check. Existing leases bind GPU/CU/PID/way/VPN/
monitor generation/allocation/mapping version; the one-shot version identifies
the committed native epoch without inventing a parallel counter. Native epoch
admission retires a monitored source lease, residual and MMAT known estimate;
late samples are stale. A later actual completed new-owner local L1-hit
representative binds a fresh lease. Remote accesses and uncompleted hits do not
count. Representative way estimates may refer to a different monitored VPN;
that provenance is retained rather than relabeled as an exact future-page count.

The existing PPC now records the native request ID only after actual epoch
admission. Retiring count evidence must not cancel an already accepted physical
operation. This marker changes neither owner nor equation, and is cleared at
actual outcome resolution. Full replay exposed a missing clear: later demand
observations stayed held offline. `replay-difference.log` preserves that failure;
`replay-after-clear.log` shows exact whole-audit/MMAT/estimator/PPC/native-binding/
counter equality after repair. `TestP8SNativeAdmissionRetirementAndResolution`
checks retirement and terminal cleanup for success/failure/timeout/cancel of
the logical ledger; the last three do not claim native post-control recovery.

The approved live caller enables `Collector.Config.PolicyEpochs` together with
unified visibility and local counting; those real admission observations must
reach the existing pipeline before lease retirement. A counter/active caller
must not omit that event source. Both approved fixtures and the workload caller
exercise this complete configuration; arbitrary independently configured
consumers are not a validated activation mode.

Actual policy epochs are opt-in P3 observations, classified
`policy_single_migration_epoch`, never stock demand faults. They retain native
ActionID, original request/root/GPU/CU/PID and complete barrier snapshots. A
predicted target VPN may differ from its originating demand VPN; only this
explicit policy event permits that difference. Pending-demand rebase proof and
old JSONL files are parsed by the same strict parser. The actual original
Prediction and Decision reach the existing executor unchanged. No new predictor,
estimator, coordinator, page table, controller or replay implementation exists.

### Focused validation matrix

| Requirement | Explicit tests and scope | Result |
|---|---|---|
| A/B: Ready grant, unified eligibility, closure | `TestP8SUnifiedVisibilityClosesAndReopens`; `TestP8SReadyOriginalPPCMigration` with a real prior GPU2 remote grant and later native move | PASS |
| C: pending demand/proactive/CUs | `TestP8SPendingDemandMapAndStaleGrant` exercises all pending identities; `TestP8SMultipleCUsAfterRestartBeforeCommit` holds two actual CU requests until Finish | PASS; queue/proactive rebase isolated in VM plus actual CU integration |
| D: late grant/fill/count/physical responses | `TestP8SRejectOldGrantWithCurrentMapping`, strict bridge tests, counter test; preserved P7C/P8 duplicate/stale copy/control tests | PASS for these identities; source-frame retirement remains BLOCKED |
| E: PID and birth isolation | `TestP8SPIDAndColdAllocationReuse`, preserved P7C wrong-PID/ABA and process-safe regular/buddy allocator tests | PASS within cold reset; general live reuse unsupported |
| F: dirty4096B, barrier ordering | `TestP8SDirtyUnifiedEpoch` checks every byte,64 chunk acknowledgements, real drain/invalidation/copy/restarts/commit, native receipt | PASS |
| G: remote PTE is not local data | `TestP8SOriginalPPCUnifiedPTEOnly`, one real original PPC map, owner1 unchanged, actual RDMA read, zero PMC bytes | PASS |
| H: preflight failure / incomplete control | `TestP8SPendingGrantAndAbort`, old native OOM/reservation/rejection cases, `TestP8SIncompleteCopyClosesVisibility` | PASS for rejection and explicit fail-stop; recovery BLOCKED |
| I: OFF and stationary preservation | Preserved deterministic OFF/noninterference, P7B1/P8Q/P8R tests, both full suites and original FIR2/4 | See final command manifest; no new default enabled |
| J: retire/rebind | `TestP8SCounterRetiresAndRebinds`: source4, requester28 acquired causally; retirement makes old count unknown; new owner4 after four real local hit/completions | PASS |
| K: original MMP/PPC/native connection | Ready/dirty/counter/PTE tests use actual CU learning and original objects; controlled triggers labeled synthetic; no reconstructed prediction | PASS controlled Tier-1, not a genuine benchmark migration |
| L: complete stream replay / physical accounting | Whole original audit and all component states compared for Ready/dirty/counter/PTE; `TestP8SUnifiedLiveShadowReplay` uses original P6 replay; real FIR shadow check | PASS for captured applicable stream; see workload report |

No preexisting assertion was removed. An initial new-owner counter fixture
had only three eligible hits because its first request missed after invalidation;
`counter-first.log` preserves that failure. The corrected test explicitly warms
translation, then requires four actual hit/completions; no miss is fabricated
as a counter increment. The first new pending-CU fixture injected
requests directly into a paused CU/ROB during copy, a path the kernel scheduler
cannot admit. `ROB.restart` legitimately clears queued traffic in that paused
fixture. Its source and failure are preserved in `paused-cu-admission-first.go.txt`
and `pending-native.log`/`mgpusim-first-full.log`. The corrected test admits at
actual `gpu_restarted`, still before RDMA restart/commit, and asserts held
visibility, exact single completion and completion after Finish. No CU/ROB
production behavior or older test was changed. Direct VM tests cover requests
during the entire closed interval.

New native tests and parser/PPC tests run five times with race detection; all
seven simulator-integrated P8S cases run five uncached repetitions plus race
detection in the existing regression runner. Raw commands and test logs reside
in `results/libra/p08s/`. `controlled-analysis.json` records25 physical case/run
summaries and every migration barrier; it is derived from the original captures.

Example first Ready move, nanoseconds: admission11351, reservation11501,
drain12095, invalidation13160, copy start13161, copy complete14342, GPU restart
15406, RDMA restart/commit16000, MMU Finish16151, PPC success16153. Full native
latency4800ns; copy1181ns. Repeated Ready latencies4800,4800,4762,4758,4758ns.
Dirty4811,4765,4813,4811,4811ns; modeled-counter4754,4800,4798,4800,4800ns.
All transfer4096B, keep source and pin destination. Variability persists; copy
time is not full migration cost and these controlled costs are not workload speedup.

### Source inventory

Production files:

- `akita/mem/vm/demandvisibility.go`, new `demandvisibility_epoch.go`: existing grant lifecycle, default-OFF eligibility and epoch closure/reopen/proof.
- `akita/mem/vm/{pagetable,migrationepoch}.go`: direct existing-service reference and native Begin/Finish coupling.
- `akita/mem/vm/mmu/{mmu,migrationepoch,pageaction}.go`: demand routing, binding-bearing replies, policy epoch hooks and guarded mapping actions.
- `akita/mem/vm/tlb/tlb.go`: combined epoch/visibility lookup/fill/response checks.
- `mgpusim/research/libra/pipeline/{localcounter,pipeline}.go`: committed lease eligibility/retirement and native admission accounting.
- `mgpusim/research/libra/ppc/{types,lifecycle}.go`: one accepted physical-request marker, frozen active proposal and terminal cleanup.
- `mgpusim/research/libra/trace/{collector,jsonkeys,migration,schema}.go`: authentic policy epoch correlation and strict nested/rebased grant proof.
- `mgpusim/research/libra/active/executor.go`: migration-only diagnostic execution mask; original PPC mapping decisions remain visible and withheld, not reclassified.
- `mgpusim/samples/libra-performance/main.go`: explicit epoch flag, existing executor modes/counter validation, actual capacity reporting; unchanged streaming input/placement.

Tests: new VM and TLB `unified_visibility_test.go`; modified existing
`research/libra/active_test.go` fixture only; new `unified_visibility_test.go`,
`unified_replay_test.go`, `ppc/native_admission_test.go`,
`trace/unified_visibility_test.go`. Task helpers: `scripts/libra-phase8s-analyze.py`
and `results/libra/p08s/run-workload.py`. Complete hashes/paths are recorded in
`results/libra/p08s/files-changed.json`.

This closes the demonstrated one-shot moving-visibility interface gap. It does
not validate reclamation, repeated migration, post-control rollback, authentic
paper faults/counters or paper architecture. Historical P3/P7C/full P8 remain
PARTIAL. See [metrics contract](08S-metrics-contract.md) and
[workload results](08S-workload-results.md) for the independent performance gate.
