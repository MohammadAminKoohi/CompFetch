# P10O — Larger original-ISA working-set evaluation

**PASS — larger original-ISA work, actual multiway learning, permanent native progress repairs, and15 fresh matched measurements validated. No net LIBRA speedup.**

The five-run medians are935,671ns for matched visibility,1,056,785ns for Tier1
and987,021ns for GPU-page selective LIBRA. GPU-page is5.49% slower than visibility;
Tier1 is12.94% slower. Improved native execution and larger-working-set candidate
accuracy do not establish timely useful data prefetching in this application.

P10N's283 content hashes,285 intended review paths, final source/executable seal
and fresh counter/native tests passed before checkpoint `ec3f1bf`. Its historical
30 measurements remain unchanged. The unrelated deletion of
`results/libra/RAW_EVIDENCE.md` remains excluded.

The original paper IV-B/Figures9–11 uses closest-way VPN distance below512;
this is not an aligned512-page bin. Its FIR input is38MB/GPU. The original
simulator's GPU-resident allocations, shared MMU/two-level translation,
visibility triggers and untimed counter/report callbacks remain declared Phase3
approximations. No new GMMU, far fault, interrupt latency or CPU first-touch is
claimed. All original policy equations, thresholds, stride fields and hardware
parameters remain unchanged.

## Predeclared application and feasibility

`results/libra/p10o/preflight-plan.json` precedes policy execution. The proposed
524,288-value hypothesis would scale the original retained recorder toward153M
ancestry entries: its original144-byte node payload alone projects to22GB,
before maps, strings, roots, native state or a second parser. The native cold-registration requirement also projects to8,252 pages, above
the existing4,096-page DemandVisibility configuration guard. That guard was not
bypassed. No expensive run at that size was attempted on the24GiB host. One smaller candidate was declared:
**`fir-bank2-length65536`**, with four times useful work and the original input,
sharing and allocation rules. No further size search or padding is used.

The larger bank composes the unchanged original Hetero-Mark FIR ISA: four useful
16-tap frontend filters and two distinct peer analysis branches. Frontend output
has native unified producer placement; seeds, coefficients, histories and final
outputs remain stationary. Each GPU consumes peers selected by the established
`i^1` and `i^2` application contract. All twelve outputs are independently checked
against the CPU FIR reference. There are256 workgroups per kernel and786,432
output values. Original16,384 and one-tap configurations remain available.

The cold contract verifies256 unified frontend pages with actual owner, PA,
birth, mapping1 and no authoritative-frame alias. The full layout contains1,084
pages at VPN1..1084, with1,110,016 allocated bytes/GPU; every native initial PA
routes within its owner's existing4GiB aperture. This remains a small fraction
of capacity and does not model capacity eviction or reproduce paper hardware.
Actual learning, rather than total allocation span, determines multiway use.

The inputs remain `float32(i)` and the established16-tap coefficients. The two
peer branches compute distinct all-positive and alternating-sign filter responses.
Each GPU executes three useful kernels,768 workgroups in total. Tier1 retains
its CU-local completed-vector observation contract; the separate GPU-page mode
uses genuine local scalar/vector lookups, native register generations and MMAT
subscriber fanout. It never borrows an old CU report or converts unknown to0.
The native owner bridge is the reviewed P10N GPU-resident contract.

All primary modes use the same opt-in remote-data no-retention behavior. Local
caching remains normal, and remote service remains timed. Counter/CPU report
callbacks remain untimed, so the visibility hardware baseline is shared by the
two monitoring profiles. No calibrated-cost or secondary R9 performance campaign
is added. Actual larger-workload input, placement, useful work and geometry stay
fixed throughout the three primary comparisons.

## Demonstrated recording limits and permanent correction

The first65,536 visibility capture reached the predeclared11GiB RSS stop; it is
incomplete and excluded. Native simulation geometry was not reduced. A
failing-first test measures144 bytes per ancestry node. Sharing one immutable
CU origin among descendants reduces the node to48 bytes, retaining every edge,
physical/request identity, original root and immutable retry relationship.
The validator originally retained a272-byte Record per root but compared only
source/PID/path/VPN/write fields. The executor retained272 bytes per request but
used only PID/GPU/CU at admission. Compact identities preserve exactly those
checks; full original records remain in the capture. No native request is freed.

A second partial pilot confirmed that live ancestry retained during the strict
post-run parser caused severe host memory pressure. `Collector.Close` is an
explicit terminal observer operation, called only after CPU outputs, all CU
attempts and trace completeness pass. It releases the read-only ancestry ledger
before independent parsing, preserves the sealed summary/events, rejects an
unverified/truncated recording and is idempotent. Existing nonterminal `Finish`
semantics remain available. The engine is never resumed after sample Close.

The larger Tier1 pilot then failed closed on `ownership ledger full`, at the
100,000-event host limit during genuine frontend owner reporting, before any
migration. The focused reproducer rejects ordered event100,001. The declared
larger profile now retains up to1,000,000 PPC history identities. It does not
suppress repeated reports or alter their latest provenance. Native action
history stays4096; native queues, Equation2 and PPC algorithms are untouched.
The old small profile keeps its original budgets.

Other finite host limits scale for this declared input:3.2M counter requests,
8M records,24M ancestry links,8M active attribution IDs and4M parser roots.
The Go runtime's8GiB soft memory target is host recording discipline, not GPU
capacity or a simulated timing parameter. Wrong, duplicate, missing and stale
native acknowledgments retain their existing safety assertions.

All incomplete/pre-correction pilots, their commands, source/executable seals,
partial captures and disposition remain under `development/`. Their timings
are excluded. Final measurements must use the single final source/executable
seal, including fresh visibility controls.

## Source-proven selective launch admission repair

The complete pre-admission-fix pilots, exact replays, full suites and native
checks remain under `development/before-selective-launch/`, executable
`0f4e055eb0eda549b015be797c1d244856985531bb89a156d8dfbbd3de441a6f`.
They are not measurements of the final correction. Their single-pilot complete
times were visibility935,941/Tier11,205,541/GPU-page1,160,241ns. The interrupted
cohort is excluded. No historical P10N measurement is changed.

A demonstrated driver integration defect remained after selective migration:
`processNewCommand` globally rejected every command while an epoch was active.
In the real Tier1 pilot GPU1's peer kernel ended at441,326ns; its next already
prepared kernel could start only at555,608ns, during epoch3 (310,406..555,757ns).
No data dependency required waiting for that unrelated migration.

The correction admits only an already prepared concrete-GPU
`LaunchKernelCommand`, through the original queue/admission path, during the
matching healthy page-selective epoch. It introduces no allocation, transfer,
flush, controller, scheduler or policy. Queue order preserves preparation and
application dependencies. Existing AT/TLB physical-send fences protect both new
and running CUs. New H2D/D2H/whole-cache flushes remain held. A running memory
copy anywhere in the existing context queues blocks this exception until its
actual required ACKs; the opt-in DMA controller's own group/copy gates remain.
Wrong epoch/token and native failure remain closed. Global and early-restart
admission remain unchanged, including their original post-commit restart point.

The failing-first test over the real driver/allocator/epoch reproduces the
stranded prepared command. The old-source overlay then fails both selective
real-ISA scenarios, while its global/early controls pass. Final native cases run
the original16-tap ISA alongside a real4KiB GPU1→GPU2 copy with requesterGPU3,
all four participants, exact logical completion, source image preservation,
64 source pulls,4,096 bytes, actual release and exact allocator accounting.
Both independent input and migrating input verify1,024 outputs. Global/early
start no CU request before migration completion; selective's independent kernel
has genuine vector/scalar completions strictly inside the actual copy interval
(e.g147..151 across native repetitions). The migrating-page variant also passes
under no retention. Original native request IDs, PA/birth/version, copy bounds
and CU examples are retained in the test logs. This is controlled safety and
execution evidence, separate from original-PPC application actions.

All accepted application pilots/measurements must be fresh under the final
source/executable; no pre-correction timing is reused as a matched result.

## Native endpoint admission correction

The larger matched pilots revealed a second native progress dependency. In the
pre-endpoint-correction Tier1 capture, all first-epoch cache/TLB child ACKs have
returned by66,344ns, yet the final aggregate driver ACK arrives at304,393ns.
This is not238us of cache flushing. The existing CP queues its response after
its last child; the shared native endpoint can retain the buffered control
producer while unrelated RDMA flits remain queued.

`EndPoint.Send` and `CanSend` expose message-admission capacity. The old endpoint
notified blocked device ports only when its entire physical flit queue became
empty. It therefore did not notify the producer when its actual admission
resource was freed. A real BufferedSender/endpoint regression reproduces the
first incorrect transition. A second serial-engine fixture uses two actual
endpoints, a one-slot physical connection, a512-byte native write and a correlated
control ACK. The old source admits the ACK at19ns, after the last data flit at18ns;
the corrected source admits it at2ns while those original flits are transmitting.
Data still arrives once, intact, through the same FIFO and original ACK parent.
No link bandwidth, service cycle, queue capacity, priority, native ACK or control
timer changes. The existing Send contract determines when to notify.

A related failing-first hook test finds repeated starts for already queued flit
ancestry whenever another message is prepared. The correction starts only the
newly created flit tasks; all17 data flits, the ACK flit and their physical parents remain
accounted once. Both issues belong to the same native endpoint progress/provenance
contract, rather than a new scheduler or a LIBRA-specific traffic special case.
Twenty focused native race repetitions pass before the final freeze.

The existing PCIe sensitivity regression exposed an old calibration assumption:
with admission no longer stalled, the explicit two-cycle channel gives half
baseline throughput and four cycles gives quarter throughput. The half-throughput
ratio assertion is preserved, a quarter-throughput assertion is added, and both
verify original payload identity. This is a test-only calibration update; default
ideal links and explicit service-cycle configuration code are unchanged. Historical
sensitivity measurements remain results of their original executable. The test-only
seal amendment rebuilds to the identical application binary and is recorded.

The complete pre-endpoint pilots,27 regressions, original controls, both exact
replays and two naturally completed cohort processes remain in
`development/before-endpoint-admission/` under executable9258e1c.... They are
diagnostic evidence, excluded from accepted measurements. No native process was
killed to manufacture drain or request completion. Final accepted comparisons
will use one fresh executable incorporating the endpoint correction, including
fresh matched visibility controls.

The intermediate endpoint-wakeup executable `ddcbdec...` completes its visibility
pilot, but its older full-capture active pilot is intentionally stopped after
the independent flit-ancestry failing-first test establishes redundant tracing.
That incomplete capture is archived under `development/before-endpoint-trace/`
and never scores as a completed request, native drain, output or measurement.

The final executable is
`d59d0ca068cb76c764835ff2bcc0833fa04e33ff499ce5a3a016bc2e00121e6e`;
`freeze.json` seals1,032 Go/module files and the declared plan. All final pilots
and measurements must use this executable. No earlier timing enters their cohort.

The final full MGPUSim suite also exposed an invalid old test admission
assumption: `TestP2RCorrelated` required three supplemental raw translation sends
to succeed one nanosecond apart. Under the corrected shared endpoint, one can
legitimately encounter backpressure. A repeated focused run preserves that
failure. The test now uses the native BufferedSender at the fixture's existing
1GHz stimulus cadence, retains all three original requests until admission,
and still requires exactly one actual admission and one correlated response
per ID, committed mapping flags and correct physical page contents. Twenty
focused races pass alongside the original supplemental MMU queue test.
No production retry, timer, ACK or memory semantics changes. A fresh application
build is byte-identical, and both old/new test hashes are recorded in the compact
seal amendment. The failed full-suite log is preserved; the complete suite is
rerun before acceptance.

## Final-source correctness, policy and performance

All three final pilots pass:786,432 independently verified outputs,1,916,928
logical roots, no replay or unfinished CU request, identical useful-vector-work,
output and cold-placement signatures. Each GPU issues254,976 vector,61,440 scalar
and162,816 instruction requests through all64 CUs. This demonstrates participation,
not peak cycle utilization.

| Final pilot | Selected vector L2-TLB learning misses | Way0 | Way1 | CUs using both ways |
|---|---:|---:|---:|---:|
|Tier1|1,582|1,393|189|81|
|GPU-page|1,583|1,468|115|56|

Every learning receipt joins its actual native event, request, CU, VPN, birth,
mapping, monitor generation and kernel. Way1 includes real peer-input reads and
output writes. Most learning still shares way0; two ways do not establish clean
separation of every stream. The original signed-six-bit stride interpretation,
closest-way distance512 and historical retention are unchanged.

One predeclared diagnostic repeats the existing16,384-value GPU-page bank using
the same final executable, no-retention semantics and application placement rule.
All196,608 outputs and479,232 roots verify. It learns400 events entirely in way0
and scores38/300 unique candidates (12.67%) and46/324 instances (14.20%). The
larger GPU pilot scores315/784 (40.18%) and541/1,534 (35.27%). Thus the fixed
input increase changes actual learning and utility on the same executable.
It also changes reuse/counter opportunities, so this is not an attribution to
way count alone. It is one causal pilot per input, not a repeated performance
comparison or an input search. The small bank performs4 checked moves, including
3 speculative moves without destination demand.

| Unique candidate classification, full-trace event order | Tier1 | GPU-page |
|---|---:|---:|
|Later demand by predicted requester|336|315|
|Requester demand only before prediction|121|122|
|Demanded only by other GPUs|329|339|
|Allocated, never data-demanded|8|8|
|Total|794|784|

P8S uniquely identifies PID/birth/VPN/requester; instance scoring retains each
original CU/event. Auxiliary classifications reconcile exactly with P8S and use
real event IDs to resolve timestamp ties. All correct-future candidates in these
pilots are remote unified pages; wrong-GPU candidates are stationary remote
output streams. Their historical MMAT estimates are genuine, but not candidate-
specific forecasts. Native eligibility correctly rejects stationary movement.

Of the correct unique candidates,123/155 are predicted before first requester
demand. At the original **instance** decision, that early-correct subset contains
121/122 pending-action deferrals,2/9 unknown-source deferrals,0/18 unknown-requester
deferrals,55/79 mapping choices and18/12 migration proposals (Tier1/GPU-page).
Resume remains separate from prediction and final pending/waiting populations
are zero. There is no justification to manufacture missing counts or replace the
original Equation2/destination rule.

| Final pilot P8S population | Tier1 | GPU-page |
|---|---:|---:|
|Unique candidate accuracy|336/794|315/784|
|Candidate-instance accuracy|607/1,603|541/1,534|
|Completed speculative data accuracy|6/30|7/29|
|Completed new speculative PTE accuracy|0/150|10/192|
|Timely local-data page coverage|0/512|0/512|
|Timely local-data access coverage|0/647,048|0/647,048|
|Actual copies / checked releases|71/71|57/57|
|Initiating / speculative copies|41/30|28/29|
|Physical RDMA requests|635,437|636,001|
|Copied/acknowledged bytes|290,816|233,472|

Unused completed prefetches remain in denominators. Ready replies, joins and
post-copy requester mappings are not new speculative PTE services. A remote PTE
is not local-data coverage. Accuracy for a zero-action population is N/A(0/0).
Conventional recall remains undefined without an independent common horizon/FN
population. Stock's reactive migration semantics are not the visibility baseline.

All30 Tier1 and29 GPU speculative copies begin after first destination demand.
Nineteen in each profile are predicted after first demand;3/2 cross first demand
before PPC queue admission and8/8 cross it before native issue. Their complete
original-event/native-operation timelines remain in `candidates/*-opportunities.json`.
Six/seven still serve later local requests, but none meets first-demand coverage.
Two Tier1 selected destinations differ from the requester, as the original PPC
permits; scoring follows the actual destination. No destination override occurs.

GPU-page conservation joins266,761 hardware input units,66,594 threshold windows,
residuals/dropped units and every matching-subscriber update. Every source proof
used by PPC joins its actual native report before the decision. Locality and
birth/mapping/subscriber generations remain authoritative. Lookup populations
are not relabeled as owner-at-completion counts across migration.

## Measured native and application critical path

The final pilots' disjoint driver boundaries are:

| ns | Initialization | Kernel-command union | Inter-command gaps | After last kernel |
|---|---:|---:|---:|---:|
|Visibility|43,339|754,490|3|137,795|
|Tier1|43,339|758,415|3|245,206|
|GPU-page|43,339|753,888|3|190,767|

These partitions sum to complete time. Kernel-command union includes dispatch,
memory and waits; it is not CU busy time. CPU reference arithmetic and runtime
callbacks remain untimed; real initialization, native control, DMA, kernels and
output-verification boundaries are included consistently.

The interval from final kernel response to first output control is3ns in
visibility,119,959ns in Tier1 and62,807ns in GPU-page. The remaining output-control
intervals are137,792/125,247/127,960ns respectively. Required output transfers and
ordinary flushes are retained. After all useful kernels, the serialized executor
still performs the following disjoint service before output can begin:

| Exposed post-kernel native service, ns | Tier1 | GPU-page |
|---|---:|---:|
|Initiating data actions|65,013|33,487|
|Speculative data actions|48,174|22,448|
|Mapping actions|5,936|6,222|
|Rejected native attempts|261|171|
|Queue ticks/other gaps|575|479|

The table sums to that pre-output interval. It does not add overlapping latency
estimates or equate a whole native service interval with application stall.
Queued late actions, including initiating moves, are the remaining exposed cost.
Discarding them at kernel completion would alter the established cross-launch
prefetch contract; allowing ordinary whole-cache DMA flushes during a selective
copy would require a new physical-ordering proof. Neither shortcut is introduced.

The endpoint correction's first-epoch last-cache/TLB-child→driver-ACK gaps are
384..460ns (Tier1) and1,561..1,797ns (GPU-page), compared with the earlier238us
representative wait. The first epochs target different candidates, so this is a
diagnostic source/mechanism comparison, not a controlled application speedup.
The identical-packet endpoint test independently proves admission2ns instead
of19ns while original data flits remain queued. Geometry/bandwidth is unchanged.

Native interval unions are849,537/786,888ns and driver-command/full-copy-ACK unions
236,072/255,249ns; these overlap useful work and are not summed as slowdown.
The actual PMC-command/complete-copy-ACK intervals contain234,324/257,855 unrelated
verified CU completions across40/41 copies. All-paused union is0. Each copy retains
64 real source pulls,4,096 acknowledged destination bytes, current owner/version,
unpinned destination, checked source retirement/release and per-GPU capacity.
No migration destination in these pilots reuses an earlier released source frame;
actual different-birth reuse remains proven by the separate native integration tests.

Visibility's actual loaded RDMA service averages4,196ns, with a largest single-port
depth1,024 and about2,902 average outstanding operations summed across four ports.
Its DRAM service averages269ns with about52 summed average outstanding operations.
Tier1/GPU-page RDMA means are4,207/4,136ns; physical remote-request reductions are
only1.79%/1.71%, with additional actual copy/ACK traffic. Home caches and memory
parallelism still matter under requester no retention. These are measured service
statistics, not additive stalls. Fixed370/4,648ns PPC inputs remain unchanged;
no workload-driven calibration is performed.

## Fresh matched measurements

All15 complete sequential measurements use the same final executable. Each
verifies786,432 outputs,1,916,928 logical roots and actual participation of all64
CUs/GPU. Work, output and native initial-placement signatures match. No incomplete
capture, earlier executable or pilot timing enters the cohort. Display values
below are rounded to ns; exact floating-point values remain in `measurements.csv`
and the original run records.

| Mode, same no-retention hardware | Five complete raw times, ns | Median ns | Speedup vs visibility |
|---|---|---:|---:|
|Visibility-only|935723;935311;935625;935671;935779|935,671|1.000000x|
|Tier1 selective|1047645;1061775;1056785;1060727;1020761|1,056,785|0.885394x|
|GPU-page selective|989327;1009907;959957;954149;987021|987,021|0.947975x|

Tier1 adds12.944% elapsed time; GPU-page adds5.488%. GPU-page's median elapsed
is6.60% lower than Tier1's, but both remain slower than matched visibility.
Stock is not used to attribute prediction benefit because its reactive demand-
migration semantics differ. R9 secondary comparisons are omitted to keep this
study bounded. No significance or paper-equivalent speedup claim is made.

| P8S population, pooled over five complete runs | Tier1 | GPU-page |
|---|---:|---:|
|Unique candidate accuracy|1,614/3,942 (40.94%)|1,628/3,968 (41.03%)|
|Candidate-instance accuracy|2,855/7,914 (36.08%)|2,884/7,965 (36.21%)|
|Completed speculative data accuracy|30/162 (18.52%)|40/129 (31.01%)|
|Completed new speculative PTE accuracy|9/824 (1.09%)|11/894 (1.23%)|
|Timely local-data pages|0/2,560|0/2,560|
|Timely local-data accesses|0/3,235,240|0/3,235,240|
|Genuine predictions / known initiating estimates|2,589/2,160|2,575/2,284|
|PPC evaluations with known/unknown requester input|13,272/2,416|13,922/1,667|

The last row counts numerical `UsedRequesterEstimate` availability, not only
unknown-estimate deferrals. Actual requester/source-unknown deferrals are
1,750/1,284 in Tier1 and1,232/1,207 in GPU-page mode; pending-action deferrals are
5,225/5,077. All are original/resumed causal evaluations, with no new prediction
invented by Resume. Final pending/waiting counts are0 in every repetition.

| Policy and native outcome, five runs | Tier1 | GPU-page |
|---|---:|---:|
|Migration / mapping proposals|975/2,646|910/2,865|
|Confirmed native actions|2,630|2,877|
|Rejected actions / pre-issue cancellations|441/550|445/453|
|Completed copies / checked source releases|368/368|268/268|
|Initiating / speculative copies|206/162|139/129|
|Real copied/acknowledged bytes|1,507,328|1,097,728|
|64-byte source pulls|23,552|17,152|
|Repeated policy-selected movement|0|0|
|Actual migration-frame reuse observed|0|0|
|Physical RDMA requests|3,177,723|3,176,788|
|Remote payload bytes|203,374,272|203,314,432|
|RDMA wire bytes|610,122,816|609,943,296|
|Additional PMC wire bytes|4,521,984|3,293,184|

Visibility has3,235,240 RDMA requests,207,055,360 payload bytes and621,166,080 wire
bytes over five runs. The real traffic savings remain small while native copies
and their exposed tail cost remain. Each copy retains exact physical correlation,
complete image/copy acknowledgment, destination ownership, unpinning and source
release; per-GPU available capacity reconciles. Different-birth reuse and repeated
movement remain native integration proofs, not observed workload outcomes.

All400/412 `unsupported_or_conflicting_migration` rejections are exhaustively
joined to stationary non-unified allocations. The remaining41/33 rejections are
stale local-monitor evidence; they do not become physical operations. No migration
eligibility guard is bypassed. No duplicate/stale PPC outcome or timeout is
reported. Detailed per-GPU traffic and all failure categories are retained in
`cohort-native-interpretation.json`; the original request/PPC/native ledgers and
content hashes remain available.

Across five runs,124/78 speculative copies are classified as late prediction and
38/51 as prediction-before-demand but late completion (Tier1/GPU-page). Every
unused completed copy remains in its denominator. Better candidate correctness
and some eventual local use have not produced timely first-demand coverage.
The pilot timelines and exposed native tails explain the remaining gap without
changing the original policy.

![Complete matched execution times](../../results/libra/p10o/complete-times.svg)

![Distinct prediction and prefetch populations](../../results/libra/p10o/prediction-and-prefetch-utility.svg)

## Necessary source changes

- `mgpusim/research/libra/trace/collector.go` and `schema.go`: immutable shared ancestry, compact compared identities and explicit terminal observer Close. `active/executor.go` and `pipeline/localcounter.go` extend finite host-origin bounds while retaining original attribution checks.
- `mgpusim/samples/libra-performance/filterbank.go` and `main.go`: explicitly allow the declared65,536-value bank and its finite recording/history budgets. Existing16,384, one-tap, DMA and hardware defaults remain available.
- `mgpusim/driver/driver.go`: admit only prepared launches in healthy matching selective epochs, retaining all DMA/global/early-restart ordering guards.
- `akita/noc/networking/switching/endpoint.go`: notify at actual message-admission release and start only new flit ancestry. No controller, scheduling policy, physical queue geometry or modeled service constant is added.
- Focused budget/identity, prepared-launch/native-ISA, transport/ancestry and correlation/backpressure tests preserve the failing-first evidence. PCIe rate and supplemental-client fixtures now assert the actual native interface contracts, with byte-identical application builds for test-only amendments.

## Verification and remaining scope

Both complete Go suites (29 Akita/34 MGPUSim tested packages),29 final regression commands, focused races and two
seven-check full-state replays pass. Twenty additional correlated-MMU/backpressure
races pass with the byte-identical application build. Original two-/four-GPU FIR,
Transpose and Convolution CPU references pass. Original one-tap Tier1 retains
62 copies/releases,28/28 useful timely speculative moves,43.75% coverage and512
RDMA; GPU-page retains64/64,30/30,46.875% and0 RDMA. These positive controls are
separate from the larger bank and are not its prediction accuracy. All five
control ledgers verify copy bytes, release, capacity and settled PPC state.

General post-control recovery and full-aperture routing retain their exact
expected failures. Global remains default; early restart, selective migration,
GPU-page counters, no-retention and the slower DMA certificate remain opt-in.
Private GMMUs/L3/far faults, CPU first-touch and timed interrupt/runtime service
remain Phase3 PARTIAL. No paper-level hardware equivalence or speedup is claimed.

## Next justified task

The current input increase proves a working-set effect on real way assignments
and candidate utility, while most histories still mix streams and completed
moves are late. The next scientific step should support the single previously
identified524,288-value original-ISA bank hypothesis with bounded exact host
provenance and a tested cold-registration bookkeeping extension. Its existing
8,252-page registration requirement and retained-history/RAM cost are precise
preconditions; no hardware capacity or mapping guard should be bypassed. A
streaming/partitioned observer must preserve every original identity, native
physical-retirement proof, complete replay state and all unused-prefetch outcomes.
It must not delete native work or use future demand to place/filter pages.

Acceptance should require the original CPU output, all useful GPUs, valid lower-
aperture routing, true learning/stream assignments, native GPU-page provenance,
and exact replay on the24GiB host before another fixed cohort. Actual utility
and timing remain outcomes rather than targets. This work is a separate resource/
fidelity dependency; it is not implemented in P10O.

A private-GMMU/L3/far-fault hierarchy and timed report/runtime service remain
important structural fidelity gaps, but no lost valid report or original-policy
contract violation explains the current unused/late actions. Parallel native
mapping admission would also require extending the existing single-active action
contract and its lifetime proof; it cannot remove the measured late physical
moves by itself. Neither new hardware nor algorithm tuning is justified merely
to erase the remaining negative result. No next phase starts here.

## Evidence and review disposition

`results/libra/p10o/README.md` gives reproduction commands. `freeze.json` records
all1,032 Go/module hashes, the executable, plan and environment; runtime ISA hashes
are separate. `raw-evidence-manifest.json` preserves exact raw-file hashes and
paths. `accepted-summary.json`, `measurements.csv`, validation/replay records,
causal joins and the two figures are compact reviewed evidence. `inventory.json`
and `review-paths.txt` enumerate intended files. Bulk traces/binaries, incomplete
development captures, historical cohorts and unrelated user changes are excluded
from the review set. The P10N checkpoint is committed; P10O changes remain ready
for review. Phase10O ends here.
