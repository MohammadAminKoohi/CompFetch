# P8V first active shared-page handoff

The counter and native provenance contract is in
[08V-local-lookup-counter.md](08V-local-lookup-counter.md).
Reviewed U checkpoint: `25bf9dcca65c5d95e37eb49bf4b02378e3cb520b`;
branch `LIBRA`. V changes remain uncommitted. Historical P3, P7C and full
Phase 8 remain PARTIAL. This report is a bounded Tier-1 mechanism experiment,
not paper reproduction or an authentic NVIDIA counter/far-fault evaluation.

## Fixed workload and controls

The original U `samples/libra-performance/shared.go` is unchanged: original
FIR GPU ISA with one nonzero filter tap, 32 shared unified pages, GPU 1 producer
writes, four GPU 2 local-training sweeps, then four GPU 2 consumer sweeps over
the **same logical shared pages**. The negative control adds the original eight
pre-handoff GPU 1 producer sweeps. It is historical owner reuse, not concurrent
or future owner demand. CPU reference checks every produced float; initial
native mappings and final output hashes must match within each workload.

Both GPUs retain 64 CUs, 4 KiB pages, default 4 GiB allocation capacity and
default links. Threshold 4, maintenance 0 and Equation 2 costs 370/4648 ns are
frozen U assumptions. Source frames remain retained and migrated pages pinned.
The predeclared 32 MiB quota and reduced-link profiles are unchanged/available;
their existing tests are rerun, without searching profiles for positive speedup.

Modes: stock OFF and visibility-only, then old hit-only and expanded lookup
versions of shadow, PTE-only, migration-only and combined. Five independent
processes for each of ten variants and two workloads give 100 final runs.
`scripts/libra-phase8v-run.py` records every command/exit, full timing arrays,
one executable SHA, all module Go hashes and equal cold mappings/output hashes.
All Go source is frozen throughout the authoritative `workload-verified/`
cohort. Earlier `workload-final/` is explicitly preliminary: review stopped
admission after discovering the missing new-label pre-issue monitor guard.
It is preserved and excluded from the final performance sample.

Exact cohort command from repository root:

```sh
python3 scripts/libra-phase8v-run.py --out results/libra/p08v/workload-verified
python3 scripts/libra-phase8v-analyze.py --cohort results/libra/p08v/workload-verified --out results/libra/p08v/analysis
```

The actual kernel command (from `mgpusim/`; executable built with
`go build -mod=readonly -o /tmp/libra-p08v-workload-verified ./samples/libra-performance`):

```sh
/tmp/libra-p08v-workload-verified -shared-handoff -length 32768 -unified -epoch-visibility -mode count-combined -counter-lookups=true -capture=true -out ../results/libra/p08v/example
```

Other modes use the original `off`, `visibility`, `count-shadow`, `count-pte`,
`count-migrate` or `count-combined`; `-counter-lookups=false` selects old
evidence. The control adds `-owner-continues`. Exact independent commands and
environments are in the cohort's `commands.json` and `source-freeze.json`.
Only trial 1 saves full trace/request capture; every trial saves original
pipeline/action audit, native history, counters, correctness and timings.

## Original online policy reaches native data movement

The repaired primary shadow stream joins all 2, 048 GPU 1 shared writes, produces
valid owner-way evidence and reaches 35 original PPC migration proposals.
There is no synthetic trigger, seeded counter value, reconstructed Prediction,
future-driven policy or forced migration. A representative actual comparison
is requester 60 versus source 12, giving `370 * (60 - 12) = 17760 ns > 4648 ns`.
These are native-monitored MMAT way estimates, not exact future page counts.

The active primary completes 31 unique one-shot native migrations, each 4, 096 B
in 64 actual 64 B PMC pulls: total 126, 976 B / 1, 984 pulls. Fourteen completed
pages are speculative; the other 17 are initiating demand pages and are
excluded from data-prefetch accuracy. Each native history preserves PID,
allocation birth, mapping version, epoch, original Prediction request, logical
Decision ID and native request ID. Source owner remains authoritative until
commit after drain/invalidation/copy/restart; PPC confirms after the native
complete receipt. Destination data and the complete computation match CPU.

Two original proposals target non-unified seed pages (VPN 14/30); existing native
guards reject them before migration control. Speculative VPN 55 is cancelled
before issue when GPU 1's monitored VPN 39 migrates and its old monitor evidence
is retired. These are reported failures/cancellation, not successful prefetches
or unsupported post-control recovery. Final VPN 55 remains owner 1; the other31
shared pages are owner 2 and pinned. Old source frames remain retained, with
exact allocator-frame conservation. There are no pending operations at finish.
The speculative execution yield is 14 completed /17 speculative migration
proposals, separate from14/14 completed-data accuracy. Overall34 migration
proposals produce33 issued, 31 admitted/completed, 2 native pre-control failures
and 1 cancellation before issue. Nothing is acknowledged as a physical success
merely because the original predictor or coordinator proposed it.

Migration restart causes 1, 088 superseded CU attempts in the primary active
run. Native `Replaces/ReplayedAs` links reconcile them to 96, 768 original logical
roots, completed once, with identical useful data-request signatures to the
visibility control. Attempts do not count as new future accesses or counter
samples across closed/changed bindings. The corresponding active native
closure exclusions remain explicit, rather than retroactively counting remote
or stale lookups as local.

## Metric definitions and representative physical evidence

Following the S/U metric contract, scoring uses complete actual logical demand
roots; a native retry retains the original demand event/time. Predictions at T
use only earlier online evidence. Future-use scoring happens afterward.

| Metric | Numerator / denominator | Representative primary combined result |
| --- | --- | --- |
| Prediction accuracy | Unique candidate PID/VPN/requester/allocation lifetimes with a later real logical data demand / all unique predicted lifetimes, including unused and unsupported | 17/63 = 26.98% |
| Candidate-instance hit fraction | Later-used candidate occurrences / all candidate occurrences | 17/65 = 26.15% |
| Speculative data-prefetch accuracy | Completed speculative migrations later used locally / all completed speculative migrations, including unused | 14/14 = 100% |
| Timely data fraction | Speculative completions before first original demand / all completed speculative migrations | 14/14 = 100% |
| Timely local-data page coverage | Timely speculative local pages / 32 remote-owner page lifetimes in the matched visibility control | 14/32 = 43.75% |
| Timely local-data access coverage | Matched remote-owner data roots covered by those timely pages / all visibility remote-owner data roots | 3584/8192 = 43.75% |
| Primary PTE-prefetch accuracy | Later-used newly proactive PTE services / all newly proactive PTE services | N/A, 0/0; no mapping counted as data |
| Native data traffic | Actual RDMA data requests and PMC payload | RDMA 8192→256, payload524288→16384 B; LIBRA PMC126976 B |

Local use means a completed real GPU 2 data request whose current physical page
owner is GPU 2. Cache hits/merges are not invented DRAM transactions. Every one
of the14 speculative pages has 256 later local data reads. Coverage excludes
reactive/initiating copies even if later accesses benefit. The failed/unissued
proposals are absent from completed-prefetch accuracy but remain in prediction
and action-lifecycle accounting. Accuracy denominators do not discard unused
completed services.

Active data movement changes the later observed stream:18 visibility faults
and 146 vector L2 learning misses, compared with 32 faults/129 learning misses
in stationary shadow. Faults avoided by an earlier operation do not become
synthetic replacement triggers. Prediction accuracy across those modes has
different candidate populations (63 versus 80 unique lifetimes); it is not an
apples-to-apples predictor-accuracy improvement claim.

Stock OFF already demand-migrates all 32 pages (131, 072 B, 2, 048 PMC pulls) and
has zero demand RDMA. Thus the 8, 192→256 reduction is relative to the matched
visibility control, **not** a remote-traffic reduction relative to stock.
Visibility changes demand migration semantics and is a distinct baseline.

The historical owner-reuse control retains owner-dominant estimates and zero
LIBRA migration. Its PTE-only/combined modes use the original mapping path;
source 140 versus requester 60, with 35 actual mapping confirmations:17 demand
joins and 18 new speculative services, 15 used/timely and 3 unused. PTE accuracy
is 15/18 (83.33%); speculative data accuracyN/A and local-data coverage zero.
Mapping accuracy and runtime are reported separately below. In the primary
PTE-only ablation, the original PPC selects migration but physical migration
is disabled; no synthetic fallback mapping is substituted for that decision.
It records50 pre-issue disabled-action failures and no physical issue or pending
operation. Pure shadow retains35 logical pending proposals (15 waiting
requests), which are shadow bookkeeping, not physical actions or completion.

## Timing interpretation

`workload_end_ns` is the cumulative simulated timestamp after initialization,
all original training/producer/consumer launches and their existing D2H reference
copies. The complete initial placement and useful computation are matched;
initialization is not subtracted to hide cost. End-to-end and first-to-last
kernel-span arrays are saved separately. Host tracing/callback execution time
is separate from simulated time. Estimator notifications and CPU PPC processing
remain untimed host callbacks, not measured physical interrupts.

Native migration service occupancy is the sum of serialized admission-to-native
completion intervals. It is not a sum of GPU critical-path savings. The analysis
also reports actual overlap with live kernel intervals and the guaranteed
all-GPU halt subwindow from completed invalidation to completed copy. Only
matched whole-workload timing determines speedup/slowdown. No latency or policy
parameter was tuned to obtain an action or positive result.

## Validation and remaining scope

The final sections below contain all raw repetitions and final test outcomes.
Exact commands/exits are saved under `results/libra/p08v/`. Existing tagged
physical-frame retirement, repeated migration and post-control recovery tests
remain FAIL/BLOCKED. The default full-aperture routing diagnostic also remains
FAIL/BLOCKED: the allocator's initial 4 KiB bias routes the highest default frame
outside its GPU aperture. Pilot/quota frames remain within the verified region.
No source reclaim, unpinning, recovery, new counter subsystem or Phase 9 work is
performed. Genuine paper far faults/counters, per-GPU GMMUs/L3 and paper-matched
network/benchmarks remain absent; historical P3 stays PARTIAL.

## Fresh test results and reproducible commands

Environment: existing Go1.22.2, local Akita v3.0.0-alpha.31 replacement,
read-only dependency resolution and uncached test execution. The workload and
focused new runs use `GOMAXPROCS=2`; regression command manifests record their
own exact environment. Go formatting and diff whitespace are checked without
editing the frozen source.

| Check | Actual outcome / raw evidence under `results/libra/p08v/` |
| --- | --- |
| Independent U gate before editing | Both full suites, focused native/race tests, FIR 2/4, original hashes, binary hash and 42-file identical reanalysis PASS; `checkpoint/` and reviewed checkpoint 25bf9dc. |
| Counter population, duplicate L1/L2/completion, wrong-source waiter, no retroactive bind, lifetime/remote/fault/non-vector exclusions, saturation/generation/bounds/isolation | Eight new pipeline test families PASS; complete pipeline/MMAT/estimator/PPC/replay/parser packages pass five uncached race repetitions in `standalone-full-five.log`. |
| Actual failed read-only write and malformed negative terminals | New actual `AccessFaultRsp` reproducer and strict parser tests PASS; original failures retained in `fault-metadata-before.log` and early parser correction log. Full native active/race suite and focused five repeats pass. |
| Executor pre-issue monitor native lifetime, both labels and both GPUs | All four subcases × five race repetitions PASS, `executor-label-five.log`; exact former failure in `executor-label-reproducer.log`. |
| Actual 2048-root kernel evidence and useful native data prefetch | Two real-kernel tests × five repetitions PASS, `real-kernel-final-five.log`. Each launches real ISA, validates CPU output and original identities/traffic; tests do not inject a trigger, count or Decision. |
| Actual active executable built with `-race` | Complete primary combined kernel PASS with 31 migrations/14 speculative and no race report, `real-kernel-race.log` / `real-kernel-race/run.json`. Child executable itself is race-instrumented; this is not only an outer test-process race check. |
| Original native physical tests | `^TestP8` native suite PASS five times, plus race run; includes old dirty/copy/mapping/epoch/profile/guard/failure diagnostics. `final-regressions/active-repeat-*` / `active-race.log`. |
| MMU/TLB/allocator/driver/buddy/MCCL races | PASS; `final-regressions/{mmu,driver}-race.log`. |
| Complete Akita suite | PASS, 29 test packages; `final-regressions/akita-all.log`. |
| Complete MGPUSim suite | PASS, 34 test packages; `final-regressions/mgpusim-all.log`. Includes all prior P2/2R/B/C repairs, P3 identity/schema, Figure 8, duplicate-trigger maintenance, P5/P6/P7 and native P8 tests. |
| Original FIR2 and FIR4 | CPU verification PASS five trials each. Workload times: GPU 2 `[12534,12559,12559,12559,12559]` ns; GPU 4 `[15460,15461,15460,15459,15458]` ns. Verification-copy and final-time arrays in `fir-times.json`. |
| Original three broader lifecycle capabilities | Each rerun exits1 and stays **FAIL/BLOCKED**, never PASS: frame retirement, repeated migration, post-control recovery. Exact commands and raw logs in `final-regressions/commands.json`. |
| Original default full-aperture routing | Rerun exits1, **FAIL/BLOCKED** unchanged; `default-aperture-capability.log`. |

The final regression wrapper records25 commands:22 successful commands and
the3 preserved blocked capability failures. Focused commands are separately
recorded in `focused-commands.json`; these failures are not reclassified as
passing implementations. No previous assertion or failing capability test was
deleted, skipped, weakened or replaced with a warning.

```sh
# From repository root; individual module argv/cwd/exits are recorded.
python3 scripts/libra-phase8.py --out results/libra/p08v/final-regressions --lifecycle --final

# Separately, from akita/ and then mgpusim/:
go test -mod=readonly -count=1 ./...

# From mgpusim/:
go test -mod=readonly -count=5 -race ./research/libra/pipeline ./research/libra/mmp/... ./research/libra/estimator ./research/libra/ppc ./research/libra/replay ./research/libra/trace
go test -mod=readonly -count=5 -race -v -run '^TestP8VExecutorRechecksBothNativeCounterLabels$' ./research/libra/active
go test -mod=readonly -count=5 -timeout=20m -v -run '^TestP8VRealKernel' ./samples/libra-performance
```

## Exact live/offline equivalence

Six complete authoritative captures pass all seven comparisons: old-hit primary
shadow, expanded primary shadow, primary disabled-migration/PTE ablation,
primary active migration, negative shadow and negative active mapping. The
original complete audit is compared row by row and by SHA, plus counter,
estimator, PPC, stream, full MMAT and full PPC-page state. The active original
audit SHA is `111c208e85ee18e62fceaf0fee29b464dd37d2b3c0936d742ae209e2f224af7a`.
Reports/logs are `replay-final-*/`; the archived U hit-only stream also retains
its original whole-audit parity. Replay issues zero physical operations.

```sh
# From mgpusim/, compile the adapter over the existing parser/pipeline:
go build -mod=readonly -o /tmp/libra-p08v-replay-verified ../results/libra/p08v/replay.go
/tmp/libra-p08v-replay-verified ../results/libra/p08v/workload-verified/handoff-lookup-combined-1 0 ppc ../results/libra/p08v/replay-example
```

Complete primary/negative traces are under the cohort's trial 1 directories;
each has `trace.jsonl.gz`, `requests.jsonl.gz`, `pipeline.jsonl.gz`, native
action audit when enabled, `run.json`, `config.json` and workload metadata.
Large repeated diagnostic JSON is losslessly compressed with original SHA
and path in `lossless-compression.json`; `gzip -dk file.json.gz` restores the
original JSON for a legacy reader. No large ZIP/archive or binary is committed.

## Final measured results (100 verified runs)

**P8V ACTIVE DATA-PREFETCH PASS. Performance: SLOWER.** All 100 runs pass
CPU output, cold placement, native page/frame/capacity and logical-completion
assertions. All 877 module Go files and the executable remain frozen. Binary
SHA: `d87b43e126805b6ab7c1bba45e1bf74eee7b73dd7e1a535c2af76e2c327dfad9`.
The primary has 288 launches/294912 checked floats/96768 logical CU roots; the
control has 544 launches/557056 checked floats/182784 logical CU roots. Every
primary expanded migration-only/combined trial completes 31 migrations, 14 of
them speculative/used/timely. Every historical-control trial has zero LIBRA
migration. Physical histories and sampling conservation are asserted for all 100.

### Primary handoff — every raw workload time

All times ns, in trial order. Median and standard deviation summarize rather
than replace the five raw values. The `hit-`/`lookup-` prefixes label evidence
populations; the remaining name is the original execution mode.

| Variant | Five raw ns | Median ns | Population stddev ns |
| --- | --- | ---: | ---: |
| off | 1914507, 1913115, 1914507, 1914507, 1914507 | 1914507 | 556.80 |
| visibility | 1850293, 1843283, 1843303, 1843355, 1850293 | 1843355 | 3419.24 |
| hit-shadow | 1850293, 1850293, 1843295, 1843295, 1850385 | 1850293 | 3443.49 |
| hit-pte | 1850293, 1850423, 1842253, 1843303, 1850293 | 1850293 | 3717.97 |
| hit-migrate | 1850385, 1850423, 1850293, 1850293, 1850423 | 1850385 | 59.13 |
| hit-combined | 1843355, 1850423, 1850293, 1850293, 1850293 | 1850293 | 2788.65 |
| lookup-shadow | 1850293, 1842303, 1842303, 1850293, 1850289 | 1850289 | 3913.63 |
| lookup-pte | 1842303, 1850293, 1850295, 1850293, 1850293 | 1850293 | 3196.20 |
| lookup-migrate | 1931161, 1931117, 1930765, 1931031, 1932485 | 1931117 | 602.48 |
| lookup-combined | 1932485, 1932487, 1932485, 1932529, 1931059 | 1932485 | 575.25 |

| Counter/mode | Genuine triggers / known predictions | Unique candidate accuracy | PPC mapping / migration proposals | Physical maps / migrations | RDMA requests |
| --- | ---: | ---: | ---: | ---: | ---: |
| hit-shadow | 32 / 32 | 17/80 | 0 / 0 | 0 / 0 | 8192 |
| hit-pte | 32 / 32 | 17/80 | 0 / 0 | 0 / 0 | 8192 |
| hit-migrate | 32 / 32 | 17/80 | 0 / 0 | 0 / 0 | 8192 |
| hit-combined | 32 / 32 | 17/80 | 0 / 0 | 0 / 0 | 8192 |
| lookup-shadow | 32 / 32 | 17/80 | 0 / 35 | 0 / 0 | 8192 |
| lookup-pte | 32 / 32 | 17/80 | 0 / 50 | 0 / 0 | 8192 |
| lookup-migrate | 18 / 18 | 17/63 | 0 / 34 | 0 / 31 | 256 |
| lookup-combined | 18 / 18 | 17/63 | 0 / 34 | 0 / 31 | 256 |

The corresponding full per-mode metrics retain deferrals, pending/waiting,
failures, cancellations, PMC/RDMA padded-wire bytes, estimator units and
provenance. `analysis/timings.json` also preserves end-to-end and kernel-span
arrays, ranges, standard deviations and both baseline ratios.

### Historical owner-reuse control — every raw workload time

All times ns, in trial order. Median and standard deviation summarize rather
than replace the five raw values. The `hit-`/`lookup-` prefixes label evidence
populations; the remaining name is the original execution mode.

| Variant | Five raw ns | Median ns | Population stddev ns |
| --- | --- | ---: | ---: |
| off | 3409611, 3409611, 3409221, 3411083, 3411147 | 3409611 | 813.31 |
| visibility | 3346855, 3346855, 3346855, 3338803, 3346873 | 3346855 | 3222.61 |
| hit-shadow | 3338861, 3346877, 3346877, 3338959, 3339891 | 3339891 | 3760.05 |
| hit-pte | 3339411, 3346515, 3346515, 3346375, 3346397 | 3346397 | 2816.40 |
| hit-migrate | 3346957, 3346877, 3346855, 3346877, 3346995 | 3346877 | 54.06 |
| hit-combined | 3346495, 3338381, 3338381, 3346397, 3346397 | 3346397 | 3943.19 |
| lookup-shadow | 3346877, 3346877, 3346855, 3346855, 3346855 | 3346855 | 10.78 |
| lookup-pte | 3346397, 3346515, 3346375, 3339457, 3346397 | 3346397 | 2786.03 |
| lookup-migrate | 3346965, 3346877, 3346877, 3346877, 3339937 | 3346877 | 2785.01 |
| lookup-combined | 3346375, 3346399, 3346397, 3339411, 3346393 | 3346393 | 2792.01 |

| Counter/mode | Genuine triggers / known predictions | Unique candidate accuracy | PPC mapping / migration proposals | Physical maps / migrations | RDMA requests |
| --- | ---: | ---: | ---: | ---: | ---: |
| hit-shadow | 32 / 32 | 17/80 | 35 / 0 | 0 / 0 | 8192 |
| hit-pte | 17 / 17 | 17/65 | 35 / 0 | 35 / 0 | 8192 |
| hit-migrate | 32 / 32 | 17/80 | 35 / 0 | 0 / 0 | 8192 |
| hit-combined | 17 / 17 | 17/65 | 35 / 0 | 35 / 0 | 8192 |
| lookup-shadow | 32 / 32 | 17/80 | 35 / 0 | 0 / 0 | 8192 |
| lookup-pte | 17 / 17 | 17/65 | 35 / 0 | 35 / 0 | 8192 |
| lookup-migrate | 32 / 32 | 17/80 | 35 / 0 | 0 / 0 | 8192 |
| lookup-combined | 17 / 17 | 17/65 | 35 / 0 | 35 / 0 | 8192 |

The corresponding full per-mode metrics retain deferrals, pending/waiting,
failures, cancellations, PMC/RDMA padded-wire bytes, estimator units and
provenance. `analysis/timings.json` also preserves end-to-end and kernel-span
arrays, ranges, standard deviations and both baseline ratios.

### Performance conclusion and native timing

Combined median **1932485 ns** is **17978 ns
(0.939%) slower than stock OFF** and
**89130 ns (4.835%) slower than
visibility-only**. Migration-only median 1931117 ns also loses to both
baselines. Neither mode demonstrates a LIBRA workload speedup. The active
ranges do not overlap either baseline's range in this five-run primary cohort.
This is an observed Tier-1 slowdown, not a large-sample population inference.

In the historical control, lookup combined median 3346393 ns
is 462 ns lower than visibility median 3346855 ns; PTE-only is 458 ns lower.
Their raw ranges overlap and variation is several microseconds. These small
mapping differences are **inconclusive**, and visibility's much larger savings
over stock use different demand-migration semantics. They are not evidence of
a LIBRA data-prefetch speedup. Withheld mapping/migration action masks may
leave logical proposals pending (shadow/migration-only negative control) or
produce explicit disabled-action preflight failures (primary PTE-only). They
are not successful operations or arbitrary replacement policies.

Representative actual migration admission-to-native completion is 4802–4815 ns;
issue-to-native completion4803–4816 ns. Per-operation queue wait, admission,
reservation, drain, invalidation, copy-start/copy-complete, GPU/RDMA restart,
commit, native-complete, PPC-confirmation and first original demand times are
in `analysis/handoff-lookup-combined-1-metrics.json`. Source owner stays1 before
commit and becomes2 only at the validated barrier.

The31 serialized operations occupy149044ns; 95088 ns overlaps live kernel
intervals. The guaranteed invalidated-to-copy-complete all-GPU halt subwindows
sum 36659 ns, only part of total synchronization overhead. Fourteen speculative
completions lead first logical demand by108782–226770 ns; none is late.
For VPN 50, queue1038770, issue1043577, admission1043578, drain1044324,
invalidation1045402, copy1045403–1046584, GPU restart1047648, RDMA restart/
commit1048242, native completion1048393 and PPC confirmation1048395ns. First
real logical demand is 1275163 ns (226770 ns lead), followed by 256 completed
local data reads. This is real data placement, not a remote PTE grant.

Trial1's matched initialization, producer and training timings are identical.
Its consumer span increases82192ns; summed kernel service increases28388ns
and the remaining inter-kernel gaps increase53804ns. These observations and
the native barrier intervals identify a concrete critical-path cost to examine.
They do not prove every barrier nanosecond is additive. A370ns single-access
diagnostic multiplied by representative MMAT counts is not a guaranteed GPU
critical-path saving: caches, merges, parallel accesses and global synchronization
matter. No equation, cost constant, counter threshold or placement was changed
to conceal this negative result. Untimed notifications/PPC bookkeeping remain
an additional performance-fidelity uncertainty.

## Final gate and next task

**P8V ACTIVE DATA-PREFETCH PASS** establishes complete classification of the
supported native-local lookup population, causal original-owner evidence,
original online policy-selected speculative physical migration, true commit,
PPC completion and subsequent timely local use. It does not mean every CU has
a learned monitor, estimates equal exact future page counts, all proposals are
executable, complete Phase 8 is ready, or a speedup/paper reproduction exists.

The single next task is to profile/calibrate **migration's real consumer
critical path and actual marginal remote-demand savings** on this unchanged
workload, including the existing global drain/flush/restart barriers, before
proposing a policy-cost or protocol change. Keep Equation 2 and the known
lifetime restrictions intact during that diagnostic. General retirement,
repeated migration and recovery require separate architectural authorization;
Phase 9 is not justified by the current result and is not started. STOP after V.
