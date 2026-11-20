# Phase 2R — memory correctness repairs and revalidation

**Gate: P2R CORE PASS — Tier-1 limitations remain.** R1/R2/R3 and both original
failing reproducers pass. Both full module suites and original FIR verifiers
pass. Safe source-frame reclamation (R4) and repeated migration (R5) remain
**BLOCKED**. Phase 3 has not started; no LIBRA mechanism was implemented.

## Baseline, authorization and preservation

Branch **LIBRA**, commit `b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged.
The user explicitly authorized the bounded MMU/TLB/allocator repairs in Phase 2R.
No tracked/staged changes existed at entry; Phase 2 harness/docs/evidence were
untracked. The current user archive is `lll.zip`; no archive was changed.
[initial.json](../../results/libra/p02-repair/initial.json) records exact initial
Git status, stashes and hashes. The roadmap, STATUS, complete Phase 1/2 reports,
failing tests, original raw failures and actual implementations were reviewed.

Installed Go is 1.22.2; MGPUSim remains module v3, Akita requirement
v3.0.0-alpha.31 with `replace ... => ../akita`. Both go.mod/go.sum pairs are
unchanged. Akita **source** changes are explicitly listed below. No dependency
upgrade, branch switch, GRIT merge, scheduler rewrite, architectural/timing
parameter change or pin removal occurred. Configuration remains two GPUs
(IDs 1/2), 64 CUs/GPU, shared MMU, existing two TLB levels/network, 4096-byte
pages, GPU-resident initialization. Four GPUs are used only for the original
FIR regression. CPU device 0 is bookkeeping.

Both failures were reproduced before repairs. New evidence is exclusively under
[results/libra/p02-repair/](../../results/libra/p02-repair/).
Original `results/libra/p02/`, both original failing test files, and prior reports
are preserved byte for byte; verification is in `final-validation.json`.
No commit was made. STATUS is intentionally updated.

## A. Root causes and repairs, in execution order

### R1 — PASS: active-copy barrier and final response state

Affected source: [akita/mem/vm/mmu/mmu.go](../../akita/mem/vm/mmu/mmu.go),
`finalizePageWalk`, `sendMigrationToDriver`,
`markPageAsNotMigratingIfNotInTheMigrationQueue`, `sendTranlationRsp`,
`processMigrationReturn`, and new helper `pageHasActiveMigration`.

The existing driver `preparePageForMigration` publishes destination PA/owner
before copying. The MMU removed its active transaction from `migrationQueue`,
then allowed a queued same-owner/pinned request to return before checking the
active copy. Queue-only state cleanup compared physical addresses even though
migration changes the address. It could also clear IsMigrating while copying.
`sendTranlationRsp` omitted a sender-capacity check. Completion built a PTE
response before clearing IsMigrating/setting IsPinned.

Correction: reuse existing `isDoingMigration/currentOnDemandMigration` as the
active-copy record, identified by **PID and canonical Page.VAddr**, separately
from queue membership. Both page-walk finalization and queued service respect
that record. Queue scanning skips blocked active-page waiters; unrelated ready
requests remain serviceable, and only one physical migration is active. The
queued response checks capacity before removal. Completion retains its message
and active state if the response buffer is full; after the real driver copy
acknowledgement it commits final flags before constructing the response, then
clears the active record. Pinning remains enabled. No arbitrary delays are used.

Correctness boundary: driver `processPageMigrationRspFromCP` responds to MMU
only after CP/PMC report all destination writes complete. The driver still
publishes early; the MMU now prevents translation consumers from observing an
incomplete destination. Its internal published owner is not a new atomic
ownership API. A raw page-table inspector during copying must heed active state.

Evidence: `baseline-mmu.log` fails on stale data/order; **`r1-integrated.log`
passes the unchanged original reproducer before R2 exists**, proving this was
fixed by migration gating rather than rejection of the supplemental response.
`r1-unit-3.log` tests three waiters, full sender/retry, correct final mapping and
flags, PID/VA isolation, unrelated progress, and exactly-once responses.
`r1-correlated.log` tests three separately identified MMU requests during the
actual copy, checks every corresponding reply and destination bytes.

The supplemental request deliberately bypasses normal L2 MSHR merging. Natural
extra-MMU-request reachability was not established through ordinary two-GPU
kernels. Ordinary merged destination reads, source reads, native CU shadow replay
and concurrent readers also pass. Independent MMU clients receive valid,
correctly correlated replies after copying; they are not simply rejected by MMU.
R2 subsequently drops replies that do not belong to an L2 MSHR.

Side effects: a source-side translation reaching MMU while its page is migrating
now waits for the committed mapping and may resume as remote. This intentional
ordering change prevents access through a transient page. Normal unmigrated
walk latency, data paths and configured capacities are unchanged. Queue scanning
and PID/VA comparisons add host bookkeeping, not simulated latency parameters.

### R2 — PASS: correlate replies and invalidate response state

Affected source: [akita/mem/vm/tlb/tlb.go](../../akita/mem/vm/tlb/tlb.go),
`parseBottom`, `performCtrlReq`, `handleTLBFlush`.

Previously PID/VA alone selected an MSHR: a stale or mismatched response could
fill the cache and complete a newer miss for the same page. Flush reset MSHRs
but retained `respondingMSHREntry`; it could later release a stale PTE. Control
requests were retrieved before their ACK send succeeded, losing requests under
backpressure.

Correction: match `rsp.RespondTo` to the existing merged entry's
`reqToBottom.ID` **before** eviction, cache update or MSHR removal. Unmatched or
no-entry replies are consumed without modifying the legitimate miss. That miss
remains available for the valid reply; no new retry policy or timing is invented.
A permanently malformed lower service that never supplies a valid response is
not repaired by this guard. Flush clears the pending response population as
well as MSHRs, consistent with the existing CU discard/replay protocol. Flush
and restart controls are consumed only after successful ACK, preserving retry.

`r2-unit.log` passes correct/incorrect/stale IDs, duplicates, three merged
requests, top-response backpressure, unrelated translations, stale reply after
flush/restart, and failed-ACK retry for both controls. Legitimate replies after
invalid ones still complete. `r2-integrated.log` reruns R1, correlated clients,
clean/dirty migration, pending/replay and concurrent readers successfully.

Existing tests were strengthened where their fixtures encoded the old bug:
MMU completion now expects committed flags and one final update; the TLB valid
reply fixture now stores its actual bottom request rather than an empty ID.
Neither original Phase 2 reproducer was edited.

### R3 — PASS: atomic capacity reservation and Free bookkeeping

Affected source: [mgpusim/driver/internal/memoryallocator.go](../../mgpusim/driver/internal/memoryallocator.go),
`allocatePages`, new `reservePages`, `removePage`; and
[devicememstateinterface.go](../../mgpusim/driver/internal/devicememstateinterface.go),
`deviceMemoryStateImpl.allocateMultiplePages`.

Before: `allocatePages` allocated and inserted pages incrementally. A panic on
frame two left frame one mapped/consumed while the virtual cursor did not advance.
A new process state could also be published on failure. Regular batch remap
consumed frames one at a time without enough capacity. Free retained an allocator
mapping after returning its frame, allowing an accidental second Free.

Correction: reserve **all** frames under the existing allocator mutex before
publishing any PTE or process cursor. If physical allocation panics, return all
reserved frames and restore unified-device selection cursors, then re-panic.
Regular rollback restores free-list order; buddy rollback uses its existing
single-page return/coalescing support. No mappings have been inserted yet.
Regular batch allocation checks available count before any consumption; buddy
batch allocation already searches for a sufficiently large block before mutation.
Successful batch-remap placement is preserved. Free removes the allocator entry
before exposing its returned frame for reuse, so double-free fails explicitly.

Tests cover the two actual memory states at the preserved **4096-byte page size**:
exact fit, one-short failure, failed two-page allocation with one free frame,
existing mappings, retry and cursor, fresh-process failure, insufficient remap,
valid remap retry, full single-page replacement, Free accounting/double-free,
and unified-device cursor rollback. `r3-unit-2.log` passes all existing allocator
specs and these tests, including unchanged `TestP2H/partial_allocation_rollback`.
MMU/TLB and integrated tests pass again after R3.

No broad error API change: out-of-memory remains a panic, now without partial
capacity/mapping publication for the tested paths. No eviction, oversubscription
or migration-cancellation protocol was added. Host reservation bookkeeping uses
O(requested pages) temporary storage. Buddy's pre-existing non-4-KiB limitations
were not redesigned. This is an allocation/capacity repair, not authorization to
call allocation/remap APIs on malformed virtual ranges or concurrently modify
the page table outside their existing contract.

## B. Code inventory

Production modifications are limited to these four files:

| File | Purpose |
| --- | --- |
| `akita/mem/vm/mmu/mmu.go` | Stable active-page gating, queued-response capacity, committed completion flags |
| `akita/mem/vm/tlb/tlb.go` | Bottom response correlation, flush response-state cleanup, control retry |
| `mgpusim/driver/internal/memoryallocator.go` | Frame reservation/rollback, delayed cursor publication, remove stale Free entry |
| `mgpusim/driver/internal/devicememstateinterface.go` | Atomic regular-state batch allocation capacity check; gofmt of that file |

Tests modified: `akita/mem/vm/mmu/mmu_test.go`,
`akita/mem/vm/tlb/tlb_test.go`. Tests added:
`akita/mem/vm/mmu/migration_repair_test.go`,
`akita/mem/vm/tlb/response_repair_test.go`,
`mgpusim/driver/internal/allocation_repair_test.go`,
`mgpusim/research/libra/repair_test.go`.

Also added: `scripts/libra-phase2-repair-report.py`, this report and the
synthetic `results/libra/p02-repair/port-order-probe.go` diagnostic. Updated
`docs/libra/STATUS.md`. Exact files/hashes are in `artifact-manifest.json`;
`production.patch` records the tracked source/test diff. The real driver,
Device API, PMC, RDMA, architecture builders, original FIR and dependency files
were inspected but not modified.

## C. Before/after and revalidated experiments

All integrated cases use GPU-resident initialization, VA/aligned VA 0x1000,
4096-byte page, initial GPU 1 PA 0x100001000. Migration destination is GPU 2
PA 0x200001000. Each row's fresh JSON records full page state, byte assertions,
completion counts, traffic, migration protocol ordering and simulated time.
No old measurement is reused as repaired evidence.

| Experiment | Expected and observed after repair | Owner / completions / traffic | Result, final ns |
| --- | --- | --- | --- |
| A local read/write | Full reference data correct; full PTE unchanged | 1→1; 192 completions, 192 AT demands; RDMA=0, moves=0 | PASS, 18912 |
| B remote without migration | All 64 lines correct; PA/full PTE unchanged | 1→1; 64 completions and RDMA requests/replies; PMC=0 | PASS, 28834 |
| C single move | All bytes and mapping correct; write ACKs before exposure; later accesses local | 1→2; 66 completions; 1 move, 4096 copy bytes, 0 demand RDMA | PASS, 14592 |
| D dirty move | 64 dirty writes/flush ACKs before copy; every destination byte and payload correct | 1→2; 129 completions; 1 move/4096 bytes, 0 demand RDMA | PASS, 16442 |
| E destination pending | Waits behind translation/copy; all bytes correct | 1→2; 66 completions, 1 move; RDMA=0 | PASS, 13760 |
| E source pending | Resumes correctly under committed mapping | 1→2; 66 completions, 1 move; 1 demand RDMA | PASS, 13894 |
| E source replay | Native CU sends request twice with new ID, completes logically once | 1→2; 66 completions, 1 move; 1 demand RDMA | PASS, 13940 |
| E original supplemental | Previously 64 stale zero bytes; now correct data and delayed destination translations | 1→2; 1 logical CU completion; 1 move/4096 bytes | PASS, see `p2e-mmu-contract` |
| F serialized / concurrent readers | Correct entire page; same-time admission, no conflicting move | 1→2; 66 completions each; 1 move, RDMA=0 | PASS, 14630 / 13812 |
| G ping-pong limitation | Owner sequence still `[1,1,2,2,2]` | 4 completions, 1 move/4096 bytes, 1 demand RDMA | BLOCKED capability, 7723 |
| H capacity | Original partial allocation failure now leaves no new mapping/frame loss; retry/accounting pass | Existing mappings preserved; explicit OOM; no timed platform | PASS core rollback; fallback/reclamation BLOCKED |
| I remote mapping | GPU 2 L1/L2 remote PTE correct; second line reuses it | 1→1; 2 completions/RDMA; moves=0 | PASS, 2298; proactive PTE prefetch NOT IMPLEMENTED |

For E supplemental, original primary P2 evidence completed a stale read at
3719 ns before PMC completion at 3798 ns. The fresh repaired run has PMC
completion **3836 ns**, original/independent MMU response sends **4285/4288 ns**,
and correct demand completion **4647 ns**. Both PTE replies are pinned,
non-migrating and correctly addressed. This compares separate observations,
not cycle-equivalent executions; timing variation is documented below.

Additional `TestP2RCorrelated` checks three independent request IDs, one reply
per ID after copy, committed flags and full destination data. Unit tests use a
bounded sender to verify capacity stalls/retry and multiple waiters; the real
integration harness uses stock queues and copy machinery. Native request replay
is validated; ISA-level unified-memory register restoration remains unverified.

## D. Commands and test results

From repository root, executed:

```bash
python3 scripts/libra-phase2.py --section all --out results/libra/p02-repair/revalidation
python3 scripts/libra-phase2-repair-report.py --root results/libra/p02-repair
```

The first command exits **0** and records all exact child commands/environment,
raw logs and test JSON in `revalidation/commands.json`. It ran all A–I cases,
the original MMU reproducer, five repetitions each of original FIR and A/B/C,
five optional FIR observation runs, both complete module suites and original
2-/4-GPU FIR regressions. G remains capability BLOCKED despite a passing
limitation assertion. H's original conditional status strings are retained;
`go_test_failed=false` and assertions establish rollback success, not eviction.

Focused stage commands, always `GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local`:

```bash
# akita/ — R1, then after R2/R3
 go test -mod=readonly -count=1 ./mem/vm/mmu
 go test -mod=readonly -count=1 ./mem/vm/tlb ./mem/vm/mmu
# mgpusim/ — R1, R2, R3 integration selectors recorded in focused-commands.json
 go test -mod=readonly -count=1 -run '^TestP2(E_MMUQueue|RCorrelated|E|C|D|F)$' -v ./research/libra
 go test -mod=readonly -count=1 -v ./driver/internal
```

`repeat-commands.json` records **five independent runs each** of MMU/TLB repair
units, allocator/H/R4 tests, and original/correlated MMU integration: all 15
commands pass, with separate output directories. Targeted race diagnostics:

```bash
# akita/
go test -mod=readonly -count=1 -race -run '^TestRepairR[12]' ./mem/vm/mmu ./mem/vm/tlb
# mgpusim/
go test -mod=readonly -count=1 -race -run '^Test(RepairR[34]|P2H)$' ./driver/internal
```

Both exit 0 (`race-akita.log`, `race-allocator.log`). This tests host races in
the focused fixtures, not every parallel-engine execution or simulated protocol.

Complete commands, separately in `akita/` and `mgpusim/`:
`go test -mod=readonly -count=1 ./...` — both exit 0. Akita: 28 ok packages,
21 without tests; MGPUSim: 21 ok, 81 without tests. FIR's Go package has no tests;
its original standalone verifier was run separately:

```bash
# mgpusim/, once for 2 and once for 4
go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12
```

Final 2-GPU: workload **12559 ns**, verification **872 ns**, final **13431 ns**.
Final 4-GPU: workload **15460 ns**, verification **871 ns**, final **16331 ns**.
Both report `Passed!`. Application data/output is preserved; exact cycle equality
is not asserted. Initial development fixture naming/path errors were corrected
and their failure logs retained; no simulator assertion was weakened.

## E. R4/R5 and remaining limitations

**R4 BLOCKED: safe reclamation not established.**
`TestRepairR4Retention` demonstrates one-frame source retention after replacement
and Free, and successful reuse of the destination only. This is a functional
allocator-lifetime probe, not a claim of timed page copy. Original H's independent
retention probe is also rerun. Real C/D/E migrations confirm the copy phases.

Source lifetime observations:

- Global PTE stops naming the old PA at driver `preparePageForMigration`, before
  copying; that point is insufficient for frame release.
- CP source cache-flush and TLB invalidation ACKs precede the copy command. Dirty
  write ACK ordering is tested. Known source translations are invalidated.
- PMC completion follows all copy reads, returned chunks and destination write
  ACKs; the driver then restarts source and finally all RDMAs.
- RDMA `fullyDrained` checks transaction arrays, not every ingress/in-flight
  network/cache request. `PageAccessedByDeviceID` records past owners, not every
  remote translation holder, and is keyed by VA without PID. There is no per-frame
  reachability/epoch record or protected retirement token.
- Allocator replacement discards the old live PA record; Free(VA) targets the new
  frame. Its reverse map is VA-only and its Free API has no PID. Multi-process
  frame lifetime is not repaired by the tested single-PID capacity fix.

Thus copying completion is necessary but does not establish that every old-frame
user is gone. Proposed smallest future mechanism: retain a source-frame token
keyed by PID/aligned VA and migration generation; invalidate every holder (or
conservatively all relevant GPUs); establish a barrier covering ingress, in-flight
physical requests and cache writes; reclaim that **physical frame** after copy
success and all barriers. Roll back destination reservation on failure. Tests
must delay old-PA demands and network/cache writes, exercise third-GPU holders,
PID isolation, failure/cancellation, frame reuse and repeated dirty moves. This
requires coordinated tracking beyond the proven bounded repairs, so it was not
implemented. One migration retains one source frame/page; footprint/capacity and
repeated movement studies remain unsuitable.

**R5 BLOCKED: permanent pinning preserved.** Only MMU owner-decision/queued paths
read IsPinned; `processMigrationReturn` sets it. Checked source does not document
why this policy was chosen. Avoiding repeated movement/thrashing is a possible
rationale, not an established author claim. Removing it would expose repeated
allocation, incomplete holder tracking, lifecycle and invalidation problems.
Future repeated movement needs safe reclamation, complete PID/page sharer or
conservative invalidation, active-generation response correlation, serialized
admission/defined synchronization, capacity failure cancellation, replay and
cooldown policy validation. Reclamation/invalidation alone are not sufficient.
`TestP2G` continues to demonstrate a limitation; no on-touch policy was added.

Other limits: no eviction/fallback, CPU first touch, proactive PTE prefetch,
parallel-engine stress, arbitrary shared writes or proof of instruction-level
migration replay. Tier-2 CPU/UVM, paper hierarchy/GMMU, ISA/SM equivalence,
interconnect/capacity calibration and timed comparators remain unresolved.

## F. Timing and recalibrated diagnostics

Fresh original two-GPU FIR results, ns:

| Run | Workload | Verification | Final |
| --- | ---: | ---: | ---: |
| 1 | 12534 | 871 | 13405 |
| 2 | 12559 | 872 | 13431 |
| 3 | 12559 | 872 | 13431 |
| 4 | 12524 | 871 | 13395 |
| 5 | 12559 | 872 | 13431 |

Workload min/max 12524/12559, mean 12547, population standard deviation
**15.0333 ns**. All data checks pass. Local finals: `[18912,18912,18912,18912,18912]`;
remote finals: `[28834,28834,28834,28834,28834]`; first latencies 761/1065 ns each.
Migration full-control: **`[4648,4648,4648,4648,4648]`**, standard deviation 0 in
this cohort. This does not establish universal migration determinism: fresh main
C was 4610 ns, and the earlier Phase 2 range remains real evidence.

Observed FIR workload ends: `[12558,12561,12559,12558,12559]`. Driver kernel-command
starts remain 3966/3968 ns and launch sends 3967/3969 ns, with matching setup
order. GPU 2 completion varies at 12557/12560/12558/12557/12558 ns. Event-order
divergence is visible as early as 455 ns (L2TLB versus PMC tick); later host
admission/boundary differences also occur. All complete traces and command
intervals are saved; analysis.json retains every value, admission/latency array
and population statistic. No values are hidden by averages.

Minimal probe command from `mgpusim/`:
`go run -mod=readonly ../results/libra/p02-repair/port-order-probe.go`.
It schedules eight same-time events using the real PortOwnerBase enumeration and
serial engine for 24 trials: **8 distinct observed orders**, all eight events
complete once at 10 ns in every trial. This proves order variability in that
small construction, not causality for FIR's historical 36 ns difference. No ports
were globally sorted and no heap tie handling or event scheduler was changed.
Timing variation has not produced functional failure in tested repaired cases,
but small performance differences require uncertainty-aware comparisons.

Only after all core tests passed, fresh calibration yielded:

| Measured operation | ns |
| --- | ---: |
| Local first / later distinct cold line with warm translation | 761 / 68 |
| Remote first / later distinct cold line with warm translation | 1065 / 370 |
| Incremental steady remote cost | 302 |
| Complete migration control, five controlled runs | 4648 each |
| Triggering demand access / PMC-only interval | 3906 / 590 each |

Full control is MMU migration send through last RDMA restart ACK retrieved by
driver, including drain/flush/invalidation/allocation/copy/restart. It excludes
the preceding triggering walk; it is not identical to application stall or PMC
time. Denominator compares matched 64-byte **distinct** cold lines 1–63 with warm
translation, one outstanding request, same DMA initialization. Each move transfers
64 chunks/**4096 actual payload bytes**, separate from demand RDMA traffic.

Diagnostic ratio: `4648 / (370 - 68) = 15.390728... accesses` in each run.
This is revalidated for the specified Tier-1 fixture; it is **not authoritative
LIBRA/PPC calibration**, paper equivalence, or a value to force toward 200.
4 KiB pages, stock cache/DRAM/network and admission window govern it; saturated
network bandwidth and arbitrary overlapped workload costs remain unmeasured.

## G. Readiness and stopping boundary

**Core Phase 2 correctness is validated for the tested Tier-1 scope.** Read-only
Phase 3 instrumentation **could be authorized next** for bounded workloads with
GPU-resident initialization, current pinning and conservative memory footprint.
It must preserve genuine CU ancestry, distinguish TLB misses from modeled far
faults, and reconcile merged/replayed counts. Current memory-level synthetic
fixtures do not establish a finished training-event interface or CPU/UVM faults.

**Full LIBRA migration integration remains blocked** on repeated movement,
frame lifetime/capacity, policy-controlled remote mapping/prefetch admission and
additional workload/protocol coverage. Exact paper reproduction has further
Tier-2 blockers. No Phase 3 feature was implemented.

**Recommendation: review these repairs; authorize only a bounded read-only
Phase 3 task next if desired. STOP after Phase 2R.**
