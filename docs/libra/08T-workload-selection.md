# P8T workload selection

The selection was declared before T workload results in
[maintenance contract](08T-count-recency-and-maintenance.md). Inputs, placement,
GPU count, costs and architecture are not searched for a favorable outcome.
All observations and retrospective diagnostics are distinct from online inputs.

## Actual checked-out implementations

| Workload | Source / real multi-GPU behavior | P8T disposition |
| --- | --- | --- |
| Streaming FIR | `mgpusim/samples/libra-performance/main.go`; original `benchmarks/heteromark/fir/kernels.hsaco`. Fixed65536 floats,16 taps,1024-float tiles, GPU1 then GPU2. Alternating native input pages, unchanged history/filter/output allocation and all128 launches. | Primary six-mode matched experiment; same computation/initial native bindings/output hashes. One-shot migration remains ineligible on these stationary non-unified registrations. No covert conversion to unified allocation. |
| Matrix Transpose | `benchmarks/amdappsdk/matrixtranspose/matrixtranspose.go:SelectGPU/initMem/exec`. Both GPUs partition X workgroups over shared input/output, both kernels are enqueued before draining. Originaluint32(i) input. Native `Distribute` places half the pages on each GPU. | Strongest available alternative for an actual two-GPU test. Predeclared width256. Original benchmark OFF/trace trials complete; active visibility is BLOCKED at cold mapping registration. |
| SpMV | `benchmarks/shoc/spmv/spmv.go:SelectGPU/exec`. Multiple queues are created, but `exec` uses one context `LaunchKernel` on its last selected GPU. | Multi-GPU ownership sharing BLOCKED in the checked-out implementation. No partitioning/placement repair in this phase. |
| BFS | `benchmarks/shoc/bfs/bfs.go:SelectGPU` explicitly rejects multiple GPUs. Existing one-GPU P3 trace has no remote traffic. | No cross-GPU migration opportunity in the available benchmark. No fake second GPU or graph search. |

FIR has long retrospective lead time and a genuine temporal GPU handoff, but
its online estimates are representative-way histories, not exact per-page future
counts. The existing trace has132 vector L2 learning misses versus390 data L2
misses including scalar accesses; these populations must not be conflated.
Matrix Transpose256 has192 vector L2 misses (196 including scalar),9216 authentic
CU requests,2048 vector RDMA transactions plus4 scalar/24 instruction transactions.
The kernel contains natural remote input/output accesses and local-reference
reuse; this does not establish a benefit from relocating a shared page while both
GPU partitions execute concurrently. No oracle drives PPC.

`results/libra/p08t/opportunities/characterization.json` records source trace
hashes, per-page traffic, per-CU unique VPNs and descriptive strides for FIR,
Transpose128/256 and the existing BFS trace. The P6 CLI additionally consumes
Transpose256/BFS through its original strict parser/MMP/estimator/PPC. Native
no-trigger runs make no prediction. Separately labeled synthetic-first-miss
diagnostics assess learnability; they contain no physical operations, hardware
counter evidence or genuine fault triggers. Their8-event window is the existing
Phase4/6 diagnostic window, not the full-ROI physical-prefetch metric.

## Reproduced Matrix Transpose boundary

The benchmark's native `Driver.Distribute` invokes `MemoryAllocator.Remap` and
`allocateMultiplePagesWithGivenVAddrs`, which updates page-table mappings. Cold
input/output pages have native mapping version2. The existing
`akita/mem/vm/demandvisibility.go:RegisterPage` rejects stationary versions other
than1 with `remapped or reused mapping not supported`.

`TestP8TTransposeVisibilityBoundary` reproduces the actual width256 allocation /
Distribute sequence, validates native owner1/version2 for both buffers, checks
that registration is rejected, and asserts that the rejection changes no page
or binding. This diagnostic PASS means **the limitation is reproduced**; active
Transpose remains BLOCKED. It does not prove a passing moving-registration path.
The first implementation attempt is preserved in `transpose-blocker.log`.

No guard was relaxed, no second readiness table was added, and the benchmark was
not switched to an all-GPU1 unified placement to evade the boundary. OFF and P3
trace controls use the original benchmark and CPU-reference verification. Their
complete times are OFF29424/29405/29424ns and traced29438/29438/29424ns. Both kernels
run concurrently and use the same useful computation. These small varying times
are not evidence of a trace-induced architectural delay or LIBRA speedup.

Visibility-only, counted shadow, PTE-only, migration-only and combined active
comparisons with the original Transpose placement are BLOCKED at that common
entry boundary. They were not replaced by an offline policy or synthetic active
run. The controlled CU handoff tests isolate policy response independently; they
are not a reproduced paper benchmark or a second real kernel performance result.

## Next bounded workload prerequisite

The smallest practical next implementation is a separately reviewed **cold,
quiescent registration of an already-finalized native mapping**, using the
existing allocation/version authority and visibility table. This would permit
the original distributed Transpose placement to reach the existing counted
pipeline. It must retain the version it registered, reject subsequent changes,
and never admit a live remap or reused allocation without retirement proof.
Required tests: original Distribute placement, same-PID/VA/version correlation,
stale/reused binding rejection, zero physical action on failure, proactive/demand
merge, and unchanged default-OFF behavior. It is not implemented here. This alone
would not prove migration profitability or authorize repeated movement.
