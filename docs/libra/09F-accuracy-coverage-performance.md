# P9F — four-GPU accuracy, coverage and performance

**PASS — Four-GPU Active LIBRA within the bounded two-independent-pair profile.**
This is functional integration, not full Phase 8/paper reproduction or a reliable
stock-relative speedup. Larger PTE-only is explicitly BLOCKED at the existing
256-action bound; all six primary modes and five supported larger modes have
five independent complete repetitions. No guard or policy was changed to finish
the blocked mode.

## Fixed useful work and measurement

Entry/HEAD is `540034b2435601ba7bec444746f1a7bad35f4681` on LIBRA. P9E was already
checkpointed. P9F source/tests/reports remain uncommitted for review. The fixed
plan preceded implementation. GPU1 produces data consumed by GPU2; GPU3 produces
separate data consumed by GPU4. These are real original one-tap FIR ISA kernels
with native unified shared pages and CPU-verified outputs, not four-way sharing
of a single page or a paper benchmark dataset. Each pair retains the original
producer→four local-training passes→four consumer passes. Host RunChecked and
output copies remain in the original serial dependency sequence.

The full simulated measurement starts at engine time zero and ends after every
kernel, required physical operation and final verified D2H copy. Initialization,
launch gaps, synchronization and verification are included. Kernel-span and
initialization times are supplementary; they never replace the complete boundary.
All modes retain identical inputs, initial Page/MappingIdentity lists and verified
output hashes. Hardware stays 64CUs/GPU, 4GiB/GPU, 4KiB pages and the original
network. PPC costs370/4648ns, threshold4, maintenance0 and algorithms are fixed.
The count source remains the explicitly modeled Tier-1 successful local lookup
counter; no NVIDIA interrupt or paper-equivalent far fault is claimed.

| Useful work | Base:32 shared pages/pair | Larger:64 shared pages/pair |
|---|---:|---:|
| Shared allocation per pair | 131072 B | 262144 B |
| Total actual kernel launches | 576 | 1152 |
| CPU-verified output values | 589824 | 1179648 |
| Exactly-once logical CU completions | 193536 | 387072 |
| GPU1 and GPU3, each: kernels / verified values | 32 / 32768 | 64 / 65536 |
| GPU2 and GPU4, each: kernels / verified values | 256 / 262144 | 512 / 524288 |

Actual complete CU requests by GPU are `{'1': 10752, '2': 86016, '3': 10752, '4': 86016}`
(base) and `{'1': 21504, '2': 172032, '3': 21504, '4': 172032}` (larger). Actual completed CU
data requests (scalar+vector, excluding instruction) are
`{'1': 6656, '2': 53248, '3': 6656, '4': 53248}` and `{'1': 13312, '2': 106496, '3': 13312, '4': 106496}`.
These are observations, not counts inferred from configured GPUs.

Real data request signatures match visibility controls; replay attempts during
migration are linked to their original logical requests and are not duplicate
completions. Pair VA/PA sets are disjoint and allocation births remain stable.

## Every accepted raw runtime

All values are simulated ns. Trial labels pair independent processes descriptively;
they do not imply identical event ordering. The runner rotates mode order and
never searches hardware or policy parameters.

### Base

| Mode | All raw complete-workload ns, trial order | Minimum | Median | Maximum |
|---|---|---:|---:|---:|
| Stock OFF | 3810381, 3810873, 3811091, 3810851, 3812307 | 3810381 | 3810873 | 3812307 |
| Visibility-only | 3683819, 3683559, 3683689, 3676551, 3676569 | 3676551 | 3683559 | 3683819 |
| Shadow | 3675565, 3668559, 3683559, 3676661, 3683559 | 3668559 | 3676661 | 3683559 |
| PTE-only | 3683559, 3683651, 3683559, 3683559, 3675569 | 3675569 | 3683559 | 3683651 |
| Migration-only | 3810147, 3811553, 3810147, 3808295, 3811575 | 3808295 | 3810147 | 3811575 |
| Combined | 3811553, 3811617, 3811575, 3810039, 3809723 | 3809723 | 3811553 | 3811617 |

### One predeclared larger input

| Mode | All raw complete-workload ns, trial order | Minimum | Median | Maximum |
|---|---|---:|---:|---:|
| Stock OFF | 7615495, 7611361, 7614561, 7615851, 7612167 | 7611361 | 7614561 | 7615851 |
| Visibility-only | 7360895, 7361213, 7360959, 7346855, 7360947 | 7346855 | 7360947 | 7361213 |
| Shadow | 7360947, 7346907, 7347131, 7360879, 7361199 | 7346907 | 7360879 | 7361199 |
| PTE-only | BLOCKED: 256-action ledger exhausted; failed raw run retained | — | — | — |
| Migration-only | 7627619, 7633765, 7633765, 7633699, 7630105 | 7627619 | 7633699 | 7633765 |
| Combined | 7633765, 7628035, 7633699, 7630105, 7630695 | 7628035 | 7630695 | 7633765 |

Base combined−stock paired differences: `[1172, 744, 484, -812, -2584]` ns; combined−visibility: `[127734, 128058, 127886, 133488, 133154]` ns. Median-runtime ratios stock/combined=0.99982160, visibility/combined=0.96641946. Median combined costs 680ns versus stock and 127994ns versus visibility. These values, ranges and raw trials support **no reliable stock-relative improvement**; no analytical cost is reported as execution speedup.


Larger combined−stock paired differences: `[18270, 16674, 19138, 14254, 18528]` ns; combined−visibility: `[272870, 266822, 272740, 283250, 269748]` ns. Median-runtime ratios stock/combined=0.99788564, visibility/combined=0.96464962. Median combined costs 16134ns versus stock and 269748ns versus visibility. These values, ranges and raw trials support **no reliable stock-relative improvement**; no analytical cost is reported as execution speedup.


The larger combined run is slower than stock in all five paired repetitions;
its median runtime is 0.2119% higher.
The primary difference changes sign within measured variability. Neither result
establishes a stock-relative speedup.

## Physical actions and distinct metrics

The following are first-trial combined representatives. Every accepted run has
its own scored JSON and complete original proposal/migration ledger. Candidate
accuracy may vary with observed ordering; the analysis directory preserves every
denominator, including unused and out-of-region predictions.

### Base representative

| Metric | Observed |
|---|---:|
| Tier-1 visibility faults / actual vector L2 learning misses | 36 / 292 |
| Original predictions / predictions with known initiating estimate | 36 / 36 |
| Unique candidate accuracy | 34/129 = 26.3566% |
| Candidate instance accuracy | 34/133 = 25.5639% |
| Original PPC migration proposals | 68 |
| Completed / pre-control failed / safely cancelled | 62 / 4 / 2 |
| Safe deferrals / already-local decisions | 33 / 68 |
| Actual migrations, GPU1→2 / GPU3→4 | 31 / 31 |
| Initiating-demand / completed speculative migrations | 34 / 28 |
| Completed speculative data accuracy | 28/28 = 100% |
| Timely local-data page coverage | 28/64 = 43.75% |
| Timely local-data access coverage | 7168/16384 = 43.75% |
| Physical mappings / new proactive PTE services | 0 / 0 |
| Completed speculative PTE accuracy | 0/0 = N/A |
| Actual copied bytes / 64B pull-and-write chunks | 253952 / 3968 |
| Demand RDMA transactions / payload bytes / wire bytes | 512 / 32768 / 98304 |
| PMC wire bytes | 761856 |

### Larger representative

| Metric | Observed |
|---|---:|
| Tier-1 visibility faults / actual vector L2 learning misses | 38 / 546 |
| Original predictions / predictions with known initiating estimate | 38 / 38 |
| Unique candidate accuracy | 96/132 = 72.7273% |
| Candidate instance accuracy | 102/146 = 69.863% |
| Original PPC migration proposals | 128 |
| Completed / pre-control failed / safely cancelled | 122 / 0 / 6 |
| Safe deferrals / already-local decisions | 14 / 42 |
| Actual migrations, GPU1→2 / GPU3→4 | 61 / 61 |
| Initiating-demand / completed speculative migrations | 32 / 90 |
| Completed speculative data accuracy | 90/90 = 100% |
| Timely local-data page coverage | 90/128 = 70.3125% |
| Timely local-data access coverage | 23040/32768 = 70.3125% |
| Physical mappings / new proactive PTE services | 0 / 0 |
| Completed speculative PTE accuracy | 0/0 = N/A |
| Actual copied bytes / 64B pull-and-write chunks | 499712 / 7808 |
| Demand RDMA transactions / payload bytes / wire bytes | 1536 / 98304 / 294912 |
| PMC wire bytes | 1499136 |

The original Prediction and Decision reach the existing executor unchanged;
per-proposal records retain source GPU/CU/PID, predicted and initiating VPNs,
access estimates, provenance, original event/request IDs, native allocation and
mapping binding, action ID, epoch, and observed outcome. Native 4KiB completion,
all-participant acknowledgments and ownership commit precede the PPC success
receipt. Completed operations consume one destination frame and retain the source.

Base proposals account for62 successful copies,4 pre-control rejections and2
cancellations before issue. The complete first-trial ledger identifies every
page and reason. Internal native-binding cancellations have no fabricated
Outcome callback: their actual `cancelled_before_issue` stage and PPC cancelled
state remain explicit. Initiating-demand moves are excluded from speculative
accuracy and timely coverage. The larger ledger likewise reconciles every
proposal, including cancellations.

Shadow has logical intents but no physical commands or completions. On this
workload the original PPC chooses migration, not mapping. PTE-only does not turn
that decision into a Map: the base mask rejects those proposals safely and has
zero successful prefetches. For the larger input repeated rejected intents exceed
its unchanged256-action recording bound; the experiment terminates explicitly,
its INCOMPLETE marker remains, and no timing/accuracy is accepted. No larger
PTE-only success is inferred from the other modes.

Independent physical-event checks cover all20 accepted migration-enabled runs:
every moved page has an actual post-commit mapping response with PA in the
requester/destination aperture, and zero post-commit destination RDMA on that
page. This validates physical locality independently of the current-owner field.
`physical-locality-audit.json` and each scored physical_locality object preserve
the observed counts. No local-data credit is awarded to a remote PTE.

### Denominators

- Candidate accuracy: unique(PID,allocation birth,requester GPU,VPN) candidates
  with any subsequent actual data demand / all such predicted candidates,
  including unused predictions. Candidate instances are also reported separately.
- Data-prefetch accuracy: completed speculative migrations later used / all
  completed speculative migrations, including unused completions. An initiating
  fault page is not a speculative candidate.
- PTE-prefetch accuracy: later-used genuinely new speculative mapping services /
  all such completed services. Already-Ready receipts and demand joins are not
  new prefetches; zero denominator is N/A.
- Timely local-data page coverage: eligible visibility-control remote page/GPU
  lifetimes with a speculative copy complete before first original CU demand /
  all eligible control page/GPU lifetimes.
- Timely access coverage: original eligible remote CU data accesses to those
  covered pages / all eligible control remote CU data accesses. This is distinct
  from RDMA transaction count after caching. A remote PTE is never local data.

Future events are used only by the descriptive scorer after execution. The online
pipeline sees causal completed accesses and original MMAT estimates, not future
page-specific counts. Unknown evidence remains a deferral.

## Traffic and capacity relative to both baselines


Base: visibility has 16384 remote RDMA demands and no copies; active has 512 RDMA demands, reducing that population by 96.875%. Stock instead performs 64 reactive demand copies (262144 payload B) and has 0 RDMA demands. Active transfers 253952 copy payload B; combined PMC+RDMA wire traffic is 860160B versus stock 786432B and visibility 3145728B. A visibility-relative remote-traffic decrease is **not** a stock-relative traffic improvement.

Native free pages before→after (each frame4096B): `{'1': 1048413, '2': 1047774, '3': 1048413, '4': 1047774}` → `{'1': 1048413, '2': 1047743, '3': 1048413, '4': 1047743}`. Only destination GPUs consume migration frames; source capacity is not returned. No GPU approaches its1048576-frame capacity. No DRAM reduction, allocator fallback or altered address layout is used.


Larger: visibility has 32768 remote RDMA demands and no copies; active has 1536 RDMA demands, reducing that population by 95.3125%. Stock instead performs 128 reactive demand copies (524288 payload B) and has 0 RDMA demands. Active transfers 499712 copy payload B; combined PMC+RDMA wire traffic is 1794048B versus stock 1572864B and visibility 6291456B. A visibility-relative remote-traffic decrease is **not** a stock-relative traffic improvement.

Native free pages before→after (each frame4096B): `{'1': 1048253, '2': 1046974, '3': 1048253, '4': 1046974}` → `{'1': 1048253, '2': 1046913, '3': 1048253, '4': 1046913}`. Only destination GPUs consume migration frames; source capacity is not returned. No GPU approaches its1048576-frame capacity. No DRAM reduction, allocator fallback or altered address layout is used.


## Timed operation latency and actual overlap

These are measured native timestamp differences, not the PPC analytical4648ns
input, and not sums that can be equated to exposed critical-path time.


Base: admission→native completion min/median/max=4213.000/4213.000/4232.000ns; admission→copy command=1814.000/1814.000/1834.000ns; copy command→full ACK=1179.000/1182.000/1182.000ns. Original per-operation queue/admission/epoch/commit/PPC-confirmation times and four-GPU ACK source/request matches are saved in the migration ledger.


Larger: admission→native completion min/median/max=4212.000/4213.000/4232.000ns; admission→copy command=1814.000/1814.000/1834.000ns; copy command→full ACK=1181.000/1181.000/1182.000ns. Original per-operation queue/admission/epoch/commit/PPC-confirmation times and four-GPU ACK source/request matches are saved in the migration ledger.


**Zero actual CU demand completions occur inside every native copy envelope**
in these representatives. All accepted migration-run analyses retain the same
check. Kernel lifetime is not used as overlap proof. P9B overlaps restart tails;
it does not permit useful CU execution through the globally drained copy. Host
launch-to-quiescence and global four-GPU synchronization remain exposed. These
results demonstrate useful timely data placement, not asynchronous prefetch
execution or a statistically credible speedup. Counter/PPC host callbacks remain
untimed bookkeeping/model inputs; no additional CPU control-overhead mechanism
or hardware claim was introduced.

## Regression, replay, failures and reproducibility

Both complete Go modules PASS separately (Akita29/MGPUSim34 test packages),
including the final MGPUSim run after the host capture-bound change. Focused
four-GPU native/allocator/ACK and VM tests have five race repetitions, the actual
four-GPU combined kernel passes under the race detector, and original FIR2/4
verification passes. The original two-GPU combined run reproduces34 proposals,
31 completions,2 rejections,1 cancellation and14 timely speculative copies.
The original owner-continues negative control selects no data migration.

Exact offline replay matches the entire live pipeline audit and full MMAT,
estimator, counter, PPC and stream state for all four primary policy modes,
the supported larger shadow/migration/combined streams, and original two-GPU
active/negative streams. Native outcomes are replayed at their captured causal
positions, never replaced with hypothetical success. The larger PTE stream is
incomplete and is not replayed as a valid run.

Initial smaller captures are valid under their3M-link bound. The larger case first
failed that finite observational bound, then was rerun with6M. Go source freezes
show only the pilot capture-summary/bound and original replay GPU-domain checker
differ between cohorts; native code, algorithms and hardware are identical.
The final corrected larger cohort keeps its own source/executable hashes. The
failed PTE action-bound experiment is retained separately, never averaged in.

Exact commands/exits and locations:

- `cohort/{freeze,commands,measurements,base-verified}.json`:30 accepted primary
  trials plus original two-GPU regressions; initial failed larger attempts retained.
- `larger-final/{freeze,commands,measurements,verified,blocked-modes}.json`:
  25 accepted supported-mode trials plus the explicitly failed larger PTE attempt.
- `analysis/`:55 run summaries, original proposal and native migration ledgers,
  `timing.json` and `summary.json`; `analysis-command.json` records the scorer.
- `regressions/{commands,final-summary}.json`, `mgpusim-all-capture-fix.log`,
  `akita-all.log`, original FIR logs and five tagged failing-capability logs.
- `replay-fixed-commands.json`, `replay-final-two-commands.json`,
  `replay-final-larger-commands.json`, `replay-complete-larger-commands.json`:
  exact commands/results; full comparison report accompanies each stream.
- `race-kernel-commands.json`, `race-kernel-run.log`, `real-kernel-race/`:
  actual race-built four-GPU kernel with native copies and reference output.

Reproduce from the repository root (same installed Go/dependencies):

```bash
python3 scripts/libra-phase9f-run.py --out /tmp/p09f-fresh
# The larger PTE action-bound failure is explicit; primary results remain valid.
# To reproduce the supported larger set using its frozen complete runs:
python3 scripts/libra-phase9f-run.py --profile larger --resume-supported-larger --out results/libra/p09f/larger-final
python3 scripts/libra-phase9f-analyze.py --cohort results/libra/p09f/cohort --larger results/libra/p09f/larger-final --out /tmp/p09f-score
```

Do not overwrite authoritative evidence when re-executing experiments. The
resume command only reuses successful captures after checking their original
command and exact Go/executable freeze; failure logs are preserved.

## Scope and next step

Five original tagged capabilities remain FAIL/BLOCKED: physical-frame retirement,
unrestricted repeated migration, post-control recovery, AT physical-send fencing,
and full-aperture routing. Historical P3 remains PARTIAL. Source retention,
permanent pinning, stationary-registration safety and one-shot epochs remain.
No page-scoped execution,8-GPU activation or full paper evaluation was attempted.

The reviewed four-GPU connection can support a separately authorized eight-GPU
four-independent-pair compatibility gate after explicit native participant,
routing, finite-bound and output tests. Genuine three-way page competition also
needs the original PPC argmax-destination case connected safely; it is not proven
by independent pairs or by the third-holder test. Repeated ownership changes
remain unsupported. Improving copy/computation overlap still requires the blocked
P9C reference proof; this phase did not weaken its barriers.

See [implementation/readiness](09F-four-gpu-implementation.md) and
[correctness and known failures](09F-four-gpu-correctness.md). **STOP after P9F.**
