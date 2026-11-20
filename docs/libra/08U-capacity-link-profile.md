# P8U capacity and link profiles

Experimental settings are explicit and default OFF. No dependency, scheduler,
cache, MMU protocol, page size, CU count, pinning or frame retirement change.
The fixed workload/profiles are in [predeclared contract](08U-real-shared-workload.md).

## Source audit and capacity implementation

| Source | Existing assumption | P8U behavior |
| --- | --- | --- |
| `samples/runner/timingplatform.go:Build/createGPU` | Global storage `(1+GPUs)*4GiB`, GPU apertures/offsets4GiB, driver capacity4GiB. | `WithGPUAllocatableBytes(33554432)` changes only the allocator quota. Storage, offsets and physical DRAM size remain unchanged. |
| `timingplatform.go:createRDMAAddrTable/createPMCPageTable` |4GiB bank size, CPU bank0, GPU1/2 banks1/2. | Unchanged. Actual returned quota frames must divide into their correct GPU aperture. |
| `r9nanobuilder.go:connectL1ToL2/createDramControllerBuilder/buildL2TLB` |4GiB address bound and HBM rank/bank geometry; L2 sets derive from dramSize. | No `WithDRAMSize` call or constant replacement.64CUs,16 DRAM controllers,4GiB rank geometry and16384 L2 TLB sets are preserved. |
| `driver/driver.go:RegisterGPU` | DRAMSize controls native allocator initialization. | Optional `DeviceProperties.AllocatableBytes`, zero by default; physical DRAMSize remains4GiB. |
| `driver/internal/memoryallocator.go:RegisterDevice` | Cumulative device offset advances by storage size, starting with4KiB bias. | Apply validated frame quota before initializing available frames; advance offsets by original full storage size. No CPU/GPU bank overlap caused by quota. |
| `device{,buddy}memstate*`, `capacityinspection.go` | Available array or buddy free tree and free-page snapshots. | Regular state initializes8192 frames; buddy free tree uses32MiB allocator geometry while retaining4GiB physical aperture metadata. Inspection uses actual free tree block sizes. |

The setting is **32MiB =33,554,432 allocatable bytes/GPU**,8192×4096-byte
frames. It is not decimal32,000,000B, a smaller HBM timing model, eviction,
oversubscription, memory compression or host-memory fallback. CPU storage remains
4GiB. The full12GiB sparse backing and physical memory controller geometry remain
intact. GPU1's quota begins at4GiB+4096, GPU2's at8GiB+4096, preserving native
placement. Each quota ends well before its4GiB routing aperture ends.

Tests: `driver/internal/quota_test.go:TestP8UCapacityQuota` exhausts both GPUs
with8192 unique frames using regular and buddy states. It checks identical VAs
across PIDs, wrong-PID/duplicate frees, one-free-frame two-page OOM atomicity,
unchanged cursor, OOM remap preservation, retry and complete capacity reuse.
`samples/runner/capacity_profile_test.go` verifies driver-visible quotas, unchanged
L2 TLB/routing, timed H2D/D2H data at the lower/upper quota boundaries and complete
Free accounting. Native dirty migration checks source quota unchanged and target
quota−1 per retained-source migration, exact64 chunks/4096 bytes and final data.
The original migration reservation/abort/rollback and PID/buddy tests are retained.

### Existing default upper-boundary defect, preserved

Audit found that the original global initial4KiB bias gives a full4GiB GPU frame
span one page beyond its routing aperture: GPU1's first PA0x100001000 implies
last frame0x200000000 (bank2), and GPU2's first0x200001000 implies last0x300000000
(bank3, outside the two-GPU backing). This predates P8U. The intentionally failing
tagged `TestP8URequireDefaultFullApertureRouting` and raw
`results/libra/p08u/default-aperture-boundary.log` preserve the reproducer.
It is **BLOCKED default full-capacity boundary support**, not a passing capability.

No silent default address correction was made. Every workload's actual initial
frame is checked to route to its native owner; small default pilots and every
32MiB quota frame stay far from this existing edge. No dependent near-full4GiB
experiment is run. A future separately reviewed correction must distinguish the
CPU null-frame reservation from aligned device apertures, retain PID-safe mapping
and capacity conservation, and rerun all routing/storage/allocator/migration tests.
It would change default PAs and therefore is not bundled into this quota profile.

## Real link service

`akita/noc/networking/pcie/pcie.go` historically computes a nominal flit size in
WithBandwidth/WithVersion, but neither installs it into the network connector nor
enables a nonideal channel. All device-switch/switch-switch links use IsIdeal=true;
`networkconnector/connector.go:connectPorts` creates `sim.DirectConnection`.
The connector's actual flits are64B and its endpoint/switch throughput is bounded
by existing buffers/arbitration. A changed nominal bandwidth alone is not a test.

`WithRateLimitedLinks` now selects the **existing** `messaging.Channel` with one
stage/one lane and explicit cycles perflit;0 retains exactly the ideal branch.
The R9 builder exposes only0/default or4/reduced.1GHz frequency,64B flits,
switch140-cycle pipeline, topology and buffers are unchanged. The calibrated
four-cycle interval is16,000,000,000 wire bytes/s per direction. It limits the
existing whole PCIe fabric, including GPU/CPU control and DMA sharing GPU links;
it is not an NVLink implementation or a GPU-data-only QoS lane. No per-access
sleep, magic read penalty, new controller or scheduler algorithm is introduced.

### Calibration before benchmarking

The two-cycle hypothesis failed the original half-throughput assertion and is
preserved in `link-second.log`. Baseline64KiB traffic consists of1024 actual
64B payload messages, each encoded as two64B flits. Steady packet span4076ns
shows about4ns/message: existing endpoint/switch flow limits the effective
baseline wire rate to about32GB/s despite a higher nominal value. The fixed
target is half this measured throughput. Four cycles/flit follows directly,
before workload comparisons; it was not selected using benchmark speedup.
No acceptance threshold or PPC parameter was weakened.

| Isolated payload | Default completion ns | Reduced completion ns | Default/reduced steady span ns |
| --- | ---: | ---: | --- |
|64B |152 |165 | one message, N/A steady span |
|4096B |388 |669 |236 /504 |
|65536B |4228 |8349 |4076 /8184 |

For65536B, the1023 measured intervals give16.063GB/s versus8.000GB/s payload,
ratio0.49805. End-to-end throughput including initial switch latency is15.500GB/s
versus7.850GB/s. The unchanged nominal-bandwidth-only test is exactly equal to
baseline, demonstrating why the original knob was insufficient. Every message
and byte completes exactly once under actual backpressure.

`TestP8UNativeTransfers` separately exercises actual CU/AT/TLB/cache/RDMA/DRAM
traffic:64B,4KiB and16 concurrently requested pages. Native PMC moves one dirty
4KiB page and16 serialized pages through original epochs/driver/CP/PMC. Each page
has64 actual64B pull responses; all4096 bytes are read back, including dirty data.
Source frames remain retained, target capacity is charged, and no demand packet
is counted as migration. Native simultaneous page migration is not claimed: the
existing controller serializes operations and global GPU drain suppresses normal
CU traffic during copy. Within each copy, real chunk traffic shares the same
rate-limited links/buffers.

Canonical native calibration shows64B demand1122→1176ns,4KiB demand2290→2464ns,
64KiB burst24567→25803ns. The native dirty-copy fixtures also slow down; their
separate copy/drain/invalidation/restart/commit timestamps are retained in
`calibration-final/native-transfers.json`. Whole-fixture times include independent
readback validation and must not be called copy latency. HBM, translation and
control bottlenecks mean native memory throughput need not halve when wire
throughput halves. All individual measurements and subsequent race/repeats remain.

### Native one-page synchronization timings

Canonical dirty4KiB epoch timestamps, ns from the same simulator clock (each
profile has its own actual admission time):

| Real milestone | Default | Reduced |
| --- | ---: | ---: |
| Migration admitted |1876 |1952 |
| Destination reserved |2026 |2112 |
| Source/drain acknowledged |2620 |2739 |
| Invalidation acknowledged |3685 |3837 |
| Copy started |3686 |3838 |
| All64 chunks complete |4826 |5369 |
| GPU restart acknowledged |5890 |6466 |
| RDMA restart / authoritative commit |6485 |7093 |
| Native completion response |6636 |7254 |
| Copy phase duration |1140 |1531 |
| Admission→commit |4609 |5141 |
| Admission→native response |4760 |5302 |

These are measured fixtures, not fit policy costs. All4096 bytes, request IDs,
barrier ordering and retained-source capacity accounting are asserted. The
16-page series preserves every individual timestamp; it is not averaged into
a fictitious single migration. Reduced bandwidth increases both remote data and
migration cost; no assumed improvement in break-even or application speed follows.

## Physical and policy controls

`TestP8UControlledActiveProfiles` reuses the original positive P8S CU fixture
under all four profiles. It validates original MMP→estimator/PPC→executor→actual
4096B migration, stale prior-grant rejection, retained source, pinned destination,
correct quota accounting, later local data and complete original offline replay.
Its trigger is explicitly synthetic and its counts come from actual CU requests.
It is not a real-kernel migration or a performance result.

`TestP8UDefaultOffParity` compares original versus explicit-zero settings on a
deterministic actual remote access, requiring exactly identical simulated time,
capacity, one demand RDMA transaction and zero PMC. Ordinary FIR and all original
MMU/TLB/allocator/PPC/replay/shadow/active tests remain required.

Existing PTE-only service uses the original timed MMU endpoint; its host policy,
counter delivery and coordination callbacks remain untimed. Native migration and
driver/GPU traffic use the real limited network. Costs370/4648ns are explicitly
frozen original policy inputs across profiles, not recalibrated to force actions.
Keep measured transfer changes separate from those assumptions.

## Matrix Transpose finalized mappings

The old boundary remains explicitly BLOCKED. It is not enough to relax
`DemandVisibility.RegisterPage`'s version1 condition: `VisibilityProof` validation,
TLB grant use and the strict trace parser also reserve later versions for a
proved completed unified epoch. A safe cold-version2 extension needs explicit
initial-binding provenance and after-registration mutation/ABA rejection through
those existing interfaces. No unproven token exception or second readiness table
is added alongside this experiment. The existing original-distribution rejection
test remains passing as a **limitation diagnostic**, not active-Transpose support.

## Validation commands and preserved development failures

All commands use existing local modules/toolchain, `-mod=readonly`,
`GOCACHE=/tmp/libra-phase0-go-cache`, `GOTOOLCHAIN=local`. The final cohort and
final repeated tests additionally use the same host limit `GOMAXPROCS=2`.
No dependency files changed. The reviewed P8T commit is
`40713b641fee436f86e77eef7e43b4a156bd992e`; P8U remains uncommitted.

| Check | Exact command / working module | Evidence / result |
| --- | --- | --- |
| Complete Akita | `go test -mod=readonly -count=1 ./...` from `akita/` | `p08u/akita-final.log`, PASS29 test packages |
| Complete MGPUSim | same from `mgpusim/` | `p08u/mgpusim-final.log`, PASS32 test packages |
| Capacity exhaustion/rollback/buddy | `go test -mod=readonly -count=1 -v -run '^TestP8UCapacityQuota$' ./driver/internal` | `quota-first.log`, PASS; included in final3× focused race |
| Native quota boundaries | `go test -mod=readonly -count=1 -v -run '^TestP8UCapacityNativeBoundaries$' ./samples/runner` | `quota-native.log`, PASS; included in final3× focused race |
| Real wire rate | `go test -mod=readonly -count=1 -v -run '^TestP8URealLinkSerialization$' ./noc/networking/pcie` from `akita/` | `link-calibrated.log`, PASS; repeated in3 independent final race invocations |
| Native RDMA/dirty copy | `go test -mod=readonly -count=1 -race -timeout=10m -v -run '^TestP8UNativeTransfers$' ./research/libra` | `native-race-scoped.log`, PASS,264.169s, all10 subcases |
| Four-profile policy/migration | `go test -mod=readonly -count=1 -v -run '^TestP8UControlledActiveProfiles$' ./research/libra` | `active-profiles-first.log`, PASS4 subcases; included in final3× focused race |
| Old/native focused race | `go test -mod=readonly -count=3 -race -timeout=10m -v -run '^Test(P8UControlled|P8UDefaultOff|P8UCapacity|P8S|P7C|P8T|Figure8|DuplicateTriggerAfterMaintenance|Connection)' ./research/libra ./research/libra/pipeline ./research/libra/replay ./research/libra/mmp ./driver/internal ./samples/runner` | `focused-race-final.log`, PASS6 packages |
| MMU/TLB and link race | three separate `go test -mod=readonly -count=1 -race ./noc/networking/pcie ./mem/vm/...` from `akita/` | `akita-race-repeat-{1,2,3}.log`, PASS |
| Driver/PID/buddy/MCCL race | three separate `go test -mod=readonly -count=1 -race ./driver ./driver/internal ./benchmarks/mccl` from `mgpusim/` | `driver-race-repeat-{1,2,3}.log`; exact statuses in final validation manifest |
| Original FIR | `go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12`, repeat with4 | `fir-{2,4}-final.log`, both CPU verification PASS |
| Three blocked lifecycle cases | `python3 scripts/libra-phase8.py --out results/libra/p08u/regressions --lifecycle` from root | full suites/active race/FIR PASS; each original tagged capability still FAIL/BLOCKED, `regressions/commands.json` |
| Existing default aperture bug | `go test -mod=readonly -count=1 -tags=libra_capacity_boundary_experimental -v -run '^TestP8URequireDefaultFullApertureRouting$' ./samples/runner` | `default-aperture-boundary.log`, intentional capability FAIL/BLOCKED |

The first race-development attempt (`focused-race.log`) hit the10-minute host
test timeout while running native PCIe simulation under heavy memory pressure.
The native test held all10 constructed platforms until the outer test ended;
scoping each independent case with `t.Run` permits cleanup after each case.
No timing or correctness assertion changed. Its scoped native rerun passes with
the same10-minute limit; the focused final race repetitions also pass. The raw
timeout is retained and is not claimed as success or proof of a simulator deadlock.

The first calibration (`link-first.log`) had an invalid lowercase fixture component
name, corrected in test setup. The two-cycle calibration then failed the unchanged
half-rate assertion (`link-second.log`), as documented above. An initial attempt
to repeat entire Ginkgo suites using `-count=3` was rejected by Ginkgo before
running those suites (`akita-race-final.log`, `driver-race-final.log`). This is
preserved as an invocation failure, corrected by three separate `-count=1`
invocations. No test was removed, skipped or weakened.
