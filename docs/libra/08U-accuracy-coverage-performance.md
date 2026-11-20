# P8U accuracy, coverage and performance

**P8U PARTIAL: real shared-page kernels and both experimental profiles work;
no online LIBRA data migration or attributable data-prefetch speedup.**

The complete fixed96-process experiment and final validations are reported below.
The workload is a controlled real ISA producer/consumer mechanism test, not a
paper benchmark or a synthetic CU fixture. See the unchanged [predeclared
contract and causal timeline](08U-real-shared-workload.md) and [capacity/link
implementation and calibration](08U-capacity-link-profile.md).

## Accounting and scientific definitions

One run contains all initialization, kernel argument preparation in simulated
memory, every producer/training/consumer kernel, every D2H verification and the
final drain. `workload_end_ns` equals `total_end_to_end_ns` in these captures.
The separately recorded kernel span runs from first kernel start to last kernel
completion; it includes intervening verification and phase boundaries. Per-phase
kernel service sums are diagnostics, not an additive critical-path model.
Host wall time and untimed observation/estimator/PPC callbacks are not simulated
GPU time. Physical mapping and migration receipts are real timed operations.
Their unmodeled CPU coordination/notification costs remain a fidelity limitation.

`scripts/libra-phase8u-analyze.py` reads the original captured records in observed
order. Future events are used only afterward for scoring; they never enter the
online predictor. The original strict P3 parser and P6 stream are used separately
for full shadow replay parity, not replaced by this descriptive script.

| Metric | Explicit population / denominator |
| --- | --- |
| Prediction accuracy | Unique `(PID, allocation birth, VPN, requester GPU)` candidate lifetimes with a later real data demand, divided by **all** unique candidate lifetimes, including unused or unmapped candidates. Initiating pages excluded. Per-instance accuracy is also retained. |
| PTE-prefetch accuracy | New speculative proactive mapping services subsequently used by real data demand / all new speculative proactive mapping services. Demand-joined and already-Ready acknowledgements are reported separately. |
| Timely PTE fraction | New proactive services completed before their first data demand / all new proactive services. A late or unused service stays in the denominator. |
| Speculative data-prefetch accuracy | Completed speculative migrations with later requester data demand / **all** completed speculative migrations. No completed migrations means0/0=N/A. Stock demand migration is excluded. |
| Timely local-data page coverage | Matched visibility-only remote-owner data-page lifetimes made local by completed speculative migration before first demand / all such baseline remote page lifetimes. A remote PTE never qualifies. |
| Timely local-data access coverage | Baseline remote-owner completed data accesses covered by those timely data migrations / all matched baseline remote-owner completed data accesses, including cache-hit/merged requests. |
| Remote demand traffic | Actual native RDMA requests and returned payload bytes, separate from PMC copy bytes and padded wire bytes. Instruction traffic is excluded where data-only counts are stated. |
| Completed local/remote data | Logical CU data responses classified using the authoritative committed physical page owner at response time; includes cache hits and is not a DRAM-access counter. |

First-trial complete traces reconcile exactly with the independent observation
counts and native traffic counters. All runs enforce one completion per logical
CU request, no replayed demand attempts, CPU-reference correctness, identical
initial native mappings/output hash within each workload, and no synthetic
trigger. Later trials retain full operation/pipeline audits and raw aggregate
counts; only first trials retain full memory/trace JSONL to bound storage.

## Causal interpretation

The primary producer supplies no eligible L1-hit monitor samples, so unknown
source evidence prevents proposals despite useful requester training and some
advance predictions. The original MMP/PPC objects reach the executor unchanged;
the executor receives only deferrals/no-ops and issues no memory operation.
Preserving unknown evidence is correct. This does not prove the source has no
accesses, or that there is no possible migration benefit.

Stock OFF uses the original unified **demand** migration and copies32 pages;
visibility-only exposes remote translations and leaves ownership on GPU1.
Any timing difference common to visibility-only and zero-action LIBRA is not
prefetch benefit. Likewise a lower wire rate is a real architectural sensitivity,
not a policy improvement. Reducing quota cannot cause eviction or migration
when the workload fits comfortably.

The owner-continues control adds actual source accesses and provides owner count
evidence. Its mapping actions are actual timed PTE services, while its zero data
migration is the expected negative control for owner-dominant **historical
estimates**. The extra owner sweeps precede consumption; concurrent or
post-trigger owner reuse is not validated by this schedule. Count estimates are monitored-way
estimates and are never represented as exact future per-page accesses.

## Timing variability and limits

`results/libra/p08u/no-action-timing-diagnostic.json` preserves a controlled
comparison of first-trial default-profile runs. Initial producer/training phases
match; service differences first appear at kernel160 (the first consumer).
All128 consumer kernels can differ even when the active executor issues zero
actions. RDMA counts, bytes, output and final ownership remain equal, while
engine event counts vary. Source inspection finds no action-induced schedule
when the executor queue is empty. The underlying same-time ordering cause is
not proven; no scheduler, port ordering or cache behavior was changed.

No-action variation must not be credited as LIBRA gain or a capacity effect.
The raw distributions and negative values are preserved. Five negative-control
repetitions are provided for visibility/PTE/combined because their expected
mapping benefit is small. No positive stock-baseline data-prefetch claim follows
from this study.

## Reproduction and evidence

From the repository root:

```bash
python3 scripts/libra-phase8u-run.py --out results/libra/p08u/workload-reproduction --workers 2
python3 scripts/libra-phase8u-analyze.py --cohort results/libra/p08u/workload-reproduction --out results/libra/p08u/analysis-reproduction
```

The authoritative cohort is `results/libra/p08u/workload-final/`:
`commands.json`, `predeclared-jobs.json`, `source-freeze.json`, `verified.json`,
`measurements.json`, every raw run/config/audit and first-trial complete trace.
`analysis/` contains all raw time arrays, ratios, count reconciliations and
original causal prediction/decision timelines. `final-validation.json` and
`p08u-intended-source-paths.txt` identify commands, statuses, source changes and
hashes. No executable, ZIP archive or historical raw directory was committed.

The small `results/libra/p08u/replay-shadow.go` adapter invokes the **same** strict
parser, Connection, original MMP/estimator/PPC/local-counter and trace stream.
For nonmoving shadow captures it validates native registrations against their
initial binding snapshot and rejects any migration history. It does not invent
physical outcomes or rebuild predictions. Primary/default, primary/reduced and
owner-continues shadow captures are compared against their entire original
pipeline audit and final state; hashes and individual equality checks are saved
under `replay-primary/`, `replay-reduced/` and `replay-negative/`.

## Reconciled real-kernel outcomes

| First-trial complete capture | Tier-1 faults / predictions | Vector L2 learning | Candidate instances / unique lifetimes | Future-use prediction accuracy | PPC map / migration proposals | Native map completions / new proactive services | Useful and timely PTEs |
| --- | ---: | ---: | ---: | --- | --- | --- | --- |
| handoff-4g-default-count-combined-1 | 32 / 32 | 129 | 125 / 80 | 17/80 (21.25%) | 0 / 0 | 0 / 0 | 0/0 (N/A) |
| owner-continues-4g-default-count-shadow-1 | 32 / 32 | 129 | 125 / 80 | 17/80 (21.25%) | 35 / 0 | 0 / 0 | 0/0 (N/A) |
| owner-continues-4g-default-count-migrate-1 | 32 / 32 | 129 | 125 / 80 | 17/80 (21.25%) | 35 / 0 | 0 / 0 | 0/0 (N/A) |
| owner-continues-4g-default-count-pte-1 | 17 / 17 | 129 | 65 / 65 | 17/65 (26.15%) | 35 / 0 | 35 / 18 | 15/18 (83.33%) |
| owner-continues-4g-default-count-combined-1 | 17 / 17 | 129 | 65 / 65 | 17/65 (26.15%) | 35 / 0 | 35 / 18 | 15/18 (83.33%) |

All four primary profiles have the same decision populations:32 known-estimate predictions,65 already-local no-ops,92 `insufficient_source_estimate` deferrals, zero mapping/migration proposals. Known primary comparisons concern already-local candidates; the missing source evidence concerns the nonlocal pages. The historical-owner control provides source estimates: all100 known shadow/migration-only comparisons and68 known PTE/combined comparisons have source≥requester, hence no positive Equation2 benefit. No cost, threshold or policy alteration was made.

Every primary run completes96768 CU logical requests and verifies294912 floats from288 actual kernels. Every owner-reuse run completes182784 requests and verifies557056 floats from544 kernels. All have zero demand replay attempts, exactly-once completion, matching initial native bindings and independent CPU output. Native postprocessing asserts all32 pages, final PAs/owners/flags and frame conservation in **all96 runs**, not merely final application exit status. `analysis/native-state-checks.json` records each assertion population.

| Physical / data result per run | Stock OFF | Visibility, shadow and all active modes |
| --- | ---: | ---: |
| Final shared-page owner | GPU2,32 pinned pages | GPU1, original PA on all32 pages |
| Stock demand migration |32 pages /131072 bytes /2048 PMC chunks |0 |
| LIBRA data migration |0 |0 |
| Demand RDMA |0 transactions /0 payload bytes |8192 /524288 bytes |
| RDMA padded wire bytes |0 |1572864 |
| PMC padded wire bytes |393216 |0 |
| Completed remote-owner data |0 |8192 across32 page lifetimes |
| Data-prefetch accuracy |N/A (stock copies are demand) |0/0=N/A |
| Timely local-data page coverage |N/A |0/32 |
| Timely local-data access coverage |N/A |0/8192 |

PTE modes do not reduce data traffic relative to visibility-only and have **more** remote demand traffic than stock OFF, which demand-migrates the pages. They avoid stock synchronization/copy behavior but do not make data local. The primary has51712 completed local-owner data requests plus8192 remote-owner data requests; instruction responses are separate. In the sampled traces each remote data root has a corresponding RDMA representative; there is no demonstrated remote cache-hit saving to count. More generally a missing RDMA representative can mean a cache hit **or** a merge; the script never invents a cache-hit counter.

The negative PTE/combined modes complete35 real requests, comprising17 demand-service joins and18 new proactive services, none already-Ready acknowledgements. Each original native binding/request ID and PPC confirmation is preserved; native admission→completion is31–32ns.15 proactive services complete before first data demand and are used;3 are unused. They prevent15 visibility faults, but all8192 remote data requests remain. No speculative data migration completes, so no data accuracy or local-data coverage improvement is established.

The primary initially uses163 GPU1 frames and802 GPU2 frames; the negative uses931 and802. After stock demand migration source use is unchanged and destination use grows by32 retained-source copies; all visibility modes preserve the initial frame counts. Under32MiB primary GPU1/GPU2 free counts are8029/7390 (stock destination7358). There is no quota pressure, OOM, eviction or fallback in this workload.

Full original live/offline audits match for the default and reduced primary shadow streams and the owner-reuse shadow stream: original MMAT/MMP/estimator/local-counter/PPC state and every audit record. The four-profile controlled positive fixture additionally proves real native4096-byte migration, stale-grant rejection, retained source/pinning, later local data and original replay parity. That fixture uses an explicit synthetic trigger and is **not** credited to the real-kernel migration population.

## All96 raw runtime results

All values below are nanoseconds. Arrays preserve individual trials, not a best-run selection. End-to-end equals workload end; separate kernel-span arrays, initialization, event counts and all output hashes are in `analysis/timings.json` and the raw run files.

| Workload / capacity / link | Mode | Raw full-workload ns | Median ns | Median saving vs stock ns | Median saving vs visibility ns |
| --- | --- | --- | ---: | ---: | ---: |
| handoff / 4g-default | off | 1912645, 1912883, 1914571 | 1912883 | 0 | -69580 |
| handoff / 4g-default | visibility | 1842381, 1850293, 1843303 | 1843303 | 69580 | 0 |
| handoff / 4g-default | count-shadow | 1843303, 1850293, 1850289 | 1850289 | 62594 | -6986 |
| handoff / 4g-default | count-pte | 1850423, 1850423, 1850423 | 1850423 | 62460 | -7120 |
| handoff / 4g-default | count-migrate | 1850295, 1843295, 1850293 | 1850293 | 62590 | -6990 |
| handoff / 4g-default | count-combined | 1850423, 1843303, 1842303 | 1843303 | 69580 | 0 |
| handoff / 32m-default | off | 1914507, 1912645, 1914507 | 1914507 | 0 | -64214 |
| handoff / 32m-default | visibility | 1850293, 1850293, 1850293 | 1850293 | 64214 | 0 |
| handoff / 32m-default | count-shadow | 1842253, 1850423, 1850289 | 1850289 | 64218 | 4 |
| handoff / 32m-default | count-pte | 1842303, 1850293, 1850423 | 1850293 | 64214 | 0 |
| handoff / 32m-default | count-migrate | 1850293, 1842303, 1850289 | 1850289 | 64218 | 4 |
| handoff / 32m-default | count-combined | 1850293, 1842381, 1850293 | 1850293 | 64214 | 0 |
| handoff / 4g-reduced | off | 1996168, 1996168, 1996168 | 1996168 | 0 | -37420 |
| handoff / 4g-reduced | visibility | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 4g-reduced | count-shadow | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 4g-reduced | count-pte | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 4g-reduced | count-migrate | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 4g-reduced | count-combined | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 32m-reduced | off | 1996168, 1996168, 1996168 | 1996168 | 0 | -37420 |
| handoff / 32m-reduced | visibility | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 32m-reduced | count-shadow | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 32m-reduced | count-pte | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 32m-reduced | count-migrate | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| handoff / 32m-reduced | count-combined | 1958748, 1958748, 1958748 | 1958748 | 37420 | 0 |
| owner-continues / 4g-default | off | 3411083, 3411083, 3409461 | 3411083 | 0 | -64206 |
| owner-continues / 4g-default | visibility | 3346877, 3346877, 3346877, 3346877, 3346873 | 3346877 | 64206 | 0 |
| owner-continues / 4g-default | count-shadow | 3346877, 3346877, 3346855 | 3346877 | 64206 | 0 |
| owner-continues / 4g-default | count-pte | 3339389, 3346397, 3346397, 3346397, 3339389 | 3346397 | 64686 | 480 |
| owner-continues / 4g-default | count-migrate | 3346879, 3346877, 3346877 | 3346877 | 64206 | 0 |
| owner-continues / 4g-default | count-combined | 3339389, 3346397, 3346485, 3339457, 3338381 | 3339457 | 71626 | 7420 |

A positive numerical delta against stock is not attribution to LIBRA prefetching. The primary combined median equals visibility in every profile and issues **zero actions**. Its stock-relative difference is explained by a changed demand-translation/migration baseline, with the additional default-link ordering variability described above. Default primary PTE-only is7120ns slower than its visibility median despite zero actions; that is not a PTE-operation cost or a reason to select a favorable run.

The historical-owner-reuse control has PTE-only median3346397ns versus visibility3346877ns (480ns lower), but its five PTE trials span7008ns. Combined median3339457ns is7420ns lower, while those five trials span8104ns. Identical useful work, action counts and traffic do not establish which ordering differences are causal benefits. The 480ns PTE-only median is consistent with15 avoided32-cycle visibility services, but this postprocessed consistency is not a proof of robust speedup or fully modeled notification cost. **A stock-baseline LIBRA data-prefetch speedup is not demonstrated; the small PTE contribution is timing-sensitive.**

The reduced link makes primary OFF median1996168ns versus default1912883ns (83285ns slower); visibility becomes1958748ns. Every primary reduced-profile trial has identical time across modes and capacities in this sample. This validates a real system sensitivity, not a migration benefit. The32MiB quota changes no decisions or traffic. Default-link numerical quota differences lie within the observed zero-action variation and are not claimed as capacity benefits.

## Boundaries and next task

Keep historical P3, P7C and full Phase8 PARTIAL. Paper-equivalent far faults,
hardware counter delivery/CPU overhead, L3/per-GPU GMMUs, CPU first touch and
matched paper architecture/evaluation remain absent. Source retirement, repeated
migration and post-control recovery retain their original tagged failing tests;
source frames remain retained, permanent pinning remains set and unsupported
post-control failure remains fail-stop. Matrix Transpose active registration
remains BLOCKED at its finalized version2 proof boundary. The separate existing
full4GiB upper-aperture defect is preserved, not hidden by the32MiB profile.

The next single task should validate a causally complete local-counter population
for first-touch/MSHR-resolved producer accesses through the existing estimator:
prove local completion and current GPU/CU/PID/native lifetime, retain monitor
generation and exactly-once accounting, and preserve full live/replay parity.
It must keep unknown values unknown until proven and must not borrow another
GPU's counts or use future demand. This is an evidence-fidelity correction to
specify and authorize separately, not permission to change the PPC equation or
force migration. A resulting migration may still be unprofitable.

Phase9 and unrestricted migration are not justified by the present result.
P8U changes remain uncommitted for review.
