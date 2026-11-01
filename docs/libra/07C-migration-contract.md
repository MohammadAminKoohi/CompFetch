# P7C migration contract — recorded before production code

Entry checkpoint: LIBRA `37eb8c99622ac04ede52d0a2b4d85599ad8296c3`, P7B0/B1
reviewed together after fresh eight-command validation. One Git root, local v3
and alpha31 modules, original page4096/GPU1-based numbering/profile retained.
P3 stays PARTIAL. No active PPC executor, prefetch, source reclamation or unpinning.
This document states the design/acceptance contract, not completed capabilities.

## Actual source and defects motivating the opt-in increment

- `akita/mem/vm/mmu/mmu.go`: `addTransactionToMigrationQueue`,
  `sendMigrationToDriver`, `pageHasActiveMigration`, `processMigrationReturn`.
  R1 already holds a PID/aligned-VA page independently of queue membership, but
  any migration-port message can currently finish the active operation. Driver
  migration requests/responses in `vm/protocol.go` have no epoch or completion
  correlation. Old owner history is VA-only. Keep this baseline when OFF.
- `mgpusim/driver/driver.go`: `parseFromMMU`, drain/shootdown/copy/GPU-restart/
  RDMA-restart methods. `preparePageForMigration` currently calls allocator
  replacement and publishes destination owner/PA before copying. Copy ACK queues
  MMU response before GPU/RDMA restart ACKs. Several ACKs are anonymous counters.
- `driver/internal/memoryallocator.go`: P7B PID+VA reverse map and atomic R3
  reservation/rollback are authoritative. New narrow destination reservation must
  not use replacement publication or Free(VA) for source retirement.
- `timing/cp/commandprocessor.go`: native chain is RDMA drain; CU flush; translator
  discard; dirty cache flush/invalidate; TLB flush; page-copy request to PMC;
  cache/TLB/translator/CU restart; RDMA restart. Preserve these real operations.
- `timing/pagemigrationcontroller/{pmc,pmcprotocol}.go`:64 actual64-byte pulls and
  destination writes. Completion currently decrements write count without checking
  its request ID. Source data replies correlate by pull ID; late/duplicate inputs
  need explicit current-transaction validation in the opt-in path.
- `vm/tlb`, address translator, CU, RDMA/cache control responses: some already
  carry response IDs; missing correlation must be added narrowly and validated
  against current outstanding control messages, not simulated delays.
- `vm/demandvisibility.go` and platform setup: stationary non-unified mappings
  are protected by a real mutation guard; they never become moving registrations.
- Existing P3 collector/parser → traceadapter → original MMP → monitor/estimator
  → original Prediction → pipeline/PPC → P6/P7 audit remain the only policy path.

The local paper SectionII/Fig1 and SectionIV-C/Fig12–13 distinguish GPU-local
mapping faults, migration and PTE-only service. It relies on existing UVM runtime
migration, but does not specify this checkout's ACK/epoch protocol. The barriers
below derive from actual source, not published performance targets.

## Identity, state ownership and bounds

Native page identity is `(PID, aligned byte VA/VPN, native allocation birth)`.
P7B page-table live allocation birth is never reused; mapping version changes
on committed owner/frame replacement. Export a read-only native binding snapshot
without changing the PageTable interface for old mocks. A migration token additionally
binds unique checked uint64 epoch, original MMU demand/request ID, source mapping
version/owner/PA/page size and intended destination GPU. PA is not logical identity.
No VA-only global state. Epoch/binding overflow rejects admission before mutation.

One optional shared migration authority owns bounded current/terminal state and
page mutation admission. Driver owns the actual stage/control-message ACK sets and
physical destination reservation. MMU owns original translation waiters and reply
backpressure. Allocator owns physical capacity and reverse mapping. No observer or
PPC proposal can mutate any of these. Native message IDs correlate controls;
stale/wrong-process/allocation/epoch/duplicate inputs cannot consume a current ACK.

Initial configuration is default OFF and setup-only on the serial platform. Bounds
must be named, validated and surfaced on exhaustion. One physical migration at a
time preserves the existing driver/PMC serialization. Distinct pages/processes can
queue, and unrelated ready translations continue progressing. Terminal retention
is bounded; never wrap an epoch or silently discard source-lifetime evidence.

## Lifecycle and authoritative ownership

```mermaid
stateDiagram-v2
    [*] --> CommittedSource
    CommittedSource --> Admitted: valid token and unique epoch
    Admitted --> Reserved: reserve destination without PTE/reverse-map publication
    Reserved --> Draining: all GPU RDMA drains issued
    Draining --> Flushing: exact drain ACK set complete
    Flushing --> Copying: CU/AT/cache/TLB chain and all shootdown ACKs complete
    Copying --> CopyComplete: all unique destination write ACKs and4096 bytes
    CopyComplete --> Restarting: existing GPU then RDMA restart chains
    Restarting --> CommittedDestination: all restart ACKs plus token compare and atomic publication
    CommittedDestination --> Complete: correlated MMU completion and pending replies
    Admitted --> Aborted: pre-copy reservation/admission failure
    Reserved --> Aborting: safe pre-copy rejection
    Aborting --> Aborted: restart any paused components and release only unused destination
    Copying --> IncompleteBlocked: missing copy or unsafe cancellation
    Restarting --> IncompleteBlocked: missing or failed restart barrier
```

The committed PTE remains **source owner/source PA** throughout reservation,
drain/flush, copy and restart. Pending destination is explicit driver/authority
state, never a usable PTE. At commit validate the exact current allocation/source
mapping and every required ACK, then atomically publish owner+PA+mapping version.
Keep IsMigrating until MMU consumes the matching terminal and can enqueue its
response. Retain permanent IsPinned on success. Waiting translations use only the
committed destination after the final barrier, exactly once under sender pressure.
The source physical frame stays retained even after commit.

Observations must separately record actual admission, reservation, drain complete,
flush/TLB invalidation complete, copy issue, copy completion, GPU restart completion,
RDMA restart completion, commit and waiter release time. Copy timer alone is not
complete migration latency. No new constant delay, scheduler or network timing.
OFF follows the original production branches and original timing/control population.

## Allocation and failure

Add a narrow allocator capability for reserve/commit/abort of one destination page,
using a process/generation-bound reservation. Reserve must not publish any mapping.
Pre-copy OOM/invalid destination/rejected admission keeps committed source unchanged,
returns an explicit correlated failure, restores known flags and releases only a
never-copied destination once. Preserve R3 rollback and both allocator states.
Allocator/mapping callbacks must not deadlock the stationary mutation guard.

After copy issue, cancellation/partial-copy/restart failure cannot be called safely
rolled back without late-reference guarantees. Such diagnostics must leave source
authoritative, retain/quarantine the destination explicitly, keep waiters pending
or fail checked execution, and report BLOCKED recovery. No fake success, arbitrary
retry/delay, Free(VA) shortcut, speculative frame release or source writeback copy.
A successful pre-copy failure can admit a later **new epoch**, never reuse its token.
General ISA/kernel recovery and physical frame reuse remain separate limitations.

## P7B1 visibility and translations

Stationary non-unified registered pages remain guarded against owner/PA mutation,
including attempted migration. A Ready registration must never silently survive a
conflicting move. Unified on-demand migration and stationary visibility are distinct
services. Any shared-platform routing must explicitly distinguish them, validate
native bindings at TLB fill/use, and never turn a stock migration trigger into a
visibility fault or a paper far fault. If overlap cannot be supported safely,
reject it before physical mutation and mark moving-registration capability BLOCKED.

Tests must exercise stationary fault/Ready use, attempted conflicting move,
unified migration pending translations, stale grant/token, and unrelated mixed
pages. Missing holder revocation is not fixed by clearing a visibility map. No
post-use process reset or concurrent incarnations are introduced. Reallocation
and stale migration messages must compare native allocation birth, even when PID,
VA, or PA is reused. General old-frame physical reachability is still unproven.

## Existing policy/audit interface

Add only typed optional epoch/binding evidence to existing native observations and
version the trace extension. Preserve v1/v2 captures and default OFF encodings.
An actual source-linked epoch observation carries real root/downstream ID, source
GPU/CU/PID, page/allocation/mapping identity, destination, stage, ACK/copy accounting
and simulated time. No synthetic missing owner/epoch/count values. Unknown remains
null. A native stock epoch is not a logical PPC proposal; proposal ID is unavailable
unless a future authorized executor supplies it.

The same original Prediction must reach PPC with optional causal epoch provenance,
counts and estimate provenance intact. Do not reconstruct it from VPNs. Completion
may update observed owner evidence; it must never confirm an unrelated shadow
proposal. Full live/offline state and serialized audit parity use the original
P6/P7 runner, preserving capture order and every request identity. Capture/tracing
and shadow add no physical action. Feature-OFF is verified against fresh checkpoint.

## Acceptance plan

C01–C24 in the user authorization are mandatory, with explicit expected/actual,
command/raw evidence and PASS/FAIL/BLOCKED. First preserve failing reproducers for
early publication and stale/duplicate completion; then validate epoch/reservation
state, actual copy/control integration, negative admission and guarded unsupported
paths. Include both PID collisions, allocation reuse, multiple MMU clients, all
actual64 writes/4096 bytes, source retention, permanent pinning and no leftover
ACK/service state. A mock-only state machine is insufficient.

Run focused epoch tests at least five times, targeted races, P7B/old repairs and
all algorithm/replay/shadow protections, both complete readonly uncached Go suites,
and original FIR2/4. Save compact new evidence under results/libra/p07c/; do not
copy historical result trees. P3 PARTIAL and no Phase8 remain explicit. Final report
may be PARTIAL/BLOCKED when real failure recovery/visibility overlap is unproven.
No P7C commit, reclamation, unpinning, proactive PTE, CPU backing or active policy.

## Implemented contract refinement after adversarial review

The diagram above is the pre-implementation design. The implemented successful
prefix is `admitted → reserved → drained → invalidated → copy_started →
copy_complete → gpu_restarted → rdma_restarted → committed → complete`.
The driver closes abort admission with `MigrationEpochs.StartSynchronization`
**before enqueueing any RDMA drain**. Only an admission failure or an unused
reservation before that call can abort (`aborted → failed`). The diagram's
`Aborting` restart/recovery transition is **BLOCKED**, not implemented. Neither
`drained` nor `invalidated` proves safe cancellation: GPUs can already be paused.
After synchronization starts, retain frames/requests and fail checked quiescence
if a required acknowledgement never arrives. No successful recovery is claimed.

`vm.MigrationConfig{GPUs, MaxOperations}` defaults to 256 retained operations;
allowed GPUs2–8, operations1–4096. A full history rejects new admission rather
than discarding lifetime evidence. Only one operation can be active. This is a
bounded pilot, not an unlimited runtime. MMU queue and response-buffer limits
remain native. CP child sets are bounded by the configured component population;
PMC tracks at most64 pulls/writes for the accepted4KiB copy. New TLB binding
metadata follows the existing resident set/way population and is deleted on
eviction, flush and reset. Policy-side native bindings are bounded at100000.

The typed token is native `(PID, aligned VA, allocation birth, source mapping
version, epoch, source GPU/PA, destination GPU, page bytes, original MMU request
ID)`. `ProtocolRequestID` separately records the actual MMU→driver parent ID.
Driver and CP own exact child request-ID/source-port/kind sets. PMC counts only
sent pulls and exactly matched destination write ACKs, never an anonymous count
alone. The MMU checks both responder port and full terminal correlation before
consuming an epoch. No PPC decision ID is invented for a demand migration.

Schema3 adds optional `mapping_identity`, `migration`, `translation_failure`.
Schemas1/2 and old captures remain valid. `mapping_identity` is the current
global binding observed at the event, **not a physical packet/frame generation**.
Epoch records preserve the entire ordered timestamp prefix, original parent,
source and reserved frame. Source/committed/pending page fields and counters
cannot silently default from missing/null JSON. `Pending` is explicitly null
before reservation. Native epoch events use `page_owner_before` for the currently
committed snapshot; native migration-complete uses `page_owner_after`. Those
fields must agree with typed committed evidence. `SourceRetained` states the
retention policy; independent allocator conservation tests verify no release.

Native epoch proof accompanies the **existing** MMP FaultTrigger/Prediction into
the existing PPC. It is a stock demand trigger, never a paper far fault or a
shadow physical action. A newly observed allocation birth triggers a documented
coarse **policy-only process reset** because existing standalone page keys have
no birth field. This clears old MMAT/estimator/PPC state at that causal record;
it does not reset the memory system or authorize after-use reuse. Same-birth
mapping-version changes preserve learning. Full live/offline state/audit checks
include the native binding ledger. Ready stationary P7B1 pages still cannot move;
only disjoint stationary and unified pages coexist in the supported configuration.

See [validation](07C-migration-validation.md) for actual capabilities and blocked
requirements. The pre-implementation design is not a declaration of full PASS.
