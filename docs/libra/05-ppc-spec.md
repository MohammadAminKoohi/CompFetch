# Phase 5 — standalone estimator, live MMP handoff and PPC

**Gate: P5 PASS — standalone estimator, MMP handoff, and PPC decisions validated.**
This is a validated functional approximation and connected offline decision model.
It is not timed LIBRA, hardware-counter support, active prefetching, or a paper
speedup reproduction. Historical **P3 PARTIAL** remains unchanged.

Branch `LIBRA`, entry/current HEAD `a7a0f860456d52b082a8dec9c9cf44015512eb30`.
The user committed previous phases before this task; old reports retain their
historical commits. Initial worktree had only untracked Phase 5 instructions and
`lll.zip`. No commit, branch switch, GRIT merge, dependency upgrade, simulator
architecture/policy/timing change or Phase 6 implementation occurred.

Authoritative final evidence: [validated-complete/](../../results/libra/p05/validated-complete/).
Earlier development logs, `validation/`, `validated/` and `validated-final/` remain historical evidence.
[Initial snapshot](../../results/libra/p05/initial.json) records 3835 initial hashes,
full status/diff/stashes and verification of all 919 Phase 4 manifest entries.
[Preparation](../../results/libra/p05/preparation.md) and
[component contract](05-component-contract.md) were written before implementation.

## A. Actual capabilities and interfaces

The source audit found no modeled NVIDIA local-page access-counter registers,
threshold interrupts, ring buffer or `fetch_access_counter_buffer_entries` path
in `mgpusim/driver/`, `mgpusim/timing/`, or `akita/mem/vm/`. Actual request generation
is in `timing/cu/defaultcoalescer.go`, `vectormemoryunit.go:sendRequest`, scalar
memory generation and the existing `research/libra/trace/collector.go:Attach` CU
port hooks. `akita/mem/vm/protocol.go` defines translation messages, not counter
interrupts. A software field named AccessCount in MMAT is not hardware evidence.
No new simulator instrumentation was inserted to pretend otherwise.

Three components use the **same actual Phase 4 predictor**:

| Component | Owns | Public boundaries |
| --- | --- | --- |
| `estimator.Estimator` | Bounded subscriptions, unsampled observed residuals and input dedup ledger | `Bind`, `Ensure`, `Observe`, `Sample`, `Drain`, `Maintenance`, reset/check/inspection APIs |
| Existing `mmp.Predictor` | Authoritative MMAT ways/strides/access estimates, monitoring identities, trigger table and miss dedup | Original learning/trigger APIs; new `RegisterMonitor`, `ApplyAccessUpdate`, `ReleaseMonitor`, read-only preflight/token checks |
| `ppc.Coordinator` | `(PID,VPN)` owner snapshots, per-GPU future demand, pending decisions, waiters, receipts/reservations | `RecordOwner`, `SetCapacity`, `SubmitPrediction`, `Resolve`, `Resume`, maintenance/reset/inspection |
| `pipeline.Connection` | Narrow call ordering/lifecycle and optional caller-owned audit sink | `Learn`, `Observe`, `Trigger`, `Handoff`, owner/capacity/outcome methods, `TraceFile`, maintenance/reset |

There is no parallel mutable MMAT in the estimator and no duplicated predictor.
Snapshot remains read-only and Restore remains pre-start only. Live estimator
updates never use Restore. Figure 8 uses Restore solely for its supplied fixture.
The original four-way/four-stride matching/learning formulas are unchanged.

The full producer/consumer/type/key/unknown/order/lifetime contract and sequence
diagram are in [05-component-contract.md](05-component-contract.md). Mutable
models use locks, but composition callers must submit a deterministic causal
sequence. No parallel replay admission/order semantics are invented.

## B. Count evidence, monitored pages and safe live updates

Evidence classes are distinct:

- `synthetic_counter_threshold`: explicit synthetic **local** observations plus
  caller-defined threshold notifications. This tests the functional algorithm.
- `tier1_observed_demand_proxy`: opt-in actual P3 post-coalescing CU sends, only
  when a prior causal ownership snapshot says the source GPU is local owner.
  Remote, unknown-owner, instruction and unmonitored observations are excluded
  explicitly. These sends can include replay attempts and are not hardware TLB
  lookup/retirement counts or NVIDIA threshold interrupts.

Default real-trace compatibility mode does not synthesize hardware notifications
from sends. Absent evidence keeps `AccessKnown=false`, `EstimatedAccesses=null`.
Known zero after aging is a non-null zero, not unknown. No estimate comes from
TLB-miss count, number of candidates, future accesses or predicted accesses.

Default functional threshold is **4**, chosen for deterministic tests, not taken
from the paper. A subscription's residual starts at acquisition, so earlier
unmonitored observations are not backfilled. `Sample` consumes **exactly one
threshold** only after that residual reaches 4. Early notifications and duplicates
are explicit no-ops. `Drain` is an explicit functional caller helper; it does not
schedule interrupts. Non-threshold residuals remain pending. Re-selection/way
replacement discards and accounts old residuals rather than crediting a new way.

`Ensure` chooses the first learned data page until way replacement. Selection is
parameterized through explicit `Bind(source,way,vpn,cause)`; callers may select
another valid same-way page. Distance constrains acquisition, not retention: a
sequential stream can advance beyond 512 pages without changing its monitor.
The long-stream regression validates 700 real learning steps and the resulting
28-count prediction/PPC handoff. This is an assumption because no actually prefetched
page exists here. A predicted candidate alone never acquires observed accesses.
Different CU/way subscriptions to the same `(PID,GPU,VPN)` receive separately
accounted fanout units. The per-page evidence is GPU-local, not falsely restricted
to the originating monitoring CU's own sends.

MMP owns `AccessCount`, `AccessKnown` and `MonitoringVPN`. A token carries authentic
source context, way, monitoring VPN and a never-reused generation. New allocation,
way replacement, explicit release and resets invalidate old tokens. Stale updates
cannot affect an unrelated way, including after reset/rebinding. Positive updates
use checked saturating addition; default access bound is 255. Monitor evidence
travels in optional `Candidate.EstimateEvidence`; when absent it is omitted,
preserving Phase 4 serialization. Monitor calls never rewrite LastVPN, stride
slots/sums, the miss ledger, or the Triggered Table. Updated access estimates may
legitimately affect later minimum-access way eviction, as the paper requires.

Monitor operations have a separate causal watermark and preserve the original
last learning/trigger identity. Same-record live updates occur after stage-0
learning and before stage-1 prediction. A later monitor update does not defeat
idempotence for an exact retry of the last trigger after maintenance. The extended
regression and original Phase 4 regression both pass.

### Defaults and paper assumptions

| Parameter | Functional default / interpretation |
| --- | --- |
| Threshold | 4 observed units; unspecified paper interrupt threshold |
| Monitor policy | First learned page until replacement; explicit page/way re-selection API |
| Monitors / event ledger | 4096 / 1,000,000; explicit resource errors |
| Observation delta / pending bound | 2^20 / 2^30; checked pending saturation and loss accounting |
| Counter aging | Right shift 1 at explicit maintenance; unknown remains unknown |
| Residual on aging | Clear and account as discarded, named policy `ClearResidualOnAge` |
| Access estimate bound | Existing MMAT 255; IV-B's 8-bit choice; IV-F's differing 10-bit wording remains an ambiguity |
| Cause | Original/synthetic sequence and seconds, plus separately labeled derived operation ID |
| Workload totals | Checked cumulative uint64; exhaustion requires explicit workload reset, never wrap |

No hardware period, interrupt latency, register area or paper equivalence is claimed.

## C. Exact MMP-to-PPC handoff

`Connection.Trigger` calls the existing `mmp.TriggerPrediction` once and passes
that returned object directly to `Coordinator.SubmitPrediction`. The trace path
uses the same handoff for the actual prediction emitted by the existing adapter.
No candidates are replaced by a handcrafted parallel list.

Per-entry information preserved: PID, requester GPU/CU, original triggering VPN,
request/event ID/time, trigger kind, initiating/speculative role, page VPN,
nullable estimated count and live monitor provenance. A supplied Figure 8
checkpoint is explicitly labeled `synthetic_checkpoint`; a known count without
live proof needs such explicit synthetic provenance. Nil counts remain nil.

**Live connection evidence:** PID **17**, GPU **1**, CU **0**, monitoring VPN **100**,
generation **1**. Seven threshold samples of 4 consume 28 observed units through
`ApplyAccessUpdate`. Trigger **`request:1:17:5`**, event **5**, initiates VPN **101**
and emits **102,103,104,105**. Every actual entry carries **28**, with source label
`synthetic_counter_threshold` and last sample cause
`counter:1:100:4:sample:1:6`. PPC receives and stores 28 for every corresponding
`(PID=17,VPN,GPU=1)` record. Snapshot shows LastVPN=101/stride +1 unchanged.
[Raw live bridge](../../results/libra/p05/validated-complete/connections-1/TestConnection02LiveMonitorPath.json).

**Figure 8 bridge:** actual initiating 0xa2, actual candidates
**[0xa3,0xa4,0xa6]**, count **28 on all four entries**. PPC receives four distinct
PID-tagged pages with exact original source/request identity. This tests the real
MMP object, not a replacement candidate list.
[Raw Figure 8 bridge](../../results/libra/p05/validated-complete/connections-1/TestConnection01Figure8Bridge.json).
The original Phase 4 Figure 8 test also passes unmodified.

## D. Pure PPC and Equation 2

Page records are keyed by **(PID,VPN)**; demand is **(PID,VPN,GPU)**. GPU IDs come
from an explicit configured set (default 1/2, up to eight entries); CPU owner 0 is
never a functioning request GPU. Per-GPU estimates preserve known/unknown state.
A new report replaces that GPU's prior forecast; it is not summed across CUs.
That last-causal-report rule is an explicit functional assumption.

Current owner is nullable observed evidence, not inferred from the requesting
GPU or VPN. Requester and source estimates must be known for comparable decisions;
missing values never become zero. Argmax prefers the current owner on a maximum
tie, otherwise the lowest configured GPU ID. This deterministic tie rule is an
assumption. Incoming estimates saturate at the configured limit (default 255),
while original reported values remain in request metadata.

Default costs are **unknown**. Supplied durations must share a supported unit and
carry provenance. `Tier1DiagnosticCosts` explicitly supplies **370 ns** remote
latency and **4648 ns** migration cost from the bounded P2R serial fixture; it is
not universal calibration. Paper mode uses exactly:

`benefit = L_remote * (A_highest - A_source)`

Migration requires **benefit > cost**, a different destination, no recent/conflicting
move, and known capacity/mapping preconditions. The multiplication/subtraction
use exact wide integers, including negative tests and uint64-limit operands.
Local latency is never silently subtracted in paper mode.

| Unit case | Exact benefit | Expected / observed |
| --- | --- | --- |
| Source 4, destination 28, remote 370 ns | 8880 ns > 4648 ns | Migrate proposal, PASS |
| Source 28, destination 4 | −8880 ns | No profitable move, PASS |
| Source 4, destination 14, cost 3700 ns | 3700 ns = cost | No migration, strict boundary PASS |
| Difference 13, raw 370 ns | 4810 ns > 4648 ns | Paper-equation profitable, PASS |
| Same difference, explicitly separate 302 ns arithmetic diagnostic | 3926 ns < 4648 ns | Different result; not default equation, PASS |

The old **15.3907** diagnostic uses `(370−68)` and is not this default equation's
calibration. No arbitrary GRIT 40/8 costs are reused or blended.

A known CPU-owned page produces only a logical first-touch proposal after known
requester/capacity/mapping preconditions. No CPU residency or first-touch simulator
path was added. Unprofitable remote demand yields a logical `MapRemotePTEOnly`
intention when supported; local demand can be `NoOp/AlreadyLocal`. The recent-move
guard prevents ping-pong; this conservative service model can still propose remote
mapping, rather than claiming a completed PTE or literally doing no service.
`To=-1` denotes no known/applicable target, never CPU ownership inferred from zero.

## E. Pending actions, confirmations, capacity and maintenance

An executable logical proposal has a unique, never-reused decision ID. **Only
explicit outcome confirmation changes logical owner.** Pending is separate from
recent successful migration. Exact duplicate requests produce no new executable
action; cached original metadata is a duplicate receipt, not a current-owner claim.
Overlapping requests update their GPU forecast and remain FIFO waiters. `Resume`
re-evaluates those original identities using current state after an outcome; it
does not reapply old forecasts over newer evidence.

Success/failure/timeout/cancel are explicit. Duplicate/stale/late outcomes cannot
finish another move or change owner twice. Wrong page/from/to/owner is rejected.
Observed owner reassignment cancels obsolete proposals and marks old waiters for
explicit rejection, rather than using them for a new page identity. Mapping
confirmation leaves owner unchanged. Logical mapping receipts are versioned and
invalidated on owner changes.

Capacity evidence is nullable, with explicit reservations. Unknown → defer; no
free destination page → reject. No eviction/fallback or overcommit. A confirmed
move consumes destination capacity. Source capacity is **not** credited unless
an explicit offline outcome proves release; the default retains it, matching the
known missing lifetime guarantee. This is logical accounting, not frame reclamation.
A repeated old capacity snapshot cannot re-inflate confirmed consumed capacity.

Maintenance is called in logical epochs, not manufactured cycles. Preflight
checks validate all component order/epochs and the bounded monitor update batch
before mutation. Order is estimator/MMAT aging → PPC shifts/recent flags/stale
entry handling → optional monitor retirement → original Triggered Table clearing.
Known zero remains known; unknown remains unknown. PPC evicts previously unused
records only if neither pending nor queued. Pending reservations/waiters survive.
Explicit process/workload resets isolate scopes; old token/decision generations
cannot be reused for new state.

## F. All ten mandatory connected scenarios

All use the **real Phase 4 predictor, functional estimator and new PPC**, and pass
five uncached repetitions. [Scenario matrix](../../results/libra/p05/connection-summary.csv).

| # | Test | Result / direct evidence |
| --- | --- | --- |
| 1 | Figure8Bridge | PASS: actual 0xa2/[0xa3,0xa4,0xa6], 28 on all entries, four PPC page records |
| 2 | LiveMonitorPath | PASS: empty predictor → learned way → seven proven threshold updates → actual predictions/PPC counts 28; no Restore shortcut |
| 3 | ActualTraceUnknown | PASS: complete FIR/Transpose/BFS manifests, null estimates, explicit deferrals, no proposals |
| 4 | CrossGPUCoordination | PASS: page (17,101), GPU 1 estimate 4 and GPU 2 estimate 28; benefit 8880 ns selects GPU 2, owner remains 1 until confirmation; PID 18 isolated |
| 5 | RemotePTEOnly | PASS: 4 vs 8 → 1480 ns; mapping intention/receipt never changes owner or MMAT learning |
| 6 | PendingLifecycle | PASS: actual overlapping predictions, one pending action, retained waiter, duplicate suppression, maintenance crossing, success/failure/timeout/cancel and explicit retry |
| 7 | CausalityAndRepeatability | PASS: future-only suffix changes leave every prior prediction/decision byte-identical; five internal identical-stream repetitions |
| 8 | Noninterference | PASS: counts/PPC preserve learned strides, identity and trigger suppression; monitor-after-trigger retry and disabled Phase 4 equivalence |
| 9 | MultiCandidate | PASS: actual initiating/future pages handled independently under mixed ownership, roles/reasons preserved; duplicate handoff creates no extra actions; repeated-candidate unit also passes |
| 10 | AccountingConservation | PASS: observation/sample/proposal/outcome totals reconcile; invalid delta rejected and never-proposed completion cannot mutate ownership |

Exact test names are `TestConnection01Figure8Bridge` through
`TestConnection10AccountingConservation`. The full
[test matrix](../../results/libra/p05/test-matrix.csv) lists every named test and
subtest, not just these summaries. Final machine-readable artifacts under
`validated-complete/connections-{1..5}/` are byte-identical across all five runs.

GPU 2's positive coordination estimate is measured synthetically on its own
locally owned **monitor page 200**, then extrapolated by its actual MMAT way to
trigger page 101 owned by GPU 1. The test does not falsely count a remote access
to page 101 as a local GPU 2 access. Multi-candidate tests keep initiating demand
distinct from speculative candidates and retain original triggering metadata.

## G. Real P3 compatibility and the full proxy bridge

The existing P3 parser/schema are unchanged. Small optional synchronous hooks in
the existing P4 traceadapter observe a record before learning and acquire the
monitor after actual learning, before prediction. Legacy calls install nil hooks
and preserve behavior. No stream is sorted and no authentic record is fabricated.
Only actual selected data L2 misses train; instruction population remains separate.

| P3 trace | L2 misses / data learning | Handoff pages with absent count evidence | Proposals |
| --- | --- | ---: | ---: |
| FIR | 13 / 11 | 32 | 0 |
| Matrix Transpose | 54 / 52 | 210 | 0 |
| BFS | 40 / 29 | 86 | 0 |

For that negative-path interface test, triggers are explicitly synthetic first-miss
stand-ins. All initiating/candidate estimates remain null and **every PPC entry
defers with insufficient_requester_estimate**. Native stock-trigger populations
remain zero; they are not renamed far faults or required to generate migrations.

The separate opt-in proxy test uses real recorded sends with prior owner snapshots:

| Trace | Data send observations | Admitted monitored-local units | Unknown owner | Remote excluded | Unmonitored | Samples / sampled units |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| FIR | 1648 | 16 | 161 | 632 | 839 | 4 / 16 |
| Transpose | 2112 | 8 | 512 | 432 | 1160 | 2 / 8 |
| BFS | 19049 | 528 | 547 | 0 | 17974 | 132 / 528 |

After each complete input, an **explicit synthetic post-trace handoff probe**
checks the positive real-observation chain: source is an authentic monitored CU,
all observations are already in the past, and the resulting actual MMP estimates
reach PPC with `tier1_observed_demand_proxy` provenance. FIR GPU1/CU1/PID1 carries
**16**, Transpose GPU2/CU0/PID1 carries **8**, BFS GPU1/CU0/PID1 carries **48** from
one selected monitored way. These are not new P3 records, natural faults, hardware
threshold events or accuracy/performance measurements. The total BFS sampled units
528 span several monitors and must not be confused with the single-way probe 48.
No active operation occurs.

[Trace/count summary](../../results/libra/p05/trace-summary.csv) and
[full analysis](../../results/libra/p05/analysis.json) preserve exact source/request,
count and proposal data. A separate disabled-mode test compares actual predictions
byte-for-byte with archived Phase 4 FIR output, not merely another new predictor.

## H. Repairs found during this phase

1. **Partial maintenance on invalid cross-component order.** Estimator aging could
   succeed before PPC rejected an older cause, leaving a failed operation with
   changed counts. `TestMaintenanceRejectedOrderDoesNotAge` reproduces it.
   [Before FAIL](../../results/libra/p05/maintenance-order-before.log),
   [after PASS](../../results/libra/p05/maintenance-order-after.log). Preflight now
   checks component epochs/order and the full bounded monitor batch. A two-monitor
   ledger-capacity test additionally proves no partial aging; token retirement
   remains possible when the update ledger is full.
2. **Global accounting overflow across process reset.** Per-config product bounds
   alone did not cover repeated process resets freeing ledger slots while keeping
   workload totals. `TestObservationAccountingCannotWrapAcrossProcessReset`
   demonstrates two maximal inputs. [Before FAIL](../../results/libra/p05/accounting-overflow-before.log),
   [after PASS](../../results/libra/p05/accounting-overflow-after.log). Cumulative
   checked admission now rejects overflow before consuming evidence; explicit
   workload reset is required. It never wraps or silently discards a valid count.
3. **Monitor retention incorrectly reapplied acquisition distance.** Rebinding
   the same token on each learned miss checked its original page against the
   advancing LastVPN. A valid sequential stream failed at distance 512 despite
   retaining the same way. The acquisition check now follows the same-token
   retention check; actual new selection still requires distance <512.
   `TestMonitorRetainedAcrossLongSequentialStream` runs 700 learned misses, then
   proves real predictions/PPC entries receive count 28 from the original page.
4. **Rejected process reset partially cleared state.** A PPC owner observation
   at sequence 10 followed by reset at 6 let estimator/MMAT clear before PPC
   rejected order. Explicit read-only cause/PID preflight now precedes reset
   mutations. `TestRejectedProcessResetPreservesAllComponents` checks exact
   before/after snapshots on rejection, invalid PID, and successful later reset.
   Both final-review regressions preserve [before FAIL](../../results/libra/p05/final-review-reproducers-before.log)
   and [after PASS](../../results/libra/p05/final-review-reproducers-after.log).
5. **Fixture/reporting corrections.** One initial unknown-cost test accidentally
   created a valid pending move before removing cost evidence; the fixture now
   supplies unknown cost before that request, preserving its original assertions.
   Early relative test-output paths were relocated into p05 after verifying they
   were newly created; the harness now requires absolute paths. Final scripts
   supply absolute destinations. All raw development failures remain historical.

No old test was weakened or skipped. No shared simulator repair or workaround
was applied. Original Figure 8 and duplicate-trigger-after-maintenance pass,
including the new variant with an intervening live monitor update.

## I. Commands and complete validation

Reproduce from repository root using a fresh destination:

```bash
python3 scripts/libra-phase5.py --out results/libra/p05-recheck/validated-complete
python3 scripts/libra-phase5-report.py --root results/libra/p05-recheck
```

The [15 exact final commands](../../results/libra/p05/validated-complete/commands.json)
record cwd, local toolchain/cache environment, raw logs and exit codes. All exit 0.
They include focused unit tests, five independent uncached connection runs,
`-race` across MMP/estimator/PPC/pipeline, coverage, existing P2/P2R/P3/P4 checks,
both full Go suites and the original two-/four-GPU FIR verifiers.

```bash
# Separately in akita/ and mgpusim/
go test -mod=readonly -count=1 ./...
# mgpusim/, focused pure logic / connections
go test -mod=readonly -count=1 -json ./research/libra/mmp/... ./research/libra/estimator ./research/libra/ppc
go test -mod=readonly -count=1 -json ./research/libra/pipeline
go test -mod=readonly -count=1 -race ./research/libra/mmp/... ./research/libra/estimator ./research/libra/ppc ./research/libra/pipeline
```

**Final totals:** 236 pure named tests/subtests and 26 connection named
tests/subtests × five independent uncached runs; zero failures or skips. All ten
mandatory scenarios PASS; 19 saved JSON artifacts byte-identical in all five runs.
The race run passes. Complete Akita: 28 tested packages/21 without tests;
MGPUSim: 28 tested/84 without tests. Original MMU visibility/allocator rollback
reproducers and clean/dirty migration assertions pass unchanged.

| Fresh original FIR regression | Workload end ns | Verification copy ns | Final ns | Correct |
| --- | ---: | ---: | ---: | --- |
| 2 GPUs | 12559 | 872 | 13431 | PASS |
| 4 GPUs | 15461 | 872 | 16333 | PASS |

These are serial timing baselines with length1024/page4096, not timed LIBRA.
Earlier cohorts retain naturally varying baseline timings. No timing correction,
calibration fit or simulated speedup is inferred. Statement coverage MMP83.2%,
diagnostic99.3%, adapter87.9%, estimator75.8%, PPC86.7%, pipeline76.9% is
supplementary. Acceptance rests on exact state, identities, counts, actions/reasons,
confirmations and unchanged baseline assertions.

## J. Preservation, limitations and gate

[Final verification](../../results/libra/p05/final-validation.json) and
[artifact inventory](../../results/libra/p05/artifact-manifest.json) check branch,
initial source/evidence/dependency hashes, old test preservation, formatting,
script/JSON validity and local links. Only the explicitly authorized MMP live
extension/optional adapter hooks and current STATUS alter pre-existing files.
New packages are `estimator`, `ppc` and narrow `pipeline`. Every changed source,
test, script and document is listed in [STATUS](STATUS.md) and the machine-readable
inventory. `results/libra/p05/verify-final.py` reproduces the preservation checks;
run it after the report reconciler. It also verifies original way matching and
stride-learning function bodies, all pre-existing test hashes, dependency files,
local links, Go formatting and JSON/Python syntax. The existing source modules, Go 1.22.2/local Akita dependency,
64-CU topology, network, 4096-byte pages, TLB/MMU, migration pinning and timings
remain. Tracing is still disabled by default.

Remaining blockers: genuine far faults and local-counter hardware interrupts;
source-frame reachability/reclamation and permanent pinning; CPU residency/first
touch; proactive PTE-only prefetch and timed admission; paper L3/per-GPU GMMUs,
ISA/topology/interconnect fidelity; sparse training/trigger populations and global
timing uncertainty. None is silently reclassified as solved by logical outcomes.

**Scientific classes:** synthetic functional state-machine tests; offline observed
send proxies; fresh timed **original baseline regressions only**. No active page
prefetches, completed simulator migrations, paper accuracy/coverage, speedups,
GRIT comparisons or Phase 6 oracle/baseline replay are claimed.

**P5 PASS:** the connected estimator → existing MMP → actual estimated candidates
→ PPC path is tested, including all ten mandatory scenarios. **Next recommendation:
review and authorize Phase 6 offline shadow replay separately if desired. STOP
after Phase 5.** Timed LIBRA integration remains unavailable.
