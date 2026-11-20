# P10A correctness and application results

**PASS for the three supported stationary four-GPU application profiles.**
Matched evaluation completed90 valid runs across original partitioned FIR,
Matrix Transpose and Simple Convolution. **The separate unified Transpose variant
is BLOCKED** at stock kernel progress; this is not full migration-eligible
application evaluation or paper reproduction. No reliable net speedup is found.
Definitions, allocation contracts and amendments are in
[the suite specification](10A-four-gpu-benchmark-suite.md).

## Verified work and native identity

Each evaluation invocation executes four real original ISA kernels. All modes
have identical initial PID/allocation/mapping/physical ownership, input, output
hashes and logical read/write request multisets. All four GPUs issue useful
vector writes. Every logical CU request completes once; transport retry ancestry
is preserved separately. Full traces pass the existing strict parser.

| Evaluation input | CPU-verified output values | Per-GPU verified values | Logical CU completions |
|---|---:|---|---:|
| FIR4096,16 taps |4096|1024 each|9984|
| Transpose512² |262144|65536 each|36864|
| Convolution126²,3×3 |15876|4096/4096/4096/3588|29852|

Small correctness configurations are FIR1024, Transpose256², Convolution62².
Both sizes pass all six mode checks before evaluation. No idle configured GPU
is counted as participation. Original distributed mappings remain stationary;
initial/final available native capacity agrees, physical copies/bytes and source
releases are zero in all90 application runs. No eligibility guard is bypassed.

## Original pipeline and P8S accuracy

Representative combined evaluation, repetition1; denominators include unused
candidates and completed services. Other repetitions' complete metrics are
retained in `analysis/measurements.json`.

| Metric | FIR4096 | Transpose512² | Convolution126² |
|---|---:|---:|---:|
| Genuine Tier-1 visibility faults |3|642|3|
| Actual MMP prediction handoffs |3|633|3|
| Predictions with known initiating estimates |3|254|0|
| Known / unknown requester evaluations |12 /0|1122 /1711|0 /3|
| Unique candidate lifetime accuracy |0/9|684/765 (89.41%)|N/A (0/0)|
| Candidate-instance accuracy |0/9|1797/2200 (81.68%)|N/A (0/0)|
| PPC mapping proposals / confirmations |3 /3|300 /300|0 /0|
| Genuinely new completed PTE services |1|135|0|
| Already-Ready ACKs / demand joins |1 /1|127 /38|0 /0|
| Completed new PTE-prefetch accuracy |0/1|135/135|N/A (0/0)|
| PTE services complete before first demand |0/1|0/135|N/A (0/0)|
| PPC migration proposals / physical migrations |0 /0|0 /0|0 /0|
| Speculative data-prefetch accuracy |N/A (0/0)|N/A (0/0)|N/A (0/0)|
| Timely local-data page coverage |0/3|0/774|0/3|
| Timely local-data access coverage |0/45|0/13056|0/507|

FIR issues3 mapping proposals because the owner has highest estimated demand;
the9 predicted future candidates are unused in this finite computation. Its
remaining decisions are3 insufficient-source,3 pending-action and3 unknown-owner
deferrals. Convolution's3 decisions all defer for unknown requester estimates.
These are original selective monitoring/policy results; no counts are filled in.

Transpose's representative2833 evaluations include1694 unknown-requester,
563 unknown-source and232 pending-action deferrals;197 mappings are not
migration-profitable,103 favor the current owner, and44 are no-ops. No native
migration is proposed. New mapping counts vary across combined trials:
300/226/239/222/252 completions, of which135/94/108/98/117 are genuinely new
services. Recording a successful Ready ACK as a prefetch would overstate accuracy.

All135 new representative Transpose PTEs are used, but the first CU demands
have already begun. A demand joining a genuinely new service can benefit from
the mapping while still being late. None is locally resident data. New service
latency is32ns from actual native admission to completion. PTE traffic leaves
data placement and remote-data demand traffic unchanged.

Full-stream candidate scoring uses real event IDs. A few compact repetitions
have a same-timestamp-only candidate whose event order was not retained; their
accuracy is explicitly bounded, not assigned a false hit/miss. Representative
accuracy above is exact. The full denominator, lower/upper numerator and unknown
order count remain available for every repetition.

## Full simulated runtime

Every row contains five independent complete invocations. Initialization and
final output delivery are included. Units are ns; no analytical costs substitute
for measurements.

| Mode | FIR4096 | Transpose512² | Convolution126² |
|---|---|---|---|
| Stock |12764,12764,12764,12764,12764|56472,56376,56376,56247,56585|16903,16897,16903,16897,16897|
| Visibility-only |12795,12795,12795,12795,12795|56555,56311,56443,56422,56513|16929,16927,16929,16929,16927|
| Shadow |12795,12795,12795,12795,12795|56393,56633,56469,56428,56361|16927,16927,16927,16927,16929|
| PTE-only |12796,12796,12796,12796,12796|56538,56481,56502,56436,56587|16929,16927,16929,16927,16927|
| Migration-only |12795,12795,12795,12795,12795|56503,56311,56548,56513,56550|16927,16927,16927,16927,16929|
| Combined |12796,12796,12796,12796,12796|56587,56433,56412,56502,56410|16929,16929,16929,16929,16931|

Median stock / visibility / combined times are12764 /12795 /12796 for FIR;
56376 /56443 /56433 for Transpose;16897 /16929 /16929 for Convolution.
FIR is32ns slower than stock in every pair. Convolution is26–34ns slower.
Transpose paired stock-minus-combined differences are−115,−57,−36,−255,+175ns;
visibility-minus-combined differences are−32,−122,+31,−80,+103ns. These mixed
differences are within the observed338ns stock spread. A10ns difference between
visibility and combined medians is **not a reliable LIBRA benefit**. No net
stock-relative speedup is demonstrated.

Representative remote RDMA request/payload/wire counts are3 /192 /576 bytes
for FIR,12456 /797184 /2391552 for Transpose and174 /11136 /33408 for
Convolution, identical in matched stock/visibility/combined runs. PMC traffic,
copied bytes and migration synchronization overhead are zero for these apps.
Per-GPU CU reads/writes/bytes and RDMA/PMC packet/payload/wire counts are retained
in each run's `metrics.PerGPU` and the analysis, with kernel spans and actual
service latencies. These are the stated CU/network observation boundaries, not
invented DRAM-controller or CPU interrupt measurements. Counter/owner-report/PPC
host callback execution remains untimed in the simulated model.

## Safety and replay validation

The unchanged original four-GPU independent-pair regression still executes
576 useful FIR-ISA kernels, verifies589824 values and completes193564 logical
requests. Original PPC produces68 migration proposals:62 real4KiB completions,
4 pre-control failures and2 cancellations;253952 bytes are copied,62 sources
retired/released, and native capacity is conserved. There are28 useful timely
speculative moves and34 initiating-demand moves. This mechanism regression is
not counted as another diverse application or as a new speedup measurement.

The larger application exposed a pre-existing same-time replay-adapter defect:
timestamp-inclusive pending intervals suppressed a later ownership record after
native confirmation. The original failure is preserved. Terminal outcome event
IDs fix release ordering; a second case requires actual admission ordering.
The existing native audit therefore now includes read-only `ObservedThrough`,
the last authentic P3 event before that audit. It neither schedules work nor
changes a policy input. The existing replay uses the real begin/end cursors;
it does not read expected predictor results to choose a gate.

The90-run timing cohort remains immutable. Fresh representative full captures
with this audit cursor preserve the same work, placement and output. Their
source/build manifest proves the only post-timing Go difference is native audit
serialization; representative-validation times do not enter the five-trial
performance dataset. Exact comparisons include every pipeline row/hash and full
MMAT, estimator, counter and PPC state. Original two-GPU and four-GPU real
streams and the current active pair stream are also checked with the same reader.

Separate complete suites, targeted races, original FIR2/4, native lifecycle/
allocator/TLB/visibility/selected-destination tests, Figure8 and estimator/PPC
checks are recorded under `regressions/` and `final-source-checks/`.
Explicit experimental recovery, asynchronous AT-fence and full-aperture routing
requirements retain failing exit codes. Ordinary suite PASS is not their proof.
Final command/state verification is `results/libra/p10a/final-verification.json`.

## Remaining gate and next task

The suite evaluates real applications and real PPC-selected PTE operations.
It does not demonstrate data-prefetch performance on a new migration-eligible
application. All primary allocations remain stationary; no natural repeated
PPC-selected movement occurs. The separate unified Transpose stock pilot has no
verified output and is BLOCKED, not a negative-speedup sample.

The smallest next task is a focused native progress reproducer for width256
four-GPU unified Transpose: establish why the engine quiesces while a kernel
command remains pending, then repair a localized request/restart/admission
correlation defect only if demonstrated. Do not bypass stationary eligibility,
replace missing counts, change maintenance, hardware or policy, or label a safe
epoch demand baseline as unmodified stock. Correct progress and a matched stock
control must precede active unified-application evaluation. Recovery, asynchronous
page-scoped execution, full-aperture routing and paper-equivalent translation/
fault/counter architecture remain intentionally unsupported. Historical P3 is
PARTIAL. No eight-GPU or final paper campaign was started. **STOP after P10A.**
