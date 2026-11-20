# P8V local lookup counter: contract and validation

Phase 8V only. Branch `LIBRA`; independently reviewed P8U checkpoint
`25bf9dcca65c5d95e37eb49bf4b02378e3cb520b`, parent
`40713b641fee436f86e77eef7e43b4a156bd992e`. P8U remains historically PARTIAL.
All 26 intended source hashes and 1, 124 evidence hashes matched. Fresh full Go
suites, original FIR 2/4, existing native/race checks and both real shared-kernel
controls passed. Reanalysis reproduced all 42 analysis files byte for byte;
the rebuilt executable matched the original SHA. The 27-file checkpoint contains
reviewed source/tests/scripts/docs and one compact review manifest, no raw archive.
The pre-existing unrelated deletion and all blocked capability tests are retained.

## Counted unit and source audit

The local paper Section IV-B4 / Figure 11 describes local-memory counters updated
by GMMU TLB lookups, threshold notifications and monitored-page MMAT updates.
It does not specify this simulator's coalesced-request granularity or a numeric
threshold. This phase retains threshold 4 and the existing estimator; it does not
claim NVIDIA hardware counters, timed interrupts, or paper-equivalent GMMUs.

`timing/cu` emits coalesced memory requests. Akita
`mem/vm/addresstranslator/addresstranslator.go:translate` creates one translation
request for each accepted memory request. `tlb.go:lookup` chooses exactly one
accepted L1 classification: hit, new miss, or MSHR merge. Miss/merge hooks run
after successful acceptance; a blocked retry does not create another lookup.
`processTLBMSHRHit` appends a different top request to an outstanding downstream
request. Merging reduces downstream work, not the number of originating lookups.
Collector ancestry preserves the original CU root through both levels and the
actual CU response. An L2 event is never another count for that same root.

**Expanded Tier-1 unit:** one distinct vector CU demand root with one observed
accepted L1 hit/miss/merge, successful CU completion, matching GPU/CU/PID/VPN/
access kind, and unchanged proven native allocation/mapping/local owner at both
boundaries. This is not a lane access, cache transaction, downstream walk,
predicted page or interrupt. Remote, instruction/scalar, failed, incomplete,
unmapped, stale/recycled and duplicate attempts are excluded.

The independent stationary trace audit applies no estimator updates:

| Primary population | Hits | Hits + misses | Hits + misses + merges |
| --- | ---: | ---: | ---: |
| All successfully completed local vector roots | 22, 284 | 22, 732 | 28, 672 |
| GPU 1 | 0 | 256 | 4, 096 |
| GPU 2 | 22, 284 | 22, 476 | 24, 576 |
| GPU 1 shared-page writes only | 0 | 128 | 2, 048 |

The shared writes have 128 misses, 1, 920 merges, zero hits, exactly one L1 event
per root and 2, 048 correctly correlated completions. The other 8, 192 vector
completions are remote. In the historical-owner-reuse control the corresponding
local populations are 55, 052 / 55, 500 / 61, 440, including 18, 432 shared writes.
Exact provenance and the CU 0 seed/write timeline are in
`results/libra/p08v/{primary,owner}-populations-before.json` and `checkpoint/`.

## Small repair and state ownership

Extend the existing `pipeline.LocalCounter.Process` correlation/lease state.
`IncludeMissesAndMerges=false` preserves hit-only behavior and serialization;
the expanded population is explicitly selected and uses the separate label
`tier1_modeled_local_l1_lookup_counter_v1`. The existing estimator, MMAT, MMP,
PPC and executor remain authoritative. Their native-local proof checks must
recognize the new label without changing sampling, learning or Equation 2.

The lookup stores its original record and native page/binding. Expanded mode
captures the current monitor token at lookup admission: bind through the existing
estimator only if the original MMP already has a valid matching way, or retain
its valid resident monitor. Completion may update only that same still-valid
monitor generation. A root preceding monitor acquisition is not backfilled when
its response arrives. If its way is not learned, expose that reason; do not
create a way or page counter. Monitoring other pages remains an explicit
unmonitored observation, never an independently observed count on each candidate.

This ordering is feasible in the real trace: CU 0's seed miss at event470 precedes
L2 learning at474, then its first merge at476. The miss cannot borrow the later
monitor, while the merge may bind a native monitor using already learned state.
Writes to shared VPN 33 arrive later, at719 onward. Their eligibility is distinct
from sampling the way's selected seed page and reporting that way estimate for
an actually observed owner-local page.

At completion recheck native lifetime, local owner and visibility closure;
reject in-flight migration/late grants. Compare source identity before consuming
another root's pending correlation. Deduplicate all terminal roots and bound
pending/completed state using the existing request limit. Expanded audits retain
the original L1 class/event/request/root and monitor generation. No future record
is inspected, no synthetic trigger is added, and proposals never change ownership.

Source inspection also finds that collector `DemandCompletions` treats
`mem.AccessFaultRsp` as an undifferentiated terminal response. Expanded lookup
counting requires an explicit successful terminal, so add a failing reproducer
and a minimal read-only failure classification using existing schema-3 failure
metadata. Successful old records and default-disabled tracing stay unchanged.
No memory protocol or failure recovery change is authorized.

## Fixed experiment and stop gate

First validate the default 4 GiB/default-link profile. Preserve the exact P8U
32 shared pages, inputs, allocation/launch order, CPU reference, two GPUs, local
training and extra pre-handoff owner sweeps. Threshold 4, costs 370/4648 ns,
maintenance 0, MMAT/PPC rules, source retention and permanent pinning are frozen.
The owner control is historical reuse, not concurrent post-trigger sharing.

Use OFF and visibility controls plus hit-only and expanded versions of shadow,
PTE-only, migration-only and combined: ten configurations per workload, five
independent repetitions each (100 processes), after safe pilots. No optional
capacity/bandwidth expansion until the causal default result is understood.
Those U profiles remain available and unchanged. Stop dependent active pilots
on a native fault/restart/copy/ownership invariant failure; preserve the exact
failure, continue independent safe counter/shadow tests, and do not repair the
MMU or migration protocol under this counter authorization.

All real actions must carry original Prediction/Decision/native IDs. Confirm
only on actual completion, score data and PTE accuracy separately, retain unused
prefetches, and apply the original S/U coverage definitions with explicit matching
limits if migration causes replay. Never require zero replay attempts merely
to hide legitimate native restart behavior; output and logical identity must
still be verified. Do not declare unsupported recovery successful.

The following sections record failing-first tests, exact outcomes, native action
results and the remaining monitor/learning limitation. No Phase 9, reclamation,
unpinning, additional GPU count, scheduler or architectural change is authorized.

## Implemented changes and original component connection

The counter adds no independent accumulation table. `counterHit` retains the
accepted original L1 record, native page/binding and optional existing monitor
token. `processLookups` joins the matching successful terminal exactly once.
`selectMonitor` reuses `Estimator.Bind`; `countCompleted` calls the original
`Connection.Observe`, which calls `Estimator.Observe/Drain` and the original
MMAT access update. Threshold/residual/saturation rules remain unchanged. A
current learned way may report its estimate only for an actually observed
owner-local page through the original `Owner/RecordLocalEstimate` interface.
It never writes that estimate into unseen candidate pages or calls it an exact
future per-page demand count.

The existing `NativeLocal()` proof predicate recognizes both separately labeled
native evidence populations. The estimator still requires the originating CU,
PID, GPU, allocation birth and mapping version. PPC retains the exact proof and
uses unchanged Equation 2. The original Prediction/Decision is enqueued by the
same executor; native admission, epoch/owner commit and PPC outcome still use
the existing MMU/driver/PMC. No second predictor, counter, coordinator or replay
engine was introduced.

| Production file under `mgpusim/` | Purpose |
| --- | --- |
| `research/libra/pipeline/localcounter.go` | Opt-in L1 miss/merge correlation, lookup-time monitor binding, exactly-once successful native-local completion, bounded state and explicit exclusion audit. |
| `research/libra/mmp/monitor.go` | Distinct evidence label and common native-proof requirement; no way/stride/prediction changes. |
| `research/libra/estimator/estimator.go` | Apply existing source/lifetime isolation to the new label, retaining threshold 4 and sampling. |
| `research/libra/ppc/coordinator.go` | Accept/preserve the new native proof; Equation 2 and lifecycle unchanged. |
| `research/libra/active/executor.go` | Apply the existing pre-issue native-monitor check to both native evidence labels. |
| `research/libra/trace/collector.go` | Distinguish actual `AccessFaultRsp` terminals from successful memory responses. |
| `research/libra/trace/{schema,migration}.go` | Strictly validate this negative terminal using existing schema-3 failure metadata; successful schema unchanged. |
| `samples/libra-performance/main.go` | Default-false `-counter-lookups`, provenance/config recording, read-only final MMAT/PPC snapshots for exact replay comparison. |

No Akita source, workload program (`shared.go`), physical executor policy,
native migration protocol, scheduler, network parameter, dependency or cost
constant changed. The executor change is a missing provenance guard, not a new
action policy. Disabled/hit-only counter behavior is retained, except that a
genuine failed response is now explicitly excluded rather than mislabeled.

## Failing-first evidence and exclusions

`results/libra/p08v/lookup-population-before.log` preserves the direct counter
failure: two successfully completed native-local miss/merge roots yielded
zero counted units. The same assertions pass after the repair.
`fault-metadata-before.log` preserves a real read-only registered write whose
`AccessFaultRsp` was incorrectly reported as a successful terminal. It now has
`classification=cu_memory_fault_retrieved` and a nonempty
`translation_failure`; the strict parser rejects contradictory/missing metadata.

Final source review found another required label check in the existing executor.
`executor-label-reproducer.log` preserves an original PPC proposal whose native
requester/owner monitor was freed after queuing: old-label tests rejected it,
but the new label bypassed the pre-issue native check. The one-line correction
uses the same `NativeLocal()` predicate. Both labels now reject both freed
monitors before any physical issue and send the real rejection to PPC.
Pre-review workload data are retained in `workload-final/` as **preliminary**;
the authoritative cohort is `workload-verified/`, rebuilt after this correction.
No earlier result was substituted for final validation.

The following are excluded: missing/failed completion; remote ownership at
lookup (even if later local); native birth, mapping, frame or owner changes;
closed migration visibility; a recycled or unproven legacy mapping; stale
monitor generation; wrong GPU/CU/PID/VPN/access kind; scalar/instruction paths;
L2 duplicates; duplicate lookup and terminal records. A mismatched terminal
cannot consume a legitimate waiter's correlation. Bounds produce explicit
errors rather than silent eviction/drop. No units before monitor acquisition
are retroactively charged after learning.

## Eligibility is complete; MMAT monitoring remains selective

All 2, 048 producer roots are joined to their original native-local successful
completion. Their shadow-run outcomes are 1, 505 `no_monitor_at_lookup`, 528
`ignored_unmonitored`, and 15 admitted units. There are 540 real owner reports
across all 32 shared pages, with final way estimates of 12. These reports use
the original representative-page monitor, not 2, 048 invented page-specific
samples. Intermediate values 4/8 occur while a real monitored page accumulates.
See `producer-monitor-population.json` for per-CU and per-page provenance.

The whole stationary shadow population reconciles to 28, 672 eligible roots:
22, 284 hits + 448 misses + 5, 940 merges. Only 1, 263 units are admitted by
existing learned-page monitors; 5, 920 are unmonitored observations and 21, 489
have no monitor at lookup. Sampling produces 291 threshold updates (1, 164
units) with 99 residual units and no saturation loss. No unavailable evidence
is converted to zero. Actual migration changes the population; its closed
bindings and superseded attempts are separately excluded/reconciled.

This distinction limits the word **complete**: the supported observed native
L1 population is completely correlated and classified. It does not mean every
CU has learned MMAT state or that the paper's exact GMMU hardware exists. The
original downstream L2 representative does not train every MSHR-origin CU.
This phase preserves that learning semantics rather than inventing extra misses.

Lookup-time binding can select a different real representative than hit-only
completion-time binding. In the primary workload GPU 2 now monitors local input
VPN 66 (estimate 60), rather than the old scratch-page estimate 112/124; GPU 1
obtains genuine local representative evidence (12). This is disclosed model
sensitivity, not a parameter/cost/placement change. The estimator and Equation 2
are identical in both experiments.

## Replay and failure semantics

`results/libra/p08v/replay.go` is a task-specific adapter over the original
strict P3 parser and P6 `Connection.NewTraceStream`, MMP, estimator and PPC.
It applies original native outcomes at their captured causal record positions;
successful migration outcomes require a preceding actual complete epoch.
Native allocation/mapping visibility changes only on captured epoch events.
Final state snapshots are comparisons, never initialization or online inputs.

The checker compares every original audit row, the complete audit SHA,
counter/estimator/PPC/stream totals and full MMAT/PPC page state. PTE actions
also require the captured executor's issued-to-terminal interval for its existing
`HoldObservedPage` rule: using only migration admission markers incorrectly
replayed owner observations while a mapping receipt was pending. The original
failed diagnostic and corrected rerun are preserved. This changes only the
checker adapter; no live protocol is altered or decision reconstructed.

Schema failures, interface-compilation mistakes and early incomplete fixture
attempts remain in the raw evidence alongside corrected results. They are not
reported as passing tests. The two Go real-kernel tests use actual FIR ISA,
strict complete traces and an independent CPU result check; controlled unit
observations in the isolated executor guard test are explicitly labeled.

See [08V-first-active-handoff.md](08V-first-active-handoff.md) for the final
matched measurements, commands, regression outcomes and bounded activation gate.
