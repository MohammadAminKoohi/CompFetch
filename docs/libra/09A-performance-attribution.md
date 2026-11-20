# P9A — causal performance attribution

**Analysis complete: the bounded active implementation is reproducibly slower.
No LIBRA optimization, cost change, or architecture repair was applied.** This
is a Tier-1 mechanism experiment, not paper-comparable performance. Historical
P3, P7C and full Phase 8 remain PARTIAL.

## Reviewed baseline and scope

Branch `LIBRA`; initial HEAD `25bf9dcca65c5d95e37eb49bf4b02378e3cb520b`.
P8V was independently reviewed and checkpointed as
**`d890d6bfca45e58e400000d78d9f0d8d3bdaef0c`**. The checkpoint contains the
22 intended implementation/test/script/doc/adapter files and one small review
manifest; no bulk evidence/archive. P9A remains uncommitted.

Review matched 22 intended file hashes, 3720 evidence hashes, and the original
877 module Go source hashes. The rebuilt P8V executable matched SHA256
`d87b43e126805b6ab7c1bba45e1bf74eee7b73dd7e1a535c2af76e2c327dfad9`.
Rerunning the existing V analyzer reproduced all 34 analysis JSON files exactly.
Both complete Go suites, focused native/race tests and original FIR2/4×5 passed
before committing. Evidence: [checkpoint review](../../results/libra/p09a/checkpoint/),
[committed review manifest](../../results/libra/p08v/checkpoint-reviewed.json).
The unrelated pre-existing `results/libra/RAW_EVIDENCE.md` deletion and other
untracked historical/user files were preserved.

Read the original local `LIBRA.pdf`, especially IV–VI, and the requested roadmap,
status, V reports, S metric contract and entry gate. The paper's migration model
and the checked-out conservative epoch protocol differ materially; see below.

## Workload, controls and measurement boundary

The original P8V real ISA program is unchanged: two actual GPUs, one process,
32 shared unified 4096-byte pages, GPU1 producer, GPU2 local training and four
consumer passes, 288 launches, 294912 verified output floats. Same inputs,
native initial PAs/births/owners, CU configuration, 370/4648 ns PPC costs,
counter threshold4, maintenance0, default ideal interconnect and 4 GiB apertures.
No synthetic faults, counts, predictions or decisions. One-shot pinning and
source retention remain. Each run uses a new process and serial simulator.

Primary boundary is simulation start through delivery and independent checking
of the final kernel output. It includes initialization, argument copies,
per-kernel output copies, migrations and launch gaps. Here `workload_end_ns`
equals `total_end_to_end_ns`. Initialization is 19763 ns in every run.
First-to-last kernel span is supplementary, never the reported workload speedup.

Five rotated-order trials in each of six existing modes, plus two observer-OFF
controls: [frozen cohort](../../results/libra/p09a/cohort/),
[exact commands](../../results/libra/p09a/cohort/commands.json),
[predeclared plan](../../results/libra/p09a/predeclared-plan.json).
All 32 runs have identical initial mappings and output SHA256
`ed31e6b44f4b1eb542426866668faad8b4955f478c3a54af6ab6ebd10d87c194`.
Each completes 96768 logical CU requests exactly once; replay attempts are
correlated, not counted as extra useful demands.

### Every primary raw workload time (ns)

| Mode | Trial1 | Trial2 | Trial3 | Trial4 | Trial5 | Median | Min–max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Stock OFF |1912645|1914507|1912645|1914571|1914507|1914507|1912645–1914571|
| Visibility-only |1843303|1850295|1850293|1850293|1850293|1850293|1843303–1850295|
| Shadow |1850293|1850295|1850387|1850293|1850293|1850293|1850293–1850387|
| PTE-only |1850423|1850289|1850293|1850289|1850295|1850293|1850289–1850423|
| Migration-only |1931117|1931161|1932485|1932485|1932485|1932485|1931117–1932485|
| Combined |1931059|1931161|1932463|1932485|1932485|1932463|1931059–1932485|

Combined minus stock paired differences are
`18414,16654,19818,17914,17978` ns, median17978, range16654–19818,
population SD1017.36 ns. Combined minus visibility:
`87756,80866,82170,82192,82192` ns, median82192, SD2415.03 ns.
These are ordinal trial pairings, not common-random-seed causal pairs.
Difference of medians is17956 ns (+0.938%) against stock and82170 ns (+4.441%)
against visibility; it is distinct from median paired difference.
All active times exceed all stock times; the smallest separation between
the sampled distributions is16488 ns. The negative result exceeds measured
variation. No tiny shadow/PTE/visibility difference is claimed as improvement.

Historical V medians remain1914507/1843355/1932485 ns for
stock/visibility/combined; its17978/89130 ns losses are preserved. The fresh
visibility cohort has a different median within the documented timing buckets;
no original runs were discarded or pooled to select a favorable number.

## What physically happened

| Mode | Native physical copies | PMC payload B | Demand RDMA requests / B | LIBRA mapping completions |
|---|---:|---:|---:|---:|
| Stock |32 reactive|131072|0 / 0|0|
| Visibility |0|0|8192 /524288|0|
| Shadow |0|0|8192 /524288|0|
| PTE-only |0|0|8192 /524288|0|
| Migration-only |31|126976|256 /16384|0|
| Combined |31|126976|256 /16384|0|

Visibility replaces stock demand migration with owner-preserving remote access.
Its faster runtime is a baseline semantic difference, not a LIBRA result.
Stock already makes all 32 shared pages local. LIBRA reduces RDMA by96.875%
relative to visibility, **not relative to stock**, which already has zero RDMA.

The PTE-only mask does not change Equation2: PPC makes50 migration proposals,
all fail the existing migration-action mask before physical issue; no mapping
proposal exists. There is no invented fallback to PTE mapping. This is a valid
existing-mode ablation with zero eligible PTE operations, not an isolated
measurement of useful mapping performance. Shadow retains35 logical pending
proposals/15 waiters without physical effects. Migration-only and combined have
the same31 operations and indistinguishable runtime at this scale. Mapping is
not the source of the active slowdown.

## Disjoint workload attribution

Fresh primary trial1, combined minus each control, ns:

| Disjoint portion | vs stock | vs visibility |
|---|---:|---:|
| Before first kernel |0|0|
| Sum of kernel launch→response intervals |−14701|+34535|
| Inter-kernel gaps |+33115|+53222|
| Final output delivery tail |0|−1|
| **Whole workload** |**+18414**|**+87756**|

These portions exactly reconstruct the complete runtime; no overlapping
service sum is substituted for it. Kernel and following-gap grouping:

| Kernel population | Count | Kernel delta vs stock | Gap delta vs stock | Kernel delta vs visibility | Gap delta vs visibility |
|---|---:|---:|---:|---:|---:|
| Producer/training |160|0|0|0|0|
| First uses,17 initiating migrations |17|+30071|+42563|+75342|+53270|
| First uses,14 timely speculative pages |14|−43202|−8820|−5921|−1|
| First use,unmigrated VPN55 |1|−2679|−629|−16|0|
| Later consumer passes |96|+1109|+1|−34870|−48|

Following-gap attribution names the preceding kernel, not necessarily the page
whose copy occupies that gap. In particular the speculative next-page actions
are queued by the initiating faults and extend gaps after those initiating
kernels. Per-kernel CSVs and all definitions are in
[paired attribution](../../results/libra/p09a/analysis/).
The original V trial independently decomposes to +17978 ns versus stock
(−15667 kernel,+33645 gaps), and +82192 ns versus its trial1 visibility control
(+28388 kernel,+53804 gaps). This is the same mechanism across fresh executions.

### Cause 1: conservative epoch execution holds the requester longer

Actual control messages establish:

* Stock `MMU.sendMigrationToDriver` records the current owner in
  `PageAccessedByDeviceID` and sends `CurrAccessingGPUs=[1]` here. The driver
  drains RDMA on both GPUs, shoots down/restarts GPU1 only, and sends the MMU
  response immediately after the copy ACK, before restart ACKs finish.
* The epoch path shoots down both GPUs. Each migration flushes64 CUs and97
  actual TLBs **per GPU**, plus caches/address translators. GPU2 reissues64
  pending vector requests for each of17 initiating pages:1088 correlated
  superseded attempts total. They are not lost or duplicate completions.
* Epoch ownership commits after copy, both GPU restarts and both RDMA restart
  acknowledgements; only then is MMU demand translation released. PPC confirms
  after the native terminal receipt. These safety barriers were not relaxed.

Fresh trial1 medians, measured at actual driver ports:

| Interval | Stock | Active epoch |
|---|---:|---:|
| Driver receives root→MMU response send |2785 ns|4464 ns|
| Copy ACK→MMU response send |2 ns|1660 ns|
| Driver root→all RDMA restart ACKs |4440 ns|4463 ns|
| Copy command→copy ACK |1124 ns|1144 ns|

Full control service length is similar, but **its exposure to GPU2 differs**.
The 17 initiating first-use input demands average5604.73 ns to completion in
active versus3890.83 stock and1184.11 visibility. This matches the extra
requester hold/replay rather than a large difference in bytes copied.
The checked legacy path is not proof that early publication is safe in every
epoch/visibility case; reproducing it without a lifetime proof is not a repair.

The corresponding CP-port child spans (first request through last ACK, not
additive per-device CPU charges) are stock/active medians: CU flush66/67 ns,
cache flush113/114 ns, TLB flush98/99 ns, cache restart113/114 ns, TLB restart
98/99 ns and CU restart65/66 ns. TLB invalidation is real and causes refills,
but is not itself an unexplained multi-microsecond standalone delay. The
native drained→all-invalidated barrier is1065 ns for an initiating operation,
including control delivery and the ordered CU/AT/cache/TLB steps.

Source: `akita/mem/vm/mmu/mmu.go:sendMigrationToDriver`;
`mgpusim/driver/driver.go:processPageMigrationRspFromCP`,
`prepareGPURestartReqs`, `preparePageMigrationRspToMMU`;
`driver/migrationepoch.go:acceptEpochMigration`, `processEpochACK`,
`queueEpochTerminal`; `timing/cp/commandprocessor.go:processShootdownCommand`,
`processCacheFlushCausedByTLBShootdown`, `processGPURestartReq`;
`timing/cu/computeunit.go:flushPipeline`, `runPipeline`.

### Cause 2: prefetch service is exposed between launches

`samples/libra-performance/main.go:run` calls `Platform.RunChecked` to global
engine quiescence, including pending active actions, before submitting each
output copy and the next kernel. Separately,
`driver.go:processNewCommand` blocks new command admission during an epoch.
Prefetches therefore do not freely overlap subsequent kernels in this pilot.
All14 speculative copy phases occur outside a live kernel interval. Source
and destination CUs are paused throughout every active copy phase. A kernel
being alive is not evidence of useful CU execution during that phase.

The 31 serialized native services occupy147866 ns in fresh trial1; this is
**not** the87756 ns slowdown. Of the14 speculative services,66878 ns total,
13454 ns overlaps a kernel *lifetime* and53424 ns lies between kernels.
Their physical-copy phase totals16002 ns, all between launches. The17 demand
services occupy80988 ns with target requests outstanding. They also have
post-copy restart/commit hold time. See the timeliness report for identities
and original-V before/after comparisons.

Native control episodes and service intervals do not overlap each other: the
existing single driver operation and executor current-action slot serialize
copies. Speculative actions wait behind initiating actions, typically about
one full native service. This is queue exposure rather than simultaneous
migration-copy bandwidth contention. There is no additional independent
prefetch engine or blocking protocol added by the audit.

### Cause 3: remote requests overlap and stock already migrates

The 14 prepositioned first-use input demands average805.06 ns, versus3890.92
stock and1184.29 visibility. The corresponding entire first-use kernels save
43202 ns versus stock but only5921 ns versus owner-preserving remote access.
64 requests on a page overlap; summing their latencies or multiplying counts
by a serialized latency grossly overstates critical-path benefit here.
Later consumer passes save34870 ns against remote access, but these savings
do not cover the demand hold and exposed speculative control service.

## PPC Equation2 and evidence audit

`research/libra/ppc/types.go:Equation2` uses exact signed `big.Int` arithmetic:
`370 ns × (highest estimated count − owner estimated count) > 4648 ns`.
For all34 original proposals and the fresh cohort the preserved requester
estimate60 and owner estimate12 produce17760 ns. Strict comparison, units,
original prediction object, GPU/CU/PID, allocation/mapping birth and causal
proofs all reconcile. No borrowed counts or future access is used online.
The [action ledger](../../results/libra/p09a/analysis/count-combined/action-ledger.json)
contains the actual trigger, original prediction/decision, both counter proof
reports, native token/history and lifecycle. The original34-action ledger is
separately preserved under `original-p8v-attribution/`.

The estimates are monitored **CU-way representative local counts**, not60/12
proven future accesses to each predicted VPN. They are causally valid proxies:
owner12 derives from a quantized local monitor; requester60 from local training.
Here the primary counts are not saturated255. There is no scheduled maintenance
(fixed period0); MMAT monitoring generations and retirement remain enforced,
including cancellation of VPN55 when its source monitor on VPN39 retires.
Recent-migration state follows physical success and pinning blocks repeats.
Paper IV-B4/IV-C specify representative local counting and aging/recent flags;
they do not establish the pilot's counter delivery cost or an exact maintenance
period. Neither was adjusted in P9A.

Retrospective histories confirm0 further source-GPU demands after these decisions;
requester later-local demands are192 for each initiating page and256 for each
timely speculative page. These observations are scoring-only. Replacing the
estimates with future counts would be invalid and would not fix the parallel
latency-versus-throughput mismatch.

Cost provenance is `Tier1DiagnosticCosts`: old bounded P2R serialized fixture,
local steady68 ns, remote steady370 ns, migration4648 ns. Equation2 deliberately
uses raw remote latency, as the paper does, rather than the302 ns difference.
It is **not calibrated to concurrent requests in this shared-kernel workload**.
Fresh complete native services are4764 ns (initiating) and4777 ns (speculative),
only2.50–2.78% above4648 ns; copying is about24% of native service, unlike the
paper's data-transfer-dominant account. About76% is control/restart/receipt.
This modest scalar cost error alone cannot explain the total slowdown.
The central mismatch is parallel savings and conservative exposed control cost.

Classification: **D and E dominate** (synchronization/execution, launch barriers,
and a stock baseline that already moves data). **A contributes** through
non-representative serial cost provenance, not wrong Equation2 arithmetic.
**B remains an approximation**, but counts are causally supported and not the
main demonstrated failure. **C does not explain the14 timely pages**: they have
over100 microseconds of lead. The17 initiating pages are reactive by definition.

L1 lookup/completion observations, threshold sampling, MMAT updates, owner
reports and PPC decisions are synchronous host callbacks at the observed
timestamp. They have no modeled CPU interrupt/processing cost. The physical
executor has real clocked admission/queueing and timed MMU/native messages.
No callback count was multiplied by an invented interrupt cost. Unmodeled
control overhead is a fidelity limitation and cannot explain this measured
slowdown; adding real overhead could make performance worse.

## Separately predeclared sensitivities

Only after the primary analysis, three trials each of stock, visibility and
combined were run in two existing profiles. Work/policy/initial physical
placement unchanged. Raw ns (floating-time roundoff displayed to nearest ns):

| Profile/mode | Trial1 | Trial2 | Trial3 | Median |
|---|---:|---:|---:|---:|
| 32MiB quota stock |1914571|1914507|1912645|1914507|
| 32MiB quota visibility |1843303|1850393|1850289|1850289|
| 32MiB quota combined |1931115|1932485|1931059|1931115|
| Half-throughput link stock |1996168|1996168|1996168|1996168|
| Half-throughput link visibility |1958748|1958748|1958748|1958748|
| Half-throughput link combined |2015984|2015984|2015976|2015984|

Quota is allocatable capacity, not a new HBM geometry; original4GiB apertures,
banks/global storage/TLB configuration remain. Peak retained-frame use is163
frames onGPU1 and833 onGPU2 (667648/3411968 B), far below32MiB. Free quota frames
remain8029/7359 after31 migrations. There is no pressure/fallback explanation
for these results. Quota paired active-stock losses16544/17978/18414 ns.

The existing reduced link is4 cycles/64-byte flit (previously validated isolated
payload throughput about half the baseline), not an artificial delay. Fresh
active copy-command/ACK median increases1144→1531 ns; complete native medians
become5303/5314 ns for demand/speculation. Remote access also slows. Combined
still loses19816/19816/19808 ns to stock and57236/57236/57228 ns to visibility.
Every sensitivity again has31 completed copies,14 timely/used speculative pages
and256 RDMA requests. This is not a bandwidth/parameter search and costs remain
370/4648 ns. [Sensitivity plan](../../results/libra/p09a/sensitivity-plan.json),
[quota analysis](../../results/libra/p09a/analysis-quota32/),
[link analysis](../../results/libra/p09a/analysis-link-half/).

## Instrumentation, preservation and test commands

The only production-path change is pilot-only default-OFF `-causal-audit`, in
`samples/libra-performance/main.go` and new `causal_audit.go`. It attaches
read-only send/retrieve hooks to existing driver MMU/GPU and CP CU/AT/cache/TLB
ports, writes bounded compressed records and preserves real IDs/tokens/nulls.
It schedules no events, allocates no simulated request IDs and changes no
protocol/timing. Child CP detail is recorded only during an actual observed
migration; driver boundaries remain recorded for the whole workload.
Stock controls legitimately have null legacy IDs/epochs, never fabricated ones.

Complete intended P9A source/document inventory:

| File | Purpose |
|---|---|
| `mgpusim/samples/libra-performance/main.go` | Default-OFF flag, attach/finalize observer and record configuration. |
| `mgpusim/samples/libra-performance/causal_audit.go` | Bounded read-only native control-message timestamps/identities. |
| `mgpusim/samples/libra-performance/causal_audit_test.go` | Disabled state, explicit bounds/unknown identity and writer-failure checks. |
| `scripts/libra-phase9a-run.py` | Frozen original executable/workload, matched cohorts and exact command manifests. |
| `scripts/libra-phase9a-analyze.py` | Retrospective original-action reconciliation, interval accounting, existing V metrics and paired comparisons. |
| `scripts/test_libra_phase9a_analysis.py` | Four focused accounting regressions. |
| `docs/libra/09A-performance-attribution.md` | Measured explanation, policy/cost audit and validation. |
| `docs/libra/09A-prefetch-timeliness.md` | All34 original actions, identities, native phases and denominator limits. |
| `docs/libra/STATUS.md` | Current P9A findings; historical results preserved. |

New evidence is confined to `results/libra/p09a/`. The large repetitive newly
generated native test JSON/JSONL artifacts are losslessly gzipped with original
byte SHA256 and paths in `lossless-artifact-compression.json`; `gzip -cd` reads
their exact original bytes. Command logs, failures, original P8V evidence and
complete representative benchmark/control traces remain available.

The first observer attempt exceeded its250000-record bound because normal
verification flushes dominated the child records. Both pilots exited explicitly;
their logs/incomplete traces are retained under `pilot-stock/`, `pilot-active/`.
The observation filter was narrowed to actual migration intervals, preserving
the bound. Both filtered pilots pass. Analysis development also preserved the
initial failed attempt to pair repeated scalar loads by VA: final pairing is
only36864 uniquely identified vector requests per run; scalar loads remain in
full request accounting and are never assigned fictional CU matches.
No underlying LIBRA/native performance defect was repaired or concealed.

Observer OFF/ON controls match outputs, native copies/owners, logical
completions, replay counts, RDMA and all PPC/executor counters. OFF observer
times are1914571 stock and1931031 active; ON distributions above retain native
tie-order variation. Engine event counts also vary between independent runs;
zero scheduled events is a source/hook invariant, not an assertion of equality
between nondeterministic executions. Host trace-writing time is recorded
separately and is not simulated GPU time.

The existing V same-stream adapter reuses the original P3 strict parser,
MMP/estimator/PPC/stream. Fresh shadow and active streams each match all seven
checks: entire pipeline audit/SHA, full MMAT, full PPC page state, counter,
estimator, PPC and stream. Replay issues no physical operation and applies
recorded native receipts only at their original causal positions.

Reproduction (from project root, existing local Go toolchain/dependencies):

```bash
python3 scripts/libra-phase9a-run.py --out results/libra/p09a/cohort
python3 scripts/libra-phase9a-analyze.py --cohort results/libra/p09a/cohort --out results/libra/p09a/analysis
python3 scripts/libra-phase9a-run.py --profile quota32 --out results/libra/p09a/sensitivity-quota32
python3 scripts/libra-phase9a-run.py --profile link-half --out results/libra/p09a/sensitivity-link-half
python3 -m unittest discover -s scripts -p 'test_libra_phase9a_analysis.py' -v
python3 scripts/libra-phase8.py --out results/libra/p09a/regressions --lifecycle --final
```

Runners intentionally require a fresh output directory. Exact binary argv/cwd,
environment, exit status, source freeze and hashes are saved, not inferred.
Core tests after instrumentation:

* Separately from `akita/` and `mgpusim/`:
  `go test -mod=readonly -count=1 ./...` — PASS (29/34 tested packages).
* Existing full native `^TestP8` integration suite — race PASS, five uncached
  repeats PASS; includes migration/dirty data, visibility/epochs, quota/link
  tests, real counter/workload and original pipeline/replay integration.
* MMU/TLB VM races, driver/internal/MCCL races — PASS. Complete suites retain
  MMU queue reproducer, response correlation, PID/free/buddy/rollback,
  P3 parser/CU, Figure8/duplicate maintenance, P5/P6/P7 tests.
* New observer tests: `go test -mod=readonly -count=5 -race -v -run
  '^TestP9AAudit' ./samples/libra-performance` — PASS, two tests×five runs.
* Standalone pipeline/MMP/estimator/PPC/replay/trace/active race tests — PASS;
  real race-built active shared-kernel executable with audit — PASS,31 native
  completions and verified output, no race report.
* Four Python accounting tests — PASS (interval unions, independent role/time,
  exact whole-boundary accounting, original demand versus replay identity).
* Original FIR two-GPU and four-GPU verification, five each — PASS.
* Three tagged lifetime/repeated-migration/post-control-recovery tests still
  **FAIL/BLOCKED**. Full-default upper-aperture routing diagnostic remains
  **FAIL/BLOCKED**. These are not passing implementations and were not skipped
  or weakened; the pilot never reaches the bad upper boundary.

Full exact commands/raw results: [regressions](../../results/libra/p09a/regressions/commands.json),
[checkpoint regressions](../../results/libra/p09a/checkpoint/regressions/commands.json),
[supplementary evidence](../../results/libra/p09a/). No dependency, scheduler,
page-pin, source-frame, GPU/cache/network timing, policy or workload changes.

## Decision and next task

The slowdown is explained by measured requester synchronization exposure,
serialized speculative work at host launch barriers and overlapped remote
requests, against a stock baseline that already migrates all shared pages.
There is no demonstrated small arithmetic/identity defect whose repair is
authorized to turn this into a speedup. No speculative optimization was applied.

**Single recommended implementation task:** separately authorize a bounded
holder-aware epoch synchronization/release path for an initially Absent
requester, to address the measured extra requester hold/replay. Prove actual
translation holders, outstanding grants/requests, copy completion and the safe
release barrier; compare with this conservative path. Never simply omit a
shootdown, copy stock's early mapping publication, or confirm before commit.
Tests must cover pending/Ready grants, multiple CUs, stale epochs and dirty data.
The host quiescence barrier also continues to limit overlap and must remain
explicit in interpreting any subsequent result. No speedup is promised.

Stop at P9A. No full Phase9, reclamation, unpinning, repeated movement,
post-control recovery or paper evaluation is authorized by this report.
