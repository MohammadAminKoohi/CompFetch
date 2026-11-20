# Phase 4 — standalone LIBRA MMAT/MMP

**Gate: P4 PASS — Standalone LIBRA MMP validated.**
**Standalone prediction validated; authentic far-fault integration and timed
prefetching remain unavailable.** Phase 3 remains historically **PARTIAL**.
The user explicitly authorized the controlled-trigger compatibility exception;
this is not an architectural far-fault implementation or paper reproduction.

Branch `LIBRA`, HEAD `b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged.
The worktree includes earlier uncommitted repairs/tracing and the new standalone
code. No commit, branch switch, GRIT merge, dependency upgrade, simulator edit,
page migration, PPC or access-estimator implementation occurred.

**Authoritative evidence:** [validated-final/](../../results/libra/p04/validated-final/).
Earlier `validated/`, pilot/unit logs and the deliberately failing bug reproducer
are historical development evidence. They are preserved, not substituted for
final results. [initial.json](../../results/libra/p04/initial.json) records full
status/diff, stashes, 2914 initial file hashes and verification of all 1490 P3
manifest entries before changes. [Preparation audit](../../results/libra/p04/preparation.md)
records unresolved issues and implementation assumptions adopted before coding.

## A. Architecture and interfaces

The pure Go core is [mmp/](../../mgpusim/research/libra/mmp/). It imports only
standard-library packages; `core-dependencies.log` verifies independence from
Akita, MGPUSim timing and migration code. APIs:

- `New(Config)` validates bounded configuration.
- `ObserveTLBMiss(Event)` admits one observed learning event exactly once.
- `TriggerPrediction(FaultTrigger)` reads trained MMAT and produces proposals.
- `Maintenance(epoch, force)` clears Triggered Tables using explicit logical epochs.
- `ResetProcess(PID)` discards that process's contexts, dedup ledger and trigger
  entries, retaining global causal order for other processes.
- `Reset()` starts a new workload, resetting all state and event ordering.
- `Snapshot(Source)` deep-copies one context; `Restore(CUState)` imports validated
  initial state before the first ordered event. Restore is a checkpoint/fixture
  interface, not an access estimator.

`Source` carries GPU, CU and PID. `Event` adds sequence/event ID, timestamp,
request ID and VPN. `FaultTrigger` adds an explicit source kind and optional
currently unavailable VPNs (resident/pending), supplied by the caller.

Core calls are mutex-protected. Callers must supply causal order; parallel
arrival does not establish a deterministic order. Sequence/time cannot decrease.
Same-event learning precedes triggering. Duplicate current learning is idempotent;
learning after its same-event trigger is rejected. A bounded source/request ledger
prevents repeat training even under a later event ID. Reusing that request for a
different VPN is rejected. Failed admissions leave learning/bookkeeping unchanged.
Map iteration never determines way selection, replacement or candidate order.

## B. Complete MMAT organization and learning

Context key is **(GPU, originating CU, PID)**, with four ways and four signed
stride slots/way by default. Separate PID-tagged functional contexts avoid aliasing
virtual addresses; the paper describes process-context MMAT reloading instead.
This concurrent functional representation is not a hardware storage claim.

Each way contains validity, last VPN, access count plus its known/unknown flag,
four valid stride/count slots, exact sum, and optional monitoring VPN. The access
count is the paper's **runtime-monitored per-page access estimate**, not the
number of TLB misses. Learning never invents that estimate or updates monitoring
hardware. Cold estimates are explicitly unknown; their numeric replacement
priority starts at zero. Figure 8 imports its specified count of 28. Real-trace
candidate estimates remain `null`. Implementing the runtime estimate is Phase 5.

Learning selects the closest valid way using overflow-safe unsigned absolute VPN
distance **strictly less than 512 pages**. Equal distances choose the configured
slot tie rule. With no match, use an unused slot, or replace the way with the
smallest access-count field. Replacement clears all old strides, access metadata
and monitor identity. A first observation establishes last VPN without inventing
a stride from address zero.

For a matching way, calculate a checked signed difference. A matching valid
stride increments until saturation; otherwise use an empty stride slot or replace
the least frequent stride. A new stride starts at one. Recompute the sum from
valid slots, then retain the observed VPN as last VPN. A fifth stride replaces
one slot; it never increases capacity. Zero is a valid observed stride. A
transition outside the configured signed range is reported as
`stride_out_of_range`, advances last VPN, and leaves stride counts unchanged.
There is no truncation, wrapping, hidden decay or silently fabricated stride.

### Parameters and paper ambiguity register

| Parameter/rule | Default | Status / interpretation |
| --- | --- | --- |
| Ways / strides | 4 / 4 | SPECIFIED, IV-B/Figure 10; API permits 1..4 for explicit functional tests |
| Way match | distance < 512 | SPECIFIED, IV-B |
| Way eviction | minimum access count | SPECIFIED, IV-B |
| Stride eviction | minimum occurrence count | SPECIFIED, IV-B |
| Likelihood / depth increment | count/sum; 25% | SPECIFIED, IV-B/Figure 8 |
| VPN bounds | 0..2^36−1 | IV-B's logical VPN width; configured VPN validity does not prove allocation |
| Stride range | −32..31 | ASSUMED signed two's-complement interpretation of six bits; configurable |
| Stride / access maximum | 63 / 255 | IV-B field widths; functional uint64 storage with enforced bounds |
| Sum | exact valid-count sum (default ≤252) | Fits IV-B's 8-bit sum; no independent saturation that corrupts probabilities |
| Counter overflow | saturate, no decay | UNSPECIFIED by paper; named policy, unsupported policies rejected |
| Way / stride ties | lowest slot | UNSPECIFIED; configurable lowest/highest slot, deterministic |
| New-way / new-stride initialization | last-only / count 1 | UNSPECIFIED; explicit cold-start assumption |
| Trigger capacity / overflow | 1024/GPU, FIFO | UNSPECIFIED functional capacity/maintenance assumption |
| Trigger clear interval | 0 (explicit clear only) | UNSPECIFIED period; caller may configure a positive epoch interval |
| GPU / CU identifier bounds | 1..32 / 0..63 | Tier-1 functional limits, configurable; GPU 0 rejected |
| Context / request-ledger bounds | 4096 / 1,000,000 | Functional resource bounds; explicit error/reset, no silent history eviction |
| Unknown access estimates | null; priority field 0 | No runtime estimator exists in Phase 4 |

The paper's IV-F area discussion describes 100 SMs and a 10-bit total access
counter, differing from IV-B's field description and the evaluated 108-SM GPUs.
This code does **not** claim bit-exact hardware/area fidelity. Go arithmetic is
checked; configuration bounds guarantee exact uint64 products for depth ratios.
No decay, hardware maintenance period, or field packing is inferred from area data.

## C. Dynamic-depth prediction

For every valid stride with count C and total S > 0:

`probability = C / S`

`depth = floor(100 * C / (S * DepthThresholdPercent))`

The decision uses integer arithmetic, not rounded display probabilities. Each
nonzero stride proposes `triggerVPN + k*stride`, for k=1..depth, anchored on the
triggering page rather than last learned VPN. Every step checks configured VPN
bounds and arithmetic overflow/underflow. Zero strides produce no expansion.
Overlapping candidates are deduplicated, the initiating page is excluded from
future candidates, and caller-supplied unavailable pages are filtered. Invalid,
duplicate, zero-stride and filtered attempts are counted separately.

Return the initiating page in `Initiating`, future candidates in ascending VPN
order, selected way and exact probability operands/depths. Unknown access estimates
are null. No history/no matching way/zero total yields only the initiating page.
An unsuppressed request is still logical: it does not allocate, map, migrate or
prefetch anything. The Triggered Table records initiating pages, not predictions.

## D. Exact Figure 8 reproduction

Input way: last VPN **0xa0**, access estimate **28**, strides **+2,+1,−2,−4**,
counts **48,32,5,7**, total **92**. Trigger is **0xa2**, using the synthetic
interface with no additional learning event inserted into this supplied state.

| Stride | Exact likelihood | Depth | Future candidates |
| --- | --- | ---: | --- |
| +2 | 48/92 = 0.5217391304 | 2 | 0xa4, 0xa6 |
| +1 | 32/92 = 0.3478260870 | 1 | 0xa3 |
| −2 | 5/92 = 0.0543478261 | 0 | none |
| −4 | 7/92 = 0.0760869565 | 0 | none |

The printed figure's approximation `7/92=0.058` is inconsistent; exact arithmetic
is used. It remains below 25% and does not change the expected candidates.

**Expected and actual:** selected way 0; initiating **0xa2**, future candidates
**[0xa3,0xa4,0xa6]**, access estimate **28 on all four entries**, no duplicates,
no invalid candidates. **PASS**, repeated identically five times.
[Raw Figure 8 output](../../results/libra/p04/validated-final/focused-1/figure8.json).
The generic algorithm produces it; no example-specific production branch exists.

## E. Triggered Table and corrected Phase 4 bug

One bounded table per GPU is shared across that GPU's CUs, with key (PID,VPN).
Different GPUs/processes remain independent. A duplicate page trigger is
suppressed without creating another request or learning anything. FIFO overflow
is explicit in the result; maintenance clears entries without erasing MMAT or
its request ledger. A positive configured interval clears on logical epoch
boundary crossings; repeated calls in one epoch do not clear again.

A new regression exposed a correctness bug in this phase: after explicit table
clearing, retrying the **same ordered trigger event** could generate another
request and repopulate the table. The page-level table alone cannot provide
event idempotence across maintenance. `TriggerPrediction` now detects the latest
already processed trigger independently of table membership. It suppresses that
retry without insertion, while a subsequent new event can trigger after clearing.

Smallest reproducer: `TestDuplicateTriggerAfterMaintenance`.
[Before: FAIL](../../results/libra/p04/duplicate-trigger-before.log);
[after: PASS](../../results/libra/p04/duplicate-trigger-after.log), also included
in all final unit/race/full-suite runs. No assertion was weakened. An early unused
import build error was corrected and retained in `unit-first.log`. Diagnostic
baseline boundary accounting was also checked explicitly so rejected arithmetic
attempts are reported rather than silently counted as zero.

## F. Phase 3 compatibility and strict trace adaptation

[mmp/traceadapter](../../mgpusim/research/libra/mmp/traceadapter/adapter.go) reuses
unchanged `trace.Read`. No Phase 3 schema or collector changes were needed.
The adapter streams records in original event-ID order, preserving equal-time
order and authentic GPU/CU/PID/request/VPN values. It never sorts an authentic
stream. Only `tlb_miss` at **L2** trains; L1 misses, hits, merges, walks and
mapping responses do not. A duplicate L2 request causes a replay error rather
than silent repeat training. Invalid identity, VPN, version, type, truncation or
ordering errors remain parser failures.

Selection is explicit: default `data` = vector+scalar; alternatives `vector`,
`scalar`, `instruction`, `all`. FIR verification gives **5 / 6 / 2 / 13** misses
for those four alternatives and **11** by default. Instruction accesses are
never silently included in data-only learning.

| Trigger mode | Meaning |
| --- | --- |
| none (default trace mode) | Learn only, no predictions requested |
| synthetic_first_miss | Explicit synthetic sensitivity: offer each selected L2 miss after learning; Triggered Table admits its first retained GPU/PID/VPN occurrence |
| stock_migration_trigger_proxy | Only actual recorded migration_trigger events; explicitly not genuine far faults |
| GenuineFarFault | Reserved enum; rejected as unavailable, not implemented |

A related miss then trigger never trains twice. The adapter emits each callback
before requesting the next record. Prefix tests prove future suffixes do not
change previous outputs. File replay requires a complete matching Phase 3
manifest and reconciles every recorded event count. Controlled test outcomes
use the explicit `controlled` manifest format; ordinary benchmarks use run.json.
On any error the replay is unsuccessful; its predictor may contain a validated
prefix and must be reset before reuse. CLI runs use a fresh predictor per input.

The shared page table still has no paper-equivalent far-fault service. Synthetic
inputs test the algorithm; stock migration inputs test a labeled Tier-1 proxy.
Neither changes historical P3 PARTIAL. Future integration needs a real per-GPU
translation-visibility/fault endpoint, then can connect to this independent
trigger API. No MMU redesign or architectural fake was introduced.

## G. Unit tests, races and regressions

**160 named test/subtest results (20 top-level), five uncached repetitions,
0 failures and 0 skips in the final focused cohort.** Every name/result is in
[unit-test-matrix.csv](../../results/libra/p04/unit-test-matrix.csv), with raw Go
JSON in `validated-final/focused-{1..5}.log`.

| Area | Tests/assertions represented in the matrix | Final result |
| --- | --- | --- |
| Way selection | empty, match, two eligible nearest, no match, all four occupied/fifth replacement, equal-distance/configured ties, 511 vs 512, configured threshold | PASS |
| Stride learning | +1,+2,+16,−1,−4, alternating 1/4/8, fifth stride, least-frequency ties, zero, +31/−32 and invalid +32/−33, huge unsigned difference | PASS |
| Counters / state | saturation without decay, maximum safe products, exact sums, checkpoint validation/copying, way replacement resets, context/ledger bounds | PASS |
| Prediction | exact Figure 8, dominant/multiple/equal likelihoods, zero totals, overlapping candidates, zero stride, threshold 30/50, bounds and unavailable pages | PASS |
| Arithmetic references | 500 fixed-seed independent big-integer address checks; 100 rational-arithmetic depth checks | PASS |
| Identity / lifecycle | two CUs, two GPUs, two PIDs, process/workload reset, deterministic repeated runs, concurrent snapshots | PASS |
| Triggered Table | first/duplicate, cross-CU suppression, GPU/PID independence, explicit/periodic clearing, FIFO, MMAT preservation, duplicate event across clear | PASS |
| Robustness / causality | invalid config/events/IDs/time/VPN, genuine-fault rejection, same-request learning idempotence, ordering and no future leakage | PASS |
| Adapter / diagnostics | all access selections, parser rejection, duplicate requests, bounded inputs, manifest counts/completeness, synthetic/stock separation, score censoring/budget/bounds | PASS |

Final statement coverage: core **98.2%**, diagnostics **99.3%**, adapter **91.6%**.
Coverage is supplementary, not proof of algorithm correctness. Race detector
passes all three packages, including concurrent snapshots; callers still must
establish causal input ordering.

Exact commands, with local Go 1.22.2 and sibling dependencies unchanged:

```bash
# Repository root; fresh output required
python3 scripts/libra-phase4.py --out results/libra/p04-recheck/validated-final
python3 scripts/libra-phase4-report.py --root results/libra/p04-recheck
# mgpusim/, focused tests (five independent count=1 runs in the script)
go test -mod=readonly -count=1 -json ./research/libra/mmp/...
go test -mod=readonly -count=1 -race ./research/libra/mmp/...
# Separately from akita/ and mgpusim/
go test -mod=readonly -count=1 ./...
```

The [51 exact commands](../../results/libra/p04/validated-final/commands.json)
all exit 0. Logs include original P2/P2R failures now passing, MMU/TLB correlation,
allocator rollback, P3 source attribution/parser/integrity and both full suites.
Two additional CLI rejection checks pass: an explicit trace-only trigger option
cannot silently override synthetic mode, and a genuine-fault mode is rejected
as unavailable. Both exit 1 intentionally, without publishing a success summary;
[supplemental commands](../../results/libra/p04/supplemental-commands.json)
preserve flags, expected status and raw logs.
Akita: **28** tested packages pass; MGPUSim: **25** tested packages pass.
Both original FIR CPU verifiers report `Passed!`: two GPUs workload/verification/
final **12558/871/13429 ns**, four GPUs **15461/872/16333 ns**. These are fresh
**timed baseline** measurements with no MMP integration. Differences from prior
FIR times remain within observed variability; no exact-cycle equality claim.

## H. Controlled synthetic experiments

All generated sequences, fixed seed, raw decisions and summaries are saved under
`validated-final/synthetic-{1..5}/`; all inputs/decisions/summaries are byte-identical
across five runs. [Synthetic comparison table](../../results/libra/p04/synthetic-summary.csv).

The fixed scoring window is **the next eight learning observations from the same
GPU/CU/PID**, chosen before the pilot runs. All three models share trigger-table
admissions and a maximum budget of **four future candidates/request**. Next-page
expands +1; single-stride repeats the last representable observed stride; MMP
uses its dynamic depths. Models are not forced to fill unused budget. Initiating
pages are excluded. Score already fixed candidates only after generation; require
a complete eight-observation future window. Tail candidates are explicitly
censored, not assumed unused. Unique-page counts include source identity;
per-trigger candidate instances are separately counted.

| Synthetic fixture | Learning events | Accepted requests | MMP future candidates | Correct / scored | Hit fraction |
| --- | ---: | ---: | ---: | --- | ---: |
| A sequential, 100 onward | 160 | 160 | 636 | 604 / 604 | 1.0 |
| B +16, 100 onward | 160 | 160 | 636 | 604 / 604 | 1.0 |
| C −4, 200 downward | 48 | 48 | 187 | 156 / 156 | 1.0 |
| D three regions (+1,+2,+16) | 288 | 288 | 1140 | 554 / 1108 | 0.5 |
| E alternating +1,+4,+8 | 160 | 160 | 479 | 150 / 455 | 0.32967 |
| F irregular, seed 0x4c49425241 | 256 | 246 | 454 | 0 / 434 | 0 |
| G two CUs (+1 versus +16) | 160 | 160 | 632 | 568 / 568 | 1.0 |
| H two GPUs, overlapping identical VPN stream | 160 | 160 | 632 | 568 / 568 | 1.0 |

D begins with the requested 100/101/102, 1000/1002/1004, 2000/2016/2032 regions
and revisits advancing streams. It learns independent ways, but the eight-event
window includes other regions, so not all four same-way candidates appear inside
that window. It yields more correct instances than single-stride (554 vs 372),
without a higher hit fraction (both 0.5). E learns the three occurrence frequencies
but independent stride expansion does not encode the alternating phase/compound
future sums. F has unstable distant addresses, skips unrepresentable transitions,
and suppresses ten repeated-page triggers; it does not learn useful predictions.
No attempt was made to tune these outcomes toward the paper's reported accuracy.

A next-page baseline hits 608/608 sequential candidates, but 0/608 on +16 and
0/160 on −4. Single-stride and MMP both reach 1.0 on fixed strides. G demonstrates
separate CU state; H demonstrates separate GPU state. Metrics include invalid
attempts, internal duplicate collisions, zero-stride skips, unique source pages
and candidate-depth distributions in the per-pattern JSON. Invalid candidates
are never emitted; overlap counters describe rejected duplicate attempts, not
duplicate output. C rejects one boundary-crossing attempt. No page coverage,
completed prefetch, speedup or migration claim is made.

## I. Actual Phase 3 trace consumption

All seven final P3 traces are read unchanged, in three distinct trigger modes.
[Trace summary](../../results/libra/p04/trace-summary.csv) and
[full analysis](../../results/libra/p04/analysis.json) retain all values.

| Recorded trace | L2 misses | Data learning (vector/scalar) | Stock triggers | Synthetic requests / candidates |
| --- | ---: | --- | ---: | --- |
| FIR, each of five runs | 13 | 11 (5 / 6) | 0 | 11 / 21 |
| Matrix Transpose | 54 | 52 (48 / 4) | 0 | 52 / 158 |
| BFS | 40 | 29 (7 / 22) | 0 | 29 / 57 |

The remaining misses are instructions: 2 FIR, 2 Transpose, 11 BFS. Only Transpose
has an unrepresentable signed transition (one), explicitly counted rather than
wrapped. All no-trigger/stock-trigger benchmark replays generate **zero requests**:
there is no real trigger population to score. No genuine-fault accuracy is claimed.

Synthetic-first-miss sensitivity on FIR/BFS has **zero full-window scored
candidates**; hit fractions are null. Transpose has 38 correct of 62 scored
candidate instances (0.612903), with **96 of 158 candidates censored**. This small,
synthetically triggered LL-miss diagnostic is not benchmark prefetch accuracy:
it scores subsequent selected L2 misses, so uses hidden by cached translations
are absent. It is not a reproduction of the paper's 81.8% or prefetch coverage.

Controlled P3 migration trace: one authentic L2 miss plus **one stock migration
trigger**, producing one logical initiating request and zero future candidates
because history has no stride. Controlled owner-preserving remote trace: one
L2 miss, two demand RDMA records and **zero stock triggers**, hence zero prediction
requests in stock mode. Neither is renamed a genuine far fault.

Identical FIR input replay repeated five times produces byte-identical observations,
decisions and summaries. Across the five distinct original FIR recordings, each
CU's selected data VPN sequence also matches. Raw event IDs/request IDs/timestamps
remain intact; no trace was sorted or normalized for actual processing. Later
work must still assess other workloads and cross-CU trigger-order sensitivity.

## J. Remaining blockers, preservation and code inventory

| Deferred issue | Effect after Phase 4 |
| --- | --- |
| Authentic far-fault service | Full paper-equivalent triggering unavailable; requires reviewed architectural visibility/fault work |
| Source-frame reclamation | Timed repeated/capacity migration remains unsafe to claim |
| Permanent pinning | Repeated migration unavailable; unchanged |
| CPU first-touch | Tier-2 placement/UVM difference; unchanged |
| L3 hierarchy / per-GPU GMMUs | Actual L2/shared MMU remain Tier-1 proxies; major fidelity work deferred |
| Proactive PTE-only prefetch / timed admission | Not implemented; candidates perform no mapping or memory operations |
| Access estimates / PPC | Monitor/count fields exist, but runtime estimator, cost decisions and coordinator are Phase 5+ |
| Timing uncertainty | Authentic record order preserved; global nondeterminism still limits fine performance comparisons |
| Benchmark / ISA / network configuration | 64-CU GCN, 4 KiB pages, GPU-resident initialization and stock links remain different from paper |

New production: `mmp/config.go`, `mmat.go`, `predictor.go`, `triggered_table.go`,
`diagnostic/study.go`, `diagnostic/patterns.go`, `traceadapter/adapter.go`, and
`mgpusim/cmd/libra-mmp/main.go`. New tests: `mmat_test.go`, `predictor_test.go`,
`triggered_table_test.go`, `diagnostic/study_test.go`, `traceadapter/adapter_test.go`.
New scripts: `scripts/libra-phase4.py`, `scripts/libra-phase4-report.py`.
Docs: this report and STATUS. All mmp paths are relative to
`mgpusim/research/libra/mmp/`. No pre-existing simulator or tracing source changed.

[Final preservation checks](../../results/libra/p04/final-validation.json) and
[exact file/hash inventory](../../results/libra/p04/artifact-manifest.json)
verify all prior source, tests, dependencies and P2/P2R/P3 evidence, excluding
only the intentional STATUS update. Both go.mod/go.sum pairs remain unchanged.
Tracing remains disabled by default because the collector and its hooks are
unchanged. The whole phase adds an independent consumer, not a simulator policy.

## K. Phase 5 readiness and STOP

**Algorithmic readiness:** the standalone MMAT, dynamic-depth MMP, bounded
Triggered Table, controlled trigger interface, strict adapter and causal
prediction diagnostics are ready for review and future standalone access-estimator/
PPC work. The stored monitoring VPN and access estimate provide the required
state boundary; no estimator or cost policy was implemented early.

**Simulator-integration readiness:** authentic far faults, frame lifetime,
repeated migration, first touch, proactive mapping/prefetch admission and paper
architecture remain unresolved. P4 PASS does not remove those blockers or change
historical P3 PARTIAL. **No Phase 5 or Phase 6 implementation was started.**

**Recommendation: review Phase 4 and request explicit approval before the next
phase. STOP here.**
