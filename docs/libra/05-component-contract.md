# Phase 5 component contract — recorded before implementation

Scope: standalone functional estimator → existing Phase 4 MMAT/MMP → pure PPC.
No timed operations, new simulator hooks, real far faults, Phase 6 framework or
architecture changes. Historical P3 PARTIAL remains unchanged. Entry branch is
LIBRA at a7a0f860456d52b082a8dec9c9cf44015512eb30; prior phases were committed by
the user before this task. Initial hashes/status and the passing pre-change
Figure 8/trigger-maintenance/adapter smoke test are in results/libra/p05/.

## Boundaries and ownership

| Producer → consumer | Type / key | Meaning and units / unknown handling | Order / lifecycle / validation |
| --- | --- | --- | --- |
| P3 → estimator | Existing trace.Record demand_access → estimator.Observation; (PID,GPU,VPN), original request/event ID | One successful post-coalescing CU send, not an NVIDIA local counter interrupt. Explicit proxy mode admits only owner-known local data sends. Unknown/remote/instruction sends are excluded with separate statuses. No future addresses or prediction counts. | Before record's learning/trigger; dedup ID bounded; monitor acquisition starts a fresh residual, no backfill. Tests local/remote/unknown/duplicate/fanout. |
| P3 → MMP | Existing traceadapter, mmp.Event (GPU,CU,PID), request ID/VPN/event/time | Only selected data L2 tlb_miss trains. Keep original event order/IDs and existing parser. | Existing stage 0 learning; old APIs/default outputs unchanged. Optional observer hooks run before record and after learning. Regression: all P3/P4 tests. |
| Learning → monitor selection | mmp.RegisterMonitor(Source,way,VPN,Cause,label) → MonitorToken | Bind a specified existing valid way. Default first learned data page until way replacement; explicit re-selection allowed. Token includes source/way/VPN and never-reused generation. No copied MMAT table in estimator. | After learning and before triggering; bind clears only monitor/count/evidence fields. New-way allocation invalidates old tokens. Tests stale token, replacement, PID/reset/ABA. |
| Estimator → MMP | mmp.ApplyAccessUpdate(token,cause,operation,delta/shift,evidence) | Exact positive threshold delta; MMP owns AccessCount/AccessKnown/MonitoringVPN. Estimator stores only unsampled observed residuals/subscriptions. Saturating addition; known zero arises through aging known evidence, never by interpreting nil as zero. | Separate monotonic monitor clock, bounded identities. Interleaved between stage 0 and stage 1 for same cause. No LastVPN/stride/TLB ledger/trigger-table mutation. Tests live counts, saturation, stale/repeated updates, zero-known. |
| MMP → PPC | Actual mmp.Prediction; Candidate.EstimatedAccesses plus optional estimate provenance; page (PID,VPN), demand (PID,VPN,GPU) | Initiating page distinct from future candidates. Nil count remains unknown. Live monitor provenance travels with the actual entries. Figure 8 uses explicit synthetic checkpoint provenance, not fabricated monitor evidence. | Existing trigger stage 1. PPC consumes object directly, prevalidates/deduplicates all pages and preserves request/GPU/CU/PID/time/trigger identity. Tests all ten scenarios. |
| Ownership → PPC / locality checks | ppc.Ownership, (PID,VPN), nullable owner, evidence and causal stamp | CPU owner 0 is logical evidence only; GPUs from explicit configured set. P3 pte_map/migration_complete give observed owner snapshots; migration_start makes locality unknown. No default owner or source-frame inference. | Only causal snapshots/explicit outcomes update owner. Reassignment invalidates pending tokens; no proposal changes owner. Tests unknown/mismatch/reassignment/late outcome. |
| Costs/capacity → PPC | Typed same-unit costs; explicit GPU free-page and mapping-support evidence | Default costs/capacity unknown. Optional bounded Tier-1 fixture: remote 370 ns, migration 4648 ns. Paper mode uses raw remote latency; never silently subtract local 68 ns. Unknown → defer; zero capacity → reject. | Supplied before decision; reservations serialize proposals, not simulated allocations. No source capacity reclaimed absent explicit outcome proof. Tests units/equality/overflow/capacity. |
| PPC → outcome handling | Decision IDs; Migrate, MapRemotePTEOnly, AlreadyLocal/NoOp, Defer, Reject | All actions are intentions. Migration/PTE proposals wait for explicit success/failure/timeout/cancel. Pending flag is distinct from recent successful migration. | One pending action/page; overlapping requests are retained as FIFO waiters. Explicit Resume re-evaluates waiting identities after outcome, using latest state. Stale/duplicate outcomes cannot change owner twice. |
| Maintenance → components | Cause + monotonic logical epoch (not cycles) | Estimator count aging preserves unknown; optional monitor reset drops accounted residuals. PPC shifts known estimates, clears recent-migration, resets recent-use and evicts previously unused nonpending/nonqueued records. | Order: estimator/MMAT aging → PPC shift/flags/stale eviction → optional monitor reset → existing MMP trigger maintenance. Pending actions, reservations and waiters survive. ResetProcess/Reset explicitly clear scopes; token/decision generation never reused. |

## Causal identity and MMAT extension

`mmp.Cause` carries the enclosing original/synthetic event sequence, time in
seconds, and a separate operation ID. Derived IDs are labeled strings such as
`p3:event17:sample:token8:1`; they are not new authentic P3 event IDs. One observation
may fan out to several matching monitor tokens; target source differs from
observation's source CU without fabricating that source. Evidence records retain
both origin and targeted monitor identity.

Monitor operations use their own watermark and do not overwrite MMP's existing
last learning/trigger identity or stage. Fresh learning/triggering must not precede
that watermark. An exact retry of the latest completed trigger remains suppressed
even after maintenance and a later monitor update; it emits no new prediction,
so ignoring that retry cannot expose newer counts to an earlier prediction.
Same-event monitor updates are permitted after learning and before triggering;
updates after that event's trigger are rejected. Several distinct derived monitor
operations can share a real cause sequence in their deterministic call order.

Old Source/Way/candidate structures retain their meaning. New optional estimate
provenance is omitted when absent, preserving disabled Phase 4 serialization.
Snapshot remains read-only; Restore remains pre-start only. Live updates never
use Restore. Counter changes may legitimately influence *future* minimum-access
way eviction; they never rewrite an existing way selection or its learned strides.

## Observation and sampling assumptions

No local per-page hardware threshold/ring-buffer source was found in actual
MGPUSim v3. The separately named functional approximation accepts explicit
synthetic local observations and threshold notifications; it also offers an
opt-in Tier-1 demand-send proxy. Default real-trace compatibility mode does not
manufacture hardware samples from sends. Threshold is configurable (test default
4), with no claim that this is the paper's interrupt threshold. A notification
consumes exactly one threshold from that token's observed residual. Early
notifications are ignored; replacement drops and accounts old residuals.
Multiple way/CU subscribers receive separately accounted routed observation units.

P3 ownership snapshots are used causally, not to relabel earlier sends retroactively.
Proxy sends may still differ from per-page lookup/retirement counts, include
replay attempts, and cannot establish true GPU local-access interrupts. Default
monitor selection uses a learned demand page because no real prefetched page
exists. Selection of another same-way page is explicit; candidates alone never
create access evidence.

## PPC decisions and lifecycle assumptions

PPC is the sole mutable owner of its page records, known/unknown per-GPU demand,
logical mapping receipts, pending proposals, FIFO waiters and capacity reservations.
Requester and GPU-owner estimates must be known for comparable migration decisions;
unknown is never zero. Argmax prefers the current owner on equal maximum demand,
then the lowest configured GPU ID. Exact integer products use wide arithmetic.
Default costs are unavailable; supplied durations must share a supported unit.

Per-GPU received future estimates replace that GPU's prior value, not sum across
CUs. This deterministic last-report rule is an assumption. Known values saturate
at a named limit (default 255). CPU first touch requires known ownership/requester
and capacity/mapping preconditions, then produces only a logical proposal.
Unprofitable remote requests produce only a mapping intention when supported;
local requests can be no-ops. No capacity fallback/eviction/data movement occurs.

All request/page identities and outcomes are bounded. Exact duplicate requests
return no new executable action. A request overlapping a pending page is retained
for explicit Resume, not silently dropped. Owner observations/reassignment,
failed/timed-out/cancelled outcomes invalidate old decision tokens. Success changes
logical owner once; mapping success alone never changes owner. Source capacity is
not restored unless the explicit offline outcome proves source release; no real
frame reclamation is implemented. Caller confirmations are labeled synthetic
offline outcomes, never simulator confirmations unless backed by actual evidence.

```mermaid
sequenceDiagram
    participant P3 as Observed/synthetic ordered input
    participant E as Functional estimator
    participant M as Existing MMP
    participant C as Pure PPC
    participant O as Explicit offline outcome
    P3->>E: Local evidence (or unknown/excluded proxy)
    P3->>M: ObserveTLBMiss (stage 0)
    M->>E: Existing way / monitor registration
    E->>M: Proven threshold delta, stable token
    P3->>M: Synthetic or stock-proxy trigger (stage 1)
    M->>C: Actual Prediction with optional per-entry estimates
    C-->>O: Logical proposal, owner unchanged
    O->>C: Explicit success/failure/timeout/cancel
    C-->>C: Confirm logical state; preserve/resume waiters
```

These contracts precede implementation. The final specification will record exact
API names, defaults, test outcomes, any corrections, and remaining limitations.
