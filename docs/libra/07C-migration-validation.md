# P7C — migration epochs, pending ownership and commit validation

**Gate: P7C PARTIAL/BLOCKED.** The supported opt-in one-shot migration path
passes integrated data/ownership/correlation tests. Cancellation after control
issue, moving stationary visibility registrations, complete old-frame reachability
and deterministic timing attribution remain unresolved. This is not Phase8,
safe reclamation, repeated migration, active prefetching or paper reproduction.
Historical P3 stays PARTIAL.

## Preparation and reviewed checkpoint

Branch `LIBRA`. Entry HEAD `b95c85614566151996de6136083ba84902503db6`.
P7B checkpoint/current HEAD **`37eb8c99622ac04ede52d0a2b4d85599ad8296c3`**.
The P7B source/tests/docs were reviewed together, independently retested and
committed as one coherent dependency boundary, not an artificial B0/B1 split.
Its57-file reviewed inventory includes44 intended work files plus compact
checkpoint evidence; no unrelated ZIP, binary or historical result tree.

Read the roadmap, current status, P7A/P7B contracts, Phase8 gate, P6 readiness,
P7/P5 contracts, actual code and local `LIBRA.pdf` migration/coordination sections
before writing production changes. The migration contract was created first.
[Initial status/input hashes](../../results/libra/p07c/initial.json),
[checkpoint metadata](../../results/libra/p07c/checkpoint.json) and
[fresh checkpoint commands](../../results/libra/p07c/checkpoint-validation/commands.json)
preserve the entry state. Both full suites, FIR2/4, repeated B0, B1 and previous
policy/replay tests passed before checkpointing. Existing `Driver.FreeMemory`
uses the registered context PID and complete buffer range; regular/buddy rollback
and wrong-PID guards remain authoritative. Visibility and epochs default OFF.

MGPUSim remains `github.com/sarchlab/mgpusim/v3`; local Akita remains
`v3.0.0-alpha.31` via `replace … => ../akita`. No module files, dependencies,
scheduler, timing constants, GPU topology or GRIT files changed. P7C is uncommitted.

## Complete change inventory

The [complete file/purpose table](../../results/libra/p07c/files-changed.md) and
[SHA256 inventory](../../results/libra/p07c/files-changed.json) list every file:
43 production,17 new test,4 documentation and2 scripts (66 total). No earlier
Go test file was modified. Main production additions are `vm/migrationepoch.go`,
`vm/migrationobservation.go`, `mmu/migrationepoch.go`, driver
`internal/migrationreservation.go`/`migrationepoch.go`, protocol
`migrationepoch.go`, CP/PMC `migrationepoch.go`, runner `migrationepoch.go`,
pipeline `nativebinding.go` and trace `migration.go`. The full table includes
every touched existing MMU/TLB, control responder, protocol and policy/replay file.
Existing algorithm implementations remain authoritative; their additions only
carry/validate native proof and preserve lifecycle metadata.

## Actual protocol and implementation

The unchanged native data path is CU→ROB→address translator→L1 TLB→L2 TLB→shared
MMU→driver→existing GPU command processors/PMC, then cache/RDMA/DRAM demand.
Actual GPU IDs start at1, CPU bookkeeping is0, pages4096bytes, copies64×64bytes.
See [the contract and transition diagram](07C-migration-contract.md).

`Platform.EnableMigrationEpochs(vm.DefaultMigrationConfig(N))` is explicit cold
serial setup, independent of tracing/shadow. To combine stationary P7B1 service,
enable/register visibility **first**, then enable epochs before demand translations.
Ordinary allocation/H2D initialization is GPU-resident, not CPU first-touch.

| Owner/state | Authority and observation |
|---|---|
| Committed source | Real page table/reverse map remains source GPU/PA until commit; sampled after every integrated simulator event |
| Pending destination | Allocator reservation and `MigrationSnapshot.Pending`; never a demand PTE during copy |
| Epoch and lifetime | Native PID+aligned VA+allocation birth+source mapping version, checked monotone epoch and real MMU demand/driver parent IDs |
| Drain and invalidation | Driver exact all-GPU ACK sets; CP exact actual CU/ROB/AT/cache/TLB child ID/type/source sets |
| Copy | Real source reads and destination writes; only64 unique sent write ACKs/4096bytes authorize completion |
| Commit | All GPU-restart and all RDMA-restart acknowledgements, full epoch/current source identity and copy bytes; atomic owner/PA/mapping-version publication |
| Waiter release | MMU validates responder and parent/epoch/generation; retains terminal under response-buffer pressure; sets final flags and replies exactly once |
| Retention/pinning | Original source remains allocated. Successful page stays permanently pinned. No physical retirement or rearming |

Flush ordering is **per GPU**: that GPU's real cache ACKs precede its TLB flush;
all shootdown ACKs precede copy. Parallel source/destination control chains need
not finish all GPUs' cache flushes before any GPU invalidates a TLB. The unchanged
older fixture's stronger global ordering assertion failed on this new all-GPU
path (`live-second.log`). A separate new validator checks the actual per-GPU
protocol, unique copy IDs/payload hashes and global copy barrier; the old helper
and its original assertions remain unchanged and still pass on feature OFF.

## Bugs exposed and repairs

| Finding | Repair and preserved before/after evidence under `results/libra/p07c/` |
|---|---|
| Stock driver publishes destination before copy | Separate `MigrationAllocator.ReserveMigration/CommitMigration/AbortMigration`; native authority only commits after actual restart barriers. Actual PTE assertion fails in `pending-owner-before.log`, passes with feature ON |
| Anonymous/uncorrelated terminal and control ACKs | Full token plus actual parent/child ID and responder-port checks in MMU/driver/CP/PMC. No old R1/R2 assertion removed |
| ROB and three L1 cache restart responders lose correlation | Conditional `RespondTo`/`RspTo`, request retained under pressure. Actual integrated `first-on.log`/`third-on.log` isolate stalled barriers; `fourth-on.log` passes |
| Rejected backdated reservation partially changes state | Validate stage/time before assigning pending frame; invalid abort/finish timestamps are atomic. `state-time-before.log`→`state-time-after.log` |
| Correct token/ID from wrong responder accepted by new MMU branch | Validate actual driver source and MMU destination ports before terminal. `mmu-before.log`→`mmu-after.log` |
| Abort could clear state while GPUs remain drained/paused | Close abort admission before any drain command is queued; no cancellation after synchronization starts. `abort-barrier-before.log`→`abort-barrier-after.log` |
| New TLB native metadata retained evicted pages | Bind metadata to resident set/way slots; remove on replacement/flush/reset; reject stale allocation/version at fill/use. `tlb-bounded-before.log`→`tlb-bounded-after.log` |
| New schema accepted null/omitted nested fields, rewritten owner/parent/frame and future barriers | Strict mandatory nested fields, exact ordered barrier prefix, immutable parent/source/reservation and owner consistency. `parser-before.log`, `owner-proof-before.log`, `future-proof-before.log` and corresponding `*-after.log` |

Default OFF retains original protocol branches. Correlation fields only affect
control behavior when explicitly requested. These repairs add no constant delay,
new controller, TLB level, migration policy, source release or pin removal.

## C01–C24 acceptance matrix

Commands are the exact argv/environment entries in
[final commands](../../results/libra/p07c/validated-final/commands.json).
For a single integrated test, from `mgpusim/` use
`go test -mod=readonly -count=1 -v -run '^TEST_NAME$' ./research/libra`.
State/TLB/MMU tests run from `akita/` in their named packages. Names below are
literal Go test names; independent repeats and diagnostics retain separate logs.

| Scenario | Expected and asserted actual behavior | Result / tests |
|---|---|---|
| C01 OFF migration | Original clean/dirty/pending path and flags/completions unchanged | PASS: original `TestP2C`, `TestP2D`, `TestP2E_MMUQueue`, `TestP2RCorrelated` |
| C02 single move | Source1→pending2→committed2, valid new PA; exactly one copy/epoch and no pending operation | PASS: `TestP7CPendingDestinationHidden`, `TestP7CCleanDirtyAndReadyTLB/clean` |
| C03 dirty bytes | GPU1 writes full nonzero deterministic4096bytes; each copied chunk and all destination bytes agree | PASS: `TestP7CCleanDirtyAndReadyTLB/dirty` |
| C04 pending hidden | Actual PTE sampled every event remains source before commit; early terminal rejected | PASS: `TestP7CPendingDestinationHidden`, `TestP7CRejectEarlyWrongAndDuplicateCompletions` |
| C05 commit barrier | All drain/flush/invalidate/copy/restart ACKs before authoritative owner2; MMU release afterward | PASS: clean/dirty tests, `p7cValidateCopy`, actual epoch stage histories |
| C06 multiple waiters | Three independently originating CU requests and supplemental MMU waiters complete once with final mapping; blocked sender retains terminal | PASS: `TestP7CConcurrentOrigins`, `TestP7CEpochMMUWaitersAndBackpressure` |
| C07 unrelated progress | Other PID/page can finish an MMU walk during active migration; stationary page still serviced on mixed platform | PASS in those scopes: MMU waiter test; `TestP7CMixedStationaryVisibility`. Global native GPU drain still pauses GPU pipelines |
| C08 conflict | Simultaneous GPU2 CU0/CU1 and GPU3 requests cannot create conflicting copies; loser uses final pinned owner remotely | PASS: `TestP7CConcurrentOrigins`, `TestMigrationEpochIdentityAndCommit` |
| C09 duplicate | Duplicate native terminal and destination write ACK do not double-complete/copy/commit | PASS: reject-completion test, `TestP7CDuplicateCopyWriteACK`, state/CP tests |
| C10 old epoch | Replay old actual terminal during another epoch; reject without changing current operation | PASS: `TestP7CSameVPNProcessesAndOldEpoch`, state tests |
| C11 PID isolation | Same VA, different actual process frames, separate epochs; wrong-PID control cannot commit | PASS: same-VPN test, adversarial ACKs, state and reservation tests |
| C12 allocation ABA | Remove/reinsert same PID/VA gets fresh birth; old finish/commit and old TLB response rejected, legitimate reply retained | PASS for native lifetime boundary: `TestMigrationEpochReallocationAndFailures`, `TestP7CEpochTLBRejectsOldAllocation`, `TestP7CNativeLifetimeResetPreservesOtherProcess`. General after-use GPU VA/PID reuse remains BLOCKED |
| C13 visibility during copy | Unified request held by actual MMU; disjoint stationary visibility service can coexist; no grant of incomplete destination | PASS in supported disjoint-page scope: concurrent, hidden-destination and mixed-visibility tests |
| C14 previously Ready mapping | Old unified source TLB is invalidated/refilled and former owner reads new owner remotely. Stationary Ready registration rejects conflicting remap/free | PARTIAL: both protections pass; moving a registered P7B1 page and revoking/granting a moving visibility token remain BLOCKED |
| C15 failure owner | Actual MMU→driver→bounded allocator OOM returns one explicit negative; original source bytes/owner/version survive; new epoch retry can fail cleanly again | PASS before controls: `TestP7CNativeOOMCompletesExplicitly`, reservation invalid-destination tests |
| C16 cleanup | Unused pre-command reservation abort releases destination once and permits later reservation; a translation arriving during aborted-before-terminal state gets one correlated negative | PARTIAL: regular/buddy cleanup and `TestP7CEpochMMUAbortWaiters` pass. After-control/partial-copy cancellation/restart/cleanup BLOCKED; fail-closed diagnostic retains outstanding state |
| C17 completions | Every completed operation exactly once; malicious/truncated ACK cannot consume a legitimate completion | PASS for completed supported operations; `TestP7CIncompleteCopyRetainsSourceDiagnostic` deliberately has zero completions and reports BLOCKED recovery |
| C18 retention | Source frame still consumes capacity after successful move; no virtual-address Free shortcut | PASS: `TestP7CReservationConservation` regular/buddy, typed source-retention and actual copy assertions |
| C19 pin | Second migration is not enabled; new demand at former owner is remote | PASS pin-preservation assertion: clean/dirty, `TestP2G`, state test. Repeated-movement capability remains BLOCKED |
| C20 connected policy | Actual live miss/proxy count4→original MMAT/MMP Prediction with native epoch→existing PPC, original estimates/provenance retained | PASS: `TestP7CCountedOriginalHandoff`, mixed visibility handoffs, all previous component suites |
| C21 replay | Same complete trace+frames yields identical full state and byte-identical audit/hash, including native binding ledger | PASS for complete enabled captures: original `p7Fixture.finish`, parser evidence mutations rejected. Incomplete diagnostic correctly cannot claim complete replay |
| C22 preservation/timing | OFF deterministic control2298ns/1716events; OFF original migrations pass. Shadow ON/OFF data/mapping/migration/RDMA/PMC/physical-port counts equal | PARTIAL for timing attribution: physical assertions pass, but native migration engine ticks/end times vary even with no trace/shadow; equality is not established |
| C23 freeing | PID-colliding frees/remaps and regular/buddy accounting/rollback remain correct | PASS: `TestP7B0DriverCrossPID`, `TestP7B0DriverInvalidAndAtomic`, allocator identity/R3 and reservation tests |
| C24 no policy action | All physical copies are stock demand migrations, same with trace/shadow OFF; PPC confirmations0 and no executor | PASS: `TestP7CFeatureOffAndShadowNoninterference`, complete native audits and original P7 physical conservation tests |

## Failure boundaries and honest diagnostic outcomes

`TestP7CNativeOOMCompletesExplicitly` uses real driver/allocator/MMU/direct ports
and sparse bounded4096byte devices. Passive GPU boundary peers cannot manufacture
drain/copy success. Two real negative translation replies match their own request
IDs, with zero GPU controls/reservations and unchanged source bytes. Releasing the
capacity blocker permits a **new pre-command reservation**, then safe abort. This
does not claim successful ISA recovery or an OOM-to-kernel-restart migration.

`TestP7CEpochMMUAbortWaiters` isolates the negative-terminal boundary: independent
translations before and **during** the aborted state all receive exactly one
correlated negative, with unchanged source flags/mapping and empty terminal/queue
state. It passes five repeats and targeted race diagnostics. Post-review commands
and a fresh full Akita suite are in `post-review/commands.json`; the only source
addition after the final17-command cohort is this new Akita unit test. No
production or MGPUSim source changed. The full MGPUSim result therefore still
covers current MGPUSim and Akita production. No old test assertion was changed.

The incomplete-copy diagnostic corrupts exactly one **real** destination write
ACK correlation on its actual memory-controller port. All64 writes are physically
issued, but only63 unique ACKs/4032bytes are accepted. Source remains committed,
one write ACK and the demand remain pending, checked execution reports unfinished
migration, and unsafe abort/free/replacement epoch are rejected. Capture is
explicitly incomplete. The Go diagnostic passes its fail-closed assertions;
**post-copy recovery is BLOCKED**, not PASS. There is no arbitrary protocol delay,
retry, fake ACK or silent cleanup. Late/rejected initiation/restart failures that
need cancellation have the same unresolved recovery requirement.

Tests injecting malformed messages are labeled diagnostics. Core migration
success uses real drain/flush/cache/TLB/RDMA/DRAM/PMC operations, not mocked copy
completion. MMU/CP backpressure and allocator OOM units isolate boundaries; they
are not substituted for integrated dirty/copy tests.

## Timing observations and ownership

One final-cohort clean/dirty run, absolute simulated **ns**:

| Barrier | Clean source read then migration | Dirty64-line write then migration |
|---|---:|---:|
| Trigger demand admission |1567|3528|
| Epoch admission |1967|3928|
| Destination reserved, still owner1 |2117|4078|
| All RDMA drains complete |2711|4672|
| All cache/TLB shootdown chains complete |3776|5748|
| Actual copy issued |3777|5749|
| Driver receives completed4096byte copy |4916|6888|
| All GPU restart ACKs |5980|7952|
| All RDMA restart ACKs / owner2 commit |6575|8547|
| MMU release enqueue |6726|8698|
| Trigger demand completion |7089|9061|

Actual mappings in both: source PA4294971392/GPU1; pending/destination
PA8589938688/GPU2. Birth1, mapping version1→2,64 pulls/64 writes/4096bytes.
Clean admission→release4759ns; dirty4770ns; copy issue→driver copy ACK1139ns;
copy ACK→commit1659ns. These include control-port/link costs at the specified
observation points. They are neither PMC-only timers nor LIBRA calibration values.
No remote break-even or GPU speedup is claimed.

All individual repetitions, owner snapshots, ACK/write IDs, data hashes, original
request roots and simulated times are retained in final captures/logs and the
machine-readable analysis. Traced/untraced modes compare identical data, owner,
PA, migration/RDMA/PMC counts and5524 physical port events for the one-read
migration fixture. Even fresh **untraced** controls vary in engine tick counts
and occasionally end time. The first reviewed OFF probe recorded
`6498,6496,6496,6496,6496ns`; another recorded
`6496,6496,6454,6496,6458ns`. Final raw values are in `analysis.json`.
Original new strict engine-count assertion failure is preserved in
`adversarial-first.log` and `noninterference-before.go.txt`; it is not reported
as a proven trace-induced effect. No tolerance, mean or changed scheduler forces
a PASS. Exact native timing attribution remains unresolved and limits performance
comparisons; serial deterministic feature-OFF control still matches exactly.

Final five independent runs each contain five untraced controls. In recorded
order, their raw end times (ns) are:

```text
6444 6448 6458 6498 6438
6496 6496 6496 6446 6496
6496 6458 6496 6496 6498
6450 6496 6496 6458 6444
6448 6448 6496 6496 6496
```

Range6438–6498ns; mean6475.52ns, population standard deviation23.7943ns.
The statistics do not replace the individual sequences. These variations and
the earlier FIR variations remain unexplained; no causal scheduler claim is made.

## Live observations, original prediction and strict replay

P3 preserves actual GPU/CU/PID and root/downstream identity. Stock migration
admission is distinct from a paper far fault; stationary visibility faults retain
their P7B1 classification. Schema3 snapshots expose committed and pending mappings,
native birth/version/epoch, actual parent and completed barrier prefix. Source
identities are never invented. The global mapping annotation is not a proof of
physical frame reachability or request retirement.

The actual Phase4 MMP receives its real miss then stock trigger, the actual Phase5
estimator updates the same monitored MMAT, and the original Prediction enters
the existing PPC with count4/provenance and epoch proof. The counted fixture has
two request entries, both explicitly deferred with unknown context; no invented
capacity/cost/ownership makes it execute. Observed native commit updates owner
evidence, never confirms a shadow proposal. Phase6 replay and Phase7 live audit
remain the same code path. Every complete enabled capture checks complete state,
ordered audit bytes/hash and file manifest equivalence. Schema1/2 historical
traces and Figure8/maintenance/replay tests remain intact.

## Regressions, including a discovered baseline race

All17 final command groups pass on frozen Go/module sources. Akita has28 passing
test packages, MGPUSim31, with zero failed packages in the final full suites.
Five fresh live runs each pass12 top-level epoch tests; targeted repeat/race and
99 existing policy/replay top-level tests also pass. Ten complete enabled captures
have exact live/offline state/audit parity (18 total physical/trace-mode captures).
Original FIR2/4 workload end12523/15463ns; verification interval872ns each;
final13395/16335ns. These are raw observations, not exact timing guarantees.

Final commands/logs are under `results/libra/p07c/validated-final/`; both modules
run separately using `go test -mod=readonly -count=1 ./...`, plus five fresh live
runs, five state/driver repetitions, targeted race tests and original FIR2/4.
The machine-readable analysis reports exact outcomes and test populations.

An earlier full run failed in MCCL: `driver/memorycopy.go:needFlushing` read a nil
buffer while another goroutine appended buffer metadata. Preserve
`validated-authoritative/mgpusim-all.log`. To isolate it, extracted **the reviewed
P7B checkpoint** into `/tmp/libra-p7c-checkpoint-source` with `git archive`, without
switching/resetting branches. `go test -race -mod=readonly -count=1
./benchmarks/mccl` reports the race between unchanged `needFlushing` and
`Driver.AllocateMemory` in `driver/api.go:140`; all three functional Ginkgo cases
finish but the race diagnostic exits1. See `mccl-checkpoint-reproducer.json` and
`mccl-checkpoint-race.log`. This proves a pre-existing race at the failing location;
the occasional nil panic is consistent with it. A subsequent passing ordinary
suite does not remove that evidence. No unrelated concurrency repair was applied.

Minimal proposed **separate** repair: audit/serialize `Context.buffers` creation,
iteration, dirty-state updates and release against the asynchronous driver;
use one documented locking/admission contract, not just a nil check in
`needFlushing`. Test concurrent launch allocation/H2D/D2H/free, MCCL under race,
capacity/PID isolation and both complete suites. The current P7C one-page
microbenchmarks admit commands deterministically and targeted races pass, but
arbitrary asynchronous applications cannot be called race-clean.

## Remaining blockers and recommendation

1. **After-control cancellation/recovery:** missing correlated restart/cancel
   barriers and late-copy/write lifetime proof. Active state and reservation stay
   retained on incomplete copy. No safe timeout/rollback/retry is claimed.
2. **Moving requester-local visibility:** P7B1 registers non-unified stationary
   pages; unified demand migration is a distinct guarded route. Need epoch-bound
   holder/grant revocation/ACKs before moving a registered page. Safe coexistence
   on different pages is validated; overlap is not implemented.
3. **Source-frame lifetime/reuse:** native allocation/mapping births do not cover
   every physical network/AT/RDMA/DRAM/cache/writeback reference. Retain source;
   require delayed old-PA/late-fill/dirty-write tests and exactly-once retirement
   accounting before any frame release. No `Free(VA)` workaround.
4. **Permanent pinning/repeated movement:** retained. Lifetime, holder invalidation,
   rollback and capacity conservation must precede any rearming policy.
5. **MCCL asynchronous buffer race and timing uncertainty:** separately repair
   the former; isolate ordering effects without changing scheduler or parameters.
6. **Phase8/paper prerequisites:** no proactive PTE-only service, physical PPC
   executor, hardware completed-access counters, CPU first-touch, paper L3/per-GPU
   GMMUs/NVLink/108SM profile or matched timed baselines. P3 remains PARTIAL.

**P7D frame reclamation/repeated migration is not safe to activate.** A bounded
read-only frame-reachability/holder-retirement design and adversarial lifetime
tests could be authorized next, after review; separately authorize the MCCL buffer
race repair. Then review cancellation and moving visibility before releasing
frames or clearing pins. Updated [Phase8 gate](08-entry-gate.md) records sources,
dependencies and required tests. STOP after P7C; no P7C commit or Phase8 action.
