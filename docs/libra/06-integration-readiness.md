# Readiness for timed LIBRA after Phase 6

This is a source-based design audit and proposed validation plan. None of the
architectural changes below is implemented in Phase 6. Historical P3 PARTIAL is
unchanged. Standalone MMP/estimator/PPC and offline analytical outcomes cannot
establish real prefetch completion, page coverage or GPU execution speedup.

Priority: Phase6 validation → separately authorized **limited Tier-1 Phase7
shadow** → explicit architecture-enablement gate → Phase8 timed active prefetch
→ Phase9 pilots → Phase10 calibration → Phase11 reproduction. A complete
paper-equivalent Phase7 requires genuine fault/counter observations. Limited
shadow with stock or synthetic triggers must retain its partial Tier-1 label.

## 1. Genuine far faults and per-GPU translation visibility

**Affected source:** `akita/mem/vm/mmu/mmu.go:finalizePageWalk`,
`pageNeedMigrate`, `addTransactionToMigrationQueue`, `processMigrationReturn`;
`akita/mem/vm/pagetable.go`, `protocol.go`, `observation.go`;
`mgpusim/research/libra/trace/{collector,schema}.go`;
`mgpusim/samples/runner/timingplatform.go:createMMU`.

The current global PTE exists for every allocated page. A normal L2 miss walks
that shared table; an absent global PTE panics. The stock trigger is remote,
unified, unpinned on-demand migration, not the paper's missing per-GPU PTE/far
fault. P3 explicitly rejects the unsupported `far_fault` record type. LIBRA needs
a separate learning observation and a genuine demand visibility/fault event.

**Gate:** before complete paper-equivalent P7; explicitly labeled limited P7 can
use the existing stock trigger. Required before faithful P8. **Smallest proposal:**
define PID/page/generation-tagged per-GPU translation visibility and a fault-service
state before adding new MMU topology; identify demand absent-local-translation vs
absent-global-allocation. Emit a typed fault with authentic parent/CU identity
only when that condition is established, and resolve it through explicit mapping
or migration completion. This requires review, not renaming an existing hook.

**Tests/dependencies:** local miss with existing visibility, owner-preserving
remote demand mapping, genuine missing-local-PTE fault, coalesced waiters, stale
responses, PID isolation, capacity failure and backpressure; depend on explicit
mapping service (#3), migration lifecycle (#4), and runtime interface (#12).

## 2. Local-page counters and threshold/ring-buffer events

**Source:** `timing/cu/{defaultcoalescer,vectormemoryunit,scalarunit}.go`,
`akita/mem/vm/addresstranslator/addresstranslator.go`, `tlb/tlb.go`,
`mgpusim/research/libra/trace/collector.go:Attach`,
`estimator/estimator.go:Observe/Sample/Drain`, `mmp/monitor.go`.
There is no modeled NVIDIA access-counter register, interrupt or ring buffer.
P3 demand sends are coalesced attempts; they may be remote or replayed. They
cannot establish the paper's per-local-memory-access lookup population. Current
proxy admission uses earlier observed owner snapshots and excludes unknowns.

**Gate:** limited P7 may observe proxy counts explicitly; faithful P7/P8 needs a
reviewed counter model. **Proposal:** first add an opt-in read-only counter at a
precisely selected local physical service/translation observation, keyed by
PID/page/GPU/generation, reconcile retries/coalescing and known owner. Then a
separately approved timed threshold notification/ring service with finite capacity,
overflow policy and latency. Preserve monitor acquisition before sampling and
stale generation rejection. No prediction may increment its own evidence.

**Tests/dependencies:** lane coalescing, hits vs misses, cached accesses, replayed
send vs completed demand, local vs remote, threshold/residual, saturation,
replacement/reset, delayed notification and buffer backpressure. Depend on
owner/frame generations (#4), authentic origin (#1/#12) and parameter decisions
(#11). A read-only approximation still differs from NVIDIA hardware semantics.

## 3. Proactive PTE-only operation

**Source:** `mmu.go:doPageWalkHit/sendTranlationRsp`,
`addresstranslator.go:parseTranslation`, `tlb.go:parseBottom/handleTLBFlush`,
`mgpusim/driver/driver.go`, `mgpusim/protocol/driverprotocol.go`.
Current demand translation can preserve a remote owner. It is not proactive,
and there is no command/admission/completion contract corresponding to
`uvm_va_block_map(.)`. Offline `MapRemotePTEOnly` confirms only logical state.

**Gate:** design/observation before full P7; functionality before P8.
**Proposal:** explicit PID/VPN/requester/generation mapping request with finite
queue and correlated acknowledgement. Use the actual translation hierarchy,
leave owner/PA/data unchanged, track invalidation epochs and distinguish PTE
visibility from optional TLB fill. Do not directly seed a TLB as a shortcut.

**Minimum test:** GPU1-owned 4096-byte nonzero page; issue proactive mapping for
GPU2 without demand; observe nonzero control/translation latency and a correlated
completion; assert unchanged owner/PA/data, zero PMC bytes and later correct
remote demand. Also test demand before completion, duplicate/stale mapping,
concurrent migration, invalidation and failure. Depend on #1/#4/#12.

## 4. Repeated movement, source frames and capacity

**Source:** `mmu.go:pageNeedMigrate/processMigrationReturn` (IsPinned);
`driver.go:preparePageForMigration/sendShootDownReqs/processPageMigrationRspFromCP/prepareRDMARestartReqs`;
`driver/internal/{memoryallocator,devicememstateinterface,device}.go`;
`timing/rdma/comp.go:fullyDrained`; `timing/pagemigrationcontroller/pmc.go:processWriteDoneRspFromMemCtrl`;
`akita/mem/vm/pagetable.go`, TLB/control protocols.
Migration permanently pins a page. Destination allocation replaces the live
mapping without proving old physical-frame reachability has ended. Past-owner
tracking is VA-only and does not enumerate every translation holder. Repaired
OOM allocation is atomic but still panics; no eviction/fallback/cancel protocol.

**Gate:** conservative single-move P7 shadow is possible; repeated/capacity P8 and
paper oversubscription require a separate lifecycle repair gate.
**Smallest coherent proposal:** serialized PID/alignedVA/migration-generation
record with retained source **physical frame token**, destination reservation,
all holder invalidation acknowledgements, ingress/in-flight physical-request
quiescence, dirty-write drain and copy write-ACK completion. Commit destination
visibility, restart protected demand, then release the old physical token only
when every old-epoch reference is unreachable. Never Free(VA) after VA points to
the destination. On failure cancel destination reservation, preserve the source
mapping/data and service waiters. Unpin/rearm only after these guarantees hold;
add bounded admission/cooldown policy separately.

**Tests:** original P2E independent MMU clients, delayed third-GPU old-PA reads,
dirty cache writes during barriers, stale TLB responses, network ingress, multiple
PIDs/same VA, partial copy/OOM/cancel/timeout, exactly-once demand completion,
reuse old frame with recognizable new contents, bounded-capacity accounting and
GPU1→2→1→2 dirty ping-pong. Depend on #1/#3/#12. Removing pinning alone is unsafe.
Current analytical retention consumes destination capacity without crediting the
source; ideal reclaim is only a separately labeled hypothetical sensitivity.

## 5. CPU residency and first touch

**Source:** `driver/internal/memoryallocator.go:AllocateUnified/allocatePages`,
`driver/internal/device.go`, `devicememstateinterface.go`,
`driver/driver.go:preparePageForMigration`, `samples/runner/timingplatform.go`,
`timing/pagemigrationcontroller/pmc.go`, driver/PMC protocols.
Device0 is CPU bookkeeping. Unified initialization starts on GPU1; no timed
CPU-resident demand fault, CPU memory controller/network endpoint or CPU→GPU
first-touch page service is validated. PPC's CPU0 branch is standalone logic.

**Gate:** P7 GPU-resident shadow does not require this; paper-fidelity P8 and
oversubscription do. **Proposal:** explicit host backing/storage and mapped
physical range, CPU memory/network endpoint, allocation placement and actual
CPU↔GPU copy/visibility protocol. Keep host memcpy initialization distinct from
first-touch demand migration. **Tests:** nonzero/dirty host page, GPU1 and GPU2
first touches, single placement, remote mapping after first touch, eviction back
to CPU, capacity rollback, concurrent faults and byte/latency accounting.
Depend on #1/#4/#7/#12; no fake GPU0 request source.

## 6. Translation hierarchy and GMMU organization

**Source:** `samples/runner/{timingplatform,r9nanobuilder,shaderarray}.go`,
`akita/mem/vm/{mmu,tlb,addresstranslator}/`, `pagetable.go`.
Current vector CU L1 and shared scalar/instruction L1 feed GPU L2, then one
platform MMU/page table. L2 has an unusually large 1,048,576-entry configuration.
Paper TableIII uses L1/TPC, L2/GPC and GPU L3 (16/128/1024 entries), subentries,
LRU, 1/10/40-cycle lookups, per-GPU GMMUs and eight walkers/100 cycles per level.
The sparse pilot misses reflect the present hierarchy, not missing trace data.

**Gate:** Tier-1 P7/controlled P8 can retain L2 last-level proxy if explicit;
paper reproduction needs independently validated reconfiguration. **Proposal:**
first specify exact private/shared visibility and walker service (#1), then build
and validate an actual hierarchy with MSHR correlation and capacity/replacement;
never add a decorative L3 event name. **Tests:** per-level miss/hit/merge counts,
known working-set reach, walker saturation, cross-GPU PTE isolation/invalidation,
CU identity and dependent latency. Depend on #1/#3 and baseline preservation.

## 7. Compute, caches, DRAM and fabric fidelity

**Source:** `samples/runner/r9nanobuilder.go:MakeR9NanoGPUBuilder/buildL2TLB/buildL2Caches/buildDRAMControllers`;
`shaderarray.go`, `timingplatform.go:createConnection/createMMU`,
`akita/noc/networking/pcie/`, memory/cache builders.
Checked defaults: 16×4=64 GCN CUs/GPU, 1GHz, 64-byte lines, 4096-byte pages,
2MiB 16-way L2, fixed4GiB/GPU, PCIe-v3×16 connector/switch latency140.
Paper: 108SMs/GPU, 1GHz, L1D64KiB4-way/L1I32KiB4-way, L2 2MiB8-way,
GPU DRAM70% of application footprint, GPU-GPU NVLink3 300GB/s,
CPU-GPU PCIe-v4 32GB/s. ISA/SM≠CU equivalence is unestablished. Do not equate
TBNP64KiB logical block with the physical translation page. Page granularity for
paper reproduction needs confirmation rather than silently switching pages.

**Gate:** parameter fidelity/calibration before comparative paper-level claims;
link/memory contention tests before credible P8 costs. **Proposal:** separate
reviewed parameter profile, measured effective links/latencies/queues and actual
resource scaling. **Tests:** one/two-way saturated bandwidth, hop latency,
concurrent PMC+RDMA contention, page-size sweep, cache working sets, per-GPU
capacity pressure, correct outputs under each profile. No parameter is tuned to
force200 remote accesses or published speedups. Depend on #4/#5/#6/#10.

## 8. Timing uncertainty

**Source/evidence:** `akita/sim/{eventqueue,serialengine,port,portowner}.go`, `mgpusim/driver/driver.go:runEngine`, component port
registration; existing P2R `port-order-probe.go`, P3 engine-order traces.
P1 observed12523/12559ns; P2R workload12534,12559,12559,12524,12559ns; P3 off/on
cohorts and migration intervals vary. Small equal-time map/port-order probe shows
multiple orders without lost completions. Exact FIR causal attribution remains
unproven. Offline replay preserves the captured order; this does not make the
live engine deterministic.

**Gate:** limited shadow can report authentic variance; comparative timed
speedups require a dedicated diagnostic and stable ROI/uncertainty protocol.
**Proposal:** bounded event-admission/request-parent/command-boundary observation
in an isolated reproducer, controlled equal-time ordering inputs and repeated
untraced controls. Identify first divergence and functional effect before any
scheduler change. **Tests:** exact microbench repeatability, pending completion
counts, per-CU learning sequences vs global interleaving and time-window estimates.
Dependencies include #7/#11; no global sorting/tie-break change is authorized.

## 9. Published policy comparators

**Source:** read-only `GRIT:mgpusim/research/grit/{grit,stats,trace,grit_test}.go`,
`GRIT:mgpusim/cmd/grit-replay/`, plus current `research/libra/replay/model.go`.
The GRIT branch is a small analytical demo with illustrative40/8 costs and a
loader that drops authentic CU identity. It is not timed HPCA GRIT. Current
LIBRA analytical no_migrate/on_touch/access_counter are explicitly simplified
comparators; optional oracle is a finite-stream simplified-objective bound.
No timed Forest/HOPP/TBNP implementations were found in the checked-out modules.

**Gate:** P6 diagnostics are sufficient for standalone validation; reviewed
functionally correct timed comparators required before Phase9/10/11 published
comparisons. **Proposal:** audit author artifacts or request them from authors
(user-controlled contact), record commit/license/input/config and port one
validated comparator at a time through the same future event contract. Availability
from authors is unverified, not promised. **Tests:** policy golden scenarios,
identical inputs/ROI/cost definitions, real data correctness and actual traffic,
queue contention and independent metric denominators. Depend on #1–#8/#10.

## 10. Workload fidelity and datasets

Paper §V/TableIV uses AMDAPPSDK/Hetero-Mark/SHOC/DNN-MARK default inputs, four
GPUs and the per-GPU footprints below. Exact suite revisions/input dimensions,
partition scripts and initial placement snapshots are not published in the local
paper. They must be obtained/recorded before reproduction; similar names do not
establish matched workloads. Present kernel ports and small pilots follow.

| Paper abbreviation / workload | Paper MB footprint per GPU (as labeled) | Checked source availability / matching limit |
| --- | ---: | --- |
| SC simple convolution |32| amdappsdk/simpleconvolution; revision/input match unverified |
| C2D convolution2D |23| dnn/layer_benchmarks/conv2d; suite equivalence unverified |
| MM matrix multiplication |8| amdappsdk/matrixmultiplication |
| MT matrix transpose |16| amdappsdk/matrixtranspose; pilot width128, GPUs1/2 |
| FIR finite impulse response |38| heteromark/fir; pilot length1024, GPUs1/2 |
| ST stencil2D |8| shoc/stencil2d |
| IM2COL |20| dnn/layer_benchmarks/im2col |
| FFT |12| shoc/fft |
| LeNet |6| dnn/training_benchmarks/lenet; matching DNN-MARK version unverified |
| VGG16 |55| dnn/training_benchmarks/vgg16; workload equivalence unverified |
| BS bitonic sort |7| amdappsdk/bitonicsort |
| BERT-T tiny |68| matching benchmark not found |
| BERT-M mini |136| matching benchmark not found |
| BERT-ME medium |272| matching benchmark not found |
| BERT-B base |544| matching benchmark not found |
| GPT2-M mini |65| matching benchmark not found |
| GPT2 |196| matching benchmark not found |
| BFS |8| shoc/bfs; explicit1024-node graph pilot, GPU1 only |
| PR page rank |8| heteromark/pagerank |
| MIS independent set |4| matching benchmark not found |
| SSSP shortest path |14| matching benchmark not found |
| SPMV |14| shoc/spmv; matching matrix dataset unverified |
| KM k-means |33| heteromark/kmeans; matching dataset unverified |

Paths above are under `mgpusim/benchmarks/`. Current P3 verified traces have
page4096, GPU-resident initialization, actual CU identity; FIR13/11, MT54/52,
BFS40/29 total/data L2 misses. BFS uses a saved deterministic graph at
`results/libra/p03/validated-metadata/bfs-1024.txt`; no paper-equivalent dataset
claim. Only these three workloads were used here, not23 matched applications.
**Gate:** pilot selection before P9; versions, dimensions, partition, datasets,
footprints, placement and verification manifest before P10/11. Validate each
kernel against its independent reference, then memory pressure and repeatability.
Depend on capacity/CPU support (#4/#5) and architecture/cost profiles (#6/#7).

## 11. Standalone assumptions needing sensitivity or specification

**Source:** `mmp/{config,monitor,triggered_table}.go`,
`estimator/estimator.go`, `ppc/{types,coordinator,lifecycle}.go`,
`replay/{config,scoring,model}.go`.
First learned monitoring page is a functional stand-in for selected prefetched
pages. Threshold4 is a test assumption; no interrupt cadence exists. IV-B8-bit
access fields conflict with IV-F10-bit wording; default bound255 is functional.
Per-GPU future counts use latest causal CU report, not sum. Trigger table clears
on explicit epochs; PPC shift1/last-report replacement/owner-preferred ties and
FIFO waiters are named assumptions. No PPC CPU processing, interrupt, messaging,
queue delay or prefetch resource latency is modeled. Smaller offline budgets
explicitly change the MMP depth threshold; comparison does not pad candidates.

**Gate:** preserve assumptions in limited P7; specify timed maintenance/resources
before P8; sensitivity and paper-author clarification before reproduction.
**Proposal/tests:** one factor per experiment, fixed prefixes and common budgets,
monitor selection after actual prefetch completion, delayed sampling, counter
saturation, CU-interleaving sensitivity, maintenance interval and cold start,
PPC/interrupt queue admission under backpressure. Offline scorer lifetimes now
use explicit diagnostic process epochs; fixed analytical placement scenarios
require fresh runs across process/workload boundaries. Timed context reuse needs
actual generation/ownership synchronization, not reuse of those diagnostic epochs. Do not tune to81.8% accuracy.
Depend on #2/#8/#12; no Phase6 architectural tuning.

## 12. Proposed simulation-side decision contract (draft only)

**Source boundaries:** current `pipeline.Connection`, `ppc.Decision/Outcome`,
`mgpusim/driver/driver.go`, `mgpusim/protocol/driverprotocol.go`,
`timing/cp/commandprocessor.go`, `timing/pagemigrationcontroller/pmc.go`,
`akita/mem/vm/protocol.go` and MMU/TLB control responses.
No offline proposal has a live simulator endpoint. `migration_complete` P3
observation names copy-ack/final-MMU flags, not necessarily the last RDMA restart
ack; active integration must define its exact completion boundary explicitly.

**Gate:** interface design and passive logging for limited P7; reviewed active
implementation and tests before P8. Proposed request: unique action/request/
parent ID, PID/page/requester/originCU, expected owner+mapping generation,
initiating vs speculative role, destination, kind and evidence. Admission returns
accepted/pending/rejected with bounded backpressure. Execution must not acknowledge
success before data/control barriers are complete. Responses carry exact IDs,
observed source/destination/epoch, completed bytes and simulation timestamp.

| PPC decision | Proposed future executor responsibility |
| --- | --- |
| Migrate | reserve destination; drain/invalidate/flush; copy/ACK; commit mapping; restart; correlated success/failure; physical source retirement handled separately |
| MapRemotePTEOnly | unchanged owner/data; obtain verified remote translation through actual service; correlated mapping visibility completion |
| NoOp | acknowledge existing verified owner/mapping state, no network/data fabrication |
| Defer | retain demand/waiter or retry under defined trigger, no silent completion or omitted opportunity cost |
| Reject | explicit capacity/unsupported/stale response; preserve existing page/data and reservations |

Pending and completed are separate. Exact duplicate issue/outcome is idempotent;
late/stale completion must not finish a newer generation. Cancel/timeout releases
only owned reservations and does not free a still reachable source. Explicit
resume retains original demand identities and reevaluates current state. **Tests:**
all P6C05/C07 cases through real ports, full queues, partial copy, simultaneous
requesters, late completion after reset, dirty bytes, retained waiters, failure
rollback and full enabled/disabled baseline preservation. Depend on #1–#5/#8/#11.

**Readiness verdict:** bounded, explicitly labeled Tier-1 shadow wiring can be
reviewed next after P6 approval. Full timed active LIBRA and paper reproduction
remain blocked on these dependencies. Do not begin Phase7 or remove pinning as
part of this audit.
