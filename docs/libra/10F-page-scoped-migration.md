# P10F page-scoped migration safety investigation

Working contract, written before production changes. The P9J global protocol
remains the supported migration path. No page-scoped mode is enabled by this
contract.

## Required cut

For the existing native token `(PID, VA, allocation birth, mapping version,
epoch, source GPU/PA, destination GPU)`, a page-scoped snapshot may begin only
after all of the following hold together:

1. Every CU/ROB/AT path preserves logical requests but closes new physical sends
   using that old binding. A delayed translation must be revalidated at send;
   holding its response must not prevent another page's response from advancing.
2. Requests accepted by a sender before closure remain part of the cut, even
   when absent from the receiving component's transaction arrays. Their real
   descendants must complete, including cache misses, evictions, RDMA and DRAM.
3. Closure includes **victims**, not just the address of the initiating demand.
   An unrelated B miss can evict dirty A after A's last logical demand completes.
   A must have no dirty resident line, dirty victim, queued writeback, pending
   fetch capable of reinstalling A, or unacknowledged physical write at snapshot.
4. Cache/TLB control preserves unrelated requests, MSHRs, directory state and
   responses. A whole-cache reset is admissible only with the existing global
   CU shadow/replay contract; it is not a lossless page-scoped operation.
5. The existing source PMC authorizes only the exact active copy lifetime,
   retains accepted source reads until their actual responses complete, and
   acknowledges all64 source chunks and4096 destination bytes.
6. Commit follows the actual snapshot and complete copy. Resumed A demands use
   the current authoritative mapping and retain original logical ancestry.
   Source release requires all old physical producers and descendants excluded,
   the original checked allocator release, and stale-pull protection after reuse.
7. Unrelated B activity is permitted throughout. A global `PhysicalIdle()`
   observation is insufficient as a page-scoped predicate: it either blocks B
   or prevents migration from completing while B is active.

The migration remains serialized at the existing controller. No algorithm,
ownership table, cost, hardware parameter, timeout or analytical copy replaces
the original production mechanism. If the above cannot be established through
the native interfaces, the new mode must remain unavailable; global source
retirement/reuse and the sealed P10E results remain valid within their contract.

## Entry checkpoint

P10E was reviewed against `6278401a6c6ebb8bcde359b4d521f3e24c428755`.
All sealed review hashes matched. Fresh application, P10D lifecycle and original
pipeline tests passed in three packages. The14-file P10E checkpoint is
`ea9a454551817247bbed93d08baad7d6155fb5dd`.
Bulk traces, binaries, archives and the pre-existing deletion of
`results/libra/RAW_EVIDENCE.md` were excluded. No historical cohort was rerun.

## Result and activation decision

**BLOCKED — the native interfaces do not establish lossless page-scoped
physical-reference closure and dirty-state retirement.** No page-scoped mode,
early restart, partial fence, release certificate or production timing change
was enabled. This phase does **not** complete the requested asynchronous
capability. The strict P9C physical-send requirement still fails. The new
diagnostics passing means the counterexamples reproduce, not that a page-scoped
protocol passes.

The missing mechanism is a joined, page-selective **producer, cache-victim and
transport barrier**. It must preserve unrelated MSHRs and responses while closing
every old-source producer. The current global discard/replay commands cannot be
used for that barrier with live CUs. This is not an impossibility claim about
MGPUSim: relevant PAs and native identities exist. Implementing the missing
lossless control semantics across these components remains necessary. An AT-only
patch, a target-demand counter or a different retirement predicate would not
complete it. No incomplete implementation is presented as that mechanism.

## Source-level boundary audit

| Existing path | Available identity / protection | Missing page-scoped guarantee |
|---|---|---|
| `mgpusim/timing/cu/computeunit.go`, `timing/rob/rob.go` | Original requests, immutable retry ancestry, whole-CU shadow/replay and ROB correlation | Flush pauses the entire CU and clears the ROB's complete transaction map. Unrelated B cannot remain live while relying on this discard/replay contract. |
| `akita/mem/vm/addresstranslator/addresstranslator.go` | Original logical request, correlated translation response and physical child until its response | `parseTranslation` uses the correlated old response's PA without native revalidation at send. `handleFlushReq` removes all translations; restart clears all three ports. Holding only A's stale response at the FIFO head also obstructs B. |
| `akita/mem/vm/tlb/tlb.go`, `tlbmshr.go` | Native binding/grant validation on lookup/fill/response, per-PID/VA resident invalidation, exact miss ancestry | An addressed flush additionally resets **all** MSHRs, clears the responding entry and pauses the TLB. Restart drains all top/bottom traffic. A VA list is not a lossless selective control. |
| `mgpusim/samples/runner/shaderarray.go` | Vector and scalar ATs precede physical L1 caches; instruction L1 precedes its AT and uses virtual tags | A PA-only fence does not describe the instruction-cache side. Its existing MSHRs can own logical requests that have not reached translation. Preserve those requests and unrelated instruction fetches; do not impose whole-cache discard on live CUs. |
| `akita/mem/cache/{writearound,writethrough}/controlstage.go` | Existing transactions, MSHRs, directory and queued messages | `FlushReq` has no page selector. Even with `DiscardInflight=false`, the completed control hard-resets the directory/MSHR/pipeline and consumes queued unrelated ingress. This requires global replay. |
| `akita/mem/cache/writeback/{directorystage,bankstage,writebufferstage,flusher}.go` | Original demand address, **separate victim/evicting address**, fetch and eviction children, real dirty-write ACKs | A B miss can create an A writeback after A demand completion. A selective join must inspect victims, resident dirty lines, fetches, banks, pending evictions and outgoing sender queues. Existing flush waits all transactions, scans all dirty blocks and resets the whole directory/MSHR. |
| `akita/sim/{directconnection,quiescence}.go` | Accepted sender queues and receiver queues; global direct-link inspection | An accepted A send remains reachable after mapping closure. Current idle queries cover an entire connection. Addressless responses need correlation to their accepted physical parent, not classification by the current PTE. |
| `mgpusim/timing/rdma/{comp,quiescence}.go` | Paired inside/outside request IDs, PA/data, P9I transport-inclusive global idle | Supported drain waits the global predicate and then pauses all L1 ingress. Keeping B live requires an A-specific join across accepted parents and incoming transport. Clones do not carry native allocation birth/version. PA remains usable before reuse, provided every old producer is actually closed. |
| `akita/mem/dram/{memcontroller,quiescence}.go` | Actual accepted transaction and write-to-storage before matched write completion | Existing idle is global. There is no page-specific joined admission/retirement contract. An empty receiver does not exclude a request queued upstream. |
| `mgpusim/timing/pagemigrationcontroller/{source_lifetime,pmc,migrationepoch}.go` | P9J exact token/port/PA/span admission;64 source chunks; all accepted source descendants and real destination write ACKs | This protection already works. It does not close ordinary AT/cache/RDMA producers. It must remain part of any new scoped barrier. |
| `mgpusim/driver/migrationepoch.go`, `timing/cp/migrationepoch.go` | Four-participant ID/source/token/stage joins and complete copy before restart/commit | Closure means **global** CU/AT closure; final shootdown means global cache/TLB flush. Those ACKs cannot truthfully certify a new page-only protocol merely by omitting their children. |
| `akita/mem/vm/{migrationepoch,migrationlifetime,demandvisibility_epoch}.go`, allocator | Current allocation/mapping authority, closed grants, staged ownership, checked source release and repeatable lifetime | `RetireSource` explicitly requires global physical idle and actual source-PMC completion. Replacing that predicate by "A demands complete" would omit dirty descendants; allowing B while retaining it prevents retirement. |
| Existing active executor / P10D Resume | Original prediction, requester/selected destination, real native outcome and deferred-request lifecycle | Correct policy completion cannot compensate for an incomplete physical barrier. No executor or PPC change is warranted before native scoped safety exists. |

These observations are source facts, not invented hardware costs. Physical PID0
is the existing physical-address convention. Missing native birth on a physical
packet alone is **not** a proof that the task is impossible: a closed-producer,
fully drained old-PA lifetime could suffice before reuse. That complete closure
is precisely what is missing from the selective interface.

The original [LIBRA paper](../../LIBRA.pdf), II-A/IV-C/VI-B, assumes native UVM
ownership and migration support and discusses pipeline/cache/TLB work and data
transfer as migration overhead. It does not specify the physical-send fence,
lossless cache control or acknowledgment contract for this R9 checkout. Those
conditions must follow from the actual source; the paper's performance result
cannot authorize an early release or stand in for a simulator event measurement.

## Reproducers and what they establish

1. **Original P9C failing-first requirement**, unchanged:
   `TestP9CRequireEpochFenceBeforePhysicalSend` with
   `-tags=libra_page_scope_experimental` exits1 for both read and write. A real
   translation validates before native Begin, fails the same native validation
   afterward, yet the AT sends `0x100001040` when global discard is omitted.
   No corresponding asynchronous configuration is accepted as supported.
2. **Accepted physical sender queue**, new:
   `TestP10FAcceptedPhysicalSendSurvivesMappingClosure` uses the actual AT parser,
   four-GPU epoch authority, real ports and a backpressured DirectConnection.
   The AT accepts a valid response and sends A while the receiver is full.
   Begin invalidates the old mapping. Releasing the unrelated backpressure
   delivers the **already accepted** old A packet, without any new AT send.
   Original logical and physical IDs remain paired, and `PhysicalIdle` correctly
   remains false. The test neither deletes the request nor claims it retired.
3. **Unrelated B creates a dirty A descendant**, new:
   `TestP10FUnrelatedMissProducesTargetWriteback` uses an actual writeback cache,
   actual connections and the existing ideal memory controller/storage. A
   one-line test cache makes victim selection deterministic; it is not a hardware
   profile or a performance measurement. A's real write completes once; the
   transaction lists become empty and `PhysicalIdle()` is true while A remains
   dirty. Native Begin closes A's mapping. Only a new B read is then submitted.
   Both an unrelated B read and an unrelated B write evict A and create a real
   physical A write and matched backing-memory ACK. Requested read bytes, the
   modified B cache contents, and each B response are checked. Representative isolated IDs:
   A demand1 completes before cut16ns; B demand24 creates victim write43 at33ns;
   its actual ACK is retrieved at135ns. Backing bytes change `0x11` to `0x27`.
   No copy is performed in this fixture, and no "snapshot" or frame release is
   inferred. The copy would have to wait for that descendant.
4. Existing P9C TLB and writearound tests reproduce loss of unrelated B
   MSHR/queued-ingress state under whole-component controls. Existing P9H/P9I
   tests retain writes through the actual matched physical ACK. P9J native tests
   exercise the safe global closure, snapshot, full copy, retirement, real frame
   reuse, dirty repeated1→2→3→1 movement and selected-destination handling.

The new boundary tests pass20 repetitions under race detection. The original
strict fence test remains a **failing capability requirement**, separately
recorded. A test fixture's read/write completion is not evidence of GPU ISA
computation overlap.

## Why no partial protocol was activated

The first unsatisfied cut is at AT physical send. Repairing that alone still
leaves already accepted sender traffic and dirty A victims produced by B. Using
the existing flush for those victims deletes unrelated live translation/cache
state; waiting for its all-transaction predicate can instead wait on logical
misses whose A translation is deliberately held until commit. Releasing CUs
early does not resolve these dependencies.

A correct implementation needs an end-to-end lossless selective operation on the
existing components, not a renamed global ACK. Its minimum work is native-bound
AT send validation with preserved/woken logical requests; target-aware TLB and
cache control preserving B state; an eviction-aware transport-inclusive A join;
and a checked scoped retirement receipt integrated with the existing epochs.
The instruction cache's virtual side and writeback victims must be included.
This is a coupled change to current discard/replay semantics, not a proven local
flag adjustment. This phase has **not implemented or validated that change**.

The smallest next implementation target is that lossless page-selective
closure/flush operation, tested against both new counterexamples before wiring
it into the driver. It must then satisfy the entire requested dirty/copy/reuse/
repeat/real-kernel matrix within the same coherent implementation effort. No
second controller, owner table, predictor, estimator or PPC is needed.

## Required capability matrix

| Requirement | Supported global reference | New page-scoped mode |
|---|---|---|
| Pre-cut old writes, sender queues, dirty writebacks | Existing real native tests retained | BLOCKED at selective producer/victim/transport join |
| All four GPU participants and wrong/duplicate/stale/missing ACKs | Existing token/source/child joins retained | No scoped ACK contract; BLOCKED |
| Unrelated reads and writes during the actual copy | Global GPUs remain paused | NOT ESTABLISHED |
| A demand during copying; exactly-once logical retry | Existing global waiter/shadow tests retained | No lossless scoped hold/rebind path; BLOCKED |
|64 source chunks,4096 acknowledged bytes; stale PMC pulls | Existing P9J lifetime tests retained | Not exercised under scoped operation |
| Actual released frame reuse and stale-message rejection | Existing global native reuse tests retained | NOT ESTABLISHED |
| Clean/dirty repeated1→2→3→1; requester!=destination | Existing controlled global tests retained | NOT ESTABLISHED |
| Useful ISA CU progress strictly inside copy | Zero in sealed P10E active runs | No valid scoped run; NOT ESTABLISHED |

No failing test was weakened, hidden or reclassified as a passing implementation.
General post-control recovery and full-aperture routing remain separate BLOCKED
capabilities. Historical P3 remains PARTIAL. Native repeated movement remains
supported within the serial global lifecycle; this phase does not revoke it.

## Validation and measurements

Exact commands, expected and actual exits, and logs are in
`results/libra/p10f/validation-plan.json` and `validation/commands.json`.
The initial transport fixture had a Go test compilation error from assigning
`*sim.SendError` to `error`; it was corrected in the test. Both first and corrected
logs are retained. It was not a production regression or a safety-test result.

No fresh four-mode×five performance cohort was run: a page-scoped correctness
pilot cannot pass, so its performance column is **BLOCKED**, not a substituted
global run. P10E's sealed raw dataset is unchanged. Its global result remains62
copies,28 useful timely speculative copies,28/28 data accuracy,43.75% timely
coverage,62 real releases and512 RDMA requests per combined run. Historical
medians are3,810,381ns stock,3,676,571ns visibility and3,848,149ns global combined.
Those are **P10E measurements**, not measurements of an asynchronous implementation.
No pause duration was subtracted analytically and called a measured speedup.

| Fresh validation | Outcome |
|---|---|
| Complete Akita Go suite | PASS,29 tested packages |
| Complete MGPUSim Go suite | PASS,34 tested packages |
| New AT sender and dirty-victim tests, race×20 | PASS for read/write variants; reproduces missing scoped guarantees |
| Existing AT/TLB/cache/transport diagnostics×5 | PASS as diagnostics; no assertion weakened |
| Native lifecycle, P9B joins, P10D Resume/cancellation, driver/CP/RDMA/PMC focused races | PASS |
| VM/MMU/TLB repair and cold distributed-unified allocation races | PASS |
| Original MMP/Figure8, MMAT, causal estimator, PPC Equation2 and trace/pipeline races | PASS |
| Strict P8F retirement and repeated-migration requirements on supported lifecycle | PASS |
| Original two-/four-GPU FIR CPU-reference checks | PASS |
| Original FIR/Transpose/Convolution, immutable retries, native selected destination and allocation tests | PASS in full suites and checkpoint checks |
| Exact replay of the representative sealed P10E active stream | PASS, entire audit plus counter/estimator/MMAT/PPC state |
| Strict asynchronous AT-send fence requirement | FAIL / BLOCKED, expected exit1 retained |
| General post-control recovery requirement | FAIL / BLOCKED, expected exit1 retained |
| Full-aperture routing requirement | FAIL / BLOCKED, expected exit1 retained |

The main validation journal contains15 commands:12 successful ordinary/proven
capability commands and3 explicitly expected failing capability commands.
The final read/write victim extension has an additional20-repeat race log.
Those failures are not counted as passing implementations.

One fresh global-reference run uses the frozen executable SHA256
`8a6ad1a0e6bf9d5b84c9c070fa27440e86eab364fe47e51d9ca81a659cbd4ec0`.
Original production source hashes match P10E; only two Go test files were added.
Exact argv/exits are in `global-reference-plan.json` and
`global-reference-commands/commands.json`. `verify-global.py` reuses P10E's
native token/ACK/capacity checker rather than a new protocol or replay engine.

| Fresh global reference, correctness only | Actual result |
|---|---:|
| CPU-verified values / useful ISA launches |589,824 /576|
| Exactly-once logical completions |193,564|
| GPU1/2/3/4 launches |32 /256 /32 /256|
| GPU1/2/3/4 verified values |32,768 /262,144 /32,768 /262,144|
| Original migration proposals |68 =62 completed +4 pre-control failures +2 cancellations|
| Initiating-demand / speculative completed moves |34 /28|
| Completed speculative data accuracy |28/28; each completed before destination demand and later used locally|
| New PTE accuracy |N/A (0/0)|
| Actual copied/acknowledged bytes |253,952 =62×4,096|
| Checked retired/released source frames |62; native PA/birth/version and per-GPU capacity checks pass|
| Demand RDMA requests |512|
| CU completions strictly inside copy intervals |0 across all62 copies|
| Complete simulated workload time |**3,849,967ns**|
| Full live/offline replay |PASS: stream, entire audit, counter, estimator, MMAT and PPC state|

Useful vector-request, initial-mapping, output and per-GPU work signatures match
the sealed P10E reference. The complete native ledger validates all four GPUs'
closure/drain/flush/restart joins, exact response/source/epoch identities, copy
bytes, authoritative owner transitions, source release and final capacity. The
28 speculative operations retain original policy provenance and later local uses.
The raw logical/causal streams are retained under `global-reference/four-pairs/`;
`native-global-ledger.json` and `global-reference-summary.json` are compact receipts.

This single global regression is **not** a new matched performance cohort and
does not establish a performance delta versus P10E, stock or visibility. No new
page/access coverage comparison is scored without that cohort. The historical
P10E coverage denominators above remain explicitly historical. No native copy
or page-scoped run is simulated by postprocessing or by replay.

## Exact implementation scope

- Added two focused test files, `page_scope_transport_test.go` and
  `page_scope_victim_test.go`, in the existing AT and writeback packages.
- Added this report, the STATUS entry, and compact command/review evidence.
- **No P10F production source changed.** Original MMP/MMAT/estimator/PPC,
  P10D Resume/PTE cancellation, P9J source-PMC protection, allocation/lifetimes,
  hardware, costs, thresholds and native timing remain unchanged.
- No new migration mode is advertised, no source-release guard is relaxed,
  and no asynchronous computation or net LIBRA speedup is claimed.
