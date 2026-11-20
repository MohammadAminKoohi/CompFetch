# Phase 6 — connected offline shadow replay

**Gate: P6 PASS — Offline shadow replay validated.** This gate concerns the
standalone connected replay, scoring, analytical state and regressions. Historical
P3 PARTIAL, P4 PASS and P5 PASS remain unchanged. Genuine far faults, hardware
local counters, active PTE prefetch and timed LIBRA remain unavailable. No Phase7
integration or architecture change occurred.

Branch LIBRA, entry/current HEAD `a7a0f860456d52b082a8dec9c9cf44015512eb30`.
All uncommitted P5 work, instructions, PDF and original evidence are preserved.
Go1.22.2, MGPUSim v3, sibling Akita v3.0.0-alpha.31 and ../akita replacement
are unchanged. No commit, branch switch, stash, reset, GRIT merge or dependency
change. Initial status/diff/stashes and5225 file hashes are in
[initial.json](../../results/libra/p06/initial.json). Both full suites and
Figure8/live P5 smoke passed before code: [entry commands](../../results/libra/p06/entry-commands.json).

**Final evidence is `validated-authoritative/`.** `validation/`, `validated-final/`
and `validated-complete/` retain earlier complete cohorts and development checks;
`validated-release/` also predates the final process-lifetime repair. All earlier
cohorts are historical, not the authoritative final source snapshot.

## 1. Contracts, real connection and source inventory

[06-replay-contract.md](06-replay-contract.md) was written before implementation.
It specifies sources, identities, causal order, unknowns, lifecycle, scoring and
stopping rules. The existing parser, MMAT, access estimator and PPC are reused.

```mermaid
flowchart LR
    T[Strict P3 JSONL + complete manifest + hash binding] --> A[Existing traceadapter]
    A --> L[Existing MMP learning]
    A --> E[Existing estimator: optional local sends]
    E --> U[Existing live MMAT update]
    U --> M[Existing MMP TriggerPrediction]
    L --> M
    M --> H[Existing pipeline Handoff]
    H --> P[Existing PPC SubmitPrediction]
    P --> D[Logical decision: owner unchanged]
    D --> O[Explicit offline outcome + Resume]
    O --> P
    H --> S[Post-hoc scoring]
```

Actual entry: `replay.Run(context,Config,emit)`, constructing fresh MMP →
`pipeline.New` → estimator/PPC on every call. Actual P3 consumption uses
`Connection.TraceFileWithOptions` → unchanged strict P3 parser and actual P4
adapter → existing MMAT learning/monitor acquisition/trigger → existing Handoff.
There is no second LIBRA predictor or coordinator.

Only two prior production files change relative to the P6 entry snapshot:

| Existing file | Small compatibility extension |
| --- | --- |
| `mgpusim/research/libra/pipeline/pipeline.go` | Optional synchronous before-record/after-learning/after-record boundaries and explicitly counterfactual observed-owner suppression; legacy TraceFile delegates with empty options |
| `mgpusim/research/libra/mmp/traceadapter/adapter.go` | AfterRecord callback, preserving native order, strict parsing and error propagation |

New production: `mgpusim/research/libra/replay/{config,runner,scoring,model,files,fixtures}.go`;
CLI `mgpusim/cmd/libra-replay/main.go`. New tests:
`replay/{connection_test,robustness_test,trace_bridge_test}.go`, CLI `main_test.go`.
Scripts: `scripts/libra-phase6.py`, `scripts/libra-phase6-report.py`.
Docs: this report, replay contract, integration readiness and STATUS.
[Final inventory](../../results/libra/p06/artifact-manifest.json) lists every path/hash.
No MMU/TLB/protocol/driver/allocator/scheduler/topology/latency file is modified.
Existing MMP algorithm, estimator and PPC source are unchanged from P5.

## 2. Input, output and CLI behavior

Example from `mgpusim/` using an explicit binding file produced from the trusted
P3 artifact hashes (paths may be absolute or relative to the invocation):

```bash
go run -mod=readonly ./cmd/libra-replay \
  --trace ../results/libra/p03/validated-metadata/fir-1-on/trace.jsonl \
  --manifest ../results/libra/p03/validated-metadata/fir-1-on/run.json \
  --integrity <binding.json> --format benchmark \
  --mode observed_shadow --trigger synthetic_first_miss \
  --selection data --estimator-evidence none \
  --future-window-events 8 --candidate-budget 4 --out <fresh-directory>
```

The binding contains `trace_sha256` and `manifest_sha256`. Legacy P3 manifests
lack a cryptographic trace binding; the runner therefore requires this separate
explicit pair, validates complete counts/protocol with the existing adapter,
then replays with fresh connected state and rechecks hashes. The input pair's
provenance remains the caller's responsibility; hashing does not authenticate an
unknown capture. All experiment pairs are from preserved P3 metadata/hashes.

`--config` accepts strict Config JSON; explicitly supplied flags override config
values. All required selection/trigger/policy modes, bounded records/output,
optional seconds horizon, costs and model/fixture inputs are supported.
Owner/capacity/count/maintenance/outcome inputs share one strictly typed sidecar,
rather than multiple incompatible readers. Derived `components` metadata is
recomputed from actual constructors, not a parameter-tuning interface. Each
successful effective-config JSON includes actual MMP, estimator, pipeline and
PPC parameters, including the derived depth threshold and storage bounds.

Defaults: observed_shadow, data selection, no trigger, no estimator evidence,
unknown costs/owners/capacity, event horizon8, maximum4 candidates,100000 input
records and500000 audit records. Supported finite maxima are1,000,000 each;
input byte limit128MiB, sidecar/config32MiB, original P3 line limit64KiB.
The pilot never approaches huge-GPU or23-benchmark scales.

Outputs: normalized `effective-config.json`, `run.json` with branch/commit/dirty
status and hashes, bounded `audit.jsonl`, `metrics.json` with causal forecasts,
actual handoffs, final authoritative snapshots, per-policy costs and separate
post-hoc episodes. Every audit record carries schema version, mode, evidence
class and actual policy role. Analytical baseline records name their own policy;
the connection policy is always LIBRA even when a reporting policy is selected.
No next-page/stride candidate list is substituted into PPC.

A fresh directory is mandatory. INCOMPLETE is written first; malformed/truncated
P3, wrong hash/count manifest, bad units/provenance, overflow/bounds or cancellation
produces FAIL/nonzero and no successful metrics. Partial audit files remain
explicitly partial. A killed process leaves INCOMPLETE. Full success requires the
final complete run marker; audit file existence alone is insufficient.

## 3. Identity, order and evidence

Page=(PID,VPN); MMAT context=(GPU,CU,PID); demand=(PID,VPN,GPU). GPU0 remains CPU
bookkeeping, never a requesting GPU. The raw P3 record preserves request/root/
related IDs, VA/VPN/page4096, GPU/CU/PID, access kind/path, classification and
simulated seconds. The same EventID joins native ancestry to the narrower P4
Event and PPC request; no unavailable root field is invented inside MMP.

Within a record: raw audit/context check → explicit before-sidecar → native owner
snapshot / optional local-send proxy → actual selected L2 learning → existing
monitor acquisition → explicit after-learning sampling/selection → original MMP
trigger/admission → actual Prediction into PPC → explicitly enabled logical
outcome/resume → after-record sidecar. Related learning/triggering trains once.
Same-event mismatched requests or post-trigger monitor updates remain rejected.
No trace sorting, future pretraining or scheduler changes. Diagnostic process
epochs close baseline-learning/scoring state on process/workload reset; an old
prediction cannot earn a hit from a later reuse of the same PID/VPN. Original
architectural IDs are unchanged. Counterfactual comparisons have one explicit
initial scenario per independent run: resets inside that analytical scenario
fail explicitly and require a fresh run, rather than silently reusing placement,
capacity or remote-counter state. Synthetic connection/scoring resets remain
supported and tested.

Synthetic input is a separate version1 `Fixture`, origin=synthetic_fixture,
ordered operations and optional pre-start checkpoint. Learning, counts, owners,
capacity, trigger, maintenance, reset, outcome and resume have distinct payloads
and causes. Synthetic PIDs/requests are never inserted into authentic P3 JSONL.
Explicit Bind permits a selected existing way's monitoring page to differ from
its last VPN, respecting the validated P5 generation/lifetime contract.

Evidence labels retain `authentic_p3_event`, `tier1_observed_demand_proxy`,
`stock_migration_trigger_proxy`, `synthetic_first_miss`,
`synthetic_counter_threshold`, `synthetic_owner`, `synthetic_capacity`,
`p2r_bounded_serial_fixture` and oracle_future semantics. Authentic far faults
remain unavailable; schema/trigger validation rejects attempts to invent them.

**Strong positive P3 bridge:** actual preserved remote trace, PID14/GPU2/CU0,
L2 request64648, event3 at7.52e-7 seconds, VPN1. Separately labeled synthetic
local monitor VPN101 supplies28; source-GPU1 monitored evidence supplies4.
The exact actual adapter Prediction reaches PPC with estimate28/provenance,
benefit8880ns and a logical1→2 proposal. Only an explicit analytical outcome
changes logical owner. Later authentic P3 mapping still says owner1 in audit;
it is never rewritten as an outcome under the counterfactual policy. Cold
history produces only an initiating entry here; multi-candidate propagation is
independently checked by Figure8, live-count and coordination fixtures.

## 4. Modes and unknowns

| Mode / evidence class | Semantics |
| --- | --- |
| observed_shadow / observed_trace_shadow | Native causal owners only, optional explicitly selected local-send proxy, no automatic outcomes or implicit costs/capacity |
| synthetic_fixture / synthetic_unit | Explicit fixture/checkpoint/threshold/owner/capacity and causal logical outcomes |
| counterfactual / analytical_counterfactual | Fixed exogenous demand stream, separate declared hypothetical ownership/capacity/mapping state and explicit zero-service outcomes |
| oracle_bound / offline_oracle_upper_bound | Future-aware finite-stream simplified cost minimum, computed only after online predictions are fixed |
| original FIR regressions / timed_mgpusim_baseline | Unmodified actual simulator workload and verifier; no LIBRA runtime policy |

Unknown count, owner, cost, capacity or mapping support stays unknown. PPC emits
its precise Defer/Reject reason; a defer never becomes an assumed successful
operation or a zero-cost missing demand. Observed runs have no capacity/cost
fixtures. Synthetic/proxy triggering is explicit and is not a paper far fault.

## 5. All sixteen connection scenarios

Every row passes in five uncached focused runs; all prior source assertions are
preserved. [Full test matrix](../../results/libra/p06/test-matrix.csv) and
[scenario matrix](../../results/libra/p06/connection-matrix.csv).

| Scenario | Exact semantic proof | Result |
| --- | --- | --- |
| C01 | Authentic FIR parser/adapter→MMP→PPC identities/nulls; separate positive actual remote-P3 adapter bridge, live count28 and owner separation | PASS |
| C02 | Actual Figure8 0xa2/[0xa3,0xa4,0xa6], all four estimates28, four actual PPC receipts | PASS |
| C03 | Live28→32 updates; prior prediction immutable; separate real local-send proxy, remote/unknown exclusion | PASS |
| C04 | Missing owner/count/cost/capacity produces exact explicit reason, zero proposals | PASS |
| C05 | GPU1=4/GPU2=28, benefit8880, one pending move; retained waiter across maintenance; success/failure/timeout/cancel and resume | PASS |
| C06 | Unprofitable4vs8 gives PTE-only intention1480ns; owner1/no installed mapping before confirmation | PASS |
| C07 | Exact trigger retry remains suppressed after maintenance and monitor update; no duplicate executable decision | PASS |
| C08 | PID reset/same-VPN new process, increasing token generations, no forecast or owner leakage | PASS |
| C09 | Smaller declared candidate budget, negative strides, genuine instruction selection excludes data | PASS |
| C10 | Future suffix and separately invoked oracle cannot alter prior actual predictions/PPC batches | PASS |
| C11 | Common exact placement/free capacity/cost/reference read-write stream; hand-computed policies and oracle, zero-capacity rejection | PASS |
| C12 | Initiating page excluded, overlapping episode dedup, hit/scored denominator, incomplete tail reported separately | PASS |
| C13 | Hash/manifest/JSONL/unit/interruption rejection, no successful metrics publication | PASS |
| C14 | Five exact same-stream runs, input/output resource limits, deterministic seeds/iteration | PASS |
| C15 | Original P2R/P3, Figure8/idempotency and all ten P5 connections freshly pass; full suites separately recorded | PASS |
| C16 | Disabled connection emits no PPC action or simulator operation; baseline sentinels unchanged, no runtime hook | PASS |

Additional regressions cover strict sidecar duplicate keys, invalid configuration,
empty complete input, optional time horizon, translation mapping reuse/accounting,
publication/reuse, actual CLI overrides and default disabled audit compatibility.

## 6. Scoring protocol and denominators

All three predictors use the same actual selected data L2 stream and MMP-admitted
trigger population. Next-page expands+1; single-stride repeats its last valid
per-CU observed stride; LIBRA is the existing MMAT dynamic-depth algorithm.
Budget4 by default. Smaller budget explicitly sets depth threshold=ceil(100/B),
recorded in full effective parameters; no candidate padding or reconstructed
PPC requests. Initiating pages are never future-candidate successes.

Default horizon: next8 selected L2 observations **with the same GPU/PID**;
originating CU is preserved but another CU on that GPU can use the candidate.
This differs from P4's same-CU instance diagnostic. Optional seconds bound is
explicit. Neither horizon represents all retired memory instructions.

Episode key=(model,PID,GPU,VPN,first issue). Overlapping reissues are repeats until
first use or horizon expiration; a later episode can be independently useful.
Already-seen pages are reported, not excluded, because pages can recur. Incomplete
end windows are censored even if a partial observed use exists; that fact is
retained in the episode. No valid end-event ID exists for an unresolved/time-only
boundary: it is null, with optional deadline seconds, rather than an invented ID.

Conservation: offered=unique episodes+overlapping repeats;
unique=scored+censored; scored=hits+never used. Internal invalid/duplicate MMP
attempts are distinct from emitted valid candidates. Report future_hit_fraction
=hits/scored and Wilson95% descriptive interval. Sparse/correlated episodes are
not independent population evidence; intervals are descriptive, not significance.
All scoring/oracle work occurs after the online outputs are fixed.

## 7. Synthetic results

Eleven fixtures: established eight fixed-seed P4 pattern families, shared-page
ping-pong, a stale-stride adversary and a connected coordination fixture. These
are constructed inputs, not GPU benchmark traces. Raw fixtures, exact operations,
expected assertions and measured output are saved in focused artifacts and CLI
runs. [Synthetic summary](../../results/libra/p06/synthetic-summary.csv),
[prediction denominators](../../results/libra/p06/prediction-summary.csv).

| Pattern | MMP hits / scored episodes | Censored episodes | Future-hit fraction |
| --- | --- | ---: | ---: |
| Sequential |154/154|8|1.0|
| +16 |154/154|8|1.0|
| −4 |42/42|7|1.0|
| Multiple regions |278/558|15|0.498208|
| Alternating1/4/8 |150/406|21|0.369458|
| Fixed-seed irregular |0/491|20|0|
| Two CUs |156/156|8|1.0|
| Two GPUs |148/148|16|1.0|
| Shared-page ping-pong |0/0|0|null; zero stride yields no future candidates|
| Stale +16 checkpoint, then sequential |20/121|24|0.165289; next-page=1.0|
| Coordination |0/0|8|null; cold/short learning windows|

MMP learns suitable strides; it is explicitly worse than next-page in the stale
checkpoint case and has no useful fixed-seed irregular predictions. Candidate
volumes and offered/suppressed trigger populations are reported separately.
No experiment was tuned to81.8% paper accuracy. GPU1-local pattern scenarios
have zero placement cost under every policy; those zeros are not policy gains.
The shared/two-GPU/coordination cases exercise meaningful remote-cost tradeoffs.

Separate matched maximum-budget sensitivity on the exact +16 stream keeps160
trigger admissions. Budget1/2/4 yields159/318/636 MMP offered candidates,
151/152/154 scored unique episodes, all useful;8 censored in each. Next-page
gets0 hits out of152/304/608 scored episodes; single-stride matches MMP here.
The effective depth thresholds100/50/25 are explicitly recorded. No unused
candidate slots are padded. Two final sensitivity runs are recorded in
[supplemental-budget-commands.json](../../results/libra/p06/supplemental-budget-commands.json);
future full-script reproduction includes these directly in commands.json.

## 8. Actual P3 traces and honest sparse-evidence results

All five FIR traces plus Transpose/BFS are unchanged and validated in four modes:
none, stock proxy, explicit synthetic-first-miss, and explicit local-send proxy
with synthetic-first-miss. [Inventory](../../results/libra/p06/validated-authoritative/trace-inventory.json),
[trace summary](../../results/libra/p06/trace-summary.csv).

| Workload | Records | L2 total / data | Native stock triggers | Synthetic requests / future candidates |
| --- | ---: | --- | ---: | --- |
| FIR, each of five |4261|13/11|0|11/21|
| Transpose |5144|54/52|0|52/158|
| BFS |86523|40/29|0|29/57|

None/stock produce zero requests and INSUFFICIENT_TRIGGER_EVIDENCE. Synthetic
sensitivity has null estimates and32/210/86 exact safe deferrals, zero proposals.
Optional proxy admits local monitored units16/8/528, excluding remote632/432/0
and unknown-owner161/512/547. FIR has no later eligible trigger carrying its
learned16; no trigger is fabricated. Transpose has16 actual predictions carrying8;
BFS has7 carrying8/24/48. These real proxy estimates reach PPC, but absent owners
or costs still defer: Transpose reasons148 missing requester estimate,51 unknown
owner,11 unknown cost; BFS66/14/6. All produce zero proposals.

Unique-episode sensitivity scores: FIR0 scored (null fraction); Transpose32/56
(0.571429),19 censored and83 overlapping repeats out of158 offered; BFS18/31
(0.580645),14 censored and12 overlaps out of57. Next-page Transpose40/66 and
BFS21/39; single-stride32/71 and15/32. These are sparse L2-episode diagnostics,
not completed prefetch accuracy/coverage. Cached-translation uses are absent.

Separate actual controlled migration trace has one stock trigger and one cold
initiating request, no future candidates; it remains a stock migration proxy,
never a genuine far fault. Controlled owner-preserving remote trace has zero
stock triggers; the explicitly counterfactual positive bridge uses its unchanged
records plus a separate synthetic sidecar, not natural fault behavior.

## 9. Analytical policies, units and oracle

Common fixed demands, initial placements, free capacity, exclusive read/write
ownership and completion rules are recorded/hash-identical across policies.
Demand is accounted at the current logical owner before a move after that
reference. Zero-service-time outcome is an explicit abstraction. Initial owner
translation is present; a first remote demand creates a reusable **demand** mapping
intention, invalidated by a move. This is distinct from PPC's proactive mapping
proposal; demand/prefetch mapping counters sum to total intentions. Translation
service cost is excluded from the declared remote-plus-migration objective.

No_migrate retains ownership. On_touch moves after an eligible remote reference.
Access_counter uses threshold4 remote references per page/GPU, resetting page
counters on move. LIBRA uses actual MMP/PPC decisions and only Resolve-confirmed
logical outcomes. No policy duplicates pages or models unsynchronized writes.
Destination frames are consumed, source frames retained by default; ideal_reclaim
is separately named and makes no claim about actual frame release.

Cost scenario: p2r_bounded_serial_fixture, remote370ns, migration4648ns,
local0 in this remote-plus-move objective. Equation2 uses **raw370**, not302.
Sum=remote count×370 + hypothetical migrations×4648; exact integer arithmetic.
No kernel time or speedup is derived. Zero proposals still incur modeled remote
cost under their logical placement; Defer is never a hidden free access.

| Connected coordination scenario | Remote demands | Logical moves | Modeled cost ns |
| --- | ---: | ---: | ---: |
| no_migrate |32|0|11840|
| on_touch |1|1|5018|
| access_counter |4|1|6128|
| existing LIBRA MMP/PPC |0|1|4648|
| oracle simplified minimum |0|1|4648|

The actual-P3 counterfactual bridge is deliberately unfavorable: only two fixed
remote references follow a supplied estimate28. LIBRA/on_touch cost5018ns,
no_migrate/access_counter/oracle740ns. Correct coordination does not guarantee
beneficial prediction or paper performance.

Oracle uses future references only post-hoc. Exact finite-stream DP includes
owner/free-frame state for a single page; independent-page decomposition is
accepted only if each GPU's free capacity≥entire reference count, proving no
cross-page coupling. Unsupported coupled capacity and bounded state exhaustion
are explicit errors/unavailable oracle results. It is a minimum of this simplified
cost objective, not an upper bound on complete GPU throughput.
[All policy rows](../../results/libra/p06/policy-summary.csv).

## 10. Repeatability, repairs and regressions

Five uncached focused runs pass every named case. Five independent same-input
CLI repeats have byte-identical metrics, effective config and full audit stream;
request IDs, sources, counts and causal order are not normalized for that check.
Fresh outputs/state are used each time. Test goldens normalize only temporary
input path metadata; raw CLI inputs/hashes retain actual paths and contents.

Across five distinct original FIR recordings, per-CU prediction VPN/candidate
sequences match; global event/time/request-identity hashes differ. The original
workload metadata12524/12535/12559/12524/12559ns remains recorded. No authentic
stream is reordered. Other programs, time-based sampling and cross-CU PPC
interleavings may be sensitive to live engine variance; no universal guarantee.

Repairs found in new replay code preserve failing reproducers:

1. CPU0 synthetic demand admitted: validate requesting GPU/CU/PID/request/VPN/time
   before counting any reference. [Before](../../results/libra/p06/replay-repairs-before-functional.log),
   [after](../../results/libra/p06/replay-repairs-after.log).
2. Time-window overlap ended at last earlier observation: track its actual
   deadline until use/horizon, avoiding duplicate episodes; same before/after logs.
3. Missing reusable remote mapping accounting in analytical baselines: explicit
   demand mapping state, invalidation and separate PPC mapping counters.
   [Before](../../results/libra/p06/mapping-accounting-before.log),
   [after](../../results/libra/p06/mapping-accounting-after.log).
4. New optional wrapper added disabled host learn records: restore the old
   disabled audit behavior while allowing explicit replay callbacks.
   [Before](../../results/libra/p06/disabled-audit-before.log),
   [after](../../results/libra/p06/disabled-audit-after.log).

5. Process/workload reset omitted baseline/scoring lifetime: clear baseline
   strides, tag observations/forecasts/episodes by diagnostic epoch and end old
   windows at reset. This prevents false same-PID reuses and future hits.
   [Before](../../results/libra/p06/reset-lifetime-before.log),
   [after](../../results/libra/p06/reset-lifetime-after.log). Fixed counterfactual
   placement scenarios require an independent fresh run across lifetimes; this
   explicit supported-domain limit is checked before a reset mutates components.

Early build/cwd fixture errors and the coordination fixture's mismatched
same-event trigger were corrected without relaxing the real order guard. The
positive trace fixture now locates actual L2 rather than assuming the second
record is L2. A report selector initially included the controlled one-trigger
trace in the benchmark zero-trigger group; it now distinguishes the populations.
No previous test assertion was edited, skipped or weakened.

Final totals: **66 named tests/subtests ×5**, all16 scenarios PASS;64 command
exits as expected,50 successful CLI runs and two intentional rejection cases.
Race tests pass. Full Akita28 tested packages/21 without tests and MGPUSim30/84
pass. Fresh unmodified FIR workload/verification/final ns: **2 GPUs12532/871/13403;
4 GPUs15462/871/16333**, both correct. The earlier validated-release12521ns value is retained even though
it is slightly below earlier observed minima; exact timing causality remains
unproven and no speedup is inferred.

Reproduce from root with fresh destinations:

```bash
python3 scripts/libra-phase6.py --out results/libra/p06-recheck/validated-authoritative
python3 scripts/libra-phase6-report.py --root results/libra/p06-recheck
```

[Final exact commands](../../results/libra/p06/validated-authoritative/commands.json)
include five focused runs, CLI matrix/repeats/rejections, applicable race tests,
prior MMU/TLB cases, separate full `go test -mod=readonly -count=1 ./...` from
Akita and MGPUSim and original2-/4-GPU FIR. Final counts/timings are in STATUS
and analysis. Coverage is not substituted for protocol/data assertions.

## 11. Readiness and stop

[06-integration-readiness.md](06-integration-readiness.md) documents twelve
obstacles with actual source, why needed, phase gate, smallest proposal,
dependencies and validation: faults, counters, proactive mappings, source-frame
lifetime/pinning/capacity, CPU residency, hierarchy/GMMUs, topology, timing,
comparators, all23 paper workload/dataset gaps, remaining standalone assumptions
and future execution/ack/failure/timeout contracts. These are proposals only.

[Final preservation](../../results/libra/p06/final-validation.json) checks original
source/tests/dependencies/evidence, branch/status/stashes, formatting, links and
scope. Only the two standalone observation-boundary files and STATUS change from
the P6 entry snapshot. **Recommend review of a separately authorized limited
Tier-1 Phase7 shadow task. Full timed active LIBRA requires the intervening
architecture-enablement gate. STOP after Phase6.**
