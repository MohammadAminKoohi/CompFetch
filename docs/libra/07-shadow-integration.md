# Phase 7 — limited Tier-1 live shadow integration

**Gate: P7 TIER1 SHADOW PASS.** Authentic live learning and the existing
MMP → estimator → actual Prediction → PPC connection are validated in the approved
read-only scope. **P3 remains PARTIAL.** There is no genuine paper far fault,
hardware counter interrupt, active prefetch, LIBRA migration execution or paper
performance result. Phase 8 is not started.

Branch `LIBRA`, HEAD/checkpoint **819781cb005fec69cde931134d7c4480c3a25d46**,
parent **a7a0f860456d52b082a8dec9c9cf44015512eb30**. One root owns both modules.
The approved P5/P6 checkpoint committed 66 reviewed source/test/script/doc/small
metadata files after fresh full suites and FIR verifiers; no ZIP, new PDF, large
trace, executable or cache was staged. [Checkpoint](06-checkpoint.md),
[exact commit metadata](../../results/libra/p07/checkpoint/commit.json), and
[staged inventory](../../results/libra/p07/checkpoint/staged-inventory.json).
Phase 7 changes remain **uncommitted** for review. No branch change, GRIT merge,
dependency upgrade, reset or stash. Go1.22.2, MGPUSim v3, local Akita
v3.0.0-alpha.31/`../akita`, 64 CUs/GPU, serial engine, two TLB levels/shared MMU,
4096-byte pages and GPU-resident initialization are preserved.

**Authoritative cohort:** `results/libra/p07/validated-release-authoritative/`.
`development/`, `validated-authoritative/`, `validated-final-authoritative/` and
`validated-roi-authoritative/` retain earlier investigation/revalidation snapshots.
They are historical, not substituted for final source/evidence. Final summaries
are `results/libra/p07/summary-final/`. All prior phase evidence remains intact.

## 1. Actual live connection and state ownership

[07-shadow-contract.md](07-shadow-contract.md) records the pre-code interface
audit and final APIs. Native vector path remains CU → ROB → address translator →
L1V TLB → GPU L2 TLB → shared MMU/page table. Scalar/instruction sharing remains
as documented in P3; local/remote data routes are unchanged. L2 is the actual last
TLB level, not a renamed paper L3.

```mermaid
flowchart LR
  CU[Actual CU port and native translation hooks] --> P3[P3 collector and causal validator]
  P3 --> S[Live synchronous record callback]
  S --> A[Existing traceadapter streaming step]
  A --> M[Existing MMP learning]
  M --> E[Existing estimator and MMAT monitor update]
  E --> P[Actual MMP Prediction]
  P --> C[Existing pipeline Handoff and PPC]
  C --> O[Unexecuted shadow audit]
  S --> F[Exact P3 stream and auxiliary causal frames]
  F --> R[P6 strict capture replay through same connection]
```

`Collector.emit` invokes a default-nil listener on the serial event thread after
successful native publication. The live callback immediately calls
`replay.ShadowSession.Push` via `shadow.Attach`; it never parses a completed file
to impersonate live execution. Tests require every audit write to occur while
the engine is handling an event and timestamps to equal current simulation time.

One actual `mmp.Predictor` and one `pipeline.Connection` own the existing estimator
and PPC. `traceadapter.Stream.Process` is extracted from the original per-record
replay algorithm; `Connection.NewTraceStream` and the old file path share hooks
and Handoff. There is no second predictor/estimator/coordinator algorithm. The
original `mmp.Prediction`, including initiating/candidate roles, counts and monitor
proof, is passed directly into `PPC.SubmitPrediction`.

Authentic GPU/CU/PID, root/request/downstream IDs, path/write/VA/VPN and time come
from P3's existing real CU registry/ancestry. MSHR merges remain their own
observations, with their actual representative downstream request; they do not
create fake learning events. Default selection is vector+scalar **data L2 misses**.
Instruction learning remains explicitly selectable, never silently mixed in.

Order per record: strict causal validation → before evidence → native ownership /
optional owner-known local-send proxy → actual L2 learning → monitor acquisition
→ after-learning evidence → configured trigger → actual Prediction/PPC handoff
→ after operations → causal frame publication. No sort, future read, or predicted
access feeding its own estimate. Equal-time order stays as observed.

## 2. Modes, evidence, unknowns and nonexecution

| Mode/control | Meaning |
| --- | --- |
| OFF, default | No shadow instance/listener/hooks; normal baseline. |
| `-trace` only | Existing P3 collection; no MMP/estimator/PPC callback. |
| `-libra-shadow -shadow-mode native_observed` | Real L2 data learning; actual stock migration-trigger proxy only; count evidence unavailable by default. |
| `-libra-shadow -shadow-mode controlled_diagnostic` | Same real learning plus separately labeled synthetic-first-selected-miss logical calls. No fabricated P3 event or architectural fault. |
| Additional `-shadow-proxy` | Explicit `tier1_observed_demand_proxy`, described as a local demand-send proxy; only causally owner-verified monitored local data sends contribute. |

Native mapping/completion records supply owner snapshots. Pending stock migration
withdraws locality evidence **at trigger admission**, before queued migration send;
the P6 legacy default is unchanged. Controlled serial snapshots use the existing
`Driver.InspectMemory` only on the serial thread, with matching PID/page and no
active migration. No unsafe driver locks, final-table lookahead, allocator changes
or physical capacity guesses. Real workload capacity/mapping support/costs remain
null. Unknown capacity is `Known=false, Value=null`; unknown counts/owners stay null.

Threshold4, first-learned monitoring page and maintenance epochs retain P5's
explicit functional assumptions. The opt-in send proxy is not a completed access,
hardware counter/interrupt or per-lane instruction population. Controlled positive
tests separately label synthetic threshold/capacity/cost evidence. A requester's
local monitor page may differ from the remotely owned prediction page.

PPC may create a **logical** pending reservation/decision. No physical reservation,
mapping, copy or migration API is called. Outcomes cannot be success. Explicit
`shadow_nonexecuted` timeout/cancel/failure and Resume exercise lifecycle only;
otherwise proposals remain truthfully pending. Late tokens cannot change owners.
Resets retire per-PID state and advance captured incarnation numbers; fresh runs
construct fresh components. No automated maintenance interval is claimed as paper
hardware. Bounds/errors/cancellation make output INCOMPLETE and stop observation,
while ordinary GPU memory service continues.

## 3. S01–S20 validation matrix

All rows **PASS for their stated Tier-1 shadow scenario**, not paper-equivalent
capabilities. Tests execute real memory-system requests at actual CU ports;
their controlled admissions/count fixtures are synthetic. Real FIR/MT/BFS execute
the existing ISA kernels and CPU verifiers. Each controlled directory contains
P3 trace, frames, audit, config, state, physical messages/operations and parity.
Physical data asserts independent byte patterns, exactly-once completion, owner,
PA, traffic and driver bookkeeping. No prior assertion is skipped or weakened.

Base command from `mgpusim/`, with local toolchain/cache:

```bash
go test -mod=readonly -count=1 -v -run '^TestP7' ./research/libra ./research/libra/replay
```

| ID | Test/evidence under final cohort | Expected and actual assertions |
| --- | --- | --- |
| S01 | `all-shadow/TestP7S01S17Noninterference_off/` | Zero shadow callbacks, nil instance; valid same page/data/PA/completions. |
| S02 | `TestP7S02S03Classification_{cached,lower_hit,merge}` | One real data L2 learning step; exact GPU1/CU0/PID/VPN/time/root/downstream identity. |
| S03 | Same classification cases | Cached second access is L1 hit; second CU gives L2 hit; simultaneous shared page gives one L2 miss and one merge. Only the miss trains. |
| S04 | `TestP7S04IsolationAndDedup` | Four authentic origins (two CUs × two GPUs); two actual downstream learning contexts; merged/lower-hit CU creates no fake context. Explicit CU1 logical retry is suppressed across CUs. |
| S05 | `TestP7S05LiveStrideGoldens_{1,16,-4}` | Five real virtual-page misses per pattern; actual way/stride/candidates equal original standalone ordered-input goldens. |
| S06 | `TestP7S06StockTrigger` | One real unified on-demand trigger/start/completion; one tagged StockMigration request; clean copy/protocol correct. Never called a genuine far fault. |
| S07 | `TestP7S07S08S15LiveHandoffUnknownParity` | Live selected miss → actual Synthetic Prediction → actual PPC, no synthetic native record or memory action. |
| S08 | Same negative path; replay null-capacity test | Null initiating estimate and precise defer; zero proposals. Unknown capacity has no zero-filled synthetic snapshot. |
| S09 | `TestP7S09LocalProxyGenerations` | Six monitored local sends → sampled4/residual2; remote excluded; ensuing initiating/future entries carry4 and actual proxy token. Clear drops2 residual units, replacement token generation increases, unknown estimate restored. |
| S10 | `TestP7S10SharedPageActualPrediction_{2,4}` | Actual monitor4/source1 and monitor28/requester2; 370×(28−4)=8880ns >4648ns gives logical destination2. Four-GPU 28/28 tie selects2 after explicit nonexecuted cancel. Actual counted future candidate reaches PPC and defers if owner unknown. Physical owner/PA remain1, zero shadow copies. |
| S11 | `TestP7S11PendingMaintenanceRetry` | Original trigger retry suppressed; waiter survives maintenance; timeout and Resume produce a new pending token; late old outcome stale. One pending, one timeout, one resumed, zero confirmations/physical moves. |
| S12 | `TestP7S12ProcessAndWorkloadReset`, `TestP7S12TwoActualFIRKernels` | Same-PID reuse clears owner/count/MMAT/trigger/pending evidence; incarnations1→2→3 in fixture. Two real FIR kernels verify data, process boundary and exact replay. |
| S13 | `TestP7S13DirtyBaselineMigration_{off,native}` | Original baseline 64 dirty lines/flushes, 4096 copy bytes/64 chunks, copy write ACKs before visibility, all bytes correct and one original demand migration; no added shadow move. Timing variance is recorded separately. |
| S14 | `TestP7S14RemoteTwoFourGPUs_*` | Two/four GPU serial remote readers get correct bytes, unchanged owner1/PA0x100001000, identical RDMA demand populations and no migration. |
| S15 | Every successful shadow fixture and benchmark; `replay.TestP7ShadowReplayStrictParity` | Exact same native record+all auxiliary evidence → P6 capture adapter → same connection; final MMAT/owner/capacity/lifecycle state, generations/counts/provenance and full audit bytes/digest match. |
| S16 | `TestP7S16IncompletePreservesSimulation_*`, replay rejection cases, `fir-incomplete` | Record/audit/byte limits, writer/provider failure and cancellation explicitly incomplete; ordinary requests still complete once with correct bytes/owner. Truncated/extra/mismatched/duplicate/malformed/unsafe frames rejected. Intentional CLI exits1 under go run, verifier still passes, INCOMPLETE retained. |
| S17 | S01 control modes; five fixture repeats | OFF vs trace-only vs native vs diagnostic: same2298ns,1716 engine events, page/data/physical counts. Only enabled shadow modes invoke pipeline. |
| S18 | `fir-*`, `transpose-*`, `bfs-*` | Existing small kernels verify, source IDs valid, complete traces and exact replay. Zero native triggers reported as INSUFFICIENT_TRIGGER_EVIDENCE; diagnostics separately labeled. |
| S19 | `fixture-repeat-{1..5}`, `fir-{off,trace,native}-{1..5}`, migration timing probe | Stable fixture trace/frame/audit/physical hashes repeat exactly; all raw FIR and kernel boundaries retained. Variable FIR/migration timing neither hidden nor forced equal. |
| S20 | `akita-all.log`, `mgpusim-all.log`, `repairs.log`, `previous-phases.log`, `focused-race.log`, original FIR logs | Both full modules, original stale translation/rollback/TLB tests, P3, Figure8/maintenance, all ten P5 and all sixteen P6 cases pass. Focused repeats/race pass; original2/4-GPU FIR output correct. |

The final runner has **46 commands, every exit expected**, including one deliberate
incomplete CLI run. **790 named PASS observations** across focused/repeated/prior
phase logs; these are repeated observations, not790 unique tests. Full Akita:
**28 tested packages/21 without tests**. Full MGPUSim: **31/84**. Both complete
`go test -mod=readonly -count=1 ./...` commands run separately, exit0.
[Every command/config/environment/exit](../../results/libra/p07/validated-release-authoritative/commands.json),
[named test matrix](../../results/libra/p07/summary-final/test-matrix.csv).

## 4. Independent counts and exact replay evidence

The report utility asserts **125 independent counter equalities** across25 saved
controlled captures: successful CU sends, RDMA sends, MMU request retrievals,
mapping sends and migration sends versus P3 records. It also asserts every byte
response, completion count, final page flags, zero PPC confirmations and the64
dirty DRAM flush writes/4096-byte payload in S13.
[Reconciliation](../../results/libra/p07/summary-final/counter-reconciliation.csv).

For S10 two GPUs:16 records,3 learned L2 misses,3 actual MMP requests,1 future
candidate; PPC four entries, two local no-ops, one unexecuted migration proposal,
one unknown-owner candidate deferral. Four GPUs:27 records,5 learned misses,
5 requests/1 candidate; two successive logical proposals, one explicitly cancelled,
one still pending; physical owner1 and zero actual migrations. Counts28 come
from a **locally owned GPU2 monitor page**, not falsely credited remote reads.
The audit records the real request/event/root/source and inherited generation.

One exact final live example: PID31/GPU2/CU0, L2 event13 at3.139e−6s,
request1095634, initiating VPN1. Monitor VPN2/generation2 carries count28 from
the separately labeled threshold sample at event8 (2.319e−6s). The unmodified
Prediction includes future VPN0/count28; PPC receives the same event/request,
proposes `ppc-1` for VPN1 (benefit8880ns), and defers VPN0 as unknown_owner.
VPN0 is within configured virtual bounds but has no proven allocated mapping;
it is not treated as resident, migrated or prefetched. The native record retains
its actual root/downstream IDs in trace.jsonl and the matching causal frame.

The saved [parity summary](../../results/libra/p07/summary-final/parity-summary.csv)
contains38 exact matched controlled/benchmark captures. Five fixture repetitions
and connection repetitions additionally assert parity in-process; the two-kernel
FIR case asserts full audit bytes and state independently. Hash equality covers
all monitor acquisitions/samples, trigger suppression, ownership history and
PPC defer reasons, not just final counts. No between-run timestamp normalization.
`capture.json` binds exact native `trace.jsonl` and `frames.jsonl`; strict P3
parsing plus frame validation occurs again on replay. Missing/altered/partial
inputs cannot publish a complete match. The existing Phase6 `Run` remains intact;
`ReplayShadow` is its narrowly added live-evidence adapter sharing original models.

## 5. Real benchmark results and trigger limitation

All pilots use4096-byte pages and retain their original verifiers. FIR length1024
and Transpose width128 use GPUs1/2; BFS uses GPU1 and the saved deterministic
1024-node graph. Raw records are authentic in both native and diagnostic modes.

| Workload | Records / demand CUs / L2-source CUs | L2 total / data learned | Native triggers / requests | Synthetic requests / candidates | Proxy sampled units |
| --- | --- | --- | --- | --- | ---: |
| FIR |4261 /4 /3|13 /11|0 /0|11 /21|16|
| Matrix Transpose |5144 /4 /4|54 /52|0 /0|52 /158|8|
| BFS |86523 /11 /11|40 /29|0 /0|29 /57|528|

Native runs correctly yield **INSUFFICIENT_TRIGGER_EVIDENCE**, not0% accuracy.
Synthetic diagnostics without evidence defer32/210/86 entries; proxy diagnostics
have the same candidate populations and some observed counts, but still zero
proposals with absent owner/count/cost evidence. No genuine fault is fabricated
to make the pilot positive. True far-fault counts are **unavailable**, not measured
zero. No prefetch accuracy, coverage, timeliness, modeled-policy speedup or paper
figure is inferred. [Full workload table](../../results/libra/p07/summary-final/workload-summary.csv).

## 6. Timing, noninterference and host overhead

The stable two-read remote fixture is2298ns/1716 events in all four modes and
all five independent repetitions, with identical data/owner/PA/request/PMC/RDMA
counts. Exact trace, frame and audit hashes match across repeated identical modes.
S14's two/four-GPU OFF/diagnostic controls also retain physical counts and
recorded timings; raw per-case metadata is saved. OFF creates no shadow object.
No observer calls Schedule/Tick/Send or driver/allocator mutation APIs.

FIR remains timing-variable; the final raw workload-end ns arrays are:

| Control | Runs1–5 | Mean / population stddev ns |
| --- | --- | --- |
| OFF |12537,12535,12559,12559,12554|12548.8 /10.6283|
| Trace only |12559,12559,12559,12559,12558|12558.8 /0.4|
| Native shadow |12554,12558,12559,12554,12523|12549.6 /13.4551|

All sim starts are0. Optional `-roi-observe` records each actual Driver launch
send, GPU LaunchKernelRsp send and Driver receipt with original request/GPU/PID.
Final kernel-completion-send maxima for FIR are:

- OFF:12242,12240,12264,12264,12259ns.
- Trace:12264,12264,12264,12264,12263ns.
- Native:12259,12263,12264,12259,12228ns.

Workload end includes setup/driver service; verification copy is separately871–872ns.
MT/BFS perform output copies inside Run, so their kernel completion and workload
end are separately recorded rather than mislabeled. Per-kernel raw boundaries,
first launch, final GPU completion/driver receipt, verification interval, final
and quiescent times are in each run.json and the summary CSV.

The first captured FIR engine-order divergence is at455ns, event1734, PMC versus
L2TLB handler order at the **same timestamp**. Across all ten traced/native FIR
captures, L2 VPN/source order and each CU's data-learning sequence match in this
cohort; timestamps and full engine/demand interleaving still vary. Other workloads,
cross-CU coordination and time-window sampling may be sensitive. Go maps, port
registration, host submission and equal-time heap behavior remain hypotheses,
not an established causal explanation. Five repeats do not prove distribution
equality or statistical significance.

Dirty-migration timing also varies without shadow. Final OFF control latencies:
4622,4618,4620,4618,4620ns; native:4660,4660,4622,4622,4660ns. An independent
earlier OFF/OFF probe reproduced4614 versus4660ns. In one final OFF pair, initial
copy747ns and triggering admission3365ns match, while PMC completion6434/6430ns
and later restart ACKs diverge by4ns. Data/bytes/protocol ordering remain correct.
An early test's unconditional dirty-time equality expectation failed and is
preserved; only after baseline-only variation was demonstrated was that new
expectation separated from exact functional/traffic assertions. Stable-case timing
assertions and every pre-existing test assertion remain intact. No scheduler or
timing parameter was changed to suppress variation.

Host simulation-loop wall times, including identical engine-event observation,
are OFF0.348–0.354s, trace0.384–0.393s, shadow0.421–0.460s in the final FIR cohort.
Full raw values and command wall times are retained. JSONL writing/Go observer
work adds host overhead; none is charged as modeled GPU/CPU service. Offline
verification/replay wall time is outside that loop. No performance benefit or
paper CPU-overhead percentage is claimed.

Original baseline FIR commands, length1024/page-bits12: two GPUs
**12559/872/13431ns**, four GPUs **15459/872/16331ns** workload/verification/final,
both `Passed!`. These are timed baseline correctness regressions only.

## 7. Repairs and investigation evidence within approved scope

| Finding | Correction / scope / raw before evidence |
| --- | --- |
| Pending stock trigger retained earlier owner until send | New shadow-only optional admission invalidation; no physical owner change. Unchanged failing-first `TestP7PendingOwnerUnknownAtTrigger` now passes. `development/pending-owner-before.log`. |
| Unknown capacity serialized a zero-valued snapshot despite Known=false | Optional snapshot pointer is null when unavailable. Failing-first `TestP7UnknownCapacityHasNoFabricatedSnapshot`; `development/unknown-capacity-before.log`. |
| Unrelated owner snapshots / unused maintenance flags accepted in sidecar | Reject wrong current-page snapshot and flags on other operations. Two preserved failing tests now pass; `development/strict-aux-before.log`. |
| Fixture repeatedly refreshed capacity over a pending reservation | PPC correctly rejected it. Corrected provider publishes one labeled initial capacity; no PPC change/guard weakening. `development/capacity-provider-failure.log`. |
| Fixture Resume pointer referred to reused Go1.20 range variable | Copy PageKey before storing pointer; original lifecycle assertions pass. `development/lifecycle-failure.log` and full causal capture retained. |
| Dirty-time equality was not a valid deterministic assumption | Independent OFF/OFF controls establish variation; retain times separately while requiring exact bytes/traffic and safe ordering. `development/initial-live-tests.log`, timing probe and final arrays above. |

Early compilation/syntax and output-path development issues are retained in the
development cohort/tools history; no historical result is overwritten. Relative
test-output files created during development were moved into p07; final runner
always supplies absolute fresh output paths. These corrections do not alter MMAT
learning, estimator arithmetic, PPC decision algorithms or simulator protocols.

## 8. Complete code-change inventory and reproduction

Modified production:

- `mgpusim/research/libra/trace/collector.go`: optional synchronous listener.
- `mgpusim/research/libra/trace/schema.go`: reusable existing causal validator.
- `mgpusim/research/libra/mmp/traceadapter/adapter.go`: common streaming step.
- `mgpusim/research/libra/pipeline/pipeline.go`: shared stream/file hooks and opt-in pending-owner withdrawal.
- `mgpusim/research/libra/replay/config.go`: reusable existing strict JSON decoder helper.
- `mgpusim/samples/libra-trace/main.go`: default-off shadow/ROI controls, capture/completeness/parity publication.

New production: `mgpusim/research/libra/shadow/live.go`,
`mgpusim/research/libra/replay/{shadow.go,shadow_files.go}`,
`mgpusim/samples/libra-trace/roi.go`.

New tests: `mgpusim/research/libra/shadow_test.go`,
`mgpusim/research/libra/replay/shadow_test.go`,
`mgpusim/samples/libra-trace/roi_test.go`.
Existing `memory_test.go` changes only the shared fixture constructor to accept
GPU count; its original two-GPU wrapper and all P2 assertions remain unchanged.

Scripts: `scripts/libra-phase7.py`, `scripts/libra-phase7-report.py`.
Docs: new07-shadow-contract,07-shadow-integration,07-architecture-action-plan;
updated06-checkpoint and STATUS. All raw Phase7 artifacts stay under p07; the exact
file/hash inventory is in its final-validation/artifact-manifest metadata.
There are **no Akita, driver, allocator, CU/cache/TLB/MMU/PMC/RDMA, builder,
network, scheduler, dependency or GRIT production changes** in Phase7. Original
MMP/estimator/PPC algorithm sources are unchanged from the checkpoint.

Reproduce from root with new destinations (the scripts refuse existing cohorts):

```bash
python3 scripts/libra-phase7.py --out results/libra/p07-recheck/validated-release-authoritative
python3 scripts/libra-phase7-report.py --cohort results/libra/p07-recheck/validated-release-authoritative --out results/libra/p07-recheck/summary-final
```

Example from `mgpusim/` (fresh output):

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ./samples/libra-trace -benchmark fir -size 1024 -num-gpus 2 -libra-shadow -shadow-mode native_observed -roi-observe -engine-events -out <new-directory>
```

The runner records every argv/cwd/env/exit and source hash, checks source stability
throughout the cohort, runs focused/race/previous-phase/full suites and FIR checks,
then hashes artifacts. The report utility uses only captured data and asserts
counter/byte/identity/parity/completeness/repeatability relationships; it implements
no predictor, cost estimator or active operation.

## 9. Remaining gates and STOP

Scientific classes: synthetic controlled admissions/threshold evidence; authentic
timed memory/kernel observations with unexecuted shadow decisions; exact offline
capture replay. No completed speculative prefetches or timed LIBRA policy.

Source-frame reclamation/repeated movement remain blocked; permanent pinning
remains. Missing genuine faults, local hardware counters, proactive PTE service,
capacity/failure endpoint, CPU first touch, per-GPU GMMUs/L3, calibrated fabric/
ISA equivalence and matched workloads/timed comparators prevent full reproduction.
Pending shadow proposals do not establish active admission/completion safety.
[07-architecture-action-plan.md](07-architecture-action-plan.md) records each
blocker's affected source, repair contract, dependencies, tests and priority.

**Recommend review, then a separately approved bounded fault/mapping-visibility
design audit with failing-first tests and a shared migration-epoch contract.**
Do not automatically enable Phase8, execute PPC proposals, reclaim frames or
unpin pages. **STOP after Phase7.**
