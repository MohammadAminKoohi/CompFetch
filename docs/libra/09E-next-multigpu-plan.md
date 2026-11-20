# P9E — next migration-eligible workload and GPU scaling readiness

**Recommend the existing unified shared-handoff FIR-ISA execution profile as the
next migration-eligible validation workload.** It already has genuine producer,
local-training and consumer kernels on two GPUs, shared logical pages, independent
CPU output checks, original causal monitoring, and original policy-selected native
operations. This is a controlled genuine-ISA mechanism experiment, **not the
paper's FIR benchmark reproduction**. No new benchmark or profile is implemented
in P9E, and no positive performance result is presumed.

## Why this profile

`mgpusim/samples/libra-performance/shared.go:prepareShared` uses original
`benchmarks/heteromark/fir/kernels.hsaco`. It allocates32 shared unified pages on
GPU1, separate real local training pages on GPU2, and preserves fixed producer →
training → consumer dependencies. Main's existing P3 collector, MMAT/MMP,
estimator, PPC, executor and native epochs remain the sole path. The validated
owner-continues negative control is already available.

Historical P8V/P9B evidence demonstrates34 actual PPC proposals →31 physical
4KiB moves,17 initiating-demand and14 timely speculative,14/14 speculative
accuracy and43.75% timely coverage. Those are historical measurements, not new
P9E performance claims. P9E revalidated native synchronization/migration tests
and exact full replay of that recorded active stream. Source retention, permanent
pinning, one-shot epochs and post-control fail-stop remain necessary.

**Minimal two-GPU compatibility work: none.** Reuse the existing fixed command
profile (`-shared-handoff -length 32768 -unified -epoch-visibility`)
and fixed costs/thresholds/negative control; rerun
matched modes only under separately authorized next-phase scope. Do not add more
monitor heuristics to make Transpose emit estimates.

Original Matrix Transpose remains an important non-unified negative result.
`matrixtranspose.Benchmark.SetUnifiedMemory` is an existing alternative
allocation mode, but the current fixed performance adapter intentionally rejects
`-transpose-width` with `-unified`. A future approved unified Transpose profile
would require explicit common-harness admission and native cold identity proof,
plus a matched new baseline. It would change placement/ownership semantics and
would **not automatically fix selective per-CU monitoring**. No memory-flag flip,
stationary guard bypass or promise of migration is justified. It is not the
recommended immediate task.

## Four GPUs, then eight: source-based readiness

| Layer / actual source | Ready now | Smallest required work and proof before activation |
|---|---|---|
| `samples/runner/timingplatform.go:WithNumGPU`, original benchmark queue/grids | Builder supports multiple GPUs; original4-GPU FIR is CPU-verified in P9E. Original Transpose partitions WG columns by queue count. | This does not validate4-GPU active LIBRA. Chosen shared profile currently calls WithNumGPU(2) and prepares only two queues. Define useful per-GPU work/dependencies and CPU reference first; do not count idle added GPUs as multi-GPU work. |
| `mmp/config.go`, `estimator/estimator.go`, `ppc/types.go` | Existing MMP source state is GPU/CU/PID-isolated. Estimator/PPC accept configured GPU lists; defaults are [1,2], PPC permits up to8. | Supply consistent explicit GPU set to these same instances. Test four origins with identical CU/PID/VPN numbers, monitor lifetimes, known/unknown owner/requester evidence, original Prediction handoff and exact replay. No replacement algorithm needed. |
| `research/libra/active/executor.go:Attach`; `vm/mmu/pageaction.go:parsePageAction` | Deliberate hard two-GPU safety guards. | Bounded extension of these existing interfaces only after validating native routing/capacity and all participant ACKs. Simply changing a bound is insufficient. Tests wrong destination/PID, duplicate identity, stale native generation, competing proposals and exactly-once receipts across all participating GPUs. |
| `vm/demandvisibility.go:registerPage`, `migrationepoch.go` | Stationary config accepts up to8 GPUs; unified moving visibility explicitly requires2. Epoch tokens allow GPU1–8 and one globally active operation. | Extend moving visibility only with all-holder stale-grant/reopen proof for4 GPUs. Test grants on a third GPU before/during/after copy, dirty owner, late response, queued demand and failed preflight. Preserve completed-epoch checks, pinning and global serialization until proven. |
| `mgpusim/driver/migrationepoch.go`, native CP/RDMA/PMC | Existing drain/shootdown/restart loops include all registered GPUs and correlate exact stage/epoch/request/port ACKs. P9B overlaps restart tails, not useful copy/computation. | Test four native participants including uninvolved holders, delayed/wrong/duplicate ACKs, real4KiB traffic, authoritative owner only at commit, no early PPC success, output correctness. No page-scoped omission or scheduler redesign. |
| Driver allocator, builder physical routing/storage | PID-aware allocation/rollback and normal low-address GPU routing verified. Default4GiB unchanged. | Reconcile independent capacity/physical PA perGPU and exact reservations/retained sources. Full-aperture boundary routing remains BLOCKED; stay within explicitly verified ranges and do not claim full-address coverage. |
| Shared workload/profile | Two-GPU dependency-correct original ISA already works. | A separately approved first4-GPU profile could use disjoint bounded producer/consumer pairs with identical useful reference computation. Explicitly distinguish this from all4 GPUs contending for the same page. Validate real work on each GPU and fixed placement before policy experiments; no implementation here. |

Permanent pinning forbids a page's GPU1→GPU2→GPU3→GPU4 trajectory after its first
move. Retained sources consume capacity. Four-GPU coordination must initially
remain one successful move/allocation with the existing global native operation
serialization. Test a third GPU requesting a page while another move is pending;
do not silently omit its outstanding references. General PID teardown/reuse and
post-control recovery remain outside the verified pilot contract.

Eight-GPU active evaluation is **not ready** merely because some token/config
ranges allow8. Complete the four-GPU identity/holder/ACK/routing/CPU-reference
gate first, then repeat the same tests across8. No4/8-GPU implementation or
new active run was performed during P9E.

## Metrics and release gates

Keep the P8S denominators: actual candidate predictions, unique page/requester/
allocation lifetimes, all completed speculative transfers including unused ones,
timely baseline-remote page and access coverage. Report reactive moves separately.
Record every original proposal/admission/rejection/cancel/commit/PPC receipt,
4096B copy, owner/monitor/mapping epoch and later native-local CU demand. Capture
per-GPU counts and full correctness, RDMA/PMC transactions/payload/wire bytes,
capacity, copy/synchronization latency, complete workload timing and paired
repetitions against stock and visibility-only. Kernel lifetime overlap is not
completed useful CU work during copy. Unknown counts never become zero.

The next useful engineering gate is **bounded four-GPU compatibility validation
of the existing unified shared-handoff path**, beginning with useful ISA work and
CPU reference in non-active mode, then reviewed extensions of the explicit
two-GPU active/visibility guards and native ACK tests. This is a future task, not
authorization to activate it now. If broader migration compatibility is not yet
approved, the current two-GPU profile needs no new subsystem to remain usable.

Intentionally incomplete: paper-equivalent far faults/counter interrupts and
timed CPU notifications; L3/per-GPU GMMUs/CPU first-touch and matched paper
architecture/baselines; page-scoped AT/TLB/cache/RDMA reference fencing and useful
copy/compute overlap; physical retirement; repeated migration; general recovery;
full-aperture routing. Historical P3 is PARTIAL and P9C is BLOCKED. These are
documented restrictions, not reasons to force estimates into Transpose.

**STOP after P9E.** No next-phase implementation or automatic checkpoint of P9E.
