# P10I — Runtime overhead and representative four-GPU FIR

**PASS — bounded safe DMA deduplication, genuine 16-tap application execution and matched evaluation. No end-to-end improvement is demonstrated.** The new ordinary-DMA path is explicit opt-in; the original behavior remains default. Removing redundant commands reduces traffic, but the conservative driver-side ACK join exposes extra control transport latency. No change to MMP/MMAT, estimation, PPC, maintenance or hardware was made.

## Checkpoint and experiment boundaries

Verified P10H is checkpointed on `LIBRA` at `d8440991fc5d0d891fcf375c24b39dfed86c0fc1`, parent `30e1e7b8df078b9eb7ca1a46612793d8b1d20cef`. Its intended 70 files were hash-reviewed, with fresh paired-admission race and native/PPC integration checks. Bulk captures, binaries, archives, unrelated files and the pre-existing `RAW_EVIDENCE.md` deletion were excluded. P10H measurements remain unchanged.

The final P10I executable SHA256 is `aa79898d8002c7f3a6733d5bc0b6355b4bb3098154752acc45da0664d447310e`. `freeze.json`, `plan.json`, `application-identities.json` and each command journal identify the source, ISA, input, policy and executable. Four small-input pilots, eight evaluation-size correctness pilots, **40 independent matched repetitions**, and six separate original-control regressions complete. Large simulator processes run sequentially. Full detailed active pilots and compact repetitions retain native, PPC, CPU-output and request evidence.

Case names `legacy-*` mean **original ordinary DMA**, not `-legacy-migration`. That migration flag is false in every accepted active case; global and early LIBRA use the supported P9J retirement/reclamation lifecycle. Stock retains its original reactive-demand semantics. No historical timing samples are pooled with this cohort.

Development captures that hit the original 100k origin-record bound, and the superseded cache-clean/hot-free implementation, are preserved under `development-*` and excluded. The final workload reuses the existing bounded 1M-observation budget; no native queue, hardware capacity or policy limit was expanded. The final source was frozen again and every accepted comparison recollected after the lifetime correction.

## Why there were 9,204 ordinary flushes

`kernel.go` uploads code, arguments and a dispatch packet for each launch. `driver.go` then calls `markAllBuffersDirty`, regardless of which buffers the kernel accesses. `memorycopy.go` flushes all four GPUs before an overlapping dirty-buffer copy. Ordinary flush completion removes the request but never clears that conservative state.

| Original serial handoff category | Physical operations | Purpose / disposition |
|---|---:|---|
| Initialization H2D | 202 | Real input, zero output/history and coefficients; cold buffers need no cache flush. |
| Kernel preparations | 1,728 H2D requests | Three actual uploads ×576 original launches; computation and packets must remain. |
| Output verification | 576 D2H requests | Every original kernel output remains independently checked. |
| Post-kernel output visibility | 576 ×4 =2,304 flush requests | Protect real GPU writes. Retained conservatively; not a proof that each is minimal when another native cut may already have flushed it. |
| Warm preparation after completed D2H | 575 ×3 ×4 =**6,900 flush requests** | Provably redundant in this serial/quiescent sequence: the completed all-cache flush has no intervening GPU producer. |
| Total | **9,204** | 2,301 four-participant flush groups. |

H2D/D2H bypass caches and use native DRAM. GPU writes require acknowledged writeback before host visibility; H2D also requires eliminating clean resident copies that could become stale. Pending DMA, dirty evictions and accepted physical requests must complete. A read-only kernel cannot simply be exempted: its clean cached data matters to a later host overwrite. Flush counts alone establish neither redundancy nor application stall time.

## Permanent correction and safety contract

`Platform.EnableDMAOrdering()` / `-dma-ordering` binds the existing driver to a **global DMA-only cache-empty generation** on the serial R9 platform. It is not a second owner table, selective coherence service or migration controller.

1. Kernel admission and successful CU/cache accesses invalidate the certificate, including reads. Original buffer dirty propagation remains conservative.
2. A new dirty-generation copy waits for all admitted kernels, actual CU/pipeline/ROB/AT/TLB parents, accepted cache/RDMA/DRAM/DMA work and sender/receiver queues to retire naturally. No request is deleted. Existing P9I transport inspections are reused. Actual pipeline slots replace misleading sticky decoder/underflowing vector status bits; execution counters and scheduling are unchanged.
3. The existing four native ordinary `FlushReq`s run. Original request pointer/ID/source/destination correlations must match every ACK. Wrong, duplicate or missing ACKs cannot certify completion. New kernel/DMA admission and driver migration-control admission cannot interleave this group.
4. All real writebacks/physical descendants retire, with no intervening cache activity generation change. Only then does the driver issue the original DMA. Later copies may omit another flush while the same global empty-cache condition remains valid. Already-issued DMA must finish before a new kernel is admitted; independent kernels can still run together.
5. Waits wake on actual native engine events. There is no fixed-delay retry, fabricated ACK, altered cache command or modeled CPU service constant. An incomplete/changed proof fails closed.

**A DMA certificate is not an allocation-retirement certificate.** Ordinary flushes leave TLB mappings. A failing-first native regression caught `markAllBuffersClean` incorrectly authorizing hot `FreeMemory`; that transition was removed. The original hot-allocation free guard remains. Cold allocation reuse still requires native PID/birth, pending-command and engine checks. P9J source-frame release uses its separate proven epoch/translation/physical-reference retirement, unchanged by this feature. No general hot buffer-free capability is claimed.

The module source/test inventory is in `changed-source-inventory.json`: driver DMA/admission/free guards; read-only CU/ROB/AT/TLB/pipeline queries; runner wiring; the separate cascade caller and focused tests. The MMP/MMAT/estimator/PPC and native migration controllers have no production changes.

Failing-first evidence: `dirty-before.log` records four duplicate flushes on a second host read. `hot-free-before.log` catches the unsafe intermediate free transition. Final native tests verify required first dirty flushes, repeated host reads, host overwrite followed by original ISA consumption, GPU writes and exact host bytes, repeated launches, cold different-birth allocation reuse, independent paired kernels and original request completion. The four-ACK unit test rejects wrong-source/copied/duplicate ACKs and changed generations. `dma_wait_test.go` places an independent DMA behind **two live GPU producers**: it observes 20 deferred attempts, real native DMA queue backlog, four real flush ACKs and correct host/GPU bytes. No flush occurs while those producers remain active. These controlled protocol tests are separate from application results.

## Genuine application and representativeness

Only one candidate was needed: the repository's original Hetero-Mark `FIR` ISA supports its original **16 taps**, `coefficient[i]=i` and `input[i]=i`. The distinct `-fir-cascade` profile composes two useful filters per independent pair: **GPU1→GPU2 and GPU3→GPU4**. Each producer filters its private input into a native unified intermediate initially owned by that producer. Its consumer filters that same logical intermediate into private output. Each stage has a separate zeroed original history buffer. No counter-training phase, oracle placement or synthetic observation is introduced.

Both producer outputs are verified before consumers run; both independent kernels in a round execute together. Every original upload, `RunChecked` boundary and output check remains. Exact float32 CPU convolutions independently compute stage1 and stage2; stage2's reference uses CPU stage1, not the GPU result. All four outputs match exactly. Original one-tap handoff, stationary applications and other allocation profiles remain separate and unchanged.

| Configuration | Signal floats/stage | Taps | Workgroups/GPU | Actual issuing CUs/GPU | Kernels | Checked output values |
|---|---:|---:|---:|---:|---:|---:|
| Correctness pilot |16,384|16|64|64|4|65,536|
| Fixed evaluation |32,768|16|128|64|4|131,072|

All 319,488 logical requests in each evaluation complete exactly once. Each GPU issues 42,496 vector requests, including 2,048 writes. All four GPUs do useful computation; at most the two independent pair stages run concurrently. Issuing-CU count is not a cycle-utilization or peak-FLOP measurement. The large case performs 2,096,672 useful multiply/accumulate iterations versus the old control's identity-filter work; different workloads' elapsed times are not an optimization comparison.

Initial allocated bytes are 282,624 /151,552 /282,624 /151,552 on GPUs1–4. Unified intermediates contain32 pages per producer, with distinct native births, VAs and PAs. All modes match those identities and useful vector-request multisets. Capacity is far below4GiB/GPU; no pressure/eviction regime is manufactured. This improves per-kernel compute granularity and participation, but does not match the paper's38MB/GPU FIR footprint or its translation/fault hardware.

Consumer GPUs each perform40,433 remote-owner logical data requests, but only2,175 RDMA reads. The original16-tap reuse is largely served by caches/merges within a kernel, rather than repeated whole-page remote transfers. Actual per-CU input-line sets and halo accesses explain this traffic in `workload-memory.json`. This is genuine FIR reuse, distinct from the control's four streaming shared-input passes and repeated verification flushes.

## Actual policy and physical outcomes

At length32,768, both active modes produce64 authentic Tier-1 predictions and256 candidate instances. Unique candidate accuracy is **100/160=62.5%**; instance accuracy **168/256=65.625%**. All320 original PPC evaluations defer with `insufficient_requester_estimate`. Known initiating/requester estimates at those decisions are zero. No mappings, physical migrations, rejections, cancellations or source releases are manufactured; pending/waiting PPC populations finish at zero.

`causal-estimates.json` retains representative original CU/GPU/PID, root/request/event, monitor-way/generation and allocation identities. Predicting consumers first fault on remotely owned input. Valid local output estimates arrive later or belong to a different monitored page/generation; they cannot be borrowed to populate the input estimate. Additional workgroups produce candidates, but do not make remote input accesses valid local-counter evidence. No omitted valid completion notification is demonstrated. Later events are used only to explain/scoring, never online evidence.

Data-prefetch accuracy and genuinely new PTE-prefetch accuracy are **N/A(0/0)**. Timely data page coverage is **0/64** and access coverage **0/80,866** against matched visibility. Remote PTE service/cache-line reuse is not local-data page coverage. All visibility/global/early repetitions have4,350 RDMA requests,278,400 payload bytes and835,200 wire bytes; PMC bytes are zero. Stock instead performs64 reactive copies totaling262,144 bytes with zero RDMA demand requests. Those are reactive moves, not speculative prefetches or P9J source-release evidence. No real repeated PPC-selected move occurs.

The original positive control still has68 migration proposals:62 complete, four reject before control and two cancel safely. The62 completions comprise34 initiating-demand and28 timely speculative moves, with28/28 useful data accuracy,28/64 page coverage,7,168/16,384 access coverage,253,952 copied bytes and62 checked source releases. Demand RDMA falls16,384→512. No new PTE prefetch or natural repeated move occurs. Exact native tokens, owner transitions, byte/ACK joins, final mappings and capacity conservation are validated in `control-analysis/*-native-ledger.json` and the underlying captures.

## Complete workload timings

All numbers below are simulated **ns**, including initialization, useful kernels, synchronization and verified output delivery/quiescence. Each cell lists all five independent runs. Speed ratios use medians; values near1 within observed variation are not improvements.

| Ordinary driver | Mode | Raw complete times(ns) | Median | Min–max | Stock/time | Visibility/time |
|---|---|---|---:|---|---:|---:|
| Original DMA | stock | 347383, 348247, 347305, 347305, 347343 | 347,343 | 347,305–348,247 | 1.000000 | 0.194393 |
| Original DMA | visibility | 67535, 67483, 67521, 67535, 67481 | 67,521 | 67,481–67,535 | 5.144222 | 1.000000 |
| Original DMA | global | 67509, 67491, 67471, 67435, 67533 | 67,491 | 67,435–67,533 | 5.146508 | 1.000445 |
| Original DMA | early | 67475, 67523, 67519, 67525, 67531 | 67,523 | 67,475–67,531 | 5.144069 | 0.999970 |
| DMA certificate | stock | 348741, 347081, 347797, 347235, 347953 | 347,797 | 347,081–348,741 | 1.000000 | 0.195393 |
| DMA certificate | visibility | 67957, 67991, 67931, 67957, 67939 | 67,957 | 67,931–67,991 | 5.117898 | 1.000000 |
| DMA certificate | global | 68003, 68003, 68007, 67939, 67931 | 68,003 | 67,931–68,007 | 5.114436 | 0.999324 |
| DMA certificate | early | 67941, 67979, 67941, 67927, 67989 | 67,941 | 67,927–67,989 | 5.119103 | 1.000235 |

All paired difference distributions are retained:

- `legacy-early minus legacy-global`: -34, 32, 48, 90, -2 ns; median 32 ns.
- `legacy-early minus legacy-visibility`: -60, 40, -2, -10, 50 ns; median -2 ns.
- `legacy-global minus legacy-visibility`: -26, 8, -50, -100, 52 ns; median -26 ns.
- `ordered-early minus legacy-early`: 466, 456, 422, 402, 458 ns; median 456 ns.
- `ordered-early minus ordered-global`: -62, -24, -66, -12, 58 ns; median -24 ns.
- `ordered-early minus ordered-visibility`: -16, -12, 10, -30, 50 ns; median -12 ns.
- `ordered-global minus legacy-global`: 494, 512, 536, 504, 398 ns; median 504 ns.
- `ordered-global minus ordered-visibility`: 46, 12, 76, -18, -8 ns; median 12 ns.
- `ordered-stock minus legacy-stock`: 1358, -1166, 492, -70, 610 ns; median 492 ns.
- `ordered-visibility minus legacy-visibility`: 422, 508, 410, 422, 458 ns; median 422 ns.

The active/visibility differences change sign and lie within observed variation. With zero active native actions, they do not establish an early-restart or prefetch benefit. The roughly5.1× stock-relative ratio is already present in visibility-only because it avoids stock's reactive demand migration; it is not LIBRA prediction speedup. The new driver's non-stock paired increases are consistently positive, about0.4–0.5µs. Stock differences vary in sign and do not support a reliable improvement.

## Driver costs and why fewer flushes are slower

The evaluation reduces ordinary flushes **40→8**, with two completed flush groups and28 subsequent/cold commands needing no additional flush. Native H2D/D2H requests remain **212/128** and payloads **789,392/524,288 bytes**. Measured DRAM writes are1,313,680 bytes in visibility/active modes; subtracting independently identified H2D/PMC payloads leaves524,288 dirty-output writeback bytes in both drivers. This derived classification agrees with all original output writes; no dirty data or verification is omitted. `physical-bytes.json` retains every run's measured totals and derivation. Stock adds262,144 bytes of destination-copy writes.

Ordinary flush interval union falls about6,280→2,480ns in the primary application. These intervals overlap DMA; their reduction is not application time saved. The certificate path waits for the complete driver-visible flush ACK join **before sending the DMA request**, exposing transport that the original CP-local ordering overlaps. A real native probe verifies source CP flush completion before all64 actual physical reads and exact4,096-byte output in each driver:

| Driver | Source CP flush ACK send after kernel(ns) | First real DMA physical read(ns) | Host copy complete(ns) |
|---|---:|---:|---:|
| Original DMA | 423 | 426 | 871 |
| DMA certificate | 423 | 1,015 | 1,459 |

`dma-native-timing.json` contains the original message/response IDs and CP/DMA/driver timestamps. Both source-local flushes finish at423ns. The original physical read starts at426ns; the conservative driver join delays it to1,015ns and host completion by588ns. CP/DMA physical service is essentially unchanged. The measured difference exposes the ACK return plus a subsequent request trip across the original PCIe topology, rather than slower DRAM or more GPU work. This is a controlled timing explanation, not an application runtime sample. No nominal PCIe parameter or fixed artificial delay was changed. The extra conservative join remains explicit/default-OFF; fewer commands alone do not justify recommending it as a performance optimization. Safely prequeuing DMA while retaining a correctly correlated CP-local physical-admission gate and final all-participant completion join would need its own ordering/backpressure proof. This phase does not assume that proof or reorder native reads to obtain a favorable result.

The original control's fresh, **single-run descriptive regressions** show the same effect; they are not five-trial performance claims:

| Case | Complete ns | Ordinary flush requests | Flush interval union ns | Completed LIBRA copies | Demand RDMA |
|---|---:|---:|---:|---:|---:|
| 1-legacy-visibility | 3,683,551 | 9,204 | 1,630,894 | 0 | 16,384 |
| 1-legacy-global | 3,848,255 | 9,204 | 1,630,814 | 62 | 512 |
| 1-legacy-early | 3,844,841 | 9,204 | 1,630,818 | 62 | 512 |
| 1-ordered-visibility | 3,812,807 | 2,304 | 412,992 | 0 | 16,384 |
| 1-ordered-global | 3,987,211 | 2,304 | 412,965 | 62 | 512 |
| 1-ordered-early | 3,982,063 | 2,304 | 412,967 | 62 | 512 |

The new driver lowers control flush traffic9,204→2,304 and its union roughly1.63ms→0.413ms, but the exposed data-admission round trips increase complete time. H2D/D2H counts remain1,930/576, outputs and policy populations match, and useful work is unchanged. General driver effects are not attributed to LIBRA prefetching.

## Remaining LIBRA-specific cost

The representative multi-tap application incurs **zero** policy-controlled migration synchronization, so global quiescence cannot explain its active/visibility difference. The positive control supplies separate migration-active evidence. With the new driver, global/early complete times are3,987,211/3,982,063ns versus3,812,807ns visibility: incremental costs174,404/169,256ns in those descriptive runs. Early restart retains a small observed benefit, not net speedup.

| Native stage, median ns/copy | Global control | Early control |
|---|---:|---:|
| Admission→reservation |150|150|
| Global producer closure |853|853|
| Physical/RDMA drain |597|597|
| Final cache/TLB flush-control interval |805|805|
| Local dirty-cache flush child interval |116|116|
| Receiver-ready before copy |n/a(post-copy restart)|1,007|
| Reservation→copy issue |2,259|3,272|
| Real copy/ACK |1,181|1,137|
| Copy ACK→Finish |1,217|151|
| Admission→Finish |4,807|4,716|

These are medians of actual event intervals and are not additive independent costs. Early receiver/compute/RDMA joins overlap where specified by P10G. Epoch unions are298,230/292,632ns, copy unions73,250/70,938ns and guaranteed all-paused unions203,946/167,896ns. They are not asserted to equal exposed application slowdown.

Early copying has4,032 genuine CU completions strictly inside28 speculative-copy intervals:1,792 vector reads,1,792 vector writes and448 instruction reads, all on protected-unrelated pages. Global copying has none. Full CPU output, page-isolation, complete-copy and checked-release guarantees still pass. Host `RunChecked` still waits for native Finish; early restart cannot launch later host work through that boundary. Global producer closure, transport drain, complete cache/TLB reset and receiver readiness remain the dominant measured incremental barriers in this migration-active control. All unrelated GPUs still participate in the pre-copy cut.

## Validation, limits and next action

Both complete Go suites pass, together with current driver/paired-admission races, live-producer DMA/backlog tests, original MMP Figure8/MMAT/estimator/PPC, P10D Resume/cancellation, P10B retry/discard, P10C cold allocation, P9I delayed writes, P9J retirement/reuse/repeated native movement, four-GPU selected destinations, P10G isolation and P10F negative counterexamples. Original FIR2/4 references and genuine Transpose/Convolution CPU/output/identity tests pass. `validation-all/commands.json` contains exact commands/exits. Expected recovery and full-aperture failures remain separately classified **BLOCKED**. Ordinary-suite success does not implement those capabilities.

Exact live/offline replay passes on three primary active captures and both new-driver migration-active controls, comparing ordered audit plus full counter/MMAT/estimator/PPC state. The complete source/executable seal remains valid. Compact review inventory excludes all detailed bulk captures, superseded development datasets, binaries, PNG previews, caches and unrelated changes.

The next architectural step depends on the research target. To reduce the positive control's incremental native cost, P10F/P10G require a **lossless page-selective producer/cache-victim/transport barrier**, preserving unrelated MSHRs and dirty state, actual AT-send fencing, all old-A descendants and source-PMC lifetime before copy/reuse. Removing global ACKs is not a valid substitute. It must pass delayed-send/writeback/reuse/repeat tests and prove useful unrelated progress during the pre-copy cut.

For this more substantial application, that barrier alone would change nothing: the unchanged PPC selects no moves. Before a broad campaign, establish a representative migration-active application with valid same-CU causal monitoring and page-level reuse beyond cache-line reuse, or specify the measured Tier-1/paper counter/translation population gap. Do not fabricate local samples or retune thresholds to force it. A smaller bounded driver follow-up could investigate CP-correlated DMA prequeueing to hide its transport while keeping the complete join; the present negative result does not authorize dropping that join.

Historical Phase3 remains **PARTIAL**: two TLB levels/shared MMU, Tier-1 observations and untimed management/counter callbacks differ from the paper's GMMU/fault/interrupt model. Full page-selective synchronization, general recovery and full-aperture routing remain unsupported. Hardware, page size, costs, thresholds, maintenance and benchmark computation were not tuned. No eight-GPU work or further phase began.

[Raw-time supervisor plot](../../results/libra/p10i/application-times.svg) · [Ordinary-flush supervisor plot](../../results/libra/p10i/ordinary-flushes.svg). These plot completed measurements and keep overhead reduction separate from LIBRA-attributable performance. **Phase10I ends here.**
