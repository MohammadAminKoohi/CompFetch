# LIBRA on MGPUSim v3 — Codex Execution Roadmap

**Status:** implementation plan, **not** evidence that LIBRA has been implemented.  
**Primary paper:** *LIBRA: A High-Accuracy, Cost-Aware, and Coordinated Multi-GPU Page Prefetcher*, ISCA 2026 (the local `LIBRA.pdf` if present).  
**Target development branch:** `LIBRA` (case-sensitive).  
**Reference branch:** `GRIT` (READ ONLY; case-sensitive).  
**Goal:** a correct, testable, cycle-level MGPUSim v3 implementation, with the strongest reproducible comparison the available simulator, workloads, and baseline implementations support.  
**First task for Codex:** **ONLY Phase 0** below. Do **not** implement LIBRA on the first invocation.

> **How to use this file:** Place it at the root of the existing project as `LIBRA_CODEX_ROADMAP.md`. Tell Codex to read the entire file, inspect the **actual** checkout, execute **Phase 0 only**, report its findings and stop. For later phases, explicitly authorize the next phase. All commands below are examples or verification targets, not permission to skip source inspection.

---

## 0. Operating contract for Codex (MANDATORY)

### 0.1 One phase at a time

1. At the beginning of every invocation, report the current branch and Git status; identify the requested phase.
2. Read the phase's **entry conditions, tasks, tests, evidence, and exit gate** before editing.
3. Complete only that phase. Make the smallest practical diff. **Do not start the next phase**, even if it seems easy.
4. Run focused tests, inspect relevant output, and mark each acceptance criterion PASS / FAIL / BLOCKED, with evidence.
5. Update `docs/libra/STATUS.md` and the phase report (introduced in Phase 0). Stop and request explicit approval before proceeding.
6. If a blocking architectural mismatch appears, **stop rather than inventing a simulator feature or making a major refactor**.
7. Prefer genuinely completed, small experiments over a large implementation that merely compiles.

### 0.2 Source-control safety

- Work only on the existing `LIBRA` branch. **Never checkout, reset, rebase, merge, cherry-pick, or force-push** without explicit user approval.
- `GRIT` is a read-only reference. You may inspect with `git show GRIT:path`, `git log GRIT`, and `git diff GRIT...LIBRA`; do not modify or switch to `GRIT`.
- Changes or untracked user files already present in the worktree are not yours to overwrite, delete, or revert. If they overlap a proposed edit, stop and ask.
- Commit only if the user explicitly asks. If asked to commit, make **one small, descriptive commit per completed phase**, and include its test evidence in the phase report.
- Never run `git reset --hard`, `git clean -fd`, or mass formatting of unrelated files.
- Never copy the full GRIT branch onto LIBRA. Reuse individual, validated components only where their semantics fit.

### 0.3 Version and dependency safety

The uploaded **reference snapshot** contains:

- `mgpusim/go.mod`: module `github.com/sarchlab/mgpusim/v3`, source identified in the included documentation as **MGPUSim v3.0.0**.
- `akita/go.mod`: module `github.com/sarchlab/akita/v3`, **Akita v3.0.0-alpha.31** in the included documentation.
- Local Go replacement: `replace github.com/sarchlab/akita/v3 => ../akita`.
- Both `go.mod` files declare Go 1.20. The old verification record used a newer installed Go toolchain.

**Do not assume the user's current LIBRA checkout exactly equals the uploaded snapshot. Verify it first.** Preserve its selected versions. Do not silently upgrade to MGPUSim v3.0.3/v4, change Akita versions, remove the local replacement, or install new frameworks. Request permission if such a change turns out to be unavoidable.

### 0.4 Evidence hierarchy and scientific honesty

Label every result as one of:

1. **Unit/synthetic result:** hand-constructed events, pure-function tests, or deterministic fixtures.
2. **Offline analytical replay:** measured/recorded addresses evaluated with a software cost model.
3. **Timed MGPUSim result:** actual events and elapsed **simulated time** in the timing simulator.
4. **Paper reproduction:** timed MGPUSim results under comparable architecture, workload inputs, policies, metrics, and normalization.

Never call (1) or (2) a paper-performance reproduction. **Never multiply arbitrary replay costs into “execution speedup.”** Do not fabricate missing SM IDs, far faults, physical page locations, or prefetch-completion times. Every graph must state its evidence class.

### 0.5 Non-negotiable model constraints

- Preserve the functional correctness of kernels, page contents, translations, and GPU memory requests.
- Use **simulation time** for timing claims; host wall-clock time is only a development/resource metric.
- Separate data migration, remote-memory mapping/PTE prefetch, and TLB translation prefetch. These are distinct operations.
- Distinguish an ordinary TLB miss from a **far fault**. Do not count all misses as migrations.
- Preserve event ordering, backpressure, in-flight requests, queue capacity, memory contention, TLB invalidation, and request completion; no magical instantaneous migration in the final timed implementation.
- An offline oracle may inspect future accesses **only as a labeled upper bound**, never to make actual LIBRA decisions.
- Keep baseline behavior unchanged when LIBRA is disabled; prove this by regression tests.
- No uncontrolled 23-benchmark or 32-GPU runs until pilot gates pass.

### 0.6 Output requirements after EVERY phase

Every Codex response and `docs/libra/STATUS.md` entry must state:

```text
Phase:
Branch / commit / git status:
Changes made (paths):
Commands executed:
Tests and exact results:
Artifact/result paths:
What is demonstrated:
What is NOT demonstrated:
Assumptions and deviations from paper:
Known risks / blockers:
Gate: PASS | FAIL | BLOCKED
Recommendation: STOP | REQUEST APPROVAL FOR NEXT PHASE
```

If an experiment fails, include the smallest reproducer, likely responsible layer, and one limited follow-up action. Do not perform a broad rewrite.

---

## 1. What has already been supplied (do not confuse these with completed LIBRA features)

The user's uploaded ZIP was inspected. Its reference snapshot has these relevant paths:

| Path | Proven role | Important limitation |
|---|---|---|
| `mgpusim/` | MGPUSim v3 source | Default architecture is not the LIBRA paper's exact system |
| `akita/` | Locally linked Akita source | Changes here affect timing/translation semantics; protect baseline |
| `mgpusim/research/grit/` | Simplified GRIT page-policy model and tests | **Analytical trace replay**, not a GPU timing-simulator migration policy |
| `mgpusim/cmd/grit-replay/` | Trace replay CLI and report generation | Reports **modeled cost** and analytical page faults |
| `grit_implementation/` | Earlier standalone GRIT demo and trace files | Reference, not a full implementation of HPCA GRIT |
| `grit_implementation/traces/*.jsonl.gz` | Five supplied traces | GRIT loader retains time, device, VPN, read/write; **not SM identity** |
| `docs/grit-demo.md` | Commands, scope, example outcomes | Explicitly says timing integration is future work |
| `docs/research-guide/` | Source-matched MGPUSim/Akita guide | May not match modified current checkout; confirm with source |
| `docs/research-guide/examples/research-baseline-v3/main.go` | Small verified timing experiment | Demonstrates correct baseline harness; not LIBRA hardware |
| `results/grit-demo/` | GRIT replay CSV, SVG, HTML | Not valid as kernel-time speedup evidence |
| `scripts/grit-demo.sh` | Fast GRIT replay entry point | Replays traces rather than performing cycle-level simulation |
| `LIBRA.pdf` | Paper, if in current checkout | Contains specifications and target figures, not an implementation |

**Concrete GRIT reuse decisions:**

- **Reuse now:** test patterns; trace-replay harness concepts; controlled on-touch/access-counter policy comparisons; analysis/report structure; fixture handling; CSV validation.
- **Reuse after auditing:** read/write and page-ownership bookkeeping, trace parsing, existing tests; add LIBRA-specific formats rather than mutating GRIT behavior.
- **Do not reuse as calibrated constants:** `CostLocalHit=1`, `CostRemoteAccess=8`, `CostMigration=40`, and other costs in `grit_implementation/grit/grit.go`. These are documented as **illustrative arbitrary units**. They do NOT reproduce LIBRA's ~200-remote-access migration break-even relationship.
- **Do not claim:** the replay results are measured GRIT kernel execution time, that the model uses complete GRIT hardware mechanisms, or that its Page Fault counts equal the timing simulator's far faults.
- **Do not modify the existing GRIT demo by default.** Create separate `research/libra` code and a separate LIBRA replay command, reusing utilities narrowly where appropriate.

**The five archived GRIT trace names** are `aes`, `bitonicsort`, `fir`, `matrixmultiplication`, and `stencil2d`. These are useful for smoke tests and cost-model development, **but their current `Access` records do not include `SMID`**. Without new instrumentation they cannot validate LIBRA's per-SM multi-way learning faithfully.

> Architectural warning: The bundled source-matched guide says the standard v3 GPU builder is an R9 Nano-like configuration with 64 CUs, an L1/L2 TLB path and a shared MMU/page-table setup. The LIBRA paper assumes 108 SMs/GPU, an L1/L2/L3 TLB hierarchy, per-GPU GMMUs and page tables, and particular GPU-GPU/CPU-GPU link models. Verify the **actual live code**. Missing paper assumptions are a **feasibility gate**, not a license to secretly fake a third TLB or per-GPU GMMU.

### 1.1 Primary local documents Codex must read

Read in this order, if present in current checkout:

1. `README.md`, `docs/grit-demo.md`, `mgpusim/research/grit/README.md`.
2. `docs/research-guide/README.md` and `01-versions-and-setup.md`.
3. `docs/research-guide/04-gpu-architecture.md`, `05-multigpu.md`.
4. `docs/research-guide/07-implementing-research.md`, `08-experiments-and-metrics.md`.
5. `docs/research-guide/14-worked-experiment.md`, `VERIFICATION.md`.
6. LIBRA paper: Section IV-A/B/C, Fig. 7–13; Section V, Tables III/IV; Section VI, Figs. 14–24 and Tables V/VI.

The documentation is a starting point. **When it disagrees with checked-out code, code behavior wins, and the disagreement must be reported.**

---

## 2. Global scientific acceptance rules

### 2.1 LIBRA paper mechanisms (implement incrementally)

| Mechanism | Paper description | Functional evidence required |
|---|---|---|
| MMP/Triggered Table | Deduplicate fault-triggered predictions; learn from per-SM last-level TLB misses | Tests for training, miss vs fault triggers, duplicates, aging |
| MMAT | Up to 4 ways/SM and 4 strides/way; nearest way within VPN distance 512; evict lowest access-count way | Deterministic unit tests of each table rule |
| Dynamic-depth prediction | Stride likelihood = count/sum; approximately 1 extra predicted page per 25% probability | Exact Fig. 8 test, no out-of-range/duplicate predictions |
| Access estimation | Observe accesses to selected monitoring pages; update estimates | Counter and sampling tests; no future leakage |
| PPC | CPU-side per-VPN page-owner and per-GPU demand estimates | Placement invariants; multi-GPU decisions; recent-migration cooldown |
| Cost decision | `L_remote * (A_highest - A_source) > C_migration` | Boundary and 2-/4-GPU tests; independently measured costs |
| PTE-only choice | When migrating is unjustified, establish/prefer remote translation without page movement | Correct mapping, remote service, no ghost migration |
| Timed execution | Execute approved migrations/prefetches through actual simulator events | Completion latency, bytes, invalidations, contention, correctness |

Paper Figure 8's exact reference: initiating `VPN=0xa2`; strides `+2,+1,-2,-4`; counters `48,32,5,7` (sum `92`); predicted VPNs **`0xa3`, `0xa4`, `0xa6`**, plus original faulting `0xa2` in the request. **Test this early.**

> Paper ambiguity watchlist: predictor counter widths/overflow, way replacement ties, Triggered Table clearing period, access-sampling interval, PPC maintenance interval, prefetch admission/queue sizing, required logical page size versus TBNP blocks, request merging, simultaneous requests, and exact timing costs. **Mark each as SPECIFIED / INFERRED / UNSPECIFIED with a source or a written assumption** before adopting a choice. The paper's hardware-area discussion and MMAT field descriptions are not entirely consistent; do not guess a bit-accurate implementation prematurely.

### 2.2 Published numbers are *targets*, never constants to manufacture

- MMP+PPC final average prefetch accuracy: **81.8%** (paper Table V).
- Final average prefetch coverage: **83.9%** (Table V).
- Average prefetched pages: **19,967** (Table V).
- Overall benefit over **GRIT: 30%**, over **Forest: 35%** (paper overview/Section VI).
- >95% of LIBRA migrations reduce remote access counts; >69% are considered beneficial (Section VI-B).
- Reported CPU overhead: **3.2%** (Table VI).
- Paper claims cost estimation reduces migrations and adds ~12% performance, with coordination adding another ~6% in its ablation (Section VI-D). These are **aggregate**, not mandatory per-program outcomes.

Each must be accompanied by its actual definition, denominator, suite, ROI, architecture, and normalization. If that context is not comparable, label results **non-reproduction**.

### 2.3 Key performance definitions

- **Prediction hit rate (offline):** fraction of unique, eligible predicted (GPU, VPN) instances subsequently used in an explicitly bounded window. This is a diagnostic, NOT paper coverage.
- **Actual prefetch accuracy:** fraction of eligible **completed/issued** prefetched pages (choose the exact population and state it) actually accessed by target GPU; avoid double counting and explain canceled/late prefetches.
- **Actual prefetch coverage:** fraction of eligible demand page accesses/faults where a previously prefetched page was **already locally resident at access time**, using the paper's definition. Define numerator/denominator, page identity, GPU, timing, and duplicate policy; verify with synthetic cases.
- **Migration overhead:** actual critical-path latency of the initial far-fault migration, including drain/flush, TLB/cache invalidation, transfer, and page-table effects; do not equate it to all prefetch traffic.
- **Remote access cost:** actual measured latency/traffic for remote accesses, not merely outgoing RDMA transaction count.
- **Useful migration:** state future remote accesses saved minus costs, preferably measured over a clearly specified interval until the next migration. Compare an oracle only as an offline upper bound.
- **Execution time / speedup:** use a stable, explicitly defined simulation ROI (kernel end or workload end, not a mixture). For speedup use `T_baseline / T_policy`; if describing percent time reduction use `(T_baseline-T_policy)/T_baseline`. Do not interchange them. Explain arithmetic vs geometric suite aggregation.
- **Numerical correctness:** application output passes its verifier/reference under every policy, including migrations and prefetched mappings.

---

## 3. Phase 0 — Repository audit and baseline freeze (**RUN THIS FIRST; AUDIT ONLY**)

**Purpose:** Verify the real checkout, GRIT availability, build commands, current traces, and baseline behavior with **minimal or no production-code edits**.

**Allowed edits:** `docs/libra/STATUS.md`, `docs/libra/00-repo-audit.md`, and small machine-readable inventory files under `results/libra/audit/` if needed. No changes to simulator, library, GRIT policies, or dependencies.

### Tasks

1. Run from project root (do **not** assume root = `mgpusim/`):
   ```bash
   pwd
   git branch --show-current
   git status --short
   git rev-parse HEAD
   git branch --list 'GRIT' 'LIBRA'
   git log -1 --oneline
   ```
   If not on `LIBRA`: STOP and tell the user; do not switch branches yourself.
2. Verify top-level paths; record whether the current branch already contains `mgpusim/research/grit/` and `mgpusim/cmd/grit-replay/`. Inspect the `GRIT` reference with **read-only** commands, e.g.:
   ```bash
   git show GRIT:docs/grit-demo.md
   git show GRIT:mgpusim/research/grit/README.md
   git diff --stat GRIT...LIBRA
   ```
   If branch names or paths differ, report the fact; do not guess or fail destructively.
3. Check `go version`, `mgpusim/go.mod`, `akita/go.mod`; from `mgpusim/`, run:
   ```bash
   go list -m -f '{{.Path}} {{.Version}} {{.Dir}}' github.com/sarchlab/akita/v3
   go test ./research/grit ./cmd/grit-replay
   ```
   If the GRIT packages are only on the `GRIT` branch, do not modify `LIBRA`; record the baseline tests as **not runnable here**, and inspect the reference branch's code instead.
4. Review the archived GRIT cost model and list which constants are **illustrative**. Verify that the replay consumes `translate_complete` and retains only time/device/VPN/read-write, not SM ID.
5. If the existing `LIBRA` checkout has the standalone guide experiment, run one tiny **unmodified** timing smoke test from `mgpusim/`:
   ```bash
   go run ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12
   ```
   Verify output says it passed and record **both workload-end time and verification-copy interval**. Do not equate them to kernel-only runtime. If unavailable, use an existing verified FIR sample; document flags from its actual `-help`.
6. If safe and affordable, run the existing replay **without altering code**:
   ```bash
   # From repository root, only if files exist in this checkout:
   ./scripts/grit-demo.sh -out ../results/libra/audit/grit-demo
   ```
   The wrapper runs from `mgpusim/`, so the relative output path above resolves to the project-root audit directory. Confirm the destination does not already contain user data before running. Cross-check its modeled output with `docs/grit-demo.md`; keep generated reports separate from LIBRA timing results.
7. Document: files relevant to translation/migration, exact revision IDs, build status, existing tests, measured durations (if available), and any missing working-tree paths. Record old results as **reference snapshots, not fresh experiments**.
8. Create `docs/libra/STATUS.md` with the template in Section 0.6. Make no substantive source changes.

### Exit gate P0

**PASS** only if architecture/dependency inventory is recorded, runnable baseline/test status is explicit, `LIBRA` branch is confirmed, and there are no unexplained code changes. Even if GRIT is absent from LIBRA, P0 can pass with a clearly documented read-only reference and import plan.

**STOP / ask user** if Go module resolution is broken, unexpected modifications exist, or baseline outputs are incorrect. No version upgrade as a workaround.

**Deliverables:** `docs/libra/00-repo-audit.md`, `docs/libra/STATUS.md`.

---

## 4. Phase 1 — Memory-system feasibility audit (**no LIBRA code**)

**Entry:** P0 PASS and user approval.

**Purpose:** Answer whether the live v3 simulator can support a faithful timed LIBRA without disproportionate infrastructure work.

### Tasks

1. Trace the actual paths for CU virtual memory request → TLB(s) → MMU/page walk → page allocation/owner decision → local vs remote memory → response.
2. Identify data structures and events for:
   - GPU/CU/SM origin metadata and whether it survives the **last-level TLB miss** path;
   - ordinary last-level TLB misses versus far faults;
   - per-page physical owner, remote PTE/map, and translation visibility;
   - page migration, page copying, drain/flush/TLB shootdown/restart;
   - concurrent GPU access, GPU-GPU RDMA routes, and bandwidth/latency;
   - CPU memory as a page owner (first-touch CPU→GPU behavior);
   - memory capacity/oversubscription and insufficient-capacity failures;
   - trace and kernel/workload ROI hooks.
3. Inspect the relevant live files, starting with (paths may differ):
   - `mgpusim/samples/runner/{timingplatform.go,r9nanobuilder.go,shaderarray.go,runner.go,metrics.go,report.go}`
   - `mgpusim/timing/pagemigrationcontroller/`
   - `mgpusim/driver/`
   - relevant local `akita/mem/vm/` and TLB/MMU components;
   - `docs/research-guide/{04-gpu-architecture,05-multigpu,07-implementing-research,08-experiments-and-metrics}.md`.
4. Produce a table: **LIBRA feature | existing implementation and file:line | probe needed | missing behavior | risk | implementation estimate/decision**. Cite actual code paths rather than describing only intended architecture.
5. Create an **experiment realism matrix** comparing the live v3 build with paper Table III:
   - paper: 4 GPUs, 1.0 GHz, 108 SM/GPU, L1 D$ 64 KB 4-way, I$ 32 KB 4-way, L2 2 MB 8-way;
   - paper L1/L2/L3 TLB topology/timing; GMMU 8 shared page-table walkers with 100-cycle latency per level;
   - paper 300 GB/s NVLink 3.0 GPU-GPU, 32 GB/s PCIe v4 CPU-GPU;
   - DRAM capacity configured to **70% of per-application memory footprint**;
   - virtual/logical page size, allocation/translation granularity, GPU ownership, remote access, migration.
6. For every mismatch, decide: **A** available and testable; **B** small extension; **C** major substrate change; **D** unknown/unverifiable. Highlight category C/D issues early.
7. Propose a two-tier evaluation:
   - **Tier 1:** faithful LIBRA policy on the existing v3 timing architecture, clearly labeled;
   - **Tier 2:** paper-matched architecture/baselines **only if** confirmed feasible and authorized.
8. Do not construct a fake L3 TLB just to reproduce the paper's names. A last-level TLB event proxy may be useful for Tier 1 **if labeled**; exact reproduction requires paper-relevant hierarchy semantics.

### Exit gate P1

**PASS** if the essential ownership/remote-access/migration paths exist and can be validated with small tests, OR the audit documents a small, bounded substrate patch approved for Phase 2. **BLOCKED** if complete simulation of page movement requires a major redesign. Offer the user a choice: proceed with labeled Tier-1 approximation, request author patch, or stop.

**Deliverable:** `docs/libra/01-feasibility-matrix.md`; update `STATUS.md`.

---

## 5. Phase 2 — Prove remote access and migration (**tiny timed microbenchmarks**)

**Entry:** P1 PASS and user approval.

**Purpose:** Validate the *physical* behavior whose cost LIBRA changes, before adding any prefetch policy.

**Allowed code:** focused test harness, minimal instrumentation, or carefully bounded simulator repair **only when specifically approved**. Prefer `mgpusim/research/libra/` or `mgpusim/samples/libra-microbench/` for tests. Avoid broad edits to shared simulator components.

### Required microbenchmarks

1. **Local-only:** GPU0 owns P; GPU0 reads/writes P repeatedly; output/data match CPU reference, remote count = 0 (after appropriate warmup).
2. **Remote-only:** GPU0 owns P; GPU1 reads P via remote mapping; verify P is still owned by GPU0, GPU1 remote traffic >0, no migration.
3. **Move once:** GPU0 owns P; GPU1 accesses P; force one migration via supported protocol; verify ownership changes once, data correct, TLB/page-table state updated, later GPU1 accesses local.
4. **Dirty write:** GPU0 writes P, GPU1 requests/migrates P; GPU1 must see the latest value.
5. **Pending request:** schedule requests during migration and demonstrate no lost, duplicated, or stale completion.
6. **Ping-pong baseline:** alternate GPU0/GPU1 requests with on-touch policy; count transfers, remote accesses, completion latency, and page-owner transitions.
7. **Two-GPU concurrency:** simultaneous requests for one P result in one consistent owner and a defined protocol ordering.
8. **Capacity edge:** full destination memory must not silently accept extra pages; document eviction/fallback and only test available behavior.
9. **No-migration alternative:** verify GPU1 can receive a remote PTE/map to P without relocating P (essential for LIBRA cost-aware no-migrate path). If unsupported, **BLOCK** faithful PPC integration.

### Calibration

Record the simulated cost of one remote read, repeated remote reads, a page migration, and a translation-only mapping. Include actual transferred bytes, outstanding transactions, interconnect load, page size, and simulation time. Calculate:

`N_break_even = migration_critical_path_cost / incremental_remote_access_cost`

This is a diagnostic, **not** forced to 200. The paper reports approximately 200 for its architecture. If your result is radically different, check page granularity, bandwidth, latency, queueing, and migration-path accounting. Use *measured* costs in subsequent Tier-1 policies.

### Exit gate P2

**PASS** if correct data/ownership/translation behavior is proven and remote/migration costs are nonzero and explained. **BLOCKED** if page movement or no-migrate mappings cannot be realized without major changes. **Do not proceed to active page prefetching on an unvalidated migration substrate.**

**Deliverables:** `docs/libra/02-memory-validation.md`, small reproducible test commands, raw results under `results/libra/p02/`.

---

## 6. Phase 3 — Instrument authentic training and fault events (read-only)

**Entry:** P2 PASS and user approval.

**Purpose:** Obtain the exact *kind* of information LIBRA learns from without changing simulation behavior.

### Required event schema (versioned)

Suggested JSONL/CSV schema, **not** an existing GRIT schema:

```text
schema_version,sim_time_s,event_id,gpu_id,sm_id,process_id,request_id,
virtual_address,vpn,page_bytes,event_type,source_tlb_level,
page_owner_before,page_owner_after,is_write,classification
```

`event_type` at minimum distinguishes `tlb_miss`, `far_fault`, `demand_access`, `prefetch_issue`, `prefetch_complete`, `pte_map`, `migration_start`, `migration_complete`, and `remote_access` **when those events exist**. Do not generate a field that is not directly observable. Missing fields are `null` with documented reasons, never fabricated.

### Tasks

1. Identify **real origin SM/CU** through the simulator's translation path. Add message metadata and propagate it only if necessary; ensure no identity is inferred from GPU ID.
2. Trace **last-level TLB misses for training** and **far faults for triggering** as separate event streams. Inspect the live hierarchy to determine exactly what “last-level” means on v3.
3. Use simulation timestamps, stable request identifiers, and event ordering. Distinguish issue from completion time.
4. Emit only bounded traces for short pilot benchmarks; add a flag to disable tracing. When off, behavior/timing must match the baseline.
5. Compare per-event counts with independent internal counters. Explain losses if multiple accesses merge in an MSHR.
6. Replay the same small test twice; verify deterministic event order where the serial engine promises it.
7. Keep the existing `grit` trace loader untouched; introduce a strict LIBRA parser with schema validation and **loud errors** on malformed critical records. Avoid silent skip behavior for reproducibility-critical events.

### Exit gate P3

**PASS:** at least two source SMs can be distinguished correctly, miss/far-fault events are separable, timestamps and page IDs are valid, and disabled tracing has no simulation side effects. **BLOCK:** no reliable origin identity or no valid far-fault trigger path.

**Deliverables:** `docs/libra/03-event-schema.md`, `results/libra/p03/` traces, counter reconciliation tests.

---

## 7. Phase 4 — Standalone MMAT/MMP predictor with exact unit tests

**Entry:** P3 PASS and user approval.

**Purpose:** Validate pure prediction **before** timed prefetch integration. This code may be tested without running full GPU simulation.

**Suggested new package:** `mgpusim/research/libra/` with files such as `mmat.go`, `predictor.go`, `predictor_test.go`. Do not copy the GRIT mechanism into this package blindly.

### Functional requirements

1. Per-GPU, per-SM state, with 4 ways/SM and 4 tracked strides/way.
2. Way matching by absolute VPN distance `< 512` (paper says below threshold); closest matching way wins; deterministic tie-breaking documented.
3. If no match, add a way; when full, replace the way with lowest access counter; document tie-breaking.
4. When learning an access: compute signed stride from last VPN, increment matching stride counter, or replace least frequent stride. Update totals and last VPN correctly.
5. For a *new far fault*: consult Triggered Table, suppress already triggered VPN; choose trained way, compute stride likelihood, dynamic depth, valid predictions, and estimated future access counts.
6. Keep training and triggering **separate** so that an identical fault/miss pair cannot accidentally double-train. Specify ordering for a simultaneous miss/fault on same request.
7. Deduplicate predictions, reject underflow/overflow and illegal VPNs, and skip resident/pending pages when enough state is available; distinguish prediction from final admission.
8. Implement counter saturation/decay and Triggered Table clearing policies behind **named parameters**. Record paper-supported defaults vs implementation assumptions.
9. Keep data races and concurrent input ordering under control. Validate state reset across workloads/processes, as relevant.
10. Preserve operation in a simplified functional form first; hardware width/area claims are deferred until representation is justified.

### Mandatory deterministic tests

- **Exact Figure 8:** input stride counts `48,32,5,7`, last VPN `0xa0`, fault `0xa2`; generated future VPN set = `{0xa3,0xa4,0xa6}` with initiated `0xa2` included separately, and estimated access count `28` per request entry as drawn. Check exact output ordering only if protocol specifies it; otherwise verify a deterministic canonical ordering.
- Positive stride `+1,+2,+16`; negative stride `-1,-4`.
- Alternating/multiple strides and likelihood-driven depths.
- A fifth stride evicts least frequent; count sum updates.
- A fifth way evicts lowest access-count way.
- Two eligible ways select nearest.
- Boundary at distance 511 versus 512 (document `<` not `<=`).
- Duplicate fault suppressed; suppression expires only when maintenance policy says so.
- Zero counters, large VPN, signed-stride range, counter overflow, duplicate prediction, zero predictions, page-range boundaries.
- Sequential per-SM streams are isolated; two GPUs with same SM ID are isolated.
- No reference to future trace events during live decisions.

### Exit gate P4

**PASS:** exact Figure 8 test plus full focused suite; all unpapered assumptions recorded. No runtime-speedup claim. If Figure 8 fails, stop here.

**Deliverables:** `mgpusim/research/libra/` predictor, `docs/libra/04-mmp-spec.md`, `go test ./research/libra` evidence.

---

## 8. Phase 5 — Standalone access estimation and PPC decision model

**Entry:** P4 PASS and user approval.

### A. Access estimation

- Implement monitored-VPN information, access-counter updates, selection/replacement, aging, and sampled count handling.
- Paper describes updating an access count using threshold-triggered events from monitored pages; the exact v3 support must be audited. If no access-counter hardware event exists, implement an **explicitly labeled functional approximation** first, preserving causal order; do not pretend it is an existing hardware facility.
- Guarantee that a count at time `t` depends **only** on events observed at/before `t`.
- Test hot/cold pages, monitor eviction, periodic update, saturation/decay, reset across processes, and multi-GPU counts.

### B. PPC pure-function logic

Maintain keyed page records: actual VPN, current owner (`CPU` or GPU ID), per-GPU estimated future accesses, recent-migration bit, recent-use bit, and bounded lifecycle. Implement the paper's logic:

```text
if page owned by CPU:
    first-touch CPU->requesting GPU placement (model only; timed later)
else:
    highest = argmax(predicted accesses for all GPUs)
    benefit = remote_access_latency * (
        predicted_accesses[highest] - predicted_accesses[current_owner]
    )
    if benefit > measured_migration_cost AND recent_migration == false:
        choose migrate page to highest-demand GPU
        choose PTE mapping/prefetch as needed for requester
        mark recent_migration
    else:
        choose NO data migration
        choose remote PTE mapping/prefetch for requester
```

This is explanatory pseudocode, not permission to assume a valid PTE-only simulator implementation. Do not replace the real ownership protocol with a shared map in the timed path.

### Mandatory tests

- Paper Equation 2 positive, negative, and equality boundary (strict `>`).
- First touch CPU→GPU and existing GPU→GPU handled differently.
- Current owner with highest demand => no migration.
- Four-GPU `argmax`, tie rule, missing count values, no negative predicted counts.
- Alternating GPU0↔GPU1 demand with recent-migration flag suppressing immediate ping-pong.
- Periodic access-counter shift, recent-use reset, migration-flag reset, eviction of stale entries.
- Multiple simultaneous requests for same VPN produce consistent serialized placement decision.
- PTE-only decision **never changes data owner**.
- A capacity problem is explicit (reject/evict/fallback), never silently move or overwrite data.

### Exit gate P5

**PASS:** all deterministic tests green and no future leakage; policy decisions independently match hand-computed values. Still **no timed speedup claim**.

**Deliverables:** `cost.go`, `ppc.go`, tests, `docs/libra/05-ppc-spec.md`.

---

## 9. Phase 6 — Offline shadow replay and predictor diagnostics

**Entry:** P5 PASS and user approval.

**Purpose:** Find policy bugs cheaply; do not change MGPUSim kernel execution.

### Tasks

1. Add `mgpusim/cmd/libra-replay` (or equivalent minimal CLI) to read versioned LIBRA traces from P3, train MMP in causal event order, trigger requests on far faults, and run PPC decisions in shadow mode.
2. Reuse stable CLI/report conventions from `cmd/grit-replay` where sensible, **but do not alias its modeled cost to timed runtime**.
3. If P3 traces cannot yet be produced, GRIT's supplied five traces may exercise the *parser, page owner state, and cost logic*; **do not report per-SM MMP results from them**, since they lack SM IDs and actual last-level TLB miss/far-fault distinction.
4. Include at least three diagnostic trace classes: regular sequential FIR, strided Matrix Transpose or FFT, irregular BFS/SPMV. Confirm exact benchmark availability and inputs in current checkout before claiming a run.
5. Compare simple next-page and one-stride predictors vs MMP. Report issued candidates, unique candidates, repetitions, future-hit fraction, invalid predictions, and sensitivity to window size.
6. Compare migration decisions against a **future-aware offline oracle** (labeled upper bound), plus on-touch and access-counter analytical policies. Use **same trace and same modeled costs** across policies; report any limitations due to counterfactual event sequences and page placement affecting observed traces.
7. Do not mix GRIT replay's arbitrary `40/8` migration/remote costs with the measured P2 costs. If analytical experiments deliberately sweep costs, label those as sensitivity studies.
8. Add synthetic fixture tests for causal ordering and no future leakage.

### Exit gate P6

**PASS:** trace replay is deterministic, Figure 8 persists, MMP improves *prediction diagnosis* on at least a suitable synthetic strided workload, and decisions are explainable. No fixed accuracy threshold is imposed on irregular real workloads. If MMP cannot predict even simple synthetic strides, stop.

**Deliverables:** replay CLI/tests, `results/libra/p06/` tables, `docs/libra/06-offline-analysis.md`.

---

## 10. Phase 7 — Simulator integration in **shadow mode**

**Entry:** P6 PASS and user approval.

**Purpose:** Wire real simulator events to the validated predictor/coordinator **without invoking new migrations**.

### Tasks

1. Add scoped runtime flags or configuration for: `libra_enabled`, `libra_shadow`, `libra_mmp`, `libra_cost`, `libra_coordination` (names chosen to match actual runner conventions; **these do not exist yet**).
2. Attach MMP to real last-level TLB-miss observations, not arbitrary load-store requests. Trigger on real far faults. Maintain request-ID/source SM/GPU metadata.
3. Add a side-effect-free coordinator for predicted requests; log decision time, candidate, owner, cost inputs, and proposed action.
4. Deduplicate overlapping fault/prefetch requests; preserve independent completion and demand wait paths.
5. Compare shadow-mode decisions with the independent offline predictor on **the same ordered event stream**; document differences due to timing, merging, and sampling.
6. When LIBRA off, baseline traces, output, and simulated timing must be unchanged within deterministic expectations.
7. Confirm shadow mode doesn't trigger actual data movement, PTE changes, or network traffic beyond separately reported trace overhead.
8. No new virtual hardware TLB level or rewritten driver framework in this phase.

### Exit gate P7

**PASS:** events flow through MMP/PPC, decisions are coherent, no writes alter runtime page placement, and baseline remains correct. **BLOCKED** if necessary messages are lost or source identification breaks.

**Deliverables:** small integration patch, `docs/libra/07-shadow-integration.md`, verification traces.

---

## 11. Phase 8 — Timed active prefetch and migration (**highest-risk phase**)

**Entry:** P7 PASS, explicit user approval, and **P2 migration/PTE-only path PASS**.

**Purpose:** Turn valid prefetch decisions into actual timed GPU memory-system operations.

### Requirements

1. For each decision, distinguish: **predict candidate**, **admit/enqueue**, **issue**, **complete**, **use**, **evict/cancel**. Count each separately.
2. For CPU-owned pages, implement the paper's first-touch CPU→GPU placement behavior using a validated simulator path.
3. For GPU-owned pages, PPC selects data migration only when cost benefit exceeds measured cost and controls permit. Otherwise prefetch/map the **remote PTE** with no data movement.
4. Migration must use real simulator events and honor link timing, queue capacity, DMA/PMC path, page ownership, invalidation, drains, and response handling.
5. A demand arriving during a prefetch must **wait/merge/retry correctly**; a prefetched page arriving after the demand is *late* and cannot retroactively count as covered.
6. Avoid double migration, duplicate data copies, unbounded queues, deadlocks, infinite retry, false ownership changes, and invalid address translation.
7. Prefetch traffic shares modeled network/memory resources with demand traffic. Any simplified path must be transparently labeled as Tier 1.
8. Include a cancellation/cleanup path for invalidated, evicted, or already migrated candidate pages.
9. Account for speculative prefetch control overhead and demand-critical migration separately.
10. Do not silently borrow wall-clock sleeps, directly mutate memory backing arrays to simulate transfers, or change timestamps to make results faster.

### Required active timing microtests

| Test | Required observation |
|---|---|
| One valid prediction | Prefetch issued and completed at nonzero simulated time |
| Demand after completion | Local hit/covered demand, correct data |
| Demand before completion | Late prefetch not credited as timely coverage; correct merge/serialization |
| Duplicate requests | At most one active data movement per identical page/owner state |
| No-migrate decision | Owner unchanged, remote PTE valid, remote transaction actually occurs |
| Data migration | Owner changes once; copy bytes, invalidation and transfer events accounted |
| Dirty data | Data remains correct after migration |
| Two-GPU ping-pong | No protocol race or stale PTE |
| Link contention | Prefetch competes with demand, no free hidden bandwidth |
| Feature disabled | Same functional output and timing as baseline |

### Exit gate P8

**PASS:** active prefetch works in controlled 2-/4-GPU tests with correct data and positive simulated costs. **BLOCKED:** any stale data/translation, deadlock, instantaneous transfer, false coverage, or unmodeled owner changes.

**Deliverables:** `docs/libra/08-timing-validation.md`, regression suite, raw event traces/results.

---

## 12. Phase 9 — Small real workloads and ablations

**Entry:** P8 PASS and user approval.

**Purpose:** Get first **measured** meaningful performance results while it is still easy to debug.

### Fixed pilot set

- **FIR:** regular pattern and relatively cheap smoke test.
- **Matrix Transpose / FFT:** validate stride learning (verify runnable target in current checkout).
- **Stencil 2D:** repeated regular accesses and migration costs.
- **BFS / SPMV:** irregular counterexample; verify benchmark exists and suitable input.

Start with two GPUs or the smallest configuration that exercises sharing, then a **four-GPU** pilot. Keep per-GPU memory capacity and workload/placement fixed across policies. Avoid full 23-workload runs in this phase.

### Essential ablations (same workload, same architecture, same ROI)

| Label | Stride predictor | Cost estimation | Cross-GPU coordination | Actual prefetch/migration |
|---|---|---|---|---|
| B0 | off | off | off | baseline policy only |
| B1 | on | off | off | on (paper's no-cost/no-coordination idea) |
| B2 | on | on | off | on |
| B3 | on | on | on | on (full LIBRA) |

Ensure each config is defined **semantically**, not just by flags. In B1, specify how destination and migration are selected in the absence of cost and coordination. The paper's ablation uses specific reference baselines; do not mislabel B0 as GRIT or TBNP-O unless those policies have actually been implemented in timing simulator.

### Metrics to report for EVERY pilot run

- verified output; simulator start/end ROI; elapsed simulated time; speedup relative to an explicitly named baseline;
- total/demand/far faults; last-level TLB misses; predicted/issued/admitted/completed/late/canceled/used prefetch pages;
- per-GPU prefetch accuracy and coverage with denominators; total page migrations; migration bytes; remote accesses and remote bytes;
- no-migration PTE-only prefetches; ping-pong ownership transitions; critical-path migration latency;
- DRAM and network load/contention; compute/translation/migration/remote breakdown **only if counters can be reliably attributed**;
- simulation wall time, run command, exact input, effective configuration and Git/Go version.

### Exit gate P9

**PASS:** at least one pilot where B3's mechanism metrics behave as predicted and full application output is correct; results are labeled honestly even if performance regresses. A regression triggers diagnosis, not result editing. Run baseline and policy under identical inputs at least twice when deterministic; investigate unequal repeats.

**Deliverables:** `results/libra/p09/`, `docs/libra/09-pilot-ablation.md`.

---

## 13. Phase 10 — Calibrate toward paper configurations and baselines

**Entry:** P9 PASS and explicit approval of any architectural changes.

### Architecture matching

From LIBRA Table III, compare and calibrate each item separately; tests should demonstrate *effective* modeled behavior, not merely a setter or label. Required differences likely include SM count/frequency, cache sizes, TLB topology/capacity/latency, page-table walkers, CPU vs GPU memory, GPU-GPU link, CPU-GPU link, page size, and 70%-footprint device capacity.

- **Critical:** A stock v3 network called PCIe cannot simply be renamed NVLink. Calibrate throughput under load, propagation latency, packet/flit sizing, and queue behavior using timed traffic probes.
- **Critical:** Paper-matched L3 TLB and per-GPU GMMUs require actual architecture changes, not an event logger relabeling L2 misses as L3 misses.
- **Critical:** 108 paper SMs and 64 v3 CUs are not automatically equivalent; only claim comparable architecture with an explicit, validated mapping.
- **Critical:** Memory footprint/oversubscription changes the fraction of remote and migrated pages; record physical capacity and effective placement per benchmark.
- **Critical:** Timing ROI must exclude verification copies if claiming kernel-only performance; v3 stock runner's final total can include these copies.

### Baseline matching

The paper compares TBNP-O, TBNP-F, TBNP-AT, TBNP-EA, Forest, HOPP and GRIT. Treat **timed** implementations as separate research tasks. The current GRIT demo only supplies an **analytical** comparator. Before claiming “30% over GRIT,” either:

1. Obtain authors' patches or verified compatible full timing implementations, or
2. Implement the necessary timed policies, unit/microbenchmark them, and state all approximations.

If neither is feasible, report meaningful results **against your explicitly named v3 baseline(s)**. Do not substitute GRIT replay's `normalized_performance` for timed GRIT execution.

### Exit gate P10

**PASS:** paper-matched subset is documented/tested and all compared baselines are correctly labeled; **BLOCKED** for exact reproduction where missing original architecture/baselines/inputs remain substantial. User chooses whether to continue Tier-1 publication-quality evaluation or invest in Tier-2 reproduction.

**Deliverables:** `docs/libra/10-architecture-calibration.md`, `docs/libra/10-baseline-equivalence.md`.

---

## 14. Phase 11 — Paper figures, full suite, and final reproducibility

**Entry:** P10 PASS and user approval of final experiment matrix.

1. Expand from pilot to the paper's 23 workloads **only when** corresponding input datasets, correct GPU partitioning and memory placement, and runnable kernels exist. Do not treat benchmarks with the same name but different sizes as exact matches.
2. Recreate **Table V** accuracy, coverage, page counts first (mechanism sanity); then **Figures 14–20** end-to-end, breakdown, migrations, and ablations; later sensitivity on prefetch threshold (Fig. 21), 200/300/400 GB/s link (Fig. 22), GPU scaling (Fig. 23), and oversubscription (Fig. 24) if faithful infrastructure exists.
3. For every result, save raw CSV/events, validation result, manifest, parser/plot command, effective simulator configuration, per-benchmark policy/seed/input, and figure output. Never manually edit CSV values to fit the paper.
4. Report both raw time and normalized performance, plus baseline mapping and whether suite averages are arithmetic/geometric.
5. Separate paper values, reproduced results, approximate Tier-1 results, and unavailable figures. Do not produce visually accurate-looking charts with invented data.
6. Explain every discrepancy with evidence: predictor accuracy, coverage, migration count, migration/remote-cost ratio, TLB topology, network/DRAM capacity, workload footprint, or policy mismatch.
7. Reserve a final set of inputs as a check against tuning solely to the initial pilot cases.
8. Produce a final README that another researcher can run from a clean checkout with documented commands and expected **validation ranges**. Avoid a one-machine hard-coded path.

### Exit gate P11

**PASS** means the measured results and all limitations are reproducible with complete provenance. It does **not** require matching an 81.8%/83.9% paper average when the architecture is materially different; that comparison must be qualified. Exact-reproduction claims require baseline, model and workload equivalence.

**Deliverables:** `docs/libra/11-final-reproduction.md`, `results/libra/final/`, reproducibility scripts, figures.

---

## 15. Experiment organization and file boundaries

Use this **proposed** layout, adjusting only for existing conventions. Create directories incrementally; do not scaffold everything in Phase 0.

```text
project-root/
├── LIBRA_CODEX_ROADMAP.md                 # This file
├── mgpusim/
│   ├── research/
│   │   ├── grit/                          # Existing reference: keep stable
│   │   └── libra/                         # New policy/predictor + focused tests
│   ├── cmd/
│   │   ├── grit-replay/                   # Existing analytical comparator
│   │   └── libra-replay/                  # New offline/shadow replay (Phase 6)
│   └── samples/
│       └── libra-microbench/              # Only if a separate harness helps
├── docs/
│   ├── grit-demo.md                       # Reference
│   ├── research-guide/                   # Source-matched existing guide
│   └── libra/
│       ├── STATUS.md
│       ├── 00-repo-audit.md
│       ├── 01-feasibility-matrix.md
│       ├── 02-memory-validation.md
│       ├── 03-event-schema.md
│       ├── 04-mmp-spec.md
│       ├── 05-ppc-spec.md
│       ├── 06-offline-analysis.md
│       ├── 07-shadow-integration.md
│       ├── 08-timing-validation.md
│       ├── 09-pilot-ablation.md
│       ├── 10-architecture-calibration.md
│       ├── 10-baseline-equivalence.md
│       └── 11-final-reproduction.md
├── scripts/
│   └── ...                                # Add deterministic LIBRA commands later
└── results/
    ├── grit-demo/                         # NOT timed results
    └── libra/
        ├── audit/
        ├── p02/ ... p09/
        └── final/
```

**Code placement rule:** Pure policy logic lives separately from simulator wiring; shared simulator code should only have minimal event hooks or a narrow integration API. Keep all new behavior behind a default-off flag. Do not clone the whole MGPUSim engine or fork Akita inside `research/libra`.

**Build/test commands** (run only when relevant paths are present; from `mgpusim/`):

```bash
go test ./research/grit ./cmd/grit-replay   # Old replay regression
# After Phase 4:
go test ./research/libra
# After Phase 6:
go test ./cmd/libra-replay
# Phase gates may require more focused packages and later full tests:
go test ./...
```

Always run `go test ./...` in the proper module directory (`mgpusim/` and potentially `akita/`); this is a two-module workspace, not a single root Go module. If `go test ./...` is expensive or blocked by environment, document focused coverage, the reason, and the missing work.

---

## 16. Run metadata schema and experiment quality controls

Create one manifest per result, preferably YAML or JSON. Example schema (**illustrative values; do not claim they came from a run**):

```yaml
run_id: p09-fir-4gpu-b3-001
status: measured
result_kind: timed_mgpusim  # synthetic | offline_replay | timed_mgpusim | paper_reproduction
branch: LIBRA
mgpusim_commit: MUST_RECORD
akita_commit: MUST_RECORD
mgpusim_version: MUST_VERIFY
akita_version: MUST_VERIFY
go_version: MUST_RECORD
working_tree_dirty: MUST_RECORD
mode: timing
engine: serial
benchmark: fir
input: MUST_RECORD
application_correct: true
num_gpus: 4
memory_footprint_bytes: MUST_RECORD
page_bytes: MUST_RECORD
per_gpu_memory_bytes: MUST_RECORD
network_model: MUST_RECORD
measured_bandwidth_bytes_per_s: MUST_RECORD
policy: libra_full
roi_start_event: MUST_DEFINE
roi_end_event: MUST_DEFINE
runtime_sim_seconds: MUST_MEASURE
verification_copy_excluded: MUST_VERIFY
trace_schema_version: MUST_RECORD
flags: MUST_RECORD
random_seed: null
raw_output_path: MUST_RECORD
analysis_version: MUST_RECORD
```

### Normalization and statistics guardrails

- Only compare identical GPUs, inputs, page size, memory footprint, workload, and ROI in a policy ablation.
- Keep kernel-only results and workload-end-to-end results in separate columns.
- If a denominator is zero/unknown, emit `NA` with a reason, not fake 0% or 100%.
- Persist **numerators and denominators** for accuracy and coverage, not just percentages.
- Compare remote-access *transactions* to remote-access *bytes* and measured latency separately.
- Attribute a migration to the current page owner before the decision; update ownership **only on successful completion**.
- Account for initial fault migration separately from speculative prefetch; avoid double charging.
- Always validate GPU output against the benchmark's independent reference.
- Check per-GPU distributions, not only averages; a policy can starve one GPU while improving the total.
- Collect repeated deterministic runs to check exact repeatability; if nondeterministic, record seeds and distribution.
- Watch short-workload/verification-copy artifacts; preserve raw measurements.
- Use git diff and tests to ensure no accidental baseline change.

---

## 17. Project risk register / stop rules

| Risk | Early evidence | Required response |
|---|---|---|
| GRIT demo is analytical | Replay uses arbitrary costs and no timed integration | Reuse only as reference/diagnostic; no timed GRIT claim |
| Wrong v3 assumptions | Current checkout differs from archived v3.0.0/Akita link | Verify, record, preserve version; ask before upgrades |
| Per-SM source unavailable | TLB misses lose CU/SM origin | Add narrow metadata propagation or block faithful MMP |
| No distinct far fault | Only translation misses can be observed | Mark approximation; no faithful trigger claim |
| No PTE-only mapping | Every remote request migrates | Block faithful PPC cost-aware action |
| Migration protocol broken | Wrong owner/data, stale TLB, deadlock | Stop at P2; do not implement predictor integration |
| No CPU-resident pages | Initial placement differs from paper | Tier-1 label; request architectural decision |
| Wrong migration costs | Ratio of migration to remote access wildly differs | Calibrate simulator, page size, links; never force target |
| Incorrect counter granularity | Counts observed at wrong event/level | Fix metric definition before optimizing |
| Stride predictor fails simple fixture | Figure 8 or constant-stride tests fail | Stop at P4, fix pure logic |
| Prefetch is instantaneous | Owner changes without timed events | Stop at P8; no performance publication |
| Shadow vs active divergence | Decisions change unexpectedly with timing | Debug ordering and backpressure; retain raw traces |
| Missing paper baseline | GRIT/Forest timing implementation absent | Compare only available named baseline; label limits |
| Missing workloads | Model input differs or program unavailable | Document exact subset; don't invent 23-run average |
| Unexpected huge scope | Requires major L3/GMMU/network rewrite | Present feasibility estimate; seek user approval |

**Escalation rule:** Anything requiring substantial changes to Akita internals, the global translation architecture, interconnect model, benchmark correctness, or the pinned Go modules is an explicit **user decision**. Do not silently do it to keep momentum.

---

## 18. Exact Codex prompts to use, one at a time

### Prompt A — first message to Codex (USE THIS NOW)

```text
You are working in my existing multi-GPU simulator repository on branch LIBRA.
Read LIBRA_CODEX_ROADMAP.md completely and follow its operating contract.
IMPORTANT: Execute PHASE 0 ONLY. Do not implement LIBRA, change simulator code,
upgrade dependencies, checkout GRIT, cherry-pick commits, or start Phase 1.

Inspect the actual checked-out repository and the local GRIT branch read-only.
Verify the pinned local MGPUSim v3/Akita versions, test the existing GRIT
analytical replay if available, and run only one small existing timing smoke test.
Create docs/libra/00-repo-audit.md and docs/libra/STATUS.md.

In the audit clearly distinguish what the GRIT demo already provides from
what it does NOT provide for cycle-level LIBRA reproduction. Explain whether
GRIT's trace records have real SM IDs and fault/miss distinctions.
Report exact commands, tests, source paths, deviations and blockers.
Then STOP and ask for my approval of Phase 1. Do not touch the next phase.
```

### Prompt B — use ONLY after Phase 0 report is approved

```text
Read LIBRA_CODEX_ROADMAP.md and current docs/libra/STATUS.md.
Execute PHASE 1 ONLY (memory-system feasibility audit) without implementing
LIBRA or changing the baseline architecture. Inspect actual source code
and produce docs/libra/01-feasibility-matrix.md with source paths and a
Tier-1 vs Tier-2 go/no-go assessment. Update STATUS.md, then STOP.
```

### Prompt C — template for each approved later phase

```text
Read LIBRA_CODEX_ROADMAP.md, docs/libra/STATUS.md, and all reports from
prior phases. I approve PHASE <N> ONLY. Confirm its entry gate, implement
only its bounded tasks, run its mandatory focused tests, save evidence,
update the named phase report and STATUS.md, then STOP. Do not start
Phase <N+1>. If an architectural prerequisite is missing, give a small
reproducer and ask before making a broad simulator change.
```

### Prompts to avoid

**Do NOT say:** “Implement the whole LIBRA paper in MGPUSim and make the charts match.”  
**Do NOT say:** “Use the GRIT results as the GRIT baseline in Figure 14.”  
**Do NOT say:** “Add missing L3/GMMU/NVLink instantly, then optimize speedup.”  
**Do NOT say:** “Continue automatically through all phases.”

---

## 19. Definition of success

The project is successful at each level when evidence exists, even if the next level remains blocked:

1. **Feasibility success:** proved a valid timed migration/PTE-only path, or documented the exact missing prerequisites before investing in LIBRA.
2. **Algorithm success:** proved Figure 8 and MMP/PPC decision tests, with useful trace-based predictions.
3. **Integration success:** proved correct, bounded, timely page prefetches and safe migration with baseline functional equivalence when disabled.
4. **Mechanism success:** measured real timing/migration/remote/coverage effects with explainable ablations.
5. **Reproduction success:** measured comparisons with sufficiently equivalent architecture, input sets, migration policies, baselines, and metrics, while explicitly quantifying remaining deviations.

**Never sacrifice levels 1–4 to manufacture level 5.** When exact paper reproduction requires missing original patches or benchmark inputs, report that fact and preserve the valid partial results.

---

## 20. Immediate decision for the user after Phase 1

Codex must provide a concise recommendation answering:

1. Can stock/current **MGPUSim v3** model GPU→GPU page movement, CPU first touch, and **no-migrate PTE-only mapping** with correct timed behavior?
2. Can it observe genuine per-SM last-level TLB misses **and** distinct far faults?
3. Which modifications are unavoidable for functional LIBRA, and which are only necessary for paper-fidelity architecture?
4. Can the analytical GRIT implementation serve as a useful offline comparator? (**Yes**, but **not** as a timed GRIT baseline.)
5. Is a safe 2-/4-GPU timing pilot feasible without a broad rewrite?
6. What, specifically, is the **smallest next experiment** that proves feasibility?

**Codex must wait for the user's answer before implementing substantial simulator changes.**
