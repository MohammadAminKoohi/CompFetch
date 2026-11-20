# Phase 8 entry and activation gates

## P9D bounded real-workload update

P9C was independently reviewed and checkpointed at
`e98376bf08352e1bd5afb7b7582eff999c889bc9`; its page-scoped gate remains BLOCKED.
P9D adds a cold, native-proven **stationary non-unified version2** registration
API for the original distributed Matrix Transpose. The legacy RegisterPage guard
still rejects unproved later versions. Strict trace/replay proof propagation and
real two-GPU CPU-reference validation pass. This is not moving-page support.

Thirty fixed width256 runs exercise the original observations/MMP/estimator/PPC/
executor with zero synthetic evidence:64 predictions,320 safe unknown-requester
estimate deferrals, no active mappings or migrations. Both GPUs do useful work;
combined median29830ns versus stock29424 and visibility29814ns gives no speedup.
Native migration of these original non-unified pages remains BLOCKED; no guard,
pinning, retention, failure recovery or page-scoped barrier was bypassed. Review
[validation](09D-real-workload-validation.md) and
[metrics](09D-accuracy-coverage-performance.md) before further activation.
Historical P3/P7C/full Phase8 remain PARTIAL; no full paper evaluation is authorized.


## Historical P8V bounded gate

**P8V ACTIVE DATA-PREFETCH PASS. Performance: SLOWER. Full Phase 8 and
historical P3/P7C remain PARTIAL; full Phase 9 is not authorized or justified.**
Reviewed U checkpoint/current HEAD `25bf9dcca65c5d95e37eb49bf4b02378e3cb520b`;
V changes are uncommitted. This table supersedes the historical activation
reviews below without rewriting their results.

| Gate | Actually implemented / validated | Remaining limit / next step |
| --- | --- | --- |
| Causal local evidence | Existing counter joins successful native-local L1 hits/misses/merges, default-OFF separate label; all 2048 producer roots proven; no remote/fault/stale/duplicate units | MMAT monitoring remains selective; missing per-CU learned way remains unknown. Modeled coalesced CU roots are not paper hardware counters/future per-page counts. |
| Original online policy/executor | Real kernel→original P3/MMP/estimator/MMAT/PPC/executor;34 active proposals, 31 native copies, 2 rejected before control, 1 cancelled before issue | No fabricated trigger/count/proposal or fallback action. Pre-issue native monitor proof now covers both labels. Still two-GPU/one-PID/one-shot scope. |
| Useful real data prefetch | 14 correct speculative 4096 B completions; all later/timely local; data accuracy 14/14 and timely page/access coverage 43.75%; RDMA 8192→256 relative visibility |17 initiating copies excluded from prefetch metrics; stock demand-migrates32 pages and has 0 RDMA. Candidate accuracy 17/63, not100%. |
| Performance |100 matched correct runs, frozen 877 Go files/binary, all raw times. Combined median 1932485 ns vs stock1914507 and visibility1843355 |0.939% slower than stock, 4.835% slower than visibility. Next single task: measured migration control critical path and true marginal remote-demand benefit/cost calibration on unchanged work; no equation/architecture tuning without review. |
| Original connected evidence | Six exact complete live/replay audit and full-state equalities, five real-kernel repetitions, actual active race binary, full Akita/MGPUSim/FIR correctness | Untimed counter/owner/PPC callbacks and known timing/order variability limit performance fidelity. PTE-only accuracy is separate (control 15/18), never local data. |
| Baseline/profiles | Counter expansion defaultfalse; old hit-only U whole-audit parity; no Akita/dependency/scheduler/native protocol/latency changes. Existing32MiB quota/reduced-link profiles and tests retained | No capacity pressure here; default upper-aperture routing defect still FAIL/BLOCKED near full allocation. No V capacity/bandwidth search. |
| Lifetime/recovery | Original sources retained, permanent pins, closed grants/epochs and fail-stop preserved; three original capability failures rerun | No frame retirement/reuse, repeated movement or post-control recovery. Do not remove guards or infer those capabilities from a one-shot PASS. |
| Paper reproduction | Authenticated Tier-1 visibility faults, real counters derived from observed lookup/completion roots, original algorithm | Paper far faults/counter interrupts/L3/per-GPU GMMUs/CPU first-touch/NVLink/matched workloads absent. Historical P3 stays PARTIAL. |

Reports: [counter semantics](08V-local-lookup-counter.md),
[actual handoff, native timing, complete test/raw timing results](08V-first-active-handoff.md).
Evidence `results/libra/p08v/validation-summary.json` and `analysis/`.
STOP after V; no automatic Phase 9, reclamation, unpinning or recovery work.

## Historical P8U bounded experimental gate


**P8U PARTIAL.** Reviewed P8T checkpoint/current HEAD
`40713b641fee436f86e77eef7e43b4a156bd992e`; U is uncommitted.
This review supersedes the historical activation tables below. P3, P7C and
full Phase8 stay PARTIAL. No full Phase9 or unrestricted migration is justified.

| Prerequisite | Implemented / actually validated | Remaining gate / smallest next task |
| --- | --- | --- |
| Real shared unified kernel | Fixed producer/consumer with actual GPU requests, authentic CU/GPU/PID and current native birth/version;96 matched correct processes, all page state/completions/traffic checked | No real PPC data migration selected. Extra owner sweeps are a historical-reuse control, not concurrent post-trigger sharing. |
| Original connected LIBRA | Same P3/MMP/estimator/MMAT/PPC/executor; negative35 timed mapping completions,18 proactive,15 used/timely; three complete shadow live/replay equalities | GPU1 first-touch writes yield no L1-hit counter samples; source remains unknown in primary. Specify causal completed-local miss/merge coverage in existing `research/libra/pipeline/localcounter.go`; prove GPU/CU/PID/lifetime/generation and exactly-once replay before enabling. Do not invent counts. |
| Native one-shot migration | Four-profile original controlled CU/policy tests complete4096B, reject stale grants, preserve data/source retention/pinning/capacity and replay | Synthetic-trigger positive fixture is not a kernel-selected migration. Real-kernel active epoch migration remains unverified until actual policy selection occurs. Three broader lifecycle capability failures persist. |
| Capacity sensitivity | Explicit32MiB GPU allocatable quota,8192 frames, independent GPU/CPU bookkeeping, regular/buddy/OOM/Free/native boundary and retained-source accounting PASS |4GiB HBM/address/TLB geometry unchanged; not a physical32MiB timing model. No pressure in current workload. Existing full4GiB upper-frame4KiB routing bias remains separately BLOCKED; fix CPU reservation/device-aperture alignment only under reviewed default-PA change before near-full experiments. |
| Network sensitivity | Existing PCIe connector uses explicit default-OFF rate-limited channels;64B/4KiB/burst and native RDMA/PMC prove real slowdown and half steady throughput | Whole fabric including DMA/control is limited, not NVLink or a new QoS network. Original370/4648ns policy costs remain frozen assumptions. Recalibration/fidelity is needed before any later general performance interpretation. |
| Accuracy / coverage / runtime | Unique future-use candidates, all proactive/unused PTEs, speculative data and timely local-data coverage separately reconciled. All raw times retained | Zero speculative data copies; accuracyN/A and coverage0/32,0/8192. Visibility-only savings over stock are not LIBRA data speedup. Small PTE timing change competes with observed order variation and untimed host control costs. |
| Baseline preservation | Original ideal/4GiB settings default, deterministic parity, complete module suites, repeated native/VM/driver races and FIR2/4 CPU checks PASS | Existing same-time ordering uncertainty remains; no scheduler/cache change. Active Transpose version2 proof extension deferred with original guard intact. |
| Safe lifetime / paper fidelity | One move/allocation, retained source, permanent pinning, fail-stop and original lifecycle diagnostics preserved | No frame retirement/reuse, repeated movement or post-control recovery. Paper faults/counters/L3/per-GPU GMMUs/CPU first-touch/NVLink/workload-matched evaluation remain absent. Separate authorization and tests required. |

Details: [08U-real-shared-workload.md](08U-real-shared-workload.md),
[08U-capacity-link-profile.md](08U-capacity-link-profile.md),
[08U-accuracy-coverage-performance.md](08U-accuracy-coverage-performance.md).
Evidence and exact commands: `results/libra/p08u/`. Stop for U review; do not
bundle further architectural repairs or tune the policy to force migration.


## Historical P8S bounded activation review

**8S VISIBILITY PASS; REAL MIGRATION PERFORMANCE: NO ONLINE MIGRATION.**
Reviewed P8R checkpoint `63e23a5f75801981c196e1cfd40dba1ef52457cc`; P8S
is uncommitted. This top review supersedes, without rewriting, the historical
gates below. P3/P7C/full P8 remain PARTIAL. No full Phase9 is authorized or
scientifically justified.

| Prerequisite | Implemented and tested now | Still required before broader activation |
|---|---|---|
| One original connected policy | Existing P3/MMP/estimator/MMAT/PPC/executor and P6/P7 replay; complete original audit/state parity for clean/dirty/counter/PTE; real FIR shadow parity | Authentic paper far faults/counters/notification costs are absent. Keep Tier-1 and synthetic evidence distinct. |
| Moving requester visibility | Default-OFF `DemandVisibilityConfig.UnifiedEpochs`: native birth/version/owner/PA/epoch closure at Begin and re-open at Finish; combined TLB proof; real unified CU and kernel demands work | Two GPUs/one active PID/executor, one move/allocation; general concurrent teardown/reuse unsupported. Existing stationary FIR pages remain nonmoving. |
| Pending and committed owner | Actual original P7C reservation/drain/invalidation/copy/restart/commit, exact4096B, no early grant or PPC success | Incomplete control remains fail-stop; no general cancel/rollback. Native preflight rejection and tested pre-control cleanup only. |
| Access-count lifecycle | Same modeled local counter retires closed leases/residuals, clears old MMAT known estimate and safely rebinds current native lifetime; late sample ignored | Completed local-hit representative counts are not exact future counts/hardware interrupts. Need separately specified recency/maintenance experiment, fixed before performance runs. |
| Actual online migration selection | Controlled original-policy positive actions physically complete; a real unified1024 FIR reaches genuine Tier-1 fault/pipeline with unknown-count deferral | Unchanged streaming FIR:98 known comparisons requester≤owner, zero migration proposals. No forced decision or oracle input. Explicitly matched unified allocation profile needed for any later migration benchmark. |
| Prefetch metrics and benefit | Distinct33/80 prediction,15/16 PTE,0/0 speculative-data N/A,0/65 pages and0/80896 accesses local-data coverage | Active median1406419ns vs stock1404801ns:1618ns slower.372ns gain vs this visibility median is not stock speedup. No migration traffic reduction. |
| DRAM/capacity | Actual4GiB/GPU unchanged,453 allocated frames, about0.022% utilized; exact free-page conservation in workload | No eviction/oversubscription/fallback. Retained sources consume space if pages migrate. No size experiment or address-layout change performed. |
| Physical-frame lifetime | All original source frames retained; stale destination/control/grant/mapping checks tested | Tagged retirement test still FAILS: old source physical pull reaches storage. Need complete AT/cache/RDMA/DRAM/PMC lifetime/holder proof before reclaiming. |
| Repeated migration | Permanent destination pin preserved; one-shot test passes | Tagged second-move capability FAILS. Need safe frame lifetime, complete invalidation/capacity/recovery before rearming; never clear pin alone. |
| Post-control recovery | Missing ACK never commits or confirms; visibility stays closed | Tagged recovery capability FAILS. Need reviewed cancellation/drain/late-response/restart/rollback protocol; no unsafe retry or frame release. |
| Baseline and regressions | Full Akita/MGPUSim suites, five repeats/races, Figure8/maintenance/old repairs and FIR2/4 pass | Known simulated ordering variance and untimed CPU/control bookkeeping limit performance fidelity. No scheduler changes or timing tuning. |
| Paper architecture/evaluation | Stock64CUs/L1+L2/sharedMMU/GPU initialization/network/cache/4KiB preserved | Paper L3/per-GPU GMMUs/CPU first-touch/NVLink/profile/workloads/timed baselines absent; remotely cached reads differ. Separate authorization required. |

Source paths, scope and A–L matrix: [08S-unified-visibility.md](08S-unified-visibility.md).
Measurements/negative outcomes and exact next task:
[08S-workload-results.md](08S-workload-results.md).
Evidence: `results/libra/p08s/`. Next recommendation is a separately reviewed
causal count-recency/maintenance specification and negative controls; no policy
tuning or next phase is performed automatically. Retain the three lifecycle
capability failures.

## Historical P8P gate and preceding prerequisites

**Latest review: P8P BLOCKED.** Native real FIR kernels reach the original
MMP/PPC/executor but all9 decisions defer for missing requester count evidence;
no LIBRA physical action or active workload performance result is established.
Historical P3/P7C/full P8 remain PARTIAL. Bounded P8 A–E checkpoint:
`639aa2fc4ed8243e29c97bb37f0b64b87bd285e7` (parent233983a).
P8P experimental changes remain uncommitted. See
[08P-first-real-workload.md](08P-first-real-workload.md) and
[08P-reproduction-gap.md](08P-reproduction-gap.md).

| Immediate performance prerequisite | Fresh evidence | Gate |
|---|---|---|
| Real kernel and correct shared-input work |70 independent matched runs, ten/mode, all CPU outputs/state/completions correct; raw trials retained |Available |
| Native trigger reaches original connected pipeline |5 real Tier-1 visibility faults,18 vector L2 learning events, full original Prediction/Decision equality to executor |Available; not paper-equivalent far faults |
| Causal count evidence before remote decision |Native0 samples; proxy retains a remote first monitor and cannot use GPU1's separate local counts |BLOCKED; single next task is resident-monitor/count acquisition through existing components |
| Physical LIBRA action on actual workload |0 proposals/issued/admitted/completed; PTE/migration/combined positive-action populations absent |BLOCKED; do not call demand grants or stock migration prefetches |
| Measurable active benefit |OFF/TRACE/SHADOW medians26346ns; visibility control/native26292.5ns with0 actions; all variance/negative control ratios retained |No active speedup established |
| Safe lifecycle/general activation |Three retained tagged capability tests still fail; source-PMC late reference, permanent pinning and incomplete-copy recovery unresolved |BLOCKED; no reclaim/unpin/recovery/Phase9 authorization |

The reviewed P8 A–E prototype and its controlled physical-operation tests
remain valid within their restrictions. Their positive results are not
real-kernel policy activation or paper reproduction. Stop for P8P review.

## P8 prototype record at the preceding gate

**Current: P8 PARTIAL. A–E bounded prototype PASS; F BLOCKED.**
The user explicitly authorized this limited active engineering exception, not
unrestricted migration or paper evaluation. Historical P3/P7C remain PARTIAL.
The original full Phase8/paper entry gate is still unsatisfied. Stop for review.

The preceding P7C checkpoint was `233983aae27f1fa17dfdf626b97e855f7311edbb`
(parent37eb8c). P8 A–E was subsequently reviewed/checkpointed at639aa2f;
fresh P8P regression evidence is under results/libra/p08p/regressions/.

| Prerequisite | Implemented / really validated now | Remaining gate, exact source paths and smallest safe next task |
|---|---|---|
| Original connected policy | Original P3→MMP→estimator/MMAT→PPC→new single physical executor; one original prediction maps one candidate and migrates another. Old P6/P7 shadow replay equivalence still passes | Paper-equivalent trigger/count source missing. Keep original `research/libra/{trace,pipeline,mmp,estimator,ppc,active}` and native receipts. No alternate implementation. |
| Native process/allocation identity | PID-aware regular/buddy allocator/free/rollback preserved; active request carries native allocation birth/mapping version and original GPU/CU/request IDs. Coherent Context.buffers locking repairs reproduced MCCL race | General concurrent same-allocation use/free and PID/workload teardown/reuse remain unsupported. `driver/{api,context,pageinspection}.go`, allocator and VM. Need admission closure/holder invalidation before recycling identity. |
| Pending vs committed ownership | P7C actual one-shot private reservation/copy/restart/commit reused by PPC physical migration. Owner1 sampled until commit; owner2/pin/source-retained after;64 unique ACKs/4096bytes | No safe post-control cancellation. `driver/migrationepoch.go`, `vm/{migrationepoch,mmu/migrationepoch}.go`. Preserve fail-stop; design cancel/drain/late-response/restart barriers before general use. |
| Active mapping | Actual PPC map decision reaches typed MMU endpoint and existing P7B1 service;32 cycles, demand merge, real ACK, no copy, owner/frame unchanged. Capacity/stale/PID/duplicate guards tested | Stationary non-unified registered pages only, not TLB preload or moving PTE service. `vm/{demandvisibility,pageaction}.go`, `vm/mmu/pageaction.go`. Moving registration requires epoch-bound revoke/grant/ACK and late-grant tests. Explicit reject remains. |
| Physical action executor | Existing Handoff sink, whole original Prediction/Decision preserved; original PPC confirms only after native ACK/proof; duplicate/defer/cancel-before-issue tested | Bounded serial two-GPU/one-PID pilot, ≤256 decisions, no post-issue cancel/retry. `research/libra/active/executor.go`, pipeline, native action protocol. General lifecycle needs failure recovery; new control header bytes unmodeled. |
| Capacity/reservation | Locked real regular/buddy free-page snapshots; native P7C destination reservation/revalidation; pre-control OOM/rollback regressions pass | No eviction/fallback/oversubscription; retained sources consume capacity. `driver/internal/{capacityinspection,memoryallocator,migrationreservation}.go`. Conservation across quarantined frames required before recycling. |
| Physical frame lifetime | Source retained, native allocation/mapping generation and destination copy-ID checks preserve tested one-shot behavior | F BLOCKED: old source physical pull still served after commit. `mem/vm/addresstranslator`, `mem/mem/protocol.go`, caches, DRAM, `timing/rdma/comp.go`, `timing/pagemigrationcontroller`. Define frame identity/reference admission and holder retirement across every domain; delayed old read/write/fill/grant tests with eventual distinct-byte frame reuse. No release before proof. |
| Frame reclamation | NOT IMPLEMENTED. No retained source freed; actual late-source test demonstrates need | Full Tier-1 gate. Allocator quarantine/retire API after reference proof; never Free(remappedVA) to free source. Test free+live+reserved+quarantined conservation, delayed references and double release. |
| Repeated migration | NOT IMPLEMENTED. Tagged test fails owner2,pinned=true,migrations1 after former owner access | Lifetime, mapping invalidation, capacity conservation, recovery dependencies. Keep pin in MMU. Only later authorize per-attempt rearming and GPU1→2→1 dirty/stale/concurrent tests. |
| Post-control recovery | Fail-stop implemented/tested: incomplete copy never commits or confirms; checked engine run errors | F BLOCKED. `driver/migrationepoch.go`, CP/PMC, VM and allocator. Need cancellation ACKs, drain outstanding writes/grants, rollback/restart proof and exactly-once resource cleanup. Test missing ACK/partial copy/late responses/retry; no speculative release. |
| Genuine far faults/access counters | Historical P3 PARTIAL, P7B1 genuine Tier-1 visibility faults distinct from paper faults. Tests use explicit synthetic triggers and observed local-send proxy | Before paper/timed full mechanism: per-GPU table visibility and authentic completed-local counter/interrupt semantics. CU/AT/trace/MMU/estimator source changes require explicit scope and reconciliation tests. |
| CPU first touch / paper hierarchy | Existing4KiB GPU-resident initialization, shared MMU, existing L1/L2 TLBs,64 CUs/GPU and network preserved | CPU demand migration, paper L3/per-GPU GMMUs/108SM/NVLink and workloads not matched. Separate architecture task, not an active-prototype success condition. |
| Timing/evaluation | Full suites/FIR preserve default-OFF behavior; original2298ns/1716-event deterministic control passes. Active map repeats identical; migration/FIR raw variability preserved | Copy completion varies with same admission sequence; cause remains unproven. No scheduler/timing change, fitted200-access ratio or speedup claim. Need controlled causality/accounting study before performance comparisons. |
| Final gate | A–E controlled actual operations and regressions pass | F mandatory safety requirements fail/blocked. No unrestricted active execution or final paper evaluation. Precise next task is frame reference retirement contract/probes, then reviewed bounded lifecycle changes. |

See [08-active-integration.md](08-active-integration.md),
[08-timing-validation.md](08-timing-validation.md),
[final commands and explicit failures](../../results/libra/p08/validated/commands.json).

## Preserved P7C assessment (historical, before limited Phase8 authorization)

### P7C-era Phase8 gate — not yet authorized

This is a readiness checklist, not Phase8 implementation or authorization.
The original roadmap requires P7 PASS, validated P2 migration/PTE-only paths and
explicit user approval. P7 limited shadow passes; repaired bounded single migration
and demand remote mapping pass. **Proactive PTE-only prefetch, safe repeated movement
and active execution do not exist.** P7B demand visibility and the P7C bounded epoch path do not satisfy those
missing prerequisites. P7C is PARTIAL/BLOCKED; see its validation report. Historical P3 remains PARTIAL for paper-equivalent far faults.

## Evidence classes

P7C: real native one-shot drain/flush/invalidation/copy/restart/commit, generation/epoch/control correlation, full live/offline replay; no physical source lifetime or cancellation proof. P7B0: bounded actual driver/allocator API and backing-byte tests, plus timed baseline
regressions. P7B1: controlled requests at authentic CU ports traversing the actual
timed ROB/AT/TLB/MMU/cache/RDMA/DRAM system; complete observed trace replay checks;
no ISA-level fault-recovery or paper-fidelity claim. Access-estimation evidence is
the existing explicitly labeled local-send proxy, not hardware counter interrupts.
Shadow proposals never execute. No offline cost is GPU execution time or speedup.

Authoritative evidence locations are named in `07B0-process-safe-allocator.md`,
`07B1-demand-visibility.md` and current STATUS. Expected tagged future failures
remain failures of capabilities, not passing implementations.

## Every hard prerequisite

| Requirement / activation gate | Implemented and really validated | Still missing / exact affected sources | Dependencies, smallest safe next implementation, required tests |
|---|---|---|---|
| Original P7 entry | YES, limited Tier-1 live shadow: original MMP/estimator/PPC, original Prediction handoff, full live/offline audit parity and independent physical counters | NO full paper fault mechanism or physical decision executor. `research/libra/{trace,mmp/traceadapter,pipeline,shadow,replay}` | Preserve one existing pipeline and explicit trigger provenance in every later patch. Require original Figure8/maintenance/P5/P6/P7 and both full suites/FIR at every gate. |
| Process-safe allocation identity | YES: native PID+VA reverse keys, actual Driver.FreeMemory(ctx.pid) connection, atomic whole-buffer release; regular/buddy rollback and conservation, both free orders, wrong PID, remap isolation | General after-use process teardown/reuse remains unsupported; native PID wrap/recycling is not a complete lifecycle. `driver/{api,context}.go`, `driver/internal/memoryallocator.go`, VM protocol and TLB | Existing stable-page tests are not arbitrary concurrent use/free proof. Add a process-lifetime admission/quiescence contract before recycling PIDs/virtual ranges; invalidate all holders and reject stale physical/translation callbacks. |
| Page/process/mapping/frame generations (hard item1) | P7C PARTIAL: native live allocation birth/mapping version, unique bounded migration epochs, original MMU/driver/child IDs; stale/duplicate/wrong-PID rejection; native ABA and TLB-fill tests. Stationary B1 generations preserved | NO general physical frame allocation generation, stale physical-response protection or after-use reset. `akita/mem/vm/{migrationepoch,pagetable,protocol,demandvisibility}.go`, AT/TLB, driver/allocator, `mem/protocol.go`, RDMA/PMC | Before P7D: define physical FrameToken/reference lifetime, including late grant/fill/physical request/writeback. Test delayed old-PA messages and frame reuse with distinct bytes. Native global binding annotation cannot replace it. |
| Committed vs pending owner and barriers (hard item1) | YES in explicit P7C mode: destination reservation stays private; actual PTE remains source through copy and restarts; unique4096byte write ACKs, exact all-GPU control ACKs and correlated MMU release. Real clean/dirty/concurrent tests pass; default-OFF original path preserved | NO general cancellation after control issue or moving B1 registration. `driver/{migrationepoch,driver}.go`, allocator reservation, `vm/{migrationepoch,mmu/migrationepoch}.go`, CP/PMC | Keep pinning/source retention. Before activation validate holder/physical lifetime and cancellation protocol; R1/R2 plus stale/duplicate ACK, pending requests and read-after-commit must remain passing. Default OFF retains old semantics, not a claim that its publication ordering was changed globally. |
| Holders / physical reachability (hard items1/2) | PARTIAL: B1 explicitly tracks stationary per-requester granted holders and rejects mutation; source-side ordinary request correlation remains | NO complete remote-holder directory for stock moving pages or all in-flight old physical references. `MMU.PageAccessedByDeviceID` is VA-only owner history; AT physical requests use PID0; `rdma/comp.go:fullyDrained` sees local arrays, not every delayed ingress; cache/DRAM paths lack frame epochs | Couple holder grant/revoke and physical-reference tracking to migration epochs. Track in-flight grants, cache/TLB/MSHR entries, dirty writebacks, network/RDMA/DRAM and PMC reads. Test delayed third-GPU old-PA request and old fill arriving after invalidate; do not infer quiescence from one empty queue. |
| Source quarantine/retirement/capacity conservation (hard item2) | YES: P7C explicit source owner/PA/token retention and regular/buddy conservation tests; destination Free targets correct PID/current frame. No unsafe retirement implemented | NO safe release of retained source frame. `driver/internal/{memoryallocator,device,devicememstateinterface,devicebuddymemstate}.go`, driver/CP/PMC/RDMA | P7D is NOT safe to activate until full lifetime proof: physical FrameToken reservation/quarantine/retire API, exactly-once release after all old references quiesce. Never Free(VA) after remap to reclaim source. Test free+reserved+live+quarantined conservation, delayed old write/read, distinct bytes on reused frame, duplicate release and rollback. |
| Repeated migration (hard item3) | NO. Stock one-shot dirty/clean migration passes; TestP2G and tagged future test prove one move then pinning | Permanent IsPinned, source retention and incomplete holders prevent safe ping-pong. `mmu.processMigrationReturn/pageNeedMigrate`, driver migration, allocator, TLB/AT/cache/RDMA/PMC | P7D after P7C/lifetime/retirement: bounded rearming with explicit policy/cooldown and per-attempt epoch. Keep pins until proven safe. Test GPU1→2→1→2 and GPU3 races, dirty data each way, exact copies/owners/bytes, no stale fill, capacity leak, duplicate transfer or deadlock. |
| Proactive PTE-only service (hard item4 / original P2 prerequisite) | NO. Demand-only B1 service is real and timed, preserves owner/frame, zero PMC, shares current translation ports; original P2I demand mapping also passes | No before-demand MapRequest/ACK/failure or speculative holder lifecycle. `vm/protocol.go`, MMU/TLB/AT, runner, driver protocol, `pipeline.Handoff/Outcome` | P7E after visibility/migration-lifetime contract: finite typed proactive map endpoint, expected token/permission, correlated ACK/failure and demand merge. Tests before demand, demand before ACK, duplicate/stale ACK, migration/reset during grant, actual nonzero service/control traffic, unchanged data owner and zero page copy. Do not count ordinary TLB fill as prefetch. |
| Original PPC decision → physical executor (hard item5) | NO. Original Prediction/estimates/proof reach PPC and unexecuted audit; nulls defer; existing logical lifecycle/duplicates/retries are tested | No physical action acceptance/reservation/completion/cleanup. `research/libra/{pipeline,ppc}`, driver/VM/CP/PMC/action protocols | P7F after P7C/D/E: single executor takes original Decision+Prediction/cause+page/mapping/attempt tokens, atomically revalidates ownership/cost/capacity at admission. ACK success only after actual physical barriers. Test accept/pending/reject, no-op/defer, duplicates, demand overlap, partial failures, cancellation/timeout/late ACK, exact source/destination bytes and audit equivalence. |
| Access-count evidence (hard item6) | PARTIAL: original estimator/MMAT live connection and count provenance; owner-verified local-send proxy produces actual sampled count4 in connected test | No completed-local hardware counter/ring/threshold interrupt, monitor-on-prefetch-completion or timed CPU processing. `timing/cu/{vectormemoryunit,scalarunit,defaultcoalescer}.go`, AT/physical completion, `mmp/monitor.go`, estimator, collector | Before paper claims, define owner/frame-aware completed access population; add read-only counters first, reconcile coalescing/cache hits/replays/remote/write semantics; then finite timed notification. Test residual/threshold, overflow, monitor replacement, stale generation, reset and future leakage. A labeled Tier-1 proxy may be separately authorized, never called paper hardware. |
| OOM/failure/cancel/timeout/queue contention (hard item7) | P7C PARTIAL: actual MMU/driver OOM returns correlated negative, preserves source and zero control issue; unused pre-command reservation rollback regular/buddy. Full response-pressure and stale ACK tests pass | NO cancellation/restart cleanup after any drain issue, incomplete-copy recovery, or general ISA fault recovery. Partial-copy diagnostic retains outstanding ACK/reservation and fails checked quiescence. `driver/migrationepoch.go`, allocator, VM/CP/PMC protocols and CU/ROB | Add reviewed recovery/late-reference synchronization, with separate failed/pending/terminal states. Test control rejection, missing ACK, partial copy, late writes, negative grant, retry and exactly-once capacity release. A pending reservation retained for safety is not successful rollback. |
| Active microtests and accounting (hard item8) | NO active prefetch microtests can pass; current demand/one-shot baseline tests and shadow audits are not replacements | No actual issued/admitted/completed/use/evict/cancel lifecycle or timeliness/link contention for policy actions. Future `08-timing-validation.md`, action executor, collector/schema/counters | After P7C–F and explicit approval: roadmap tests one prediction, demand before/after completion, overlap/duplicates, no-migrate mapping, dirty copy, ping-pong, shared-link contention, OFF baseline; count exact populations with denominators. No retroactive timely coverage or prediction-as-completion. |
| Tier-1 configuration/ROI/repeatability (hard item9) | YES for preserved v3/alpha31 local modules,64 CUs,4096-byte pages, GPU-resident initialization, original FIR verifiers; deterministic small controls and raw timing repetitions | Timing variance in FIR/migration remains; P7C untraced controls vary too. MCCL context-buffer data race reproduced at the reviewed P7B checkpoint (`driver/api.go:AllocateMemory`, `driver/memorycopy.go:needFlushing`); separately repair before trusting asynchronous workloads; new32-cycle mapping service is an explicit modeling assumption, not complete CPU/fault/control calibration. `akita/sim/{serialengine,eventqueue,portowner}.go`, driver runEngine, platform/ROI probes | Continue observation/first-divergence isolation and complete critical-path accounting without globally sorting ports/rewriting scheduler. Preserve all individual times, request admission/order/ROI. Calibrate actual link service under contention before performance claims; never force200 accesses or published accuracy/speedup. |
| Paper-equivalent far fault and initial placement | NO. Tier-1 admitted visibility absence is explicit and distinct; paper GenuineFarFault stays rejected | No per-GPU GMMUs/local page walks/L3/UVM CPU interrupt or CPU-resident backing/first-touch. `vm/mmu/protocol/pagetable`, runner builders, driver allocator/host and PMC/network | Separate architecture authorization after functional P7C–F. Model host backing and timed fault service, per-GPU visibility/walkers and actual hierarchy; test simultaneous touches, coherent mappings/dirty bytes/CPU writeback/OOM and true trigger definition. Do not rewrite historical P3 PARTIAL. |
| Paper profile/workloads/baselines | NO full reproduction. Small FIR/Transpose/BFS traces and labeled analytical comparators exist |64 CUs vs108 SMs, L2 last level vsL3, shared MMU vsper-GPU GMMUs, PCIe vsNVLink, memory footprint/capacity and ISA/workload mismatch; no full timed GRIT/Forest. Runner/cache/DRAM/network builders, `benchmarks`, baseline policy implementations | After active correctness, separately validate effective hierarchy/link/capacity/profile and matched inputs/partition/placement/ROI, then timed comparators and23 workloads. Analytical costs/candidates are never GPU time, prefetch coverage or paper speedup. Do not merge GRIT. |

## Precise next task and stop

P7C has been implemented and tested in the bounded opt-in scope described in
[07C-migration-validation.md](07C-migration-validation.md). Its incomplete-copy
recovery and moving-visibility requirements remain BLOCKED. No source frame was
reclaimed and no pin removed.

The smallest next architecture task is a **read-only physical-frame reachability
and holder-retirement contract plus adversarial tests**, using P7C native epochs.
Inventory every AT/cache/RDMA/network/DRAM/PMC physical reference and late grant,
prove closure before retirement, then review a narrow quarantine/retire API.
Do not start actual P7D reclamation or repeated migration on the basis of the
current successful single-copy tests. Moving B1 visibility needs token-bound
holder revocation/ACKs; post-control failure needs a real cancellation/restart
handshake. Proactive PTE service and physical PPC execution follow separate gates.

Separately authorize the demonstrated MCCL `Context.buffers` concurrency repair;
a later ordinary suite PASS does not remove the checkpoint race evidence.
No scheduler/timing change is proposed.

**Phase8 entry: NO. Approval: NOT GIVEN. Active Phase8: NOT STARTED.** Stop after
P7C review. P7C bounded one-shot correctness is incremental substrate progress,
not full LIBRA or paper reproduction readiness.
