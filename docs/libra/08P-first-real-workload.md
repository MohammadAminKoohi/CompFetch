# P8P — first real-kernel feasibility and matched timing

**Gate: P8P BLOCKED.** Real kernels, native Tier-1 triggers and the original
connected policy execute correctly. All native PPC actions defer for unknown
access counts. There is no real-workload LIBRA physical completion population
from which to measure active speedup, prefetch accuracy or timely coverage.

## Independent P8 review/checkpoint

Branch `LIBRA`. Entry HEAD `233983aae27f1fa17dfdf626b97e855f7311edbb`.
Reviewed P8 A–E checkpoint `639aa2fc4ed8243e29c97bb37f0b64b87bd285e7`.
The checkpoint contains64 reviewed intended files and compact evidence; no
ZIP/binary/dependency download/unrelated result deletion. All uncommitted
historical artifacts were preserved, including the pre-existing deletion of
`results/libra/RAW_EVIDENCE.md` (excluded from checkpoint).

The required first recheck found a **new P8 test** quiescence assumption:
`TestP8AConcurrentRealCopiesAndDisjointFree` attempted final freeing after queue
drain but before the asynchronous engine released `engineMutex`. The supported
API correctly returned `cannot free while engine is active`. Reviewed
`driver/buffer_integration_test.go` now waits for actual host quiescence with a
finite deadline, retrying only this explicit busy refusal. No simulated delay,
production change, skip or weakened successful-free assertion was added.
The failing log and before-test source are preserved. Ten race repetitions of
the corrected test pass. Then the complete25-group checkpoint recheck passes
its22 success expectations and retains the3 deliberately failing capabilities.
Reviewed compact evidence is in `results/libra/p08/checkpoint-reviewed/`.

## Workload and initial state

New `mgpusim/samples/libra-performance/main.go` uses the existing compiled
`benchmarks/heteromark/fir/kernels.hsaco:FIR` and original `fir.KernelArgs`.
Two actual sequential kernel invocations run, one on GPU1 then one on GPU2.
Each computes all4096 float outputs from the **same GPU1-resident input**,
16 deterministic taps and zero-initialized history. Output buffers/filter/code/
arguments are initially on their respective GPU. CPU reference checks every
value independently; two output SHA256s match. This deliberately shared-input
FIR experiment is not the original sample's partitioned FIR or a paper workload.

Input is `float32(i%127-63)`, coefficients `float32(tap%5-2)`. No random input,
zero-data verification shortcut, future count or decision seeding. No warmup.
Every independent process starts cold. All hidden driver launch allocations are
prepared before the first CU event; queue commands are admitted sequentially
through existing driver APIs. Stationary registrations therefore cover the
complete cold launch working set before visibility seals. `Context.ProcessID`
is a read-only native-PID getter, checked against real kernel/CU messages.

Fixed machine: stock v3/local Akita alpha31, serial,2 GPUs IDs1/2,64 CUs/GPU,
4096-byte pages, shared MMU, L1/L2 TLBs, stock PCIe3×16/140-cycle switches,
ordinary timed H2D/D2H copies, no magic memory. `Platform.RunChecked`, real
LaunchKernelRsp correlation, empty queues, executor terminal checks and complete
P3 parsing are required. Each stationary trial asserts19968 CU completions,
272 RDMA demand transactions/17408 payload bytes, unchanged owner1/input
physical mappings and0 PMC pulls/bytes. The observed RDMA `ToOutside` network
port emits544 packets /21760 `MsgMeta.TrafficBytes`; this excludes DMA/launch
control traffic and counts modeled message bytes, not an inferred complete
wire encoding. Their timing still belongs to the measured workload. All initial mapping identities/generations
and verified outputs are checked equal across modes.

## Commands and modes

From repository root, fresh result directories:

```bash
python3 scripts/libra-phase8p.py --out results/libra/p08p/paired
python3 scripts/libra-phase8p-analyze.py results/libra/p08p/paired
python3 scripts/libra-phase8.py --out results/libra/p08p/regressions --final --lifecycle
python3 scripts/libra-phase8-analyze.py results/libra/p08p/regressions
```

Those existing destinations contain the actual completed evidence and must not
be overwritten; choose new paths when reproducing. The runner builds once with
`go build -mod=readonly`, captures executable `-help`, and launches ten fresh
processes per mode in rotating fixed order. Exact binary argv, cwd, environment,
exit and wall time are recorded in `paired/commands.json`. The sample accepts
only its documented experiment flags and always executes timed/verified serial
simulation. Imported unrelated runner flags are explicitly rejected.

| Mode | Actual enabled behavior | Functional result / activation |
|---|---|---|
| OFF | No P3/policy/visibility/epochs/actions; independent passive counters in every mode |10/10 PASS |
| TRACE | P3 only |10/10 PASS; no actions |
| SHADOW | Original MMP/estimator/PPC trace consumer, no physical sink; stock baseline lacks visibility faults |10/10 PASS;0 triggers |
| VISIBILITY control | Demand visibility+epochs, no P3/policy/actions |10/10 PASS;5 demand services |
| NATIVE requested PTE | Visibility+P3→existing MMP/estimator/PPC→P8 executor, no synthetic triggers or count proxies |10/10 correct; activation BLOCKED,9 count-unknown defers each |
| PROXY SHADOW | Same features, explicitly labeled local-demand-send proxies plus synthetic cached-local-hit triggers, no physical sink |10/10 PASS;6 synthetic triggers; no proposals |
| PROXY requested PTE | Same proxy evidence, original physical sink enabled |10/10 correct; activation BLOCKED,0 issued/completed |
| Bounded PPC MIGRATE | Stationary input cannot migrate; unified stock demand has unknown PPC counts |BLOCKED; no qualifying active performance trial |
| Bounded combined LIBRA | Requires both actual policy actions under compatible page lifetimes |BLOCKED; no qualifying active performance trial |

The PTE rows are **requested configurations, not successful active PTE-only
experiments**. Neither a demand grant nor an ordinary TLB fill is counted as a
prefetch. No analytical GRIT/Forest comparator is presented as timed.

## Causal pipeline and physical evidence

All native runs:33622 complete P3 records;130 total TLB misses, of which26
are L2 (2 instruction,6 scalar,18 vector). Only18 vector misses train MMP.
32 authentic GPU/CU pairs participate. Five independent visibility faults reach
five original Predictions. First four (input VPN1–4, GPU2 CU0/4/8/12) contain no
future candidate; the history VPN5 fault produces9/13/17/21. There are9 PPC page
evaluations including the five initiating pages, all
`insufficient_requester_estimate`. Native estimator observations/samples0,
PPC proposals0, executor offered9/deferred9, issued/admitted/completed0,
PPC pending0. No original prediction is reconstructed from VPN lists.

`scripts/libra-phase8p-analyze.py` checks strict observed event/time/VPN/source
validity, trace/counter reconciliation, once-only completion, native
fault→Prediction GPU/CU/PID/request/event identity, equality of the whole live
handoff in run/pipeline/action streams and each original decision at the sink.
It passes all79 experiment/sensitivity runs. Raw `trace.jsonl.gz`,
`pipeline.jsonl.gz`, `actions.jsonl.gz` and `requests.jsonl.gz` preserve exact
order/IDs; diagnostic request ledgers alone are sorted for serialization.

Proxy trials keep native faults separate from6 synthetic triggers. They
generate11 batches/27 evaluations:9 already-local NoOps,9 unknown-owner and9
insufficient-requester-estimate defers. Native fault candidates still carry
null estimates. Counts obtained for GPU1's local monitor do not populate
GPU2's remote first monitor. See [specific blocker and next task](08P-reproduction-gap.md).

## Complete timing population

Primary interval: simulator time0 through second kernel completion/quiescence,
**including** ordinary initialization, hidden launch transfers, kernels and
on-path control/synchronization; excludes the identical later verification
copy interval. Shared-input/history initialization ends1835ns in every trial;
per-GPU filter/output/code/argument copies remain on the measured path before
their kernel launch. Secondary boundaries
are first real LaunchKernelReq to last correlated LaunchKernelRsp, and total
simulation through both output verification copies. The kernel span includes
the intervening GPU2 preparation, not just the sum of two kernel bodies.
Every boundary is saved.

All primary times below are ns, trial order1–10. No outlier is removed.

| Mode | All raw workload end times | Median | Range | Population SD |
|---|---|---:|---|---:|
| OFF |26346,26346,26346,26346,26345,26346,26297,26348,26349,26346|26346|26297–26349|14.87|
| TRACE |26346,26347,26285,26346,26348,26297,26347,26285,26346,26345|26346|26285–26348|26.51|
| SHADOW |26346,26346,26346,26346,26297,26346,26346,26291,26345,26346|26346|26291–26346|20.80|
| VISIBILITY |26292,26290,26284,26292,26296,26292,26293,26293,26296,26293|26292.5|26284–26296|3.21|
| NATIVE requested PTE |26284,26271,26287,26293,26293,26293,26296,26284,26292,26293|26292.5|26271–26296|7.06|
| PROXY SHADOW |26287,26293,26292,26292,26287,26292,26292,26287,26292,26271|26292|26271–26293|6.28|
| PROXY requested PTE |26296,26271,26271,26293,26293,26284,26292,26287,26292,26287|26289.5|26271–26296|8.50|

OFF/TRACE/SHADOW kernel-span medians20720ns and total end-to-end medians28953ns.
VISIBILITY/NATIVE kernel-span medians20666.5ns and total medians28899ns.
Host wall medians are approximately1.31s OFF,3.29s TRACE,3.34s SHADOW,
1.35s VISIBILITY,3.69s NATIVE,3.98s PROXY SHADOW and4.00s PROXY requested PTE.
Host gzip/audit cost is not simulated GPU time.

The approximately54ns median reduction with visibility enabled is **not LIBRA
prefetch benefit**: the visibility-only control has the same median, and no
LIBRA action exists. These are different feature paths and variable event
orders, not a valid active speedup comparison. All paired OFF/mode ratios,
including negative TRACE/SHADOW ratios, remain in `timing-summary.json` and
`all-trials.csv`, explicitly labeled control ratios, not active speedup.

Event counts stay fixed within each mode, but global observed orders vary.
Native and both proxy modes retain identical per-CU vector L2 VPN sequences in
these ten runs. TRACE trials3/8 attribute the actual first downstream miss for
GPU2 VPN16 to CU5 instead of CU4; no attribution is invented or reordered.
This real MSHR winner difference can matter to future per-CU learning. Neither
Go-map nor heap/scheduler hypotheses have been proven as the sole cause.
No scheduler/port sorting/timing parameter was changed. CPU outputs, demand
traffic and once-only completions agree despite timing variation.

## Costs, overhead and timeliness

Fresh separate calibration from `mgpusim/`:

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local LIBRA_P2_OUT=/absolute/path/results/libra/p08p/calibration go test -mod=readonly -count=1 -v -run '^TestP2(A|B|C)$' ./research/libra
```

`calibration.log` and per-test JSON preserve all assertions/events. These are
controlled64-byte CU-port operations, not kernel runtime measurements:

- Local first access761ns, steady uncached-line service68ns.
- Remote first1065ns, steady370ns. Incremental steady remote-minus-local302ns;
  first-access difference304ns includes translation/warmup effects.
- Stock full migration control4648ns; PMC timer590ns; triggering demand3906ns.
  These boundaries differ; the PMC timer is not the full cost.
- Fresh original-PPC/P7C dirty-migration physical fixtures have native full
  admitted→complete times4811,4765,4811,4811,4769ns; proposal→confirmation
 4815,4769,4815,4815,4773ns. Maps remain32ns native/36ns proposal→confirmation.
  These fixtures are labeled controlled evidence, not real benchmark gains.

The illustrative ratio4648/302=15.3907 uses **stock full control** divided by
incremental steady service on this Tier-1 fabric/page size. It is not paper
calibration, a validated active prediction threshold or an execution-time
speedup. Using the P7C active fixture numerator4765–4811 changes it to
15.78–15.93; queueing, cache hits, overlap and candidate utility still matter.

Predeclared cost sensitivity remote185/370/740ns × migration2324/4648/9296ns
changes no architectural timings. All9 fresh native trials remain9 count-unknown
defers,0 proposals/actions. Unknown evidence cannot be rescued by tuning costs.

Workload LIBRA mapping/migration overhead: **0 issued operations,0 copy bytes**.
The standalone predictor/coordinator execute host callbacks without a modeled
hardware policy-evaluation latency; this experiment does not calibrate that cost.
Five **demand** mapping services each take32ns; some overlap, so their160ns sum
is not additive exposed stall or prefetch overhead. Kernel-observed CU service
latencies include hits/queueing: vector remote median74ns, maximum1616ns OFF
and1606ns in native trial1, despite272 actual RDMA transactions. Owning a
remote page does not mean every cached CU request becomes RDMA. Histograms are
in `causal-analysis.json`; there is no fabricated critical-path attribution.

Completed proactive maps/migrations, timely prefetches and useful completed
prefetches are all0. Completed-prefetch accuracy and timely coverage are **N/A**
(no completion denominator), not a candidate-hit fraction. No prefetch precedes
a demand. The four initial input visibility faults occur within5ns with no
future predictions;32ns mapping service cannot retrospectively hide them.

## Unified kernel diagnostic and observation correction

A separate native `-unified -length 256` run uses the same real FIR kernel:
`unified-kernel-replay-accounted/`. It produces correct CPU-verified output,
one **stock on-touch** GPU1→GPU2 migration (64 pulls/4096 bytes), committed
owner2/pinned/source-retained, and0 PPC actions. This is a capability diagnostic,
not a matched performance comparator to the4096 stationary population.

The first sample observer incorrectly required every physical send attempt ID
to receive a response. It failed on16 old vector IDs. The raw failed logs and
`unified-kernel-diagnostic/INCOMPLETE` remain. Inspection of
`timing/cu/computeunit.go:sendVectorShadowBufferAccesses` shows the existing CU
reissues the **same request object** with a fresh ID after migration flush.
The new passive ledger records both attempts, their native object link and
unchanged logical GPU/VA/length/path. Every superseded attempt must have0
responses and one linked replacement, every terminal logical access exactly1,
no duplicates and no missing terminal.1264 sends=16 superseded+1248 completed
logical accesses; all data checks pass. No simulator semantics were changed to
make the diagnostic pass. General recovery remains unproven.

## Regressions and preservation

Final `regressions/commands.json`:25 command groups,22 successful commands and3
intentional failing capability tests. Both full suites run separately with
`go test -mod=readonly -count=1 ./...` in `akita/` and `mgpusim/`, PASS.
Full suites retain all MMU/TLB/allocator/rollback/buddy/PID/visibility/epoch,
P3 parser/CU, Figure8/maintenance, estimator/PPC, P6 replay and P7 shadow tests.
P8 physical tests repeat five times and run under race detection; MMU/VM,
driver/allocator and original MCCL race groups pass. Exact regex/argv/log paths
are in the command manifest, not inferred from package PASS alone.

Three unchanged tagged tests exit1 and remain **BLOCKED**:
`TestP8FRequireRetiredPhysicalReferences`, `TestP8FRequireRepeatedMigration`,
`TestP8FRequirePostControlRecovery`. Their source-frame reachability, pinning
and incomplete-copy4032-byte diagnostics are preserved, not skipped or labeled
successful lifecycle implementations.

Original1024-element FIR verification passes five independent times each:
GPU2 workload ns12520,12559,12559,12535,12559;
GPU4 ns15460,15461,15463,15461,15459.
Raw verification/total times also remain in `regressions/analysis.json`.

P8P changes only the new sample, two focused experiment scripts, read-only
Context PID getter and required reports/status/gate. Dependencies, architecture,
shared timing, migration semantics, frame retention and pinning remain unchanged.
Ordinary samples default to no tracing/visibility/action executor. No P8P commit
was created automatically. See final source/evidence manifest under `p08p/`.

## Conclusion and next gate

The actual workload can causally trigger the existing policy with authentic
Tier-1 visibility faults; it cannot currently provide the native requester
count evidence needed for a physical LIBRA action. Correct output and real
stock migration do not establish active LIBRA performance. Both native and
controlled-only positive-action acceptance conditions remain unsatisfied.

Recommend the single count-acquisition/remote-first-monitor task specified in
[reproduction gap](08P-reproduction-gap.md), then repeat this same measured
experiment with actual proposal→physical completion→later demand evidence.
Do not authorize a paper evaluation or unrestricted migration from these results.
