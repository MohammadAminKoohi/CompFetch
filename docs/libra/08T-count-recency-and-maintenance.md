# P8T count recency and maintenance — predeclared contract

Phase8T ONLY. P8S reviewed checkpoint3501640c960a095df5028c82fea05ea7a35c9c7b
(parent63e23a5). Fresh full suites, native five-race, active race/connection,
original FIR2/4, source/executable hashes, identical18-run analysis and complete
FIR shadow replay passed before this checkpoint. No raw archive was committed.
Historical P3/P7C/full P8 remain PARTIAL; three lifecycle failures are preserved.

## Paper versus current implementation

Local `LIBRA.pdf` SectionIV-B/Fig11 specifies threshold increments of the chosen
MMAT monitoring VPN. SectionIV-C/Fig13 specifies periodic right shifts of PPC
access estimates, clearing recent-migration bits, resetting recent-use and
reclaiming previously unused entries. SectionIV-B/Fig9 periodically clears the
Triggered Table. No exact period is specified. Periodic MMAT count decay is NOT
explicitly specified. SectionIV-B says8-bit MMAT access fields while IV-F says
10-bit; the existing255 saturation is a documented assumption, not changed here.
The original Connection.Maintenance combines estimator/MMAT aging and PPC aging;
its defaults/tests must stay intact. A small paper-scoped entry point will reuse
that same code with MMAT aging disabled, keeping complete audit/replay support.

Unknown estimates remain unknown. Monitor generations/birth/version are retained
by maintenance; explicit retirement/reset owns lifetime changes. PPC flags do
not override permanent native pinning. No future remaining-access counts are
online inputs, no equation/threshold/learning rule is modified.

## Fixed study, before implementation/results

Sensitivity periods: disabled(0),100000ns,400000ns, from simulation zero. These
are hypothetical software maintenance periods, NOT paper or hardware values.
One-bit PPC shift per due epoch. Each period is delivered at the first actual
P3 observation at/after its deadline, before that observation's count/learning/
trigger work. Missed deadlines execute in order at that observation time. IDs
and timestamp use the actual current observation; no fictitious P3 events,
future look-ahead or scheduler changes. This untimed software approximation
cannot claim CPU/interrupt overhead fidelity. Default period remains0.

Primary scope: PPC-only shift/flags/eviction plus Triggered Table clear. Preserve
MMAT counts/monitor subscriptions/residuals. Existing coupled MMAT+PPC maintenance
at100000ns is an explicitly labeled approximation diagnostic, not a tuned variant.
Controlled real-CU handoff: source128/requester96 local completed L1-hit evidence;
one explicit maintenance epoch; original MMP/PPC/executor, clean/dirty native
one-shot integration. Negative control continues real source accesses. Also test
unknowns, saturation, duplicate trigger after clearing, PID/birth reset, physical
pending reservations and rejection atomicity. Positive controlled triggers remain
synthetic and are never represented as authentic benchmark faults.

First characterize original traces/source for FIR/Transpose/SpMV/BFS. Select
Matrix Transpose width256, uint32(i) original input, original shared buffers and
native Distribute placement, two original partitioned concurrent kernels; no
parameter search. BFS is single-GPU; SpMV accepts a list but launches on only its
last selected GPU. Do not repair those benchmarks in this phase.

Then run unchanged65536 streaming FIR and selected Transpose in six matched
modes,3 repetitions each: OFF,visibility,shadow,PTE-only,migration-only,combined.
PPC-only100000ns is the primary setting declared now, independent of results.
Also run FIR shadow400000ns three times, and no-maintenance combined three times.
Use the existing strict trace parser/pipeline for offline0/100000/400000ns and
coupled100000ns diagnostics on the exact original captured shadow stream first.
Those fixed-trace logical comparisons never claim physical completion or runtime.
Stationary allocations cannot migrate; unsupported native actions remain explicit
BLOCKED/rejected outcomes, never converted to unified pages or forced decisions.

Use the P8S accuracy/coverage/full-ROI contract. Preserve every raw timing and
unused candidate. Runtime source/binary hashes are frozen for each authoritative
cohort. Native count/ownership/capacity unknowns defer. No retirement/reclamation,
unpinning/repeated migration, recovery, cache/DRAM/timing/scheduler change or
Phase9 is authorized. Later sections record findings without rewriting this plan.

## Implementation and causal contract

The original `pipeline.Connection.maintain` now serves both entry points:
`Maintenance` retains its original coupled behavior, audit name and tests;
`PPCMaintenance` skips estimator/MMAT aging and reuses the same PPC right shift,
flags, eviction and optional Triggered Table clearing. No alternative estimator,
table, predictor, equation or coordinator exists. `MaintenanceAtObservation`
delivers the explicitly configured deadlines. Default period0 returns immediately.
The real counted-stream caller is `samples/libra-performance/main.go` at the
existing `TraceOptions.BeforeRecord`, before `LocalCounter.Process`; the original
strict adapter then performs MMAT learning and genuine Tier-1 triggering.
The legacy native/proxy pilot modes do not configure this counted-stream hook.

The existing P6 operation envelope accepts `ppc_maintenance` as a distinct causal
operation; both the offline runner and live-shadow frame consumer use the same
Connection method. Monitor retirement is forbidden for this scope. The existing
native same-stream test helper now replays explicit post-record maintenance
inputs in their original positions; all full-audit, counter, estimator, native
binding, MMAT and PPC comparisons are retained. It never reconstructs a prediction.

New boundary tests exposed premature delivery at99.6ns for a100ns deadline when
the initial helper rounded nanoseconds. `deadline-before.log` preserves the
failure. The correction divides by the period and floors, permitting only one
floating-point ULP at an exact boundary. Tests cover exact/repeated/missed
deadlines, backdating, invalid time, overflow/backlog rejection and period0.
No Akita event, barrier, delay or scheduler change implements maintenance.

## Paper and implementation audit

| Mechanism | Original source | Paper relation and observed behavior |
| --- | --- | --- |
| MMAT four-way/stride learning | `mgpusim/research/libra/mmp/mmat.go`, `predictor.go` | Unchanged SectionIV-B implementation; last-level vector L2 misses remain the Tier-1 learning population. |
| Threshold update | `pipeline/localcounter.go:Process`; `estimator/estimator.go`; `mmp/monitor.go:ApplyAccessUpdate` | Actual completed local L1-hit representatives feed the existing threshold4 estimator. This is a modeled subset of the paper's GMMU counter population; no hardware interrupt is claimed. |
| Saturation | `mmp/config.go`, `monitor.go` | Existing255 limit; saturation loss is explicitly accounted. No wrap or silent decay. Paper IV-B's8-bit versus IV-F's10-bit descriptions remain ambiguous. |
| PPC decay and recent bits | `ppc/lifecycle.go:Maintenance` | Paper IV-C/Fig13: shift known estimates, clear recent-use/migration, reclaim entries already unused. Unknown stays null. Pending actions/waiters survive as a safety extension. |
| Triggered Table clearing | `mmp/triggered_table.go:Maintenance` | Paper IV-B/Fig9 periodic clearing; accepted-request retry history remains separate, preserving the duplicate-trigger-after-maintenance regression. |
| MMAT aging | `estimator/estimator.go:Maintenance` | Existing coupled approximation, not explicitly specified as part of the paper's PPC maintenance; still available unchanged. |
| Lifetime/reset | `pipeline/nativebinding.go:observeNativeBinding`, `localcounter.go:Process`, `ResetProcess` | Existing native birth/version and monitor-generation checks remain unchanged. A new allocation retires/reset evidence, not a second logical page table. |

The paper gives no numerical maintenance period, initial phase, CPU delivery
latency, monitored-VPN reselection cadence or exact counter saturation algorithm.
The declared100/400µs settings are sensitivity assumptions, not reproductions of
an unspecified hardware constant. Clearing a PPC recent-migration bit does not
clear native permanent pinning.

## Why VPN35 favored its historical owner

The independently rebuilt P8S results reproduce all98 known comparisons with
owner≥requester. In the retained active S run, VPN35's first predicted candidate
occurs at921380ns,170145ns before GPU2's first demand at1091525ns. GPU1's last
data demand was416045ns. The last local owner report,416115ns, carries255 from
GPU1/CU8/way0's monitored **VPN3**, born3/version1/generation7. Its threshold
sample is from80082ns. The requester estimate12 is from GPU2/CU8's monitored
**VPN261**, born261/version1/generation41. These are distinct authentic local
monitors in the correct GPU/CU/PID, not counters for255 or12 proven future
accesses to VPN35. The owner report's target native binding is VPN35/birth35;
that does not turn the representative monitor into a VPN35 counter.

With no scheduled maintenance, the saturated way value can be reported for later
locally accessed pages in the same way and then remain in PPC after source use
ends. Equation2 correctly computes370×(max(255,12)−255)=0. No ownership change,
stale native allocation, GPU borrowing or counter duplication explains this case.
The temporal/representative estimate is stale as a forecast, despite being a
valid causal historical observation. Retrospective remaining demands0 versus1249
are scoring-only facts and never online inputs.

The small fixture's453-page native footprint also fits within the512-VPN way
distance. All65 shadow predictions and34 native local-monitor acquisitions in
the original S stream select way0. Different nearby input/output regions do not
automatically become separate ways. In particular, the requester monitor261 is
not the candidate35. This limits representative forecast quality independently
of PPC arithmetic; the distance threshold and monitor rule were not tuned.

A separate join of actual completed vector demands in the T no-maintenance run
finds GPU2/CU8 has only64 local demands, all to VPN261;61 meet the current L1-hit
counter population. Its remote completions are301 each to VPN3/19/35/51 and60
to VPN65. Thus there is no overlooked local input-page counter for this CU that
can simply be rebound or borrowed. VPN35's earlier1249 retrospective demand
total includes all requesting CUs, whereas301 is this particular CU's vector
population. These denominators are distinct. The12 estimate at the prediction
is an earlier causal threshold sample, not the final61 observations. This is a
representativeness/remote-learning limitation; merely counting the three extra
local misses cannot establish an accurate future VPN35 forecast.

Also, current Tier-1 remote data can hit caches. A local TLB-hit representative
count and a DRAM/RDMA transaction count are different populations. The paper's
uncached remote-memory assumptions do not automatically hold here. Multiplying
all future CU demands by370ns would not prove critical-path savings.

## Controlled response before the workload study

`TestP8TMaintenanceHandoffAndDominantOwner` sends actual CU memory requests through
the original translation/cache/DRAM path and local counter. Source128/requester96
without maintenance maps remotely. PPC-only aging produces source64/requester96,
then the original prediction and Equation2 choose native one-shot migration.
The actual4096-byte copy commits GPU2 ownership, retains the source frame and
pins the destination. A later GPU2 demand is local. Continuing a real source
access refreshes128 and prevents migration. Coupled aging reduces both MMAT
estimates and does not select migration. No future demand information drives
these decisions. Trigger inputs are explicitly synthetic controlled fixtures.

`TestP8TSaturatedWayHandoff` supplies260 actual local completions: MMAT saturates
at255 with nonzero accounted saturation loss. One PPC shift produces127 while
retaining the monitor generation; requester192 permits the original physical
migration. Exact full original pipeline replay matches for all five controlled
cases, including the physical outcomes. These tests demonstrate policy response
to a controlled demand shift, not benchmark speedup or full hardware fidelity.

## Fixed-stream sensitivity result

`results/libra/p08t/offline-maintenance/` reprocesses the exact complete original
S shadow stream with the existing parser/Connection/counter, without synthesizing
physical confirmations. Period0 reproduces the entire original audit and state.

| Period/scope | Logical map proposals | Migration proposals | Principal effect |
| --- | ---: | ---: | --- |
| 0/PPC | 26 | 0 | Historical owner comparisons dominate. |
| 100000ns/PPC | 0 | 0 | 185 unknown-owner and48 missing-source-estimate deferrals, plus17 missing-requester estimates. |
| 400000ns/PPC | 17 | 0 | Nine maps disappear; remaining known owner estimates still dominate. |
| 100000ns/coupled diagnostic | 0 | 0 | Same missing-evidence barriers, plus altered MMAT estimates. |

VPN35 specifically sees255 versus12 without maintenance,127 versus12 at400µs,
and an unknown owner at its first100µs-study prediction. The100µs table entry was
unused over successive maintenance epochs and reclaimed before the later
handoff. A later real demand restores owner evidence but does not restore a
previously evicted source estimate. Unknowns are not silently treated as zero.
Coupled aging changes the requester's example estimate to3, independently showing
why coupling scopes is not a faithful test of PPC decay alone.

Thus missing maintenance contributes to persistence of historical values, but
turning on paper-scoped maintenance is **not sufficient** for useful migration in
this fixed workload. Numerical live results and their uncertainty are reported
in [performance results](08T-performance-results.md). The paper's zero-initialized
table counts differ from this project's explicitly conservative unknown-evidence
contract; no change to that contract was made to force migration.
