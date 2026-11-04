# P8T performance results

**P8T PARTIAL — causal maintenance validated; no real-workload migration or
net speedup over stock.** Historical P3/P7C/full Phase8 remain PARTIAL. No Phase9,
frame reclamation, unpinning, post-control recovery or new hardware is enabled.

## Reviewed checkpoint and scope

Branch `LIBRA`, P8S checkpoint/current HEAD
`3501640c960a095df5028c82fea05ea7a35c9c7b`, parent
`63e23a5f75801981c196e1cfd40dba1ef52457cc`. Before checkpointing32 reviewed P8S
files, fresh full suites, native five-race checks, active integration/race,
original FIR2/4, identical rebuilt executable/source hashes, identical18-run
analysis and full original shadow replay passed. Only reviewed code/tests/scripts/
docs entered the checkpoint. T work is uncommitted. Original evidence and the
unrelated pre-existing RAW_EVIDENCE.md deletion remain untouched.

The predeclared periods0/100000/400000ns, one-bit PPC decay, fixed65536-float
streaming FIR/1024-float tiles/16 taps and original370/4648ns costs are documented
in [maintenance contract](08T-count-recency-and-maintenance.md). No parameter,
placement or input search selected a positive result. New functionality is a
small scoped entry point into the original Connection maintenance code, its
existing replay operation, and a default-OFF counted-stream caller. Original
MMAT/MMP, estimator, PPC equation, executor, native memory system and scheduler
are reused. There is no duplicate policy implementation.

## Exact experiment and useful work

`results/libra/p08t/run-workloads.py` builds one frozen executable and runs24
independent processes:18 primary runs across six modes at100000ns, plus three
shadow400000ns and three combined0ns controls. Each process verifies identical
453 initial native bindings,131072 output values against the CPU FIR reference,
output hashes and319488 exactly-once CU requests, with no replayed requests or
synthetic triggers. Configurations, all raw timestamps, source SHA256s and
command exit codes are saved in `workload-final/`. Source freeze verification
passed. Binary SHA256:
`c4b06e8a8be28ba1d2e0e6e630effd1f6d7cc59c4ae34abeb700d269fe3fe1ec`.

Primary ROI is simulation start through delivery of all outputs. No initialization,
copy, coordination or tail time is excluded. Initialization is48491ns in every
run. End-to-end and workload-end times coincide because each tile output is
copied during the streaming schedule; kernel span is separately retained.
Host wall time is recorded independently. Maintenance/counter/owner/PPC callbacks
have no new modeled CPU communication latency; native mapping/copy operations
retain actual timed service. No analytical cost is reported as simulated time.

## Every raw full-workload time

Period in ns; all values below are actual simulated nanoseconds.

| Mode | Period | Run1 | Run2 | Run3 | Median | Gain versus stock OFF |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Stock OFF | 100000 | 1404677 | 1404801 | 1404801 | 1404801 | 0 |
| Visibility-only | 100000 | 1406655 | 1407023 | 1406655 | 1406655 | -1854 |
| Shadow | 100000 | 1406899 | 1406899 | 1406949 | 1406899 | -2098 |
| PTE-only | 100000 | 1406899 | 1406697 | 1406815 | 1406815 | -2014 |
| Migration-only | 100000 | 1406791 | 1406899 | 1406759 | 1406791 | -1990 |
| Combined | 100000 | 1406899 | 1406899 | 1407023 | 1406899 | -2098 |
| Shadow | 400000 | 1406697 | 1406953 | 1406759 | 1406759 | -1958 |
| Combined | 0 | 1406543 | 1406473 | 1406419 | 1406473 | -1672 |

Negative gain means slower. The combined0ns control is1672ns slower than stock
and182ns faster than this cohort's visibility median. Its physical mapping
benefit is real, but these three-trial differences are affected by the known
ordering variability and are not proof of net LIBRA speedup. The old P8Q480ns
relative-visibility result and the P8S1618ns stock loss remain historical findings.
They are not rewritten using this cohort. The100µs modes with zero native actions
also differ slightly in time; these differences cannot be attributed to a
physical prefetch. In particular, shadow400µs has no native action despite a
lower median than shadow100µs. Do not treat that difference as maintenance speedup.

All runs retain4352 demand RDMA transactions,278528 RDMA payload bytes and zero
PMC copy bytes. Network packet/byte and engine-event counts are retained per run.
No remote-data savings or local-data placement improvement was measured.
The4GiB/GPU capacity/layout remains unchanged:227/226 allocated native frames,
929792/925696 bytes,1048349/1048350 free frames. No capacity pressure explains
zero migrations. No source frame was reclaimed.

## Separate prediction, mapping and data metrics

Representative trial1; the P8S full-ROI, original event-ID ordering and native
allocation-lifetime denominator contract is retained. Unused predictions and
unused completed services remain in their denominators.

| Population | Primary100µs counted modes | Shadow400µs | Combined0ns control |
| --- | ---: | ---: | ---: |
| Genuine Tier-1 visibility triggers | 65 | 65 | 50 |
| Actual vector L2 learning misses | 132 | 132 | 132 |
| Predictions with known estimates | 48 | 48 | 33 |
| Candidate instances / unique lifetime candidates | 188 /95 | 188 /95 | 128 /80 |
| Unique prediction accuracy | 33/95=34.74% | 33/95=34.74% | 33/80=41.25% |
| Known source/requester comparisons | 3, all owner-dominant | 89, all owner-dominant | 98, all owner-dominant |
| Logical PTE proposals | 0 | 17 | 26 |
| Confirmed physical PTE requests | 0 | 0 (shadow) | 26 |
| New proactive services / demand joins / already Ready | 0/0/0 | 0/0/0 | 16/9/1 |
| PTE-prefetch accuracy | 0/0=N/A | 0/0=N/A | 15/16=93.75% |
| Timely PTE fraction | 0/0=N/A | 0/0=N/A | 15/16=93.75% |
| PPC migration proposals / native migrations | 0/0 | 0/0 | 0/0 |
| Speculative data-page accuracy | 0/0=N/A | 0/0=N/A | 0/0=N/A |
| Timely local-data page coverage | 0/65 | 0/65 | 0/65 |
| Timely local-data access coverage | 0/80896 | 0/80896 | 0/80896 |

PTE mapping never counts as local data. The65-page/80896-access denominators
are the fixed matched visibility-control remote-demand population from the P8S
contract, not4352 RDMA packets. These stationary pages are not native-migration
eligible; the narrower currently executable migration population is0, with
eligibility-restricted coverage N/A. There is no inferred relocation or paired
counterfactual access when the numerator is zero.

The26 default-control mapping receipts include16 genuinely proactive services
(15 used before first demand, one unused), nine demand joins and one already-
Ready acknowledgment. Ordinary new/join mapping receipts consume31–32ns from
admission to native completion; the already-Ready receipt consumes0ns. These are
native service measurements, not the total CPU/PPC overhead or a sum of workload
savings. `analysis/*-metrics.json` preserves every latency and denominator.

At100µs, all policy modes make250 safe deferrals:185 unknown owner,48 missing
source estimate,17 missing requester estimate, plus three already-local no-ops.
Table eviction removes the historical source evidence before the handoff; no
unknown count is invented as zero. The33/95 prediction future hits still exist,
but no physical request follows. Migration-only and combined modes are enabled
executors with no selected migrations, not demonstrations of migration on
stationary benchmark pages.

## Controlled native handoff, distinct from a real kernel

The controlled real-CU fixtures use the original estimator/MMAT/MMP/PPC/executor
and actual driver/MMU/PMC, with explicitly synthetic trigger inputs. They do not
claim ISA retirement, authentic paper far faults, or benchmark speedup.

| Case | Original owner/requester estimates at proposal | Native action |
| --- | --- | --- |
| No maintenance | 128 /96 | One PTE map; zero migration. |
| PPC-only handoff | 64 /96 | One4096-byte migration, GPU2 commit, retained source, pinned destination; later demand local. |
| Source continues | 128 /96 after a real owner observation | One PTE map; zero migration. |
| Legacy coupled aging | 64 /48 | One PTE map; zero migration. |
| Saturated source handoff | 127 /192 after actual260 local completions and one PPC shift | One4096-byte migration; later demand local. |

The two positive fixtures each complete one speculative data migration, both
subsequently used and timely before first destination demand:1/1 data accuracy
and1/1 timely service in each controlled fixture. Those ratios are not streaming
FIR data-prefetch accuracy or coverage. First retained complete-operation latencies
are4749/4801ns; raw repeated clean-handoff latencies are4749,4743,4801,4801,4801ns;
saturated-handoff latencies4801,4801,4757,4749,4803ns. These are real observed
ordering variations. Copy start/end, drain, invalidation, commit, restart and
PPC confirmation remain separate in `control-summary.json`,
`control-repeated-times.json` and original native audits. The existing controlled
fixture cost4759ns is unchanged and separate from the FIR370/4648ns calibration.
A copy timer is never substituted for the complete native operation.

The legacy CU fixture's `physical.json` is serialized before its `t.Cleanup`
updates the generic `Final` field, and its base `Initial` page is not the later
unified candidate. Those generic fields are not migration ownership evidence;
a zero/default `Final` must not be interpreted as CPU ownership. The explicitly
correlated native epoch token/committed snapshot, original outcome audit and
actual post-commit data request are the evidence used here. This existing
artifact limitation does not weaken any assertion or create a replacement owner.

## Alternative workload result

See [selection and boundary](08T-workload-selection.md). The original two-GPU
Transpose256 is correct in three OFF and three traced executions and has192
vector L2 misses/2048 vector RDMA transactions. It is the strongest available
alternative that actually partitions work over two GPUs; this does not prove
profitable migration under simultaneous sharing. Its original cold Distribute
mapping version2 is rejected by the existing visibility lifetime guard. All
five visibility/active comparisons are BLOCKED at that common boundary. No
remapping guard, initial placement, input, pinning or protocol was changed to
force a workload result. BFS is single-GPU; SpMV does not execute its intended
partition across multiple selected GPUs. The P6 no-trigger and explicitly
synthetic learning diagnostics remain offline, with zero physical operations.

## Tests, original failures and exact commands

From repository root (Go commands run in the module indicated):

```text
python3 scripts/libra-phase8.py --out results/libra/p08t/regressions --final --lifecycle
# Internally, separately from akita/ and mgpusim/:
go test -mod=readonly -count=1 ./...
# From mgpusim/, with GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local:
go test -mod=readonly -count=1 -v -run '^TestP8T' ./research/libra ./research/libra/pipeline ./research/libra/replay
go test -mod=readonly -count=5 -race -v -run '^Test(P8T|Connection|Maintenance|RejectedProcess|P7CNative|DuplicateTriggerAfterMaintenance|Figure8)' ./research/libra/pipeline ./research/libra/replay ./research/libra/mmp
python3 results/libra/p08t/run-workloads.py --out <fresh-cohort>
python3 scripts/libra-phase8t-analyze.py --cohort <cohort> --out <analysis>
python3 results/libra/p08t/characterize-workloads.py
```

Full runner:22 successful groups plus three expected failing lifecycle-capability
commands. Both full uncached/read-only Go suites PASS (28 Akita and31 MGPUSim
packages with tests). Five repeated native groups plus active race PASS. VM,
driver, allocator and MCCL race groups PASS. Original FIR2 and FIR4 each pass five
independent correctness executions. Figure8, duplicate-trigger maintenance,
MMU/TLB/allocator/PID/buddy repairs, estimator/PPC, causal replay, shadow and
actual PTE/one-shot/dirty/visibility/epoch tests retain their original assertions.
Seven new T test families (including four handoff subcases) pass; scoped pipeline/
replay/predictor race tests pass five repetitions. A passing boundary diagnostic
is not an implemented active-Transpose capability.

The missing scoped maintenance reproducer and the99.6ns premature-deadline bug
are preserved before/after repair. No test is skipped or weakened. The original
three tagged tests still FAIL/BLOCKED: physical-frame retirement, repeated
migration, post-control recovery. They are never counted as passing mechanisms.

Both100/400µs live shadow captures replay through the original strict P3 parser,
original MMP/estimator/PPC and P6 Connection stream. Entire audit SHA equality,
stream/counter/estimator/PPC state equality and configuration identity PASS.
The native controlled cases also preserve full original MMAT/native-binding/
counter/PPC audit equality. Original prediction objects, monitor generations,
request IDs, provenance and actual outcome receipts are preserved.

`files-changed.json` lists every source/test/script/doc change.
`regressions/commands.json`, `focused-commands.json`, `workload-final/commands.json`,
`transpose256/commands.json`, and `opportunities/replay-commands.json` preserve
exact cwd/argv/exit status. `lossless-compression.json` binds compressed raw
captures to the SHA256 of their original bytes. No binary or large archive is
committed. Original P2/2R/P3–8S results are preserved.

## Answers and next gate

1. Historical owner estimates are mathematically and causally valid for the
   declared monitored local-way population; they are not validated future-page
   counts. The source255 is saturated history, and requester12 is sparse local
   representative evidence.
2. PPC shift/recent bits/unused eviction and Triggered Table clearing implement
   the stated paper rules. No numeric period or periodic MMAT aging is specified;
   the former coupled maintenance is an explicit approximation.
3. Missing scheduling preserves stale owner values, but scheduling alone does
   not unlock FIR migration:400µs remains owner-dominant and100µs loses evidence.
4. Controlled real accesses with PPC-only aging do select and complete native
   handoff; source-continuation and coupled-aging controls do not migrate.
5. FIR provides the clearest retrospective temporal handoff. Transpose is the
   strongest available true multi-GPU alternative, but registration is blocked
   and concurrent sharing does not establish a profitable ownership transfer.
6. Neither actual kernel produces online migration proposals in the supported
   experiment. Transpose active modes cannot enter safely.
7. Physical migration is correct only in the bounded controlled positive cases;
   no real benchmark migration completion is claimed.
8. Their later controlled demands use local data. Streaming FIR local-data
   coverage remains zero.
9. All actual counts, distinct denominators, unchanged traffic and negative
   stock-runtime comparisons are above; no speedup has been established.
10. The single recommended next implementation is one **fixed, bounded unified
    real-kernel handoff profile in the existing performance harness**, with real
    local training and genuine Tier-1 visibility faults, to close the current
    synthetic-trigger/CU-fixture versus actual-kernel migration gap. Predeclare
    its useful computation, placement and phase sequence; keep the original FIR
    as a control and never force a decision. Reuse all existing components and
    fail-stop if native kernel drain/restart cannot complete safely. This is a
    mechanism-validation workload, not a paper benchmark or a promised speedup.

This recommendation does not authorize that next task. Do not alter the original
FIR's monitor/PPC equation or borrow another GPU/CU's counts to obtain a migration.
The Transpose cold-registration guard is a separate recorded prerequisite, not a
second repair bundled into this phase. Native pinning/source retention, absent
recovery, missing paper counters/faults, different TLB/MMU architecture, remote
caching and untimed coordination remain limitations. **Phase9 is not justified.
STOP after P8T for review.**
