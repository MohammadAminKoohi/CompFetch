# P10M remote-cache and counter fidelity

**PASS — bounded opt-in remote-data fidelity and counter/owner audit. No net LIBRA speedup.** Existing R9 caching and global migration remain default. Historical Phase3 remains PARTIAL.

## Architectural contract established before implementation

The original `LIBRA.pdf`, Introduction (printed p.2237), explicitly says that data fetched from another GPU cannot be cached because coherence is absent; migration enables local cacheable accesses. It does not specify individual cache levels, write allocation, transaction merging, home-cache bypass, or a coherence protocol. Section IV-B4/Fig.11 specifies GPU page-local lookup counters and threshold reports; IV-C/Fig.12 specifies the unchanged access-count benefit equation. This experiment must distinguish those statements from implementation choices.

The bounded interpretation under investigation is **no requester retention of remote scalar/vector data**. Physical locality uses the existing L1 low-module finder: a destination of that GPU's RDMA ingress is remote; a destination of its own L2 is local. PTE readiness is not locality. Both requesting data caches must bypass their directory and resident fills for remote data. Local physical data retains normal caching. The owner's L2 remains the local authoritative service point, including dirty data: bypassing it to DRAM would violate the existing write-back contract. This does not assert that the paper specifies a home-cache policy.

Existing same-wave cache-line coalescing remains enabled. Separate coalesced remote requests do not share a persistent requester line or requester MSHR. Each traverses the real timed RDMA/home-L2/DRAM path as required by the owner cache state. Remote writes use the existing masked physical write and wait for its real acknowledgment, without requesting-cache allocation. A read ordered after that acknowledgment sees home-cache writes; concurrent conflicting accesses retain the simulator's native ordering, not a new coherence promise. The profile applies to data, not virtual instruction caches; the paper makes no instruction-cache claim and the application code placement remains unchanged.

Selection must be cold and explicit, for the same hardware in stock, visibility-only and active modes. Existing R9 is the default. Every bypass child stays in the existing cache transaction ledger until its actual response, then each original parent completes once under ordinary backpressure. Existing AT lifetime/send fences, native physical drains, page-selective joins and source-PMC lifetime checks remain mandatory. Ownership migration supplies a new PA; the existing routing decision then naturally permits normal destination-local caching. No second owner table, counter population, policy, timer or fake response is introduced.

This contract was recorded before production changes. The native/application validation and final disposition below establish the supported capability; unspecified paper details remain explicit interpretations.


## Counter and owner-estimate fidelity matrix

| Mechanism | Original paper | Supported implementation and causal difference | Required work / safety gate |
|---|---|---|---|
| Learning/trigger | IV-B: all L3 TLB misses learn; far faults predict | `trace/collector.go` and adapter learn genuine vector **L2 TLB** misses (`traceadapter/adapter.go: miss := r.Type == "tlb_miss" && Level == "L2"`), with origin-CU identity; visibility faults trigger once under native visibility. This is a last-level translation proxy, not a data-cache-miss learner. The missing L3/private-GMMU/far-fault structure may select different translation streams; a data-L1 bypass does not directly create MMP learning samples. P10L joins all2,000 recorded learning events; all use way0 in this316-page allocation. | Private GMMU/last-level-TLB and actual far-fault model, with independently correlated miss/fault timestamps; do not substitute synthetic events. |
| Monitoring organization | Four representative ways per SM; selected page's GPU-local hardware page counter updates the matching monitored ways | `pipeline/localcounter.go` leases are `(GPU,CU,PID,VPN,way,generation,birth,mapping)`. Other CUs' demand cannot fill an unknown requester estimate. This is deliberately narrower than GPU-page counting. | Specify GPU-page report fanout to independently selected per-SM ways; prove registration and replacement races, no cross-CU relabeling or duplicate units. Not an algorithm change in this phase. |
| Registration | On-demand hardware page registers, runtime compares reported VPN with monitored VPNs | Existing MMAT binds a current native local completed-access opportunity; observations before monitor selection are not recovered. P10I's320 decisions preceded every eligible local unit; P10L's36 migration receipts all match actual selected monitors. | Native per-GPU page-register lifecycle separate from per-way subscription, with exact pre-registration exclusions and generation tests. |
| Lookup vs completion | IV-B4 says every local memory access increments during GMMU TLB lookup | `IncludeMissesAndMerges` retains local vector L1 hit/miss/merge identities and counts only genuine successful completion under unchanged binding; scalar/instruction paths are excluded. No remote access counts as local. Early lookups and failed/retried attempts are not prematurely counted. | Faithful lookup-admission accounting would require proven retry/cancellation disposition and lifetime retirement; completion cannot simply be relabeled as lookup time. |
| Threshold and runtime | Page counter threshold triggers hardware interrupt/ring; GPU runtime fetches VPN entries and increments matching MMAT by threshold | `estimator/estimator.go` retains residuals; threshold4 applies exact units and accounts residual retirement. Delivery is an untimed same-simulator-event callback, without IRQ/ring/CPU processing latency. | Specify independently measured control service/queue timing; test batched reports, backpressure, residuals, duplicate IRQs, no future evidence. No invented interrupt latency. |
| Saturation | IV-B3/Fig.10:8-bit access estimate; IV-F inconsistently says10-bit total access counter | Existing MMP saturates8-bit estimates at255 with explicit lost-unit accounting. P10L selected284/288 actual units legitimately saturated to255; owners reported12 actual units. | Preserve8-bit contract and document paper ambiguity; never reinterpret saturation as exact future demand. |
| Initial owner | IV-C permits CPU→firstGPU default migration; PPC entry initializes zero and uses prefetch reports | Native allocations start on GPUs, independently verified by driver birth/version/PA. `countCompleted` bridges a real owner-local monitored way estimate into PPC only for that observed page and before no pending physical action. Not paper CPU first-touch. | To remove bridge, first implement genuine CPU residency/first-touch and owner-report contract. Converting absent reports to zero would be unsupported evidence. |
| Reports across CUs | PPC is GPU-indexed; incoming prefetch request updates requesting GPU's estimate | Existing table may retain an explicit same-GPU report from another CU, with original provenance. It does not feed that CU's count into a different CU's MMAT. Prediction/history may be irrelevant to candidate's future consumer; P10L showed16 unused destinations. | Test report ordering/latest report and monitor invalidation separately; do not aggregate or borrow units to make a candidate profitable. |
| Ownership transition | Authoritative migration updates owner; periodic PPC aging/recent state | Native epoch commits birth-preserving mapping version; obsolete leases and pending counts are retired (`LocalCounter.Process`). Executor confirms actual native work and resumes waits. Existing recency/maintenance entry point remains; experiments maintenance0. | Keep stale version/birth, partial native action and resumed-request tests; no new cadence. |
| PTE/CPU service | CPU/runtime mapping and translation restart, interrupt-driven | Current PTE service is native timed32-cycle visibility operation; CPU policy/report callbacks consume host time, not modeled simulated CPU cycles. No new PTE DRAM traffic is implied. | A complete fault/runtime service model is separately scoped; latency cannot be fabricated from wall time. |

These are architectural differences, not demonstrated losses of valid reports. P10L's sealed provenance remains unchanged: selected destination counts are historical way estimates, not candidate-page forecasts guaranteed to occur. The remote-data profile changes actual physical traffic and timing; it does not alter monitor selection, accounting labels, threshold, stride representation,512-page grouping, PPC recency, destination rule or Equation2. Historical Phase3 remains PARTIAL.


## Implementation and retirement argument

`writearound` (physical L1V) and `writethrough` (physical L1S) add one cold route selection and one per-transaction bypass marker. Their existing directory stage classifies the native physical destination before any MSHR/resident lookup. Remote read/write children stay in `postCoalesceTransactions`, with every original root in `transactions`, through actual response correlation. Reads neither reserve a victim nor install a line; writes use the existing real masked `writeBottom` and real write ACK. Responses validate source, destination and size before credit. No new request scheduler or ownership authority is added. The new path emits a tracing step, not a fabricated memory observation.

The existing physical-cache `PagePhysicalIdle` examines both parent ledgers, locks, ingress and native connection queues. Therefore a bypass child cannot vanish from migration retirement when it leaves a sender queue or when an addressless response returns. It remains a physical descendant of the original AT translation/send attempt. P9I global drain and P10K page-selective isolation still gate the same PMC64-chunk copy. Source-PMC lifetime checks, exact copy acknowledgments, ownership commit, source release and stale-pull rejection are unchanged. These are source-level obligations; controlled clean/dirty repeated movement/reuse tests validate them under the new profile.

The public `Platform.EnableRemoteUncacheable` is serial two-/four-GPU time-zero configuration with preflight of every data cache before any mutation. The benchmark flag is `-libra-remote-uncacheable`; defaultfalse. Global migration stays default, page-selective and early restart remain opt-in. Code/instruction cache behavior is explicitly outside this data profile. There is no claim of inter-GPU coherence: a conflicting owner-private cached reader and remote writer still require the application's existing synchronization/flush contract. Remote sequential read-after-write tests use the actual owner's L2 acknowledgment, not an invented coherent L1 snoop.

A preliminary active application pilot hit the existing one-million distinct native-origin attribution bound, not a native memory-safety failure. It is preserved under `pre-origin-budget/` and excluded. The active executor permits an explicit two-million host-record budget; the bank selects it consistently for both memory profiles. Native ports, action history, policy decisions, allocator and hardware bounds are unchanged. A failing-first configuration test and the unchanged finite overflow check demonstrate the distinction. All accepted comparisons must use the new source/executable seal and fresh pilots.


A terminology clarification matters: the historical label “L2 learning” means the GPU's **L2 TLB miss**. It does not mean every L2 data-cache miss. The source already uses `ObserveTLBMiss`; changing remote data retention does not bypass that rule or invent learning events. Any changed candidate population must follow actual translation/visibility timing and ownership feedback. Counter counting likewise uses accepted L1 TLB hit/miss/merge identity plus successful local completion, not remote cache service frequency.


## Measured counter-population difference (sealed evidence, offline only)

`counter_population.py` joins all36 P10L selected/source receipts to their exact monitor generation, binding timestamp, original request ancestry, report timestamp and native initial identity. It rejects any monitored page that migrated before its report. It counts only successful native vector roots whose original start is strictly after registration and completion strictly before the report, with that same GPU authoritative at both boundaries. Boundary ties and pre-registration arrivals are excluded, giving a conservative lower bound rather than fabricated lookup records.

| Role (18 receipts each) | Actual supported PPC estimate | Same-CU diagnostic lower-bound units | Other-CU native local units in that interval | GPU-page lower bound |
|---|---:|---:|---:|---:|
| Selected destination |255|281–284|902–909|1,183–1,192|
| Current owner/source |12|10|851–855|861–865|

The actual12 reports remain correct for the declared per-CU monitoring contract; ten is a strict-interval lower bound, not a missing-two-unit error. The different GPU-page population would saturate to255 on both sides under the existing8-bit/threshold4 arithmetic. **Conditionally holding the current owner-report bridge fixed**, such inputs would give Equation2 benefit0 instead of89,910 ns for these18 decisions. This is an offline population comparison, not an implemented GPU counter, paper-equivalent report, new PPC decision or predicted speedup. In particular, paper CPU first-touch/PPC initialization and the current GPU-resident owner bridge differ; changing the counter alone cannot establish the full paper owner-estimate path.

This provides concrete causal relevance for the next counter/owner architecture investigation. It does not justify borrowing the851–855 other-CU units into today's CU-local evidence. A genuine alternative would require GPU-page native register identities, explicit subscriber/way matching, lookup and retry disposition, threshold/ring delivery, and an independently specified initial-owner/report lifecycle. Existing MMAT stride and PPC algorithms need not be changed; their *input hardware contract* must be made explicit before such a profile is accepted.


## Fixed genuine application and accepted measurements

P10L was reviewed and checkpointed as `1aece6a2c2babc8caa24da406345527e0a05b0a2`, using only its116 intended paths. All114 content-file hashes and its existing full-suite/race/replay evidence verified. Historical CSV formatting, raw datasets and the unrelated user deletion remain preserved. No historical cohort was rerun to checkpoint it.

The final executable SHA256 is `b050aadafda24e1e4961655e9857de03ca89c953981d4c327f566d69c102117a`; `results/libra/p10m/freeze.json` records every Go/module source hash. Four complete correctness pilots preceded20 sequential independent measurements (five/case). Original Hetero-Mark FIR ISA,16 taps, length16,384, four native GPUs,64 workgroups/kernel, all64 CUs/GPU and12 useful kernels are unchanged. Every run verifies196,608 CPU-reference values. Vector-root work, input/output hashes, initial birth/version/PA placement and per-GPU useful work signatures match. Each GPU starts with323,584 allocated bytes; each owns16 unified frontend-output pages. Private application buffers remain stationary. No future-demand placement, training-only computation or synthetic trigger is used.

Hardware remains4GiB/GPU,4KiB pages, original DRAM/network. Policy remains370/4,648ns, threshold4, maintenance0, original algorithms, DMA certificate OFF. Visibility uses remote service; active uses the safe opt-in page-selective lifecycle. The no-retention flag is the only hardware-profile difference. Global/early protocols are independently revalidated; no new protocol is introduced.

| Case | Five complete raw times (ns, rounded only for display) | Median ns | Speedup against same-profile visibility |
|---|---|---:|---:|
| R9 visibility |85,719;85,629;85,719;85,633;85,633|85,633|1.000×|
| R9 selective LIBRA |102,997;102,997;111,053;98,609;102,997|102,997|0.8314×|
| No-retention visibility |249,297;249,315;249,343;249,333;249,487|249,333|1.000×|
| No-retention selective LIBRA |287,911;273,399;269,261;311,763;283,173|283,173|0.8805×|

R9 active is20.28% slower than its visibility baseline; no-retention active is13.57% slower than its own baseline. The changed memory model increases the visibility median2.91×; that is a hardware-behavior effect, not a LIBRA benefit. No timing from P10K/P10L or the excluded first executable enters these tables.

| P8S pooled population (five runs) | R9 selective | No-retention selective |
|---|---:|---:|
| Unique candidate accuracy |190/1,751 (10.85%)|190/1,772 (10.72%)|
| Candidate-instance accuracy |230/2,055 (11.19%)|230/2,069 (11.12%)|
| Completed speculative data accuracy |1/14 (7.14%)|1/19 (5.26%)|
| Completed new speculative PTE accuracy |17/720 (2.36%)|21/728 (2.88%)|
| Timely local-data page coverage |1/640 (0.15625%)|1/640 (0.15625%)|
| Timely local-data access coverage |1,264/808,360 (0.15637%)|1,264/808,360 (0.15637%)|
| Total native copies / checked releases |41/41|46/46|
| Initiating-demand copies / speculative copies |27/14|27/19|
| Acknowledged copy bytes |167,936|188,416|
| Original migration proposals / safe native rejections |89/48|94/48|
| Original mapping proposals |1,312|1,312|
| New initiating PTE services (excluded from speculative accuracy) |14|22|

Visibility has no speculative services: data/PTE accuracy N/A(0/0), not0%. No remote PTE counts as local-data coverage. Unused speculative copies/PTEs remain in denominators. Final PPC pending and waiting populations are zero. No real policy-selected repeated move occurs with maintenance0; controlled native repeated movement is separate. Conventional recall remains undefined without an independent candidate horizon/TP-FN population; coverage is not relabeled as recall.

The sole timely useful speculative move in each active cohort is repetition3, PID1/birth92/VPN92, GPU1 destination, original event488365 and decision`ppc-19`. In R9 it finishes35,141ns before first destination demand37,106ns; under no-retention it finishes87,269ns before89,234ns. Both subsequently serve1,264 genuine logical data reads. `useful-speculative-actions.json` retains original prediction/native IDs, complete native tokens and times. These are measured timeliness/usefulness facts, not proof that all copy time was hidden. The current launch/runtime ordering contributes to first-demand timing; complete application measurements retain its cost. The old sealed P10K cohort remains0/18: the new executable/process ordering legitimately produces a different population, which is preserved rather than forced to historical counts.

| Actual RDMA service requests by repetition |1|2|3|4|5|
|---|---:|---:|---:|---:|---:|
| R9 visibility |8,696|8,696|8,696|8,696|8,696|
| R9 selective |8,964|8,964|8,844|8,904|8,964|
| No-retention visibility |161,672|161,672|161,672|161,672|161,672|
| No-retention selective |160,472|161,672|160,408|161,672|160,142|

Visibility's useful logical work is unchanged:479,232 completed scalar/vector/instruction roots and161,672 eligible remote data roots per repetition. No-retention performs an actual remote service for each eligible remote data root; R9 cache reuse reduces this to8,696 physical services. The increase is not duplicate CU execution. Home-L2 hits can satisfy a remote service, so RDMA services must not be called DRAM transactions. `raw-measurements.csv` and `accepted-summary.json` retain actual payload/wire traffic, per-GPU counts, native copy accounting, stage intervals and physical-service latency/depth. Repetition1's no-retention traffic reduction includes an initiating-demand move, outside speculative accuracy. Repetition3's1,264 reduction matches the useful speculative page. Other placement/order effects remain distinct from prefetch utility.

![Complete application time](../../results/libra/p10m/application-time.svg)

![Actual physical remote services](../../results/libra/p10m/physical-remote-services.svg)


## Native safety, measured costs and regression gate

The meaningful failing-first remote-retention test (`failing-first-retention.log`) observes one remote service instead of two on each requester GPU2/3/4. The opt-in path observes two, with no requester hit or fill; GPU1 still misses once then hits. Both real cache pipelines have a timed-storage/coalescing/backpressure test: two same-wave four-byte roots share one physical line service, responses survive a one-slot native connection, no directory/MSHR remains, and a later read returns independently changed storage through a new service. The four-GPU fixture concurrently completes384 read roots and32 disjoint writes with384 actual remote read services, then verifies every written line. Remote writes/read-after-ACK from all three requesting GPUs match independent bytes. Warm/duplicate configuration is rejected.

Six native clean/dirty global/early/selective fixtures complete18 real1→2→3→1 transitions. `native-safety-summary.json` independently joins64 accepted source physical reads,64 accepted destination writes and64 actual write acknowledgments per completed copy, proving4,096 acknowledged bytes each. It retains original physical message IDs, epoch tokens, source/destination PAs, mappings and raw fixture hashes. All18 releases occur after valid retirement. Each fixture actually reuses the old PA for a different allocation birth, rejects captured stale source-PMC pulls before a physical read, verifies both allocations, and checks later dirty flushes for corruption. Failed destination-OOM attempts retain source authority and release nothing. Existing wrong/stale/duplicate ACK, dirty victim, queued-send, mapping, requester-versus-destination and retry guarantees remain asserted by the original tests; none was weakened.

All accepted application copies similarly join actual native bytes, controls and ownership changes, and reconcile final per-GPU free pages against source-release/destination-allocation accounting. Frame *release* occurs in the application; exhaustion-driven actual frame *reuse* and repeated movement are controlled integration evidence, not claims of policy-generated reuse/repeated migration.

The unchanged one-tap control passes under final-executable global, selective and no-retention selective execution:62 real copies/releases,28/28 useful timely speculative moves and512 RDMA services, with identical useful vector work, placement and589,824 verified values. The two-GPU control retains31 copies/releases and14 useful timely speculative moves. Original stationary Transpose and Convolution outputs pass. The extra no-retention **stock** bank pilot also passes CPU output and matched vector/input/placement checks; its502,215ns is a correctness pilot, not a five-run stock comparison. Stock performs reactive demand migration, so its timing must not be attributed to speculative LIBRA.

Physical service measurement explains why fixed analytical costs are not measured speedup. With one controlled outstanding read and a warm owner L2, native remote round trips are317ns for GPU2→GPU1 and893ns for GPU3/4→GPU1. The uncacheable read is genuinely served each time. The fixed370ns is not an exact fit to every four-GPU route. Controlled global migration epochs measure4,810–5,352ns, early4,754–5,342ns and selective3,626–4,018ns. These are specific native epoch measurements, not universal calibrated values. Loaded visibility RDMA means are2,711–2,730ns under R9 versus3,971–4,016ns without requester retention; DRAM service means remain roughly104ns. RDMA latency includes transport/owner service/queuing, not just DRAM.

| Per-completed-move measured phase | R9 selective median / max ns | No-retention selective median / max ns |
|---|---:|---:|
| A producer closure |693 /3,414|693 /58,673|
| Physical drain |597 /2,792|596.5 /60,331|
| Target dirty/cache phase |719 /2,849|719.5 /85,073|
| Native copy phase |1,182 /1,835|1,711 /30,151|
| Whole native epoch |4,022 /7,538|4,067 /97,663|

With heavier real traffic, accepted-reference retirement and native-service tails increase. The action mix also changes, so this is an application observation, not an identical-action attribution of every latency increase. These phase timings include real resource queues; “copy phase” is the existing driver phase, while strict PMC command/complete-ACK bounds separately validate overlap. Median per-run epoch occupancy rises35,841→216,350ns, but it overlaps useful execution and must not be added to application time as a stall estimate. The cohorts record348,598 and96,949 unrelated CU completions strictly inside genuine copy intervals. Disjoint application accounting shows R9's paired excess as12,512–14,384ns additional kernel union and464–10,950ns output-tail change; no-retention's as2,850–43,703ns additional kernel union and−1,084–30,836ns tail change. These are per-run disjoint differences, not sums of unrelated medians.

PPC still uses370/4,648ns exactly. This is **fixed-policy cacheability sensitivity**, with no calibrated-cost variant. Cache bypass changes the number and exposure of remote services; contention, route and migration-mode dependence mean those inputs cannot be claimed universally calibrated. Even a larger remote cost cannot make a never-consumed destination useful. Future calibration must use independent native service experiments, not desired application speedup. Untimed CPU/counter/PPC callbacks,32-cycle PTE abstraction and missing genuine fault/interrupt machinery remain fidelity limitations.

`validation/commands.json` records23 fresh commands: both complete Go suites; final native profile/data/reuse tests; native/cache/RDMA/PMC/DRAM and original algorithm/driver/VM/AT/TLB/CU races; P9J experimental retirement/repeated-movement requirements; P10D Resume/cancellation; P10F/P10G/P10J/P10B/P10C/P10I/P10H regressions; original FIR2/4 references; and two exact active replays. Both complete suites pass. Every supported command exits0. The only expected exit1 requirements remain general post-control recovery (copy-started resources retained, no premature PPC confirmation) and full-aperture routing (the existing final-aperture boundary misroutes). Replays of final-executable R9 and no-retention selective pilots pass all seven checks: stream, whole pipeline audit, MMAT, estimator, counter, PPC and full PPC page state. Historical Phase3 is **PARTIAL**, not completed by cache bypass.

## Disposition and next priority

**PASS for this bounded fidelity task. No net LIBRA-attributable speedup is demonstrated.** One explicit remote-data profile is safely implemented, default R9 and all native protocols remain available, negative and incomplete evidence is preserved, and the scientific counter/owner contract is now sharper. This does not claim full NVIDIA/paper-equivalent caching, coherence, counters, GMMUs or faults.

The next justified implementation objective is an explicit **native GPU-page counter plus initial-owner/report contract**, initially separate from supported CU-local Tier1. Its acceptance test must use real local lookups from multiple CUs, independently identified GPU-page registers, selected-way subscriptions, correct threshold/residual/saturation handling, registration/replacement/ownership generations, retry disposition, no remote counting, and exact native/report/PPC replay. The851–855 other-CU units in the diagnostic cannot be inserted into the current estimator. GPU-resident initial owners and the paper CPU-first-touch/PPC reporting path must be reconciled together; neither fabricated zero estimates nor relabeled CU reports is acceptable.

After that contract is established, revisit a separately declared original application footprint that exercises multiple512-page ways, and resolve the paper's6-bit-stride/illustrated-large-stride and8-/10-bit ambiguities before claiming exact predictor fidelity. Timed genuine fault/IRQ/runtime processing requires its own independently specified service model; do not add arbitrary interrupt delays. Further migration-protocol redesign or cost/threshold tuning is not supported as the next prediction-utility correction by these data.

Source changes are limited to physical L1V/L1S bypass/response handling, cold platform/CLI configuration, the necessary bounded host-origin budget, and focused native/cache/recording tests. `source-changes.json` is the exact hashed inventory. Hardware geometry, allocator, native epoch/PMC/retirement mechanisms, MMP/MMAT/estimator/PPC algorithms, original ISA computation and placement are unchanged. Raw command logs, source/executable hashes, independent counter diagnostic and all fresh measurements are under `results/libra/p10m/`. Stop after P10M.
