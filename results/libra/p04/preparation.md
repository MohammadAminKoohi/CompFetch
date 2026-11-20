# Phase 4 preparation / bounded scope

Branch LIBRA, HEAD b3687632a033ed1e823cc1adde022b6e6600c930. Initial full status,
uncommitted diff, source/dependency/evidence hashes and existing stashes are in
initial.json. All 1490 Phase 3 manifest entries match. Existing sibling Akita
v3.0.0-alpha.31 and MGPUSim v3, Go 1.22.2 with module Go 1.20 retained.

Read roadmap and Phase 4 gate, STATUS, P3 event schema/source/validated FIR,
Transpose/BFS metadata, P2R repair report and local paper IV-A/B, Figures 7–10.
Figure 8 was visually inspected on PDF page 6. Paper text is retained alongside
this file. The printed probability for 7/92 is inconsistent (0.058); use exact
7/92 = 0.0760869565. Both lie below 25%, so Figure 8 candidates are unchanged.

## Deferred issue audit

| Issue | Standalone prediction | Offline trace diagnostics | Timed integration / fidelity |
| --- | --- | --- | --- |
| No authentic far fault | User-authorized synthetic interface suffices | Stock triggers stay labeled proxy; no genuine-fault accuracy | Blocks faithful trigger service, needs per-GPU visibility/fault work |
| Source-frame retention | Independent | No effect on existing read-only traces | Blocks safe repeated/capacity migration; coordinated lifetime work |
| Permanent pinning | Independent | Real triggers scarce | Blocks repeated migration policy/protocol; preserved |
| No CPU first touch | Independent | GPU-resident trace scope only | Tier-2 architecture/UVM work |
| No paper L3 | Pure logical LL-miss input | Actual L2 is explicit Tier-1 proxy | Hierarchy fidelity requires architecture work |
| Shared MMU | Independent | Uses authentic existing CU ancestry | Per-GPU GMMUs/page tables need architecture work |
| Timing/order variation | Deterministic ordered API | Preserve raw event-ID order, compare per-CU streams | Limits small performance comparisons; scheduler untouched |
| Sparse LL misses | Synthetic fixtures validate algorithm | Real diagnostics limited; no fabricated accuracy | Larger workloads later, no mass evaluation now |

## Spec decisions before implementation

Paper-supported: four ways, four strides, nearest absolute distance strictly
below 512, lowest access-count way replacement, least-frequency stride replacement,
likelihood counter/sum, floor(likelihood/0.25) depth, GPU-wide Triggered Table,
periodic clearing, 36-bit VPN, Section IV-B's 6-bit occurrence and 8-bit access
counters. No access-estimation hardware in this phase. MMAT carries unknown
access estimates explicitly until initialized from a supplied checkpoint fixture.
TLB miss counts must never masquerade as the runtime's monitored access counts.

Assumptions: lowest slot wins ties (named configurable lowest/highest policy);
new way starts with only last VPN, no fabricated first stride; new stride starts
at one; saturate counters without decay; signed 6-bit stride interpretation
[-32,31], configurable range; unrepresentable transitions are reported and update
last VPN without truncation. Default address bounds 0..2^36-1 VPN. Section IV-F
mentions a conflicting 10-bit total access counter; this is a functional model,
not a bit/area reproduction. Runtime access-estimation and monitored-VPN update
mechanisms remain Phase 5; monitoring identity can be stored in a checkpoint.

Triggered Table: per GPU, key PID/VPN across CUs, bounded FIFO capacity 1024/GPU
(assumption); explicit monotonic maintenance epochs, interval 0 = explicit clear
only. No claimed paper maintenance period. Functional concurrent-process state
is explicitly keyed, unlike paper context reload; ResetProcess and Reset expose
lifetime boundaries. Bounded context/request ledgers fail loudly at capacity.
Same request L2-miss then trigger is processed in that order, never double-trained.
Candidate output is canonical ascending VPN, initiating page separate; unknown
estimated accesses remain null. Optional caller-supplied unavailable pages can
filter candidates without changing learning or performing memory operations.

Trigger sources: synthetic and stock migration trigger (proxy) supported;
genuine far fault is a reserved, explicitly rejected mode. No schema changes.
Default replay learns vector+scalar L2 misses only; instruction-only and all-path
selections are explicit alternatives. No simulator component is modified.
