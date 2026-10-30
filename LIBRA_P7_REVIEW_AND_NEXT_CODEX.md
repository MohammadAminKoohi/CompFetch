# LIBRA — Phase 7 Independent Audit and Phase 7A Architecture Prerequisite Design

**Execution authorization:** (1) Review, revalidate, and checkpoint P7; (2) perform a bounded, non-invasive **P7A fault/mapping visibility and migration-epoch design audit with failing-first proofs**. **DO NOT** implement active LIBRA, far-fault hardware, per-GPU page tables, unpinning, frame reclamation, PTE prefetching, or start Phase 8. Stop for human approval.

## Mission / known facts

The current branch is `LIBRA`; the reported Phase 5/6 checkpoint is `819781cb005fec69cde931134d7c4480c3a25d46`. P7 changes are uncommitted. The local repository is authoritative. P7 is a **Tier-1 shadow** implementation: native P3 observations -> existing MMP -> estimator/MMAT -> actual predictions -> existing PPC -> nonexecuted audit. Phase 3 remains **PARTIAL**: no paper-equivalent far fault. The real FIR/Transpose/BFS pilot traces have zero stock migration triggers; controlled positive handoffs use labeled synthetic evidence. P7 has no active LIBRA migration or prefetch and no paper speedup.

## 0. Non-negotiable rules

1. Read `LIBRA_CODEX_ROADMAP.md`, `LIBRA.pdf` (especially Section IV and V), `docs/libra/STATUS.md`, all `docs/libra/07-*.md`, `docs/libra/06-replay-contract.md`, `docs/libra/06-integration-readiness.md`, and the P2R/P3/P4/P5 component contracts. Inspect the *actual source*; don't treat report PASS as proof.
2. Confirm actual branch, HEAD, roots and worktrees, `go env`, local `akita` replace, untracked files, staged diff and submodule status. Do not reset, rebase, switch branches, merge GRIT, change dependencies or overwrite older evidence.
3. Preserve every pre-existing test and fixture, especially the P2R stale-translation/TLB/allocator cases, P3 CU-identity and parsing tests, Figure 8, MMP duplicate-trigger maintenance, P5 connection, P6 replay, and P7 S01–S20.
4. Never promote a stock migration trigger, remote mapping, L2 TLB miss, or synthetic signal to a **genuine LIBRA far fault**. Preserve precise provenance and unknowns.
5. No hidden changes to simulated event scheduling, memory placement, migration/pinning, page tables, frame lifetime, modeled latency, network, cache hierarchy, GPU count/ISA, or policy thresholds.
6. No invented performance numbers, false paper-fidelity claims, fabricated measurements or test weakening. Keep separate: actual hardware-model observations, synthetic test inputs, logical counterfactuals, and timed execution.
7. **Do not start P7A until P7 evidence review is completed. Do not start P8.**

## A. Revalidate P7 before making a checkpoint

### A1. Structural review

- Inspect the new and modified production paths: `mgpusim/research/libra/trace/{collector,schema}.go`, `mmp/traceadapter/adapter.go`, `pipeline/pipeline.go`, `shadow/live.go`, `replay/{shadow,shadow_files,config}.go`, and `samples/libra-trace/{main,roi}.go`.
- Confirm there is **one** real MMP/estimator/PPC per shadow session; no duplicate policy implementation; original `Prediction` object and access-estimate provenance travel unchanged into PPC.
- Confirm authentic GPU/CU/PID/VA/VPN/root/downstream request identity and process incarnation are preserved, including MSHR coalescing and simultaneous same-time events. Check that observed accesses do not include synthetic predictions or future events.
- Inspect stream callback under collector lock: reentrancy/deadlock risk, serial-engine-only preconditions, writing failures, bounded output, callback cancellation and whether the observation can influence simulated scheduling. Document risks; don't change scheduler.
- Confirm baseline OFF allocates no shadow instance; native-observed does not substitute synthetic triggers; native unknowns remain null; no policy action is executed and no physical memory ownership changes on PPC proposal.
- Inspect lifecycle: duplicate triggers across maintenance, timeout/resume, stale outcomes, reset/ PID reuse, owner epochs, frame generation where exposed, monitor generation and no double count.
- Confirm capture/replay parity compares full audit **and** separately checks physical transactions; identical live/replay implementation alone is not independent proof of correctness.

### A2. Run P7 evidence verification

Using the repo's existing Go setup and readonly, uncached resolution, run from the appropriate module roots:

```bash
cd akita && go test -mod=readonly -count=1 ./...
cd ../mgpusim && go test -mod=readonly -count=1 ./...
go test -mod=readonly -count=1 -run '^TestP7' ./research/libra ./research/libra/replay
# use exact commands in the authoritative P7 commands.json for targeted race/fault/allocator/FIR
```

Run the existing `scripts/libra-phase7.py` with a *new output directory* and then `scripts/libra-phase7-report.py` against that same cohort. Never replace the historical cohort. Verify S01–S20 individually; raw exit codes and expected negative-test failures; 38 full live/replay parity cases and 125 independent physical-counter comparisons or explain any changed counts. Repeat deterministic control 5 times across OFF, trace and shadow; verify data, owner, requests, RDMA/PMC traffic, engine events and simulated time. Repeat FIR/migration timing with raw per-run values and ROI/verification boundaries: label observational variance, no speedup claims. Rerun genuine stock migration positive control S06, plus native FIR/MT/BFS zero-trigger paths, and explicitly verify no paper-equivalent far fault is asserted. Reconfirm all key earlier phase tests.

If the P7 runner cannot be reproduced, source/evidence hash differs, full suites fail, invariants fail, or capture is incomplete, **do not create the P7 PASS checkpoint**. Record an evidence-based failure with an exact reproducer. Repair only minor P7-scoped errors with failing-first tests; any change to MMU/migration/scheduler needs separate authorization.

### A3. Create a small, shareable evidence bundle

The full archive is hundreds of MB and not needed for review. Generate `results/libra/p07-review/` with:

- `git-status.txt`, `git-diff-stat.txt`, `p7-source.patch` (reviewed P7 code only), `git-log.txt`, relevant root and local `akita` dependency revision.
- `commands.json` (exact commands/environment/expected vs actual exits), two full-suite concise logs with real failures preserved, targeted regressions, S01–S20 matrix, test counts, FIR verification, raw repeated timing summary.
- Parity summary and independent physical counter reconciliation, capture/manifest hashes and source-inventory.
- One **small, complete**, controlled native capture (trace/frames/audit/config/physical state) plus one controlled positive *synthetic-labeled* decision; do not include the entire 86k-record BFS trace or giant zip.
- The Phase 7 docs and an audit README explaining how to reproduce/check every included artifact.

Create a deterministic `p07-review.zip` of the above, aiming <20MB. Exclude secrets, credentials, absolute private paths if not necessary, downloaded dependencies, compiled binaries, `node_modules`, caches and huge benchmark inputs. Preserve identities/units/causal linkage. The bundle should be usable for independent code/evidence audit without copying the whole repository.

### A4. Commit P7 if and only if its gate remains PASS

Audit status, staging and individual files carefully; stage **only** approved P7 source/tests/scripts/docs and small needed metadata. Do not inadvertently commit large/generated evidence, private data or unrelated work. If there is a single root repo with local Akita sources, verify all referenced changes are in that repo; otherwise record each repository's revision. Create ONE descriptive checkpoint commit, e.g. `LIBRA: validated Tier-1 live shadow connection (P7)`, record SHA, tree status and manifest. Do not claim code was committed if the commit fails. Keep historical P3 PARTIAL, P4/P5/P6 gates intact.

## B. P7A: Fault/mapping visibility and migration-epoch design — **no implementation of architecture**

**Goal:** Answer precisely how the existing shared MMU/page table would need to change to expose a genuine, GPU-local far-fault condition, maintain correct page/TLB visibility, and coordinate future mapping and migration actions without reintroducing P2R stale-translation or frame-lifetime bugs. This is an architectural *contract, failing-first test plan and bounded reproducer* only.

### B1. Source-guided audit

Inspect, verify real functions/paths and document event order and state ownership in:

- `akita/mem/vm/{mmu,pagetable,protocol,observation}.go`, TLB and address translator, translation request/response IDs and existing P2R repairs.
- `mgpusim/samples/runner/{timingplatform,r9nanobuilder,shaderarray}.go`, per-GPU L2 TLB wiring and shared MMU.
- `mgpusim/driver/{driver,internal/memoryallocator,internal/device,internal/devicememstateinterface}.go`, including page ownership, pinning, destination reservation, mapping update and capacity failure.
- CP, PMC, RDMA, flush/invalidation/restart/ack protocols and current source-frame lifetime.
- P7 observer/identity, P6 replay, P5 PPC decision/resolution APIs; don't duplicate these components.

### B2. Define shared types/state contracts on paper first

Specify page identity `(PID, process incarnation, aligned VPN)`; requesting `(GPU, CU, root request ID)`; owner GPU; **GPU-local translation visibility**; physical source frame token and destination reserved frame; mapping generation, migration epoch, page permission/dirty state; source/target translation holders; and status of pending faults, in-flight remote accesses, copy writes, TLB/cache invalidations, quiescence and restarts.

Provide a candidate state machine with transitions and invariants for: global-unallocated; allocated and locally visible; allocated but not visible on requester; remote-map requested; remote-visible; migration pending; flushing/draining; copying; committed; aborted. Distinguish a local TLB miss, local PTE absence, global page allocation absence, remote translation, real far fault, and page migration. Avoid assuming every TLB miss is a far fault. State how existing P3/P7 callbacks should expose a **new authentic event**, but do not emit such an event now.

Specify which component owns each state and exactly when owner/translation visibility is allowed to change, when requester may resume, and what survives cancellation or process reset. All actions must use the existing stable prediction/request ID and PPC decision ID with epochs; never use `(VPN)` alone as the identity.

### B3. Failing-first architecture tests / proof matrix

Design controlled microbenchmarks and add **only minimal tests** if they can be implemented without changing production semantics. Demonstrate current limitations reproducibly. Expected-to-fail future-feature tests must be opt-in/quarantined (`-tags=libra_arch_experimental` or a clearly separate test harness) so they do not turn the ordinary suites red; still save raw failing output and clearly label **NOT IMPLEMENTED**, not PASS/SKIP falsely. Existing correctness tests must continue passing.

At least the following 18 cases must be specified (implement executable ones in the existing harness where safe):

1. Owner GPU local TLB miss with valid local mapping => **not** a far fault.
2. Requesting GPU missing local visibility while page exists globally => **genuine fault candidate**; distinguish from ordinary miss.
3. Globally unallocated page => page allocation failure/initial placement, not automatically another GPU's remote page.
4. Genuine fault with coalesced same-page, different-CU requests => one service plus all correct completions.
5. Same PID/VPN on different GPU local visibility state => no false shared visibility.
6. Two processes reusing same VPN and a reset => no old translations/events leak.
7. Remote PTE mapping without page data movement; owner unchanged; later actual remote demand succeeds.
8. Proactive PTE-only request submitted **before demand**; expect NOT IMPLEMENTED now, define eventual timed ACK and race handling.
9. Demand arrives before proactive PTE ACK; no duplicate or stale response.
10. Owner migration begins while a requester has a remote mapping; stale holder invalidation necessary before old frame reclamation.
11. Delayed third-GPU request to old physical frame during migration; prevent early source-frame reuse.
12. Dirty source writes and cache/translation invalidation before copy completion; destination not visible prematurely.
13. Double migration GPU1 -> GPU2 -> GPU1 -> GPU2; currently BLOCKED by pinning; do NOT unpin.
14. Destination OOM during reservation/copy; source and mappings remain valid, exact rollback.
15. Failed or canceled migration with pending far-fault waiters; exactly-once completion/failure semantics.
16. Duplicate/stale epoch IDs, delayed ACKs and races at equal simulated timestamps; ignore stale outcomes without deadlocking.
17. Physical frame conservation and source-frame retirement only once quiescent; no Free(VA) after VA remap.
18. Disabled new capability: current Tier-1 baseline P2R/P3-P7 tests and physical/cycle behavior remain unchanged.

For each case, provide initial state, exact event/admission order, expected state transitions, checkable assertions (bytes/owner/PA/PTE/TLB/traffic/events/timing/requests), current observed result, blocking source location and which future change is needed. A future test without a runnable implementation should not be labeled passing.

### B4. Decide what to implement next, not everything at once

Produce a dependency graph and rank separately:

- P0: page/holder/mapping generation and authentic local visibility + far-fault contract.
- P0: migration epoch/source-frame reachability, safe reclaim and repeated-migration rearming (must be designed together).
- P0: typed PTE-only proactive mapping command/ACK/failure and eventual physical action endpoint.
- P1: owner/frame-aware completed-local access counters, threshold events and monitored-page lifecycle.
- P1: capacity/reservation/rollback and optional CPU backing/first-touch.
- P1: timing causal/repeatability study.
- P2: paper-accurate L3/per-GPU GMMUs/NVLink/GPU profile; matched 23 workloads; timed GRIT/Forest and reporting.

State the **smallest single implementation task after P7A**. Recommend the local PTE visibility/far-fault contract first, unless evidence proves migration lifetime must precede it. Cite exact files and tests. Keep the existing shared-MMU baseline as OFF/default while future support is built incrementally. Do not tune to paper's 200-access threshold, 81.8% accuracy or 30% speedup.

## C. Deliverables / exit criteria

Create:

- `docs/libra/07A-phase7-independent-review.md`: what was actually inspected/executed, full source/status and evidence review, P7 verdict, any deviations; explicit code-review limitations.
- `docs/libra/07A-fault-visibility-contract.md`: diagrams, type/state/epoch contracts, invariants, hooks and API proposals (not implemented).
- `docs/libra/07A-architecture-test-matrix.md`: all 18 cases, executed vs prospective, exact reproducible commands and evidence.
- `docs/libra/07A-implementation-order.md`: dependency graph, blockers, smallest next patch, test gates, paper-fidelity implications.
- `results/libra/p07-review/`: revalidation logs, artifact manifest, `p07-review.zip` (small); `results/libra/p07a/`: audit, tests and reproducible observations.
- Update `docs/libra/STATUS.md` with separate **P7 revalidation** and **P7A design-audit** gates; DO NOT rewrite P3 PARTIAL.

**P7-Audit PASS** requires exact fresh validation, full regressions, physical/algorithm parity, verified no shadow memory action, reviewed checkpoint and small review bundle. If P7 evidence cannot be reproduced, P7-Audit FAIL/PARTIAL; do not commit purported PASS.

**P7A-DESIGN PASS** requires every fault/mapping/lifetime interface and all 18 scenarios specified with evidence or explicitly NOT IMPLEMENTED/BLOCKED, no unapproved memory-protocol change, tests for all runnable existing behavior, full baseline suite PASS, and a reviewable smallest-next-implementation proposal. It **does not imply P3 PASS, active P8 readiness or paper-reproduction readiness**.

Final response: branch, HEAD pre/post checkpoint, exact files/commands/outcomes, original S01-S20 and new cases, PASS/PARTIAL/BLOCKED, evidence bundle size/path, verified source IDs, remaining risks, and proposed next **single** task. **STOP.** Do not commence far-fault implementation, proactive mapping, source reclamation, unpinning or Phase 8 automatically.
