# LIBRA Phase 6 — Reproducible Offline Shadow Replay, Baselines, and Integration Readiness

**Execution status:** instructions for Codex; this file does not constitute a completed Phase 6 experiment.  
**Scope:** Phase 6 ONLY. No timed LIBRA, no simulator migration-policy change, no Phase 7 changes.  
**Project:** existing local MGPUSim v3 + Akita on branch `LIBRA`.  
**Reference:** `LIBRA_CODEX_ROADMAP.md`, §9, plus `docs/libra/{03-event-schema,04-mmp-spec,05-component-contract,05-ppc-spec,STATUS}.md`.  
**Paper:** LIBRA, ISCA 2026, particularly §IV (MMP/PPC), §V (methodology), §VI (metrics and ablations).  
**Gate to enter:** P5 PASS, explicitly authorized by user. Historic P3 PARTIAL is NOT converted to PASS.

## 0. Non-negotiable objectives

**Implement a real, deterministic, explainable offline runner that composes the *existing* Phase 3 tracing, Phase 4 MMP, and Phase 5 estimator/PPC exactly as they are actually implemented.** Prove that policy results are causal, accounting-consistent, and comparable to baselines under stated assumptions. Produce sufficient evidence to plan (but **not perform**) timed integration.

This is a *shadow/offline analytical replay*, not a hardware prefetcher and not a change to GPU execution. The replay records candidate predictions, logical proposals, and optional **explicitly simulated logical outcomes**; it never asserts that a PTE or data page moved in MGPUSim. Never report page-prefetch coverage or GPU kernel speedup from this replay. Do not label offline replay as paper reproduction.

**Scientific result categories (required in every output):**
- `synthetic_unit`: constructed tests and patterns;
- `observed_trace_shadow`: authentic Phase 3 trace plus passive MMP/PPC (no simulated owner change);
- `analytical_counterfactual`: same fixed observed *demand* sequence re-evaluated under an explicitly specified hypothetical policy model;
- `offline_oracle_upper_bound`: uses future references only for an upper-bound evaluation, never for genuine LIBRA predictions;
- `timed_mgpusim_baseline`: only the existing unmodified FIR timing regression; never a LIBRA result.

## 1. First inspect and lock the interfaces — before editing

1. Read `LIBRA_CODEX_ROADMAP.md` (especially §§0, 9–13), `docs/libra/STATUS.md`, all prior phase reports, and the attached LIBRA PDF if available. Report exact working-tree status, branch, HEAD, Go/module versions. Do not switch branches, merge GRIT, reset, clean, stash, rewrite history, upgrade dependencies, or commit without permission. Never overwrite user-untracked files.
2. Review these exact existing modules (verify paths at runtime):
   - `mgpusim/research/libra/trace/{schema,collector}.go`
   - `mgpusim/research/libra/mmp/{mmat,predictor,triggered_table,monitor}.go`
   - `mgpusim/research/libra/mmp/traceadapter/adapter.go`
   - `mgpusim/research/libra/estimator/estimator.go`
   - `mgpusim/research/libra/ppc/{types,coordinator,lifecycle}.go`
   - `mgpusim/research/libra/pipeline/pipeline.go`
   - Phase 5 test and result artifacts.
3. Record a **real interface inventory**: `pipeline.New`, `Connection.TraceFile/Learn/Observe/Trigger/Handoff/Owner/Capacity/Outcome/Maintenance/ResetProcess/Reset`, estimator monitor/token contract, actual `mmp.Prediction` fields, PPC `Batch`, `Decision`, `Outcome`, and cost types. Do not reimplement or fork MMP/PPC. An adapter may translate between established types but cannot silently rewrite the prediction/counter logic.
4. Confirm baseline `go test -mod=readonly -count=1 ./...` passes in both `akita/` and `mgpusim/` BEFORE coding. Re-run exact Figure 8 test and at least one real Phase 5 connection test. Capture command, exit code, raw log.
5. Inventory existing complete Phase 3 trace+manifest pairs, their page size, PID/GPU/CU, the number of L2 **data** misses, owner events, native `migration_trigger` events, and available monitor proxy evidence. **Known evidence:** FIR data L2=11, Transpose=52, BFS=29; reported native migration triggers=0 in those traces. Verify this, do not assume more events.
6. Review `GRIT` read-only: `git show`/`git ls-tree` if available. Inspect analytics and tests to reuse *methodological ideas*, NOT to copy arbitrary GRIT 40/8 costs, relabel its faults as LIBRA far faults, or assume its traces have CU IDs. Do not merge the branch.
7. Write `docs/libra/06-replay-contract.md` **before** coding: observation sources, identity fields, event ordering, unknown handling, mode semantics, costs/owners/capacity, policy decision semantics, report denominators, stopping rules. If two source interfaces disagree, resolve with a minimal adapter and a regression test, not a parallel implementation.

## 2. Mandatory end-to-end causal graph

```text
STRICT Phase 3 JSONL + manifest (authentic ordered data)
  |-- demand_access + owner snapshots (optional monitored-local proxy evidence)
  |-- L2 data tlb_miss --> existing MMP ObserveTLBMiss (per GPU/CU/PID)
  |                            --> valid-way selection / monitor registration
  |-- eligible local observation --> existing estimator Observe/Drain
  |                            --> existing live MMP ApplyAccessUpdate
  |-- selected trigger mode (none | stock proxy | synthetic first miss)
                               --> existing MMP TriggerPrediction
                               --> actual emitted initiating+future entries
                               --> existing PPC SubmitPrediction
                                 + explicit causal owner evidence
                                 + explicit calibrated/synthetic cost evidence
                                 + explicit capacity and mapping-support evidence
                               --> PPC logical Decision/Batch
                               --> optional explicit OFFLINE outcome engine
                               --> PPC Resolve/Resume and separate modeled state
  |-- single deterministic audit + accounting + diagnostics
```

Each independent replay/policy run MUST create a fresh or provably fully reset MMP + estimator + PPC + pipeline; process/workload resets must not leak monitor tokens, recent-migration flags, duplicate ledgers, pending decisions or ownership into another run. A failed/partially parsed trace cannot be resumed with dirty state and presented as a new complete run.

The ordering within an event, including before-record owner/observation, learning, monitor acquisition, sampled updates, triggering, PPC handoff, and optional outcome, must match established Phase 5 contracts. Never process a full trace to learn before replaying its earlier predictions. Every decision at event `t` must be invariant to changes only in future trace suffix, except separately named *post-hoc scoring* and the labeled oracle.

**Critical wiring requirement:** use `pipeline.Connection` and its `TraceFile`/`Handoff` path, or a narrowly justified wrapper. Do not bypass Phase 5 by constructing PPC inputs manually from VPN lists. The exact `mmp.Prediction` object (including nullable count and monitor provenance) must reach PPC. Validate this with an end-to-end test that uses the actual P3 trace adapter.

## 3. Runner and configuration (do not confuse CLI with production simulation)

Create `mgpusim/cmd/libra-replay/` (or minimal equivalent) and reusable `mgpusim/research/libra/replay/` if necessary; prefer a small CLI calling tested existing packages. Add `scripts/libra-phase6.py` and report generator only when they reduce repetition.

Required CLI inputs:
- `--trace`, `--manifest`, `--format=benchmark|controlled` (only strict complete P3 manifests; no raw unverified JSONL).
- `--mode=observed_shadow|counterfactual|synthetic_fixture|oracle_bound`; oracle disallowed for live or ordinary LIBRA decisions.
- `--trigger=none|stock_migration_trigger_proxy|synthetic_first_miss` (exact Phase 4 labels; **no `far_fault` unless authentic**).
- `--selection=data|vector|scalar|instruction|all` with default `data`.
- `--estimator-evidence=none|tier1_observed_demand_proxy|synthetic_counter_threshold`; synthetic inputs must be supplied explicitly via separate fixture, never auto-generated from predictions.
- `--policy=libra|next_page|single_stride|no_migrate|on_touch|access_counter|oracle_bound` (use separate policy adapters; names precise; these are *analytical* baselines).
- Configurable `--future-window-events`, optional `--future-window-time`, `--candidate-budget`, `--max-records`, `--max-output-records`, `--costs`, `--owner-input`, `--capacity-input`, `--maintenance-input`, `--out` as appropriate. Avoid flag proliferation if config JSON is simpler; record all effective values.

Every run writes a full normalized effective-config JSON, input/manifest hashes, commit/dirty status, evidence class, result schema version, decisions/events CSV or JSONL, metrics JSON, and a final PASS/FAIL/INSUFFICIENT_EVIDENCE classification. Refuse unknown flags, invalid schema, stale manifest, truncated traces, bad ownership provenance, invalid units, and unbounded outputs. No hard-coded `/home/ali/` absolute paths. CLI returns nonzero if a required run is invalid; do not produce a successful-looking summary from a failed partial replay. Handle interruption/aborted run with explicit incomplete markers. Ensure complete trace integrity is validated *before* any success result is committed (a temporary output is fine).

Mode names and labels must appear in every result and downstream chart/table. Do not treat different modes as interchangeable.

## 4. Explicit data/evidence contract — no accidental invented ground truth

**Identity:** authoritative page key `(PID, VPN)`; learning key `(GPU, CU, PID)`; demand key `(PID, VPN, GPU)`; original event/request/monitor generations and causal order preserved. Logical ownership never inferred from VPN ranges, requesting GPU, or pointer address. CPU ID=0 is not an actual GPU request source.

**Observed-shadow mode:** consume ONLY causal observations present in P3. If owner, requester estimate, source estimate, capacity, or mapping support is absent, the correct result may be `defer`. Zero proposals is not failure of the algorithm, and must not be disguised as a successful evaluated migration policy. Do not supply costs or synthetic counts implicitly. All `null` values stay unknown.

**Explicit fixture mode:** user-provided synthetic owner/capacity/cost/access evidence can exercise the full pipeline, but each record must carry `origin=synthetic_fixture` and an explicit causal timestamp/sequence. No backdating fixture state after a relevant decision. Never mutate P3 records to add observations or claim fixture owner is measured ownership.

**Counterfactual mode:** provide a **separate** per-policy logical ownership/capacity/translation/migration state machine for analytical comparisons. Do not overwrite observed P3 owner events with hypothetical owner outcomes. If feeding counterfactual state to PPC, declare it as hypothetical and avoid interpreting later recorded `pte_map`, `migration_complete`, and `remote_access` as outcomes *under the new policy*. Demand reference stream is a fixed exogenous approximation; observed timestamps and MSHR interactions would change under actual migration. Distinguish trace-derived demand addresses from hypothetical policy-generated remote accesses and modeled costs. Preserve original demand write/read semantics. Use explicit policy-independent initial placement and capacity assumptions shared across policies. Do not assume optimistic release of the source frame; implement an explicit conservative retention mode, and optionally a labeled ideal-reclaim sensitivity mode, never a real-frame claim.

**Timing/cost:** no timed LIBRA results. For policy decisions, use the existing PPC raw remote latency Equation 2 and same-unit migration cost. P2R bounded `370 ns` remote and `4648 ns` migration are a **fixture-specific scenario**, not universal calibration; incremental `(370-68)=302 ns` is a different diagnostic and must not replace `370` in the paper equation. GRIT demo's 40/8 cost values are arbitrary and must not be silently reused. If cost inputs are missing, emit `insufficient_cost_evidence`; do not default to zero. Summed analytical cost is a modeled metric, not kernel time. For comparing policies, use the **same fixed cost scenario** and clearly say which cost formula is used; sensitivity sweeps should be separate.

**Provenance classes:** `authentic_p3_event`, `tier1_observed_demand_proxy`, `stock_migration_trigger_proxy`, `synthetic_first_miss`, `synthetic_counter_threshold`, `synthetic_owner`, `synthetic_capacity`, `p2r_bounded_serial_fixture`, `oracle_future`. The runner should expose exact values supplied by existing types and add labels as needed; do not misrepresent proxy as hardware counter/interrupt. Unknown counts are not zero.

## 5. Predictor comparison with a defensible scoring protocol

Use at least:
1. Next-page (+1).
2. Single-stride learning on the same per-CU observed L2 data-miss stream.
3. Actual existing multi-way/multi-stride LIBRA MMP (not copied implementation).

Compare under the **same chosen trigger population, same event timeline, prediction candidate budget, valid-page limits, and scoring horizon**. If actual LIBRA emits fewer candidates than budget, do not manufacture extra predictions; report request and candidate volumes and a matched-budget or coverage-vs-budget sensitivity separately. Distinguish initiating page from speculative pages; never count the trigger page as a correct future prediction. Keep per-GPU/PID/VPN identity in issued candidate deduplication; different GPU predictions for same page are not automatically redundant. Distinguish repeated predictions, unique offered candidates, eligible predictions, candidates used within window, never used, invalid, late relative to scoring horizon, and predictions already accessed before issue. Use a precisely documented unique-candidate episode key and end-of-window handling.

A future reference may be used **only after prediction is emitted** to compute offline `future_hit_fraction` (an explicitly named candidate-hit diagnostic); scoring must not change earlier predictions. Use prefix/suffix invariance test. Report separate count denominators and confidence limits when samples are sparse; never rename offline diagnostic `prefetch_accuracy`, `prefetch_coverage`, `timely_coverage`, or `speedup`. Overlapping predictions for the same page should not overcount unique usefulness. Test predictions for read/write streams, process boundaries, page reuse, and zero/negative strides.

Required synthetic pattern families: sequential, +16 stride, negative stride, alternating/multistride, multiple ways/regions, two CUs, two GPUs, shared-page ping-pong, random irregular fixed seed. Paper Figure 8 must remain exact. Include at least one adversarial case where LIBRA is *not* superior; do not game the score. For synthetic strided suitable sequences, show MMP learns and produces useful candidates; there is no requirement that it beats every baseline on every workload.

Required actual P3 traces: FIR (five runs if available), Matrix Transpose, BFS. Confirm exact input/manifest locations. When native trigger mode has zero triggers, report zero requests and `INSUFFICIENT_TRIGGER_EVIDENCE` rather than substituting synthetic triggers automatically. Run a separate labeled synthetic-first-miss experiment to characterize the predictor on the exact same observed streams. Report how sparse L2 misses affect statistical interpretation. Do not score truncated end windows as failures by default; report them separately and show an alternative sensitivity if helpful.

## 6. Migration-policy comparison: honest counterfactual simulator

Compare analytical policies under a **common fixed reference stream and identical initial owner/capacity/cost assumptions**:
- `no_migrate` (remote access baseline);
- `on_touch` (migrate on eligible first remote demand; respects modeled constraints);
- `access_counter` (specified threshold, per-GPU/page, threshold accounting);
- `libra` (existing MMP/PPC outputs, if evidence permits);
- `oracle_bound` (optional future-aware upper bound, never part of actual LIBRA).

You may reuse logic ideas or golden test patterns from GRIT's demo, but do not represent this as an exact GRIT policy without proof, and do not change GRIT code by default. If there is a meaningful duplication comparator, make it a separate optional analytic mode with coherent read/write invalidations and separate provenance, not a one-line fake GRIT switch.

For each reference, define source GPU, destination, last known/assumed owner, exact demand access count, migration count, remote count, logical PTE-map intentions, bytes moved *if modeled*, canceled/conflicted proposals, capacity effects, and net modeled cost. Define how read-only vs write demand is treated. Account for PPC `Migrate`, `MapRemotePTEOnly`, `NoOp`, `Defer`, `Reject`, proposal confirmation, `Resume`, and maintenance. Never convert a `Defer` into an automatic `NoOp` and silently omit its opportunity cost. Distinguish **proposal**, **hypothetical confirmed move**, and **real observed migration**. Logical outcomes and ownership changes must be applied only through the existing PPC `Resolve` contract, not by directly editing internal state.

A migration proposal must not automatically complete in observed-shadow mode. In a separate counterfactual experiment, immediate confirmation is allowed only as an explicitly declared **zero-service-time abstraction**, not as a timed migration. An optional analytic transfer-latency model can place completion later, but must not claim to emulate MGPUSim contention. All counterfactual policies must use the same declared completion abstraction. If the expected time order breaks due to hypothetical delays or trace events no longer matching ownership, label the comparison as illustrative rather than correcting the trace to match predictions.

**Oracle:** allowed future references for retrospective scoring only. Define finite horizon until next migration or analysis boundary, and report that oracle has infeasible information. It may be an *offline bound* for a simplified cost objective, not automatically an upper bound on full simulated throughput. Require tests in which LIBRA's decision can differ legitimately from oracle.

## 7. Cross-component integration tests (must use real Phase 4+5 objects)

Implement all of the following and preserve raw golden input, expected output and measured output:

1. `P6-C01`: one verified P3 record traverses parser → traceadapter → actual MMP learn → monitor/estimator update (where evidence exists) → actual prediction → PPC batch; identifiers, candidate roles, nullable count, original request ID, and cause timestamp preserved.
2. `P6-C02`: exactly reproduces Figure 8 via existing predictor with all four entries estimated 28, including PPC receipt, without handcrafted PPC candidate lists.
3. `P6-C03`: synthetic monitored-local count updates (and separately Tier-1 proxy) enter live MMAT count; ensuing prediction carries fresh estimate; older predictions are immutable.
4. `P6-C04`: unknown owner/capacity/count/cost produces accurate explicit `Defer` reasons; never silently inject fixture assumptions.
5. `P6-C05`: two GPUs target same `(PID,VPN)` with different estimated counts; PPC executes Equation 2 and pending/waiter lifecycle, with owner changed only upon declared logical outcome.
6. `P6-C06`: no-migrate branch emits PTE-only **intention** while owner remains unchanged; no real PTE is installed.
7. `P6-C07`: duplicate fault/prediction suppression across maintenance, one executable decision and accounting-conserved retries; preserve P4 fix.
8. `P6-C08`: process reset, same VPN reused by new PID, monitor generation invalidation, no cross-process forecast or owner leak.
9. `P6-C09`: candidate budget, bounds, negative strides and per-CU ordering; no fabricated instruction/data conflation.
10. `P6-C10`: oracle cannot influence online predictions; prefix/suffix test changes suffix, prior predictions and logical decisions byte-identical.
11. `P6-C11`: policy comparison under identical initial page placement, demand stream, unit costs, capacity constraints, and hypothetical outcome semantics.
12. `P6-C12`: duplicate/page candidate scoring attribution: initiating demand not credited, no overcount of predicted pages, report incomplete windows.
13. `P6-C13`: invalid/truncated manifests, malformed JSONL, wrong hash/units, and interrupted replay fail closed with no successful-looking final report.
14. `P6-C14`: bounded memory/output, deterministic seeds and iteration order, stable artifacts across five identical synthetic replays.
15. `P6-C15`: previous P2R and P3 correctness tests, Phase 4 Figure 8 and duplicate-trigger regression, Phase 5 all ten connections continue passing.
16. `P6-C16`: disabled replay causes no simulator page ownership, PTE, memory operation, transfer, or simulated-time side effect. No production simulator hook required.

Tests must assert exact semantic outcomes, not only JSON file existence or nonzero line count. Separate synthetic vs observed checks. Add focused regression tests for every discovered bug before repairing it; never weaken existing assertions.

## 8. Experimental matrix and hard resource limits

The minimum matrix:

| Family | Input | Trigger | Evidence | Report |
|---|---|---|---|---|
| P6-SYN | 8 synthetic pattern families | explicit synthetic | explicit owner/counter/cost/capacity | all policies + oracle diagnostic |
| P6-OBS | Complete FIR/MT/BFS P3 traces | `none` | observed only | natural learning, zero predictions when no trigger |
| P6-OBS-STOCK | same complete traces | stock migration proxy | observed only | zero where no trigger; never paper far-fault |
| P6-SENS | same real traces | `synthetic_first_miss` | observed only | predictions + unknown/defer counts, future-hit diagnostics |
| P6-PROXY | same traces | synthetic first miss, explicit | opt-in local demand proxy | count evidence where eligible, NOT hardware samples |
| P6-CF | controlled shared-page synthetic demand trace | synthetic logical trigger | identical fixed owner/cost/capacity fixtures | analytical policy comparisons |
| P6-FIG8 | exact paper example | explicit Figure 8 trigger | 28 synthetic checkpoint | exact bridge to PPC |

Do not synthesize ownership or counter events into real P3 traces to increase observed coverage. Keep synthetic *sidecar evidence* separately typed. If an experiment cannot be meaningful, report `INSUFFICIENT_EVIDENCE` with missing inputs and counts instead of treating zero as performance.

Resource control: start with a tiny unit fixture and one FIR trace; then MT and BFS. Respect the existing Phase 3 strict trace manifest and bounded collector. Max-record and max-output bounds, fixed seeds, deterministic output sorted only for **reporting** (never reordering causal input). Avoid 23-workload, 32-GPU, or huge record experiments. No host sleeps to influence timing.

## 9. Instrumentation, logs, and conservation checks

The runner must emit enough audit information to diagnose *why* every observed or hypothetical decision occurred:
- original event ID/time, process, GPU/CU, VPN, access type, real observed event type, trigger provenance;
- MMP selected way, stride probabilities/depth, predicted candidates, individual count and source-provenance;
- owner/capacity/map support evidence and timestamp, current owner and competing GPU forecasts;
- remote/migration cost input, units, equation value, threshold boundary, action and reason;
- PPC batch/decision ID, pending/outcome ID, logical owner before/after and outcome provenance;
- per-policy modeled demand remote accesses, migrations, mapped PTE intentions, rejected/deferred decisions, and synthetic outcome assumptions;
- future-window scoring fields, distinct from online decisions.

Conservation assertions: emitted candidates = eligible + invalid + duplicate/suppressed by explicit definitions; proposed actions never exceed valid decision entries; confirmed logical migrations require prior unique proposals; observed actual migrations come only from P3 events; reported bytes and cost arithmetic are nonnegative and consistent; unresolved waits/reservations/decisions are explicitly reported at termination; zero future lookahead on online path. If strict equality is inappropriate for a category, use explicit equations and separate populations; do not force fundamentally different metrics to match.

## 10. Repeatability, regression, and noninterference

1. Re-run five identical synthetic replay fixtures; require byte-identical normalized output and matching decision streams. If differences occur, find and fix cause in **replay implementation**, not the simulator event scheduler.
2. Replay all five complete FIR traces and report their observed order/timing differences separately; do not demand their raw traces be identical. Compare per-CU data L2 streams and predictions where inputs match.
3. Do a prefix/suffix causality test: change only events after time/event `T`, prove all online decisions through T unchanged (excluding retrospective score).
4. Re-run full `go test -mod=readonly -count=1 ./...` independently in `akita/` and `mgpusim/`. Run P2R migration visibility, TLB correlation, allocator rollback, Phase 3 parser/identity, Figure 8, P4 idempotency, P5 ten integration tests; no skipping/deleting/weakening. Run applicable focused `-race` tests.
5. Re-run verified 2-GPU and 4-GPU FIR correctness. Baseline variability is known; do not convert these times into LIBRA speedup. No changes to P3 schema, live hooks, MMU, allocator, TLB, event scheduler, page migration, or memory timing are allowed in Phase 6.
6. Repeat experimental CLI on a clean output path and verify reproducibility; all output file paths relative to project root or explicit output directory.

## 11. Deliverables

Create as needed:
- `mgpusim/cmd/libra-replay/main.go` (standalone CLI);
- `mgpusim/research/libra/replay/` for small testable model and scoring adapters, **not** a second MMP/PPC;
- `scripts/libra-phase6.py`, optionally `scripts/libra-phase6-report.py`;
- `docs/libra/06-replay-contract.md` before code;
- `docs/libra/06-offline-analysis.md` containing methods, results, flags and uncertainty;
- `docs/libra/06-integration-readiness.md` containing the Phase 7/8 blockers and minimal proposed repairs;
- update `docs/libra/STATUS.md` without rewriting historical P3 PARTIAL, P4 PASS, P5 PASS;
- `results/libra/p06/` with raw commands/exit codes, config manifests, input hashes, trace/fixture logs, per-policy decisions, unit matrix, diagnostic summaries, full test outputs, failure reproducers and complete artifact inventory.

Required `06-integration-readiness.md` table, with **evidence** and a proposed smallest validation experiment for each:
1. Authentic paper-equivalent far-fault trigger absent; propose where to detect it in the existing P3 MMU path, what should generate it, and how distinguish it from normal L2 miss / current migration_trigger; do not implement.
2. Hardware per-page local access counters/threshold interrupts absent; assess whether non-intrusive timed instrumentation can approximate them, and its limitations relative to paper; do not implement.
3. Proactive PTE-only prefetch absent; demand-mapping is not proactive and produces no proof of prefetch completion; propose a zero-owner-change timed microtest for future phase.
4. Repeated migration blocked by pinning; old-frame lifetime/reclamation unproven; propose a coherent combined state machine, safe release condition, in-flight references, cache/TLB invalidation tests, capacity accounting and a ping-pong test. **Do not remove pinning now.**
5. CPU initial residency and first touch absent; identify required storage/network/driver functionality for paper-fidelity; no fake CPU ownership.
6. TLB hierarchy and per-GPU GMMU/page tables different; distinguish Tier-1 functional results from paper architecture; do not add fake L3.
7. Topology/latency differences (v3 PCIe-ish vs paper NVLink 300 GB/s), 64 CUs vs 108 SMs, page size/caches/DRAM limit: list config deltas and future calibration tests.
8. Timing uncertainty: report known FIR variation and its implications; propose a dedicated deterministic event-order diagnostic before comparative speedups; do not rewrite scheduler.
9. Published policy baselines: current GRIT demo is analytical, not timed; Forest and others may be unavailable; list which are verifiably implemented, missing, or obtainable from authors.
10. Benchmark fidelity: list paper workloads, versions, input dimensions, GPU partitioning, page placement, dataset availability and which of FIR/MT/BFS are actual current pilot traces. Do not claim 23 matched workloads.
11. Remaining Phase 5 assumptions: monitor selection (first learned vs prefetched), threshold4 in tests, 8-bit vs 10-bit wording, count replacement across CUs, Triggered Table maintenance interval, PPC demand estimate replacement/ties, absent resource delays. Assess potential sensitivity; no unapproved tuning.
12. Verification of active integration interface: translate `Decision{Migrate|MapRemotePTEOnly|NoOp|Defer|Reject}` to proposed future simulation-side event contract, with ack/failure/timeout/cancel and duplicate/late behavior. **Draft only**, no active integration.

Prioritize the dependency order: **Phase 6 offline validation → Phase 7 *limited* shadow with explicitly labeled synthetic/stock trigger if authorized → separate architecture-enablement gate for genuine trigger/counters and safe migration/PTE operations → Phase 8 timed active prefetch → Phase 9 pilots → Phase 10 calibration → Phase 11 reproduction**. A complete paper-equivalent Phase 7 may require genuine fault triggers; label limited shadow as Tier-1 and partial until resolved. Full Phase 8 must not start without the identified prerequisites.

## 12. Exit gate (be strict)

**P6 PASS — Offline shadow replay validated** only if:
- The CLI uses the *existing* P3 parser, P4 predictor and P5 estimator/PPC rather than shadow replicas;
- causal trace-driven interface data remains intact with exact source/IDs/counts/provenance;
- `none`, stock proxy, and synthetic trigger modes are distinct and honest;
- observed-only runs defer unknown evidence without invented owners/counters/costs;
- counterfactual runs are separate and fully specify fixed initial state, costs, ownership, capacity, completion assumptions;
- prediction scoring is correct, matched and appropriately named, with no future information entering online decision logic;
- analytical baseline/oracle comparisons have identical declared cost/demand conditions and are not called GRIT/Forest timed performance;
- Figure 8 and all 16 required cross-component scenarios pass;
- deterministic synthetic repeats stable, all regressions and full suites pass, FIR results correct;
- documents, raw evidence, manifests, and future integration blockers provided.

**P6 PARTIAL:** Useful offline replay works, but key results lack valid trigger/evidence or an essential comparison cannot be supported; clearly delimit exactly what passed.  
**P6 FAIL/BLOCKED:** causal/provenance violation, untestable real MMP→PPC interface, invalid results, data corruption, or regressions.

**Never call zero proposals from authentic P3 traces a LIBRA performance failure** if no genuine triggers and no owner/count evidence exist. Equally, never claim success merely because a synthetic fixture made a migration proposal. Neither constitutes actual timed LIBRA.

## 13. Final Codex response and stop

Report: branch/HEAD/dirty files; source changes; exact commands; P6-C01..C16 outcomes; Figure 8; real P3 trace findings (including zero native triggers); synthetic pattern metrics and candidate windows; policy and oracle results **with units/provenance**; modeled limitations; trace and CLI reproducibility; full Akita/MGPUSim/FIR regressions; any bugs fixed; required unblockers now vs later; Phase 7 readiness verdict. Link `docs/libra/06-offline-analysis.md`, `06-integration-readiness.md`, and `results/libra/p06/` evidence.

**STOP after Phase 6.** No Phase 7 integration, no changes to the live event protocol, no frame reclamation/unpin, no real PTE prefetch, no new MMU/GMMU, no paper-performance claims, no branch switch/merge/commit without approval.
