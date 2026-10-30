# LIBRA / MGPUSim v3 — Phase 7 Codex execution contract

**Approval scope:** (A) reviewed Phase-6 checkpoint; (B) **limited Tier-1 live, read-only shadow integration**. **Not approved:** live prefetching, page moves, new fault hardware, unpinning, source-frame reclamation, physical/PTE changes, scheduler edits, topology changes, GRIT merging, or Phases 8–11. Follow the root `LIBRA_CODEX_ROADMAP.md` and the stricter requirements here when they add safeguards. If a requirement conflicts with repository reality, preserve behavior, document the conflict with source evidence, and fail/stop the affected gate. Do not quietly substitute a simplified implementation.

## 0. Exact starting point and scientific scope

The supplied Phase-6 report declares **P6 PASS for offline shadow replay**. Do not infer a timed-LIBRA PASS from that statement. Expected branch: `LIBRA`; reported starting HEAD: `a7a0f860456d52b082a8dec9c9cf44015512eb30`, **with uncommitted Phase-5 and Phase-6 work**. Confirm actual state yourself; the reported SHA is not a substitute for inspection. The source snapshot from the user does not include `.git` directories, so source inspection cannot establish which repository/repositories own the files or whether all changes are committed.

Known, verified-in-reports components:

- P2/P2R: bounded clean/dirty single migration, owner-preserving remote access, MMU translation-visibility and TLB response repairs, atomic allocation rollback. **Not verified:** safe source-frame reclamation, repeated migration (permanent pinning), eviction/oversubscription.
- P3 **PARTIAL**: authentic GPU/CU attribution, strict trace schema and parser, true final-level **L2** TLB misses, stock `migration_trigger` and migration lifecycle observation. No genuine paper-equivalent far fault; no hardware access-counter interrupt. Phase-3 `trace.Attach` requires the serial engine and 4096-byte pages.
- P4 PASS: original MMAT/MMP with Figure-8 exact candidate set `a3/a4/a6` for trigger `a2`, per-GPU/CU/PID state, Triggered Table and deterministic learning.
- P5 PASS: threshold/proxy **standalone** access estimator and actual prediction → PPC handoff, logical proposal/outcome state machine, owner/capacity/cost evidence with explicit unknowns.
- P6 PASS: strict P3 parser → `mmp/traceadapter` → actual MMP → `pipeline.Connection` → actual PPC → **logical** decisions/explicit counterfactual outcomes. Real recorded FIR/MT/BFS traces have **zero stock migration triggers**; observed-only runs often defer. Synthetic/assumed-trigger experiments are labeled separately. No timed GPU speedup or page-prefetch coverage has been measured.

**Phase-7 objective:** execute the *same already-tested MMP→estimator→PPC logic* **during a live timing-simulator run**, purely as an observer, while the original driver/MMU handles all demand requests and migrations without LIBRA intervention. Compare the shadow decisions against a replay of the **exact same captured event stream and evidence**. No claims of true paper far faults or actual prefetch completion.

## A. Mandatory CHECKPOINT before modifying Phase-7 code

1. Read completely: `LIBRA_CODEX_ROADMAP.md` (§Phase 7, Phase 8 gates), `LIBRA_PHASE6_CODEX_INSTRUCTIONS.md`, `docs/libra/STATUS.md`, `docs/libra/03-event-schema.md`, `docs/libra/04-mmp-spec.md`, `docs/libra/05-component-contract.md`, `docs/libra/05-ppc-spec.md`, `docs/libra/06-replay-contract.md`, `docs/libra/06-offline-analysis.md`, and especially **`docs/libra/06-integration-readiness.md` items 1–12**, plus the LIBRA paper Sections IV–VI.
2. Determine actual git ownership: from project root, `akita/`, and `mgpusim/`, check `git rev-parse --show-toplevel`, branch, `git status --short --untracked-files=all`, `git diff --stat`, ignored assets, and whether `akita`/`mgpusim` are directories, independent repos, submodules or sibling repositories. Confirm `go.mod` points to the intended local Akita. Do **not** switch branch, reset, stash, merge, or alter dependencies.
3. Confirm the final Phase-6 evidence cohort is `results/libra/p06/validated-authoritative/`, **not** an earlier development cohort. Validate its manifest and verification script, where usable. Verify both existing full Go suites, Figure-8 unit test, P2R stale-translation and allocator reproducers, P3 tracing checks, P5 connection cases, P6 cases, and 2-/4-GPU FIR output verification. Stop and report if any prerequisite regresses.
4. Inventory expected code/docs versus outputs, PDFs, ZIPs, caches, large traces and logs. Do not stage or commit raw `.zip`, licensed paper PDF, huge generated logs, cache binaries, or unrelated data merely because they exist. Keep command/config/checksum evidence available; if raw evidence is not committed, retain it in a stable local location and preserve hash manifests, and explain its long-term retention strategy.
5. **Create one clean reviewed checkpoint of validated P5+P6 work before Phase 7.** User approval in this file explicitly covers a checkpoint commit of the intended source, tests, scripts, documentation, and appropriately small metadata. Stage files selectively (not `git add -A` blindly), inspect `git diff --cached --stat` and `git diff --cached --check`, run final tests, and commit with a descriptive message such as `libra: checkpoint validated standalone pipeline and replay`. If different Git roots own Akita and MGPUSim, make coherent commits in the existing authorized branches as necessary and record every commit SHA/dependency relation. **Do not commit in a detached, protected, or unknown branch**; stop and request clarification if repository ownership is ambiguous. If the checkpoint cannot be created safely, **STOP before P7** and report what is uncommitted and why. Do not silently leave P7 atop an unreviewed dirty tree. Do not force-push or tag without approval.
6. Record a signed-off checkpoint document (file paths, commits, tests, intended untracked/ignored files, git status), e.g., `docs/libra/06-checkpoint.md`; preserve Phase-6 raw evidence without modifying it. A separate Phase-7 commit is **not** authorized by default; stop after Phase 7 and allow review.

## B. Pre-implementation interface audit (must be written BEFORE new code)

Create `docs/libra/07-shadow-contract.md` initially as a design document. For **each edge** below record: real producer and consumer file/function/type; identifiers; event time and causal order; ownership of mutable state; nullable fields and provenance; duplicate/merge handling; errors/backpressure; process reset; and the planned invariant/assertion. Do not implement the bridge until the audit is adequate.

```text
Live CU demand and translation event
       │ authentic source GPU/CU/PID and parent request IDs
       ▼
Existing P3 observation hook(s) → validated, ordered live event adapter
       │ real data L2 miss = learning ONLY
       │ stock migration_trigger = explicitly labeled Tier-1 proxy trigger ONLY
       │ demand/local/owner events = explicitly classified evidence (not HW counters)
       ▼
ONE existing P4 MMP instance, keyed by GPU/CU/PID
       │ causal monitor acquisition and gen-tagged estimator samples
       ▼
ONE existing P5 pipeline.Connection + estimator
       │ original `mmp.Prediction` object, not reconstructed candidate list
       ▼
ONE existing P5 PPC with actual causally observed owner/capacity/cost provenance
       │ logical decision only; pending, deferral, idempotency, maintenance
       ▼
Shadow decision/audit sink  (NO real action / NO feedback to MMU/driver)
       │
       └── compare against existing P6 replay over the exact captured live stream
```

Verify the following actual APIs in the checkout rather than guessing their signatures: `mgpusim/research/libra/trace/collector.go:Attach`, Akita `mem/vm/observation.go` hooks (`HookTLBMiss`, `HookTLBMerge`, `HookMigrationTrigger`, etc.), `pipeline.New`, `Connection.Learn`, `Connection.Observe`, `Connection.Trigger`, `Connection.Handoff`, `Connection.Owner`, `Connection.Capacity`, `Connection.Maintenance`, `Connection.ResetProcess`, `Connection.Outcome`, `mmp/traceadapter`, `replay.Run`, and the `ppc.Decision` lifecycle. The Phase-6 offline `TraceFileWithOptions` *is not a live simulator hook*. Calling it after the kernel exits is still **offline replay, not P7 integration**.

Design the minimum live adapter reusing those types. **No second MMP, second estimator, second PPC, or separate PPC decision algorithm.** No simulator mutation from a shadow listener. The adapter should have a small bounded in-process event queue or direct synchronous handoff consistent with the serial engine, and a bounded audit sink. The existing P3 observation layer is synchronous; do not block or re-enter simulator component locks in unsafe ways. Never issue simulator events from an observation callback. Do not let a writer failure, queue overflow or invalid identity quietly produce a 'successful' partial trace; fail closed in the validation harness and label `INCOMPLETE`, while keeping simulator page behavior unmodified.

### Required identity and causality

- Page key `(PID,VPN)`; learning key `(GPU,CU,PID)`; process incarnation/generation must distinguish PID reuse and reset.
- Source GPU IDs start at 1; CPU bookkeeping 0 is **not** a simulated GPU request source.
- Carry original L2 request ID, parent/root request ID, merge identity, source CU, simulated timestamp, and event sequence. An MSHR merge must not become a fake downstream miss or trigger.
- Distinguish full virtual address versus page-aligned VPN; enforce 4096-byte page and actual runtime configuration. Include the correct address space if PIDs can overlap.
- A TLB hit is not a last-level miss. Instruction/data (vector/scalar) selection must follow the P4–P6 filter contract. Default training uses appropriate **data** L2 misses only.
- An actual demand-send is not a successful local hardware access-counter increment. Use only owner-verified, causally sampled, explicitly `tier1_local_demand_proxy` evidence; permit disabling the proxy. No prediction or prefetch candidate may create its own access evidence.
- Source owner/capacity must come from a safe, non-mutating snapshot captured **at the event time** (or remain unknown), not from the final page table or a lookahead. A GPU-owned page cannot be assumed CPU-owned solely because a GPU first requested it.
- Costs require explicit same-unit provenance, with measured fixture values only when justified; do not silently inject 370/4648 ns globally, or use analytical counterfactual costs as real service time.
- A proposal is not a completed migration or PTE mapping. **Never call** `Connection.Outcome(success)` merely because PPC proposed an action. Log the unexecuted intent and leave PPC/page owner truthful; if the policy needs a resolution, use a special explicit nonexecuted/timeout policy that neither asserts a successful operation nor mutates simulator state. Document how deferrals/pending entries are bounded.
- Maintain correct order for learning, monitor acquisition, local evidence, threshold draining, trigger, PPC, and maintenance. Never learn from future entries. Equal timestamps preserve actual observed serial event order.
- Process reset, new workload, device reset and table maintenance must not bleed monitor counts, triggered-table dedup, old owner evidence or stale pending decisions into subsequent lifetimes. Explicit generation-tagged, bounded state and idempotent reset/clear.

## C. Modes — essential scientific separation

Implement three mutually identifiable (or clearly combinable, nonconfusable) modes with fixed, logged effective config and evidence provenance:

1. **OFF** (default): no P7 pipeline/hook overhead or behavior; original baseline untouched.
2. **NATIVE-OBSERVED SHADOW:** live authentic L2 misses for learning, existing **stock migration-trigger** as a labeled Tier-1 proxy if encountered, owner/remote evidence only if causally available, and estimator default unknown. With the current P3 FIR/MT/BFS pilot traces, **zero native triggers and zero PPC requests may be correct**. Report `INSUFFICIENT_TRIGGER_EVIDENCE`, not a pass for native triggering or a zero-accuracy result.
3. **CONTROLLED-SHADOW DIAGNOSTIC:** same real live learning, but deliberately injected *logical* trigger calls at a defined causal observation point (e.g. synthetic-first-selected-miss), **without adding a fabricated P3 record or a simulator fault**. Label every synthetic trigger and all proxy/fixture inputs. This tests the live MMP→PPC connection and is **not** paper-equivalent or a real-fault result. Optionally also run a real stock-triggering P2 microfixture to test that native stock hook routes correctly.

These must be separate in output, filenames, summary tables, and final claim. An observed-only run containing only deferrals is honest. It is not evidence of a broken MMP, and synthetic-triggered proposals do not demonstrate real prefetch execution.

## D. Implementation tasks in exact dependency order

**D1 — Platform/runner wiring.** Identify the minimally invasive existing timing-platform runner or sample hook. Add opt-in config/flags selected using actual v3 flag conventions, preferably `--libra-shadow` and explicit mode/evidence options. Attach after platform components exist but before the serial engine begins. No side effects when disabled; no new GPU event types or time charges. Keep a small focused sample command for two GPUs, not a broad runner rewrite.

**D2 — Live event adapter.** Reuse original P3 collector schema/observation IDs and P4 `mmp.Event`/`FaultTrigger`. Explicitly show how the live callback differs from parsing a finished file. Honor L2 miss vs merge vs stock migration trigger semantics, demand selection and ancestor relationships. Verify correctly ordered and bounded delivery. Do not generate synthetic hardware events.

**D3 — Runtime ownership/evidence.** Integrate safe read-only page ownership snapshots and verified process identity; optional local-access proxy feeding the **existing** estimator and MMAT. Retain `unknown` explicitly. If accurate snapshots require a potentially unsafe lock or driver change, do not do it; mark `UNKNOWN_EVIDENCE` and use isolated controlled setup for positive cross-GPU test. Keep observed ownership and PPC hypothetical state separate.

**D4 — Complete existing pipeline.** One `pipeline.Connection` and original predictor, estimator and PPC. Forward the original prediction (trigger-page plus future entries, exact count and provenance) into PPC. Log one audit record for each causal stage, PPC proposal, defer reason, duplicate, lifecycle action, and state reset. No `Migrate`, PMC, PTE/driver mapping, reservation or fake success call. Never alter actual page location or GPU memory. Enforce bounded queue, CPU work and memory; runtime host overhead measured separately from simulated time, no artificial zero-cost claims.

**D5 — Same-stream replay parity.** Persist the authentic live P3 event stream or an equivalent fully specified causal event envelope along with *all* shadow auxiliary evidence (owner/capacity/cost/proxy/maintenance/synthetic trigger operations and their causal sequence). Feed the exact captured stream back into the **existing P6 replay/pipeline** using the same effective parameters. Assert equality of MMP learning states/monitor generations, initiating and future VPNs, estimated counts including nulls, triggered-table suppression, PPC decisions/defer reasons, logical owner history (no executed outcomes), and audit-cause identities. Compare state and event semantics rather than timestamps from different fresh FIR runs. If a live event lacks enough metadata to replay, report the missing contract and repair only the bounded adapter—not by inventing values. If pure replay lacks a compatible sidecar for live events, add the smallest strict adapter to P6; preserve archived P6 results and its default behavior.

**D6 — Validation/report.** No raw artifact overwrite. Make Phase-7 output dirs clean, manifests hashed, and trace-completeness status explicit. Report conditional results honestly.

## E. Mandatory validation matrix — demonstrate before P7 passes

For each test, write: exact command/config/inputs; expected vs actual request/event counts; identifiers and timing; functional output; owner/PA/data before and after; audit; PASS/FAIL/BLOCKED; and raw evidence location. Create small, deterministic Go microfixtures and run representative real workloads. The following scenarios are **all mandatory** (BLOCKED is an acceptable documented *capability* result but prevents the relevant full gate):

| ID | Required test | Required assertion |
|---|---|---|
| S01 | OFF startup/short microbenchmark | Zero shadow callbacks/decisions; no added physical actions; identical deterministic baseline output/state and event counts. |
| S02 | Real last-level data L2 miss | One authentic per-CU learning step; source IDs, time, VPN, parent correlation correct. |
| S03 | L1 miss/L2 hit, true L2 miss, MSHR merge | Hits/merges do not become independent downstream L2 misses. |
| S04 | Two CUs same VPN, two GPUs | No lost origin; per-GPU/CU/PID predictor isolation; correct Triggered Table dedup. |
| S05 | Controlled stride(+1, +16, -4) on live virtual page stream | MMP candidate/way/stride outputs equal standalone unit-golden/ordered-input outputs. |
| S06 | Stock migration-trigger fixture | If supported, hook reaches tagged proxy trigger once with real IDs; if no trigger, report truthful zero and add isolated supported trigger fixture. |
| S07 | Synthetic trigger diagnostic | Live hook learns, synthetic logical trigger creates actual P4 Prediction→P5 PPC handoff; no synthetic P3 far fault or physical action. |
| S08 | Unknown evidence | PPC explicitly defers; unknown never becomes zero, CPU owner, or fabricated destination. |
| S09 | Known local proxy/threshold and monitor generation | Only admitted owner-verified accesses update estimator/MMAT; correct residual, replacement, process generation and candidates' counts. |
| S10 | Cost-aware shared-page four/two GPU fixture | Same real `Prediction` object and labeled ownership/cost evidence enter PPC; Eq2, tie policy, destination/defer are correct. |
| S11 | Trigger dedup, pending/timeout/retry, maintenance | No extra triggers or memory actions; logical pending bounded; no fake success or owner change; late IDs rejected. |
| S12 | Process reset, PID reuse, two work kernels | No cross-lifetime leakage of MMAT, estimator, PPC, owners, counter evidence or trigger entries. |
| S13 | Single dirty page migration using **baseline** protocol while shadow ON | Actual driver migration/data and translation remain correct; no new migration issued by shadow. |
| S14 | Remote owner-preserving reads, two/four GPUs | Same bytes/owner/PA/remote demand traffic as OFF; shadow actions remain intentions only. |
| S15 | Live→exact-capture→existing-P6 parity | Matching learning, monitor updates, prediction VPNs/counts/provenance, PPC decisions, suppressed duplicates, audit ordering on one captured stream. |
| S16 | Buffer/error/limit/cancel | Explicit INCOMPLETE/failure with preserved evidence; no dropped records advertised as complete; no simulation deadlock or altered physical state. |
| S17 | Tracing ON/OFF, shadow ON/OFF separate controls | Distinguish P3 trace overhead from shadow overhead; baseline functional/counter invariants preserved for deterministic fixtures. |
| S18 | Real FIR/Matrix Transpose/BFS small workloads | Correct output; authenticated source IDs and native trigger counts; explicit `INSUFFICIENT_TRIGGER_EVIDENCE` where appropriate; no GPU speedup/coverage claims. |
| S19 | Timing repeatability | At least 5 deterministic fixture repeats; 5 FIR OFF vs trace-only vs shadow repetitions; raw ROI/time and host wall-time retained, no forced equal timestamps or scheduler edits. |
| S20 | Regression + race focused | Full Akita and MGPUSim `go test -mod=readonly -count=1 ./...`; P2R original reproducers; P3 strict parser; P4 Figure8 and maintenance dedup; P5 all connection tests; P6 all 16 scenarios; existing 2-/4-GPU FIR verifiers; focused repeat/race where safe. |

For checks involving branch-wide test counts, report actual suite results, do not blindly reuse historic counts. A separate positive controlled test must show *actual MMP candidates with counts* reach *actual PPC* while the live simulator is running, even if production real workloads contain no triggers; label its synthetic evidence. Tests must also establish the **negative** path (no proposals/unknown/defer) and the OFF path.

## F. Timing neutrality, observational integrity, measurement

- Record simulation time at **exact hook invocation**; `wall-clock` file I/O or Go CPU overhead must never be charged as modeled GPU service. Test host overhead separately.
- Compare OFF vs `trace_only` vs `shadow` with **same benchmark, input, GPU count, capacity, command submission and measurement ROI**. For stable microbenchmarks require same functional output, page/PA ownership, demand/PMC/RDMA bytes, translation completions and migration counts. If simulated time differs in a deterministic microbenchmark, investigate; do not declare neutrality.
- FIR already exhibits event-order/sim-time variability even when launch time matches; preserve every observed run, first divergence if feasible, means/ranges and confidence/uncertainty rather than forcing equality or claiming shadow caused or fixed nondeterminism. Avoid statistical significance claims from 5 runs alone.
- Collect at least `sim start, kernel end, verification-copy interval, final sim time` separately. Do not compare a kernel-only region against total time including output verification.
- Shadow decisions do not establish predicted page timeliness, prefetch accuracy/coverage, migration benefit, or performance speedup. Show denominators and evidence provenance when reporting any offline diagnostics.

## G. Gate / required outputs

Produce at minimum:

- `docs/libra/06-checkpoint.md` — exact repository and commit graph, staged inventory exclusions, final full regression commands and SHAs.
- `docs/libra/07-shadow-contract.md` — initial (pre-code) design plus final audited interfaces, order, identity, provenance, lifecycle, bounds and known gaps.
- `docs/libra/07-shadow-integration.md` — production source changes, each S01–S20 PASS/FAIL/BLOCKED with raw commands, same-stream replay parity tables, OFF/trace_only/shadow comparisons, detailed timing, and precise discussion of why no full native far-fault triggering exists.
- `docs/libra/07-architecture-action-plan.md` — actionable *future* dependencies and gates for genuine far faults, counters, remote PTE service, safe repeated migration/reclamation, CPU/DRAM, per-GPU GMMUs/3-level TLB and network, baselines/benchmarks; source paths, smallest safe implementation, functional tests, which may be worked in parallel. Do not implement these in P7.
- Updated `docs/libra/STATUS.md`, with historical `P3 PARTIAL`, `P4/P5/P6 PASS` unmodified.
- `results/libra/p07/` bounded tests, commands with exit codes, effective configs, baseline/control run metadata and sha256, JSONL/CSV audits, parity comparisons, artifact manifest. Mark earlier development runs as historical, and explicitly name one authoritative final cohort.

Possible code directory: `mgpusim/research/libra/live/` or `shadow/` with a thin runner/flags under `mgpusim/samples/` or project-appropriate package. **This is a suggestion, not an instruction to duplicate the existing `pipeline`, `trace`, `mmp`, `estimator`, `ppc` or `replay` implementations.** Avoid broad refactors. Add focused tests before integrating into larger benchmarks.

**Gate labels:**

- `P7 TIER1 SHADOW PASS`: authentic live last-level learning, fully connected live MMP→estimator→PPC handoff and tagged test/proxy triggers, same-stream P6 parity, no physical effects, baselines/functional regressions pass. Clearly state `P3 PARTIAL`, no real paper far fault/counter, no timed active LIBRA.
- `P7 PARTIAL/BLOCKED`: missing source IDs/event correlations, live prediction path not executed, unreliable live↔replay parity, audit incomplete, or unknown/unsafe source hooks. Do not claim PASS based only on replaying a trace after the simulator ends.
- `P7 FAIL`: simulator correctness/ownership/data changes, extra MMU/driver action, stale translation, lost request, nonzero shadow-issued data movement, or broken regressions.

**STOP after P7.** Do not start the architecture-enablement plan, Phase 8, paper 23-benchmark suite, GRIT timing port or active LIBRA. Do not overwrite Phase 6 evidence. Do not commit Phase-7 changes unless explicitly approved. Report exact checkpoint SHAs, P7 files, test outcomes, actual live hook-to-PPC evidence, causal parity result, timing neutrality limitations, and prioritized next enabling task.

## H. Architectural follow-up — to schedule AFTER reviewing P7

Do not re-label Phase 3 to PASS without real architectural evidence. Phase 3's collector/parser was validated, but its paper-equivalent **far-fault requirement remains blocked** by the shared page-table design. If an authentic per-GPU local-visibility/fault model is later implemented, write a **P3-fidelity extension** with failing-first tests, genuine fault emission, owner-preserving mapping vs actual migration, per-CU request correlation, process isolation and zero fabricated fault events; then rerun P3→P4→P5→P6→P7 parity. Do not rewrite historical phase reports.

The next separate architectural tasks, in approximate dependency order:

1. **Fault/mapping visibility contract**: per-GPU local translation state, distinguish remote demand mapping versus genuine missing-local translation, queued/coalesced waiters, source IDs and real service completion. Carefully coordinate with proactive PTE mapping.
2. **Lifetime/ownership migration repair**: old physical-frame token and quiescence barrier; invalidation ACKs; dirty write drains; PMC data copy completion; source-frame reclamation, bounded capacity/failure rollback; **only then** safe unpin/repeated movement, ping-pong and shared-page tests. Do not just flip the pin bit.
3. **Proactive PTE-only mapping executor**: actual timed request/queue/ACK, no owner/data move, later remote demand, races with concurrent demand/migration and stale epochs.
4. **Authentic local-page access evidence**: define exactly where a completed local service increments counters, and only subsequently model threshold interrupts/ring buffer/latency, with overflow/generation tests.
5. **CPU resident first-touch** plus memory/copy endpoint and possible eviction; genuine far fault vs previously allocated host page distinguished.
6. **Paper fidelity**: actual 3-level TLB/per-GPU GMMUs, effective link throughput/latency/contended bandwidth, SM/GCN mapping, memory capacity and footprints, matched inputs, and genuinely comparable timed GRIT/Forest/etc. Validate one parameter/subsystem at a time; do not rename PCIe to NVLink or L2 to L3.
7. **Benchmark artifact gate**: exact 23 workloads, revisions, partition, datasets, initial placement, capacity, measurement ROI; the Phase-6 audit found several missing transformer/graph workloads. Obtain authors' patches and config if possible; otherwise clearly label a subset reproduction rather than promise exact 30%/35% speedups.

**No unsupported claim that obtaining the paper's exact results is guaranteed.** Phase 7 is a low-risk bridge and decision point for whether deeper architectural reproduction remains worthwhile.
