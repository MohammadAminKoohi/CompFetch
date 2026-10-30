# P7A architectural proof matrix

The gate here is **design completeness**, not implemented architectural features.
All 18 required scenarios are specified below. A current-behavior diagnostic can
PASS while its future capability is NOT IMPLEMENTED or BLOCKED. No expected future
failure is included in the default Go suites. No production memory code changes.

## Execution and evidence conventions

Reproduce the full cohort from the project root:

```bash
python3 scripts/libra-phase7a.py --out results/libra/p07a/new-cohort
```

Actual evidence: `results/libra/p07a/validated-authoritative/commands.json`, individual `.log`
files, physical JSON, complete trace/frame/audit captures and their manifests.
Environment for every Go command: `GOCACHE=/tmp/libra-phase0-go-cache`
and `GOTOOLCHAIN=local`; dependencies readonly and tests uncached.
Paths in the commands manifest are actual execution paths, not invented commands.

Command groups used below (run from the indicated module):

| Label | Module / exact Go command | Raw evidence |
|---|---|---|
| V | mgpusim: `go test -mod=readonly -count=1 -v -run '^TestArchitecture' ./research/libra` | `current-visibility.log`, same-named artifact directory |
| U | akita: `go test -mod=readonly -count=1 -v -run '^TestArchitecture' ./mem/vm/mmu` | `global-absent.log` |
| A | mgpusim: `go test -mod=readonly -count=1 -v -run '^TestArchitecture' ./driver/internal` | `allocator-process.log` |
| R | akita: `go test -mod=readonly -count=1 -v -run '^TestRepair' ./mem/vm/mmu ./mem/vm/tlb` | `repairs.log` |
| P | mgpusim: `go test -mod=readonly -count=1 -v ./research/libra ./driver/internal ./research/libra/trace ./research/libra/mmp/... ./research/libra/estimator ./research/libra/ppc ./research/libra/pipeline ./research/libra/replay ./cmd/libra-replay` | `previous-phases.log`, `previous-phases/` and `previous-phases-physical/` |
| G | respective module: `go test -mod=readonly -count=1 ./...` | `akita-all.log`, `mgpusim-all.log` |

V and U also run five times and under `-race` in separate commands. Future-feature
tests are compiled **only** with `-tags=libra_arch_experimental`, each selected by
its exact anchored name in `commands.json`. Exit 1 must include the specific named
test failure and NOT IMPLEMENTED/BLOCKED diagnostic; build failure is not accepted.

All fixtures use GPU 1/2 (or explicitly 4 GPUs), GPU-resident initialization and
4096-byte pages. P3 parser checks IDs, VPNs, page size and observed order. P7 fixture
checks actual CPU-reference bytes and exactly-once completions, empty final migration
state, and full live/offline audit/final-state parity. No state-machine proposal in
the [contract](07A-fault-visibility-contract.md) is executed here.

## 01. Owner-local cold TLB

Initial: GPU1 owns initialized non-unified P, both L2s cold, global PTE valid.
Order: GPU1/CU0 reads P, completes; inspect each GPU's L2; later remote reads are
separate events. Expected: ordinary local miss/walk/fill, no genuine fault, no
ownership/PA/byte change, positive latency, exactly one completion. Actual V
`TestArchitectureLocalAndRemoteVisibilityDiagnostic`: owner-local mapping fills
only GPU1's L2. Whole three-demand sequence has two L2 misses/walks, one subsequent
L1 hit, two remote demand transactions, zero migration/copy/fault events, 3116 ns end.
**Current path PASS; genuine-fault capability not exercised.** Source:
`mmu.finalizePageWalk/doPageWalkHit`, `tlb.lookup`. Future: preserve this distinction.

## 02. Global page exists; requester lacks local visibility

Initial: same P, GPU2 has never accessed it. Order: GPU2/CU1 reads after local
GPU1 completion. Expected future: missing **PTE visibility**, not just cold TLB,
admits one genuine service/trigger, then owner-preserving map or approved movement.
Current V: correct remote bytes, global owner/PA unchanged, ordinary walk/PTE fill,
no GPU-local PTE state. Tagged `TestArchitectureFutureGenuineFault` explicitly
expects one authentic event and fails with actual zero. **NOT IMPLEMENTED.** It
does not relabel a miss/stock trigger. Source: `pagetable.go:Find` lacks GPU key;
`mmu.finalizePageWalk`. Needed: visibility directory and typed admitted fault proof.

## 03. Globally unallocated

Initial: empty real PageTable, PID1/VA4096, GPU2 translation. Order: actual
`finalizePageWalk`, no fake owner or mapping. Expected future: correlated explicit
unallocated failure or separately authorized placement; never pretend remote/CPU
page exists. U `TestArchitectureGlobalAbsentDiagnostic` PASS proves stock panic
`page not found`. Tagged `TestArchitectureFutureGlobalAbsentResponse` fails at that
same real path. **Service NOT IMPLEMENTED; limitation reproduced.** Needed:
typed failure response/backpressure, no demand bytes/fill or leaked waiter. CPU
first-touch requires additional host memory architecture and is not implied.

## 04. Same-page different-CU coalescing

Initial: GPU1-owned non-unified P, GPU2 CU0/CU1 cold. Order: both reads admitted
at identical simulated timestamp, offsets 0/64; drain to completion. V
`TestArchitectureCoalescedOriginsDiagnostic`: two authentic roots/CUs retained,
one L2 miss, one L2 MSHR merge, one MMU walk, two correct completions and two remote
transactions, end 1918 ns, owner/PA unchanged, exact P7 replay parity.
**Existing merge PASS; genuine fault-service coalescing NOT IMPLEMENTED.** Needed:
PageToken/requester/generation service key with bounded independent waiter IDs;
one service cause, no invented per-CU downstream misses. Source: TLB
`processTLBMSHRHit/fetchBottom`, current observer links; future visibility service.

## 05. Different GPUs, same PID/VPN visibility

Initial/order: V case01 then case02. Expected: GPU1 ready must not make GPU2 PTE
ready. Actual private L2 caches independently cold/fill, correctly attributed two
walks. Shared MMU PageTable remains the same global object; this **does not prove
private PTE visibility**. GPU-local PTE capability **NOT IMPLEMENTED**. Source:
runner `timingplatform.go` MMU/page-table wiring; `pagetable.go:getTable`. Needed:
per-GPU visibility state keyed with PageToken, plus holder grant tracking.

## 06. Process isolation and reset / reused VPN

Initial: separate PID histories using the same VPN; old pending policy state.
Order: learn/trigger, reset one process, deliver stale logical outcomes, then new
ordered events. P `TestP7S12ProcessAndWorkloadReset`, MMP/PPC isolation/reset tests
and R `TestRepairR1` (same VA/different PID during active migration) pass.
**Logical policy reset/PID distinction PASS; architectural incarnation reuse BLOCKED.**
No test here frees/reuses a real PID while stale physical TLB/request state exists.
New A `TestArchitectureAllocatorPIDCollisionDiagnostic` isolates a related concrete
blocker: both PIDs have VA4096 with different frames; the reverse map stores only
PID2, and `Free(VA)` removes PID2's mapping while PID1 remains. Its limitation
assertions pass; process-safe Free is **BLOCKED**, not validated. This is an existing
allocator defect outside the authorized P7 shadow repair scope. No repair applied.
Future assertions: old incarnation/alloc-generation responses rejected, current
waiters complete once, no old bytes/estimates/triggers leak, other PID unchanged.
Sources: vm Page/protocol lacks incarnation; allocator reverse mapping is VA-only;
P7 incarnations are observer state. Needed: quiescent process lifecycle and token
filter before existing policy APIs. ResetProcess alone is not a TLB shootdown.

## 07. Remote PTE mapping with no movement

Initial: P on GPU1, non-unified (supported no-migration behavior). Order: GPU2
demand translation/read then second line read. V and P `TestP2B/TestP2I` PASS:
actual owner-preserving PTE response and L1/L2 mapping, unchanged PA, correct bytes,
positive remote traffic and time, zero PMC copy, cached translation reused. The
trace distinguishes mapping from downstream demand. **Demand remote mapping PASS.**
It is not proactive PTE prefetch. Future wrapper needs committed owner/frame token,
permission and holder registration; no data move or fabricated success.

## 08. Proactive mapping before demand

Initial: allocated P, requester visibility absent, no requesting demand. Proposed
order: submit MapRequest(original decision + token), modeled admission/walk/map,
correlated ready ACK, later demand uses remote ready PTE. Assert positive service
time, same owner/frame/bytes, zero PMC bytes, holder recorded, one ACK and no
invented demand. **NOT IMPLEMENTED / prospective**, no runnable production endpoint
to invoke. Sources: VM/driver protocols have only demand translation and migration;
`Connection.Handoff` is logical. Needed: typed timed PTE-only executor, not direct
TLB injection. P `TestP2I` establishes only demand mapping, not this capability.

## 09. Demand before proactive ACK

Initial: case08 MapPending. Proposed order: admit demand while map service pending;
delay ACK with real backpressure, not arbitrary sleeps; ACK, demand completion.
Assert one grant/service, all waiter roots retained, no duplicate/stale mapping or
early data, positive actual time, safe cancellation/migration race. **NOT IMPLEMENTED /
prospective** because case08 endpoint absent. R1/R2 response-buffer tests pass but
are not proactive races. Needed: shared bounded waiter service, epoch-correlated
ACK and idempotent grant, source `mmu/tlb/protocol` plus future map executor.

## 10. Remote holder exists when owner migrates

Initial: GPU3 has a ready remote PTE for source token, GPU2 requests movement.
Proposed order: close grants, enumerate all holders, drain/flush/invalidate GPU3
as well as owner, copy/commit, new grant. Assert delayed old-generation fill cannot
reinstall, no old-PA demand after retirement, bytes/permissions correct. **BLOCKED /
prospective**: stock non-unified remote mapping never migrates; first stock unified
remote touch migrates and pins. Do not manipulate flags to manufacture an unsupported
trajectory. `MMU.PageAccessedByDeviceID` records VA-only owner history, not all
remote holders; driver shoots down only supplied GPUs. Needed: holder directory,
admission freeze and mapping epoch contract, then a separately approved movement policy.

## 11. Delayed third-GPU old-frame request

Initial: accepted GPU3 request references old FrameToken; migration wants to reuse
source. Proposed order: request delayed in actual network/memory queue, drain/
invalidations/copy/commit attempted, fresh allocation pressure. Assert old frame
not reused before reference completion, old request served/retried exactly once,
new allocation never corrupts it. **BLOCKED / prospective.** Existing source
retention avoids reuse but is not retirement safety. Sources: address translator
physical PID0, RDMA `fullyDrained`, PMC queues, allocator lack frame generations.
Needed: end-to-end reachability/in-flight accounting and quarantine. No premature
free/reclamation test shortcut was added.

## 12. Dirty bytes and pending translations around copy

Initial: unified GPU1 P contains nonzero deterministic dirty pattern. Order: write
accepted, GPU2 fault/migration starts, another translation during actual copy,
flush/invalidate/copy ACKs, demands finish. P `TestP2D/TestP2E/TestP2E_MMUQueue`,
`TestP2RCorrelated`, `TestP7S13DirtyBaselineMigration` and R `TestRepairR1` PASS.
Assertions preserve all bytes, valid destination, 64*64-byte copy, copy-write
completion before demand, active-state/barrier retention under response pressure,
no lost/duplicate responses, unrelated page progress and empty final migration state.
**Tested bounded single migration PASS; general epoch/holder contract unverified.**
Driver still internally publishes owner/PA early; future committed/pending mapping
separation must preserve R1/R2. Copy completion is not all-restart/retirement proof.

## 13. GPU1 -> GPU2 -> GPU1 -> GPU2

Initial: fresh unified P. Order: four serialized real reads at distinct cache lines.
P `TestP2G` confirms owner sequence `[1 1 2 2 2]`, one migration, 4096 bytes copied,
remote follow-up, pin retained. Tagged `TestArchitectureFutureRepeatedMigration`
expects three migrations and fails: actual1, owner2, pinned=true, end7864 ns in the
authoritative run (earlier diagnostic7826 ns retained). **Repeated movement BLOCKED.** Needed: verified holder/lifetime/epoch design,
safe source retirement, rearming policy and synchronized dirty ping-pong tests.
Do not remove `processMigrationReturn` pinning based on a unit assertion.

## 14. Destination OOM and rollback

Initial: bounded regular/buddy allocators, destination one frame short; existing
source mappings. Order: exact fit, failed two-page reserve/remap, compare state,
retry one page, Free/double-Free guard. P `TestRepairR3` and original
`TestP2H/partial_allocation_rollback` PASS: no partial mappings, frame leak or cursor
advance on failed allocation, existing pages unchanged, valid retry reuses capacity.
**Allocator rollback PASS; integrated migration OOM recovery NOT IMPLEMENTED.**
Driver currently panics during allocation; no physical migration failure/cancel
message to release MMU waiters. Proposed OOM before copy: no owner change, release
reservation exactly once, source usable, service returns/retries explicit failure.
OOM/cancel after partial copy also requires quarantine of late destination writes.
Sources: `memoryallocator.reservePages/Remap`, `driver.preparePageForMigration`.

## 15. Cancellation with genuine-fault waiters

Initial: active service with multiple origin roots, physical action pending.
Proposed order: cancel/fail before commit while backpressured; late ACK arrives;
waiters complete once with explicit retry/failure, unrelated page progresses.
**NOT IMPLEMENTED / prospective.** P7 S11 and P6/PPC tests verify only logical
pending/timeout/failure/resume, explicitly disallow physical success. They are not
physical cancellation proofs. Needed: correlated service/action/migration tokens,
precommit abort state, quiescent destination rollback; source validity preserved.
Sources: VM migration messages, driver/PMC, PPC `Resolve` / pipeline `Outcome`.

## 16. Duplicate/stale IDs, delayed ACK, equal timestamps

Initial: outstanding translation replaced after flush; stale old reply and valid
new reply; merged waiters and bounded response buffer. Order: stale first then
valid, buffer-full then retry. R `TestRepairR2` PASS; R1 backpressure and V equal-time
CU admission PASS; P7 replay rejects changed correlation/order, preserves record IDs.
**Current request-ID correlation PASS; architectural epoch validation NOT IMPLEMENTED.**
Migration completion currently uses a single active transaction and count ACKs,
not full page/epoch sets. Future assert stale/duplicate ACK cannot decrement a new
attempt's barriers, free its frame, change owner or strand legitimate waiters.
Never globally reorder equal-time events; maintain observed order with tokens.

## 17. Frame conservation / retirement

Initial: bounded source/destination one frame each. Order: actual allocator
replacement primitive used by driver, then Free(VA), attempt source reuse and
destination retry. P `TestRepairR4Retention` PASS **as a limitation diagnostic**:
source frame remains consumed and destination is reusable after Free(VA).
It is not a timed-copy or safe-retirement proof. **Safe reclamation BLOCKED.**
Future assert `free + reserved + live + quarantined = physical total`, old/new
tokens distinct, release old token exactly once only after case10/11/12/16 barriers;
double release/stale ACK rejected. No Free(VA) after remap to reclaim source.
Needed: explicit physical frame token API plus complete lifetime information.

## 18. Default-OFF preservation

Initial/configuration: unchanged P7 Tier-1 baseline. No new capability/configuration
was installed; only tests/docs/scripts added in P7A. Order: original P2R/P3–P7,
Figure8, maintenance and complete modules, targeted races, FIR2/4; independent
P7 OFF/trace/native/diagnostic deterministic controls repeated five times.
**Baseline PASS** when cohort commands succeed; original 1087 tracked module files
must hash-identically to P7A entry. P7 independent review's 2298 ns/1716 engine-event
fixture, 38 parity captures and125 physical equalities remain preserved. New V
fixtures retain complete live/replay parity; exact FIR equality is not required
and no timing change was made. Future capability must stay disabled by default,
repeat these checks and add its own ON/OFF stationary-demand controls.

## Interpretation

Runnable existing behavior was exercised, including explicit negative capability
proofs. Cases08–11/15 have no safe stock endpoint/trajectory; they remain specified
prospective tests rather than fake PASS/skip records. Cases02/03/13 deliberately
fail future acceptance under the opt-in tag and ordinary suites remain green.
No conclusion here authorizes active integration or changes historical P3 PARTIAL.

## Final execution result

Authoritative cohort: **16 commands:13 exit0 and3 specified opt-in exit1; zero
unexpected exits.** Both complete suites PASS (Akita28 tested/21 without tests,
MGPUSim31/84). Four new ordinary diagnostic tests pass; the three future assertions
FAIL as the explicit missing-capability proofs above. Repeated new memory fixtures
retain `[3116,3116,3116,3116,3116]` and `[1918,1918,1918,1918,1918]` ns end times.
Their14-record/10-record complete traces preserve2 distinct CU origins as applicable,
correct data/ownership and exact live/offline results. Twenty-nine saved captures
in this cohort have checked parity, including prior P7 scenarios; this is additional
to the independent review's38 captures/125 physical equalities.

Latest original FIR2/4 verifiers PASS; workload/verification/final ns are
12524/871/13395 and15460/871/16331. The separate unchanged migration timing probe
`go test -mod=readonly -count=5 -v -run '^TestP7MigrationTimingProbe$' ./research/libra`
also PASS: five invocations contain50 total observations, raw values in
`results/libra/p07a/migration-repeat.json`, critical-control range4614–4662 ns.
The first host postprocessor incorrectly expected15 values; its accounting error
is recorded and corrected without changing any Go test or raw measurement.
No causal source of timing variation or performance benefit is claimed.

`results/libra/p07a/analysis.json` records counts/times; `final-verification.json`
records source preservation, formatting, documentation and bundle checks.
