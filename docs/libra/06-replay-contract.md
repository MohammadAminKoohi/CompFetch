# Phase 6 replay contract — before implementation

Entry: LIBRA at a7a0f860456d52b082a8dec9c9cf44015512eb30, with uncommitted P5
work preserved. P3 PARTIAL, P4 PASS and P5 PASS remain historical gates. The
pre-code entry suites and Figure8/live connection test pass (p06/entry-commands.json).
Go1.22.2, MGPUSim v3, local Akita v3.0.0-alpha.31/../akita remain unchanged.
Initial full status/diff/stashes and 5225 file hashes are in p06/initial.json.

## Actual interfaces and ownership

| Producer → consumer | Actual API/types | State, identity, unknown and order contract |
| --- | --- | --- |
| Input → adapter | trace.Read; traceadapter.ReplayFileWithHooks; pipeline.Connection.TraceFile | Strict P3 JSONL plus complete manifest and an explicit SHA256 binding envelope. Original consecutive event IDs/time/request/root/GPU/CU/PID/VPN/write/path retained. No sorting or fabricated P3 records. |
| Adapter → learning | mmp.Event; ObserveTLBMiss, pipeline afterLearning | Actual selected L2 misses only (default vector+scalar). MMP owns four-way/stride state. Monitor acquired after learning. |
| Local evidence → estimator | estimator.Observation{Page,Origin,Cause,Delta,Owner,Label}; Connection.Observe | Optional proxy admits only causally owner-known local sends; default none. Explicit synthetic fixture observations are separate operations, not authentic P3 records. Observe then Drain applies proven threshold units to the existing predictor. |
| Estimator → MMAT | MonitorToken, ApplyAccessUpdate; AccessKnown/AccessCount/MonitoringVPN | Stable source/way/VPN/generation; residual starts at acquisition. No miss-count or candidate-count estimates, no future backfill. |
| Trigger → PPC | TriggerPrediction → actual mmp.Prediction → Connection.Handoff → SubmitPrediction → Batch/Decision | Source, event/request/time, nullable initiating/future counts, way/depth and monitor provenance preserved. No reconstructed LIBRA candidate list. none, stock_migration_trigger_proxy and synthetic_first_miss remain distinct. |
| Ownership/capacity/cost → PPC | Ownership{Page,Owner,Cause,Evidence}; Capacity{GPU,FreePages,CanMap,Cause,Evidence}; Costs{Remote,Migration,Evidence} | Page=(PID,VPN); demand=(PID,VPN,GPU); CU learning=(GPU,CU,PID). Unknown is null; CPU0 is logical owner only. Costs absent by default; same-unit raw Equation2, never implicit302ns or GRIT40/8. |
| Proposal → outcome | Decision, Connection.Outcome/Coordinator.Resolve; Coordinator.Resume | Migrate/MapRemotePTEOnly proposals never change owner. Explicit offline success/failure/timeout/cancel handles exact IDs; FIFO waiters resume without replacing estimates. No simulator call. |
| Maintenance/reset | Connection.Maintenance/ResetProcess/Reset | P5 validated order/preflight retained. Explicit causal operation stamps; fresh connection for every independent run; failed input is discarded. |

The replay package will own only bounded input/output accounting, comparison
adapters, descriptive scoring and a separate analytical baseline state. It will
not own a second MMAT or PPC implementation. Narrow optional pipeline callbacks
may expose before-record/after-learning boundaries; legacy TraceFile must delegate
with empty options and preserve P5 behavior. Counterfactual mode suppresses only
consumption of *observed* owner snapshots, keeping them in audit as observations;
its separate explicit hypothetical owners enter PPC through Owner/Outcome.

## Order and modes

For a P3 record: context/bound check → log original record → explicit before
sidecar operations → native owner snapshot / optional local-send evidence →
actual L2 learning → monitor acquisition → explicit after-learning sidecar sample
→ selected trigger → actual MMP/PPC handoff → explicitly enabled logical outcomes.
All derived operations retain the enclosing sequence/time and use distinct labeled
operation IDs. A fixture cannot be backdated. Same-event post-trigger monitoring
remains invalid. Sidecars are ordered, bounded, origin=synthetic_fixture and stages
before/after_learning/after. Synthetic fixtures directly call the existing
Connection Learn/Observe/Trigger/Outcome APIs; they never masquerade as P3 JSONL.

- observed_shadow / observed_trace_shadow: causal P3 owners only, no synthetic
  inputs/outcomes/cost assumptions. Supplied measured cost evidence is explicit.
  Missing count/owner/cost/capacity/map support defers. Stock trigger absence is
  INSUFFICIENT_TRIGGER_EVIDENCE, not poor migration performance.
- synthetic_fixture / synthetic_unit: separately typed explicit inputs and optional
  checkpoint (Figure8 before first event), owners/capacities/counts/costs. Explicit
  trigger and outcome operations only; source/time provenance never relabeled.
- counterfactual / analytical_counterfactual: fixed exogenous selected data demands,
  identical explicit placement/capacity/cost/completion assumptions per policy.
  Observed maps/RDMA/migrations are not outcomes of the hypothetical policy.
  Conservative source retention is default; ideal reclaim is a separate sensitivity.
- oracle_bound / offline_oracle_upper_bound: post-hoc finite-horizon exact minimum
  of the declared simplified remote-plus-migration cost, with future information.
  Never connected to online MMP/PPC inputs. Shared-capacity coupling unsupported by
  an exact bounded solver must fail explicitly, not claim a feasible oracle.

Every demand is accounted at its current logical owner before a policy's optional
move after that reference. All policies share this ordering and zero-service-time
completion abstraction. Local cost=0 in this explicitly remote-plus-move objective;
remote cost uses the supplied raw remote latency. Writes retain exclusive-owner
semantics; no replication. Missing owners/costs are reported, not zero-priced.
On-touch moves after eligible remote demand; access-counter uses a named threshold
and resets per-page counters on move. LIBRA alone uses actual MMP/PPC decisions.
No_migrate, on_touch and access_counter are analytical comparators, not GRIT/Forest.

## Prediction scoring

All three predictors see the same selected L2-miss stream, authentic order and
MMP-accepted triggers. Baselines are separate next-page/last-single-stride adapters;
actual LIBRA predictions always reach PPC intact. Candidate budget defaults4.
A smaller configured budget sets the MMP depth threshold to ceil(100/budget),
recorded explicitly; no post-hoc padding/truncation changes its PPC input.
Initiating demand is excluded from future-candidate scores.

Default horizon: next8 selected L2 observations with the same GPU/PID, optional
seconds bound; CU is retained as prediction origin, use can be any CU on that GPU.
Episodes keyed by (model,PID,GPU,VPN,first-issue-ID). Overlapping predictions for
an unresolved episode are repeats, not independent useful pages. Episode ends at
first future use or horizon; reissue after end creates a new episode. Tail windows
without a full event/time horizon are censored by default. Previously observed
pages may legitimately recur; their already-seen count is reported separately.
Offered=unique episodes+overlapping repeats; unique=scored+censored;
scored=hits+never-used. Report hit/scored and Wilson95% interval as descriptive,
with correlation/small-sample caveats. Invalid/internal MMP attempts are separate
from emitted valid candidates. Scoring and oracle run only after online output
has been fixed; future-suffix changes may change scores but never prior decisions.

## Bounds, publication, tests and stop

Default input100000 records, output500000 records; finite supported upper limits
and per-file byte bounds. Fresh output directory only; INCOMPLETE marker written
first, final metrics only after strict full trace+manifest/hash verification and
successful accounting. Cancellation/parse/hash/output-limit errors leave FAIL or
INCOMPLETE with no successful metrics. Deterministic iteration; independent fresh
state per run; no host sleeping or simulator events.

P6-C01..C16 will assert exact interface values, Figure8, live/proxy evidence,
unknowns, coordination/outcomes, PTE-only, maintenance/retries, reset isolation,
bounds/selections, no future leakage/oracle separation, fair policy inputs,
episode denominators, invalid input/interruption, resource/repeatability,
previous phase regressions and disabled noninterference. Preserve any new failing
reproducer before repair. Run five repeats, seven real P3 traces in four explicit
modes, synthetic pattern families and policy scenarios, race/full suites/FIR.
No timed LIBRA speedup/coverage claim. Phase7/8 architectural repairs are proposals
only in 06-integration-readiness.md. STOP after Phase6 for user review.

## Implemented lifetime clarification

Process/workload resets close diagnostic baseline/score epochs as well as the
existing P5 components. Epochs are offline bookkeeping, not fake architectural
metadata. Fixed counterfactual owner/capacity scenarios require a separate fresh
run at such boundaries; in-stream analytical resets are explicitly rejected.
The default no-model synthetic connection supports process/workload reset and
same-PID reuse. No cross-lifetime prediction credit or stride training is allowed.
