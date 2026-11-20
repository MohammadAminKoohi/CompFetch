# P9J native migration lifecycle

P9J joins source-PMC admission, global retirement, checked reclamation, unpinning,
repeated native movement and the original active LIBRA pipeline. Final validation
and real-kernel results are recorded below; controlled native tests and genuine
ISA policy experiments are separate evidence classes.

**COMPLETE within the supported serial global two/four-GPU lifecycle.** Actual
source retirement, allocator release/reuse and repeated native movement pass.
The existing active executor supports later ownership decisions. The genuine
changing-demand workload selects no second migration; that policy result is
distinct from the demonstrated physical and controlled original-PPC capability.

## Entry checkpoint

Branch LIBRA. P9I's 41 intended file hashes and final results were reviewed;
focused native/selected-destination checks and local race checks passed again.
The reviewed 42-file P9I checkpoint (including its small manifest) is
`588100652f86ab84cc36d77b21f1933e77b638ae`, parent
`7f5e49ce5e641b2d7dfb8fc92feee139e9c2b3b3`. No bulk traces, binaries, archives,
unrelated user files or the pre-existing RAW_EVIDENCE.md deletion were committed.
P9J remains uncommitted for review. Exact entry status is in
`results/libra/p09j/checkpoint/`.

## Integrated native contract

1. P9I closes all registered CU/AT producers, joins all participants, drains
   accepted physical traffic while consumers run, completes the final dirty
   flush and TLB invalidation, and establishes a stable source snapshot.
2. Every source PMC validates a DataPullReq **before creating a physical read**.
   Its token must equal the current copy-stage epoch: PID/VA, allocation birth,
   mapping version, epoch, original request ID, source GPU/PA and destination.
   The authoritative binding, actual source/destination PMC ports and aligned
   64-byte span inside the exact4096-byte source must match.
3. Source correlation is bounded to64 chunks of the current epoch. Duplicate
   IDs or duplicate offsets cannot initiate another read. Each entry retains
   its real memory-controller port and requester until its matched memory
   response is returned. Wrong/duplicate/short memory responses earn no credit.
   A new epoch cannot replace unfinished source work.
4. After the real destination4096-byte write ACK, before any GPU restart, the
   existing driver calls RetireSource. It requires P9I's actual global physical
   idle predicate **and** all source-PMC queues/physical links idle **and** the
   exact source's64 real read/response descendants completed. This is not an
   ACK-count-only certificate or a delay. The now-closed copy-stage admission
   prevents queued late/duplicate pulls from creating another physical read.
5. All required native GPU/RDMA restart acknowledgments still join. The existing
   allocator commits the destination mapping/version, then releases precisely
   Token.SourcePA under its lock and the token-checked authority. Source identity,
   logical aliases and reservations are checked. No logical FreeMemory(PID,VA)
   is used to release the source. Duplicate/stale commits cannot release twice.
6. Native Finish clears destination pinning **only** after actual source release.
   It clears IsMigrating and reopens requester-local visibility with the new
   mapping generation. Old grants remain invalid; pending grants incur the
   existing full mapping latency. The same allocation birth can then start a new
   epoch from its current owner/PA/version. No source may be released by an
   incomplete or failed epoch.
7. The existing executor confirms the original decision only after native Finish
   and any required distinct requester's timed remote grant. Outcome.SourceReleased
   is the native receipt's actual release, so the existing PPC capacity accounting
   credits exactly the returned frame. Prediction objects, requester and selected
   destination remain distinct. The MMP, estimator and PPC decision rule are reused.

`SourceRetired` and `SourceReleased` plus native timestamps are optional extensions
of the existing typed epoch evidence. Old retained-source traces remain valid.
Strict evidence checks reject missing/inconsistent lifetime barriers and unsafe
unpinning. No fake far fault, independent page table, coordinator, request tracker
outside the source PMC, migration controller or replay engine is introduced.

Global quiescence excludes valid old CU/cache/RDMA/DRAM descendants. Source-PMC
validation closes its additional physical-read producer. Native AT/TLB generation
checks prevent delayed old translations from issuing another old physical request.
This proof relies on the existing serial global protocol and registered physical
paths, not arbitrary host reinjection of uncorrelated PA writes after the cut.
Source reads admitted before closure remain tracked; they are not dropped to make
retirement pass. An unreturned response leaves the operation incomplete/fail-stop.

## Supported/default and compatibility paths

Active.Attach enables the checked lifecycle automatically for supported two/four
GPU migrations. P9B restart-tail overlap remains available. Hardware capacity,
address layout, caches, page size, network and timing constants are unchanged.
There is no page-scoped concurrent execution.

`-legacy-migration=true` explicitly selects the retained/pinned historical active
protocol for compatibility diagnostics. Ordinary production experiments use the
safe default. The source-only unsafe diagnostic switch cannot bypass protection
when lifecycle mode is enabled, and lifecycle setup rejects it. Historical P9H/P9I
counterexamples are preserved as explicit legacy experiments; new positive tests
exercise supported retirement/reuse. The original strict P8F retirement and second
movement assertions now run the supported lifecycle and pass. Recovery remains
an intentionally failing requirement.

Native unified allocation and single-page migration reservations return individual
frames in both existing allocators. Tests verify regular and buddy capacity,
duplicate release rejection, same-VA PID isolation, wrong births, real frame reuse
and pre-control OOM followed by a new-epoch retry. A proposed grouped-buddy PPC
extension was discarded: the actual unified path reserves individual pages. Its
failed hypothesis evidence is preserved; no PPC production change is retained.

## Test evidence and boundaries

- Source admission failing-first: stale, wrong-birth/version/epoch/source/port
  and duplicate requests previously created physical reads. The repaired test
  also covers PID, original request identity, missing token, spans/overflow and
  duplicate offsets under different IDs.
- Controlled actual native path: clean/dirty GPU1→GPU2→GPU3→GPU1; constant PID,
  VA and allocation birth; mapping versions1→2→3→4;64 physical reads and4KiB
  acknowledged per copy; all four participants in each of five control joins;
  correct full-page data; four pending CUs complete once; old grants invalid;
  source retirement precedes restart and release follows commit.
- Native reuse combines a pre-closure delayed physical write, dirty snapshot,
  source release, a different allocation birth using the exact old PA, stale
  pull replay, later global flushes and final independent data checks for both
  allocations. Its existing32MiB allocatable quota is an explicitly labeled
  allocator-exhaustion correctness fixture; physical HBM geometry stays4GiB.
  Real workload experiments use the unchanged default4GiB profile.
- The native reuse fixture fills a prospective return destination, verifies safe
  rejection without copying or ownership change, frees eligible independent
  pages and completes the later move with a fresh epoch.
- Source-read ACK and destination-write ACK loss cases fail closed with source
  ownership, source retention and zero PPC confirmations. They establish no
  general post-control recovery.
- Controlled original pipeline: actual CU observations, original MMP/estimator/
  PPC/executor and explicit synthetic triggers/maintenance select successive
  native moves; exact entire audit, MMAT, estimator, native bindings and PPC
  state match the existing replay. These are not ISA prefetch-performance results.
- Existing requester2/selected-destination3 clean/dirty fixtures also run with
  reclamation enabled: real copy toGPU3, valid remote requester2 mapping,
  subsequent local/remote data checks and native completion before confirmation.

## Genuine four-GPU changing-demand experiment

One fixed profile reuses the original same-region FIR ISA workload:32 shared
unified pages initially onGPU1,32 producer kernels,128 local-training kernels
per consumer, then128 shared-input kernels each onGPU2, GPU3 andGPU4 in that
fixed order. It performs the same800 useful kernels and819200 verified output
values as the fan-out control. Input, allocation order, original costs370/4648ns,
threshold4, maintenance0, default memory/network and useful computation are fixed.
Only consumer order changes for this separately labeled profile. No predictions,
counts, triggers, decisions or native outcomes are injected into the real runs.

Original two-GPU handoff, four-GPU independent pairs and same-region sharing are
separate regressions. Full simulated times and outputs are preserved; this is a
functional lifecycle study, not a speedup search or broad benchmark campaign.

| Genuine ISA run | Verified values / logical completions | Completed migrations / reclaimed frames | Completed mappings | Full simulated ns |
|---|---:|---:|---:|---:|
| Original two-GPU handoff |294912 /96768|31 /31|0|1933245|
| Original four-GPU pairs |589824 /193564|62 /62|0|3849967|
| Original four-GPU same region |819200 /268800|31 /31|156|5288971|
| Fixed changing-demand active |819200 /268800|31 /31|156|5296285|
| Fixed changing-demand shadow |819200 /268800|0 /0|0|5205521|

All final native copies acknowledge exactly4096 bytes; all real source releases
match current allocation/mapping/owner chains and native capacity conservation.
The first two profiles retain34/68 proposal populations,31/62 completed moves,
2/4 pre-control failures and1/2 cancellations. Same-region and changing profiles
have35 migration proposals,31 completions,3 failures and1 cancellation, plus156
completed mapping proposals. Nothing unfinished is reported as success. Their
actual outcomes and all participant ACK IDs are in `analysis/native-ledger.json`.

There are14/28/14/14 completed speculative migrations in the active rows, all
later used locally and timely; remaining17/34/17/17 are initiating-demand moves.
For the new changing profile, data-prefetch accuracy is14/14. Its matched shadow
has96 remote-demand page/destination lifetimes and24576 eligible logical data
accesses: timely page coverage14/96, access coverage3584/24576, both14.58%.
This denominator includes GPU3/GPU4 remote demands; it is not the two-GPU43.75%
denominator. PTE mappings are never counted as resident data or speculative
migrations. Baseline/active logical data-request multisets and outputs match.
RDMA demand transactions are16640 active versus24576 shadow, but active full
time is90764ns longer. These are single functional repetitions; no statistically
supported speedup, stock-relative benefit or performance improvement is claimed.

The changing profile has54 genuine Tier-1 triggers and zero synthetic triggers.
After the first move of31 pages toGPU2, GPU3/GPU4 make62 original PPC evaluations
for those pages. All choose mapping only with `recent_migration`; maintenance
remains0. In58 evaluations owner/requester way estimates tie60/60; in4 they are
56/60. Equation2 gives0 or1480ns, both below4648ns even without the recency guard.
No second migration is selected. These are causal regional MMAT estimates, not
exact future per-page demands. We do not force a different decision or cadence.
The complete62-decision evidence is `analysis/changing-after-first-move.json`.

## Final validation and reproduction

| Check | Result |
|---|---|
| Separate `go test -mod=readonly -count=1 ./...` in Akita / MGPUSim |PASS,29 /34 tested packages|
| Focused source/allocator/epoch/native/executor/parser tests; native repeats |PASS; source rejection, actual reuse, clean/dirty1→2→3→1, partial copy and lost source ACK|
| Native/driver/allocator/CP/PMC/trace and pilot race diagnostics |PASS; exact arguments in `validation/commands.json`; Akita authority/P9I races also PASS|
| Original retirement and repeated-migration capability assertions |PASS on supported lifecycle; original assertions retained|
| Original FIR2/4 CPU verification |PASS; final13431 /16331ns|
| Complete original live/offline audit and state |PASS on all5 genuine captures:261847 /523120 /736455 /736455 /740974 records|
| Post-control recovery / asynchronous AT fence / full-aperture routing |FAIL/BLOCKED capability requirements preserved; expected exit1, not ordinary suite successes|
| Legacy P9H retirement-boundary counterexample |Still fails on explicitly old synchronization; comparison only, not the supported lifecycle result|

Replay compares every pipeline audit row/hash plus full MMAT, PPC page state,
counter, estimator and stream summaries. Released-source outcomes require the
captured actual completed native epoch. Controlled repeated-move integration
also checks complete native binding/replay state. No alternative replay is used.

Run `python3 results/libra/p09j/run-validation.py` for the scoped suites/negative
capabilities/FIR; `python3 results/libra/p09j/run-workloads.py` for sequential ISA
captures; then `python3 results/libra/p09j/analyze.py`. Exact replay argv, cwd and
exit codes are in `replay/commands.json`, workload commands in `workloads/*-command.json`.
The known experimental negatives are deliberately invoked separately.

`source-failing-first.log`, `lifecycle-failing-first.log` and
`parser-failing-first.log` preserve the original reproduced defects. Early setup,
fixture, discarded capacity-hypothesis and analysis-shape failures are retained
and distinguished from final safety results. No outstanding native request was
deleted or acknowledged artificially. Lost source-read and destination-write
ACKs remain incomplete with retained sources and no PPC confirmation.

## Changed-file inventory and scope

Production: Akita `mem/vm/{migrationepoch,migrationlifetime,migrationobservation,
demandvisibility,demandvisibility_epoch}.go`; MGPUSim
`timing/pagemigrationcontroller/{pmc,pmcprotocol,source_lifetime}.go`,
`driver/migrationepoch.go`, `driver/internal/migrationreservation.go`,
`samples/runner/migrationlifetime.go`, `research/libra/active/executor.go`,
`research/libra/trace/migration.go`, `samples/libra-performance/{main,shared}.go`.
The existing `results/libra/p08v/replay.go` only gains actual lifetime-evidence
validation. New/updated tests, scripts, documents and hashes are enumerated in
`results/libra/p09j/source-inventory.json`.

MMP/MMAT, estimator, PPC production, dependency files, scheduler, caches, DRAM and
network have no changes. Token metadata is functional native correlation; this
phase adds no modeled CPU/control-header overhead and makes no hardware-fidelity
performance claim. The real executable/source hashes are frozen in
`workloads/freeze.json`; two subsequent Go comment corrections are documented
separately and change no executable behavior. Raw evidence is losslessly
compressed with its original-content hashes; no bulk archive is staged.

## Remaining limits

General post-control recovery, page-scoped asynchronous execution/AT fencing,
full-aperture routing and paper-equivalent faults/counters/translation hierarchy
remain unsupported. Historical Phase3 remains PARTIAL. Native/action/trace ledgers
remain bounded; broader workloads need reviewed existing limits and allocation
contracts. No eight-GPU activation, new hardware, policy tuning or final paper
campaign is included.

The next appropriate task is a bounded four-GPU evaluation using this safe
default path, with fixed declared maintenance/cost assumptions and matched
stock/visibility baselines. Broad **unrestricted** migration is not certified:
supported unified allocation/visibility contracts, registered serial paths,
operation limits and routing aperture must be respected. A real policy-selected
second move is not yet demonstrated by this unchanged-policy ISA profile.
No additional lifecycle implementation phase or benchmark campaign was started.
