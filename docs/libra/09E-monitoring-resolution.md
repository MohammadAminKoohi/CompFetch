# P9E — causal monitoring resolution

**Investigation complete: no omitted valid notification or source-attribution
defect was demonstrated. No production monitoring code was changed.** The
unknown requester estimates are legitimate under the existing selective,
source-isolated Tier-1 monitoring contract. Shared last-level translation
merging exposes an architectural limitation of that contract. It is not evidence
that the paper's different hierarchy would produce identical results.

## Independent P9D checkpoint

Entry: LIBRA at `e98376bf08352e1bd5afb7b7582eff999c889bc9` with uncommitted P9D.
Reviewed all 14 intended source/test/script/document files, the native cold
registration guard and original benchmark adapter. Verified all 1,488 old P9D
artifact hashes, all intended source hashes, and the preserved executable hash.
The freshly rebuilt benchmark is byte-identical to the P9D executable; all 32
old analysis outputs reproduce byte-for-byte. Fresh full suites, focused/race
tests, original FIR2/4, 30 matched Transpose processes, and five complete
live/offline audit/state comparisons validate the checkpoint.

Reviewed P9D checkpoint: **`8be76ae3c704fe31d7f4ba68d0998e9791a5ff76`**,
15 intended files including the small committed
`results/libra/p09d/checkpoint-reviewed.json`. No bulk results, ZIP, unrelated
user file or pre-existing RAW_EVIDENCE.md deletion was committed. P9D remains
historically PARTIAL. The fresh cohort was collected before this checkpoint;
its freeze records the then-current parent and exact dirty source hashes.

## Actual observation and state path

| Existing source/function | Contract checked |
|---|---|
| `akita/mem/vm/tlb/tlb.go`: `lookup`, `processTLBMSHRHit`, `handleTranslationMiss`, `fetchBottom` | Each accepted lookup is a hit, accepted miss or MSHR merge. Only a new accepted miss creates a downstream request. Merging retains each top request and original bottom correlation. |
| `mgpusim/research/libra/trace/collector.go`: TLB hooks, ancestry resolution and `emit` | L1/L2 merge records retain the requesting CU, root ID and real shared bottom ID. CU4 is GPU2 SA1/CU0, flattened index4; identities are not inferred from the page. |
| `mmp/traceadapter/adapter.go`: `Stream.Process` | Selected vector L2 `tlb_miss` learns exactly once. `tlb_merge`, L1 miss and hit do not become extra last-level misses. |
| `pipeline/pipeline.go`: `afterLearning`, `traceHooks` | Actual learning establishes an existing-way monitor through the original estimator. BeforeRecord processes eligible counter observations before a same-event prediction. |
| `pipeline/localcounter.go`: `processLookups`, `selectMonitor`, `countCompleted` | Local L1 lookup captures current native lifetime and monitor. Successful matching CU completion rechecks locality/lifetime/generation. A missing way at lookup is not backfilled later. |
| `estimator/estimator.go`: `Ensure`, `Observe`, `matches`, `Drain` | Threshold4 residuals reach the same MMAT. Native evidence requires exact originating GPU/CU/PID and allocation/mapping identity. |
| `mmp/monitor.go`, `mmat.go`, `predictor.go` | Existing-way matching only; monitor generation and known/unknown access state are separate from strides. Prediction reads the original selected way. |
| `ppc/coordinator.go`: `decide` | An unknown requester estimate defers with `insufficient_requester_estimate`, before migration profitability/admission. Unknown is never zero. |

Paths in the bottom six rows are below `mgpusim/research/libra/`. Original
Prediction objects, nullable candidate estimates, native visibility proofs and
PPC requests are checked by the existing integration test and exact replay.

## Fixed-CU causal evidence

Sources were declared before examining the fresh cohort in
`results/libra/p09e/predeclared-monitoring.json`: GPU2/CU4 (unknown predictor),
GPU2/CU0 (known-count control), GPU1/CU3 (other-GPU predictor), GPU2/CU7
(merged-only control), all PID1. The following is **fresh combined trial1**;
times are simulator ns, E is original event_id, and request IDs are opaque strings.

| Source | First local L1 lookup / completion | First actual L2 learning / monitor | First prediction | Local completion disposition |
|---|---|---|---|---|
| GPU2/CU4 | VPN33 E1597,10540 / E2621,11299; root157433 | Remote VPN77 E11106,15001; monitor generation9,way0 | VPN77 E13654,15396,request414304; estimate null |256 no-monitor-at-lookup;0 native binds |
| GPU2/CU0 | VPN33 E1598,10540 / E2622,11299; root157452 | Local VPN33 E1615,10541; generation1,way0; later native-bound token | No prediction |512 local:14 admitted,496 other VPN,2 pre-monitor |
| GPU1/CU3 | VPN17 E3301,12088 / E5225,12941; root197547 | Remote VPN97 E19030,17273; generation19,way0 | VPN97 E19624,17671,request614969; estimate null |256 no-monitor-at-lookup;0 native binds |
| GPU2/CU7 | VPN49 E1625,10542 / E2673,11395; root157539 | No actual L2 miss or monitor;32 L2 merges | No prediction |512 no-monitor-at-lookup;0 native binds |

The decisive CU4 chain retains every original identity:

1. Root157433 is a real CU vector request E1574 at10537ns, PID1, GPU2/CU4, VPN33,
   allocation33/mapping2, native ownerGPU2.
2. L1 miss request159185 E1597 creates bottom159291.
3. L2 **merge** request159291 E1620,10542ns joins bottom159390. CU4 and
   root157433 remain present in this record.
4. The real L2 miss representative is CU0 request159293 E1615,10541ns,
   root157452, using that same bottom159390. Its monitor belongs to CU0.
5. CU4 root157433 completes successfully E2621,11299ns. Its original lookup
   had no own learned way/monitor; the audit explicitly records that status.
6. CU4's first actual L2 miss occurs on remote output VPN77. This creates
   its own monitor, but remote requests cannot generate local evidence.
   Prediction later reads unknown and PPC correctly defers.

No merge identity is lost. Synthesizing a CU4 L2 miss from step3, borrowing
CU0's sample, or applying earlier accesses to the later remote monitor would
change the monitoring/learning rules. None was done.

## Population and notification reconciliation

Fresh combined1 has 8,192 exactly-once vector completions: 2,048 remote,
6,144 native-local. Local lookup population is 4,480 hits +384 misses +1,280
merges. All 6,144 local completions are independently joined to their original
lookup and native binding: **3,597 no monitor at lookup +2,460 nonmonitored VPN
+87 admitted =6,144**. The original estimator accounts 87 input units as
18 threshold notifications/72 applied units +15 residual units. There are no
stale/duplicate/wrong-source/failed/unproven samples. The 2,169 owner reports
are untimed bookkeeping callbacks, not that many hardware interrupts.

All 20 count-enabled streams satisfy these assertions. Counted units vary
84–104 with the existing same-time ordering; valid notifications/residuals are
fully conserved in each stream. Combined1 has six known sources and two
merged-only sources without MMAT contexts. Across all20 streams, six or seven
sources have known evidence and eight distinct sources predict. In two trial3
streams GPU1/CU7 obtains real L2 misses and a native monitor; this is not a fixed
CU exclusion. The sets of known and predicting CUs remain disjoint in every
stream. All prediction counts
remain null; no admissible notification was silently omitted.

## Paper correspondence and conclusion

LIBRA Section IV-B, Figures9–11 learns per-SM patterns from last-level misses,
updates selected monitored VPNs from local per-page counter notifications, and
uses those historical way estimates for predictions. The paper does not specify
how to train every originating SM behind an already-merged last-level miss,
cold-start known/unknown validity, or retroactive association of a pre-monitor
access. It describes per-page GPU counters; this project's stricter
source-isolated successful-L1-lookup model is a labeled Tier-1 approximation,
not an authentic NVIDIA interrupt implementation. Its no-backfill rule is an
explicit implementation contract, not a proven mandatory paper detail.

Thus **B applies to the existing selective-monitoring contract; C limits its
paper equivalence. A was not demonstrated.** Saturation, incorrect attribution,
stale allocation, missed qualifying completion and Equation2 arithmetic do not
explain this workload's unknown estimates. Maintenance cannot create a never
observed source-local sample. We accept the deferral rather than changing the
algorithm, thresholds or hierarchy. The original non-unified migration
ineligibility is a separate guard, not the source of these PPC deferrals.

## Changes and verification

P9E adds only `scripts/libra-phase9e-monitor-audit.py`, three reports and STATUS,
plus compact evidence. The audit is retrospective analysis using the existing
P8V reader; it is not another replay, counter or online observation mechanism.
No production Go source, test assertion, dependency or simulator configuration
changed after the P9D checkpoint. Existing `TestP8VNoRetroactiveMonitorAndActualOwnerReport`,
source isolation, miss/merge completeness, generation and threshold tests pass
five race repetitions. Full suites pass (29 Akita /34 MGPUSim test packages).
Complete command outcomes, setup errors and reruns are retained in
`results/libra/p09e/validation/`; see the workload report for exact commands.

**Stop:** the monitoring explanation is established. No second attempt to force
Transpose estimates or migrations is justified in this phase.
