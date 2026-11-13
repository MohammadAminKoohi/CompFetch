# P10H — Performance and fidelity investigation

**PASS — causal bottleneck/fidelity audit and a bounded safe admission correction.**
No net LIBRA prefetching speedup is claimed; the original serial profile remains available.

## Scope, checkpoint and evidence

P10G was independently reviewed and checkpointed on `LIBRA` at
`30e1e7b8df078b9eb7ca1a46612793d8b1d20cef` (parent
`292e057e8e24026463977ecbbdc769212f15f6e3`). Its 57-file intended inventory,
974 source/dependency hashes, native early-restart tests and five-repeat AT
fence race check passed. The checkpoint excludes bulk captures, binaries,
historical archives, unrelated files and the pre-existing deletion of
`results/libra/RAW_EVIDENCE.md`. The original P10G dataset is unchanged.

Historical P10G medians remain stock 3,812,243 ns; visibility 3,683,559 ns;
global LIBRA 3,848,641 ns; early restart 3,844,443 ns. Those measurements are
not pooled with P10H or relabeled as a speedup. The fresh executable, source
hashes, fixed plan, exact argv/exits and raw runtimes are under
[`results/libra/p10h/`](../../results/libra/p10h/).

The primary experiment retains the original serial four-GPU FIR control:
two distinct producer/consumer pairs, 32 shared pages per pair, 576 original
ISA launches and 589,824 CPU-verified floats. Its FIR arguments use one tap,
so this is an identity-filter handoff control, not the paper's full default
FIR workload. Each 1,024-thread launch contains four 256-thread workgroups.
All modes retain four 64-CU GPUs, 4 GiB/GPU, 4 KiB pages, the original baseline
network, threshold four, maintenance zero and PPC costs 370/4,648 ns.

## Causal bottleneck ranking

The relevant comparisons are early LIBRA versus visibility for the incremental
prefetch policy, and early versus global for native execution. Stock reacts
to remote unified demand by physically moving pages; visibility services
remote mappings without that demand policy. Stock-relative differences cannot
be attributed to prediction alone.

Stock also retains source frames and uses its original demand-control path;
it does not pay the supported active lifecycle's complete retirement/release
protocol. The fixed handoff has quiescent producer output before consumer
demand, and stock's actual outputs are verified. That does not establish that
its earlier release timing satisfies the general delayed-write lifetime tests.
It is neither safe nor scientifically valid to remove active ACKs merely to
match stock timing. Native-control differences are part of this comparison.

| Rank | Bottleneck and source cause | Evidence and relevance | Classification / affected result | Correction, risk and acceptance |
|---:|---|---|---|---|
| 1, absolute runtime | Serial host admission plus repeated argument/output DMA and whole-platform verification flushes (`libra-performance/main.go`, driver `kernel.go`/`memorycopy.go`) | One live kernel in the original profile; 576 launches, each with code/argument/packet uploads and output verification. Inter-kernel gaps occupy about half of elapsed time. Exact unions are recorded separately below. | Workload/evaluation structure, not an MMP defect. Dominates absolute time, limits occupancy and opportunity to hide copies. | Implemented opt-in independent-pair rounds, with uploads completed before both kernels and output copies after both. Moderate integration risk; warm real-ISA flush-join regression, request/placement/output parity and five matched repetitions required. |
| 2, incremental LIBRA cost | Four-participant pre-copy global clean cut and receiver restart (`driver/migrationepoch.go`, CP migration stages, native isolation proof) | Producer closure, physical drain and final shootdown precede every copy; early restart still requires all receiver ACKs before compute. Initiating moves can expose this work directly. Stage unions and matched elapsed deltas below. | Supported safety architecture. Affects native execution, not prediction accuracy. | No barrier removed. Lossless selective producer/victim/transport quiescence is a larger change, with P10F queued-send and dirty-victim tests as acceptance requirements. High risk. |
| 3 | Small kernels and phase ordering; four participating CUs per launch, not 64 | Actual vector-request source identities establish four issuing CUs in every original launch. Producer/local-input/shared-input dependencies are real; independent pairs need no cross-pair dependency. | Genuine control workload behavior. Per-access cost savings need not become equivalent critical-path savings. | Preserve dependencies. More representative useful kernel granularity is a separately declared workload task, not policy tuning. |
| 4 | Reactive versus speculative operations and migration admission serialization | Initiating moves can stall their own demand. Timely copies benefit future accesses, but only one native action executes at a time. Accurate data placement and lower traffic do not erase control pauses. | Native policy/execution interaction. Original cost arithmetic is preserved. | No second executor or controller. Compare disjoint kernel unions and gaps; never sum overlapping memory latencies as application slowdown. |
| 5 | Network service latency and control traffic | Real remote-response RTT and native copy intervals change under the finite-link profile. Control, DMA and copying also become slower. | Modeled interconnect; measured sensitivity, not a policy defect. | One existing native link-service contrast only, independently calibrated with RDMA and PMC traffic. No artificial delays or cost tuning. |
| 6 | Selective translation learning and counter cold start | Real L2 representative misses create monitors; a merge does not invent another CU's learning event. FIR has known initiating estimates; original Transpose/Convolution negative cases have sparse/unknown evidence. | Structural architecture/fidelity gap; can affect candidates and timeliness in other applications. | Do not fabricate misses or borrow counts. A paper-equivalent translation/fault implementation is substantial and needs its own specification. |
| 7 | DRAM service | Accepted DRAM transactions have low measured outstanding depth and short service latency; no evidence of sustained bank/controller saturation in this workload. | Hardware-model service, not a demonstrated dominant bandwidth bottleneck. | No DRAM sweep justified; a DRAM clock change would alter latency and bandwidth together. |
| 8 | GPU capacity | Initial allocated bytes are recorded per GPU; the largest GPU allocation footprint is about 3.3 MB, below 0.08% of 4 GiB. No capacity eviction or allocation pressure occurs. | Evaluation difference from the paper's oversubscribed setup. | No capacity experiment: shrinking memory would manufacture a different regime. A 32 MiB allocator quota is not a smaller physical HBM geometry. |

Measurements describe this workload; the ranking is not a general claim about
LIBRA or all applications. Internal DRAM queue occupancy and compute-unit
utilization are not inferred from request counts. The new read-only profiler
measures **accepted-request boundary** outstanding depth and response latency.
It observes real DRAM admission-to-response and remote RDMA send-to-response
identities, including backpressure. It never schedules an event or provides
online policy evidence. Maxima/means and latency histograms remain available.

## Permanent bounded correction: safe independent-pair admission

The two pair allocations, outputs, kernel arguments and GPU queues are
disjoint. Their original per-pair producer, local-input and consumer order is
preserved. The old harness nevertheless finishes all 288 commands of one pair
before submitting the other. The simulator itself supports concurrent GPU
launches; original Transpose and Convolution already use them.

The first real-ISA regression failed because the independent producer launches
ran at 21,809–25,863 and 29,039–33,093 ns. Simply queuing both full command lists
was insufficient. Driver launch conservatively marks **all context buffers**
dirty; a later argument upload can issue another all-GPU cache flush. A warm
failing-first extension detected admission with four ordinary global flushes
still outstanding. Passing cold output tests alone did not prove this safe.
Those development pilots and the interrupted cohort are preserved separately
and excluded from the accepted dataset.

The final `-pair-rounds` path has three explicit existing execution boundaries:

1. Submit both original code/argument/packet H2D preparations. Run the engine
   and require every original upload queue to complete.
2. Submit the two original independent kernel commands. Run the engine and
   require both kernel queues to complete.
3. Execute each original output copy and CPU reference check before the next
   command can overwrite scratch. Hash verified outputs in original stage order.

This retains `Platform.RunChecked`, all native flush ACKs, every original
memory copy and every output. It adds no scheduler and changes no numerical
computation or placement. It is an explicitly named admission experiment,
default OFF; the original serial profile remains unchanged. It corrects an
evaluation concurrency limitation, not an original predictor/PPC algorithm.
The warm test uses real ISA, actual driver queues, flush/request identities and
verified output; it forbids kernel admission with pending ordinary global
flushes and verifies exactly-once CU completion. Read-only final causal joins
also check that ordinary upload/output flush intervals do not overlap kernels
in the corrected profile.

This is not a general live-DMA/cache-flush safety implementation. The inherited
cache reset control still requires quiescent users, and the new caller enforces
that precondition. Per-kernel verification also repeatedly removes cache reuse
between launches. Code/argument/packet DMA and these verification flushes are
real timed work in the declared control, but differ from an application that
launches substantial work and verifies its final result once. No output check
was silently omitted to improve the result.

`markAllBuffersDirty` conservatively marks every context buffer after launch,
and the ordinary flush-return path does not call `markAllBuffersClean`. This
keeps future DMA flushing conservative even for fresh argument buffers. Blindly
clearing the flag would be unsafe with other live writers; a general repair
needs a valid dirty-generation/producer-closure proof. This phase enforces the
existing quiescent-call contract and does not introduce an unproved clean flag.

The only other functional configuration extension permits the already existing
finite-link profile in this four-GPU harness after its four-participant native
calibration passes. Default network behavior is unchanged. No native migration,
allocator, cache, AT, MMAT, MMP, estimator or PPC production implementation was
modified.

## Phase 3 fidelity matrix

The [original paper](../../LIBRA.pdf), Sections II, IV–VI and Table III, assumes
native UVM facilities which this checkout partly represents with different
abstractions. **Historical Phase 3 remains PARTIAL.** Tier-1 means authentic
events in this simulator; it does not mean paper-equivalent far-fault hardware.

| Mechanism | Paper behavior | Actual implementation / status | Causal effect and evidence | Required work / priority |
|---|---|---|---|---|
| 1. Page-table hierarchy | Per-GPU page tables, native UVM mappings | One authoritative host page table shared by MMU/allocator; requester Ready/Pending/Absent visibility is a separate timed permission service. **Different abstraction.** | Changes what constitutes a missing requester mapping. Native birth/version authority is real; no hardware page-table-memory walk is executed. | Private page tables and real mapping visibility would be structural work, not a constant adjustment. High fidelity priority before paper-comparable claims. |
| 2. GMMU | Per-GPU GMMU, eight walkers, 100 cycles per level | Shared MMU, up to 16 walks, fixed 100 cycles per whole walk plus native transport. **Approximate.** | Changes contention, observation time and PTE service time. `startWalking` decrements one fixed latency; there is no per-level DRAM traffic. | Specify private walkers/levels and preserve existing demand ancestry and epochs. Large change. |
| 3. TLB/miss hierarchy | TPC L1, GPC L2, GPU L3; specified hit latencies | 64-entry per-CU vector L1; SA-shared scalar/instruction paths; one 1,048,576-entry GPU L2, no L3. Native hits/misses/MSHR merges timed. **Faithful R9 path, structural paper mismatch.** | Last-level learning observes L2 misses, not paper L3 misses. Merges are attributed correctly but only the representative CU creates that learning event. Candidate sequences and monitored CU population differ. | No synthetic L3 miss fan-out. A hierarchy implementation needs independent tests and its own experiment. |
| 4. Native page-fault detection | Missing GPU PTE causes GMMU fault | Global allocated mapping normally exists; Tier-1 visibility detects missing requester permission, not a paper far fault. Stock remote unified owner mismatch triggers reactive migration. **Partially represented.** | Observed FIR initiating triggers occur after real original demands; exact delay is in the trigger ledger. No invented fault event. | Preserve explicit classifications; true far-fault endpoint is a major fidelity task. |
| 5. Far/remote classification | Native absent/remote fault and ownership | Explicit owner/requester/mapping proof on actual visibility admission; stock events labeled proxy, genuine far-fault availability false. **Different abstraction.** | Validates remote identity but does not reproduce a paper GPU fault source. Changes trigger population and placement-service baseline. | Native fault semantics, not relabeling trace events. |
| 6. Delivery/servicing | GMMU interrupt to CPU UVM runtime | Synchronous observer callback invokes policy; timed MMU visibility service uses 32 cycles. **Partial integration.** | No interrupt transport delay. Prediction and original PPC decisions share the causal simulator timestamp; real native actions execute later. | Model existing event delivery only with independently justified latency/capacity; do not invent a paper interrupt constant. |
| 7. Access counters | Hardware local-memory TLB-lookup counter, threshold interrupt, selected monitored pages | Existing completed local L1 vector lookup hit/miss/merge population, exactly-once ancestry, native generations and ownership. **Causal functional approximation.** | Excludes remote/failed/stale requests; requires valid monitor at lookup. Successful completion delays evidence relative to lookup. Never upgrades unknown to zero. | Maintain supported population label; scalar/instruction/hardware equivalence is not implied. No defect demonstrated in current FIR evidence. |
| 8. Sampling/report cadence | Threshold, ring buffer and driver sampling | Threshold four, immediate drain on eligible fourth completion, finite residuals and 8-bit saturation. **Approximate.** | Affects count availability, not exact future VPN demand. Paper does not supply this experiment's threshold/cadence as a calibrated hardware value. | Calibrate a real report path before timing claims; do not tune threshold for migrations. |
| 9. Interrupts | Hardware interrupt and CPU delivery | No simulated counter/fault interrupt or interrupt queue. **Missing timing mechanism.** | Current synchronous delivery is optimistic and cannot explain slowdown as an already charged CPU cost. Adding real delay might also change decisions. | Separate specification/calibration required. |
| 10. CPU/runtime processing | Software PPC and UVM management | Counter, MMAT, estimation, PPC and Resume callbacks execute on host without advancing engine time. **Untimed abstraction.** | Host wall time is not simulated CPU latency. Untimed callbacks are not free hardware and cannot support paper-level management-overhead claims. | Independently measured CPU service/queue model; arbitrary fixed per-access penalties are unjustified. |
| 11. Mapping and translation restart | GPU page-table update and native restart | Actual timed visibility grants/PTE services, valid current version and real TLB response; P10D resumes/retire waiters on native outcomes. **Integrated within abstraction.** | Native service time is real; no actual multi-level PTE memory writes/CPU IRQ. Late mapping can still serve later requests but is not first-demand coverage. | Preserve current P8S denominators. Paper-equivalent mapping service depends on items 1–6. |
| 12. Interconnect and memory controllers | 300 GB/s NVLink3, CPU–GPU PCIe4; DRAM capacity relative to footprint | PCIe-shaped switches, default ideal links, real flits/buffers; HBM controllers and DRAM command timing. **Different timed architecture.** | Both data and control packets consume real simulated service. Nominal `WithBandwidth` is not wired to connector flit geometry; changing it alone is not a valid bandwidth experiment. | Use measured native profiles; parameter changes do not turn R9 into paper hardware. |
| 13. Migration/control | UVM pipeline/cache/TLB handling and real data transfer | Four-participant global cut, dirty ACKs, source-PMC lifetime, exact 4 KiB transfer, owner commit, real retirement/reuse; optional certified early restart. **Correct supported native implementation, different overhead.** | Real copy overlap exists; global pre-copy synchronization remains. Not fully selective UVM or concurrent page migration. | Selective quiescence requires lossless AT/TLB/cache-victim/transport proof. Keep recovery limitations explicit. |
| 14. Translation/prediction/migration interaction | L3 misses learn MMAT; genuine far fault triggers MMP; PPC controls action | Authentic L2 miss learning, visibility trigger, causal estimator, original MMP/PPC, timed executor and native outcome/Resume. **Integrated Tier-1 pipeline, partial paper fidelity.** | Exact traces, source identities and replay prove the implemented causal chain. They do not prove equivalence to a missing L3/GMMU/interrupt system. | No algorithm change justified by this audit. Validate new architecture against the existing complete state/audit replay contract. |

Maintenance is supported but disabled in these experiments. Paper PPC
maintenance shifts counts, clears recent flags and evicts unused rows; the
triggered table is periodically cleared. Exact time periods are unspecified.
The existing event-boundary maintenance is an explicit simulator approximation,
not proof of a paper cadence. With period zero, all 62 migrated primary page
rows retain
`RecentMigration=true`; the original guard is not periodically cleared. Native
repeated movement remains supported, but that capability does not imply a
second policy move while the guard remains set. This workload also has no
later owner reversal; no repeated migration is forced. No cadence was changed
to obtain movement.

## Paper versus implemented hardware and evaluation

| Item | Paper | Current baseline | Difference and consequence |
|---|---|---|---|
| GPUs / compute | 4 GPUs, 108 SM/GPU, 1 GHz | 4 R9 Nano-style GPUs, 64 GCN CUs/GPU, 1 GHz | SM and CU/ISA organizations differ structurally; matching clock alone is insufficient. |
| Caches | L1D 64 KiB/4-way, L1I 32 KiB/4-way; L2 2 MiB/8-way | L1 vector 16 KiB/4-way, shared scalar/instruction paths; aggregate 2 MiB L2/16-way banked | Changes coalescing, hits, dirty state and overlap. No cache geometry changed here. |
| GPU memory | 70% of each application's footprint | 4 GiB fixed GPU aperture and capacity | Current footprint has no capacity pressure. Capacity is not the explanation for missing speedup in this control. |
| GPU network | 300 GB/s NVLink3 | PCIe3×16 label, 140-cycle switch latency, 64-byte connector flits, ideal links by default | Numerical label is not the native effective bandwidth; timed paths and topology differ. |
| CPU network | 32 GB/s PCIe4 | Shared modeled PCIe tree with real driver/control/DMA traffic | Host launch/copy overhead can matter even after remote demand traffic disappears. |
| DRAM | Table III does not specify a DRAM latency/bandwidth pair | 16 HBM controllers/GPU, 500 MHz, 256-bit bus/controller, BL4/2-cycle burst (512 GB/s aggregate bus ceiling), native timing commands | Clock/bus/timing parameters are connected, but isolated bandwidth is not a free independent knob. |
| Translation | Three TLB levels; private GMMU and tables | Two TLB levels; shared fixed-latency MMU and visibility service | Structural, affects both training and fault timing. |
| Page/counters | 4 KiB base-page examples; 8-bit MMAT access-count description, threshold interrupts | 4 KiB native pages, 8-bit MMAT counts, threshold four completed-local observations | Paper also contains an inconsistent 10-bit count in its area prose; not a basis for changing counters here. |
| PPC costs | Independently measured remote/migration costs in Equation 2 | Fixed 370 and 4,648 ns from this project's earlier calibration | They are not published universal paper constants. Hardware sensitivity keeps them fixed and reports mismatch. |
| Migration | Pipeline/cache/TLB work plus data movement; paper attributes data movement as main part | Global pre-cut and receivers cost more than the ~1.1 µs copy itself | The safe native protocol is a major timing difference; useful-copy accuracy cannot compensate automatically. |
| Workloads | 23 applications, default inputs; FIR 38 MB/GPU, SimpleConv 32 MB/GPU, Transpose 16 MB/GPU | Small staged FIR control, one tap, two 128 KiB shared inputs; genuine small Transpose/Convolution negative cases retained | Evaluation/occupancy/launch structure differs materially. No paper-comparable performance claim. |

## Controlled hardware sensitivity

Only one parameter is studied: the existing native interconnect flit-service
profile, default zero versus four cycles at 1 GHz. Zero uses ideal links;
four uses finite channels serving one 64-byte flit every four cycles per
direction. Switch latency, topology, DRAM, allocation, computation and PPC
parameters remain fixed. This is a **finite-link service sensitivity**, not
a claimed exact half-bandwidth experiment. It affects serialization/latency
as well as throughput and carries control/DMA/PMC traffic too.

Four-GPU controlled native calibration uses actual CU/AT/cache/RDMA/DRAM
requests and real source/destination PMC data, separately from policy-generated
workload results. Every requested byte and response count passes. Examples:

| Traffic | Payload | Default ns | Four-cycle link ns |
|---|---:|---:|---:|
| One remote cache line | 64 B | 1,122 | 1,176 |
| Remote page | 4,096 B | 2,290 | 2,464 |
| Remote burst, 16 pages | 65,536 B | 24,567 | 25,803 |
| Dirty native page movement, complete test interval | 4,096 B | 14,374 | 14,959 |
| 16 sequential native movements, complete test interval | 65,536 B | 230,697 | 240,048 |

The last two intervals include controlled dirty writes, native control and
verification; they are not mislabeled as copy-only throughput. Per-epoch copy
timestamps are retained in the calibration JSON. Thus neither nominal link
setting nor effective throughput is assumed from an API name.

The 512 GB/s figure is a configuration-derived bus ceiling, not achieved
application throughput: 16 controllers × 32 B × 2 transfers/clock × 500 MHz.
DRAM row timing, access splitting and contention still apply.

DRAM bandwidth is not selected for a second sweep: the measured accepted
transaction depths/latencies do not identify saturation. `dram.Builder.WithFreq`
genuinely changes native clock and nanosecond timing; changing it would change
both bandwidth and latency, not isolate bandwidth. Bus width/rank/bank changes
also affect address geometry and the known full-aperture limitation. Network
switch latency is connected to real pipeline service but is unchanged here.
PMC shares the native network and DRAM paths; there is no independent magic
copy-throughput knob. The 32 MiB option changes allocator quota only, not HBM.

All sensitivity runs are **fixed-policy hardware sensitivity**. No calibrated
cost experiment or cost search was conducted. The finite link raises measured
remote service RTT and complete migration cost; the fixed 370/4,648 inputs must
not be interpreted as newly calibrated costs for it.

## Accuracy and control-path audit

The exhaustive candidate ledger joins original PID, requester, allocation birth,
VPN, event/request IDs, CU/way, stride evidence and later data demand. Unique
candidate accuracy, instance accuracy, selected-copy accuracy and timely
coverage are distinct populations. A prior local use or use only by another
GPU is not a candidate hit for this requester.

The primary population retains 34/129 unique and 34/133 instance accuracy,
versus 28/28 useful completed speculative data copies. The detailed categories
and final timestamps are recorded in `candidate-and-control-audit.json`.
Unused candidates come from already-consumed local streams, other GPUs' pages
and allocated metadata never demanded as GPU data. Interleaved input/output/
scratch streams fit within the same 512-VPN MMAT acquisition distance; phase
changes make historical strides poor predictors of a later page for that CU.
This is not evidence that the stride algorithm or source attribution is broken.
PPC and native admission filter candidates; accurate selected data movement
does not imply accurate unfiltered candidate generation.

The representative primary trace has 2,024 L2 misses: 576 instruction, 1,156
scalar and 292 vector. The declared profile selects the 292 **vector** learning
events; it does not feed every translated request to MMP. It records 96
unrepresentable stride events under the existing six-bit stride contract and
zero access-counter saturation loss. Inter-region/phase jumps can therefore
leave an older representable stride as a candidate source. That compression
behavior and vector-only selection are explicit fidelity/evaluation choices,
not newly discovered count omissions. No synthetic miss or threshold change
was introduced to improve the score.

No paper-defined finite prediction horizon or conventional FN universe exists
for this candidate metric. Conventional recall is therefore **undefined** here.
The trace supports explicit pre-first-demand reach counts, but those are not
silently labeled paper recall or equated with timely local-data coverage.

The pipeline audit verifies equal simulated timestamps for prediction and its
original PPC evaluations. Counter observation/report, MMAT update and estimator
drain are synchronous callbacks on the real successful completion event. Their
host CPU cost is unmodeled. Executor scheduling, MMU service, control messages,
flush/drain, physical copying and restart are timed simulator operations. A
host-side wall-clock cost must not be added to GPU time or reported as an
already modeled interrupt overhead.

The resident-owner initialization bridge is another explicit abstraction:
`RecordLocalEstimate` publishes the latest valid owner-side representative-way
report for an actually completed local page. It neither sums all CUs nor proves
future demand for the predicted VPN. The paper describes PPC retaining previous
prefetch reports, while this benchmark starts pages on GPUs without CPU
first-touch faults; the bridge supplies causal owner evidence in that different
initialization regime. Which valid owner report arrives last can change its
supporting monitor, and hence whether a queued proposal remains admissible.
The paired VPN55 example demonstrates this sensitivity. No stale report is
revived, and requester evidence remains specific to the original predicting CU.
This inherited Tier-1 contract is not a demonstrated new attribution defect
and was not changed. Scalar/instruction counts, real hardware counter buffers
and exact paper owner-initialization behavior are not claimed complete.

Equation 2 is unchanged. Its arithmetic is correct for the supplied causal way
estimates and units. Those counts estimate representative-way future activity,
not exact future accesses to each predicted VPN. More importantly, summing
remote latency per access does not measure exposed application savings when
requests overlap, while the native global cut stalls unrelated work. Default
measured remote RTT is close to 370 ns; complete native epoch cost is close to,
but above, 4,648 ns. No factor-of-1,000 units bug or a disconnected Resume path
is demonstrated. The native serialization/parallelism mismatch, workload
granularity and untimed control assumptions prevent a paper performance claim.

The evidence favors synchronization/execution overhead and workload/baseline
structure as the main causes of the measured slowdown. Count generalization
and selective learning explain unused candidates and some missed opportunities.
Insufficient lead is not the cause for the 28 timely primary prefetches; the
34 initiating-demand moves are reactive and necessarily exposed. Default cost
calibration is approximately consistent with native service, but the equation's
sum of access latencies does not account for memory-level parallelism or
unrelated computation stopped by a global cut. No incorrect arithmetic or units
defect is established, and no replacement profitability heuristic is introduced.

## Accepted results and regression gate

Early restart hides real copy work, but moves receiver readiness onto the
pre-copy path: reserve→copy is approximately 3,272 ns versus 2,259 ns globally.
Global copy→Finish is 1,217 ns versus 151 ns early. These are largely a shift
of required restart work around the copy, not removal of that work. Once the
current B kernel finishes, `RunChecked` still waits for the real A epoch before
the next host preparation can proceed. This explains why thousands of genuine
copy-overlapping completions can coexist with only a small whole-workload gain
over global mode. Neither the receiver barrier nor the host native-completion
check was removed.

**PASS — causal performance/fidelity audit and safe admission correction.**

The original algorithm and native migration safety remain unchanged. No end-to-end LIBRA prefetching speedup is demonstrated. The separately declared admission correction improves both controls and active execution; it is not credited to prediction.

The accepted executable SHA-256 is `c83151e8eaa52f0d4b0cbc7be443e774c4012a6a3985bb0de03642cf2934cde1`. Eight complete correctness pilots precede 26 fresh measurements: five repetitions for each default serial/paired visibility/early case and three exploratory repetitions for each finite-link case. Stock and global have diagnostic pilots only in P10H. Historical P10G five-trial stock/global comparisons remain historical. All useful-vector, initial-native-mapping, CPU-output and per-GPU work signatures match. All accepted runs finish their commands, native actions and logical requests.

| Configuration | Every complete runtime, ns | Median [min, max], ns |
|---|---|---|
| visibility | 3,676,551, 3,675,569, 3,675,649, 3,676,571, 3,683,555 | 3,676,551 [3,675,569, 3,683,555] |
| early | 3,845,121, 3,844,489, 3,844,469, 3,844,375, 3,844,481 | 3,844,481 [3,844,375, 3,845,121] |
| round-visibility | 2,130,405, 2,130,015, 2,130,815, 2,132,035, 2,131,787 | 2,130,815 [2,130,015, 2,132,035] |
| round-early | 2,377,053, 2,377,201, 2,377,951, 2,376,433, 2,376,521 | 2,377,053 [2,376,433, 2,377,951] |
| link4-visibility | 3,907,178, 3,907,178, 3,907,178 | 3,907,178 [3,907,178, 3,907,178] |
| link4-early | 4,023,344, 4,023,328, 4,023,356 | 4,023,344 [4,023,328, 4,023,356] |
| 1-stock — one diagnostic pilot | 3,810,643 | no new distribution claim |
| 1-global — one diagnostic pilot | 3,848,507 | no new distribution claim |

Speedup is baseline time / treatment time. For the five-trial comparisons:

- early versus visibility: **0.956319×**; elapsed change +4.568%. Paired differences, ns: 168,570, 168,920, 168,820, 167,804, 160,926; min/median/max 160,926/168,570/168,920.

- round-early versus round-visibility: **0.896410×**; elapsed change +11.556%. Paired differences, ns: 246,648, 247,186, 247,136, 244,398, 244,734; min/median/max 244,398/246,648/247,186.

- round-early versus early: **1.617331×**; elapsed change -38.170%. Paired differences, ns: -1,468,068, -1,467,288, -1,466,518, -1,467,942, -1,467,960; min/median/max -1,468,068/-1,467,942/-1,466,518.

- round-visibility versus visibility: **1.725420×**; elapsed change -42.043%. Paired differences, ns: -1,546,146, -1,545,554, -1,544,834, -1,544,536, -1,551,768; min/median/max -1,551,768/-1,545,554/-1,544,536.

Fresh same-executable diagnostic pilot ratios: stock / early = 0.991201×; global / early = 1.001050×. These single-pilot ratios are not reliable population speedup claims. Stock has different demand-migration and retirement semantics.

The admission effect is much larger than within-mode timing variation. Both active configurations remain slower than their matched visibility controls. The three finite-link repetitions are an exploratory causal sensitivity, not a validated speedup claim; their raw values and different native costs remain visible. No values are analytically subtracted to create a counterfactual runtime.

| Representative accepted pilot | Proposals / complete / rejected / cancelled | Initiating / speculative | Data accuracy | Timely pages / accesses | RDMA requests | Reclaimed frames |
|---|---|---|---|---|---|---:|
| 1-global | 68 / 62 / 4 / 2 | 34 / 28 | 28/28 | 28/64 ; 7168/16384 | 512 | 62 |
| 1-early | 68 / 62 / 4 / 2 | 34 / 28 | 28/28 | 28/64 ; 7168/16384 | 512 | 62 |
| 1-round-early | 69 / 63 / 5 / 1 | 34 / 29 | 29/29 | 29/64 ; 7424/16384 | 2432 | 63 |
| 1-link4-early | 68 / 62 / 4 / 2 | 34 / 28 | 28/28 | 28/64 ; 7168/16384 | 512 | 62 |

The serial default and finite-link active populations retain 62×4,096 = 253,952 copied/acknowledged bytes, 62 checked releases and 28/28 timely useful speculative copies. The paired pilot has 63 distinct page moves, 29/29 useful speculative copies and 45.3125% timely coverage. Its extra GPU1→GPU2 move of VPN55 uses the same 60-vs-12 evidence and 17,760 ns Equation2 benefit. In serial execution its owner proof monitors VPN39, which the preceding move closes, correctly cancelling the queued proposal. In paired execution the current owner report instead monitors stationary seed VPN7 and remains valid. Original event IDs, monitor retirement and both actions are in `admission-action-difference.json`. This is a causal change in available valid evidence, not an overridden policy choice. Repetitions retain their individual exact populations in `measurements.json`; no count is forced to match history.

New PTE accuracy is N/A (0/0); mappings are not data movement. No real policy-selected repeated move occurs: every completed page lifetime moves once. Controlled repeated movement and actual frame reuse are separately verified by native tests. The workload preallocates its buffers, so its source releases are real but are not mislabeled as new-allocation reuse.

The representative serial early run has 4,032 useful CU memory completions strictly inside 28 copy command-to-full-ACK intervals; the paired run has 4896 inside 34 intervals. Global has zero. Protected A has no CU data use during copy; all verified progress is on other pages. Full native byte/epoch/source-port joins and capacity conservation pass.

### Disjoint elapsed attribution and native stage timing

| Pilot | Kernel union | Gaps between kernels | Before first / final output | Native interval union | Copy union | Guaranteed all-GPU pause union |
|---|---:|---:|---:|---:|---:|---:|
| 1-visibility | 1,832,207 | 1,828,670 | 21,809 / 875 | 0 | 0 | 0 |
| 1-global | 1,997,150 | 1,828,673 | 21,809 / 875 | 297,018 | 72,038 | 202,734 |
| 1-early | 1,983,263 | 1,838,522 | 21,809 / 875 | 292,031 | 70,337 | 167,896 |
| 1-round-visibility | 911,512 | 1,197,511 | 21,809 / 1,735 | 0 | 0 | 0 |
| 1-round-early | 1,012,673 | 1,340,361 | 21,809 / 1,736 | 297,205 | 71,517 | 170,986 |
| 1-link4-early | 2,069,909 | 1,930,362 | 22,178 / 915 | 328,140 | 95,578 | 176,204 |

Kernel unions, gaps, initial service and final output form a disjoint elapsed partition. Native and copy unions overlap that partition and each other; they must not be added to it. The native stages below also overlap: dirty-cache flush is inside shootdown; compute restart overlaps real copying; GPU/RDMA restart overlap in global mode.

| Native median stage, ns | Global | Early | Paired early | Four-cycle-link early |
|---|---:|---:|---:|---:|
| admission_to_reserve | 150 | 150 | 150 | 160 |
| closure | 853 | 853 | 858 | 892 |
| drain | 597 | 597 | 597 | 634 |
| dirty_cache_flush | 116 | 116 | 127 | 125 |
| flush | 805 | 805 | 816 | 844 |
| receivers | different stage | 1,007 | 1,007 | 1,050 |
| compute | different stage | 658 | 658 | 761 |
| copy | 1,162.5 | 1,134 | 1,134 | 1,542 |
| copy_to_complete | 1,217 | 151 | 151 | 161 |
| epoch | 4,791.5 | 4,709 | 4,718 | 5,293 |

The original early run’s prediction→queue interval is zero, queue→issue median 1 ns (up to one preceding migration), issue→native admission 1 ns and native Finish→PPC confirmation 2 ns. Paired execution raises queue→issue median to about one complete native migration, because two legitimate streams contend for the same serialized action service. `pipeline-costs.json` preserves every original prediction/native identity and exact ranges. This queue is a real modeled scheduling cost; MMAT/PPC callbacks are untimed.

`driver-control-costs.json` independently joins 9,204 ordinary FlushReqs in the serial early pilot, with a 1,630,814 ns interval union; all lie outside kernel execution. Its 576 D2H requests have a 498,212 ns union and 1,930 H2D requests a 1,336,451 ns union. These intervals overlap one another and cannot be summed. The corrected paired profile has no ordinary flush/upload/output interval overlapping a kernel. The driver’s conservative all-buffer dirty marking and full-GPU cache resets explain why argument/output traffic has substantial service cost. They were not replaced by an unsafe live flush or an unproved dirty-buffer shortcut.

Remote RDMA acceptance-to-response in the serial early pilot is roughly 378 ns; visibility roughly 381 ns. The four-cycle-link profile is roughly 557 ns. Default DRAM service averages about 56 ns, p95/max 84 ns and max four outstanding per controller; this is not evidence of DRAM bandwidth saturation. The finite link increases copy median from about 1,134 to 1,542 ns and epoch median from 4,709 to 5,293 ns. It slows management/DMA too. The fixed analytical inputs are therefore still approximately consistent with default service, but are not calibrated to the changed network.

The exact matched first-demand joins give early_complete: median first-demand CU service 762 ns active versus 1095 ns visibility; initiating_demand: median first-demand CU service 8904 ns active versus 1095 ns visibility. These are individual memory operations, not additive application stalls. Every paired vector request is matched by its original GPU, launch, VA, size and direction. Concurrent kernels on another GPU are not used to infer that launch identity.

### Accuracy, fidelity and regression conclusions

All 129 unique candidates are accounted for: 13 allocated_but_never_GPU_data_demanded, 34 later_same_requester_use, 60 requester_use_only_before_prediction, 22 used_only_by_other_GPU. Instance categories retain all 133 candidates. There are 30 unique candidates issued before first requester demand, including eligible candidates that native safety filtering does not complete. This is candidate reach, not timely coverage or a conventional horizon-defined recall.

The trigger ledger proves that primary initiating MMP/PPC events occur 399 ns after their original demand. The timely speculative population instead has substantial measured prediction/completion lead, recorded for every move. Missing IRQ/CPU/report timing is a real fidelity limitation, but current FIR’s unknown-free initiating evidence and accurate selected copies do not support blaming Phase3 for its observed slowdown. Original Transpose’s below-cost/unknown decisions and Convolution’s sparse halo monitoring remain valid negative application results, not defects repaired by this phase.

Final validation commands/exits are in `validation-components/commands.json`, `validation-applications/commands.json` and `replay/commands.json`. Both full Go suites, focused races, original applications/FIR references, P10D Resume/cancellation, P10B discard/immutable retry, P10C allocation, P9J retirement/reuse/repeat, P10G isolation and source lifetime, and the original algorithm suites pass. General post-control recovery and full-aperture routing retain their expected failing capability requirements. Passing those diagnostics is not counted as implementing the blocked capabilities. Exact live/offline replay passes on global, early, paired early and finite-link early representative streams, comparing the entire ordered pipeline audit and complete counter/estimator/MMAT/PPC states.

[Admission raw-time plot](../../results/libra/p10h/admission-times.svg) · [Exploratory native-link sensitivity plot](../../results/libra/p10h/link-sensitivity-times.svg). Points are completed raw runtimes, not modeled counterfactual savings. Plot generation uses the temporary isolated Matplotlib environment; requirements are recorded.

Exact changed files and compact evidence hashes are in `review.json`. Large captures, analysis detail, binaries, plotting environment, caches and superseded development cohorts are excluded from the intended Git inventory. P10G datasets and unrelated working-tree files remain preserved. Phase10H ends here.

## Next three engineering objectives

1. **A more representative four-GPU workload, using the safe admission path.**
   First establish a genuine original application with substantially more useful
   work per launch and realistic computation/reuse, with no counter-training
   operations. This has the highest scientific value before investing in a
   large architectural optimization: the present identity-filter microkernels
   spend about half their original time between launches and use four CUs each.
   Dependency: verified allocation apertures and the existing migration-eligible
   CPU-reference contract. Acceptance: declared placement/input, all four GPUs
   useful, enough workgroups to exercise many CUs, complete output/request/
   lifetime checks and fresh matched stock/visibility/active results. Moderate
   compatibility risk; no future-aware placement or PPC tuning.
2. **Lossless page-selective pre-copy synchronization.** The remaining global
   cut is the measured incremental migration bottleneck; early copy restart
   already works. Dependency: target-aware dirty-victim/fetch/writeback and
   transport retirement, preservation of unrelated TLB/cache MSHRs and the
   current AT send fence/source-PMC lifetime. Acceptance: P10F queued-send and
   dirty-victim counterexamples, delayed writes, all-participant ACKs, actual
   frame reuse/repeated movement, plus unrelated useful progress throughout the
   pre-copy cut and copy. High implementation risk; never remove current
   barriers without the replacement proof.
3. **Translation/fault and control-timing fidelity specification.** Private
   GMMUs/page-table levels, the last-level learning population and real counter/
   fault delivery must be specified before paper-comparable measurements.
   Dependency: independent hardware/CPU service calibration, including queue
   capacity and interrupt/report semantics; the paper supplies no exact IRQ
   constant. Acceptance: known request ancestry through misses/merges, timed
   fault/report/mapping/restart events, maintained local-count generations and
   exact live/offline algorithm replay. High structural risk. Do not implement
   a large GMMU or arbitrary callback delay as an untested local optimization.

Full page-selective quiescence remains useful for the native execution
bottleneck, but it is not required to explain the present absolute runtime.

The implementation-sized design for objective 2 is to extend existing native
controls with the active page token, not add an owner table: park only A's
logical misses; close its existing AT send fence; join accepted old-A transport
parents and addressless responses by native transaction IDs; finish A fetches;
pin/flush A dirty residents and victims through real write ACKs while preserving
B MSHRs and queues; then replace the all-cache-empty cut with a generation-bound
A-only isolation proof. The existing PMC, commit and checked release remain.
In particular a B miss must not create an A eviction after that proof. Validate
each control on delayed sends, pending fetches/evictions and wrong ACKs before
native copy/reuse/repeated-movement tests, then require real B instruction and
memory progress both before and during copying. A whole-cache hard reset or a
physical-idle timeout is not an acceptable implementation of this plan.

Source retirement/reclamation/repeated native movement and safe early copy
overlap remain supported. General post-control recovery and full-aperture
routing remain **BLOCKED**. No eight-GPU work or further phase is authorized.
