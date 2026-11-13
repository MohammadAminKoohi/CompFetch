# P10J — Requester evidence and a four-GPU FIR analysis bank

**PASS — requester-evidence root cause established, two demonstrated native lifetime defects repaired, and a genuine four-GPU FIR analysis bank evaluated. No LIBRA-attributable speedup is demonstrated.**

## Entry checkpoint

P10I was independently checked and committed on `LIBRA` as `868a2450d3c258bea2ca9b4551359fd4e576b854` (parent `d8440991fc5d0d891fcf375c24b39dfed86c0fc1`). All 105 entries of its review inventory matched; the checkpoint contains those files and the inventory. Fresh P10I native/DMA/cascade race checks passed. Its 40-run cohort was not repeated. Bulk traces, executables, archives, the pre-existing `RAW_EVIDENCE.md` deletion and unrelated files were excluded. P10A–P10I measurements remain unchanged.

The P10I DMA certificate remains opt-in and default OFF. Its extra control round trip is not optimized here. The new application uses the original DMA path in every mode.

## Exact monitoring contract and the 320 decisions

The paper (IV-B2–4, Figures 9–11) learns per-SM page streams from last-level TLB misses, retains a representative monitoring VPN per MMAT way, and updates that way from local-page counter reports. It describes GMMU local-access registers, threshold interrupts and runtime filtering. It does not specify our numeric reporting threshold or a fully timed interrupt implementation.

The supported Tier-1 implementation is more specific:

1. A genuine **vector L2 learning miss** establishes/updates the original CU's MMAT way. Shared-hierarchy merges do not manufacture additional L2 misses.
2. An actual local **L1 vector lookup**, whether hit, miss or merge, retains the live source GPU/CU/PID and representative monitor at lookup. A later successful CU demand completion must match its original root and current native allocation birth, mapping version, PA and owner. Remote, stale, failed and duplicate attempts cannot supply local evidence.
3. The existing estimator consumes those completed units, with threshold four, and updates the existing 8-bit MMAT count. Monitor replacement/retirement cannot inherit an obsolete residual or known count. An unknown count remains null.
4. A later real Tier-1 visibility fault triggers the original MMP. Its estimate is historical per-way evidence from that CU, not a future-access oracle. PPC separately retains explicitly attributed per-GPU page evidence. The audit checks all potentially available reports for the requesting GPU/page, not only one selected CU.

`audit.py` joins the preserved P10I raw trace, pipeline audit, cold native bindings and every original PPC decision. `p10i-decision-ledger.json` has all 320 decisions; `p10i-prediction-contexts.json` retains their 64 original prediction contexts, event/request/root IDs, source identities, native births/versions, MMAT generations and later real completions/reports. No audit output feeds the online policy.

| First missing condition in the representative P10I run | Decisions |
|---|---:|
| No eligible requester-local vector lookup before the decision | 320 |
| Eligible local lookup existed but its monitor was omitted | 0 |
| Earlier qualifying local units existed but threshold/report delivery blocked them | 0 |
| Available valid report was rejected for the wrong CU/page/way/generation | 0 |
| Correct prior monitor invalidation was the first cause | 0 |
| Observation/report/state transition was lost | 0 |

These are first-cause categories. Nonexclusively, all 320 have an existing **remote** representative monitor, no qualifying local units for it, historical stride learning without a known count, and a same-CU local report only later. Thus “the report is later” is true but is not evidence of a delivery defect: even the first eligible lookup is later.

There are 32 predicting CUs across GPUs 2/4, each offering two genuine faults. Their 1,054 later eligible local lookup completions reconcile with explicit counter dispositions: 510 admitted and 544 correctly unmonitored. No eligible completion silently disappears. The other three detailed P10I active pilots independently reproduce the same 320/320 classification (`crosscheck-summary.json`), without rerunning their workloads.

| Real original source, PID 1 | Original demand root | L2 learning event / ns | Prediction event / ns | First later local lookup event / ns | First local report event / ns |
|---|---|---|---|---|---|
| GPU2/CU0 |5969982|456044 /45843|463493 /46240|468490 /47490|518054 /51238|
| GPU2/CU4 |5969928|456045 /45844|463497 /46242|809879 /54273|851057 /54994|
| GPU4/CU44 |5970001|455452 /45837|463477 /46232|786040 /54018|843607 /54739|

Across all 64 prediction contexts, first-local-lookup minus decision is **1,039 /8,179 /8,742 ns** (minimum/median/maximum). First report minus decision is **4,609 /8,863 /9,432 ns**. Original demand to visibility trigger is 399/559/719 ns.

The FIR loads remote input before computing and writing local output. CU0's boundary-history accesses also follow the initial remote input loads. Both simultaneously admitted workgroups fault before useful local reporting. GPU1/3 producer evidence cannot be relabeled as GPU2/4 requester evidence. Completing more taps or receiving the remote data does not turn those remote accesses into local counts. No counter/MMAT/estimator/PPC production repair is justified for these 320 cases.

## P3 fidelity: what is causal and what remains approximate

| Candidate explanation | Evidence and conclusion |
|---|---|
| Cold requester / genuine FIR dependencies | Directly causal: zero earlier eligible vector lookups in every predicting CU. Local history/output activity follows input demand. |
| Cache-line reuse | Genuine and material to profitability: many tap-level logical loads reuse a small number of physical cache lines. Counter units are not independent RDMA transactions. |
| Selective monitoring | Explicit Tier-1 limitation. Later local operations can lack a representative monitor; the audit preserves those dispositions. It does not explain a lost earlier eligible report here. |
| Shared L2/MSHR learning | Only real representative L2 misses teach MMAT. This changes which CUs learn compared with the paper's translation hierarchy. Original L1 roots retain source identities; merging is not permission to invent learning events. |
| Scalar population | Each prediction context has 40 earlier owner-local scalar L1 lookups. They are outside the declared vector population. They are not remote-input evidence and cannot be silently counted or borrowed. A paper-equivalent scalar/constant-data domain requires a separate justified event/learning/counter contract. |
| Lookup versus successful-completion timing | Completion qualification and threshold delivery can delay counts, but even instantaneous reporting cannot precede the first eligible lookup, which is already later than every P10I decision. |
| Tier-1 visibility versus paper far fault | The actual triggers follow real MMU visibility admission, not a simulated NVIDIA far-fault interrupt. Structural fault/CPU timing can change future event ordering; no measured missing transition establishes it as the cause of these 320 unknowns. |
| Hardware interrupts / CPU callbacks | Untimed host callbacks do not reproduce hardware counter registers, interrupt cadence or CPU runtime service. Adding an arbitrary delay to wait for later output would not repair the recorded online evidence. |

P3 remains PARTIAL. Full paper counter/fault fidelity is not claimed. The current result establishes completeness for the supported Tier-1 population, not completeness of every NVIDIA memory-counter domain.

## Two fixed useful application configurations

The predeclared candidates both use the original Hetero-Mark `FIR` ISA and 16 taps at 16,384 floats. Each GPU first produces a distinct owner-local unified intermediate from its private original input. The placement is defined by those producers before observation.

- **Four-channel cascade (`-fir-bank=1`):** four frontends followed by peer-side second filters, 8 useful kernels. Its stock development pilot verifies all 131,072 output values. Its superseded active development capture is incomplete and is not a result.
- **Four-channel analysis bank (`-fir-bank=2`, selected):** each frontend is consumed by two distinct other GPUs. Branch A uses coefficient `i` on peer XOR1; branch B uses `(-1)^i*i` on peer XOR2. These are distinct numerical responses, not repeated training executions. All four GPUs compute a frontend and both analysis branches, 12 useful kernels total.

Every signal starts with `input[i]=float32(i)` and an independent zero history. The CPU evaluates each complete convolution, then evaluates analysis references from the CPU frontend, not the GPU result. Every output is checked exactly. Code, argument and packet uploads are real timed native H2D operations.

The bank preuploads its immutable kernel inputs cold, completes all frontends, then queues each GPU's two analysis kernels in its original FIFO. Different GPUs may advance to branch B independently. Every immutable output is verified at the end. No application dependency, required upload, cache acknowledgment or output verification is removed. The original one-tap and P10I cascade profiles remain unchanged.

Each launch has 64 workgroups of 256 threads. Each GPU performs 192 workgroups across three kernels and verifies 49,152 output values. All 64 CUs/GPU issue useful vector operations. This is participation, not cycle utilization or peak occupancy. The total verified output is 196,608 values. Each of the 64 shared physical pages has three actual GPU users; the remote-demand denominator is 128 destination-page lifetimes. These small footprints do not reproduce the paper's FIR working set or capacity-pressure regime.

## Demonstrated compatibility defects and permanent repairs

Two source-level request-lifetime defects were exposed while integrating this fixed application. Neither changes the original LIBRA algorithms or manufactures evidence.

**Writearound-cache discard.** A genuine stock bank run quiesced with GPU3's analysis kernel incomplete: 49 workgroups and 791 requests remained. A representative AT physical child and its L1 cache response were real, but a resurrected MSHR had lost its completion-table parent. `hardResetCache` cleared parent tables without clearing the directory pipeline/output buffer; finite old incoming transport could also survive its ACK. The existing writethrough repair had not covered writearound caches.

Failing-first `TestP10JDiscardDirectoryPipeline` (latencies0/3) and `TestP10JDiscardQueuedIngress` reproduce both violations. The repair resets the existing directory stage and includes producer-closed direct ingress before a discard ACK. It uses the existing CU/ROB logical retry contract; it does not delete logical demands or accepted physical work to fake a drain. Native responses, exact retry bytes and no orphan MSHR are checked. Old mocked control fixtures now use real direct input transport; the P9C non-target-discard assertion remains intact.

**Virtual instruction parents versus physical retirement.** A later early-restart repetition did not finish. A separate read-only snapshot showed all CU/AT producers closed and no RDMA transactions, with an epoch still reserved and all four physical-drain acknowledgments outstanding. The existing R9 query also waited on the virtual instruction cache *upstream* of its AT. Cancelling a translation can leave that virtual parent waiting until the final discard, while the final discard is ordered after physical drain.

Failing-first `TestP10JVirtualInstructionParentPhysicalDrain` uses the actual R9 cache, AT, native links, real closure/final-flush/restart ACKs and DRAM bytes. It establishes that cycle with no outstanding physical descendant. The query now distinguishes migration physical retirement from ordinary-DMA natural reference retirement. Migration still includes AT physical sends/responses, physical caches, RDMA, DRAM and transports. **Final instruction-cache discard/invalidation and TLB ACKs remain mandatory before copy/isolation.** A true physical-drain query is not a source-isolation certificate or permission to reclaim a frame. The stronger ordinary-DMA query still includes the virtual parent. The test rejects an early clean-cut claim, then verifies a retained same-PID retry with original ancestry, correct bytes and one completion.

The former incomplete cohort and all completed measurements from its executable are retained under `pre-virtual-drain-fix/` and excluded. No fixed delay, synthetic ACK, dropped CU request, new controller, owner table, counter or predictor is introduced. Clean/dirty repeated movement, delayed old writes and early source reuse pass immediately after the correction. The accepted cohort was collected again from the new source/executable seal.

The bank also reached the original 256-action recording bound. It uses the existing finite 4,096-entry application history, as other applications already do. This expands retained host identities, not native queues, simulated capacity or policy admission throughput. Its capacity boundary test remains in the gate. The failed capture is preserved.









## Final matched measurements

Final executable SHA256: `93bdb15ae3d955898c36a7f7c57a6f53f028efad7ddae13532ec8a6eeb9bedee`. `freeze.json` seals the Go/module sources and the fixed plan. Four correctness pilots and **20 fresh independent repetitions** all pass matched cold mappings, useful-vector-request multisets, output hashes, exactly-once request accounting and native lifetime checks. Large simulator processes are sequential; DMA deduplication is OFF. No superseded sample is pooled with this cohort.

All values below are simulated **ns**, from initialization through final verified output delivery/quiescence. CPU reference arithmetic and host callbacks have no separately modeled cycles.

| Mode | All five raw complete times (ns) | Median | Min–max | Stock/median | Visibility/median |
|---|---|---:|---|---:|---:|
|stock|384827, 384179, 384475, 384803, 384425|384475|384179–384827|1.0000×|0.2229×|
|visibility|85703, 85701, 85727, 85723, 85655|85703|85655–85727|4.4861×|1.0000×|
|global|143881, 126613, 132709, 137831, 187109|137831|126613–187109|2.7895×|0.6218×|
|early|123725, 168241, 190303, 131825, 168445|168241|123725–190303|2.2853×|0.5094×|

Global LIBRA's median is 60.824% above visibility; early restart is 96.307% above it. Every active run is slower than its paired visibility run, with disjoint sample ranges. **No LIBRA-attributable speedup is demonstrated.** Stock instead performs 64 reactive copies, retains its sources and still services second-consumer demand remotely. Visibility removes that reactive migration policy; its large stock-relative benefit cannot be attributed to prediction.

Early-minus-global paired differences (ns): -20156, 41628, 57594, -6006, -18664. Three are negative and two positive. Native action populations differ with actual event ordering, so this is not a fixed-action isolation experiment. There is no reliable early-versus-global application advantage in this cohort.

![All accepted raw runtime samples](../../results/libra/p10j/application-times.png)

## Prediction, evidence, accuracy and coverage

The primary P10I conclusion survives: local evidence must precede a decision. Here the useful frontend kernels genuinely provide it. All non-suppressed pilot predictions have earlier same-CU native monitor evidence (`global-known-predictions.json`, `early-known-predictions.json`). In the repetitions, most decisions remain known; the few later unknowns are preserved.

| Run | Emitted MMP requests; known initiating | Known requester / all PPC evaluations | Unique candidates correct / total | Candidate instances correct / total | Data-prefetch useful / complete | Timely destination-pages /128 | Timely data accesses /161672 |
|---|---|---|---|---|---|---|---|
|1-global|98; 98|529/529|38/294|42/312|2/7|2/128|2528/161672|
|1-early|98; 98|523/523|38/299|46/320|3/5|3/128|3792/161672|
|2-global|98; 98|514/514|36/294|40/309|0/2|0/128|0/161672|
|2-early|97; 97|572/572|38/292|46/311|1/3|1/128|1264/161672|
|3-global|99; 99|525/525|36/297|40/315|0/2|0/128|0/161672|
|3-early|117; 116|775/778|38/326|50/380|5/10|4/128|5056/161672|
|4-global|100; 100|524/524|34/296|34/311|0/1|0/128|0/161672|
|4-early|107; 107|594/594|34/311|42/344|0/2|0/128|0/161672|
|5-global|98; 98|514/514|36/295|40/312|5/12|5/128|6320/161672|
|5-early|113; 110|691/697|38/306|46/343|5/12|5/128|6320/161672|

Candidate counts exclude initiating pages and include unused finite-ROI candidates; repeated instances are separate. Exact candidate timing has no unresolved ties here. Conventional recall is not supplied: the established future-candidate horizon/coverage contract does not define a conventional FN opportunity set. Timely page coverage is not relabeled recall.

The visibility control has 64 shared physical pages, each genuinely used by three GPUs, giving **128 destination-page lifetimes**. Its 161,672 eligible remote-owner logical data reads cause only 8,696 RDMA reads: the unique per-CU remote cache-line set independently reconciles exactly. Genuine 16-tap reuse is largely cache-line reuse, not one independent remote transaction per logical lookup. Each GPU allocates 323,584 bytes initially, far below 4 GiB. No capacity pressure is manufactured.

Nine later unknown evaluations occur in two early runs. New representatives GPU4/CU62, GPU4/CU19, GPU2/CU55 and GPU3/CU9 each have 348 earlier local completions explicitly marked `no_monitor_at_lookup`. The shared L2 learned through other representatives during that frontend work. Their newly learned remote stream cannot retroactively count it. Four initial decisions are already pending; five resumed decisions defer for the current unknown estimate. Two resumed original requests retain `Reported=255`, but the existing PPC per-GPU table has since received the newer unknown request. `Resume` intentionally reevaluates that current table; it does not restore stale `Request.Reported`. `bank-unknown-decisions.json` preserves all nine originals and their superseding requests. No valid report was lost.

| Run | Migration proposals / completed | Initiating / timely speculative / late useful / unused speculative | Copied bytes; released frames | Completed maps | New speculative PTE services used in valid lifetime / complete | New initiating PTE services | RDMA requests |
|---|---|---|---|---|---|---|---|
|1-global|17/8|1 /2 /0 /5|32768; 8|244|28/147|0|39079|
|1-early|16/6|1 /3 /0 /2|24576; 6|245|27/148|0|29941|
|2-global|9/6|4 /0 /0 /2|24576; 6|241|30/147|0|31982|
|2-early|18/14|11 /1 /0 /2|57344; 14|229|29/143|0|44805|
|3-global|10/7|5 /0 /0 /2|28672; 7|243|29/149|0|35879|
|3-early|34/16|6 /4 /1 /5|65536; 16|256|6/146|6|47515|
|4-global|12/8|7 /0 /0 /1|32768; 8|242|28/149|0|38484|
|4-early|15/8|6 /0 /0 /2|32768; 8|252|21/151|0|27430|
|5-global|33/13|1 /5 /0 /7|53248; 13|242|25/145|0|61472|
|5-early|36/13|1 /5 /0 /7|53248; 13|244|10/133|8|41411|

Across the ten active repetitions there are 200 migration proposals: 99 complete and release their exact source frames; 101 are safely rejected before control as `unsupported_or_conflicting_migration`. All 101 rejected pages are genuinely stationary native allocations, with matching original births (`rejection-contracts.json`); their migration eligibility is not bypassed. Cancellations are zero. Every final PPC pending/waiting population is zero. All native mapping/migration decisions and rejection reasons remain in `cohort-migration-ledger.json` and `cohort-decision-dispositions.json`.

Every completed physical copy transfers 4,096 bytes in 64 source chunks and has a checked source release. Initiating-demand moves are excluded from speculative accuracy. Unused completed speculative moves remain in its denominator; zero-action modes have N/A(0/0), not zero-percent accuracy. No natural repeated move is selected in this cohort: maintenance remains zero and the original recent-migration state protects already-moved pages; later decisions explicitly select mapping/no-op with `recent_migration`. Controlled P9J tests separately prove repeated movement and actual different-birth frame reuse; a source release in this application is not automatically claimed as observed reuse.

**Scoring adaptations preserve populations.** Concurrent launches are matched by GPU and per-GPU ordinal, keeping original IDs/timestamps and per-address request occurrence order. An unused move has no first-demand latency pair but remains a failed speculative prefetch. Triggered-table suppression is distinct from an unknown estimate. PTE accuracy excludes already-Ready ACKs, joins to existing services and initiating services, and checks use in the granted mapping lifetime. The raw `ProactiveServices` counter also includes native post-copy requester mapping; that is separately reconciled from its exclusive source callsites, not counted as a second speculative PTE/data operation. No historical scorer or dataset is overwritten.

## Genuine coordinated destination and timing evidence

Run 3-early contains a real original-PPC non-requester destination: `ppc-179`, PID1/VPN91/birth91, original GPU4/CU40 event465252/request6352554. It selects GPU 1 while source ownership is GPU3. Native request18838804, epoch16, copies PA12885012480→4295348224; committed mapping version 2 names owner GPU 1. The actual requester GPU 4 receives the matching remote visibility token, not a false local mapping. Copy starts 145,337 ns, completes 151,122 ns; source retirement/release and commit are 151,122 ns, Finish 151,273 ns, native response 151,306 ns. This additional timed requester-PTE service accounts for the one-service difference in the raw proactive counter. All outputs and request identities pass. Controlled tests are not substituted for this real policy event.

The bank now distinguishes evidence availability from prediction quality. Some known estimates correctly yield useful timely copies; others select pages the chosen destination never accesses. For example, sourceGPU2/VPN59→GPU3 is a real unused speculative move: GPU3 is not one of that channel's two consumers. The original MMP extrapolates a historical way, and PPC correctly applies its supplied forecast; it is not a native destination error. Representative 255-versus-12 estimates yield 370×(255−12)=89,910 ns, above 4,648 ns. Those are causal historical estimates, not measured future misses. No retrospective knowledge changes the online choice.

The small contiguous allocations, per-CU representative learning and mixed frontend/analysis streams yield low candidate accuracy. Known local lookup counts do not guarantee correct future page/GPU candidates, independent RDMA misses, or sufficient lead time. The unchanged 16-tap application reuses cache lines extensively. Global cuts invalidate unrelated cache/TLB state and create refetch/retry traffic: active RDMA ranges are much higher than visibility's 8,696, despite some useful data prefetches. This is separate from the original one-tap positive control's traffic reduction.

## Measured migration cost and useful overlap

| Run1 case | Native admission→Finish interval union (ns) | Copy interval union (ns) | Guaranteed all-GPU pause lower-bound union (ns) | Copies with useful CU completions strictly inside | CU completions inside copying |
|---|---:|---:|---:|---|---:|
|global|59149|13168|33559|0/8|0|
|early|45221|18520|20412|6/6|61166|

Run1-early includes 35,566 vector completions inside those copies. For the first copy, native 30,572–34,605 ns, GPU1/CU63 completes original request 6200444 through retry 6839667 at 32,356 ns on VA 265216 (VPN 64), distinct from migrating VPN 59. Original ancestry and owner 2 are retained. This is useful original-ISA memory work, not a lifetime-overlap estimate.

These are measured interval unions and strict CU completion events, not a sum presented as application stall. Native stages and proof identities are in the compact ledgers and full receipts. Initial global closure, physical drain, dirty flush, TLB invalidation and receiver readiness remain. Early restart overlaps real B work with copying A, but changes feedback/event ordering and action counts. It does not preserve unrelated cache contents through the pre-copy global flush.

| Run1 disjoint time difference versus visibility (ns) | Before first kernel | Kernel interval union | Inter-kernel gaps | Final output/native tail | Quiescence after output | Complete difference |
|---|---:|---:|---:|---:|---:|---:|
|global|0|59731|0|-1553|0|58178|
|early|0|39365|0|-1343|0|38022|

Only these disjoint partitions add to the complete difference. Native stage service times overlap kernel/control work and are not added again. The output tail includes real DMA/flush service and any native work after the final kernel; it is not labeled entirely as CPU computation. No analytical cost is reported as measured speedup.

## Lead-time examples from accepted repetitions

All fourteen run-1 copy timelines, including unused operations, are retained in `representative-migration-timelines.json`. Examples below use native Finish, not just copy ACK, as completion. Missing destination demand remains N/A and the operation remains in the unused-prefetch denominator.

| Run/action | Population | Prediction ns | Copy command / ACK ns | Native Finish ns | First destination demand ns | Later local uses |
|---|---|---:|---|---:|---:|---:|
|1-global /ppc-56|timely speculative|24504|51918 /53632|54850|95305|1264|
|1-early /ppc-45|timely speculative|24499|45199 /47450|47601|76861|1264|
|1-early /ppc-64|initiating demand|24508|68872 /70935|71086|23997|184|
|1-early /ppc-13|unused speculative|24401|30572 /34605|34756|N/A|0|

## Recommendation and remaining limits

**Retain the current Tier-1 monitoring model for the requester-evidence question.** Do not add a GMMU/interrupt system or broaden counts merely to make P10I migrate. Its 320 unknowns are explained, while useful original-ISA frontend computation naturally supplies requester evidence in this bank. A future P3 fidelity extension must first define the actual scalar/constant/vector lookup domain, register-before-monitor behavior and timed report/fault contract; these cannot be inferred by counting all completions.

For performance, the measured architectural candidate remains safe page-selective pre-copy synchronization/cache protection, with P10F/P10G queued-send, dirty-victim, delayed-response, source-PMC and reuse proofs as acceptance requirements. It could reduce unrelated refetch and global pause, but cannot correct false page predictions; no speedup is promised and no such implementation starts here. Preserve this bank as a legitimate negative/mixed prefetch result and the original one-tap workload as a separate positive native control.

Recovery after partial control, full-aperture routing, fully selective pre-copy execution, concurrent migrations and paper-equivalent GMMU/L3/fault/counter timing remain unsupported. Reclamation/reuse and repeated native movement remain supported within their existing tested contract. Maintenance stays zero in every experiment; no costs, thresholds, page size, capacity, network or ISA is retuned. No 8-GPU or next phase is started.

## Regression and reproducibility gate

The final gate passes **21 ordinary commands**, including both complete Go suites (29 Akita and 34 MGPUSim tested packages), focused races, original Figure8/MMAT/estimator/PPC tests, native clean/dirty repeated movement and actual reuse, P10B retry/cache tests, P10C placement, P10D Resume/cancellation, P10F queued-send/dirty-victim, P10G isolation, P10H paired admission and P10I DMA/cascade checks. The full application suite includes original FIR, Transpose and Convolution CPU verification; separate original FIR2/4 checks pass. Exact commands, exits and logs are in `validation-all/commands.json`.

Two separate tagged requirements retain their **expected failing BLOCKED** results: general post-control recovery and full-aperture routing. They are not counted as passing tests. The strict native AT physical-send fence, retirement/reuse and repeated-movement capability requirements pass within the supported protocol. This does not implement fully selective pre-copy quiescence or complete historical Phase3.

Both representative active pilots pass exact live/offline replay, including original records, counters, estimator/MMAT state, complete PPC state and full causal audit. `validation-replay/PASS.json` retains every comparison. The original one-tap four-GPU visibility/global controls retain 16,384→512 RDMA requests, 62 complete/reclaimed copies and 28/28 useful timely speculative copies (43.75% coverage). The two-GPU early control retains 31 copies and 14/14 useful timely prefetches. Two targeted original P10I 16-tap runs (default DMA and opt-in certificate) still verify 131,072 outputs and 320 unknown-requester decisions with no action. These five single-run regressions are not a new timing cohort or speedup claim.

`source-changes.json` lists exactly twelve source/test files and their purposes. `artifact-dependencies.json` includes the unchanged original FIR ISA SHA256 and scorer/replay dependencies. `freeze.json` retains the accepted source/executable seal; `review-paths.txt` and `review-inventory.json` identify intended source, reports, scripts and compact evidence for review. P10J remains uncommitted. Bulk compressed captures, executables, superseded cohorts and unrelated user changes are excluded from that inventory.

Failing-first logs remain under `writearound-failing-first.log` and `virtual-drain-failing-first.log`; their repaired focused tests pass repeatedly with the race detector. A preserved whole-package Ginkgo invocation with `-count=5` is a harness error, not a source failure or passing check; the final complete-package race invocation uses `-count=1`. No earlier failing assertion is weakened. The independently retained incomplete application captures are not accepted measurements.

The recommendation is to retain the supported monitoring semantics and use this bank's negative/mixed result. A future safe page-selective pre-copy/cache-preservation implementation is the measured native opportunity; no new P3 mechanism, policy tuning or next phase starts here. **Stop after Phase 10J.**
