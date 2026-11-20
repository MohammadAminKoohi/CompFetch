# P9E — unchanged Matrix Transpose results

**P9E investigation complete; active Transpose remains limited by unknown
requester estimates and stationary allocation eligibility. No speedup or new
physical prefetch is claimed.** The existing monitoring semantics were retained.

## Matched experiment

Reused the existing P9D runner and analyzer, with five independent processes per
mode and rotated mode order, declared before execution. Exact original Matrix
Transpose ISA, width256, uint32(i) input bytes, two useful GPU grids, original
AllocateMemory+Distribute non-unified placement, 4KiB pages, 4GiB/GPU, default
network, threshold4, maintenance0, costs370/4648ns. P9B restart-overlap is explicit
for enabled controls; no migration runs here, so it cannot explain a benefit.

All30 processes have the same initial mapping snapshots and verified output
hash. Both GPUs execute useful ISA kernels; all65,536 output words match the
independent CPU transpose. Each run has9,216 exactly-once logical CU completions
(8,192 vector +256 scalar +768 instruction), with no replay or unfinished request.
Every stationary Page/Binding remains unchanged. No synthetic trigger, count,
prediction or policy decision was injected.

The cohort was collected on the reviewed dirty P9D source at parent
`e98376bf08352e1bd5afb7b7582eff999c889bc9`, then checkpointed as
`8be76ae3c704fe31d7f4ba68d0998e9791a5ff76`. `workload/freeze.json` records
all892 Go source hashes and the executable hash. No Go source changed during or
after the cohort. The binary is identical to the previously reviewed P9D binary.
The P9D revalidation cohort also serves as the P9E unchanged-workload experiment;
there is no claimed before/after production repair.

## Decisions and physical metrics

| Metric | Fresh result per count-enabled run |
|---|---|
| Authentic Tier-1 faults / vector L2 learning |67 /192; paper-equivalent far faults remain unavailable |
| Actual predictions / predicting CUs |64 /8, authentic GPU/CU/PID retained |
| Native-bound monitored CUs / CUs with known evidence |6–7 /6–7; disjoint from the8 predicting CUs |
| Known / unknown initiating requester estimates |0 /64; every candidate estimate is also unknown |
| Candidate instances / unique candidate lifetimes |242–256 /70–71; raw per-run populations preserved |
| Candidate accuracy, unique PID/VPN/requester/allocation lifetime |66/71=92.96%,66/70=94.29%, or67/71=94.37%, depending on observed ordering |
| PPC evaluations |306–320; **all** `insufficient_requester_estimate` |
| Mapping/migration proposals, physical completions, rejected/cancelled actions |All0; these are not native eligibility rejections |
| Ordinary demand visibility services |67 at existing32ns; not proactive PTE prefetches |
| PTE-prefetch / completed speculative data-prefetch accuracy |Both N/A(0/0) |
| Timely local-data page / access coverage |0/66 and0/2,176, workload-wide remote data population |
| Target input/output-only timely coverage |0/64 pages and0/2,048 accesses |
| Strict native-migration-eligible coverage |N/A(0/0), original non-unified pages |
| RDMA transactions / payload / padded wire bytes |2,076 /132,864 B /398,592 B in **all six modes** |
| Target remote vector transactions |2,048, remote output writes; no data-traffic reduction |
| Physical migrations / migrated bytes / PMC chunks |0 /0 /0 |

Prediction scoring examines only later real demand after the candidate's actual
event ID, over the complete fixed workload. It is retrospective scoring, never
online evidence. Unused candidates stay in the denominator. No remote PTE is
counted as local data. Combined trial1 has252 candidates and66/71 unique accuracy
(241/252 instance accuracy),316 PPC deferrals and0 physical actions. The prior
P9D representative's256 candidates/320 evaluations/66-of70 accuracy remain valid
historical results; they were not copied into this run. Global same-timestamp
ordering changes candidate and count populations without producing known
requester estimates. Every raw trace is retained.

Native allocated capacity remains262,144 B/GPU1 and811,008 B/GPU2, including
the original cold Distribute/Remap's524,288 B of retained prior GPU2 frames.
This is far below4GiB; capacity does not cause these deferrals. No32MiB profile,
bandwidth change, allocation-policy change or source-frame release was made.

## Complete simulated timings

Simulator ns, initialization through final verified output-copy completion:

| Mode | Trial1 | Trial2 | Trial3 | Trial4 | Trial5 | Median | Min–max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Stock OFF |29424|29405|29405|29424|29405|29405|29405–29424|
| Visibility-only |29808|29830|29815|29808|29815|29815|29808–29830|
| Shadow |29820|29808|29808|29808|29830|29808|29808–29830|
| PTE-only |29830|29830|29830|29815|29830|29830|29815–29830|
| Migration-only mask |29830|29830|29796|29808|29820|29820|29796–29830|
| Combined |29804|29820|29813|29808|29820|29813|29804–29820|

Combined minus stock paired differences: **+380,+415,+408,+384,+415ns**.
The combined median is408ns/1.39% slower than stock. Combined minus visibility:
**−4,−10,−2,0,+5ns**, within observed native variability. There is no physical
action to attribute those small differences to, and no demonstrated speedup.
Stock also performs no migration on these original non-unified pages. This
differs from stock demand migration in the separate unified shared-page profile.
PPC/counter/owner-report software callbacks remain untimed bookkeeping; native
visibility service and data requests are timed. These runs do not calibrate
unmodeled CPU interrupt/coordination overhead.

## Validation and reproducibility

Environment: local Go1.22.2, `GOTOOLCHAIN=local`, `GOMAXPROCS=2`, project
`GOCACHE=/tmp/libra-phase0-go-cache`. Dependencies and default architecture are
unchanged. Exact argv/cwd/environment/status for each command is in
`results/libra/p09e/{workload/commands.json,validation/commands.json,
validation/supplemental-commands.json,validation/final-followups.json}`.

Core commands:

```bash
# Each in its own existing module; both PASS (29 /34 tested packages).
go test -mod=readonly -count=1 ./...

# From project root, existing runner/analyzer; outputs must be fresh paths.
python3 scripts/libra-phase9d-run.py --out results/libra/p09e/workload
python3 scripts/libra-phase9d-analyze.py --cohort results/libra/p09e/workload --out results/libra/p09e/analysis
python3 scripts/libra-phase9e-monitor-audit.py --cohort results/libra/p09e/workload --out results/libra/p09e/monitor-audit --plan results/libra/p09e/predeclared-monitoring.json

# From mgpusim; repeat for four captured policy streams and old shared stream.
go run -mod=readonly ../results/libra/p08v/replay.go INPUT_DIRECTORY 0 ppc OUTPUT_DIRECTORY

# From mgpusim; original verifier, repeated with num-gpus4.
go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12
```

The five exact replays match entire pipeline-audit bytes and complete MMAT,
counter, estimator, PPC/page-state and stream state. This includes the old shared
active stream with real native completions, not only zero-action traces.
Race checks pass for VM, driver/allocator, all original standalone components,
P9B native synchronization×3, P9C boundaries×5, cold identity×5, monitoring/
Equation2×5, Figure8/duplicate-maintenance×5 and strict finalized proofs×5.
Focused native MMU/TLB repair tests pass×5. A separately race-built actual
width256 kernel passes all65,536 outputs. Original FIR2/4 final times are
13,405/16,331ns (workload12,534/15,459ns), both CPU-correct.

Five deliberately tagged capability tests still **FAIL/BLOCKED**: physical
retirement, repeated migration, post-control recovery, AT physical-send fence,
and default full-aperture routing. Their failures are not passing functionality.

Setup/analysis errors are preserved: an unfiltered Ginkgo package rejects
`-count=5` (full suites used supported count1; focused native tests were rerun
with their explicit Go-test names); one focused invocation encountered the
read-only default Go cache and its authorized rerun passed; the new retrospective
auditor initially included empty defaultdict entries in its predicting-CU set,
then corrected that population selection. No simulator assertion was weakened
and no production change was made to suppress a failure.

See [monitoring resolution](09E-monitoring-resolution.md) and
[next workload/4-GPU plan](09E-next-multigpu-plan.md). Historical P3 remains
PARTIAL. **STOP after P9E.**
