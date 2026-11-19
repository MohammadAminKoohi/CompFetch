# P10P — Critical path, native queueing and cost fidelity

**In progress.** P10O is checkpointed as `4e616f8fbbba058b1746f42cda27abf9b1b319d1`.
Its 328 content hashes, 330 intended review paths, acceptance inventory and source/
executable seal were reviewed, followed by fresh focused driver, active, pipeline,
trace, real-kernel admission and native-endpoint checks. No historical performance
run was repeated. Bulk captures and the unrelated `RAW_EVIDENCE.md` deletion remain
excluded. P10O results below are historical measurements, never P10P samples.

## Original contract and investigation boundary

The paper's Equation 2 uses average remote-access latency and total migration
latency. Section VI reports approximately 200 remote accesses per migration in
its architecture. Neither that ratio nor the paper's hardware is reproduced by
setting this simulator's two numerical costs. The existing 370/4,648 ns inputs
are explicitly bounded Tier-1 diagnostics from P2/P8P, rather than a universal
four-GPU or loaded-service calibration. They remain unchanged.

PPC remains the only proposal/waiting authority; MigrationEpochs remains the
only physical ownership/copy authority. A genuine native result, not elapsed
host time or a timer, confirms a proposal. Native page isolation, exact old-source
retirement, real 64-chunk copying, acknowledged 4,096 destination bytes, requester
mapping and checked frame release remain prerequisites. The investigation does
not introduce concurrent physical migrations, future-aware ordering, another
scheduler, revised MMP/MMAT/PPC, hardware changes or terminal filtering of unused
predictions. Phase 3 remains PARTIAL.

## Exhaustive historical prediction-to-copy audit

`results/libra/p10p/migration-timelines.json` joins every completed migration in
all ten P10O active measurements to the original action, prediction event/CU,
PID, birth, mapping version, destination, queue predecessors, native epoch and
actual first/last original logical demand. Accepted runs contain no logical
replay, allocation reuse or repeated migration; the P8S birth/lifetime population
therefore remains the original declared page lifetime. Offline demand information
never enters an online decision.

The primary classes are exclusive and use the first destination demand:

| First point at which timeliness is lost | GPU-page speculative | Tier-1 speculative |
| --- | ---: | ---: |
| A: at or before prediction | 79 | 124 |
| B1: after prediction, before actual PPC queue admission | 7 | 6 |
| B2: during executor queue waiting | 41 | 31 |
| C: after issue, during native service | 2 | 1 |
| D: timely completion | 0 | 0 |
| E: no destination demand | 0 | 0 |
| Total | 129 | 162 |

GPU-page A includes 78 strictly earlier demands and one simultaneous demand.
All 129 selected pages have some later destination demand after prediction;
this does not imply demand after copying. Forty have qualifying post-completion
uses: 10 from A, 28 from B2 and two from C. The other 89 complete after their
useful destination opportunity. No unknown-evidence deferral is relabeled as a
completed migration: F belongs to the proposal population, not this completed
physical population. All unused completed copies stay in the accuracy denominator.

The complete learning/report chain is retained in
`speculative-learning-and-estimate-chain.json`. Every learning receipt first joins
its same-event monitor token; recorded full signed VPN deltas recover the actual
learning address. This read-only identity reconstruction is independently checked
against all1,582/1,583 genuine L2-TLB vector misses in the full Tier1/GPU pilots.
It does not generate predictions. All129 GPU-page speculative actions have both
original native registrations and source/requester report proofs. Latest same-CU
way learning precedes prediction by7–1,946ns (median494ns); requester evidence is
already available25–252,346ns earlier (median4,752ns), and owner evidence3,326–249,323ns
earlier (median6,992ns). Missing report delivery therefore does not explain this
completed speculative population. Unknown estimates in other PPC requests remain
legitimate deferrals and outside its completed-prefetch denominator.

GPU-page prediction lead time has median -166 ns, p90 312 ns and maximum
237,621 ns. Every B2 action has only 11–360 ns of original lead (median 207 ns);
the two C actions have 331/380 ns. Even eliminating their executor wait does
not demonstrate that the unchanged real isolation/copy protocol could finish
within that lead. A cannot become timely by improving native speed. These
classes are not a claim that all 40 eventually used copies could become timely.

Three B1 actions have long original lead but are resumed late behind an older
mapping of the same page. The exact chains are retained in
`long-lead-deferred-chains.json`: P10O run3/VPN381 map `ppc-212` queues at65,027ns,
issues at657,386ns and confirms at657,389ns; original waiting prediction resumes
as `ppc-631` at657,390ns, then migration issues817,255ns. Run5/VPN494 and511 have
analogous chains. These are genuine preserved PPC waiting identities, rather
than newly fabricated predictions. Independent mapping completion is relevant,
but most of the earlier global FIFO occupancy is physical migration.

GPU-page speculative queue waiting has median317,709ns/p90 739,190ns/max773,770ns.
The per-action decomposition reconciles actual preceding intervals and gaps:
median earlier migration occupancy is316,751ns; median mapping occupancy is
1,021ns. These medians are separate distributions, not additive critical-path
costs. Required migration serialization dominates. Native pre-copy service has
median8,850ns, copy4,906ns, and commit/retire/release151ns under this load.

## Exact historical complete-workload boundary attribution

The actual runs supplying the P10O visibility and GPU-page medians yield:

| Disjoint elapsed interval | Visibility ns | GPU-page ns | Active minus visibility ns |
| --- | ---: | ---: | ---: |
| Initialization | 43,339 | 43,339 | 0 |
| Kernel command union | 754,534 | 752,976 | -1,558 |
| Inter-kernel gaps | 3 | 3 | 0 |
| Last kernel to first output control | 3 | 63,286 | +63,283 |
| Output control to complete termination | 137,792 | 127,417 | -10,375 |
| Complete | 935,671 | 987,021 | +51,350 |

The 63,286ns active tail partitions into28,700ns initiating migrations,
27,507ns speculative migrations,6,307ns mappings,231ns rejected native attempts
and541ns executor/other gaps. These intervals are nonoverlapping in P10O's
serial executor. They account for the measured boundary gap; within-kernel
warp dependencies and the reasons for all ordinary-output differences remain
unresolved. Kernel command lifetime includes dispatch, memory and control waits;
it is not CU busy utilization. Native service that overlaps kernels is a separate
axis and is never added as exposed application stall.

Final quiescence completes real already-proposed work. Removing it, discarding
accepted requests or cancelling predictions using knowledge that no later GPU
consumer exists would change the evaluation contract. No such change is made.

## Ranked causal bottlenecks and remaining fidelity

| Rank | Measured cause | Classification and relevance | Correction / risk / acceptance |
| --- | --- | --- | --- |
| 1 | First-touch clustering and short prediction lead:79/129 selected copies have no positive first-demand lead;41 queue-late copies have11–360ns lead. | Workload/predictor opportunity, not a demonstrated lost-event defect. Affects timely coverage and usefulness. | No MMP/threshold/stride change. A future original working set must establish a real page-arrival stream before any performance cohort. |
| 2 | Serialized physical backlog: median316,751ns of earlier migration occupancy per speculative request;56,207ns of physical service in the representative post-kernel tail. | Existing one-epoch native architecture plus real original decisions. Dominates incremental elapsed tail. Queue wait is not itself an application stall while remote demands continue. | Concurrent physical migration or action priority would require separate architecture/policy work; neither is introduced. Preserve every required source/copy ACK. |
| 3 | One executor completion dependency also blocks independent PTE services already supported by native MMU. | Demonstrated avoidable execution dependency. Representative mapping-only tail6,307ns; genuine services and Ready responses distinguished. | Correct bounded native-ready admission and per-ID completion. Verify out-of-order responses, source lifetimes, replay and real ISA; actual application effect measured separately. |
| 4 | Fixed370/4,648ns diagnostics differ from route/load/protocol service and exposed MLP. | Explicit model approximation. Affects PPC economics but is not a units bug or evidence that a loaded RTT is additive savings. | Preserve baseline. Independently define operation boundaries and averaging before a separate calibrated profile; never tune against future FIR use. |
| 5 | Initialization43,339ns and ordinary output137,792ns in visibility median. | Real common runtime/application work; no new demonstrated redundant ACK or coherence transition. Does not explain the positive native tail. | Preserve DMA/cache ordering and CPU verification; a different lifecycle requires its own proof. |
| 6 | Shared MMU/two-level TLB, visibility triggers and untimed counter/runtime callbacks. | Declared Phase3 structural approximations. The current correction does not establish paper-equivalent faults, GMMUs or CPU management timing. | No arbitrary interrupt latency or broad GMMU project. Establish an actual event/provenance discrepancy before changing the learning population. |

An additional read-only join of all five sealed visibility runs finds **64 eligible
input pages per consumer kernel, across all64 issuing CUs**, in40 consumer-kernel
instances. First-page to last-new-page first-demand spread is766–795ns (median784ns).
First input demand occurs2,159ns after the kernel command; all64 pages have their
first demand by at most2,958ns after the command. Reuse continues for231,690–472,073ns
from first input demand. This is actual request timing, not an occupancy inference
from launch dimensions. Two MMAT ways across the full1,084-page allocation do
not imply a long sequence of future first touches within an individual input.

This supports two separate limits: first-demand lead is generally shorter than
real native service, while later reuse could still be useful if admitted in time.
It does not rule out prior-phase predictions: the three long-lead deferred cases
remain in the audit. It also does not justify hypothetical runtime savings from
subtracting queue or copy time. No new workload or input search is performed.

## Demonstrated correction: independent native mapping completion

`MMU.parsePageAction` already correlates actions by original request ID.
`DemandVisibility.Tick` advances independent timed services together; `Next`
checks the actual current birth/version and grant lifetime. Its existing bounded
service and response queues enforce backpressure. Only physical migration uses
the single native epoch. The executor nevertheless held every later action
until one global `current` request completed, including unrelated PTE services.
This is an execution dependency, not an original PPC decision rule.

The failing-first `TestP10PIndependentNativeMappingsShareServiceWindow` uses the
original MMP/estimator/PPC and real MMU ports/services. It observes the second
mapping issued at37ns after the first confirms at36ns. The controlled predictor
stimuli are explicitly test-only; application runs use genuine ISA observations.

The correction is confined to the existing active executor plus the sample's
explicit compatibility option:

- Keep the existing proposal queue, original per-page pending order and all
  provenance checks. The original PPC state machine blocks on a pending action
  for the same page; it imposes no cross-page completion requirement.
- Permit at most16 original in-flight operations, bounded by the existing native
  control port/response capacity. Independent mapping services may overlap the one physical action.
- Keep FIFO within mappings and within physical migrations. While one physical
  action is outstanding, the first queued mapping may pass queued migrations
  that the native controller cannot yet admit. When that resource becomes free,
  the original queue head is considered first. A physical action need not wait
  for unrelated PTE ACKs. Same-page overlap fails closed; no second physical
  action issues before the previous original native outcome.
- Correlate admissions and responses across the bounded in-flight ledger by
  original request and decision IDs. Wrong/duplicate ACKs cannot advance it.
- Preserve every native binding/outcome proof and hold observed-page identity for
  all in-flight operations, rather than only one. A missing ACK remains incomplete.
- Resume eligible original PPC waiters on their page's real outcome, without
  waiting for unrelated actions to become globally idle. No new prediction event
  is generated.

A second failing-first native case uses the original policy to queue migrationA,
migrationB and mappingC for distinct pages. Prefix-only admission lets C complete
at4,950ns, after A's4,911ns Finish, despite the existing independent MMU service.
The completed correction removes that head-of-line dependency. Tests verify both
A/B physical copies, their original order and nonoverlap, exact4096-byte images
and source release, with C completing before A Finish. A reverse-order test also
verifies that an earlier independent map does not block an available physical
resource. No extra controller, priority heuristic, action ranking or queue is added.

`-serial-actions=true` retains the P10O execution restriction for same-executable
comparison. Global migration remains the default native synchronization mode;
page-selective, GPU-page counters and no-retention remain opt-in profiles.

Focused tests additionally exercise24 independent mappings against the16-entry
bound, serial compatibility, wrong/duplicate/missing responses, original PPC
waiting/cancellation/lifetimes and a real4KiB copy with an independent mapping
completing before native Finish. The latter verifies the copied bytes through
actual H2D/D2H, correct selected owner, checked source release and per-GPU capacity.
Repeated focused races pass. A prototype readiness hook allocated/scanned the
unchanged waiting population on every unrelated engine event under native
backpressure. A second failing-first test measures four allocations per readiness
check. The final hook uses the known native blocker directly; real response
delivery wakes the existing Tick, which still resumes page-local waiters while
other work remains active. Zero-allocation readiness,24 exact waiter dispositions
and resumption before unrelated copy completion are tested. This is host wall-time
bookkeeping, not a modeled application-speedup mechanism. Two complete prototype
pilots and one explicitly incomplete aborted pilot are retained under
`development/first-mapping-window/` and excluded from the final cohort. No cache, TLB, RDMA, DRAM, PMC, source certificate or
allocator production logic changes.

The first complete regression gate additionally exposed a fail-closed bookkeeping
error in this admission change. The original `moving_page` guard deliberately
mutates a map wire request to a migration at Send; native correctly rejects it,
but removing the queued operation by its mutable wire kind left the map count
nonzero. The preserved failing-first original regression now removes the slot
using its immutable admitted PPC decision. No guard or assertion is weakened.
`development/pre-send-kind-bookkeeping/` preserves all three otherwise-correct
pilots, both exact replays and the failed full-suite gate; none is an accepted
final-executable performance sample. The final source/executable is resealed and
all pilots, suites, races and measurements run against that source. This is a
bookkeeping correction within the first admission change, not a third mechanism.

## Second correction: per-request PTE admission lifetime

A complete development pilot with concurrent native-ready admission exposed six
`stale_pending_proactive_mapping` failures that were not stale requests. Each
policy action was admitted with the current version2 after an actual migration
finished, but joined an earlier ordinary-demand service whose saved proof still
named version1. For example, VPN482's migration `ppc-160` completes474,556ns;
valid version2 mapping `ppc-647` queues474,559ns, issues474,560ns and is incorrectly
rejected474,591ns. `pilot-stale-mapping-lifetimes.json` preserves all six actual
births, versions, IDs and authoritative epoch transitions. That development
executable and its three pilots are retained under `development/pre-waiter-lifetime/`
and excluded from all accepted timing samples.

The first incorrect transition is in `DemandVisibility.Next`: a shared service's
original proof was used to judge every later policy waiter. Sharing the real
service does not make a newly admitted policy request part of the older request's
allocation/mapping lifetime. Conversely, an old policy request must not be
silently upgraded after ownership changes.

`visibilityPending` now retains each original request with an immutable admission
proof for proactive waiters. A joining policy request snapshots the existing
authoritative token and completed-epoch/cold-registration proof; `Next` validates
that particular token against the current binding. Ordinary demand bridging
retains its original behavior. Service ID, native latency, pending remaining
cycles, response admission and generation checks are unchanged. No new service,
owner registry, response, timestamp or successful grant is fabricated.

The failing-first unit reproducer and real four-GPU native fixture both reject
a valid post-copy version2 mapping on the original source path. The final tests
verify mixed generations sharing one32-cycle timed service: the old policy
version1 still rejects, current version2 succeeds, ordinary demand retains its
valid migration bridge, duplicate requests complete once, and the join does not
increment genuinely-new proactive-service counters. The original stale-grant
regression remains unchanged.

The native fixture uses real CU/ROB/AT/TLB/MMU requests and an actual64-chunk
4KiB copy. An original GPU3 demand remains pending through source1→destination2
movement; the new policy requester3 receives the current mapping, both control
responses retain exact original IDs, source retirement/release completes, and
every destination byte is independently checked. A second fixture exercises the
actual coordinated post-copy requester grant when requester3 differs from
selected destination2. Repeated VM and native races pass. This correction changes
request-proof attribution only; physical-send fences, page isolation, copying,
source certificates, cache/TLB invalidation and allocator authority are intact.

The final same-executable serial-versus-native-ready comparison isolates the
executor admission restriction with this safety correction present in both.
Historical/development before-fix samples are not pooled into that cohort. There
is no opt-in switch that reenables the demonstrated incorrect proof attribution.
These are the phase's two coherent production corrections; no third architecture
or algorithm change is introduced.

## Production and regression inventory

| Path | Purpose |
| --- | --- |
| `mgpusim/research/libra/active/executor.go` | Existing native-ready admission, bounded exact-ID in-flight correlation and page-local outcome/resumption. |
| `mgpusim/samples/libra-performance/main.go` | Explicit `-serial-actions` compatibility configuration and recorded mode identity. |
| `akita/mem/vm/demandvisibility.go` | Immutable per-proactive-waiter admission identity within the existing shared timed service. |
| `mgpusim/research/libra/active/mapping_window_test.go` | Failing-first independent services, real copy/ordering, native backpressure, wrong/duplicate/missing ACK and original waiting populations. |
| `akita/mem/vm/unified_visibility_test.go` | Appended mixed-generation/time/duplicate cases; original stale policy test preserved. |
| `mgpusim/research/libra/pte_join_lifetime_test.go` | Real four-GPU pending-demand/copy/current-grant cases, including requester3/destination2. |
| `mgpusim/research/libra/native_cost_p10p_test.go` | Independent measured CU-memory service across all directed GPU routes and both memory profiles. |

`changed-source-inventory.json` verifies that these are the only seven changed
Go/module files relative to sealed P10O. Every other frozen Go/module hash is
identical, including all original algorithm code and native physical authorities.
The final seal includes1,035 Go/module files and the original ISA assets. P10P
source remains reviewable in the working tree; only the requested P10O checkpoint
was committed.

## Independent hardware-cost measurements

`TestP10PIndependentNativeServiceCosts` uses real CU/ROB/AT/TLB/cache/RDMA/DRAM
requests, cold native owner allocation and actual DMA initialization, all twelve
directed GPU pairs, distinct lines, repeated lines and concurrent requests under
both memory profiles. Original request IDs, actual data responses and exactly-once
ACK checks are retained. The canonical clean/dirty repeated selective-movement
fixtures independently verify isolation, copying, source release and overlap.

For owner GPU1, warm distinct-line CU service is68ns local,331ns from GPU2 and
907ns from GPUs3/4. R9 repeated remote lines hit in74ns; no-retention repeated
remote lines still incur331/907ns. The uniform twelve-pair mean is about725ns.
This is not the measured workload's traffic-weighted mean or exposed stall cost.
The per-requester distinct-line rows retain the real prior owner-L2 history: later
requesters can see home-cache lines filled by earlier requesters. They are not
presented as uniformly cold DRAM accesses. Owner1 local68ns is measured before
those remote requests; the across-owner local mean38ns includes warm home-cache
service. First translation/visibility and loaded service are separate rows.

The independent clean/dirty selective control round trips (MMU migration send
to returned driver response) are3,623–4,022ns; actual copy command to full ACK
is1,124–1,712ns. Native admission/reservation precedes that control boundary.
The traces and native tests preserve all three1→2→3→1 moves and actual unrelated
CU progress; the smaller copy-only interval is not a replacement for total cost.

No units or source/destination correlation error is demonstrated. The fixed
370/4,648 values do not represent every present native route/load/protocol; their
original bounded provenance already says so. Replacing per-access cost with a
loaded round trip would multiply overlapping queueing by every historical count.
The independent data does not justify that substitution. No target-fitted or
per-prediction calibration is introduced. Original Equation2 and costs remain
visible as a fidelity limitation, rather than silently retuned.

## Frozen evaluation and outstanding final gate

The final source/executable is sealed in `results/libra/p10p/freeze.json`:
`c6393877c48a6aae8c4e5414ef8acdfd89bf32e7f37d8cf7d5614b00c2b0a8f8`.
The predeclared comparison is visibility, GPU-page selective LIBRA with serial
actions, and GPU-page selective LIBRA with independent mapping completion.
Every mode uses the same original65,536-value16-tap bank,12 kernels,786,432 CPU
outputs,1,916,928 logical roots, cold placement and no-retention memory semantics.
Threshold4, maintenance0,370/4,648ns costs,4GiB/GPU and original network/DRAM remain.
Correctness pilots precede five sequential fresh repetitions per configuration.
Historical P10O timings will not be pooled with those measurements.

All15 same-executable matched measurements and their scoring/native identity audits
have completed. Both complete Go suites,34 regression commands, two exact seven-check
replays and four original application controls pass. Final aggregate presentation,
figures, remaining-bottleneck synthesis and acceptance narrative are pending. No
new speedup claim is made by this implementation checkpoint.
