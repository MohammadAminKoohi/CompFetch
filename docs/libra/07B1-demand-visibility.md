# P7B1 stationary demand visibility

**Scope:** default-OFF Tier-1 translation service, not paper-equivalent far faults,
CPU first touch, proactive mapping or active LIBRA. Historical P3 remains PARTIAL.
P7B0 passed before any B1 source modification; its gate and code hashes are bound
by `results/libra/p07b1/initial.json`. P7A checkpoint remains
`b95c85614566151996de6136083ba84902503db6`; P7B changes are uncommitted.

## Paper definitions and Tier-1 boundary

[LIBRA.pdf](../../LIBRA.pdf), SectionII-A/Fig1, defines the far fault after the GPU's
GMMU walk cannot find a mapping; it then records the fault and interrupts the UVM
driver. SectionIV separates last-level miss learning from that trigger. SectionIV-C
also distinguishes proactive PTE creation from page migration. This implementation
adds real requester-local demand visibility atop the existing shared MMU; it does
not add the paper's per-GPU walks/L3/CPU interrupt or a before-demand PTE command.
Accordingly `visibility_fault` is genuine serviced Tier-1 absence, while
`far_fault`/GenuineFarFault remain unavailable. Demand service is never called a
proactive PTE prefetch.

## Actual implementation and interfaces

Enable explicitly on a cold serial platform:

```go
cfg := vm.DefaultDemandVisibilityConfig(len(platform.GPUs))
err := platform.EnableDemandVisibility(cfg)
// After ordinary allocation and GPU-resident initialization, before any CU sends:
token, err := platform.DemandVisibility.RegisterPage(pid, alignedVA, writable)
// Manual engine clients must check terminal memory failures:
err = platform.RunChecked()
```

Production `Driver.Run` binds the same terminal failure check automatically when
the feature is enabled. OFF installs no service, guard, functional admission hook
or failure checker. Enabling after prior TLB activity is rejected. Configuration
defaults: GPU IDs1..N,256 registered pages,16 pending services,64 total waiters,
10000 completed/in-flight MMU request identities,32 positive MMU service cycles.
Limits are checked; registration, process identity and completed ledgers are bounded.
These are implementation assumptions, not paper dimensions or calibrated overhead.

| Component / source | State and behavior |
|---|---|
| `akita/mem/vm/demandvisibility.go` | One actual shared authority for per-requester readiness, static permission, generation-bound page/frame identity, finite services/waiters and terminal request ledger. No prediction or data-copy logic. |
| `pagetable.go` | Native PID/aligned-VA ownership remains authoritative. Live binding metadata records never-reused allocation birth and mapping version; no tombstones accumulate. Registered stationary pages have a narrow mutation guard. Metadata has no simulated hardware cost or new TLB level. |
| `mmu/mmu.go` | Optional `Visibility` path follows the ordinary actual100-cycle walk. New remote absence admits a service, consumes positive existing MMU ticks, then registers the holder before the real response. Full queues retain walkers; full sender retains pending service. No migration shortcut. |
| `tlb/tlb.go`, `tlbmshr.go`, `protocol.go` | Original response-ID/MSHR rules retained. Additional tokens are validated before fill/use; stale matching-ID token cannot consume legitimate miss. Negative replies do not fill. Write metadata propagates through real translation requests; each merged top request is permission checked independently. Cached permission denial is not a new learning miss. |
| `addresstranslator/addresstranslator.go`, `mem/accessfault.go`, `timing/rob/rob.go` | Negative translations become an explicit AccessFaultRsp and preserve correlation through AT/ROB to the original CU root, with no physical data transaction. |
| `timing/cu/{computeunit,memoryfault}.go`, driver and runner platform | CU stores the failed terminal response and stops further instruction execution. The checked run boundary reports failure. It does not invent ISA/UVM recovery or successful data. |
| `driver/internal/memoryallocator.go` | Free/remap/replacement preflight stationary guards before any frame reservation/release; B0 PID identity and rollback remain intact. |
| `samples/runner/platform.go` | Explicit setup API binds the same service to existing L1/L2 TLBs/MMU and driver checker. Real CU send hooks seal registration/reset before requests can be hidden in ROB/AT/network. No timing/scheduler modification. |

## State, identity and lifetime

Global allocation is separate from requester visibility. A registered owner's
mapping is ready at setup. Another GPU starts absent even though global PTE exists.
Absent + authentic valid remote translation => one Pending service keyed by
PID/aligned byte VA/requester/token. Same-key requests join within bounds. When
cycles expire and response capacity exists, grant transitions requester Ready and
registers its holder **before** ACK. Subsequent demand uses Ready, even if its TLB
later needs another ordinary walk; remote data remains RDMA to the original owner.

Token contains PID, VA/PA/page bytes, owner, static writable permission, native live
PTE allocation birth/mapping version, process incarnation and registration generation.
The latter fields are correctness lifetimes, not physical frame-allocation epochs
or migration-attempt epochs. Prior-remapped mappings are rejected. Source frames
are never freed by this service. Source and destination bytes are never copied.

All setup registration/reset closes at the first actual CU send or MMU admission,
including requests still upstream of the MMU. Reset advances generation only during
cold setup before any request/holder; it cannot erase live TLB state. Registered
pages reject free/remap/direct PTE mutation both pending and ready. This deliberately
restrictive contract prevents unsafe reuse until real invalidation/quiescence is
implemented. There is no supported after-use reset, expiration, unpinning or
reclamation. Unregistered/global-absent/moving/unified/permission-invalid requests
produce explicit negatives, never silently fall back to stock migration or CPU0.

Resource accounting distinguishes originating CU requests, L2 misses/merges,
downstream MMU requests, absent services, grants and terminal responses. They need
not be equal. Completed-ID ledger and queue limits fail explicitly, never drop a
legitimate current request or silently grow without bound. Unrelated ready pages
progress while another remote service queue is full.

## Native failure boundary

Source inspection and a preserved failing negative test showed that stock
`akita/sim/serialengine.go:Run` discards `Handler.Handle` errors. A proposed local
error-event approach therefore did not work and was removed. The engine/scheduler
is unchanged. Instead, actual AccessFaultRsp reaches the CU, the CU records a failed
terminal and stops executing; `Platform.RunChecked` and the bound real driver path
check those terminals after Engine.Run. Invalid demands return explicit failure,
not empty successful data, page0, or a permanently waiting kernel presented as PASS.
Calling raw Engine.Run alone remains a low-level API that cannot validate a run;
manual enabled clients must use the checked boundary. The stock async driver's
existing fail-fast error reporting remains in force. Full ISA exception recovery,
restart/cancellation of an aborted kernel and general pending-action cleanup remain
future work; negative microtests are failed demands, not successful workloads.

## Original policy chain, no replacement

Actual CU request → original ROB/AT/L1/L2/MMU → admitted visibility service → P3
typed observation → original traceadapter.Stream → original MMP learning and monitor
registration → existing estimator updates → original MMP Prediction → original
pipeline.Handoff/PPC → unexecuted audit. No candidate-list reconstruction, parallel
predictor or automatic physical action. MMP rules/parameters remain unchanged;
only a typed trigger envelope is added. MMP references the VM's immutable evidence
data type, never an engine/service/action API.

Learning uses only actual selected data L2 misses. The later visibility-fault event
triggers independently, without retraining. MSHR merges preserve both CU roots but
create only actual downstream learning/services. `Tier1Visibility` is a distinct
kind; `GenuineFarFault` stays rejected. The estimator uses the original MMAT pointer.
One counted live test learns GPU2's local page, observes four accepted owner-verified
local sends through the existing labeled proxy, then faults on GPU1's remote page.
Its original initiating/candidate entries carry estimate4 and the same monitor
provenance into PPC. Missing cost/capacity/source estimates remain unknown/defer.
No hardware counter evidence or manufactured migration proposal is claimed.

## Trace extension and complete replay

V1 encoding/meaning remains unchanged. New events alone use schema_version2:
`visibility_fault`, `visibility_grant`, `visibility_failure`. Records retain native
GPU/CU/PID/VA/VPN/root/downstream request, simulated seconds and observed order.
Nested `visibility` proof contains requester GPU, actual translation ID, service
identity, status, absent-admission condition and nullable token. Token addresses are
bytes; page_bytes=4096; VPN=VA/4096. A negative without allocation has token=null
and no invented owner/physical location. Empty service ID means no service was
admitted (negative), not an unknown successful service.

The strict existing parser accepts old v1 and new v2, validates source/token/page/
owner/service ordering and rejects missing/malformed fields, duplicate nested keys,
truncated records, fake paper relabels, unmatched/duplicate grants and unfinished
services. The existing Phase6/7 shadow replay consumes the exact same complete
stream/causal frames, preserving original Prediction proof, counts, source, decisions
and full serialized audit. Negative capture parity is checked separately and
explicitly labeled EXPECTED_NEGATIVE. Genuine paper far faults remain unavailable.

## Twenty-case validation map

Raw command argv/env/exit and captures are under
`results/libra/p07b1/validated-reviewed/`; reconciled results are under
`results/libra/p07b1/summary-reviewed/`. All Go commands use
local toolchain/cache, readonly dependencies and uncached execution. `U` means
Akita `go test -mod=readonly -count=5 -v -run '^TestDemandVisibility' ./mem/vm/...`.
`L` means MGPUSim `go test -mod=readonly -count=1 -v -run '^TestP7B1' ./research/libra`,
executed in five independent invocations with separate complete captures.

| Case | Test / evidence and expected result |
|---|---|
| B1-01 | L LocalFirstRemoteSubsequent: owner local Ready, correct bytes, no false fault/owner change |
| B1-02 | Same test: GPU2/CU1 absent proof, one32-cycle service/grant, correct remote bytes, unchanged owner/PA, zero PMC |
| B1-03 | Subsequent cold cache line reuses ready translation; no new visibility fault, real remote traffic retained |
| B1-04 | L FailureAndPermissions/global_absent, U IsolationGenerationAndFailures: actual correlated negative through GPU root; checked run fails explicitly, no data/CPU placement/pending service |
| B1-05 | L SharedCUsAndIndependentGPUs: same-time CU0/CU1 roots remain distinct, one merged GPU2 L2 miss/service; all complete once |
| B1-06 | Same test: GPU3 has its own absent/ready/holder state, no cross-GPU readiness shortcut |
| B1-07 | U StateAndBounds/MMUBackpressure; L BackpressureAndUnrelatedProgress: finite full queue/sender retry, unrelated local response progresses |
| B1-08 | U TLBStaleToken: matching RespondTo plus wrong generation rejected, legitimate response retained, duplicate dropped; R1/R2 regressions preserved. Live holder invalidation remains unsupported/rejected |
| B1-09 | L LifecycleAndColdReset/PendingLifecycleRejectsWithoutMutation; U early seal: reject free/remap/reset during pending/ready and upstream admission; cold generation reset only |
| B1-10 | L DirtyOwnerWriteRemoteRead, cold/cached permission negatives: fresh nonzero dirty bytes preserved; readonly write never reaches data memory; cache denial adds no fake L2 learning miss |
| B1-11 | L StrictTraceEvidence + real first-remote records: v2 proof/source/VA/token/time/service validated; ordinary misses/stock triggers/paper faults distinct |
| B1-12 | L CountedOriginalHandoff: original Prediction and estimated4/provenance reach actual existing PPC; no physical decision action |
| B1-13 | Every positive and negative L fixture compares full live/offline state and serialized audit using existing replay, no future inputs |
| B1-14 | L OnOffDeterministic/EnabledShadowNoninterference: OFF2298ns/1716events; ON2330ns/1748events. Trace/shadow OFF/ON within enabled service have identical physical outputs/counters/time |
| B1-15 | U StateAndBounds/HardResourceLimits: exact queue/waiter/ledger/holder counters and explicit bound failures; reset/cancel of live holders rejected rather than falsely cleaned |
| B1-16 | L ActualCrossPIDEqualVA: actual two driver contexts, different bytes/frames at same VA; separate native sources/policy contexts. Cold pre-use reset creates fresh generation; after-use reset blocked |
| B1-17 | New scoped visibility tests pass; separately tagged paper far-fault assertions still fail. No old event renamed |
| B1-18 | Full prior-component/P7 suites, R1/R2/H/rollback/Figure8/maintenance/count handoff/replay, original FIR2/4 and independent physical reconciliation |
| B1-19 | Five independent L runs, U five repeats, same-time admission, focused races, full suites in each module |
| B1-20 | Separate tagged future tests remain expected FAIL/BLOCKED for paper far fault/CPU first touch/repeated movement; historical baseline-OFF missing-global test remains unchanged |

## Scientific limits

Timed results measure this Tier-1 request/service model, not LIBRA speedup or
paper calibration. Mapping control uses existing translation ports/network;32
cycles is explicit added service, not modeled CPU interrupt processing or a new
far-fault round trip. Tokens/proofs are correctness/observation metadata, not a
claimed bit-accurate control-packet payload or counter hardware. The paper has
per-GPU GMMUs/local tables/L3/CPU service; this remains a shared-MMU compatibility
mechanism with64-CU GPUs,4096-byte pages and stock network.

Global arbitrary shared-write coherence, runtime holder invalidation, after-use
process recycling, physical frame generations/reclamation, repeated migration,
proactive PTE prefetch, physical PPC outcomes and timed hardware counters remain
outside the supported gate. The [Phase8 entry checklist](08-entry-gate.md) is mandatory
before active integration; neither demand mapping nor these scoped PASS results
satisfies that gate.

## Final gate and exact results

**P7B1 PASS — limited stationary Tier-1 demand visibility.** All twenty scoped
contracts above pass; this does not change historical P3 PARTIAL or satisfy Phase8.
[B1 per-case result/command matrix](../../results/libra/p07b1/b1-case-evidence.csv),
[raw command metadata](../../results/libra/p07b1/validated-reviewed/commands.json),
[reconciled summary](../../results/libra/p07b1/summary-reviewed/analysis.json).
All44 production/test/script/doc files, hashes and purposes are in the
[exact inventory](../../results/libra/p07b1/files-changed.json).

Reproduce from root into **fresh** destinations:

```bash
python3 scripts/libra-phase7b.py --out results/libra/p07b0/new-cohort
python3 scripts/libra-phase7b.py --phase b1 --out results/libra/p07b1/new-cohort
python3 scripts/libra-phase7b-report.py --b0 results/libra/p07b0/new-cohort --b1 results/libra/p07b1/new-cohort --out results/libra/p07b1/new-summary
```

Final B1 cohort:16 top-level expected outcomes (five explicitly failing future
tests),46 nested P7 regression commands (one expected incomplete CLI failure).
Both full modules `go test -mod=readonly -count=1 ./...` pass separately:
Akita28 tested packages/21 no-tests; MGPUSim31/84. The nested default tests contain
872 named PASS observations including repeated subtests; this is **not** a count
of unique tests. No unexpected default FAIL or SKIP. Focused state tests count5,
five separate live invocations and targeted state/live/allocator race tests pass.
Original R1/R2/E_MMUQueue/H rollback, Figure8, duplicate-trigger-after-maintenance,
P5 handoff, P6 replay and P7 scenarios remain passing. Original FIR2/4 CPU verifiers
pass, workload/verification/final ns12559/872/13431 and15459/872/16331.

**End-to-end proof:**60 positive scoped captures and20 expected-negative captures,
each with exact full live/offline audit/state parity.70 native visibility handoffs
preserve the original Prediction and source/proof. Five counted handoffs carry
estimate4 and identical monitor provenance into the existing PPC. Native evidence
never silently substitutes unknown costs/capacity/ownership.240 new independent
CU/MMU/RDMA port counter comparisons; nested P7 adds50 exact parity captures and185
counter equalities. No physical PPC confirmation, page-copy transaction or migration
in scoped visibility fixtures. Negative demands complete as failures, not workloads.

[Original handoffs](../../results/libra/p07b1/summary-reviewed/original-handoffs.json),
[independent counts](../../results/libra/p07b1/summary-reviewed/counter-reconciliation.csv),
[negative outcomes](../../results/libra/p07b1/summary-reviewed/negative-demands.csv).

### Repeatability and noninterference

The deterministic OFF probe matches the pre-patch P7 baseline2298ns/1716engine
events. ON2330ns/1748events adds the real configured32-cycle mapping service.
With this service enabled, trace/shadow OFF/ON preserve physical data/owner/frame,
request completions, transaction counters, engine count and simulated time exactly.
No timing cost is attributed to host JSON serialization. FIR host times are retained
separately in the nested summary, never interpreted as GPU service time.

Five positive repetitions per fixture preserve observation counts, originating
GPU/CU/PID/VPN/classification and causal-event timestamps. Numeric native request
IDs vary in some runs; raw trace hashes therefore differ. Only one mixed local/
remote case has identical raw trace hashes across all five. Raw IDs/record order
are retained and each capture replays exactly; no trace sorting or identifier
rewriting is used in replay. Analysis-only alpha-renaming compares graph structure,
not byte-level repeatability, and is never fed into MMP.

Three-GPU engine event counts are[3353,3353,3353,3349,3353], all end3680ns. All204
physical port messages have matching sequence/address/byte counts; two messages
are1ns earlier in run4 relative to run1. This internal variability does not appear in the captured
P3 causal-event timestamps. Source of extra scheduled events remains unproven;
no scheduler or timing parameter was changed. See [raw repeatability](../../results/libra/p07b1/summary-reviewed/repeatability.json)
and [internal timing differences](../../results/libra/p07b1/engine-event-variance.json).

Fresh FIR workload ns: OFF[12558,12559,12559,12558,12521],
trace[12535,12554,12559,12559,12559], native[12521,12559,12559,12559,12559].
Per-CU data VPN sequences and global L2 sequences match in this cohort; equal-time
engine order diverges at455ns. Causality remains unresolved; no statistical speedup
or paper-level calibrated prediction/migration break-even claim is supported.

### Failures preserved and scope honesty

The new real stationary-demand Tier1 service passes. Five separately tagged future
tests intentionally fail: old paper far fault, repeated migration, baseline-OFF
missing-global service, new ON paper far fault and CPU first touch. Exact test names,
argv and exit1 appear in the final command manifest; none is counted as an
implemented capability. The old default-OFF missing-global diagnostic is not the
same as the new explicit ON negative path. Paper GenuineFarFault remains rejected.

Development failures are preserved, including the original allocator diagnostic,
buddy live-sibling overcommit, attempted handler-error negative completion and
strict nested-proof parser acceptance bugs. The latter were repaired with failing
reproducers. A reporting-only exact event-count assumption failed on the3GPU case;
the report now preserves the observed variability without simulator/test changes.
The unsuccessful low-level failing-event approach was removed after proving the
serial engine ignores handler errors. No previously passing simulator assertion
was weakened. [Evidence README](../../results/libra/p07b1/README.md) identifies final
versus development cohorts and the checked failure boundary.

Identical **new** evidence payloads are deduplicated by hash/hardlink with a manifest;
every path/byte is preserved. Original Phase2/2R/3/4/5/6/7/7A artifacts and review
archives remain untouched. P7B code remains uncommitted. The separate P7A checkpoint
is the only commit created in this task. Stop for user review; [Phase8 gate](08-entry-gate.md)
remains NO.

### Concrete final native request

In `validated-reviewed/live-repeat-1/TestP7B1LocalFirstRemoteSubsequent/`,
GPU2/CU1/nativePID1 requests VA0x1000 (VPN1,4096-byte page).
Original CU root `3388` correlates to MMU request `3408`.
The admitted absence at1966ns grants at1998ns, exactly32ns later; owner
remains GPU1, PA0x100001000, allocation1/mapping1. The complete
case has3 originating demands,2 actual MMU walks,1 visibility fault/grant and2
remote demand records. Its4 `tlb_miss` records include L1 and L2 observations;
only actual L2 misses train MMP. The repeated remote demand creates no second
visibility fault. Every root completes once with correct bytes; zero PMC copies.

### Final source-review correction

After the earlier complete cohort, source review found that
`mmu.finalizeVisibility` unconditionally called global `PageTable.Find` while
building a negative response. Even though the authority rejects an unknown PID
before lookup, this second lookup lazily created an empty stock process table,
allowing rejected traffic to grow that namespace. The original new failing test
`TestDemandVisibilityMMUNegativeDoesNotLookupGlobalPT` counts this real lookup and
asserts zero, plus exact negative correlation/completion/resource state. The repair
looks up the global mapping only for a successful ready response; failure identity
comes from the rejected request, with no owner/frame. No baseline Find semantics
changed. Failing-first and five passing repetitions are preserved in
`negative-namespace-before.log`, `negative-namespace-after.log` and their exact
command metadata. The entire final B1 cohort and both full modules were rerun
**after** this repair in `validated-reviewed/`; earlier cohorts remain historical.
