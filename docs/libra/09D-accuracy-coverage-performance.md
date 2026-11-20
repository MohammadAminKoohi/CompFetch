# P9D — accuracy, coverage and performance

**Negative active-workload result:** genuine Transpose predictions reach the
original PPC and executor, but no physical LIBRA action is selected. The
combined mode is slower than stock; no prefetch speedup is demonstrated.
See [compatibility, source changes and validation](09D-real-workload-validation.md).

## Fixed experiment and measurement boundaries

Predeclared pilot 128 and evaluation 256, original AMD APP SDK matrixTranspose
ISA and uint32(i) input bytes, two GPUs, one PID, 4096-byte pages, original
AllocateMemory+Distribute placement, 4 GiB/GPU and default ideal network.
Threshold 4, maintenance 0, MMAT/MMP and Equation2 unchanged; policy costs remain
370/4648 ns. No input search, placement change or profile sensitivity experiment.

The common harness retains legacy FIR-only taps/tile metadata; those fields do
not define the Matrix Transpose computation. `transpose_width`, the original
kernel arguments/grids and the verified integer output define this profile.

Both actual GPU kernels are enqueued together. At width 256 each GPU computes
half the transpose, executing8 workgroups and issuing4096 vector requests.
Both grids complete;65536 output words match the independent CPU reference.
All9216 logical CU requests complete once, with no replays, lost requests or
changed initial native page identities. Thirty independent processes use one
frozen binary/source and rotated trial order. Every mode has the same verified
output and native placement; actual useful request signatures match.

Primary ROI is simulation start through full final output delivery and serial
engine quiescence, including initialization, both launches and all copies.
`total_end_to_end_ns`, not kernel span or pre-output `workload_end_ns`, is used
for every comparison. Host-side verification/callback time is not GPU simulated
time; wall seconds are recorded separately. The adapter's OFF control is primary;
the untouched original benchmark's trace/reference run is an independent check,
not a substituted timing baseline. Its observed29423 ns and the adapter's
29397–29438 ns OFF range do not establish identical event order between runners.

## Every evaluation runtime

| Same-workload mode | Trial1 ns | Trial2 | Trial3 | Trial4 | Trial5 | Median | Min–max |
|---|---:|---:|---:|---:|---:|---:|---|
| Stock OFF |29438|29424|29425|29397|29424|29424|29397–29438|
| Visibility-only |29795|29820|29814|29804|29830|29814|29795–29830|
| Shadow LIBRA |29830|29830|29830|29815|29795|29830|29795–29830|
| PTE-only action mask |29830|29808|29830|29830|29830|29830|29808–29830|
| Migration-only action mask |29815|29795|29830|29830|29820|29820|29795–29830|
| Combined, P9B restart-overlap enabled |29808|29830|29830|29830|29815|29830|29808–29830|

Migration-only/combined **execution controls** are valid zero-action runs; they
are not demonstrations of data-migration support on these non-unified pages.
That physical action remains BLOCKED by the existing guard. No unsupported
operation was replaced by a different mechanism. Restart-overlap=true is recorded
in enabled controls; with zero copies its optimization is not exercised.

Combined−stock paired differences: **+370,+406,+405,+433,+391 ns**. Difference
of medians is+406 ns, about1.38% slower (stock/active ratio0.98639). All five
active runs are slower, and sampled ranges are disjoint. This is a reproducible
slowdown in this cohort, not a speedup or a paper-level performance result.

Combined−visibility: **+13,+10,+16,+26,−15 ns**. Difference of medians is+16 ns;
these distributions overlap. Zero LIBRA physical actions occur in either mode,
so the small signed differences are not prefetch benefit or measured CPU/PPC
processing cost. Native equal-time ordering variability remains unresolved.
The visibility-enabled comparison includes real extra mapping service; its cost
must not be hidden by calling it stock behavior.

Pilot128 raw OFF/visibility/shadow/PTE/migration/combined times:
18988,19105,19107,19107,19105,19104 ns. These are separate pilot data, not pooled
with evaluation trials or selected as a favorable size.

## Real observations and distinct metric populations

Representative combined trial 1 (all modes/runs individually reconciled in JSON):

| Quantity | Observed result / denominator |
|---|---|
| Genuine Tier-1 visibility faults |67; not paper-equivalent far faults|
| Real vector L2 learning misses |192;198 total including scalar/instruction|
| Predictions reaching PPC |64, all with unknown requester estimates|
| Candidate occurrences |256;246 have later data use|
| Unique candidate lifetime accuracy |66/70 =94.286%; initiating pages excluded|
| PPC evaluated entries |320 =64 initiating +256 candidates|
| PPC proposals / rejections / confirmations |0 /0 /0;320 safe deferrals|
| Executor offered / issued / admitted / completed |320 /0 /0 /0|
| Proactive PTE services / physical PTE completions |0 /0|
| PTE-prefetch accuracy |N/A,0/0 new completed proactive services|
| Physical data moves / speculative completed copies |0 /0|
| Speculative data-prefetch accuracy |N/A,0/0; no unused prefetch is omitted|
| Workload-wide timely local-data page coverage |0/66 remote data page/requester lifetimes|
| Workload-wide timely local-data access coverage |0/2176 remote-owner data CU requests|
| Input/output-only page/access coverage |0/64 pages and 0/2048 requests|
| Strict physically migration-eligible coverage |N/A,0/0; original pages are stationary non-unified|
| RDMA demand packets / payload bytes |2076 /132864; unchanged across modes|
| Relevant data-only RDMA |2052:2048 vector writes +4 scalar;24 additional instruction packets|
| PMC chunks / payload / wire traffic |0 /0 /0|
| LIBRA physical operation latency |N/A: no operation admitted|
| Actual demand visibility fault→grant latency |32 ns; not a proactive-prefetch latency|

Stock already uses remote data access for this original non-unified placement;
it does **not** perform the32 reactive migrations seen in the older unified
shared-page workload. Stock, visibility and active Transpose all transfer zero
pages and retain the same data locations. No comparison is made across those
different benchmark computations or demand-migration semantics.

Coverage follows [P8S](08S-metrics-contract.md), using the matched no-migration
visibility control and original completed logical roots. The workload-wide
opportunity population includes data requests to argument pages; target-only
figures expose that difference. Physical eligibility is separately zero and
is not concealed by relabeling remote mapping as local data. Original locally
resident accesses never count as prefetch coverage.

Accuracy uses all unique `(PID,allocation birth,VPN,requester GPU)` candidates,
with later same-GPU data demands through the fixed complete ROI. Equal-time
events require a strictly later event ID; recorded order is preserved. Unused
and tail candidates stay in the denominator. Repeated instances are separate
diagnostics. Future knowledge is used only here, never by the online pipeline.
Across the five combined trials, unique results are 66/70,66/70,66/70,66/70,67/71;
this variation is retained. High candidate accuracy is not completed-prefetch
accuracy, timely coverage, or a workload performance gain.

## Why counts do not permit online action

Every evaluation policy run has 67 real faults,64 prediction requests, zero
known-estimate predictions and 320 `insufficient_requester_estimate` deferrals.
There is no native pre-control rejection to blame: no proposal was issued.

Local monitoring is selective. Representative combined run has 6144 eligible
local vector lookups,2048 remote vector roots,89 monitored estimator units,
19 threshold notifications and 2231 owner reports. The observed89 units split
into 76 sampled and 13 pending; no remote, stale or duplicate units are admitted.
The known way counts belong to six CUs; predictions belong to eight different
CUs. No count is borrowed across those sources and unknown does not become zero.

The causal per-source report records earlier local lookups/completions before
the predicting CUs obtain a representative last-level miss and MMAT way. Those
input translations merged elsewhere. Their later remote output misses create
learning/fault events but do not retroactively turn earlier unmonitored local
accesses into evidence. Other CUs may already have valid samples at that time;
they remain inapplicable. All64 shared output pages have balanced whole-workload
counts32/32 across GPUs, which is a retrospective sharing diagnostic, not an
exact future count or proof that migration can save critical-path time.

No cost, threshold or maintenance modification was used to force a proposal.
CPU counter/report/PPC delivery remains untimed host bookkeeping;2231 reports
are not claimed as2231 serialized CPU interrupts. Demand mapping is timed at
the existing service. Its67×32 ns service sum is not total workload delay:
services and useful requests overlap. No copy/synchronization overhead is
attributed to a run with zero copies.

## Capacity, correctness and remaining limits

The real native capacity snapshot shows262144 B reserved on GPU 1 and 811008 B
on GPU 2, far below4 GiB each. Original cold Distribute retains128 superseded
GPU 2 frames (524288 B); no reclamation repair was attempted. The legacy
`initial_allocated_bytes_by_gpu` report actually counts current PTE mappings
(262144/286720 B), so it is not used as total physical occupancy. Existing
native AvailablePages/capacity audit includes those retained frames. No OOM,
eviction, new memory profile, address-layout change or bandwidth change occurs.

All native owners/PAs/births/versions remain unchanged, both GPUs' dirty output
writes are preserved, and every output word is verified after both kernels.
Full suites/races and five exact complete live/offline replays pass; all known
capability failures remain visible. Exact command and failure locations are in
the results README and validation report. Current source/costs/algorithm and
request/prediction/provenance identities remain reviewable.

The next justified task is a narrowly specified causal monitoring/merged-miss
contract review for the predicting CUs, before changing policy or building
asynchronous memory machinery. A separate approved migratable distributed-page
contract would be necessary for data movement on this original allocation path.
Page-scoped execution cannot fix this experiment's upstream deferrals and has
not been shown necessary for its next milestone. **STOP after P9D.**
