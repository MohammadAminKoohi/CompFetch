# Codex Task — LIBRA Phase 5: Access Estimation + PPC + Verified MMP Handoff

**Authorization:** Complete **Phase 5 only** from `LIBRA_CODEX_ROADMAP.md`, including the cross-component handoff and end-to-end *offline* tests specified here. This prompt refines Phase 5, but does not authorize Phase 6 or timed simulator integration.

**Expected final gate:** `P5 PASS — standalone estimator, MMP handoff, and PPC decisions validated` **only** if every mandatory acceptance criterion is supported by passing tests and raw evidence. Otherwise report `PARTIAL`, `BLOCKED`, or `FAIL` precisely.

**Safety and scientific rule:** No fake far faults, no instant migrations presented as timed work, no claimed LIBRA/GRIT kernel speedup, and no silent use of unknown counts as zero. Do not modify the GRIT branch or its analytical results.

## 0. Read and inspect before editing

1. Confirm branch `LIBRA`, HEAD, working-tree changes, and `go.mod`/local Akita replace directive. **Preserve all uncommitted P2/P2R/P3/P4 work and evidence**. Do not switch branches, reset, clean, stash, rebase, merge, upgrade dependencies, or commit without approval.
2. Read `LIBRA_CODEX_ROADMAP.md` (especially Phase 5 and the evidence contract), `docs/libra/STATUS.md`, `docs/libra/02R-memory-repairs.md`, `docs/libra/03-event-schema.md`, and `docs/libra/04-mmp-spec.md`.
3. Read the provided LIBRA paper, especially Section IV-B (Fig. 8–11), Section IV-C (Fig. 12–13, Equation 2), and Section IV-F. **Separate explicit paper parameters from assumptions where details are omitted.**
4. Examine these actual interfaces before designing new ones (verify names in the current checkout):
   - `mgpusim/research/libra/mmp/{config.go,mmat.go,predictor.go,triggered_table.go}`
   - `mgpusim/research/libra/mmp/traceadapter/adapter.go`
   - `mgpusim/research/libra/trace/{schema.go,collector.go}`
   - Phase 4 unit, adapter and diagnostics tests, and P3 complete trace manifests.
5. Record a brief **compatibility audit** under `results/libra/p05/preparation.md`: exact producer types and fields, nil estimates in actual P4 traces, available observable access events, available page-owner evidence, and boundaries preventing genuine far-fault/timed claims.
6. Run a small pre-change smoke test of the existing MMP Figure 8 case and existing standalone P3 adapter. Preserve output. Stop if the checkout contradicts the stated P4 PASS or required code is missing.

## 1. Scope: implement a complete *standalone* connected Phase 5

Build three independently testable parts **and their tested connection**:

- **A. Access estimator**: tracked per-page/local-GPU access evidence, monitored VPN selection and update, clear causal semantics, bounded sampling/aging/overflow, and delivery of estimates to the appropriate MMAT way.
- **B. Pure PPC**: process- and VPN-keyed per-GPU access estimates, known current owner, cost/benefit calculation, recent-use/recent-migration handling, deduplicated/serialized decisions, capacity/mapping intentions, and explicit proposal vs confirmed outcome semantics.
- **C. Connected handoff**: observed input → estimator → MMP's `Way.AccessCount` / `AccessKnown` / `MonitoringVPN` → `Prediction.Initiating` / `Candidates[].EstimatedAccesses` → PPC proposal, with the *same process, GPU, VPN, evidence provenance, and ordered trigger identity* preserved throughout.

**Do not stop with A and B passing separate unit tests. C is mandatory for P5 PASS.**

You may make a **small, backward-compatible extension** to `mgpusim/research/libra/mmp/` for a safe, explicit estimator update API, because `Snapshot` is read-only and `Restore` works only on an unstarted predictor; do not misuse `Restore` as a live-update mechanism. Preserve Figure 8, existing output semantics and all P4 tests. Avoid duplicated mutable MMAT state in a parallel estimator.

Keep pure logic in new packages under `mgpusim/research/libra/` (e.g. `estimator/`, `ppc/`, and a narrow `pipeline/` or integration test harness), aligned with the actual project structure. Do not build an entire new simulator, a generic messaging bus, or a large orchestration framework.

**Forbidden this phase:** altering Akita scheduler/timing, page tables, MMU/TLB, PMC, RDMA, migration pinning, source-frame reclamation, CPU first-touch, real PTE prefetch, GPU topology, interconnect, L3, per-GPU GMMUs, or kernel execution. The Phase 3 schema and old traces must remain valid. Trace collection remains off by default. The `GRIT` branch is read-only.

## 2. First create an explicit component contract (before implementation)

Create `docs/libra/05-component-contract.md` with a compact contract table containing **producer, consumer, type, key, meaning/units, unknown behavior, order, lifecycle, and tests** for every boundary. At minimum cover:

| Boundary | Required semantics |
| --- | --- |
| P3 → estimator | Actual `demand_access` observations are post-coalescing/request admission, **not** NVIDIA hardware per-page local-access threshold interrupts; choose and label observed evidence precisely. Do not derive future access estimates from L2-miss count or predicted candidate count. |
| P3 → MMP | **Only actual data L2 `tlb_miss` events** learn, preserving source GPU/CU/PID and original ordering; no L1 hits, merge events, or instruction events unless an explicit experiment requests them. |
| estimator → MMP | A monotonic, ordered update of `AccessKnown`, `AccessCount`, `MonitoringVPN` for a **specified, existing GPU/CU/PID/way**, with explicit selection and replacement rules. No modification to the four-way/four-stride learning algorithm. |
| MMP → PPC | A typed prediction/request carrying PID, requester GPU/CU, initiating VPN vs future candidates, *per-entry* estimated access count (optional), trigger kind, event/request identity and time. Preserve the distinction between proposal and completed prefetch. |
| ownership/cost evidence → PPC | Current page owner (CPU ID 0 or actual GPU IDs 1..N), source of ownership evidence, remote access latency and migration cost **in identical simulation-time units**; unknown owner/cost must be explicit. |
| PPC → outcome handling | `Migrate`, `MapRemotePTEOnly` (logical intention), `NoOp/AlreadyLocal`, `Defer/InsufficientEvidence`, `Reject/OutOfCapacity` as appropriate. No actual owner/mapping/data changes until an **explicitly confirmed** simulated/offline outcome. |
| maintenance → all | Defined order: access count aging, recent-use/migration flag clearing, stale-entry eviction, monitored-way reset, trigger-table maintenance, process/workload reset. Specify whether pending entries survive. |

Give every request and state update a stable causal identity. Define how access-monitor events interleave with the existing `ObserveTLBMiss` (stage 0) and `TriggerPrediction` (stage 1) ordering: if a new intermediate stage is needed, preserve backward-compatible same-event behavior and never reuse a fabricated Phase 3 event ID as an authentic one. Recheck the P4 duplicate-trigger-after-maintenance regression with a monitor update inserted between trigger and retry, so changing the latest-event state cannot accidentally defeat idempotence. Distinguish `(PID,VPN)` page identity from `(GPU,CU,PID)` MMAT learning context and `(PID,VPN,GPU)` predicted demand. Never use VPN alone as a global key. Do not assume same VPN in two PIDs is the same physical page.

Provide a small sequence diagram showing both `ObserveTLBMiss` and access-monitor updates preceding `TriggerPrediction`, then the PPC proposal and explicit outcome. If a synthetic trigger represents a logical stand-in, label it, and keep P3's `P3 PARTIAL` status unchanged.

## 3. Access-count evidence and monitoring (Paper IV-B4, Fig. 11)

**Start with a source capability audit.** Determine whether the current MGPUSim v3 actually exposes per-page **local** access counters and threshold/ring-buffer updates. Do not infer their existence from a field named counter. Record exact source files and proof.

If absent (expected based on P3), implement a **separately named and explicitly documented functional approximation** for standalone testing:

1. Accept explicit causal access-count update events for `(PID, GPU, VPN)` with positive deltas and an evidence label such as `synthetic_counter_threshold` or `tier1_observed_demand_proxy`.
2. In *paper-like sampled mode*, allow a caller-provided threshold crossing only after the relevant page's observed count reaches that threshold; aggregate exactly the threshold delta; handle residuals and monitored-page replacement explicitly. Do **not** generate interrupts or claim existing hardware counters.
3. For the P3 `demand_access` proxy mode, document that events are request sends after coalescing, may include remote requests, may not equal the paper's local-per-page lookup counts, and are therefore **not paper-equivalent**. Default to strict local/owner-known admission (or explicit exclude/unknown status); do not label remote demands as local-count samples.
4. A trace without enough provenance or owner evidence yields **unknown** access estimate rather than fabricated values. Use typed `Known`/`Unknown` or nullable values, not ambiguous numeric zero.
5. Keep prediction separate: predicted VPNs are never counted as observed accesses. The monitor updates only on legitimate evidence available at or before that event.
6. Specify monitor acquisition/selection when an MMAT way first becomes active, what happens to monitored VPN on way replacement, how the selected monitored VPN relates to future prefetched pages, and how monitored counts are routed to that way. The paper under-specifies exact selection/sampling cadence: parameterize and label assumptions.
7. Monitor updates must **not** artificially change `LastVPN`, learned strides, Triggered Table, or the observed-miss dedup ledger. If a monitor was evicted/replaced, stale threshold notifications must not update an unrelated way. Use a monitoring generation/token when needed.
8. Define counter limits, saturation and optional age/decay with explicit policies, never Go integer wrap. Maintain process isolation and correct reset behavior. Test threshold crossings, non-threshold residual, repeated access, hot/cold, monitor replacement, stale event, process reset, saturation and maintenance.
9. If the current source lacks real hardware counter events, **do not insert new simulator instrumentation** to fake them in Phase 5. Genuine event support remains for a later architectural task.

### Mandatory MMP live-update adapter

Implement the **smallest safe API** to apply monitor/access-count updates to an existing way. It should validate source identity, correct way or stable monitor token, monotonic event ordering and bounds, and reject unknown/stale mappings. It must set `AccessKnown` only when supported by explicit evidence. Return structured outcome (`applied`, `ignored stale`, `rejected`, etc.). It must not rely on `Restore` after prediction has started.

After a valid update, `TriggerPrediction` must expose the **updated estimate** on the initiating page and all generated candidates, preserving Figure 8's explicit checkpoint example (`28`). Test unknown-to-known, updated value, stale token, replaced way, zero-known vs unknown, counter saturation, and no mutation of stride predictions.

## 4. Pure PPC state and Equation 2 (Paper IV-C, Fig. 12–13)

Implement a standalone pure decision/state machine keyed by `(PID,VPN)` and scoped to an explicit configured set of GPU IDs; the paper describes up to eight counters, whereas Tier 1 uses actual IDs 1..N. Do not hardcode four GPUs or mistake `GPU 0` CPU bookkeeping for a real Tier-1 GPU.

For each page record maintain (where available): verified current owner (CPU or GPU), per-GPU estimated **future** accesses with known/unknown status, recent-migration and recent-use bits, pending request/decision state, and a bounded lifecycle. A proposed migration is not an observed migration. Distinguish desired action from confirmed completion. Only an explicit outcome may update owner or finalize migration flags; decide how to reserve pending migration coherently in the interim.

Implement Equation 2 using configurable **same-unit** parameters:

`benefit = L_remote * (A_highest - A_source)`

Migrate only if `benefit > migration_cost` (strict `>`), the selected destination is different from the current GPU owner, estimates are valid, capacity/mapping preconditions are known, and no conflicting move is pending. Do not subtract `L_local` silently in this paper-equation mode. Optionally implement a separately labeled sensitivity model with incremental remote penalty, but **paper Equation 2 is the default**.

**First-touch CPU owner:** issue a *logical proposal* CPU→requester first-touch without pretending Tier-1 simulator has a CPU residency pathway. Never execute it in MGPUSim here.

**GPU owner:** find deterministic argmax across **known** per-GPU estimates. Current source estimate must be known for a comparable migration decision; unknown/requester-unknown must return `Defer/InsufficientEvidence` (or a separately labeled explicit policy), not silently substitute zero. If current owner already has the highest demand, do not migrate.

**No profitable migration:** return a *remote-PTE mapping intention* for a valid remote requester, explicitly without data movement. A local requester can be `AlreadyLocal`/`NoOp`. Do not claim the simulator proactively installed a PTE.

**Cost evidence:** Add a configuration/fixture for supplied latencies and costs. Phase 2R's local `68ns`, remote `370ns`, and migration `4,648ns` are bounded Tier-1 **diagnostics**, not universally valid calibrated parameters; their 15.3907 figure uses `(370-68)` incremental penalty, different from raw paper Equation 2. Unit-test the distinction and the strict boundary. Do not blend arbitrary GRIT `40/8` analytical costs with these results.

**Lifecycle and coordination:**

- Deduplicate multiple requests for the same `(PID,VPN)` and serialize decisions for overlapping GPU requests. Do not choose action based on Go-map iteration. Preserve exact request/source identities.
- If another GPU reports demand for the same page, update the correct GPU counter while preserving other GPUs' estimates and page owner.
- A recent-migration guard suppresses ping-pong until maintenance; test the behavior with alternating GPU requests. Do not confuse a pending proposal with completed migration.
- On periodic PPC maintenance, right-shift per-GPU estimates, clear recent-migration bits, reset recent-use bits, evict entries that were already unused in the previous interval **unless pending**, with documented exact order. Ensure bounded storage and explicit eviction/overflow behavior; report unknown after eviction rather than retaining invented stale state.
- Handle duplicate/stale outcomes, timeout/cancel/failure, owner mismatch, page reassignment, unknown owner, insufficient GPU capacity, and invalid PIDs/IDs safely; no speculative data movement or silent owner changes.
- Prioritize deterministic consistency over maximizing migration count. No artificial speedups.

### Mandatory PPC tests

Test CPU-first-touch proposal; GPU-owned profitable/unprofitable/equality; owner is argmax; two/4/8 GPU deterministic argmax/ties; different process same VPN; shared VPN multiple GPUs; unknown estimates; zero-known vs unknown; high counts/saturations/overflow; cost unit validation; current owner update only on confirmation; duplicate requests and late results; pending/cancel/retry; recent migration suppression; right-shift/reset/stale eviction; capacity rejection; no-migrate PTE-only intention preserves owner; process/workload reset. All tests must assert exact action, owner, estimates, and reason code.

## 5. **MANDATORY CONNECTION TESTS** (do not skip)

Create a narrow composition layer or tests that use the **real Phase 4 `mmp.Predictor` and new estimator/PPC**, not test doubles, for these transitions:

1. **Figure 8 bridge:** Restore authentic synthetic checkpoint via existing pre-start `Restore` (only for this fixture), trigger on `0xa2`, verify candidates `{0xa3,0xa4,0xa6}` and per-page count `28`, feed the *actual prediction object* into PPC, verify its per-GPU state and handoff metadata. Never manually replace the candidates with a new list.
2. **Live monitor path:** Start an empty predictor, learn deterministic L2 misses, register a monitored VPN for a selected way, feed an allowed threshold update of a known count, **apply through the MMP update API**, trigger, verify the returned `EstimatedAccesses` field is non-null and exactly equals the updated count on initiating and future candidate entries. Verify the receiving PPC retains the correct PID, GPU, VPN, estimate, and request identity. No `Restore` shortcut.
3. **Unknown path:** Feed a genuine Phase 3 FIR/Transpose/BFS trace (complete manifest required). Without valid count/owner observations, prediction estimates stay `null` and PPC returns an explicit `insufficient_evidence`/other safe outcome. Never force a migration based on zero-filled missing counts.
4. **Cross-GPU coordination:** On the same `(PID,VPN)` create predictions with valid counts from GPU 1 and GPU 2 (and optionally GPUs 3/4). Confirm one global PPC record holds distinct per-GPU demand, the known real owner remains unchanged until a separately confirmed outcome, and Equation 2 selects expected destination. Check same-VPN/different-PID isolation.
5. **No migration / remote PTE intent:** A non-profitable GPU-owned page yields a PTE-only logical intention, while ownership and MMAT learning remain unchanged. It is **not** a completed mapping.
6. **Pending/duplicate lifecycle:** Trigger two overlapping requests, assert a single coherent pending action, then test completion/failure/timeout/retry, maintenance crossing and stale completions. No double migration and no dropped legitimate request.
7. **Ordering and no future leakage:** Replay fixed observed events one by one: estimator observation, L2 miss learning, optional monitor update, trigger, PPC proposal, explicit outcome. Alter **only future suffixes** and assert all prior predictions/decisions byte-identical. Re-run identical streams 5 times; results match exactly.
8. **Noninterference:** On a shared `mmp.Predictor`, new monitor updates and PPC decisions must not alter learned strides, way choices, Triggered Table duplicate suppression, GPU/CU/process identity, or Figure 8. Baseline when adapter/estimation is disabled is exactly Phase 4 output.
9. **Multi-candidate request:** Verify PPC handles the initiating page and each **distinct candidate page** according to page ownership/estimate; do not conflate one request's pages into a single VPN or issue duplicate actions for repeated candidates. Distinguish current demand vs speculative candidates and maintain per-page rationale.
10. **Accounting conservation:** For every input count update and prediction, reconcile admitted/ignored/rejected updates, proposals, pending and confirmed/failed outcomes, count provenance and distinct page identities. Reject impossible state transitions.

Use deterministic synthetic fixtures to prove *meaningful coordination* (a no-migrate case, one beneficial migration proposal, and a conflicting multi-GPU case). Do not require real traces to exhibit migration requests because P4 reported **zero stock trigger events** in its FIR/Transpose/BFS benchmark traces.

## 6. Offline trace compatibility — not Phase 6 replay

Use the unchanged P3 parser and MMP traceadapter (or smallest backwards-compatible extension) to validate that existing complete FIR, Matrix Transpose, and BFS traces still load and learn. Distinguish original P3 `demand_access` proxy from paper-style threshold events. `P3 PARTIAL` still means no genuine far-fault trigger. Only synthetic controlled triggers and stock-migration proxies may be used; they must be clearly labeled, and no fabricated far fault may enter any trace.

Do **not** implement the large Phase 6 offline replay/oracle/baseline CLI yet. A small end-to-end test harness solely for Phase 5 interface validation is authorized. Real traces with absent estimates must produce unknown/defer diagnostics, not impressive-looking predicted access counts.

## 7. Tests, preservation, and output

- First run focused new tests; then repeat deterministic end-to-end connection tests at least five uncached times; include targeted `-race` tests for independent pure packages if relevant.
- Run `go test -mod=readonly -count=1 ./...` **separately** from `akita/` and `mgpusim/` and record exit codes/raw logs. Re-run original P2/P2R MMU, TLB, allocator, migration and dirty-page reproducers; P3 parser/attribution; P4 MMAT/Triggered Table/Figure 8 and trace adapter; original 2-/4-GPU FIR correctness runs.
- Keep original Phase 2/2R/3/4 evidence and source unchanged except the smallest explicit, tested MMP live-update extension. Do not modify simulator timing/architecture. Do not change any test only to hide a failure.
- Save evidence to **fresh** `results/libra/p05/` (commands with environment, exact inputs, test matrices, logs, machine-readable connection traces/summary); produce a human-readable `docs/libra/05-ppc-spec.md`, `docs/libra/05-component-contract.md`, and update `docs/libra/STATUS.md`. Keep result taxonomy: unit/synthetic, offline observed, timed baseline regression, not timed LIBRA.
- Document every assumption, especially hardware access-counter threshold/interrupt availability, monitored VPN choice, 8-bit/10-bit inconsistencies in the paper's storage discussion, capacity/aging decisions, and exact semantics of owner snapshots and costs. Distinguish **PPC proposed** vs **simulator confirmed** outcomes.

### Final acceptance gate — only report `P5 PASS` if ALL apply

1. Standalone access estimator and PPC pass their own complete state-machine/unit tests.
2. A real, backwards-compatible MMP live-update interface is exercised; Phase 4's `AccessKnown=false` for absent evidence is preserved.
3. **End-to-end Phase 4 MMP → Phase 5 PPC integration** passes all ten connection scenarios above, including real candidates, live updated non-null estimated counts, correct page identity, and multi-GPU arbitration.
4. Synthetic input cannot leak future information; unknown evidence cannot silently become zero or trigger migration.
5. CPU first-touch, no-migrate PTE-only, and migrate decisions are **logical only** and cannot mutate actual MGPUSim state.
6. Figure 8 and P3/P4 adapter semantics remain unchanged; no fabricated genuine far faults or active prefetches.
7. All focused, repeated, race (when applicable), full Akita/MGPUSim and original FIR correctness tests pass, with raw evidence saved.
8. No shared simulator migration, frame reclamation, pinning, page tables, TLB hierarchy, or scheduler is changed.
9. Documentation clearly explains all new interfaces, configured assumptions, costs/units and remaining blockers.
10. Source branch stays `LIBRA`; no commit, branch switch or GRIT merge.

If any essential connection cannot be made without a large simulator change, **do not mark P5 PASS**. Report exact failing test, missing evidence and smallest proposed repair; complete independent safe work, then stop. A correct coordinator with no validated MMP handoff is **P5 PARTIAL**, not PASS.

### Required final Codex response

```
Phase: 5 — Standalone access estimator + PPC + validated MMP handoff
Branch / HEAD / git status:
New/modified files:
Exact component contracts:
Access evidence source and limitations:
Figure 8 regression:
Live MMP count update and PPC handoff (actual values and IDs):
Equation 2 positive/negative/equality tests:
Cross-GPU arbitration and pending outcome tests:
P3 real-trace unknown handling:
All 10 connection tests (PASS/FAIL/BLOCKED with evidence):
Focused tests / repeated tests / race / both full Go suites / FIR verifiers:
Raw evidence paths:
Remaining blockers (far-fault, pinning, old-frame lifetime, CPU ownership, PTE-only prefetch, hierarchy, timing):
Scientific classification:
Gate: P5 PASS / PARTIAL / BLOCKED / FAIL
Next recommendation: Phase 6 offline shadow replay only if P5 PASS
```

**STOP after Phase 5. No Phase 6, no shadow/timed simulator integration, no active migrations, and no published speedup claims without explicit additional approval.**
