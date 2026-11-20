# P9B — performance results

**Bounded synchronization validation PASS; complete-workload improvement versus
original guarded LIBRA is measured. A speedup over stock MGPUSim is NOT established.**
Page-scoped participant omission and useful-compute/copy overlap remain blocked.
This is a Tier-1 mechanism result, not full Phase9 or paper reproduction.

## Independent P9A checkpoint

Branch `LIBRA`. Reviewed P9A checkpoint/HEAD:
**`637c13b138d126bc69eafadbb864ff924f3c1ee5`**, parent
`d890d6bfca45e58e400000d78d9f0d8d3bdaef0c`.
P9A was verified before any P9B production change:2638 original evidence hashes,
879 Go source hashes, unchanged module files, identical rebuilt binary SHA256
`6e5b91149f0041bdbbc3a2fd88db32b50280e34a606a72852f9c092a07b8d2ff`,
21 byte-identical reanalysis files, fresh six modes×five trials plus two observer
controls, complete Go suites, native/race tests and original FIR2/4×five.
All five fresh combined trials took1932485 ns and retained34/31/2/1 action
accounting and14 timely speculative moves. Fresh stock times were
1912645,1914507,1912645,1913137,1914507 ns; active lost in every paired trial.
The ten-file checkpoint includes only nine intended source/test/script/docs and
a small reviewed manifest, without bulk results/archive. P9B is uncommitted.
The unrelated pre-existing `results/libra/RAW_EVIDENCE.md` deletion and untracked
historical/user files remain untouched.

Evidence: [checkpoint review and reproduction](../../results/libra/p09b/checkpoint/),
[checkpoint SHA](../../results/libra/p09b/checkpoint-sha.txt).
Original [P9A attribution](09A-performance-attribution.md) and
[timeliness/accounting](09A-prefetch-timeliness.md) remain historical evidence.

## Exact experiment and measurement boundary

The same real ISA shared-page pilot:2 actual GPUs,1 process,32 GPU1-resident
unified4096-byte pages, GPU1 producer, GPU2 local training and four consumer
passes;288 kernels,294912 CPU-reference-verified floats and96768 exactly-once
logical CU demands. Identical inputs, native initial mappings/births/PAs,4GiB
apertures, ideal default network,64 CUs/GPU,370/4648 ns PPC costs, threshold4,
maintenance0, original MMAT/MMP/estimator/PPC/executor/replay. No synthetic
fault/count/decision injection. Source frames remain retained; migration pins
remain set; no page moves twice. No new hardware component, timing constant or
scheduler change.

Primary ROI remains simulation start through complete final output delivery,
including initialization, launch/output-copy gaps and all migration work.
`workload_end_ns == total_end_to_end_ns`; initialization is19763 ns in every run.
Kernel span is supplementary. Each run is a new OS process/serial simulator;
rotated trial ordering and the entire Go source/binary are frozen. Primary
comparison: four modes×five. Separate FIFO phase-submission control: four×three.
Two additional optimized observer-OFF runs check physical noninterference.
All34 runs match initial mappings and output SHA256
`ed31e6b44f4b1eb542426866668faad8b4955f478c3a54af6ab6ebd10d87c194`.

```bash
python3 scripts/libra-phase9b-run.py --out results/libra/p09b/cohort
python3 scripts/libra-phase9b-analyze.py --cohort results/libra/p09b/cohort --out results/libra/p09b/analysis
```

Exact native commands/flags, environment, exit codes and wall times:
[commands](../../results/libra/p09b/cohort/commands.json),
[predeclared jobs](../../results/libra/p09b/cohort/predeclared-jobs.json),
[source/binary freeze](../../results/libra/p09b/cohort/source-freeze.json).
The existing P9A/V/S analysis functions perform action identity, original demand,
copy/order, scoring and paired-kernel checks. They never feed the online policy.

## Primary matched results — original host launch structure

| Mode | Every raw workload time (ns) | Median | Min–max |
|---|---|---:|---:|
| Stock OFF | 1914571, 1912907, 1913115, 1914507, 1914507 | 1914507 | 1912907–1914571 |
| Visibility-only | 1850293, 1850293, 1850293, 1850293, 1850423 | 1850293 | 1850293–1850423 |
| Original guarded LIBRA | 1932487, 1932485, 1932529, 1931161, 1932485 | 1932485 | 1931161–1932529 |
| Restart-overlap LIBRA | 1912745, 1914073, 1914073, 1914073, 1914073 | 1914073 | 1912745–1914073 |

Optimized−guarded paired differences are
**−19742,−18412,−18456,−17088,−18412 ns**; median−18412, mean−18422,
population SD839.44 ns. The median difference is18412 ns/0.953% faster than
guarded LIBRA, with nonoverlapping sampled workload distributions. This is
measured whole-workload improvement, not a sum of service latencies.

Optimized−stock: **−1826,+1166,+958,−434,−434 ns**; median−434,
mean−114, population SD1088.42 ns. Difference of medians is−434 ns (~0.023%),
inside stock's1664 ns sampled range. Two paired trials are slower and the
sampled distributions overlap. **No reliable net LIBRA speedup is claimed.**
Pairings are ordinal independent trials, not common-random-seed counterfactuals.

Optimized−visibility: **62452,63780,63780,63780,63650 ns**; median+63780
(+3.447% by median difference). The remaining slowdown is clear. Visibility
replaces stock demand migration with remote mapping, so its baseline difference
is not LIBRA speedup. Stock already migrates32 pages and has zero demand RDMA.

## Physical outcomes, accuracy and coverage

| Primary mode | Native page copies / payload bytes | Demand RDMA requests / bytes | LIBRA PTE completions |
|---|---:|---:|---:|
| Stock |32 reactive /131072|0 /0|0|
| Visibility |0 /0|8192 /524288|0|
| Guarded LIBRA |31 /126976|256 /16384|0|
| Optimized LIBRA |31 /126976|256 /16384|0|

Both active variants retain34 original online PPC migration proposals:
31 physical completions,2 explicit pre-control rejections (non-unified seed
VPN14/30) and1 pre-issue cancellation (VPN55 monitor retirement). Completed
moves are17 initiating-demand VPN33–49 and14 speculative VPN50–54,56–64.
Every move is4096 bytes/64 chunks; total1984 pulls. Final owner/mapping/pin,
retained-source capacity and original allocation/epoch/action identities are
checked. PPC confirms only after native Finish. All31 pages are used locally
later; none is relabeled speculative merely by subtracting counts.

Metrics follow [P8S contract](08S-metrics-contract.md), unchanged:

- Prediction accuracy:17 useful unique candidate page lifetimes/63 predicted
  unique candidate lifetimes =26.984%. This is not prefetch accuracy.
- Speculative data-prefetch accuracy:14 later-used speculative completed
  migrations/14 speculative completed migrations =100%.
- Timely local-data page coverage:14/32 remote baseline pages =43.75%.
- Timely local-data access coverage:3584/8192 remote baseline logical data
  demands =43.75%.
- Speculative proposal completion:14/17; the two rejects and one cancellation
  remain in proposal/outcome accounting. The other17 successful moves are
  initiating-demand operations, not speculative prefetch successes.
- PTE-prefetch accuracy:N/A (0 physical mapping completions), not0% or data
  coverage. The original policy's action selection is not replaced by fallback.

The96.875% RDMA reduction is relative to visibility, not stock. Representative
optimized PMC wire accounting is380928 bytes and RDMA wire49152 bytes; these
include the original packet accounting and are distinct from126976/16384 payload
bytes. No physical frame is reclaimed. The small allocation footprint has no
capacity pressure; quota/network profiles are unchanged and not retuned here.

Every proposal, original prediction/count provenance, native request/token,
actual stages, later-demand use and disposition is in representative
`analysis/{primary,phase-submit}/{guarded,optimized}/action-ledger.{json,csv}`.
All trials retain actions/native histories/metrics and raw causal records.

## What synchronization was removed — and what was retained

Only the **serial dependency between two post-copy restart domains** is removed.
The existing GPU cache→TLB→AT→CU restart chain and RDMA ingress restart execute
concurrently after all4096 copy bytes complete. Both exact current-epoch ACK
sets must finish before commit. All earlier drain/flush/invalidation participants
remain. A declared negative control ACK now latches explicit fail-stop rather
than being counted as success. See [safety proof/tests](09B-synchronization-validation.md).

| Measured representative service (ns) | Guarded | Optimized |
|---|---:|---:|
| Copy ACK→MMU response, median (range) |1660 (1659–1660)|1065 (all)|
| Copy ACK→last GPU restart ACK |1064|1064|
| Copy ACK→last RDMA restart ACK |1659 (1658–1659)|596|
| Raw RDMA/GPU restart ACK separation |RDMA594–595 later|RDMA468 earlier|
| Ownership commit |After both sets|After both sets|

Thus a median595 ns of post-copy serialization is eliminated without early publication or
waiter release. All31 episodes retain128 CU flush/restart requests and responses,
224 cache flush/restart requests/responses,194 TLB flush/restart requests/responses,
768 total AT controls and768 responses (flush+restart), both GPU drain and restart
ACKs, both shootdowns and one complete copy. Child/control message populations
match exactly across guarded/optimized representative runs.

Native canonical `rdma_restarted` is the **join eligibility time** when RDMA
finishes earlier, preserving ordered trace semantics. Its timestamp must not be
misread as the raw RDMA ACK. Raw port records preserve the earlier actual ACKs.
Complete native admission→Finish medians in primary trial1 are4802/4815 ns
(initiating/speculative) guarded and4163/4180 ns optimized. Copy/queue timing also
varies under native equal-time ordering; no copy latency constant was changed.
The representative dependency saving is594–595 ns; the whole-workload saving is independently
measured, not manufactured by multiplying it by31.

Primary trial1 disjoint optimized−guarded attribution:
**−10840 ns kernel-service intervals −8902 ns inter-kernel gaps =−19742 ns**.
Initialization and final delivery tail match. Representative first-use input
request median is5645→5008 ns on17 initiating-demand kernels; the14 timely-page
kernels remain808→808 ns. Producer/training intervals match exactly. These are
matched vector-request/kernel diagnostics, not a sum of hidden critical-path
savings. Gaps are associated with the preceding kernel, so speculative service
cost can be charged to the initiating kernel's following gap.

For the14 speculative moves, native service outside kernel lifetimes falls
53956→45052 ns in that trial, while their actual copy spans remain wholly
between launches (16534→15946 ns aggregate, with native copy timing variation).
All14 remain timely. No claim is made that their shorter service added useful
GPU overlap: both GPUs were paused throughout each copy. Stock's2 ns post-copy
MMU response overlaps restart and synchronizes a narrower legacy scope; it is
not assumed safe for the epoch/visibility contract and was not copied.

## Separate controlled FIFO phase-submission experiment

`-stage-submit` defaults OFF and is supported only on this fixed shared pilot.
It submits each original kernel followed immediately by its original D2H command
in the same GPU queue, then calls `Platform.RunChecked` and verifies every saved
output at each original producer/training/consumer phase boundary. It does not
omit RunChecked, outputs, commands, input/placement or ordering. Bounded distinct
host destinations prevent a later scratch overwrite from hiding wrong output.
No cross-phase GPU overlap or new scheduler is introduced.

| Mode | Every raw workload time (ns) | Median | Min–max |
|---|---|---:|---:|
| Stock OFF | 1893329, 1893265, 1891895 | 1893265 | 1891895–1893329 |
| Visibility-only | 1842157, 1842149, 1842157 | 1842157 | 1842149–1842157 |
| Original guarded LIBRA | 1929189, 1929211, 1929211 | 1929211 | 1929189–1929211 |
| Restart-overlap LIBRA | 1910799, 1908947, 1909429 | 1909429 | 1908947–1910799 |

Optimized−guarded paired:−18390,−20264,−19782 ns; median−19782.
Optimized−stock: **+17470,+15682,+17534 ns**; all slower. Difference of medians
is+16164 ns (~0.854%) versus stock. Optimized remains+67272 ns (~3.652%) slower
than visibility by median difference. These are separate changed-host-admission
controls, never substituted for the primary workload or combined into its trials.

The host quiescence boundary exposes some avoidable launch-gap work, but FIFO
batching does not solve migration overlap. Stock benefits by21242 ns in the
median versus its original-host control, guarded by3274 and optimized by4644;
these cross-cohort median differences include observed timing variation and are
not isolated host causal costs. The original driver's `processNewCommand` guard
still blocks new command admission during an epoch, queue FIFO still enforces
kernel→output dependencies, and both GPUs' `runPipeline` paths remain paused
between flush and restart. **Useful CU execution during copy =0** in both host
variants, proved by128 flush ACKs before copy and first CU restart after copy ACK,
not by whether a copy lies inside a kernel's launch/response interval.

## Complete connection, regressions and noninterference

The real caller remains GPU demand→authentic Tier-1 visibility observation→
original MMP/MMAT→causal local estimator→original PPC→original Decision→existing
executor→native migration epoch/PMC→actual owner commit→PPC outcome.
The original paper far-fault mechanism is still unavailable; Tier-1 visibility
faults are not renamed as paper faults. No prediction/coordination algorithm,
maintenance/count policy, trace schema or cost input changed.

Original same-stream replay matches every pipeline audit row/SHA and full MMAT,
estimator, counter, PPC page/counter and stream state for primary guarded,
primary optimized and phase-submitted optimized representative streams. The two
pilot streams also match. Observed native outcomes are consumed only at their
recorded causal positions; offline replay issues no physical action.

Regression command from root:

```bash
GOMAXPROCS=2 python3 scripts/libra-phase8.py --out results/libra/p09b/regressions --lifecycle --final
```

This records25 commands:22 normal successes and3 deliberately exercised
FAIL/BLOCKED lifecycle capabilities. Both separate complete suites
`go test -mod=readonly -count=1 ./...` PASS:Akita29, MGPUSim34 test packages.
Existing P2E/MMU visibility, TLB response matching, allocation rollback/PID/buddy,
visibility/epoch, Figure8, duplicate-trigger maintenance, estimator/PPC, P6 replay,
P7 shadow and P8 physical tests remain passing. Native active race+five repeats,
VM races, driver/internal/MCCL races and separate standalone pipeline/MMP/PPC/
replay/trace races PASS. Seven new top-level P9B tests run five race repetitions,
including24 ACK-order permutations and four clean/dirty/Ready native variants.
Figure8/duplicate-trigger tests also pass five explicit repetitions; original
P2E/P2R/H and deterministic OFF(2298 ns/1716 events) checks pass directly.

Original FIR2/4×five correctness PASS. Two-GPU final times13431 ns each;
four-GPU final times16335,16329,16331,16335,16335 ns. All original workload,
verification and final raw boundaries are retained in `fir-times.json` and logs.
A race-built optimized real kernel also passes with31 physical completions and
1914073 ns total simulated time. Host race execution overhead is not simulator
latency. Three lifecycle tests still FAIL:physical-frame retirement, repeated
migration, post-control recovery. The original upper-aperture routing diagnostic
also still FAIL/BLOCKED; the pilot stays in its validated low-address footprint.

The optimization and host control are disabled by default. Observer ON/OFF
matches functional output, physical operations, logical completions/replays,
owner-local/remote counts and PPC state. Native simulated timing/event counts
still vary across independent processes; no exact FIR determinism is claimed.
No observer or callback adds a simulated event/request. Remaining control/PPC
callback costs remain untimed as documented in P8R, so this is not a complete
hardware/software overhead calibration.

## Files and evidence

Production: `akita/mem/vm/migrationepoch.go`, `mgpusim/driver/migrationepoch.go`,
`mgpusim/timing/cp/migrationepoch.go`, `mgpusim/samples/libra-performance/main.go`,
`mgpusim/samples/libra-performance/causal_audit.go`.
Tests: new `mgpusim/driver/restart_barrier_test.go`,
`mgpusim/timing/cp/restart_overlap_test.go`,
`mgpusim/research/libra/restart_overlap_test.go`; existing
`mgpusim/research/libra/active_test.go` gains only a setup callback wrapper so
all original incomplete-copy assertions can run with opt-in unchanged.
Scripts: `scripts/libra-phase9b-run.py`, `scripts/libra-phase9b-analyze.py`.
Docs: this file, `09B-synchronization-validation.md`, `STATUS.md`.
No algorithm package, dependency/module, allocator, page lifetime or timing
parameter file was changed.

[All raw evidence](../../results/libra/p09b/),
[timing/decomposition](../../results/libra/p09b/analysis/timing.json),
[cohort verification](../../results/libra/p09b/analysis/validation.json),
[regression commands](../../results/libra/p09b/regressions/commands.json),
[focused commands](../../results/libra/p09b/focused-commands.json),
[lossless fixture compression](../../results/libra/p09b/lossless-fixture-compression.json).
Large test fixture JSON/JSONL files are losslessly gzipped with original SHA256
and byte counts recorded; cohort input files, commands and raw timing runs remain
readable in their original layout. No result archive was committed. Initial
new-test fixture failures and the failing-before-repair control reproducer are
retained and explained in the synchronization report.

## Gate and single next recommendation

**P9B bounded synchronization PASS; performance improves against guarded LIBRA.
Stock-baseline benefit is inconclusive; useful copy/compute overlap remains0.**
PTE action/data accuracy and migration/timing are separately reported. Nothing
here establishes full LIBRA/paper-equivalent performance.

The remaining main barrier is whole-GPU flush/restart and command suspension,
not predictor lead time:14 speculative moves already finish before demand.
The smallest next separately reviewed task is a physical-reference/holder proof
for an initially Absent requester, starting with propagation/correlation of
native PID/allocation/mapping identity through existing AT/cache/RDMA reference
boundaries. Existing visibility holders alone cannot certify safe page-scoped
synchronization. Validate delayed reads/dirty writes, old TLB fills and pending
grants before omitting any participant. Do not remove source retention/pinning,
attempt recovery, add a controller or begin paper evaluation automatically.
Historical P3/P7C/fullPhase8 remain PARTIAL. **STOP after P9B.**
