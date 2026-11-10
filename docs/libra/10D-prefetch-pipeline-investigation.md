# P10D active prefetch lifecycle investigation

**PASS — permanent integration repair.** P10D connects the existing PPC FIFO to actual native outcomes. It does not
change MMP/MMAT learning, access-count sampling, Equation 2, costs, thresholds,
maintenance cadence, placement or hardware. All eligible active waiters receive
a disposition, real GPU outputs and native identities pass, and the final full
suites and exact replays pass. No reliable prefetch-attributable speedup is demonstrated.

## Entry review and checkpoint

Entry branch LIBRA at `6f81cb391ff2613aff17f5b22be33ff1c68d869c`.
The 25-file P10C review inventory, complete source hashes, 12 pilots, 60 measurements,
full-suite/race outcomes and 9 exact replays were checked without rerunning the
historical cohort. Fresh P10C driver/regular/buddy/application tests and clean/
dirty native repeated movement passed. The 27 reviewed P10C files, including its
review/checkpoint manifests, were committed as
**`82343c376faa6c1e67d51c58a822409f16e11ed9`**. Bulk traces, binaries, archives,
unrelated user files and the pre-existing RAW_EVIDENCE.md deletion were excluded.
P10A/P10B/P10C datasets remain at their original paths. P10D is uncommitted.

## The actual deferred contract

`ppc.Coordinator.SubmitPrediction` consumes the original MMP prediction once.
It updates the per-GPU estimate table under the existing last-report rule and
creates a Request retaining Event(GPU/CU/PID/request/sequence/time/initiating VPN),
page(PID,VPN), trigger kind, speculative role and the originally reported count.
Exact duplicate predictions are deduplicated before queueing. A request behind
`record.Pending` receives `Defer/pending_action` and enters the **PPC's FIFO**.
Other unknown-owner/count/cost deferrals are not pending-action waiters.

`Resolve` requires the exact decision/page/from/to and a real terminal result.
It releases reservations, records successful mappings or ownership, clears the
pending action and reports how many waiters remain. It deliberately does not
execute or reevaluate them. `Resume(page,cause)` is the explicit next step once
Pending is nil. It consumes FIFO entries using **current** owner, mappings,
recency, capacity and per-GPU estimates. It never reapplies Request.Reported.
It stops at a new action proposal. No-op, reject and still-unknown decisions
consume their waiting entry once; a new prediction/evidence event, rather than
an arbitrary retry timer, is needed to initiate subsequent policy work.

This contract is specified by the existing P5/P6 component APIs. The original
paper specifies the PPC table, cost comparison and maintenance, not a Go Resume
API or its simulator callback placement. Pending-action serialization and its
explicit outcome/resume protocol are this implementation's native integration.

Before P10D, the executor retained full handoffs only for executable actions,
logged Defer and discarded its handoff. Completion called Connection.Outcome;
neither success, safe rejection nor queued cancellation called Resume. The
separate analytical replay engine and explicit tests used Resume, but they did
not provide an equivalent active caller. This is a disconnected lifecycle,
not an MMP prediction or cost-equation defect.

### Exhaustive 106-identity review

`historical- 106-waiters.json` records every original event/request/GPU/CU/PID/VPN,
prediction hash, native birth/version, blocker decision/native ID and completion.
All 106 are non-invalidated requests behind **completed mapping actions**, with
no pending native operation or remaining PPC pending action. Allocation birth
and version remain valid. 87 requesters already have a logical confirmed mapping
at the end; 19 are different requesters lacking that receipt. The 87 are not
assumed to be unconditional no-ops: current evidence can still be unknown.
All 106 require reevaluation or explicit retirement. None has either in the old
capture. They are valid but incorrectly stranded, not stale allocations or
waiters legitimately held behind an unfinished migration.

Shadow proposals and migration-only mode's explicitly withheld mapping actions
are different populations. Those actions were intentionally never executed;
no terminal availability event exists. P10D preserves that declared diagnostic
mask and does not manufacture success or invoke Resume while Pending is set.
Its retained logical state must not be presented as a completed active action.

## Permanent production correction

The existing executor retains only the original frozen handoff and observed
native allocation/mapping identity for pending-action requests. This bounded
provenance dictionary is not a policy queue: PPC.Waiting remains the sole FIFO
and decision authority. No count, destination or ownership is reconstructed.

After a real outcome or an observed cancellation/reset, the existing executor
Tick finds PPC pages whose pending condition has cleared. Connection.Resume
calls the original PPC method and records its decisions at the actual current
causal boundary. Each result is joined to its retained original request and
handoff. Native actions go through the same admission function and existing
FIFO used by initial proposals. No new prediction is emitted. Reset-discarded
identities explicitly retire their provenance. Unknown evidence receives one
safe Defer disposition; it is not endlessly requeued. Existing independent
queued actions keep their order. Read-only HasPending avoids deep-cloning entire
PPC FIFOs on every host observation, especially in unexecuted diagnostic modes.

Resumption is deferred to the existing component tick after callbacks, outside
collector/component locks. It is not a recursive completion callback. Real host
admission/cancellation between engine runs can wake existing work once through
RunChecked; Check rejects eligible waiters left undisposed at quiescence. There
is no periodic polling or fixed-delay retry. Existing finite observation/action
bounds remain enforced.

Allocation birth is frozen at deferral. A changed mapping version is accepted
only along the existing authority's completed migration history for the same
PID/VPN/birth. The currently observed binding must also equal the driver's
binding. A fresh lookup cannot authorize an old allocation after ABA. The native
request retains original requester/CU/prediction/event IDs while its source,
selected destination and expected mapping describe the current authorized action.
Original and currently used estimate provenance remain separate. The executor
checks the actual requester estimate's monitor receipt from the PPC snapshot,
not an obsolete original monitor merely because it appears in the old handoff.
The existing PPC's per-GPU last-report rule is preserved; no other GPU's count
is borrowed and no future access is an online input. This CPU-side table is
indexed by page and GPU, not by CU: its current estimate may carry a different
CU's original report on that same GPU. That is the pre-existing coordinator
contract, not a new cross-CU counter source. Original per-CU MMAT estimates and
the original prediction are never backfilled. The separate requester-proof
receipt exposes exactly which CU/monitor/generation the current decision used.

### Count retirement versus an outstanding native request

A second demonstrated defect concerns PTE actions. Previously only migrations
held PhysicalRequest. A monitor retiring during an admitted PTE operation could
cancel its PPC proposal, after which a valid native grant produced an unmatched
outcome. An additional test exposed the earlier control-link window: after send
but before MMU admission, cancellation could orphan a request already in transit.

The existing RecordPhysicalAdmission guard now supports PTEs as well as
migrations. The executor fences the exact proposal when the native control link
successfully accepts its request, and records actual endpoint admission
separately. Backpressure that rejects send does not acquire this fence. The
field means an outstanding native request, not completed data admission or
successful prefetch. Counts may retire, but the issued request must receive its
real rejection/completion. A source-issued control message is not silently
withdrawn. All byte-copy, mapping, retirement/release, requester-grant and receipt
checks remain mandatory before PPC success. General post-control cancellation
or recovery remains unsupported.

An existing malformed-wire regression also caught a mistake in the initial
fence call: it used the mutable outgoing request's destination. The fence now
uses the original PPC decision's source/destination. The native endpoint still
rejects the malformed request through its original guard. The failed full-suite
log is preserved as `accepted-mgpusim-all.log`; the test was not weakened.

Both source-link and endpoint boundaries are captured in ordered pipeline audit
inputs. The existing replay adapter applies those inputs, outcomes and resumes
in captured order after their original P3 cursor, including equal timestamps.
It calls the same PPC/Connection APIs and issues no physical work. The root
native replay fixture receives the same extension, retaining its entire audit,
MMAT, estimator, counter, binding and PPC comparisons.

## Tests and source scope

The initial source-level tests reproduce 2 waiters remaining after successful
maps, native pre-control rejection and safe cancellation. The original logs are
`failing-first.log`. `admitted-map-failing-first.log` reproduces cancellation of
an already-admitted map. `transport-window-failing-first.log` reproduces the
remaining source-send→endpoint window, with the endpoint-only case passing.
No outstanding request was deleted, no response was ignored to create success,
and no migration barrier was weakened.

Controlled tests use explicitly synthetic local samples/triggers only to isolate
the original MMP/estimator/PPC and actual MMU/native queues. They are not genuine
workload prediction/performance evidence. The new native migration test instead
uses real CU requests and the existing controlled trigger fixture: a third GPU
holds/requests the page while GPU 1→GPU 2 copies 4096 bytes, then receives its
original requested mapping with owner/destinationGPU 2 and mapping version 2.
Later local/remote reads verify data. Four-participant native synchronization,
retirement and release remain required. Existing selected non-requester
**migration** tests and clean/dirty repeated native movement also remain intact.

Focused coverage includes same-requester deduplication, multiple FIFO requesters,
independent pages, pending-preserving maintenance, cancelled/failed actions,
process reset, changed native mappings, same VPN in another PID and allocation,
monitor retirement before/after endpoint admission, and one-disposition unknown
counts. Re-running an idle unknown case changes no PPC state and schedules no
retry loop. Five-repeat race checks cover the transport-fenced path; the final
original-decision identity correction passes five normal repetitions and a
fresh focused race run (`wire-identity-final-five.log`, `wire-identity-race.log`).

Early fixture mistakes are retained and distinguished: out-of-event unit input
initially had no service wake, cancellation advanced a controlled cause without
its observer cursor, a third-GPU fixture initially lacked the actual learned
+1 stride, and a test decoder tried to unmarshal sim.Port interfaces. They are
not counted as production defects. The earlier correctness/pilot/cohort attempt
is preserved under `pre-transport-*`; its source-integrity check stopped the
comparison after source changed. None of those times is reused in final results.

Production changes: `active/executor.go`, new `active/deferred.go`,
`pipeline/pipeline.go`, `ppc/coordinator.go` (read-only readiness) and
`ppc/lifecycle.go` (outstanding-action fence). Existing `results/libra/p08v/replay.go`
and the native test replay adapter gain ordered explicit lifecycle inputs.
No MMU, driver, allocator, cache, TLB, PMC, MMP/MMAT or estimator implementation,
hardware constant, scheduling algorithm or PPC Equation 2 branch is changed.

## Maintenance and modeled limitations

The paper right-shifts PPC counts, clears recent-migration and recent-use state,
and reclaims inactive table entries during periodic maintenance. It does not
supply an exact period. Existing PPCMaintenance and Maintenance entry points,
unknown preservation, source monitoring generations, bounded counters and
Triggered Table maintenance retain their established meanings. The controlled
FIFO test invokes explicit maintenance while an action is pending; native P9J
repeated-decision/replay tests cover ownership change followed by established
maintenance and a later decision. Real experiments keep maintenance disabled.
No cadence is introduced to force repeated movement.

All callbacks and PPC/resume calculations remain untimed host bookkeeping;
actual native mappings/copies and executor clock events retain their existing
simulation timing. These runs do not model authentic NVIDIA interrupt delivery
or CPU-runtime processing costs. General recovery, asynchronous/page-scoped AT
fencing and full-aperture routing remain separately blocked. Historical Phase3
remains PARTIAL. None is made complete by the passing ordinary Go suites.

## Genuine four-GPU Transpose results

The fixed profile is the original distributed-unified Transpose at width 512:
four original ISA kernels, 65, 536 verified output values per GPU, 262, 144 total,
36, 864 exactly-once logical requests, and 8, 192 useful vector requests per GPU.
All six modes have identical full initial mappings, useful vector-request
multisets and output SHA256. Default4 GiB/GPU, network, 4 KiB pages, threshold 4,
370 ns/4648 ns costs and maintenance 0 remain unchanged. Initial data occupies
512 KiB/GPU, plus 48 KiB of auxiliary allocations on GPU 4; capacity is not limiting.

The representative combined evaluation (`512-1-count-combined`) records:

| Quantity | Result |
|---|---:|
| Genuine visibility faults / predictions |710 /701|
| Known / unknown original initiating estimates |258 /443|
| Unique candidate lifetime accuracy |690/779 =88.58%|
| Candidate-instance accuracy |1976/2463 =80.23%|
| PPC evaluations, including 109 resumption evaluations |3273|
| Requester-unknown / source-unknown deferrals |2000 /828|
| Original pending-action deferrals, subsequently resumed |109|
| Owner-dominant / below-cost mapping proposals |102 /79|
| Already-local / confirmed-remote-mapping no-ops |20 /135|
| Confirmed native maps |181|
| Genuinely new services / Ready acknowledgments / demand joins |67 /77 /37|
| Completed speculative new PTE accuracy |67/67|
| Timely new PTE services |0/67|
| LIBRA migration proposals / copies / bytes / source releases |0 /0 /0 /0|
| Completed speculative data accuracy |N/A (0/0)|
| Timely local-data page / access coverage |0/768 /0/12288|

These are separate populations. Ready acknowledgments and joins are not new
prefetch services. Confirmed remote PTEs are not resident local data. Coverage
uses eligible unified remote-data lifetimes/accesses from visibility-only;
six stationary auxiliary lifetimes are excluded and separately retained in
`measurements.json`. Every unused completed prefetch remains in its denominator.

All 109 retained identities are joined to their original prediction and completed
blocker receipt: 108 become confirmed-mapping no-ops, one safely defers for unknown
requester evidence, and none remains waiting. Across five combined runs,
**1028/1028** waiters receive dispositions: 923 no-ops, 82 unknown deferrals and 23
new legitimate mapping proposals. PTE-only resolves 1016/1016, including 28 new
mapping proposals. Native outcomes confirm these actions without generating a
new prediction event. All 2044 resumptions pass original-provenance, blocker and
terminal-outcome checks across ten active samples (`all-resumption-review.json`).
All active PTE/combined samples end with Pending=Waiting=0.
The explicitly withheld shadow/migration-only populations are exhaustively
checked separately: every remaining waiter still has a pending, unexecuted
blocking action; none is an eligible orphan (`diagnostic-pending-review.json`).

Across five combined runs, new-service PTE accuracy is 630/630, with 0 timely
services. PTE-only is **621/622**, including one unused completed service in run 5;
it also has 0 timely services. Data accuracy remains N/A and local-data coverage
remains 0. This repair provides eventual disposition, not an accuracy or coverage
improvement by definition. Prediction/population counts vary across independent
processes and changed native ordering; old executable samples are not pooled or
used as a paired before/after estimate.

### Why no migration, and why late PTEs

The exhausted representative decision categories above account for all 3273
evaluations. Signed computed benefits are 0 or 1480 ns; the largest positive
benefit is 370×(8−4)=1480 ns, below 4648 ns. Equation 2 requires a strictly greater
benefit. Unknown evidence remains unknown; neither capacity, native eligibility,
rejection nor an outstanding action explains the zero migration proposals.
There are no recent-migration decisions in this stream because no page moved.
The application performs distributed input reads and remote output writes;
its causal MMAT-way estimates do not justify physical movement under the fixed
model. These are historical way estimates, not proven future accesses to each
predicted VPN. No future-page oracle is used online.

`lifecycle-and-timeliness.json` retains every resumed identity and all 67 new PTE
timelines, including monitor creation/binding, earliest eligible local observation,
first known count report, original prediction, PPC decision, queue/send,
native admission/completion, confirmation and original/later demands.
For these 67 services, the count monitor used by the decision was already known
before first demand, but **no prediction for that requester/page preceded first
demand**. The actual service predictions arrive 391–3642 ns after first demand
(median 1393 ns). Their PPC decisions occur at the prediction timestamp; the
native service takes 32 ns. Deferred requests in this stream resume 31–203 ns after
retention (median 44 ns), but none supplies these 67 new services. Thus those late
services are not delayed by missing resumption or CPU decision scheduling.
Selective learning/trigger delivery and the application's access order remain
the relevant modeled constraints. A later demand can still use a late mapping.
The remaining Ready acknowledgments expose logical PPC-ledger versus native
demand-created visibility state; they are not counted as additional services.

### Complete simulated times

All accepted runs use executable SHA256
`f90d38d73262f683b859d142494cc257a3d93573d0a51ffc15b00d8f8aea1517`.
`source-freeze.json` seals 951 Go files; the correctness executable is byte-identical
to the evaluation executable. Six pilots precede 30 fresh sequential measurements.
The boundary includes initialization, kernels, synchronization and final output
delivery. For example, representative combined initialization ends at 10739 ns,
kernel span is 28128 ns, and complete time is 56549 ns; the shorter span is not used
as the performance denominator. All times below are ns:

| Mode | Five raw complete times | Min | Median | Max |
|---|---|---:|---:|---:|
| Stock OFF |1484217, 1480675, 1480675, 1485699, 1475735|1475735|1480675|1485699|
| Visibility-only |56568, 56513, 56533, 56695, 56470|56470|56533|56695|
| Shadow |56361, 56695, 56513, 56508, 56498|56361|56508|56695|
| PTE-only |56494, 56509, 56494, 56668, 56428|56428|56494|56668|
| Migration-only diagnostic mask |56311, 56638, 56513, 56551, 56606|56311|56551|56638|
| Combined |56549, 56404, 56440, 56494, 56661|56404|56494|56661|

Combined versus visibility has a 39 ns difference of medians. Paired repetition
gains are **19, 109, 93, 201, −191 ns**, spanning a slowdown. Combined's 257 ns and
visibility's 225 ns ranges exceed that median difference. PTE-only paired gains
are 74, 4, 39, 27, 42 ns, also below observed variation. Shadow produces similarly
small differences without physical prefetches. **No reliable LIBRA-attributable
speedup is established.** These are descriptive five-trial distributions, not
a confidence interval or a claim about a perfectly deterministic simulator.

Visibility and every LIBRA mode retain 12456 RDMA requests, 797184 payload bytes,
2391552 RDMA wire bytes and zero PMC traffic. Stock's representative run performs
256 reactive 4 KiB copies (1048576 bytes), 55166 RDMA requests, and retains its old
source frames under the original stock policy. The approximately 26.2× apparent
stock-relative difference therefore reflects demand-management semantics already
present in visibility-only, not LIBRA data prefetching. The stock ledger verifies
its actual copy timestamps and capacity; overlapping latencies are not summed
as application savings.

## Genuine FIR physical-migration control

The unchanged four-GPU independent-pair FIR profile uses original ISA and no
synthetic trigger/count/decision. It verifies 193564 logical completions and all
CPU-reference outputs. All 68 proposals are accounted for:62 complete, four are
safely rejected and two cancel before issue. The 62 comprise 34 initiating-demand
and 28 speculative migrations; all 28 are useful and timely. Every complete copy
acknowledges 4096 bytes, totaling 253952 bytes and 3968 copy pulls. All 62 source
frames retire/release, all destinations are correctly unpinned under P9J, later
local accesses verify every moved page, and per-GPU capacity changes exactly
match the ownership transitions. No pending action/waiter or duplicate outcome
remains. `fir-control-summary.json` preserves all original decisions and outcomes.

Its complete time is 3848619 ns, RDMA requests 512, RDMA wire 98304 bytes and PMC
wire 761856 bytes. This is a positive correctness control, not a fresh matched
FIR timing cohort; no older executable time or historical coverage denominator
is reused to claim a new performance gain. No repeated move is selected in
Transpose or this control. Native repeated ownership and explicit maintenance
remain separately covered by the existing P9J tests and exact native replay.

## Final validation and disposition

- Both final complete suites: `go test -mod=readonly -count=1 ./...` in each
  module; 29 Akita and 34 MGPUSim packages pass. Environment:
  `GOCACHE=/tmp/libra-phase 0-go-cache GOTOOLCHAIN=local GOMAXPROCS=2`, Go 1.22.2.
- Final native-identity/P10D tests pass five normal repetitions and a fresh
  race run. Earlier five-repeat transport races and focused native/replay
  checks also pass. Original Figure 8/Triggered Table, MMAT, estimator/PPC,
  deferral/maintenance, selected destinations, clean/dirty retirement/reuse/
  repeated movement, P10B retries/cache discard and P10C allocation checks pass.
- Original FIR 2/4 reference checks and original stationary Transpose,
  GPU 1-unified Transpose, FIR/Convolution application tests pass. The final
  four-GPU distributed-unified cohort and genuine FIR control pass independently.
- Five final exact live/offline comparisons pass: verified Transpose and FIR,
  plus evaluation combined, PTE-only and migration-only. Each compares entire
  ordered pipeline audit, full MMAT and PPC page state, estimator, counter,
  stream and original handoffs. No physical work is replayed.
- General recovery, asynchronous AT-fence and full-aperture routing capability
  commands still fail as expected under their experimental tags. Assertions and
  classifications are preserved; ordinary suite PASS does not complete them.

Exact commands/exit codes are in `verified-validation-commands.json`,
`regressions/commands.json`, and pilot/evaluation `commands.json`; focused logs
and the final reviewed-file/hash manifest are under `results/libra/p10d/`.
P10D remains uncommitted. No broader benchmark campaign, eight-GPU expansion,
policy tuning or architectural migration redesign was started.

The demonstrated missing native-outcome→PPC-resumption connection and outstanding
PTE cancellation window are repaired. Transpose's remaining absence of data
prefetching is explained by real causal evidence, cost comparisons and late
prediction paths. The next research step is a genuine application with defensible
reuse/lead time and calibrated cost evidence, rather than another PPC repair or
forcing this application's policy to migrate. Hardware interrupt/CPU control
cost fidelity and global-copy synchronization remain explicit modeled limitations.
**STOP after P10D.**
