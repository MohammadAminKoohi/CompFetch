# P7A implementation order and approval gate

**P7-Audit PASS; P7A-DESIGN PASS is a design result, not architectural readiness.**
Read the [visibility/lifetime contract](07A-fault-visibility-contract.md) and
[18-scenario proof matrix](07A-architecture-test-matrix.md). Historical P3 remains
PARTIAL. No Phase8, fault implementation, proactive mapping, reclamation or unpinning
was performed. P7A adds five test files and a diagnostic runner; existing production
module files and earlier tests remain byte-identical to the verified P7 checkpoint.

## Dependency graph

```mermaid
flowchart TD
    I[Process page mapping and frame identity] --> V[GPU-local demand visibility and authentic fault service]
    I --> L[Migration epochs holders and frame reachability]
    V --> L
    V --> P[Typed timed proactive PTE mapping]
    L --> P
    L --> R[Safe retirement and repeated movement rearming]
    L --> C[Physical capacity reservations and rollback]
    V --> E[Completed-local counters and monitor lifecycle]
    P --> X[Original PPC decision to physical action executor]
    R --> X
    C --> X
    E --> X
    V --> H[Host backing and CPU first touch]
    C --> H
    X --> T[Timed Tier-1 LIBRA validation]
    H --> F[Paper architecture and workloads]
    T --> F
    Q[Timing causal observation] --> T
    F --> B[Matched timed baselines and paper evaluation]
```

The first stationary-page visibility increment below uses identity and a strict
no-migration admission guard; it does not depend on freeing any source frame.
Full migration lifetime is a prerequisite before mixed moving-page/proactive/action
integration. Contracts must agree before either branch evolves. No new parallel
predictor/coordinator is needed.

## Ranked work inventory

| Priority and gate | Exact affected source | Missing behavior and smallest proposed work | Dependencies and validation |
|---|---|---|---|
| P0, first separate approval | `akita/mem/vm/{pagetable,protocol,mmu/mmu,observation}.go`; runner `timingplatform.go`; trace collector/schema and existing traceadapter/pipeline | Global allocation and requester PTE readiness are currently conflated. Add default-OFF, bounded GPU-local demand visibility/fault service for stationary GPU-resident non-unified pages, with process/page/mapping identity and typed correlated observations. | Matrix01–07/16/18; distinct L2 miss vs absence, valid owner/PA/bytes, all origins, finite queues, no fake event. No CPU or policy action. |
| P0, jointly designed before any repeated movement | MMU active barrier, `driver.go` migration functions, `timing/cp/commandprocessor.go`, `timing/pagemigrationcontroller/{pmc,pmcprotocol}.go`, `timing/rdma/comp.go`, VM/driver protocols, translator | Single migration flags/counts cannot certify later epochs/all holders. Add page/attempt token and exact ACK sets, grant freeze, pending destination vs committed mapping, abort/restart barriers; preserve R1/R2. | Identity/visibility; matrix10–16. Dirty destination never visible early, unrelated progress, stale ACK rejection and all accepted requests accounted. Do not start by clearing pinning. |
| P0, coupled with preceding row | `driver/internal/{memoryallocator,device,devicememstateinterface}.go`, buddy state, translator/RDMA/PMC physical paths, driver/CP | Old frame retained; no proven release instant or physical generation. Propose explicit frame-token reservation/quarantine/retirement API and reachability accounting, then bounded repeated-migration rearming. Reverse VA-only bookkeeping must become process/page safe for scoped reuse. | Holder invalidation + all in-flight references/copy/dirty writes complete, matrix11/13/17, old-frame reuse with distinct bytes, exact conservation/double-free guards. Pin stays until this passes. No `Free(VA)` source release. |
| P0, before proactive execution | VM/driver protocols, MMU/TLB/address translator, future action endpoint; `pipeline.Handoff/Outcome`, PPC `SubmitPrediction/Resolve` | No proactive PTE command exists. Add typed timed MapRequest/ACK/failure with original decision/prediction/cause, expected token/permission and finite admission; demand joins pending service. | Visibility + migration/holder contract, matrix07–10/15/16. Nonzero service, no data movement, no early ACK, old epoch cannot install mapping, current demand not stranded. Ordinary TLB fill is insufficient. |
| P0, before active LIBRA | Existing `research/libra/{pipeline,ppc}`, driver/CP/PMC and mapping executor | Shadow decisions cannot execute. Add one executor wrapper accepting original PPC decision and returning real correlated terminal outcomes after physical barriers, with atomic revalidation. | All P0 blocks. Matrix12/14–18 plus original positive MMP-to-PPC object equality, no-action/defer, duplicate/cancel/backpressure, physical vs logical reservation separation. Do not reconstruct a prediction from VPNs. |
| P1, before faithful online estimation | `timing/cu/{vectormemoryunit,scalarunit,defaultcoalescer}.go`, translator, collector, `estimator/estimator.go`, `mmp/monitor.go` | Current proxy counts accepted sends, not paper counter hardware/completed-local accesses. First define/reconcile a completed owner/frame-aware access population, then finite threshold notification/ring/interrupt model and monitor switch on real completion. | Identity and physical observation contract. Cache hit/coalescing/replay/write/remote distinctions; threshold residual, saturation, stale monitor generation, full buffer, reset, no double count. Preserve original estimator/MMAT, Figure8 and maintenance tests. |
| P1, before pressure-sensitive migration | Allocator/device memory states, driver migration admission | R3 atomic allocation works; runtime OOM recovery, physical reservation snapshots and fallback do not. Add finite reservation/failure/rollback after lifetime contract; report actual capacity epoch. | Lifetime/action endpoint, matrix14–17. Test both allocators, exact/one-short, pending admission, copy abort/quarantine, retry. Eviction/oversubscription is a separate policy approval, not required for explicit safe failure. |
| P1, before paper-equivalent placement | Unified allocator, driver, runner, memory/network/PMC protocols | Device0 is bookkeeping, not host backing. Model explicit CPU-resident bytes, timed host service, initial placement and first-touch/writeback. | Visibility/lifetime/capacity/executor. Dirty nonzero host page, simultaneous two-GPU touch, exactly one placement, OOM/writeback and full traffic. Keep original GPU-resident baseline available. |
| P1, before performance claims | `akita/sim/{eventqueue,serialengine,port,portowner}.go`, driver `runEngine`, component registration; sample ROI probes | FIR event-order/timing variance observed, causal source not proved. Extend small observation/first-divergence experiments; isolate command/admission/copy/kernel/verify intervals. | Can proceed separately after approval; no global sorting/tie/scheduler change now. Exact deterministic controls and raw repeated FIR per-CU sequences; qualify confidence before reporting speedup. |
| P2, before paper reproduction | runner `timingplatform/r9nanobuilder/shaderarray`, Akita VM builders, cache/memory and `akita/noc/networking/pcie/` | Current shared MMU/two TLB levels/64 CUs/PCIe differ from L3/per-GPU GMMUs/108 SM/NVLink. Build a reviewed paper profile and validate one hierarchy/fabric/capacity parameter at a time. | Correct active Tier-1 first. Per-level misses/merge/invalidation, walker contention, cross-GPU isolation, link latency/bandwidth/PMC+RDMA contention and page-size sweep. No tuning to 200-access ratio. |
| P2, before paper reproduction | MMP/estimator/PPC timing wrappers, trace/replay/sample driver | Standalone maintenance/counter widths/CPU-processing costs are documented assumptions, not timed hardware. Model delays/storage/notification and validate provenance. | Actual counters/fault/action endpoints. Tests delayed evidence/overflow/cold start, queue bounds and causal ordering. Host JSON writing time is not modeled CPU processing. |
| P2, before published comparison | Actual `mgpusim/benchmarks`, read-only analytical GRIT reference, baseline/evaluation scripts | Sparse pilot misses, incomplete matched23-workload corpus and no timed GRIT/Forest. Audit available artifacts/configurations; port timed comparators incrementally with equal initial placement/inputs/ROI. | Correct architecture/executor and repeatability. Verify every output, memory footprint and numerator/denominator. Offline candidates are not coverage, completed prefetches or GPU speedup. Do not merge GRIT. |

## Smallest next single implementation task (requires approval)

**Default-OFF GPU-local demand-translation visibility and authentic visibility-fault
service for stationary, GPU-resident non-unified pages.** No proactive command,
migration, CPU placement or policy action. This is smaller and more independently
testable than beginning with unpinning/reclamation. Stock owner-preserving remote
mapping is already correct, so frame reuse is unnecessary for this stationary case.

Concrete scope for the proposed patch:

1. Keep global allocation authoritative. Introduce an optional per-GPU visibility
   directory as actual translation-service state, not an observer label. Owner's
   initialized page is locally ready; another GPU's entry starts absent. Bind every
   entry/grant to a committed PageToken/MappingToken; one active incarnation per PID.
2. On authenticated demand, ready entry => ordinary modeled translation;
   absent requester entry + valid global stationary allocation => bounded service
   with a typed cause and retained root/translation IDs. Globally absent => explicit
   correlated failure. Backpressure retains state. No direct data/owner update.
3. Complete owner-preserving mapping using the real MMU/response path and nonzero
   modeled service. Record a holder before ready ACK; merge waiters without merging
   their authentic origins or creating extra learning. Existing translation latency
   must not be arbitrarily changed to fit paper costs.
4. Reject/hold moving or stale-generation pages with an explicit unsupported/retry
   reason; do not silently use the stationary service during migration. Guard
   free/remap/process reset while a service/holder is outstanding, or explicitly
   quiesce/invalidate it. Define these supported-lifetime preconditions in tests.
5. Extend observation/schema and the existing traceadapter/pipeline only to carry
   this new validated visibility-fault proof. Preserve original MMP/estimator/PPC
   objects and learning-before-trigger order. Current reserved genuine mode must
   remain rejected until that proof is implemented; stock/synthetic modes unchanged.
6. Tests01–07/16/18, bounded queue-full, duplicate/late response and OFF/ON physical
   counter comparisons must pass. Missing-global failure never asserts CPU first
   touch. Prove complete source identities, request completion and live/offline
   equivalence through actual original Prediction into PPC, with no execution.

This increment would establish a Tier-1 authentic **visibility** condition under its
limited lifetime rules; assess it against the paper's full far-fault/host service
before declaring fidelity. It does not retrospectively turn historical P3 PARTIAL
into PASS. Subsequent moving-page use requires the complete lifetime/epoch branch.

The new allocator PID-collision diagnostic strengthens the process-reuse gate:
the current VA-only reverse map/Free API demonstrably selects the wrong process
when pointers coincide. A separate bounded process-aware bookkeeping/release repair
must precede overlapping-VA multi-process **freeing/reuse**. Do not fold that repair
into a visibility patch silently. The stationary visibility increment must explicitly
exclude freeing/remapping its active allocations and reject unsupported lifecycle
changes; its results cannot validate general process reuse or memory conservation.

## Acceptance before later work

P7A diagnostics have three explicit opt-in future failures. The design gate can
PASS only because these are honestly NOT IMPLEMENTED/BLOCKED and all18 scenarios
have actionable contracts. Do not proceed to active Phase8 merely because ordinary
Go suites pass. Reclamation, repeated movement, proactive PTE service, actual
access-counter hardware and decision execution need separate bounded reviews and
functional gates. Published thresholds/accuracy/speedups are never acceptance targets.

Stop here for review of this one proposed next task.
