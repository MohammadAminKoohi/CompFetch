# P8R performance fidelity

**P8R PARTIAL.** Actual mapping remains correct and conditionally useful, but
no net speedup over stock MGPUSim or real-workload LIBRA migration is demonstrated.
The visibility/migration safety boundary blocks the dependent migration trial.
No production simulator or policy code changed in P8R. Historical P3, P7C and
full Phase8 remain PARTIAL. Phase9 was not started.

## Reviewed checkpoint and preservation

Branch `LIBRA`; reviewed P8Q checkpoint and current HEAD:
`b437b17a2d6bf782cd9503e95067c475668a0751`, parent
`0da609a9e06710123d1f0b69d0394a94482ffc32`.
The checkpoint contains41 reviewed files: the15 P8Q Go production/test files,
three phase documents, task-specific reproduction helpers and compact evidence.
Large traces, binaries, ZIPs and unrelated changes were excluded. The pre-existing
deletion of `results/libra/RAW_EVIDENCE.md` remains untouched.

Before checkpointing, all15 frozen source hashes matched, both available final
P8Q executables and a fresh source rebuild matched SHA256
`9b9c64fcc5df9083c95f825baa4c439bb4663b9ac5d96d204dfd502ae462bed1`,
both complete Go suites passed, focused counter/Figure8/maintenance race tests
passed five repetitions, and all90 recorded runs passed the independent causal
audit. Same-stream replay retained the entire pipeline audit digest
`d209516f9bf2742bfd4e9e4c6870c11ab0efabfc4ac24376d9d37f32473a1e0a`.
There were22 successful regression groups and3 expected lifecycle-capability
failures; those failures are not passing implementations. The four module-file
hashes, local v3/alpha31 replacement, architecture, timing parameters, scheduler,
source retention and pinning were unchanged.

Fresh P8R measurements use that verified frozen executable, built before the
checkpoint; current production-file contents remain byte-identical. New P8R
tests do not enter the workload executable. Exact review, hashes and commands:
`results/libra/p08r/checkpoint/{initial,review,source-binary-parity}.json`,
`checkpoint/regressions/commands.json` and `checkpoint/extra-commands.json`.
Historical P8Q reports describe their then-uncommitted state; this paragraph
records the subsequent checkpoint without rewriting historical evidence.

## A. What actually consumes simulated time

Paths below are relative to `mgpusim/` unless prefixed `akita/`.

| Observation or operation | Actual source/caller | Classification and missing cost |
|---|---|---|
| L1 vector-TLB hit | Akita `mem/vm/tlb/tlb.go`, existing lookup; `research/libra/trace/collector.go:Attach` | Native TLB lookup is timed. The observation callback adds no simulated event/latency. A hit is not proof of demand completion. |
| Completed CU demand | Same collector's CU-port `HookPosPortMsgRetrieve` on `mem.AccessRsp` | Authentic timed response retrieval with original root/request/source. Count one successful representative, not every lane/instruction or MSHR member. |
| Modeled local increment | `pipeline/localcounter.go:Process`, native `Driver.InspectBinding`, `Estimator.Observe` | Untimed callback after an actual local completion; stationary native owner/birth/version/PA verified at hit and completion. Not NVIDIA hardware. |
| Counter threshold notification | `pipeline.Connection.Observe` → `Estimator.Drain/Sample` |1455 modeled threshold samples, anchored to real completion times. No interrupt, ring-buffer transport, CPU dispatch or delivery latency is modeled. |
| Estimator/MMAT update | `mmp/monitor.go:ApplyAccessUpdate`, existing monitor token/proof | Authoritative MMAT changes in an untimed host call; no new hardware lookup/write latency. Hits do not train strides. |
| Owner-estimate report | `LocalCounter.Process` → `Connection.Owner` → `PPC.RecordLocalEstimate` |22029 host bookkeeping projections of that owner's existing MMAT estimate onto an actually accessed page. No22029 modeled CPU interrupts or packets exist. CPU/GPU placement/transport for this Tier-1 assumption is unspecified. |
| PPC lookup/decision | `ppc/coordinator.go:SubmitPrediction/decide` |50 original Predictions /178 page evaluations. Existing Equation2, distinct source/requester estimates and unknown deferrals; CPU computation and prediction-notification transport untimed. |
| PPC→executor | `pipeline.Handoff` → `active.Executor.enqueue` | Original whole Prediction/Batch frozen intact. Host queue admission is untimed; real executor ticks/port backpressure/one-action serialization subsequently cost time. |
| Native map request | Executor `Tick` → `vm.PageActionReq` → Akita `mmu/pageaction.go:parsePageAction` | Actual1GHz direct control connection and bounded ports. Request/ACK header `TrafficBytes` are not serialized as real wire payload; this is not a CPU UVM implementation. |
| Mapping completion / PPC confirmation | Existing `DemandVisibility.Tick/Next`, MMU reply, executor receipt validation → `Connection.Outcome` | New service takes32 native cycles; demand merges share it. Native completion precedes the actual ACK and PPC confirmation. Already-Ready service costs0 cycles but still incurs real request/ACK handling. |

The paper's IV-B4/IV-E describe threshold-triggered events, a buffer that can
yield multiple entries, and a prediction request sent to CPU UVM. They do not
justify treating every owner-report callback as a serialized interrupt. TableVI's
3.2% CPU-time overhead is not a measured latency to multiply into this workload.

### Repeated reports and redundant Ready map

`analysis/owner-report-audit.json` independently reads the full live audit:
22029 reports contain18815 consecutive-per-page repetitions of the **same full
source/value/monitor proof/native binding**, leaving3214 distinct transitions.
This includes correct CU/token/proof changes even when a count saturates.
Repeated equal values alone are not enough to coalesce different lifetimes.
The frequency reflects the current callback on every qualifying completed local
hit, not the paper's threshold-notification frequency.1455 threshold samples,
3214 distinct owner projections and50 Predictions are different populations.

Smallest proposed report correction: compare against the **existing PPC demand
record** and transmit/update only when its full evidence changes, or when that
page first needs the estimate. Still inspect locality/retirement on real events;
do not stop counting, borrow another GPU's count, or add a parallel report table.
Test unchanged-proof suppression, CU switches, saturation with newer proof,
retirement, native generation changes and identical live/offline decisions.
This proposal is not implemented here, preserving the P8Q measurement.

The redundant request is PID1/GPU2/VPN65, history page. Genuine demand grant
event429673 at729829ns already made it Ready. Original prediction event643425
later queued `ppc-26` at1070424ns; native admission/completion1070497ns and PPC
confirmation1070499ns are real, with0 new service cycles. It is not a timely
prefetch. Evidence: `analysis/mapping-observations.json`, including the original
grant and operation IDs. `pipeline.NewTraceStream` records observed ownership,
while PPC `Mappings[GPU]=Revision` is filled by policy outcomes, not every demand
grant. Thus the demand-created Ready mapping is absent from the logical ledger.

Smallest proposed correction: add a validated observed-mapping update to that
**existing ledger**, accepting current PID/GPU/birth/version/visibility-token
proof from demand grant/PTE response. Do not confirm a pending policy proposal
from a demand event; preserve `HoldObservedPage` and native ACK completion.
Test pre-existing Ready/no new proposal, wrong GPU/process, stale grant, mapping
revision change, pending action/demand merge and same-stream replay. No second
mapping table or simulator shortcut is proposed; no production fix was applied.

## B. Overhead sensitivity: analytical assumptions, not measurements

Reproduce from the repository root:

```bash
python3 scripts/test_libra_phase8r_analysis.py
python3 scripts/libra-phase8r-analyze.py --out results/libra/p08r/analysis
```

The analysis reads original records and receipts; it cannot issue predictions,
change MMP/PPC, or drive simulator decisions. Six small analytical boundary tests
pass, including strict Equation2, time boundaries and no future-arrival batching.
All tables and assumptions are in `analysis/overhead-sensitivity.json`.

The **extra net exposed critical-path overhead budget is480ns** relative to
visibility-only. At480ns the conditional median gain is erased; at1000ns it
becomes a520ns loss. Relative to stock, the measured result already loses1618ns;
adding positive exposed cost cannot establish stock speedup.

| Hypothetical additional exposed work | Saving vs visibility-only | Saving vs stock OFF |
|---:|---:|---:|
|0ns|480ns|−1618ns|
|100ns|380ns|−1718ns|
|250ns|230ns|−1868ns|
|480ns|0ns|−2098ns|
|1000ns|−520ns|−2618ns|

This is a critical-path budget, **not** an interrupt latency budget. Only if all
work were nonoverlapping and exposed would it correspond to9.6ns/Prediction,
18.46ns/physical command, or0.330ns/threshold sample. Dividing by22029 callbacks
would give0.0218ns/call, demonstrating why that serialization assumption is not
a physical interpretation. Do not assign those values to hardware.

Overlap is substantial in the captured schedule: the15 useful prefetched pages
have native-completion-to-first-demand slack169876–340368ns, median170094ns.
A fixed-arrival single-CPU-server sensitivity with1000ns notification delivery
plus1000ns processing per original Prediction still leaves all15 timely;
100000ns delivery plus10000ns processing also leaves15 timely.200000ns delivery
leaves7 timely. These reuse frozen Predictions and actual action order; they
do **not** replay changed fault/count/merge behavior or predict total GPU time.
In particular a delayed initiating request could become an already-Ready reply.
Changed count availability requires a real timed rerun before claiming benefit.

Queueing matters independently of raw callback totals. At hypothetical1000ns
per threshold delivery, an unbatched single server finishes at1510653ns;
batching up to16 entries already waiting finishes at1396526ns. At100ns per owner
projection, naively transmitting all callbacks finishes at2258553ns; full-proof
coalescing reduces that to1405116ns. At1000ns, coalesced batches up to16 finish
at1406016ns. These are **background-server finish times**, not workload runtimes.
The JSON separately reports a tail only under the additional assumption that
all reports must drain before the workload ends. No look-ahead waiting is used
to form batches, and no server is added to MGPUSim.

For hypothetical64-byte control headers and32GB/s, the52 actual request/ACK
packets represent104ns aggregate serialization work.32/64/128-byte headers and
16/32/64GB/s are a declared sensitivity grid, not hardware measurements.104ns
would leave376ns budget if entirely exposed; overlap can hide some of it.
Physical map sensitivity keeps actual32ns service distinct from extra32/100/
1000ns hypothetical service work; summing16 services does not give runtime.
The real executor already measures1–108ns queue wait and35–143ns queue-to-confirm
(median71ns). Those measured waits must not be charged twice.

**Conclusion:** some nonzero, overlapping assumptions preserve timely mapping;
modest exposed work can erase the entire small gain. There is no demonstrated
hardware-overhead envelope in which net stock speedup appears. A new CPU/runtime
timing model was not introduced: placement, delivery, batching and causality of
the owner-report assumption must be specified before a timer is meaningful.

## Matched measured times and observation windows

The original90-run analysis is preserved and independently revalidated. Streaming
ten-run medians remain OFF1404801ns, visibility/shadow1406899ns, active1406419ns.
Initialization ends at48491ns in every mode. Median first-launch-to-last-reply
span is1352102 /1354200 /1353720ns respectively; it includes intervening copies
and gaps and is not kernel-only compute time. Sum of the128 launch/reply
intervals is947391 /949489 /949009ns. The480ns saving appears in those launch
intervals, the full span and the complete workload; initialization is unchanged.
The exact per-demand translation critical path is not separately reconstructed.
Fifteen avoided32ns services are consistent with480ns, not proof of a universal
additive stall model.

P8R also ran12 fresh processes, three per matched mode, without changing input,
placement, costs or source. Script: `results/libra/p08r/run-matched.py`.

| Mode | All new complete workload times, ns | Median |
|---|---|---:|
|OFF|1404879,1404703,1404801|1404801|
|Visibility-only|1406899,1406655,1406949|1406899|
|Count shadow|1406815,1406791,1406815|1406815|
|Active PTE|1406419,1406419,1406419|1406419|

Every run verifies identical initial453 page bindings, deterministic input and
131072 output floats,319488 exactly completed CU requests,4352 RDMA transactions
/278528 payload bytes,8704 observed RDMA packets/348160 TrafficBytes and0 PMC
copy bytes. All three active trials complete26 map requests with15 useful timely
new mappings; no synthetic trigger or migration. Shadow performs no physical
policy action. The new shadow median differs from the older cohort; neither
cohort is pooled or selectively discarded. All raw runs and host wall times are
in `matched/{commands,measurements,identity}.json` and per-run directories.

This remains480ns faster than visibility-only and1618ns slower than stock by
ratio-of-medians. The active/stock ratio does not establish a net LIBRA speedup.
No shortened ROI, tuned latency, synthetic fault or future count is used.

## Tests and remaining gate

`checkpoint/regressions/commands.json`:22 successful groups plus3 genuine
FAIL/BLOCKED lifecycle tests. Both full suites pass separately (Akita28 and
MGPUSim31 tested packages), as do old MMU/TLB/allocator/PID/buddy/epochs, Figure8,
maintenance, estimator/PPC, P6 replay, P7 equivalence/noninterference and P8 physical
tests. Original FIR2 workload ns:12523,12558,12558,12559,12559; FIR4:
15461,15460,15459,15460,15458; all CPU verifiers pass. Five fresh controlled dirty
migrations measure4811,4765,4769,4811,4769ns from native admission to completion;
these synthetic-trigger wiring tests are not genuine workload migration results.
Copy and synchronization are separately retained in the epoch histories.

After adding P8R diagnostic tests, both full suites pass again; MGPUSim also
passes after final test review. Two new integrated diagnostics pass five times
each under race detection. The tagged unified-visibility capability reproducer
fails explicitly as BLOCKED. See [migration feasibility](08R-migration-feasibility.md),
`final-regressions/` and `final-diagnostics-five-race.log` for exact scope.

P8R production changes: **none**. New files are two integrated Go diagnostic/
capability tests, the task-specific analysis plus its six tests, matched-run and
checkpoint helpers, these two reports, and updated STATUS. The compile-only
development error using a nonexistent test snapshot field is preserved in
`boundary-first.log`; it was corrected to the actual `MigrationSnapshot.Bytes`.
No simulator failure was hidden or old assertion weakened. Full inventory,
compact raw checksums and commands live under `results/libra/p08r/`.

The next safety task is the bounded epoch-aware visibility connection identified
in the companion report. Historical native counter transport, architecture and
cache fidelity, source lifetime, pinning and recovery remain unresolved. Stop
after P8R; no automatic Phase9 or paper evaluation.
