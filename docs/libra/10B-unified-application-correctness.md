# P10B unified application correctness

The original unified Matrix Transpose progress defect is repaired in the native
cache discard/retry path. The supported four-GPU unified variant uses the
original ISA, computation and GPU1-resident unified allocation. It remains
separate from the original distributed stationary variant. Final measurements
and regression results are recorded below after validation.

## Entry checkpoint and preserved evidence

Entry branch LIBRA, reviewed P9J HEAD
`c84b19f22b75ffbf01245718f9d4d082b75af0ee`. P10A's intended23-file source
inventory,90 complete command/results records, full-suite/race outcomes and six
exact replay results were independently checked. Fresh scoped P10A/P9J tests
passed. The reviewed26-file P10A checkpoint is
`1b39f45aad710a4f77cb8080f44cc492a89c2381`. No bulk evidence, binaries,
unrelated files or pre-existing RAW_EVIDENCE.md deletion were staged.

The90 original performance records are sealed in
`results/libra/p10b/checkpoint/dataset-seal.json`; they are neither rerun nor
reused as measurements of the changed executable. P10B remains uncommitted.

## First unresolved dependency

The failing-first read-only diagnostic uses the existing Transpose adapter,
width256 and original input uint32(i) bytes. It changes no migration, visibility
or LIBRA configuration. One GPU unified and four GPUs stationary complete;
two/four GPUs unified quiesce with GPU1's original kernel still pending.
Snapshots include original kernel/command IDs, WG counts, CU identities, ROB
heads, cache misses, mappings, driver/MMU queues and acknowledgments.

In the original four-GPU matrix snapshot, kernel3433615 has no end time;
GPU1's dispatcher has4 live WGs and0 completed. GPU2/3/4 finish. Driver migration,
copy and all five ACK counters are idle; MMU walkers/migration queues are empty.
GPU1 has48 unresolved instruction attempts. Their instruction page is PID3 / VPN129,
allocation129/version1, current physical ownerGPU4, PA17179873280. It is code,
not a migrating unified data page. The actual blocked chain is:

`CU → shared virtual instruction ROB → virtual L1I cache → AT → TLB`.

The ROB head waits on a cache response; the L1I has16 live transactions and a
locked MSHR while its downstream AT is empty. In the unmodified single-case
trace, cache MSHR read2944165 is retrieved by the still-flushing AT at598172ns,
inside its restart discard. No response can return to that MSHR. Later real CU
retries merge into the orphan, exhausting cache/ROB capacity and starving GPU1.
This is a native instruction-path defect, not missing PPC or migration ACKs.

The focused transport capture establishes the missing transition. Old ROB
requests sent at592819ns (e.g.2914226) remain in a backpressured direct connection.
Cache restart at598083ns empties its local input, but those older sends arrive
immediately afterward. They form miss2947304 at598085ns while the AT is paused;
the AT discards that miss during restart at598296ns. The requester CU retains
its logical operation; the surviving cache child has lost its downstream one.
These IDs belong to the preserved `origin-before/` run, after the isolated
directory-reset repair, demonstrating that reset alone was insufficient.

## Localized corrections and failing-first proof

1. `writethrough/directory.go` and `controlstage.go` reset the directory's timed
   pipeline and output buffer with its transaction/MSHR tables. The existing
   reset omitted both. `TestP10BDiscardDirectoryPipeline` fails before repair
   at latency0 and3, then verifies a retained logical retry completes once with
   correct memory data. The ordinary control fixture now builds a real directory
   stage; its original assertions remain intact.
2. A discard-and-pause flush consumes the old incoming direct transport before
   returning its ACK. CU/ROB production has already been closed by the existing
   native shootdown join. `sim.DirectPortIngressIdle` reads destination-specific
   queued messages; opposite-direction responses are not incorrectly required
   to drain into a paused ROB. Unsupported transports fail closed. The existing
   discard/retry semantics dispose of child attempts, with the logical requests
   retained by the CU. No valid logical request is deleted, no response is
   manufactured, and no fixed delay or scheduler change is introduced.
   `TestP10BDiscardQueuedIngress` fails first with12 real queued sends, then
   proves discard ACK and restart cannot resurrect those detached children.
3. Fixing progress exposes mutable retry identities: CU shadow replay changed
   the request object still held by real queues. An old response could thereby
   impersonate the current ID. Each of the existing instruction/scalar/vector
   retry methods now sends a copy with a fresh ID and updates the retained CU
   entry only after successful admission. `RetryOf` records its prior retained
   child identity. Vector children may be retained before their first CU-port
   send; the ledger records such an unsent ancestor without inventing an earlier
   observed demand. Four failing-first cases exercise actual queued read/write
   attempts and verify old identities remain unchanged.
4. The existing P3 collector and workload request ledger distinguish an actual
   native CU-head acceptance from mere response retrieval. A response received
   while its operation is shadowed is rejected by the real ordered handlers;
   counting it as complete caused a subsequent legitimate retry to appear as
   reissue of a completed operation. The read-only `CUAcceptsResponse` check
   mirrors those handlers. Explicit retry ancestry replaces pointer mutation
   as the observation link. No estimator/MMAT/MMP/PPC algorithm is changed.
   The old superseded-receipt regression retains its assertions with an actual
   eligible CU head; a new case verifies a shadowed receipt supplies no count.

The native `memory_test.go` fixture originally recognized retries only by
pointer identity. It now follows the same explicit native ancestry, preserving
all original data, epoch, retirement, byte-count, timing and exactly-once
assertions. The initial failed full suite and successful corrected validation
are both retained. This is an observer compatibility update, not waived native
safety evidence. The first directory-only repair and each subsequent failure
are retained instead of being presented as successful final implementations.

No driver, MMU, TLB, migration controller, allocator, predictor, estimator,
coordination rule, cost, threshold, maintenance, capacity or network parameter
is changed. The supported active path remains the P9J checked lifecycle with
P9B restart overlap. Its global synchronization is retained.

## Stock and allocation proof

All four original diagnostic configurations now complete all kernels and verify
65536 CPU-reference values. Snapshots show no unresolved logical demand,
walker, migration or ACK; `progress-proof.json` checks those conditions. Their
quiescence timestamps precede final verification-copy delivery and are explicitly
diagnostic, not workload performance samples. The standard
`TestP10BFourGPUUnifiedStock` also runs the actual application executable,
requires four useful kernels and real stock demand-copy traffic, and verifies
complete output and request accounting.

The unified adapter still calls `AllocateUnifiedMemory` and does not silently
Distribute or convert stationary allocations. Its original initial data owner
isGPU1. Allocation births, mapping versions, physical addresses and placement
are compared across modes. Stock installs no LIBRA epochs and uses native
on-touch migration with source retention/pinning. Visibility modes register
valid cold unified identities and serve remote mappings. They do not silently
imitate stock demand migration. Active migration, if selected, must use P9J
retirement/reclamation and native completion before PPC confirmation.

## Why the135 earlier PTE services were late

The preserved P10A representative stationary width512 stream contains135
actual new services, distinct from Ready ACKs and demand joins. All135
predictions occur after the first original CU demand for their candidate page.
All135 complete before that page's last response. Native mapping service is32ns;
prediction-to-admission delay ranges2–346ns, median109ns. Timeliness cannot be
repaired merely by treating the service as zero cost.

For native request2015543 / PPC decisionppc-7, candidateVPN451 onGPU3/CU3:
first relevant L2 learning miss22795ns, monitor generation45 creation22796ns,
valid count sample23827ns, candidate's first CU demand23902ns, initiating
trigger's original CU issue23998ns, actual trigger/prediction25008ns, native
admission25045ns, grant25077ns, PPC confirmation25079ns, last response28229ns.
The real initiating demand spends1010ns reaching its visibility trigger. The
estimator evidence is causal and available before prediction; the predictor is
not allowed to act before its actual trigger. This is later event delivery plus
real policy/admission timing on an already-issued batch, not proof of an MMP
algorithm defect. Unknown-estimate deferrals are separately retained in the
full timelines. A useful mapping can serve completion/later requests while
failing the P8S strict first-demand timeliness definition. It is never local data.

The read-only `pte_timeline.py` produces135 compact ID-linked causal timelines
in `stationary-pte-timelines.json`. Future requests are used only for scoring;
no future knowledge is supplied to online LIBRA.

The earlier300 native mapping acknowledgments comprise135 new services,
127 already-Ready acknowledgments and38 joins to an existing demand service.
Only the135 new services belong in completed PTE-prefetch accuracy. The same
stream has1694 unknown-requester deferrals,563 unknown-source deferrals and232
pending-action deferrals;197 mapping decisions are unprofitable for data movement
and103 favor the owner. These are separate from physical admission/service
latency. A way's causal access estimate is not an exact target-VPN future count.

## Larger-profile recording boundary

The first width512 PTE-only pilot reached the existing100000 distinct-origin
identity limit at139085 observed records. Its trace is truncated, it retains
INCOMPLETE, and it contributes no accepted performance or accuracy sample.
Stock, visibility and shadow had already completed at that size. Inspection
showed the failure was the executor's host observation ledger, not a native
queue, mapping eligibility, memory-capacity or kernel-progress failure.

The application harness now reuses its existing800000-entry counter-recording
budget for the four-GPU unified width512 origin ledger, within the executor's
existing1000000 maximum. Smaller/unrelated profiles retain their old bounds;
no record is evicted or suppressed. The native action/response queues and finite
migration/action histories are unchanged. The real original workload regression
`TestP10BUnifiedApplicationOriginCapacity` and a width512 race run verify complete
CPU output and recording. No new configuration flag, policy parameter or
simulated cost is introduced.

This changes the executable hash, so all earlier primary development timings
are preserved under `*-before-origin-capacity` and excluded. Both full suites
were rerun and the final executable was frozen again. The accepted cohort uses
only SHA256 `c82b5029d1a98b9a37fcc052d52c446f4df1e273315d25c5b2b8732757cdca5b`.

## Final unified application results

**PASS — genuine migration-eligible application validation, with zero online
LIBRA physical actions selected.** The repaired stock and all five visibility/
policy modes complete correctly on four GPUs at widths256 and512. Both inputs
use the original ISA, uint32 input bytes and square transpose reference. Each
GPU verifies16384 /65536 output values; useful vector requests grow8192→32768.
All modes match initial native mappings, entire output hashes and useful vector
request multisets. Every logical attempt is either explicitly superseded by a
retained retry or accepted exactly once. Stock has extra instruction/scalar
refetch/retry work caused by its native migrations; that overhead is retained.
No initial placement, algorithm or hardware parameter is changed.

Twelve final correctness pilots precede60 final measurements: two sizes ×six
modes ×five independent sequential processes. All accepted runs use the same
final frozen executable. Exact candidate scores below use representative full
event order; compact repetitions retain bounds for unrecorded same-time order.
No future events drive online decisions.

| Representative combined result | Width256 | Width512 |
|---|---:|---:|
| Real Tier-1 visibility faults | 249 | 969 |
| Vector triggers offered / actual predictions | 240 | 960 |
| Known requester evaluations | 0 | 0 |
| Unknown-requester PPC deferrals | 1056 | 3965 |
| Completed proactive PTE services | 0 | 0 |
| Completed LIBRA data migrations | 0 | 0 |
| Unique candidate lifetime accuracy | 235/255 (92.16%) | 865/992 (87.20%) |
| Candidate-instance accuracy | 766/816 (93.87%) | 2432/3005 (80.93%) |
| Completed PTE-prefetch accuracy | 0/0 (N/A) | 0/0 (N/A) |
| Completed speculative data accuracy | 0/0 (N/A) | 0/0 (N/A) |
| Timely local-data page coverage | 0/246 (0.00%) | 0/966 (0.00%) |
| Timely local-data access coverage | 0/6336 (0.00%) | 0/25344 (0.00%) |

The predicting CUs belong to GPUs2/3/4; all data allocations remain onGPU1 in
these modes. Their actual vector demands are remote, providing no eligible
local samples. GPU1 supplies59 /108 counted local units and879 /5068 owner
reports, but those cannot be borrowed as requester estimates. All1056 /3965
PPC evaluations defer for `insufficient_requester_estimate`. Neither the cost
equation nor migration eligibility is reached. MMP/MMAT learn actual L2 misses,
and the original prediction reaches PPC/executor unchanged. No native action
is offered for execution. Allocation eligibility is valid; no migration attempt
is rejected as stationary. This is a correct selective-evidence limitation,
not repaired by inventing counts or changing the algorithm.

There are no proactive PTE/data accuracy populations (0/0), rather than0%
accuracy. Timely coverage is0 with the explicit visibility-control remote-owner
page/access denominators shown. Ordinary demand visibility grants are not PTE
prefetches. Reactive stock migrations are not speculative data prefetches.

### Raw complete workload timing

All entries are simulated ns from time0 through initialization, all kernels,
synchronization and final verification-copy delivery. CPU reference calculations
are host work at that final boundary, not modeled CPU-processing latency.

| Width | Mode | Five raw ns values | Median | Min–max |
|---:|---|---|---:|---|
| 256 | off | 617867, 620941, 618565, 618031, 621271 | 618565 | 617867–621271 |
| 256 | visibility | 61333, 61333, 61315, 61299, 61343 | 61333 | 61299–61343 |
| 256 | count-shadow | 61333, 61389, 61339, 61325, 61351 | 61339 | 61325–61389 |
| 256 | count-pte | 61395, 61333, 61307, 61335, 61333 | 61333 | 61307–61395 |
| 256 | count-migrate | 61327, 61333, 61319, 61313, 61325 | 61325 | 61313–61333 |
| 256 | count-combined | 61331, 61333, 61321, 61311, 61333 | 61331 | 61311–61333 |
| 512 | off | 2398587, 2399715, 2382025, 2382759, 2398587 | 2398587 | 2382025–2399715 |
| 512 | visibility | 162217, 162139, 162589, 162561, 162143 | 162217 | 162139–162589 |
| 512 | count-shadow | 162081, 162563, 162139, 162217, 161397 | 162139 | 161397–162563 |
| 512 | count-pte | 162551, 162139, 162143, 162103, 162081 | 162139 | 162081–162551 |
| 512 | count-migrate | 162513, 162139, 162571, 162081, 162103 | 162139 | 162081–162571 |
| 512 | count-combined | 161933, 162081, 162053, 162551, 162103 | 162081 | 161933–162551 |

Combined versus visibility differs by2ns /136ns in medians, inside observed
run-to-run variation and with no executed LIBRA actions. This establishes no
prefetch benefit. Stock/combined ratios are approximately10.09× /14.80×, but
visibility alone already supplies the difference: stock performs on-touch
physical localization while visibility serves remote mappings. Reporting that
ratio as an MMP/PPC-prefetch speedup would misattribute a demand-policy change.
No reliable LIBRA-attributable net speedup is demonstrated.

### Native traffic, ownership and capacity

| Representative native result | Width256 | Width512 |
|---|---:|---:|
| Stock reactive4KiB copies | 112 | 448 |
| Stock copied/acknowledged payload bytes | 458752 | 1835008 |
| Stock RDMA demand transactions, all paths | 2118 | 8448 |
| Visibility/combined RDMA transactions, all paths | 6186 | 24744 |
| Visibility/combined remote payload bytes | 395904 | 1583616 |
| Stock PMC wire bytes | 1376256 | 5505024 |
| Visibility/combined PMC wire bytes | 0 | 0 |

RDMA totals include instruction/scalar traffic. The full combined P3 streams
separately identify6150 /24600 non-instruction RDMA transactions; they match
visibility controls. A data-only stock network split was not recorded by its
disabled P3 collector and is not inferred from logical-demand locality.
Wire accounting uses the existing actual packet counters, not PPC estimates.

The stock ledger identifies112 /448 actual native page transfers,64 chunk pulls
and4096 acknowledged payload bytes per transfer. Its legacy demand protocol
retains source frames and pins destinations; this is explicitly different from
P9J's supported active lifecycle. Initial allocations and all retained-source/
destination capacity changes reconcile exactly. Missing stock epoch/request IDs
remain null; serialized control observations are not fabricated epoch proofs.
Final input PAs/owners match actual destinations. Output data is independently
CPU verified. No PPC success or source-reclamation claim is attached to stock.

Median observed stock intervals (ns): pre-copy control1966 /1977, driver copy
submission→copy ACK1720 /1736.5, copy ACK→MMU response2 /2, whole migration
control protocol3688 /3467. These are measured native message intervals, not an
exact first-DRAM-read timestamp or summed critical-path slowdown. All individual
intervals, PAs, original allocation bindings and native copy IDs are retained in
`stock-native-ledger.json`.

Visibility and every active mode execute zero data copies, owner transitions,
source releases or repeated policy-selected movement for this application.
P9J's safe retirement/reuse/repeated-move capability remains separately tested.
Capacity stays4GiB per GPU with the original physical layout; data footprint
grows0.5→2MiB, and even stock's retained destinations add only0.4375→1.75MiB
across GPUs. Capacity pressure does not explain these outcomes.

## Final validation and changed files

| Check | Result |
|---|---|
| Separate final `go test -mod=readonly -count=1 ./...` |PASS, Akita29 and MGPUSim34 tested packages|
| Cache discard/queued-ingress and immutable CU retries, focused5-repeat/race checks |PASS|
| Native epochs, clean/dirty copies, four-GPU ACKs, selected destination, delayed-write snapshot, source retirement/reuse/repeated moves and P9B restart overlap |PASS, assertions retained|
| Figure8/MMAT, estimator, Equation2/PPC, TLB/MSHR, PID/allocator/buddy/rollback, visibility and P9C boundary diagnostics |PASS in complete suites and focused checks|
| Final real width512 PTE-mode race run; stationary FIR/Transpose/Convolution races |PASS|
| Original FIR2/4 CPU-reference commands |PASS|
| Original two-GPU shared / four-GPU pairs / four-GPU same-region ISA profiles |PASS;31 /62 /31 genuine physical migrations; every source retired/released correctly|
| Fresh original stationary Transpose512, partitioned FIR4096 and Convolution126 |PASS; correct CPU output and exactly-once requests;300 /3 /0 native mapping confirmations|
| Exact existing live/offline replay |PASS on8 complete fresh streams, including both unified sizes and the genuine active shared profiles|
| Post-control recovery / asynchronous AT fence / full-aperture routing |Expected FAIL, separately BLOCKED; no assertion weakened|
| Original90-run P10A dataset |Unchanged SHA256 seal|

Each positive/negative check has exact command, cwd, exit and wall-time records
under `regressions/`, `final-capacity-checks/`, `workloads/` or the cohort's
`commands.json`. The first failed suite, failed larger capture, earlier complete
runs and development setup mistakes remain separately identifiable. No failed
or incomplete run contributes an accepted performance sample. The final review
also verifies original Transpose/FIR/Convolution ISA bytes against the checkpoint.

Production files changed:

- `akita/mem/cache/writethrough/{controlstage,directory}.go`: complete discard
  boundary, including directory children and incoming queued transport.
- `akita/sim/quiescence.go`: read-only incoming direct-queue predicate.
- `akita/mem/mem/{protocol,retry}.go`: immediate retained-attempt ancestry.
- `mgpusim/timing/cu/computeunit.go`: immutable native shadow retries, updating
  the retained request only on successful send.
- `mgpusim/research/libra/trace/{collector,completion}.go`: valid native CU
  completion and explicit immutable retry attribution.
- `mgpusim/samples/libra-performance/main.go`: same request-ledger correction
  and bounded recording capacity for the one demonstrated larger profile.

Tests update the native observer fixture/control fixture without changing their
safety assertions and add focused discard, identity, receipt, stock-application,
recording-bound and read-only quiescence regressions. Exact paths, hashes and
sizes of source, tests, scripts and documents are in `source-inventory.json`.
No dependencies, ISA, allocator, migration/ownership protocol, algorithm,
physical action executor, hardware constants or scheduling implementation change.

## Remaining limits and next task

P10B fixes the actual native progress and identity defects; it does not make
unknown selective-monitoring evidence known. No natural repeated PPC-selected
move occurs here. Native repeated movement, real frame reuse and selected
non-requester destinations remain independently validated, with genuine shared
ISA controls preserved. General post-control recovery, asynchronous/page-scoped
execution/AT fencing and full-aperture routing remain BLOCKED. Paper-equivalent
faults, translation hierarchy and hardware-counter interrupts remain incomplete;
modeled counters/control callbacks do not establish their physical cost.
Historical P3 stays PARTIAL. These results are not paper-comparable performance.

The smallest useful next task is an explicitly separate **cold distributed-unified
Transpose placement contract**, preserving this GPU1-resident baseline. The
existing stationary distributed width512 profile already produces known
requester estimates and original PPC mappings. However,
`driver/distributor.go` calls `memoryAllocator.Remap`, whose current
`allocateMultiplePagesWithGivenVAddrs(..., false)` deliberately makes pages
non-unified. Merely calling Distribute would therefore lose migration eligibility.
A bounded follow-up should preserve native unified identity/birth/version and
cold-before-CU-admission proof for that explicit placement, then let the unchanged
policy decide. It must not toggle stationary flags or bypass the finalized
mapping/visibility guards. This compatibility work was not implemented in P10B.
No monitoring/policy tuning, eight-GPU expansion or new architecture was begun.

**STOP after P10B.** P10B source remains uncommitted for review.
