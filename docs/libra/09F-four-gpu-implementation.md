# P9F — bounded four-GPU integration

Scope: two independent producer–consumer pairs, GPU1→GPU2 and GPU3→GPU4,
one PID, original FIR ISA and original LIBRA components. This is a controlled
genuine-ISA shared-page execution profile, not the paper's FIR workload and not
four-way contention on one page. Eight-GPU activation is not implemented. The larger PTE-only control is
explicitly BLOCKED at its existing256-action ledger bound; no bound expansion
or migration-to-map substitution is used to force that control to finish.

## Entry and fixed experiment

Branch LIBRA, entry/HEAD `540034b2435601ba7bec444746f1a7bad35f4681`, parent
`8be76ae3c704fe31d7f4ba68d0998e9791a5ff76`. P9E was already checkpointed after
separate authorization; no duplicate commit was created. Verified its 353 evidence
hashes and 892 frozen Go hashes and reran original standalone race checks. The
unrelated RAW_EVIDENCE.md deletion and user/historical files remain untouched.

Before implementation, `results/libra/p09f/predeclared-plan.json` fixed 32 shared
pages/pair (32,768 floats) and one larger 64-page/pair input (65,536 floats), five
trials of all six original masks, 4GiB/GPU, original network, 4KiB pages,
370/4648ns PPC costs, threshold4 and no scheduled maintenance. No policy or
hardware search was performed. P9E's Transpose monitoring conclusion is unchanged.

## Small changes to existing callers and interfaces

| File | Purpose |
|---|---|
| `mgpusim/driver/internal/memoryallocator.go` | Explicit `AllocateUnifiedOnGPU` reuses the existing atomic `allocatePages(..., unified=true)`. Validate a registered physical GPU. Existing `AllocateUnified` retains its GPU1 behavior and original fixture contract. |
| `mgpusim/driver/api.go` | `AllocateUnifiedMemoryOnGPU` connects that native allocator to existing PID/context buffer bookkeeping under its mutex. No remap, copy or new policy. |
| `akita/mem/vm/migrationepoch.go` | Expose immutable `GPUCount`; reject a native source owner outside that configured domain before mutation. All epochs/barriers/lifetimes remain original. |
| `akita/mem/vm/demandvisibility.go` | Registered moving unified pages require a matching native epoch domain of2 or4. Stationary behavior and version/owner/birth/PA guards remain. Eight-GPU moving registration remains rejected. |
| `akita/mem/vm/mmu/pageaction.go` | Existing endpoint accepts only verified2/4 domains; requester, destination and owner must belong to that native domain. No new controller or migration path. |
| `mgpusim/research/libra/active/executor.go` | Existing Attach accepts2/4 actual GPUs only when the native epoch participant count matches. Original Prediction/Decision freeze, admission, completion and PPC lifecycle remain unchanged. |
| `mgpusim/samples/libra-performance/shared.go` | Factor existing pair admission without changing the two-GPU sequence; append a second distinct pair using GPU3-native unified allocation. Existing ISA, producer→training→consumer order, CPU reference and negative control remain. |
| `mgpusim/samples/libra-performance/main.go` | Default2 unchanged; opt-in4 restricted to fixed shared/default-hardware profile. Set the existing estimator/PPC GPU lists to actual participants. Record/verify per-GPU work, cold birth/owner, disjoint frames and final pair ownership. Scale bounded host audit/request ledgers for the larger experiment, not thresholds or hardware capacity. |
| `mgpusim/samples/libra-performance/causal_audit.go` | Existing read-only control audit bound2,000,000 records for4 GPUs, covering the declared larger run. No scheduled event or simulated latency. |
| `results/libra/p08v/replay.go` | Same original parser/pipeline checker reads actual `gpu_ids`; uses matching finite recording bounds for4. Capacity membership and full MMAT snapshot cover all configured GPUs. Missing old field preserves two-GPU defaults. No alternate replay algorithm. |

The explicit placement API is necessary: original AllocateUnifiedMemory always
allocates on GPU1, regardless of SelectGPU. GPU3 now owns its allocation from
birth at mapping1. No cold remap, token fabrication, second page table or
stationary-to-moving conversion was introduced.

The primary complete captures used the original three-million-link ancestry
bound. The larger experiment exhausted that finite host ledger (836,719 records,
3,000,000 ancestry links; trace explicitly INCOMPLETE). Its failed captures remain
excluded. The four-GPU caller now uses six million ancestry links and writes the
collector summary on failure. This changes only the bounded read-only capture,
not simulated memory size, requests, timing or the predictor. The larger run is
frozen and repeated separately after this correction.

The source-domain guard repairs a demonstrated defect: a token-valid GPU5 source
could be admitted by a four-participant epoch. That source cannot participate in
the configured drain/flush protocol. The new check rejects it before state change.

## Workload and causal connection

`prepareSharedPair` retains the original one-tap FIR ISA producer, four local
training passes and four consumer passes over each shared allocation. The four-GPU
caller appends two complete independent sequences. Host launches/output copies
remain serial with RunChecked and verification after each kernel; no useful
parallelism or page-scoped copy overlap is implied.

Base:576 kernels,589,824 verified output values,193,536 logical CU completions.
Larger:1,152 kernels,1,179,648 verified output values,387,072 logical completions.
Each producer executes32/64 kernels and each consumer256/512. The larger input
doubles real kernel work and shared-page accesses; it does not merely allocate
unused memory. All modes have identical initial mappings and output hashes.

The original connection is preserved:

`real CU access → authentic P3 L2/visibility event → original MMP/MMAT → existing
causal local counter/estimator → actual original Prediction → original PPC →
same physical executor → native MMU/driver/CP/PMC → ownership commit/Finish →
native receipt → PPC outcome → later real CU demand`.

The compact `results/libra/p09f/causal-pair-proof.json` verifies independent
source evidence on both pairs. For example, GPU4 action ppc-35 uses a prior
GPU3/CU0 monitor-way estimate12 and requester estimate60. The unchanged PPC
computes (60−12)×370=17760ns benefit against4648ns cost. Native source3,
destination4 and the original request/epoch are preserved. This is a way
estimate, not60 or12 proven future accesses to that candidate page.

No prediction, trigger, count or decision is injected into benchmark execution.
Counters remain the labeled Tier-1 completed-local-L1-lookup model; faults are
genuine requester-local visibility faults, not paper-equivalent far faults.

## Native safety boundary

Global migration serialization is unchanged. The existing driver iterates all
registered GPUs for RDMA drain, shootdown and restart. Existing CP acknowledgment
sets still include each local CU/AT/cache/TLB; PMC still requires all destination
write acknowledgments and4096 copied bytes. No participant is omitted because a
pair is independent. P9B overlaps only post-copy restart tails. Authoritative
ownership stays at source through copy and restart, with publication at native
commit; visibility reopens only at Finish. PPC success requires the actual receipt.

Source frames remain retained, destination pinning remains permanent, and the
bounded endpoint permits only one successful move/allocation. Unsupported
post-control failures remain fail-stop. Four-GPU integration does not implement
retirement, repeated migration, recovery or asynchronous page-scoped execution.

## Tests and helpers changed

New focused tests:

- `akita/mem/vm/four_gpu_test.go`: Ready/Pending/Absent, third/fourth waiters,
  stale grant, unrelated pair, native source-domain rejection.
- `mgpusim/driver/unified_placement_test.go`: GPU3 birth1, GPU1 legacy behavior,
  regular/buddy capacity/OOM/free/PID collisions through the actual driver API.
- `mgpusim/driver/four_gpu_ack_test.go`: four participant sets, wrong origin/
  epoch, duplicates, delayed fourth ACK, restart join and fail-stop behavior.
- `mgpusim/research/libra/four_gpu_test.go`: real four-GPU clean/dirty copy,
  third Ready mapping, actual pending CU requests, exact bytes/native ACKs,
  stale translations, routing and retained-source capacity.
- `mgpusim/samples/libra-performance/shared_four_test.go`: cold base/larger
  command structure, all four useful grids, independent native lifetimes/routes.

Existing `driver/restart_barrier_test.go` fixture accepts a participant count;
its old wrapper remains two GPUs with unchanged assertions. The allocator test
mock in `driver/mock_internal_test.go` implements the added interface method.
New fixed runner and descriptive scorer reuse existing request/JSONL utilities;
they do not implement policy or replay.

See [correctness](09F-four-gpu-correctness.md) and
[accuracy/coverage/performance](09F-accuracy-coverage-performance.md) for final
results and exact commands. P9F changes remain uncommitted for review.

## Next milestones, not implemented

Eight GPUs/four pairs can reuse this same pair helper, explicit initial-placement
API and existing configured GPU sets. It still needs a separately reviewed
extension of the2/4 active/visibility guards, workload admission and finite
recording bounds, plus eight-participant routing, stale-grant, ACK and CPU-output
tests. Token/config ranges that allow8 are not proof of native correctness.

Three-or-more-GPU ownership competition is distinct from two independent pairs.
The original PPC can select an argmax different from the requester; the current
bounded native migration endpoint still requires destination=requester. Genuine
three-way selection needs a reviewed connection to the selected destination and
subsequent requester mapping, using the same original decision. The third-holder
tests here prove synchronization/visibility, not that broader action case.

Repeated ownership changes remain blocked by permanent pinning and missing
reference retirement/recovery. Do not remove those guards for scaling. Larger
footprints must also respect the existing finite stationary-registration/action
and recording bounds and full-aperture routing limitation. Current registration
counts are 1,930 for four-GPU base and 3,850 for four-GPU larger. Eight-GPU
base/four pairs would require 3,860 registrations, fitting the existing 4,096
bound, but the analogous larger case requires 7,700 and needs explicit bound
review. Native action/history limits also require review; allowing more identities
in a token does not establish those resource or protocol guarantees. No eight-GPU or
additional architecture implementation is authorized by this report.
