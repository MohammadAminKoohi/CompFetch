# P10C four-GPU distributed-unified application results

**PASS — correct distributed-unified allocation and genuine four-GPU application validation.**
The fixed widths256/512 pass all twelve correctness pilots and sixty matched
measurements. The unchanged original policy selects real timed PTE operations
at512 and no physical data migration at either size. This validates allocation,
application and applicable native actions; it does not demonstrate speculative
data prefetching or a LIBRA-attributable workload speedup.

The allocation contract and reviewed P10B checkpoint
`6f81cb391ff2613aff17f5b22be33ff1c68d869c` are documented in
[10C-distributed-unified-placement.md](10C-distributed-unified-placement.md).
P10C is uncommitted. The original stationary, GPU1-unified and new distributed-
unified Transpose profiles remain explicitly distinct. Historical P10A/P10B
measurements are neither overwritten nor reused as new executable measurements.

## Fixed experiment and correctness

The new `transpose-distributed-unified` uses original AMD APP SDK ISA, uint32(i)
input bytes, original workgroup offsets and one useful kernel on each GPU.
Input/output data are allocated directly as native unified contiguous blocks
across GPUs1/2/3/4, before ordinary H2D initialization or visibility registration.
Each data page has its genuine PID, allocation birth, physical owner/PA and
mapping version1. Auxiliary ISA/argument pages retain their stationary contract.
No ordinary Remap is applied to a unified buffer. All modes start with identical
full native mappings and input bytes, verified by the runner.

Each GPU verifies16384 outputs and completes2048 useful vector requests at256;
at512 these rise to65536 outputs and8192 vector requests. All65536/262144
output values match an independent CPU transpose. The useful vector-request
multiset and output hash match across all modes/repetitions. Every terminal
logical request completes once; superseded retry attempts complete zero times
and retain their original ancestry. Stock has additional legitimate code/scalar
requests and retries due to its global demand-migration flush/restart behavior:
representative logical counts9332/36952 versus visibility9216/36864. These are
not silently equated to useful data computation.

Hardware stays4GiB per GPU, original network and4KiB pages. Initial allocations
including auxiliary pages consume131072/131072/131072/180224 bytes by GPU at256,
and524288/524288/524288/573440 bytes at512. There is no capacity pressure or
capacity-driven rejection. The larger case increases actual computation and
vector accesses fourfold. No access threshold, maintenance cadence, Equation2,
cost input or predictor rule changes. Counter/report/PPC host callbacks retain
the previously documented untimed CPU/control limitations.

## Original pipeline and representative decisions

Rows below are the first frozen measurement in each mode. Counts vary between
independent512 runs; every run is retained in `measurements.json`. Tier1 faults
are actual requester-visibility events in the implemented model, not authentic
paper/NVIDIA far faults. OFF does not enable that observation service.

| Width | Mode | Tier1 faults | Predictions | Predictions with known/unknown initiating estimates | Mapping proposals/completions | New PTE services | Data migrations |
|---:|---|---:|---:|---|---|---:|---:|
| 256 | Stock | 0 | 0 | 0/0 | 0/0 | 0 | 0 |
| 256 | Visibility | 201 | 0 | 0/0 | 0/0 | 0 | 0 |
| 256 | Shadow | 201 | 192 | 0/192 | 0/0 | 0 | 0 |
| 256 | PTE-only | 201 | 192 | 0/192 | 0/0 | 0 | 0 |
| 256 | Migration-only | 201 | 192 | 0/192 | 0/0 | 0 | 0 |
| 256 | Combined | 201 | 192 | 0/192 | 0/0 | 0 | 0 |
| 512 | Stock | 0 | 0 | 0/0 | 0/0 | 0 | 0 |
| 512 | Visibility | 777 | 0 | 0/0 | 0/0 | 0 | 0 |
| 512 | Shadow | 777 | 768 | 286/482 | 166/0 | 0 | 0 |
| 512 | PTE-only | 668 | 659 | 249/410 | 264/264 | 109 | 0 |
| 512 | Migration-only | 777 | 768 | 397/371 | 187/0 | 0 | 0 |
| 512 | Combined | 676 | 667 | 160/507 | 188/188 | 101 | 0 |

Shadow keeps original logical proposals without physical execution. Migration-
only deliberately leaves mapping actions unexecuted under its existing filter;
its pending PPC records are not pending native operations or falsely confirmed
successes. Combined512 has zero pending physical actions and106 retained logical
PPC waiting identities. The existing executor records outcomes but does not call
`PPC.Resume`; these106 deferrals are not silently treated as re-evaluated or
completed actions. All actual CU requests finish, and none of these retained
policy requests can touch memory without new admission. This existing integration
limitation is preserved, not repaired during cold-placement work.
Combined512 completes all188 mapping proposals with no rejection,
cancellation or failed native action. `native-mapping-ledger.json` joins every
original decision/prediction, native request, birth/version and completion.
There is no epoch, source release or repeated move in this new application.
The existing P9J safe lifecycle remains enabled for migration-capable active
modes; legacy active migration is not substituted.

At256,320 genuine vector L2 learning misses yield192 predictions. All816 PPC
entries defer for unknown requester evidence. Local count reports exist on CU0
of each GPU; predicting CUs1/2/3 have no corresponding valid estimates. For
example GPU2/CU1's local lookup event6648 (VPN17) completes at13293ns, before
its first representative monitor at16970ns for remote VPN109. Its prediction
at17365ns therefore has an unknown count. GPU2/CU0's valid local report at15436ns
cannot be borrowed. This follows the selective monitoring contract already
reviewed in P9E; no observation defect is demonstrated.

At512,1280 learning misses and genuine larger-grid accesses produce additional
valid estimates. Combined's667 predictions include160 known and507 unknown
initiating estimates. Its2984 evaluations contain2258 requester-unknown,
403 source-unknown and106 pending-action deferrals;147 mappings favor the
current owner and41 mappings are not cost-beneficial for movement;29 are no-ops.
707 evaluations consume a known requester estimate. The remaining nil consumed-
estimate fields include pending/no-op shortcuts, so they are not all called
unknown evidence. Exact original reasons and source proofs are retained.

All nonzero compared migration benefits in this representative run are1480ns,
below the unchanged4648ns cost; owner-dominant cases have benefit0. These are
MMAT representative-way estimates, not proven future accesses to each candidate.
The policy is not forced to migrate. `causal-review.json` and
`causal-action-examples.json` preserve actual monitor generations, source
identities, original prediction objects and cost decisions. No offline future
information is supplied to the online policy.

## Accuracy, coverage and PTE timeliness

P8S lifetime keys are PID/allocation birth/VPN/requester GPU, scoped to each run.
Candidates exclude initiating pages and include unused finite-horizon tail
predictions. Full representative traces use actual event ordering; compact
repetition scores retain explicit bounds where same-timestamp order is absent.

| Width | Mode | Unique candidate accuracy | Candidate-instance accuracy | New PTE accuracy | Timely local-data pages | Timely local-data accesses |
|---:|---|---|---|---|---|---|
| 256 | Shadow | 198/210 | 594/624 | N/A (0/0) | 0/192 | 0/3072 |
| 256 | PTE-only | 198/210 | 594/624 | N/A (0/0) | 0/192 | 0/3072 |
| 256 | Migration-only | 198/210 | 594/624 | N/A (0/0) | 0/192 | 0/3072 |
| 256 | Combined | 198/210 | 594/624 | N/A (0/0) | 0/192 | 0/3072 |
| 512 | Shadow | 716/798 | 2176/2666 | N/A (0/0) | 0/768 | 0/12288 |
| 512 | PTE-only | 681/771 | 1847/2306 | 109/109 | 0/768 | 0/12288 |
| 512 | Migration-only | 711/799 | 2156/2669 | N/A (0/0) | 0/768 | 0/12288 |
| 512 | Combined | 692/770 | 1907/2317 | 101/101 | 0/768 | 0/12288 |

Data-prefetch accuracy is **N/A (0/0)** in every mode: no speculative data copy
completes. A remote PTE contributes no local-data coverage. Coverage uses only
native migration-eligible unified data pages in the visibility control. Six
stationary auxiliary remote page lifetimes (192/768 logical scalar data
accesses at256/512) are separately reported and excluded from that eligible
population. All remote data populations remain available in measurements; raw
RDMA transactions are never used as the logical-access coverage denominator.
Historical P10B denominators/results are unchanged.

Combined512's188 completions consist of101 new services,53 already-Ready ACKs
and34 demand joins. All101 new services are subsequently used; none completes
before first original demand. Across the five combined repetitions the new
service denominators are101,66,115,135,146, each with100% later use and0 timely
services. Unused services would remain in the denominator; none is discarded.

Representative new service PID1/VPN451, allocation451/version1, requesterGPU3,
original decision `ppc-2`, native request2018383:

| Event | Actual simulated ns |
|---|---:|
| First original data demand | 23902 |
| MMP prediction / PPC queue | 25050 |
| Executor issue | 25086 |
| Native admission | 25087 |
| Native PTE completion | 25119 |
| PPC confirmation | 25121 |

The native service takes32ns, followed by2ns confirmation. Eight later logical
data demands use the mapping. The original demand precedes prediction, so this
is a useful late PTE service, not timely speculative local data. Ownership stays
on GPU4, no copy is performed and no local residency is claimed.

## Physical traffic and ownership

The new profile's stock baseline retains original demand-migration semantics:
64/256 reactive4KiB copies at256/512, respectively262144/1048576 payload bytes.
Their completed native requests, CP copy ACKs and MMU responses are reconciled
in `stock-native-ledger.json`. These are not LIBRA prefetches. Original stock
retains its old sources; measured capacity consumption equals one additional
frame per copy. Active/visibility modes keep original owners and consume no
additional frames; initial/final native free-page counts agree. Every inspected
input mapping remains its initial native mapping when no move occurs.

| Width | Mode | RDMA requests, all paths | RDMA payload bytes | RDMA wire bytes | PMC wire bytes |
|---:|---|---:|---:|---:|---:|
| 256 | Stock | 5813 | 372032 | 1116096 | 786432 |
| 256 | Visibility | 3114 | 199296 | 597888 | 0 |
| 256 | Combined | 3114 | 199296 | 597888 | 0 |
| 512 | Stock | 51192 | 3276288 | 9828864 | 3145728 |
| 512 | Visibility | 12456 | 797184 | 2391552 | 0 |
| 512 | Combined | 12456 | 797184 | 2391552 | 0 |

Visibility and all LIBRA modes have identical physical demand traffic at each
size. P3 data-path remote transactions including scalar accesses are3078/12312;
all-path totals above additionally include instruction traffic. Per-GPU useful
work, payload and wire traffic are retained. Eligible primary-data remote requests are output writes:768/3072 per GPU
at256/512. Each GPU also performs1024/4096 local input reads and256/1024 local
output writes. These genuine scatter writes share logical pages across GPUs;
they are not an owner-to-single-consumer read-reuse pattern. The exact split is
retained in `data-access-populations.json`. There is no reduction caused by
LIBRA data prefetching. Stock copy protocol latency min/median/max is
2799/3723/4504ns at256 and2845/4041.5/5747ns at512; these overlapping individual
latencies are not summed as critical-path application cost. LIBRA migration
synchronization/copy latency is N/A because no such operation is selected.

## Complete raw timings

Five independent sequential processes per supported mode. Nanoseconds from
simulation start through initialization, kernels, synchronization and final
output delivery, followed by the same CPU-reference check. No kernel-only or
shortened interval replaces the full ROI. All rows use the frozen final binary
in `source-freeze.json`.

| Width | Mode | Raw complete times (ns) | Minimum | Median | Maximum |
|---:|---|---|---:|---:|---:|
| 256 | Stock | 365603, 366495, 365333, 365471, 365965 | 365333 | 365603 | 366495 |
| 256 | Visibility | 35865, 35868, 35871, 35874, 35861 | 35861 | 35868 | 35874 |
| 256 | Shadow | 35871, 35866, 35862, 35868, 35875 | 35862 | 35868 | 35875 |
| 256 | PTE-only | 35875, 35867, 35883, 35860, 35857 | 35857 | 35867 | 35883 |
| 256 | Migration-only | 35867, 35866, 35865, 35864, 35861 | 35861 | 35865 | 35867 |
| 256 | Combined | 35866, 35871, 35877, 35875, 35864 | 35864 | 35871 | 35877 |
| 512 | Stock | 1480675, 1474949, 1470681, 1476585, 1489615 | 1470681 | 1476585 | 1489615 |
| 512 | Visibility | 56458, 56475, 56470, 56422, 56508 | 56422 | 56470 | 56508 |
| 512 | Shadow | 56696, 56513, 56546, 56320, 56431 | 56320 | 56513 | 56696 |
| 512 | PTE-only | 56506, 56481, 56484, 56495, 56587 | 56481 | 56495 | 56587 |
| 512 | Migration-only | 56311, 56443, 56443, 56310, 56695 | 56310 | 56443 | 56695 |
| 512 | Combined | 56348, 56610, 56430, 56587, 56616 | 56348 | 56587 | 56616 |

Combined minus visibility median cost is3ns at256 and117ns at512. Paired
visibility-minus-combined differences are[-1,-3,-6,-1,-3] and
[110,-135,40,-165,-108]ns. These do not establish a reliable benefit beyond
observed timing variation. Stock-time/combined-time median ratios are10.192x/26.094x.
This apparent gain exists because visibility substitutes remote service for stock's reactive
migration policy. The same large difference exists without LIBRA prediction;
it is **not a LIBRA-prefetch speedup**. No hardware cost is retuned.

## Source scope and remaining work

Production changes are limited to `akita/mem/vm/coldallocation.go`,
`mgpusim/driver/distributedunified.go`,
`mgpusim/driver/internal/distributedunified.go`, and the existing performance
harness `main.go` / `transpose.go`. Four focused test files accompany them.
`source-inventory.json` lists exact hashes and confirms unchanged original
algorithms, old allocation APIs and native visibility/migration guards. There
is no new allocator, page table, estimator, predictor, PPC or migration controller.

Cold distributed-unified placement is now a supported application contract.
Before expanding evaluation, the smallest follow-up is to assess connecting
the existing `PPC.Resume` API after native outcomes while retaining the original
request/prediction provenance, and test those106 retained logical identities.
This is a separate integration task, not permission to change decisions or
manufacture training. Natural requester/source evidence and profitable movement
remain workload-dependent research questions. General recovery, asynchronous/page-scoped execution and AT physical-
send fencing, full-aperture routing and paper-equivalent GPU counters/faults
remain unsupported. Historical Phase3 remains PARTIAL. No broader benchmark
campaign or eight-GPU execution is started. **Stop after P10C.**

## Final regression and replay gate

Both complete module suites were run separately from their module directories:

```
go test -mod=readonly -count=1 ./...
```

Environment: `GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local GOMAXPROCS=2`.
Exact argv, working directories, exit codes and wall times are in
`regressions/commands.json`, `workloads/commands.json` and each frozen cohort's
`commands.json`. Full logs remain beside them.

| Validation | Actual outcome |
|---|---|
| Complete Akita suite | PASS, 29 tested packages |
| Complete MGPUSim suite | PASS, 34 tested packages |
| New regular/buddy driver allocation and VM preflight, race, five repetitions | PASS |
| P10B cache discard, immutable retries and completion-attribution races | PASS |
| Native VM/MMU/TLB, allocator, CP/PMC, P9J retirement/reuse/repeated movement and selected-destination races | PASS |
| MMP Figure8/MMAT, duplicate trigger maintenance, estimator/PPC Equation2 and pipeline races | PASS |
| Existing P9B synchronization, P9C boundaries, clean/dirty movement and stale-generation tests in complete/focused suites | PASS |
| Separate positive retirement/repeated-migration capability tests | PASS |
| Original FIR2/4 CPU references | PASS |
| Race-instrumented four-GPU FIR, stationary Transpose, GPU1-unified Transpose, distributed-unified Transpose and Convolution | PASS |
| Two-GPU shared / four-GPU pairs / four-GPU same-region CPU/native regressions | PASS;31/62/31 copies and source releases |
| Original stationary512, GPU1-unified256, FIR4096 and Convolution126 regressions | PASS |
| Exact live/offline replay | PASS,9 complete streams |
| General post-control recovery capability | FAIL/BLOCKED; preserved separately |
| Asynchronous AT-fence capability | FAIL/BLOCKED; preserved separately |
| Full-aperture routing capability | FAIL/BLOCKED; preserved separately |

All22 final regression commands have their declared outcomes:19 exit0 and3
explicit capability failures exit1. No assertion is weakened to obtain this
result. The seven actual-workload regressions and their replays preserve
original algorithms and output contracts. The original two-GPU ledger retains
34 migration proposals and31 copies; four-GPU pairs retain62 copies and the
same-region coordination control31. Every completed supported native migration
has4096 bytes, checked retirement/release and an eligible unpinned destination.
These controls validate existing physical mechanisms; they are not substituted
for the new application's zero data-prefetch result.

Nine exact replays cover these seven regressions and the new256/512 combined
streams. Each report asserts all recorded state/audit comparisons and live
configuration matching. No incomplete capture enters performance analysis.
`final-verification.json` checks all72 pilots/measurements, source/executable and
ISA hashes, original90-run seal, source scope, expected capability failures and
workload/replay completion. P10C source/tests/reports remain uncommitted; large
traces, binaries and unrelated files are excluded from the review inventory.
