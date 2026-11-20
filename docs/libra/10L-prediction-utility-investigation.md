# P10L — Prediction utility investigation

**PASS — the recorded poor utility is explained, all fixed populations reconcile,
and no production integration defect is demonstrated.** No Go production code,
algorithm, hardware, workload or policy input changed. No new performance pilot
or benchmark cohort was needed. This phase analyzes the sealed P10K records;
required regression/reference executions and offline replay are separate checks.

The dominant problem is historical-way generalization across a small,
phase-changing address space: the predictor forecasts pages belonging to other
GPUs or already-consumed streams. PPC correctly evaluates the supplied estimates,
but those estimates do not establish future use of the candidate page. Native
serialization also consumes the opportunity of two otherwise plausible moves.
A larger fault hierarchy is not demonstrated to be the cure.

## Checkpoint, source and scoring authority

P10K was reviewed against all 197 content hashes and its full Go-source seal.
Fresh cache/VM and native page-selective race checks pass. Checkpoint
`8efa3dfb3f6f75fd1b961fd0c41a6796fa21ac2d` contains its 199 explicit intended paths,
including compact manifests, and excludes binaries, compressed captures, the
excluded first cohort and unrelated user changes. Sealed SVG whitespace is
preserved; production/report whitespace checks pass. The pre-existing deletion
of `results/libra/RAW_EVIDENCE.md` remains unrelated and uncommitted.

The accepted executable remains
`522245d568a1dfe1ea3ad06e01cd04ff26368135415999e2d75e528de342b57b`.
Four GPUs, 64 CUs/GPU, 4 GiB/GPU, 4 KiB pages, original network/DRAM,
370/4,648 ns PPC costs, threshold four and maintenance zero are unchanged.
The bank still runs twelve original 16-tap FIR ISA kernels, verifies 196,608
outputs, and has 128 eligible destination-page lifetimes and 161,672 eligible
remote logical data accesses per matched visibility repetition.

[P8S](08S-metrics-contract.md) remains authoritative: unique candidates use
PID/allocation-birth/VPN/requester, exclude initiating pages, and include every
unused finite-ROI candidate. Mapping version is recorded per instance, not added
to change the candidate denominator. Repeated predictions remain separate
instances. Repetitions are separate allocation universes; these are pooled
per-run counts, with no cross-process lifetime deduplication. PTE use requires a genuinely new speculative service and a demand in
its valid token lifetime. Data use requires a new destination demand after copy
Finish. Neither earlier consumption nor a remote PTE establishes local-data use.
No conventional recall is invented without a defined FN/horizon contract.

The audit folds **recorded** learning and report mutations; it generates no
predictions or alternative decisions. Every reconstructed final MMAT last-VPN
and PPC GPU estimate/proof matches the captured final state. An existing full
selective pilot independently matches all 400 learning events to their actual
L2 vector miss, GPU/CU/PID, VPN, request and event ID across 1,337,934 trace
records. All native outcomes retain the original request/decision and allocation
identity. No future result feeds an online component.

## Exhaustive candidate classification

| Exclusive P8S demand class | Unique candidates |
|---|---:|
| Later demand by the predicted requester | 190 |
| Requester demand starts only before the predictions | 535 |
| Used only by other GPUs | 944 |
| Allocated, never GPU-data-demanded by anyone | 68 |
| Unallocated, never GPU-data-demanded | 10 |
| **Total** | **1,747** |

Thus unique accuracy stays **190/1,747 = 10.88%**. Candidate-instance accuracy
stays **230/2,046 = 11.24%**. The 535 category concerns demand starts under the
existing metric; it does not assert that all those requests had completed before
prediction. Tail candidates are scored as unused in this declared ROI, not
censored. Demands outside the captured workload are unknown, not invented.

Native outcomes and temporal correctness are different axes. Over these unique
candidate identities, 275 encounter an unknown-source deferral, 10 an
unknown-owner deferral, 918 wait behind a pending action, 45 have a stationary
native migration rejection, 877 have a completed map, and 18 have a completed
speculative data move. These flags overlap; they are not added to the exclusive
table. The 45 rejected identities account for all 49 rejected migration actions.
All 10 unallocated forecasts remain safely unserviceable.

Of the 190 correct future candidates, 180 are remote unified reads and 10 are
already-local stationary reads. None has a native migration rejection or an
unknown requester/source-estimate deferral. Correct-candidate policy reasons
include owner-highest mapping (168 identities), recent-migration mapping (11),
already-local no-op and already-confirmed remote mapping; these also overlap
across repeated decisions. There are 126 pending-action identities and 178
identities with an eventual completed map. Final PPC Pending/Waiting are zero.
The absence of data movement for this correct population is therefore not a
missing-evidence or disconnected-executor result.

Seventy-two candidate identities encounter a later ownership transition; 49
have native admission under a legitimately newer mapping version. Thirteen
correct identities have a later owner transition, 11 are admitted under a newer
version, and one has a safe pre-issue cancellation. Original birth/forecast
identity is retained while native binding is revalidated. No stale-generation
physical action or incorrectly confirmed native failure is found.

`unique-candidates.csv` contains every unique identity; `candidate-instances.csv`
contains all 2,046 original event/request/CU/way/monitor/native-binding instances.
The detailed per-run records retain every associated PPC decision, learning
history, valid evidence receipt and later-use boundary.

## First causal mechanism: one way spans unrelated streams

All **2,000** selected vector learning events in the five runs use **way 0**.
The 316 cold allocated pages fit within the unchanged 512-VPN way-distance
threshold. Independent private input, shared frontend, branch output and ABI
regions consequently do not establish independent ways in this workload.
This is the original distance rule applied to this footprint, not a missing
MMAT allocation operation.

There are 846 out-of-range strides under the documented signed six-bit
`[-32,31]` contract. Learning updates last-VPN but leaves older representable
stride counters intact. Of 2,046 candidate instances, 1,505 follow a latest
learning event that skips such a stride. There are 1,538 +16 candidate paths,
all last learned during the useful frontend kernel; other paths are -32 (360),
-16 (59), +1 (70) and -27 (20). One candidate has two recorded supporting paths,
so path counts sum to 2,047 rather than 2,046. No stride was widened or retuned.

For example, original GPU1/CU32 learns VPN9 at event 41831, VPN25 at event 425174
(stride+16), and VPN57 at event 480269 (stride+32, out of range). The later real
visibility trigger at event 488355/request 6352451 predicts from VPN57 using the
retained +16 history: **73, 89,105,121**. GPU1 will consume shared channel3
at VPN89; VPN73 and 105 are other GPUs' private input, and VPN121 is shared
channel4, whose consumers are GPUs2/3. GPU1 never demands those three pages.
The arithmetic and original source identity are correct; the historical stream
is a bad forecast of the next application phase.

The paper specifies the 512-page grouping and historical per-way prediction
(IV-B, Figures8–10). Its six-bit fields, larger illustrated strides and some
field widths leave encoding/overflow details unresolved; the current skip rule
is an inherited documented modeling assumption. Its causal effect here is
measured. Replacing it with arbitrary widening, wrapping, a new way boundary or
allocation-aware filtering would not be a justified fidelity repair.

## Second mechanism: valid counts are not candidate-page future counts

Every selected speculative move has exactly the same unchanged calculation:

`370 × (255 − 12) = 89,910 ns > 4,648 ns`.

All 36 selected-destination/source evidence receipts reconcile with actual
same-GPU/CU, same-monitor-generation completed local units before the report:
source monitors have **12** qualifying units and MMAT12; selected-GPU monitors
have **284 or 288** units and saturate legitimately to MMAT255. Threshold four,
birth, mapping and native locality agree. Saturation is explicit bounded count
behavior, not lost collection or an inflated fabricated report.

The selected GPU's255 is always an original prefetch report already in PPC's
per-GPU table. Source evidence is an explicitly attributed local-owner way
report or previous original prefetch report. The owner-initialization bridge
can report a live way estimate for an actually completed local page even when
the representative monitor is another page in that way. It does not prove
future demand for the candidate. Boundary/history representatives with 12 units
and bulk-input representatives with 284/288 units are both valid but generalize
differently. Maintenance zero leaves this history in place.

Four of the 18 decisions select a GPU other than the original requester.
PPC correctly uses that selected GPU's recorded report, not the requester's12
as its 255. The audit reconstructs every report overwrite/retirement and verifies
the selected maximum and Equation 2 exactly. Its per-GPU coordination may use a
prior report from another CU, as specified by that table; MMP counts remain
specific to their original CU. No CU sample is relabeled or borrowed.

This is forecast/generalization error and policy persistence, not a demonstrated
wrong-destination implementation. A physical generation becoming invalid and a
prediction becoming economically obsolete are different conditions.

## All 18 speculative physical timelines

All times below are ns. `Q` is proposal queuing after any PPC Resume; `PMC` is
actual CP→PMC command through its correlated full-copy ACK; `F` is native Finish.
The CSV additionally preserves original GPU/CU/PID/birth/version/epoch, source PA,
selected-report provenance through the detailed native record, all control/copy/
commit/release IDs and times. Each row copies and acknowledges 4,096 bytes and
releases exactly one source frame. No row has post-completion local data use.
The zero result also holds if older outstanding demand completions were allowed:
the sixteen destinations have no demand and the other two finish before admission.

| Run / decision | VPN | Source→destination (requester) | Prediction / Q | Actual PMC interval | F | Last destination completion |
|---|---:|---|---|---|---:|---:|
|1 / ppc-5|121|4→1 (1)|24507 / 24507|28878–29983|30429|none|
|1 / ppc-10|122|4→1 (1)|24508 / 24508|32973–34087|34533|none|
|1 / ppc-16|123|4→1 (1)|24510 / 24510|37079–38259|39240|none|
|1 / ppc-21|124|4→1 (1)|24512 / 24512|47697–49033|50908|none|
|1 / ppc-154|61|2→3 (2)|24518 / 50919|70239–71362|71808|none|
|1 / ppc-159|29|1→3 (4)|24813 / 51039|77823–78949|79395|54489|
|2 / ppc-109|60|2→4 (2)|24518 / 29986|51809–52919|53365|46691|
|2 / ppc-118|28|1→4 (4)|24716 / 33759|59401–60523|60969|none|
|2 / ppc-225|61|2→3 (2)|36190 / 53448|65769–66885|67331|none|
|3 / ppc-10|122|4→1 (1)|24508 / 24508|28858–29959|30405|none|
|3 / ppc-16|123|4→1 (1)|24510 / 24510|32951–34069|34515|none|
|3 / ppc-21|124|4→1 (1)|24512 / 24512|44024–45133|45579|none|
|4 / ppc-10|122|4→1 (1)|24508 / 24508|28858–29959|30405|none|
|4 / ppc-16|123|4→1 (1)|24510 / 24510|32951–34069|34515|none|
|4 / ppc-21|124|4→1 (1)|24512 / 24512|44024–45133|45579|none|
|5 / ppc-10|122|4→1 (1)|24508 / 24508|28858–29959|30405|none|
|5 / ppc-16|123|4→1 (1)|24510 / 24510|32951–34069|34515|none|
|5 / ppc-21|124|4→1 (1)|24512 / 24512|44024–45133|45579|none|

Sixteen destinations are not actual users of the page anywhere in this ROI.
Eliminating queue/copy latency cannot create their missing demand. The two
other rows target real consumers, but all their work finishes before actual
native admission. Repetition1/`ppc-159` has first destination demand
47,154–49,138 ns and last completion 54,489 ns; its proposal is 51,039 ns,
issue 75,372 ns and Finish 79,395 ns. Repetition2/`ppc-109` has first demand 35,688 ns,
last completion 46,691 ns, proposal 29,986 ns, issue 49,356 ns and Finish 53,365 ns.
There was genuine forecast lead, then pending-action and native-queue delay;
neither is a useful completed data prefetch.

The per-action wait partition uses actual disjoint other-epoch, PTE-service and
transport/executor intervals. For `ppc-159`, its 24,333 ns issue wait contains
21,321 ns of other native epochs, 2,464 ns of PTE service and 548 ns remainder.
For `ppc-109`, 19,370 ns contains 17,470/1,536/364 ns respectively. These are
individual queue delays, not additive application stall time and not a simulated
zero-queue counterfactual. The other sixteen copies predominantly forecast
non-consumers; native speed alone cannot repair them.

Data accuracy stays **0/18**, timely coverage **0/640 pages** and
**0/808,360 baseline accesses** across five runs. The 46 total copies consist of
28 initiating-demand and 18 speculative moves, with 188,416 copied bytes and 46
checked source releases. Initiating moves are not speculative accuracy samples.
No repeated policy-selected move occurs. The bank preallocates its buffers;
actual different-birth frame reuse/repeated movement is verified by the native
regressions, not mislabeled as a new allocation in this application.

## All speculative PTE services

| Exclusive valid-lifetime outcome | Services |
|---|---:|
| Requester never data-demands the page | 677 |
| All requester work finished before service completion | 26 |
| Used within the actual grant lifetime | 21 |
| **Total genuinely new completed speculative services** | **724** |

The 26 late services split into24 predictions after all requester work and two
PPC resumptions/proposals after all requester work. None first becomes unused
because of a premature grant-lifetime cut. All 21 used services complete before
the first original requester demand. Thus this new mapping population's utility
is **21/724 = 2.90%**; those 21 are timely PTEs, not local data prefetches.

There are 1,307 completed mapping actions: 724 new speculative, 17 new initiating,
and 566 Ready/join completions excluded from this denominator. Native
`NewMappingService`, exact request/ACK, PID/VA/birth/version, owner/PA and grant
generation are checked. No Ready response, demand join or coordinated migration
child is counted as a new speculative PTE service.

Each new speculative service takes 32 ns of actual visibility-service time;
its issue queue median is 15,651–19,961 ns across runs, max 41,410 ns. Direct
service is not the main reason 677 pages have no requester use or 24 forecasts
are already late. The 724 services consume 23,168 ns of serialized native service
across the five runs; this is work, not exposed workload delay. The model uses
real command/response transport and a fixed 32-cycle visibility service, without
hardware page-table-memory writes or CPU interrupt traffic. RDMA/PMC payload
counters are not repurposed as PTE traffic bytes.

`speculative-PTE-services.csv` records all 724 originals, native request/ACK,
issue/completion, first/last demand, grant lifetime, use and temporal disposition.
The existing metric is retained; no historical timestamp or online decision
is altered to improve the score.

![Distinct prediction and prefetch populations](../../results/libra/p10l/utility-populations.svg)

## Logical reuse, physical transfers and parallelism

The existing same-executable visibility trace reconciles **161,672 eligible
remote logical reads to 8,696 physical RDMA reads** over128 page/destination
lifetimes. Each GPU/CU/64-byte line has exactly one RDMA service. A conservative
152,976 logical reads begin after that CU's first completed read of the same
line; only8,696 begin before/at it. This is strong source-backed cache reuse,
not16 independent remote transactions per FIR tap. The CU requests are already
coalesced64-byte units, not individual lanes.

The physical L1 directory checks an existing MSHR or valid line **before** its
low-module finder sends a miss remotely. Remote responses fill that cache like
other responses (`writearound/directory.go`, `bottomparser.go`, R9
`connectL1ToL2`). There is no remote-uncacheable distinction on that path. The
paper instead assumes noncoherent remote data cannot be cached (Introduction).
Consequently counting local lookup units and multiplying them by remote latency
does not directly price the current model's future physical remote transfers.
This is a material model difference, not an arithmetic defect in Equation 2.
It cannot explain why a destination never accesses a predicted page.

The accepted-boundary profile in visibility repetition1 has 8,696 RDMA operations,
mean latency2,740.65 ns, maximum5,698 ns, max 1,024 outstanding at one endpoint,
and mean 278.08 outstanding summed across endpoints over the complete ROI.
DRAM has 45,296 operations including DMA/setup/verification, mean 104.04 ns,
max 488 ns, max 52 per endpoint. These measurements establish substantial
parallelism/contention; a sum of per-access latency is not exposed application
savings. The fixed 370 ns analytical input is not a measured contended-service
average for this bank. No cost is recalibrated to obtain a desired decision.

No cache-task stream was captured, so exact L1-hit versus fill/MSHR task counts,
source-L2 hit counts and DRAM bandwidth utilization are not invented. TLB merges
are not cache MSHR merges. Per-page native RDMA/PA/root identities, local/remote
logical counts and the explicit measurement limits are in
`page-demand-versus-RDMA.json` and the original P10K attribution ledger.

## Remaining execution cost and attribution

The original five-run medians remain visibility 85,703 ns, global 143,951 ns,
early 142,715 ns and selective 102,997 ns. Selective is 28.45% shorter than global
but20.18% slower than visibility. The stock median 384,687 ns includes reactive
physical demand migration; its gap is not prediction-only benefit. No fresh
cohort is warranted because production source and accepted measurements did
not change.

| Selective repetition | Complete ns | Extra kernel-union ns vs visibility | Extra final-output-tail ns | Initiating epoch occupancy ns | Unused speculative epoch occupancy ns | All PTE-service occupancy ns |
|---|---:|---:|---:|---:|---:|---:|
|1|118087|7912|24472|23244|28163|4831|
|2|108825|8314|14808|29965|12041|4735|
|3|102997|14052|3230|18644|17197|4767|
|4|102997|14039|3229|18644|17197|4767|
|5|102997|14069|3229|18644|17197|4767|

The two elapsed-delta columns are disjoint and sum to each complete-workload
loss. Native occupancy columns are a different disjoint service partition;
they overlap useful GPU work and must **not** be added to elapsed loss or called
stall time. Actual native service after the last kernel is 25,239/15,708/
3,732/3,732/3,732 ns; required quiescence/output ordering exposes part of it in
the final tail. Ordinary output/DMA service also belongs to that tail.

There are 1,765 real A-page logical arrivals strictly during a closed epoch;
every one completes after Finish using the new authoritative owner. Their
latencies overlap and are retained individually, not summed as application
stall time. Source isolation and actual copy remain necessary. A requests may
wait while B progresses; global idleness is not reintroduced.

The 46 epochs also have a disjoint native-stage partition across the five runs:
admission→A-isolation **127,377 ns**; isolation→actual PMC command **13,615 ns**;
actual command→full-copy ACK **37,233 ns**; ACK→native Finish **22,711 ns**.
These sum to **200,936 ns of actual serialized epoch occupancy**, including
both initiating and speculative work. The last stage includes native return,
commit/release and terminal transport; it is not a separately timed CPU routine.
It does not establish 200,936 ns of workload stall. Removing these required
native acknowledgments is not a justified utility correction.

The full-trace pilot comparison has zero additional remote transactions on
unmigrated pages under selective execution. Its changed target-page population
has 132 extra and 68 fewer transactions, net64; global/early instead add28,161/
29,991 on unmigrated pages in their respective pilots. Different actions and
ordering remain visible. The separate controlled three-identical-move test
proves three forced B-line refetches globally/early versus zero selectively.
This confirms execution quality independently of poor speculative utility;
not every aggregate difference is assigned to one cache-control command.

![Disjoint elapsed loss and native occupancy](../../results/libra/p10l/elapsed-versus-native-occupancy.svg)

## Focused P3 and paper-fidelity assessment

| Mechanism | Paper versus current source | Demonstrated causal relevance / next work |
|---|---|---|
| Last-level learning | Paper L3 misses; current actual selected vector L2 misses, shared-hierarchy representatives (`traceadapter`, R9 builder). |400 real learning events/run versus much larger demand/lookup populations. This affects which CU/page becomes a representative, but all 2,000 events choose way 0 because the current address range fits512 pages. Adding L3 alone cannot separate those regions; improved accuracy is unproven. |
| Representative/count domain | Paper GPU per-page local lookup registers, reports matched to MMAT monitor VPNs; current originating-CU completed-L1 vector units and live representative leases (`pipeline/localcounter.go`). |The 36 actual receipts prove284/288-versus 12 historical units, not lost reports. The stricter per-CU domain/representative choice can affect estimates. A paper-equivalent GPU/page report fanout contract needs explicit specification; silently borrowing CU samples is not a repair. |
| Owner initialization | Paper PPC retains previous prefetch requests, normally CPU first touch; current GPU-resident setup additionally publishes observed local-owner way reports (`RecordLocalEstimate`). |This bridge participates in source 12, while selected 255 comes from original prefetch reports. It is an explicit abstraction; reporting a representative count for an observed page is not an exact page-future count. Specify first-touch/owner report semantics before claiming paper equivalence. |
| Completion and report timing | Paper lookup counter, threshold ring-buffer/interrupt/runtime handling; current successful-completion qualification, threshold 4 and synchronous callbacks. |All used evidence predates its decision and native birth agrees. No late available report or omitted qualifying unit is demonstrated. Timed delivery can reorder future decisions, but cannot supply demand for the 16 non-consumers; no arbitrary interrupt latency is added. |
| Scalar/vector population | Paper describes local memory accesses; current selected vector learning/counter population excludes scalar/instruction traffic. |Declared limitation, not zero-priced scalar evidence. The observed bank's wrong-region +16 forecasts are generated from real vector input/output learning. A broader domain could change streams/counts; no evidence establishes a favorable direction. |
| Visibility versus far fault | Paper missing private-GPU PTE after GMMU walk and interrupt; current requester Absent/Pending/Ready visibility admission. |Triggers are genuine Tier-1 events with original identities, not paper far faults. Timing and trigger population differ; neither is a demonstrated missing native transition for these actions. A real private fault path is structural work. |
| MMU/page-table timing | Paper per-GPU GMMU/private mappings and per-level walks; current shared MMU/page table and fixed whole-walk timing. |Can change merges, monitor acquisition and launch ordering. All 4,174 requester estimates are known here and native mappings are correct; a large GMMU redesign is not supported as the immediate accuracy cure. |
| PTE/CPU timing | Paper runtime/page-table update and IRQ processing; current32-cycle visibility service and untimed counter/MMAT/PPC/Resume callbacks. |Services are 32 ns, queues much longer, and 677 services have no requester demand. Hardware/CPU service is required for paper timing fidelity, but extra latency would not create consumers. Do not invent control traffic or speedup. |
| Maintenance/stride encoding | Paper periodic PPC decay/recency clearing; current supported maintenance disabled. Signed six-bit skip is documented; paper encoding/width details are incomplete. |Historical values persist and 846 learning jumps are skipped. Both are material assumptions, not newly discovered contract violations. Specify an independently justified cadence/encoding before a separately declared experiment; no tuning or MMAT/PPC rewrite here. |
| Remote caching | Paper remote data uncacheable; current R9 remote reads fill physical L1 caches. |152,976 later logical repeats avoid another RDMA service, with high MLP. This materially changes access-count economics. A cacheability/coherence contract and native read/write/epoch tests are prerequisites to any fidelity change, not a cache-aware policy heuristic. |

Historical **P3 remains PARTIAL**. These mechanisms can change populations and
costs; the sealed stream cannot prove what an unimplemented hierarchy would
have predicted. No missing hardware event is fabricated. Five runs reconcile
345,327 local completions without a monitor at lookup,35,276 explicitly
unmonitored completions and 87,701 admitted units; the selected receipts all
have known evidence. Those categories are not retroactively backfilled.

## Correction disposition, validation and next priority

**No production correction is justified.** All forecasts, threshold counts,
PPC selections, resumed identities, current native bindings, PTE grants,
4 KiB copy ACKs and checked releases satisfy the supported contracts. Native
execution is correct while future-use estimates are poor. Cancelling after an
oracle's last use, filtering by future consumer, increasing stride width,
changing512/threshold 4/costs, or adding a latency chosen to wait for better
counts would change the experiment rather than repair a proven defect.

Fresh validation passes both complete Go suites, the two checkpoint native/
cache races, the relevant focused driver/VM/cache/counter/algorithm races,
P10B/P10C/P10D/P10H/P10I/P10J/P10K and P9J lifetime/reuse/repeat checks, original
FIR2/4 references, and three exact global/early/selective offline replays
(seven comparisons each, including complete counter/MMAT/estimator/PPC/audit).
Original P10K CPU-reference/identity controls remain verified unchanged.
General recovery and full-aperture routing retain their explicit expected
failing requirements and BLOCKED classification. Ordinary suite PASS does not
complete them or historical P3. Analysis setup/assertion errors are preserved
separately from native or benchmark failures.

The next priorities follow the evidence:

1. **Specify and validate the counter/owner-estimate and remote-cacheability
   fidelity contract before another performance campaign.** Establish the intended
   unit/domain (CU versus GPU/page), representative selection/report fanout,
   GPU-resident initialization, and remote cache behavior against the paper.
   Acceptance is actual local/remote repeated-read and write/epoch fixtures with
   exact count provenance, cache fills/RDMA services and safe invalidation/reuse.
   This is a targeted scientific contract question; it is not permission to add
   another counter or disable caching to obtain speedup. Keep Tier-1 results as
   Tier-1 until the contract is independently justified. Moderate-to-high risk
   if native cacheability changes are later required.
2. **Use an original application/default working-set methodology after that
   contract is fixed.** The current genuine bank is a valid negative result, but
   its entire316-page allocation lies within one512-page way domain, far from
   the paper's 38 MB/GPU FIR footprint. Declare useful computation, partitioning,
   allocation and input before tracing; do not pad or relocate from future
   demand to separate ways. Acceptance: one bounded original-ISA profile,
   CPU/output/identity parity, actual representative streams and matched controls,
   with zero-action/negative outcomes allowed. No workload search starts here.
3. **Then address only demonstrated translation/fault/control timing gaps needed
   for paper claims.** Private mappings, source-preserving LL misses, native
   fault/IRQ delivery and independently measured CPU service need their own
   interface and regressions. A new L3/GMMU, maintenance period or arbitrary
   interrupt delay is not established as an accuracy repair by these data.

No further migration-synchronization architecture is indicated by this utility
investigation. Global remains default; early and page-selective modes stay opt-in.
No benchmark rerun, policy tuning, eight-GPU work or next implementation phase
is started. **Stop after P10L.**
