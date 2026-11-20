# Phase 7 live shadow contract

Pre-implementation audit, 2026-10-30, after verified checkpoint
`819781cb005fec69cde931134d7c4480c3a25d46`. Historical P3 PARTIAL is unchanged.
The new bridge is synchronous observation during serial simulation, not a call to
`TraceFileWithOptions` after the workload. No active executor exists.

## Existing edges and bounded extension

| Edge | Actual source / consumer | Identity, state and assertion |
| --- | --- | --- |
| CU → P3 | `trace/collector.go:Attach`, CU ToVectorMem/ToScalarMem/ToInstMem send hooks; existing ancestry resolution | Registry GPU1..N, actual CU index/name, request PID/VA/write and root ID; no identity inference. Read-only native hooks in `akita/mem/vm/observation.go` identify miss, merge and stock migration events. |
| P3 → live consumer | `Collector.emit`, after Record.Validate and successful JSONL write | Add an optional nil-by-default synchronous callback carrying the exact recorded value. EventID/time taken at invocation. Listener must not call collector methods, re-enter component locks, issue events or modify simulator state. Failure stops collection and marks INCOMPLETE, while the engine continues unchanged. |
| Record → MMP | `mmp/traceadapter` existing ReplayWithHooks logic, extracted into a reusable streaming step | Same selected data L2 miss path, same mmp.Event. L1 misses, hits and merges do not train. Strict P3 parser validates the captured stream independently and during P6 replay. No sort, lookahead, reconstructed predictor or fabricated P3 records. |
| MMP → estimator | `pipeline.Connection` afterLearning → Estimator.Ensure | Exactly one existing predictor and connection. Generation-tagged monitors belong to the actual MMAT way. Existing monitor acquisition follows learning; it precedes triggers. |
| Local evidence → estimator | Connection.Observe → Estimator.Observe/Drain → MMP.ApplyAccessUpdate | Optional proxy uses only current causally known owner; null/remote/unmonitored are excluded. Native mode defaults to no access evidence. The user-facing description tier1_local_demand_proxy maps to the existing serialized `tier1_observed_demand_proxy` label; no hardware counter is claimed. |
| Trigger → PPC | traceadapter TriggerPrediction → Connection.Handoff → PPC.SubmitPrediction | Pass the original actual Prediction (including initiating vs candidates, counts/nulls, source, kind, monitor evidence), never reconstruct candidates. Native stock migration proxy and controlled synthetic-first-selected-miss are distinct configurations. Genuine far faults remain unavailable. |
| Ownership/capacity/cost → PPC | Connection.Owner/Capacity and ppc.Config.Costs | Native P3 mapping/completion snapshots; migration start invalidates ownership. Optional serial-thread fixture snapshots must be read-only, current and unknown during migration. No final-table lookahead. Capacity/mapping support/costs default unknown. No physical reservation; PPC's existing internal logical pending-capacity bookkeeping is preserved. |
| PPC → sink | pipeline.Audit + shadow capture | Proposals are unexecuted intentions. No success outcome is accepted by the shadow adapter. Only explicitly labeled nonexecuted cancel/timeout/failure, Resume and maintenance are permitted. Simulator owner/PA/data never change through this edge. |
| Live → P6 parity | new narrow `replay` shadow stream adapter, using the same Connection/traceadapter | Capture exact P3 records and all ordered auxiliary operations at before/after_learning/after boundaries. Existing Phase 6 defaults remain unchanged. Strict parser, hash-bound complete capture and fresh connection on replay. Compare final MMAT/monitor generations, PPC page/capacity/lifecycle state, summaries and serialized audit sequence exactly. |

## Order and lifecycle

For one authentic record: validate source/sequence/time → before auxiliary
evidence → native owner handling / optional local proxy → selected L2 learning →
existing monitor acquisition → after-learning auxiliary operations → configured
stock or synthetic logical trigger → actual Prediction/PPC handoff → after
operations → persist causal envelope. Equal timestamps retain original record
order. All auxiliary causes use the enclosing sequence/time, distinct labeled IDs
and explicit evidence origins. No operation may supply an independently learned
address, restore a checkpoint or confirm execution. Controlled synthetic
observations/triggers remain outside the authentic P3 schema.

Page keys are PID/VPN; predictor contexts GPU/CU/PID. Explicit ResetProcess and
workload Reset retire estimates, owners, pending proposals and triggered state;
capture records process incarnation changes. A new run constructs fresh components.
Maintenance ages the existing state and may clear monitors/trigger table. Pending
proposals survive maintenance; explicit nonexecuted outcomes release logical
reservations. Generations/decision IDs are not recycled. Late outcomes cannot
change ownership. No autonomous interval is invented as a paper parameter.

## Bounds, errors and OFF

OFF creates no connection or listener. Trace-only uses the original collector
without a shadow callback. Enabled modes require serial engine, actual 4096-byte
pages and explicit GPU set. Direct synchronous delivery has no event queue or
simulator latency. Record, audit and component bounds are explicit; output is
streamed, not retained without limit. Bound/write/validation/cancellation errors
make the shadow run INCOMPLETE and reject successful parity/publication. Stop
processing shadow inputs after failure, continue baseline simulation, preserve
partial outputs. Host wall time is measured separately.

## Planned acceptance invariants

S01–S20 in the root Phase 7 instructions are mandatory. Controlled fixtures must
prove native identity/counts, stride equivalence, known and unknown count paths,
actual counted Prediction→PPC while Engine.Run is active, dedup/maintenance/reset,
safe baseline dirty migration and 2/4-GPU remote reads, exact captured replay,
failure bounds and OFF/trace-only/shadow noninterference. Real FIR/transpose/BFS
will be small; zero native triggers means INSUFFICIENT_TRIGGER_EVIDENCE. Five
fixture and five FIR runs per control mode preserve raw timing and sequence
differences. Full previous-phase suites/FIR run at the final gate.

Far faults, hardware counter interrupts, reclamation/repeated movement, CPU first
touch, proactive remote-PTE service and paper hierarchy/fabric remain architectural
blockers. They are proposals for the action plan, not Phase 7 implementation.

## Final audited interfaces

`trace.Config.OnRecord` is nil by default. `Collector.emit` calls it only after
validation and successful native JSONL publication. `trace.Validator.Process/Finish`
extract the existing `trace.Read` correlation checks for immediate live use;
the schema, field definitions and file-parser checks are preserved. The existing
adapter algorithm is now `traceadapter.Stream.Process`; `ReplayWithHooks` delegates
to it. `Connection.NewTraceStream` and `TraceFileWithOptions` share the same
`traceHooks`/`traceVisit`, including the original `Handoff` implementation.

The only new evidence-semantic option is
`TraceOptions.InvalidateOnMigrationTrigger`: Phase 7 sets it true to withdraw
owner/locality evidence when stock migration is admitted, before it leaves the
MMU queue. The legacy P6 default is false. A failing-first real migration test
demonstrated the otherwise retained source owner at that pending boundary.
Completion/mapping observations later restore causal ownership. No page-table or
MMU state is changed by this option.

`replay.NewShadowSession` constructs one original MMP/Connection/estimator/PPC.
`Push(record,provider)` processes the record while the engine runs, freezes each
auxiliary stage, and returns its `ShadowFrame`. `shadow.Attach` supplies that call
directly from P3; `Live.Finish` is called only after simulation stops.
`replay.ReplayShadow` is the narrow P6 capture adapter: strict P3 parsing, matching
one causal frame per original record, the same streaming connection, fresh state.
`VerifyShadowFiles` additionally requires a complete manifest, SHA256 pair and
exact final state/audit digest. The old `replay.Run` modes/defaults remain intact;
this auxiliary contract does not weaken observed-only P6 provenance restrictions.

Envelope version1 contains `version`, original `record`, `before`,
`after_learning`, `after`; empty stages are null. Auxiliary payloads reuse the
existing `replay.Operation` type. Permitted origins are `live_serial_snapshot`,
`synthetic_fixture` (controlled mode only) and `shadow_lifecycle`. Synthetic
observations require matching source and `synthetic_counter_threshold`. Snapshot
owner keys must match the current authentic page; unrelated snapshots, duplicate
causes, extraneous maintenance flags, future causes and ambiguous payloads fail.
No learning/checkpoint/success operation is accepted. Explicit outcomes are
cancel/timeout/failure with `shadow_nonexecuted`, never physical confirmation.

Default bounds: 100000 records; 500000 audit records and 256MiB audit bytes;
64 auxiliary operations/record, 128KiB per auxiliary stage; capture parser lines
512KiB; P3 lines64KiB, ancestry1000000. Component bounds remain the actual P4/P5
defaults, serialized in each capture config. Evidence is streamed synchronously;
only bounded identity/state ledgers remain in memory. Unknown capacity has
`Known=false, Value=null`, avoiding a fabricated zero-filled snapshot. Final state
has explicit per-PID incarnation numbers; complete audit equality also compares
every acquired monitor generation and sample cause.

The sample's `-libra-shadow`, `-shadow-mode`, `-shadow-proxy` are opt-in; ordinary
runner/FIR behavior is unchanged. `-trace` alone attaches only P3. A separate
default-off `-roi-observe` watches actual launch sends, GPU completion sends and
driver receipt on existing ports, with a 1024-launch bound. This records kernel
boundaries independently of `Run()` (which includes output copies in MT/BFS).
The observer schedules no work; all final benchmark controls enable it equally.
Workload end, verifier interval, quiescent/final time and host duration retain
their separate definitions.
