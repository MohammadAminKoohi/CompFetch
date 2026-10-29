# LIBRA status

**Phase:** 4 — complete standalone MMAT/MMP implemented and validated.
**Gate: P4 PASS — Standalone LIBRA MMP validated.**
**Standalone prediction validated; authentic far-fault integration and timed
prefetching remain unavailable.** Historical **P3 PARTIAL** is unchanged; the
user explicitly approved the controlled-trigger compatibility exception.
**Phase 5 / Phase 6 are NOT AUTHORIZED / NOT STARTED. STOP for review.**

**Branch / commit / Git status:** `LIBRA` at
`b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged. Earlier uncommitted repairs
and tracing remain; new Phase 4 files/evidence are uncommitted. No switch, commit,
GRIT merge, reset, dependency upgrade or existing simulator-source change.
Initial full status/diff/hashes and final preservation checks are linked below.

| Phase 4 capability | Result |
| --- | --- |
| MMAT | PASS: four ways/CU/process/GPU, nearest absolute distance <512, access-count replacement, deterministic ties |
| Strides / counters | PASS: four slots, least-frequency replacement, exact sums, zero/positive/negative strides, explicit saturation and bounds |
| Dynamic-depth prediction | PASS: exact integer likelihood/depth, checked addresses, initiating page separate, deduplication/filtering, canonical candidates |
| Figure 8 | PASS: initiating 0xa2; candidates [0xa3,0xa4,0xa6]; depths [2,1,0,0]; access estimate 28 for every entry |
| Triggered Table | PASS: GPU/PID/VPN scope across CUs, explicit/periodic epoch clears, bounded FIFO, retry idempotence across maintenance |
| Learning / triggering | PASS: separate APIs, bounded request deduplication, causal ordering, process/workload reset, no future leakage |
| Trace adapter | PASS: unchanged strict P3 parser/schema, authentic IDs, explicit data/instruction selection, no synthetic-to-genuine substitution |
| Genuine far faults / timed prefetch | UNAVAILABLE: reserved genuine mode rejected; no architectural integration |

**Changes made (paths):**

- New core: `mgpusim/research/libra/mmp/{config.go,mmat.go,predictor.go,triggered_table.go}`.
- New core tests: `mmp/{mmat_test.go,predictor_test.go,triggered_table_test.go}`.
- New diagnostics: `mmp/diagnostic/{study.go,patterns.go,study_test.go}`.
- New adapter: `mmp/traceadapter/{adapter.go,adapter_test.go}`.
- New command: `mgpusim/cmd/libra-mmp/main.go`.
- New scripts: `scripts/libra-phase4.py`, `scripts/libra-phase4-report.py`.
- Documentation: `docs/libra/04-mmp-spec.md`, this STATUS.
  Abbreviated mmp paths above are relative to `mgpusim/research/libra/`.

**Commands / exact results:** `python3 scripts/libra-phase4.py --out <fresh-output>`
executes 51 commands, all exit 0 in `validated-final/`. **160 named tests/subtests
(20 top-level), five independent uncached runs, zero failures/skips**. Targeted
`go test -mod=readonly -count=1 -race ./research/libra/mmp/...` passes. Core/
diagnostic/adapter statement coverage is 98.2%/99.3%/91.6% (supplementary evidence).
Both complete `go test -mod=readonly -count=1 ./...` suites pass separately:
Akita 28 tested packages, MGPUSim 25. Original P2/P2R reproducers, correlation/
rollback, P3 attribution/parser/integrity and FIR verifiers pass unchanged.
Fresh original FIR workload/verification/final ns: two GPUs 12558/871/13429;
four GPUs 15461/872/16333. These are timed baselines, not predictor speedups.

**Synthetic results:** fixed eight-subsequent-same-GPU/CU/PID-observation window,
maximum four candidates per accepted trigger for all three models. Inputs,
decisions and summaries match byte-for-byte across five runs. MMP full-window
prediction hit fractions: sequential/+16/−4 = 1.0; three regions = 0.5;
alternating +1/+4/+8 = 0.32967; fixed-seed irregular = 0; two-CU/two-GPU = 1.0.
Future tails are censored. These are synthetic candidate diagnostics, not page
prefetch accuracy, coverage or simulation speedups.

**Actual trace results:** unchanged P3 traces, all three explicit modes.
FIR total/data L2 misses = 13/11 per run (five traces), Transpose 54/52, BFS 40/29.
No benchmark stock triggers exist: stock/no-trigger modes generate zero requests.
Synthetic sensitivity emits 21/158/57 future candidates respectively. FIR/BFS
lack a full scoring window; fractions are null. Transpose has 38/62 matched
scored candidates, with 96/158 candidates censored. No paper-accuracy claim.
Controlled migration: one stock trigger, one initiating request, zero future
candidates with cold history; owner-preserving remote trace: zero triggers.
Same ordered FIR input replay repeats byte-for-byte five times.

**Correctness fix within Phase 4:** the same trigger could be reissued after
Triggered Table maintenance. A preserved failing reproducer exposed this;
independent ordered-event retry suppression fixes it without repopulating the
cleared table. All final tests include this regression. Earlier failed build/
development evidence remains preserved.

**Demonstrated:** complete standalone MMAT/MMP learning/candidate rules,
Figure 8, bounded trigger management, explicit trigger provenance, robust arithmetic
and lifecycle, strict causal trace consumption, deterministic diagnostics and
preserved simulator correctness.

**Not demonstrated / assumptions:** no genuine far faults, access-estimation
hardware, PPC, mapping/prefetch admission, actual prefetch completion or paper
performance reproduction. Unknown access estimates stay null; supplied Figure 8
checkpoint count is 28. Signed six-bit strides, saturation, ties, FIFO capacity,
logical maintenance epochs and bounded concurrent-process storage are explicit
assumptions, not hidden hardware claims. The report records IV-B/IV-F width
inconsistencies. Tier-1 architecture remains 64-CU GCN, shared MMU/two TLB levels,
4096-byte pages, GPU-resident initialization and existing network/timings.

**Risks / blockers:** authentic far-fault integration, retained source frames,
permanent migration pinning, CPU first-touch, paper L3/per-GPU GMMUs, proactive
PTE-only prefetch and global timing uncertainty remain. Sparse real L2 streams
limit diagnostic scoring. No scheduler, migration or allocation policy changed.

**Artifacts:** [Phase 4 specification](04-mmp-spec.md),
[raw final results](../../results/libra/p04/validated-final/),
[commands](../../results/libra/p04/validated-final/commands.json),
[unit-test matrix](../../results/libra/p04/unit-test-matrix.csv),
[synthetic summary](../../results/libra/p04/synthetic-summary.csv),
[trace summary](../../results/libra/p04/trace-summary.csv),
[analysis](../../results/libra/p04/analysis.json),
[initial snapshot](../../results/libra/p04/initial.json),
[preservation](../../results/libra/p04/final-validation.json),
[inventory](../../results/libra/p04/artifact-manifest.json).

**Phase 5 recommendation:** standalone access-estimator/PPC work can be reviewed
and authorized next against this validated core. Full timed integration remains
blocked. **REQUEST APPROVAL FOR NEXT PHASE, then STOP. No Phase 5/6 work begins.**

## Historical Phase 3 and Phase 2R status

**Phase:** 3 — read-only authentic tracing implemented and validated in Tier 1.
**Gate: P3 PARTIAL — Trace collection works; far-fault trigger unavailable.**
**At the Phase 3 stop: Phase 4 was NOT AUTHORIZED / NOT STARTED.** No LIBRA predictor,
MMAT, PPC, migration policy or active prefetching was implemented.

**Branch / commit:** `LIBRA` at `b3687632a033ed1e823cc1adde022b6e6600c930`.
No commit, branch switch, dependency upgrade or GRIT merge. Uncommitted Phase 2R
repairs and original evidence remain intact. The current working tree includes
the earlier repairs plus default-off observation hooks, collector/parser, tests,
sample wrapper, scripts, documentation and evidence from Phase 3.

| Phase 3 capability | Result |
| --- | --- |
| Authentic GPU/CU identity | PASS: actual CU source ports and native request-parent IDs; two-CU separate/shared VPN tests; real traces span 4–11 CUs |
| Last-level TLB observation | PASS: actual L2 accepted misses, separate hit/merge events, downstream correlation and exact independent counter checks |
| Genuine paper far fault | BLOCKED: no modeled per-GPU missing-PTE/far-fault service; missing global PTE panics; stock migration trigger is explicitly classified separately |
| Owner-preserving remote mapping / migration | PASS observation: distinct mapping, RDMA demand, migration trigger/start/copy-complete events; no invented far faults or prefetches |
| JSONL / bounded collector | PASS: version 1, strict streaming parser, explicit nulls, source/correlation/order checks, bounded ancestry/record counts and explicit incomplete output |
| Simulator preservation | PASS in controlled scope: same data/state/transactions/completions; exact stable-fixture times/event counts; natural migration/FIR ordering variability retained |
| Repeatability | PASS controlled stable fixtures, five repetitions; FIR per-CU data and L2-miss VPN sequences stable, global order/timestamps vary |
| Regression | PASS: both complete Go suites, original Phase 2/2R assertions and two-/four-GPU FIR verifiers |

**Final evidence:** [Phase 3 report and schema](03-event-schema.md),
[validated runs](../../results/libra/p03/validated-metadata/),
[exact commands](../../results/libra/p03/validated-metadata/commands.json),
[analysis](../../results/libra/p03/analysis.json),
[preservation checks](../../results/libra/p03/final-validation.json),
[artifact inventory](../../results/libra/p03/artifact-manifest.json).
Earlier development cohorts are retained as historical debugging evidence;
only `validated-metadata/` is the final representative-trace cohort.

**Phase 3 changes (paths):**

- Observation only: `akita/mem/vm/mmu/mmu.go`, `akita/mem/vm/tlb/tlb.go`;
  new `akita/mem/vm/observation.go`.
- Collector/parser: `mgpusim/research/libra/trace/collector.go`,
  `mgpusim/research/libra/trace/schema.go`.
- Tests: `mgpusim/research/libra/tracing_test.go`,
  `mgpusim/research/libra/trace/schema_test.go`.
- CLIs: `mgpusim/samples/libra-trace/main.go`,
  `mgpusim/cmd/libra-trace-check/main.go`.
- Scripts: `scripts/libra-phase3.py`, `scripts/libra-phase3-report.py`,
  `scripts/libra-trace-analyze.py`.
- Documentation: `docs/libra/03-event-schema.md`, this STATUS.

**Tests:** `python3 scripts/libra-phase3.py --out <new-directory>` completes
31 commands, all exit 0. These include five controlled runs, parser tests,
five FIR on/off pairs, transpose/BFS on/off pairs, seven strict parser checks,
separate `go test -mod=readonly -count=1 ./...` in Akita and MGPUSim, and original
FIR verifiers. Targeted parser `-race` diagnostics also pass. The deliberate
record-limit run is incomplete and exits nonzero, as required.

**Real traces:** FIR length 1024/two GPUs: 4261 events, four CUs, 13 L2 misses
in each of five complete traces. Matrix Transpose width 128/two GPUs: 5144
events, four CUs, 54 L2 misses. BFS explicit 1024-node graph/one GPU: 86523 events,
eleven CUs, 40 L2 misses. All final traces pass strict parsing, with zero
unattributed events. Genuine far-fault counts are unavailable, not measured zero.

**Fresh timing evidence:** FIR workload ns with tracing off:
12559, 12559, 12559, 12559, 12559; on: 12524, 12535, 12559, 12524, 12559.
FIR hit/merge counts also vary; demand and L2-miss counts remain stable.
Local and remote controlled off/on ends are exactly 1566/2298 ns respectively
across five runs. Original FIR verification passes at workload 12523 ns
(two GPUs) and 15460 ns (four GPUs). Host trace-writing overhead is reported
separately; no timing/scheduling changes were made.

**Remaining limitations / next recommendation:** no authentic far-fault trigger,
CPU first-touch or paper L3; existing shared MMU/two-level TLB, 64-CU GCN GPUs,
4096-byte pages and stock network remain. Source frames are retained, permanent
pinning blocks repeated migration, and eviction/fallback remain absent.
Read-only L2-miss traces can support standalone per-CU learning after approval,
but full Phase 4 entry requires an explicit decision on the unavailable trigger.
Full timed LIBRA integration and paper reproduction remain blocked. **STOP.**

## Preserved Phase 2R summary

**Historical gate: P2R CORE PASS — Tier-1 limitations remain.**
The details below describe Phase 2R, before the approved Phase 3 work above.

**Branch / commit / working tree:** LIBRA at
`b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged; no commit, merge or branch
switch. Four tracked production files and two tracked test files changed;
new repair tests/docs/evidence remain untracked alongside prior Phase 2 files.
Existing local v3 modules and go.mod/go.sum are preserved. Phase 2 evidence and
the original reproducer files are unchanged.

| Repair | Result |
| --- | --- |
| R1 active migration/translation ordering | PASS: stable PID/page barrier, sender backpressure, final flags, multiple waiters and unrelated progress; original stale-data reproducer passes before R2 |
| R2 TLB correlation/control state | PASS: RespondTo matching, legitimate miss survives stale rejection, flush clears pending responses, blocked control ACKs retry |
| R3 allocation failure/bookkeeping | PASS: reserve before publishing, rollback frames/cursors, atomic regular batch capacity failure, remove stale Free entry; regular/buddy tests pass |
| R4 source-frame reclamation | BLOCKED: retention reproduced; safe old-frame reachability barrier not established; no speculative reclaim |
| R5 repeated migration | BLOCKED: permanent pinning preserved; no on-touch policy added |

| Fresh Phase 2 experiment | Result |
| --- | --- |
| A local; B owner-preserving remote | PASS, correct bytes/mappings/completions/traffic |
| C clean migration; D dirty migration | PASS, 64 chunks/4096 bytes, write ACK ordering and correct final page |
| E pending/source replay/original MMU supplemental | PASS; no stale or duplicate completion; independent correlated MMU clients also pass |
| F serialized/concurrent readers | PASS in tested scope |
| G repeated-migration limitation | BLOCKED capability; limitation assertions pass |
| H allocator rollback | PASS core consistency/retry; fallback/eviction and reclamation BLOCKED |
| I demand remote mapping | PASS; proactive PTE-only prefetch NOT IMPLEMENTED |

**Commands / exact results:** From repository root:
`python3 scripts/libra-phase2.py --section all --out results/libra/p02-repair/revalidation`
exits 0. Separately in Akita and MGPUSim,
`go test -mod=readonly -count=1 ./...` both pass (28/21 ok packages respectively).
Five independent repetitions each of focused MMU/TLB, allocator and integrated
contract tests all pass (15 commands). Targeted race diagnostics pass for
MMU/TLB repair units and allocator/H/R4 fixtures. Exact argv/environment/outputs
are saved in revalidation/commands.json, repeat-commands.json and focused-commands.json.

Original 2-/4-GPU FIR correctness passes: workload 12559/15460 ns,
verification 872/871 ns, final 13431/16331 ns. Five original two-GPU FIR
workload repeats: **12534, 12559, 12559, 12524, 12559 ns**; all correct.
A/B final times repeat identically at 18912/28834 ns. Controlled migration
control repeats: **4648, 4648, 4648, 4648, 4648 ns**. Main C still measures
4610 ns; exact determinism is not established. A small map/equal-time probe
observes 8 orders with no lost events; exact FIR timing causality remains unproven.

**Fresh costs:** local first/steady 761/68 ns; remote 1065/370 ns;
incremental remote 302 ns. Controlled migration full-control 4648 ns,
triggering access 3906 ns, PMC-only 590 ns. Diagnostic 4648/302 = 15.3907
accesses, limited to the specified serialized fixture; no authoritative LIBRA
calibration or paper match.

**Changes made:**

- Production: `akita/mem/vm/mmu/mmu.go`, `akita/mem/vm/tlb/tlb.go`,
  `mgpusim/driver/internal/memoryallocator.go`, `mgpusim/driver/internal/devicememstateinterface.go`.
- Existing tests updated: `akita/mem/vm/mmu/mmu_test.go`, `akita/mem/vm/tlb/tlb_test.go`.
- Added tests: `akita/mem/vm/mmu/migration_repair_test.go`,
  `akita/mem/vm/tlb/response_repair_test.go`,
  `mgpusim/driver/internal/allocation_repair_test.go`, `mgpusim/research/libra/repair_test.go`.
- Analysis: `scripts/libra-phase2-repair-report.py`, results-side port-order probe.
- Docs: `docs/libra/02R-memory-repairs.md`, this STATUS.

**Demonstrated:** repaired integrated memory correctness in bounded Tier-1
cases, core capacity rollback for both actual allocator states at 4 KiB,
response correlation/backpressure and preserved FIR application output.
**Not demonstrated:** safe frame reclamation, repeated migration, eviction,
CPU first-touch, arbitrary shared writes, parallel-engine correctness,
ISA-level migration register restoration, complete far-fault/per-CU training
semantics, active prefetching or full LIBRA integration.

**Assumptions / paper deviations:** existing 64-CU GCN GPUs, two TLB levels,
shared MMU, stock network/capacity, 4096-byte pages and GPU-resident initialization.
Tier 2 remains blocked on CPU/UVM, hierarchy, SM/ISA and interconnect/capacity
fidelity, workloads and timed comparator baselines.

**Risks / prerequisites:** one source frame retained per migrated page;
complete remote-holder/PID/frame lifetime information is absent. Pinning remains
necessary pending a reviewed lifecycle/repeated-movement design. OOM is an
explicit panic, with no recovery/eviction protocol. Timing uncertainty persists.

**Artifact paths:** [Phase 2R report](02R-memory-repairs.md),
[new raw results](../../results/libra/p02-repair/),
[analysis](../../results/libra/p02-repair/analysis.json),
[preservation checks](../../results/libra/p02-repair/final-validation.json),
[artifact manifest](../../results/libra/p02-repair/artifact-manifest.json).
Earlier [Phase 2 report](02-memory-validation.md) and its failure evidence are
preserved as the historical before-state.

**Historical recommendation:** Phase 2R recommended bounded read-only Phase 3
instrumentation. That work was subsequently authorized; its current partial
gate and next-step restrictions are recorded at the top of this file.
