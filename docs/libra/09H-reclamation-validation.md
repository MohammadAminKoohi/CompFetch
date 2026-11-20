# P9H validation and reclamation result

**BLOCKED. Zero source frames reclaimed or reused.** Native migration remains
functional under its retained-source, pinned, one-shot contract. A normal suite
PASS does not establish the new retirement/reuse capability. No production file,
predictor, estimator, coordinator, executor, allocator or hardware setting was
changed in P9H. Only focused tests, reports and compact evidence were added.

## Mandatory A–G matrix

| Requirement | Actual test/evidence | Result |
|---|---|---|
| A — delayed old translation | `TestP9HGlobalDiscardRejectsDelayedTranslation/read,write`: real AT control/port queues; global discard/restart consumes an old response; a later duplicate cannot issue the old PA or consume the retained original logical retry with a new translation ID. Full native fixtures separately verify four waiting CUs complete once. | Existing global protection PASS. Reclaimed-frame integration BLOCKED because no frame is retired. This is not the blocked asynchronous AT send fence. |
| B — delayed physical write | `TestP9HGlobalEpochReferenceDiagnostic` sends the old physical write via a real connection BEFORE the all-four drain join. It remains in paused ingress through copying, receives exactly one ACK, and a real old-PA read verifies its new source-cache bytes. Strict `B_delayed_physical_write` fails the proposed Finish-as-retirement criterion. | Counterexample reproduced; retirement BLOCKED. No request deleted or silently retried. |
| C — dirty writeback | `TestP9HDirtyEvictionWaitsForActualACK` verifies native pending/issued eviction state survives Reset and waits for the actual matched queued WriteDone. The full-platform probe also creates a new dirty OLD-frame line AFTER that earlier flush; a second DISTINCT page's native migration emits its real DRAM writeback after the first Finish. Both initial clean/dirty data are tested. | Existing tracked-eviction barrier PASS; full old-reference retirement BLOCKED. |
| D — four holders | All four GPUs have real CU reads/mappings, all16 native drain/shootdown/GPU-restart/RDMA-restart child ACKs match, four CU requests during reservation complete once after Finish. Still, the old physical write/dirty holder survives. Strict `D_four_holders` fails. | Ordinary native coordination PASS; holder/control-ACK set is not a retirement certificate, BLOCKED. |
| E — stale/duplicate/wrong responses | `TestP9HWrongAndDuplicateACKsCannotReleaseSource`: wrong epoch/source, duplicate, short4032-byte copy, delayed fourth GPU, stale terminal ACK. Original P7C/P9F/P9G guards and incomplete-copy tests remain. | Existing native control matching PASS. No retirement ACK/release mechanism is claimed. |
| F — exactly one source release | Strict `F_exact_source_release`: actual source free pages remain1048574 before/after first copy, rather than increasing by1. Destination consumes exactly one frame. No duplicate-release endpoint is fabricated. | FAIL/BLOCKED capability. Source retained; authoritative destination is not freed. |
| G — source-frame reuse | Strict `G_reuse_after_retirement`: fresh allocation has birth3 and PA`0x100003000`; old source PA`0x100001000` remains allocated. Safe release prerequisite absent. | FAIL/BLOCKED. Actual alias/reuse and post-reuse data safety NOT IMPLEMENTED/NOT RUN. No unsafe forced free/remap or mock success. |

The explicit tagged tests evaluate the current candidate native completion
boundary. They do not prove that every possible later global retirement protocol
is impossible. A future implementation must preserve these negative cases and
add a real positive release/reuse path with actual retirement evidence; merely
changing expected outcomes or SourceRetained flags is insufficient.

## Compact native measurements

Representative final fixture observations, simulated ns. These are controlled
protocol tests, **not GPU-workload performance or predictor accuracy results**.
The physical message is created from the real pre-epoch binding. It travels over
the existing direct connection when the local RDMA drain command is consumed,
well before the all-GPU join. No artificial network delay is used.

| Restart overlap | Initial dirty page | Old write sent/queued | All-GPU drain join | Copy start | Copy complete | Old-write ACK | Native Finish | Later old-frame DRAM writeback |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| OFF |No |7381 |7680 |8748 |9932 |12191 |11747 |15310 |
| OFF |Yes |9148 |9447 |10525 |11664 |13923 |13479 |17042 |
| ON (P9B) |No |7381 |7680 |8748 |9932 |11133 |11149 |14710 |
| ON (P9B) |Yes |9148 |9447 |10525 |11660 |12861 |12877 |16438 |

In the OFF cases, a physical write ACK occurs444ns after Finish. In the ON
cases the ACK occurs16ns before Finish, but the dirty old-frame writeback still
arrives3561ns after Finish. All four waiting CU requests have completion count1
and release no earlier than native Finish. Current destination bytes match the
native copy's clean/dirty source image across all4096 bytes. The deliberately
late physical store is verified separately at the retained OLD source location;
we do not claim it was reconciled as a successful ordinary CU store to the new
owner or use it as benchmark/predictor evidence.

Exact source/epoch/request/child IDs, allocation/mapping versions, CU issue/retry
IDs, ACK origins and all times are in `final-native-fixtures/` and the normalized
`observations.json`. Native control correlation is `(stage, RespondTo child ID,
source port, epoch)`. Some legacy GPURestartRsp OWN response IDs are unavailable;
the normalized summary uses null, never invented IDs. All16 child RespondTo IDs
are real and distinct. Observations are validated by
`results/libra/p09h/analyze-observations.py`.

## Physical capacity and data accounting

The two initial unified source pages consume two GPU1 frames. Source free pages
are1048574; all other GPUs start with1048576. First native copy consumes one GPU2
frame; GPU1 free capacity stays1048574. A second DISTINCT page copy consumes one
GPU4 frame; GPU3 remains unchanged. Both source frames remain retained. Physical
use increases from2 frames to4: two current mapped destinations plus two retained
source frames. The fresh third allocation consumes another GPU1 frame with a new
birth; it does not reuse either retained frame. No frame is double-freed, no
source capacity is falsely credited and neither destination is released.

These are default4GiB/GPU native integration tests. The ACK-isolation unit fixture
uses its original tiny test allocator; those logical ACK timestamps/capacities
are not benchmark measurements. No32MiB experiment or hardware/timing change was
introduced. Both regular/buddy/process-safe allocation regressions remain intact;
new allocator reuse/reclamation correctness is not inferred from them.

## Source changes and failure chronology

New tests only:

- `akita/mem/vm/addresstranslator/retirement_test.go` — A, real global control and
  delayed old response handling, preserving the logical retry.
- `akita/mem/cache/writeback/retirement_test.go` — C, actual queued matching
  write-completion barrier rather than manually deleting pending operations.
- `mgpusim/driver/retirement_ack_test.go` — E, native authority/reservation and
  all-four child ACK correlation; passive control peers, no physical-copy claim.
- `mgpusim/research/libra/retirement_test.go` — B/C/D real global-path clean/dirty
  native copies, queued physical traffic, four CU waiters, old dirty writeback
  and actual retained-source capacity. Explicitly controlled native stimulus.
- `mgpusim/research/libra/retirement_capability_experimental_test.go` — preserved
  failing requirements B/C/D/F/G under `libra_retirement_experimental`.

The two new P9H reports and STATUS are the only documentation changes. No
production mechanism was partially enabled. P9G's original MMP/estimator/PPC
handoff and requester!=destination completion path remain unchanged.

Preserved setup errors: initial file creation used the wrong working directory
and its empty test selection is NOT validation; early native fixture enabled
PageActions after CU admission and was correctly rejected; the AT unit fixture
initially tried a second control operation at an already-run TickNow timestamp.
Correct cold setup and real next-clock control arrival repaired only the tests.
The original failing logs remain. The first analytical check also incorrectly
assumed every ACK's own ID was unique; it was corrected to the actual native
child/source/stage keys. No native correlation check or assertion was weakened.

## Commands and regressions

Environment: `GOCACHE=/tmp/libra-phase0-go-cache`, `GOTOOLCHAIN=local`,
`GOMAXPROCS=2`, local readonly dependencies. Full argv, exit codes and logs:
`checkpoint/commands.json`, `checkpoint/workload-commands.json`,
`regressions/commands.json`, `regressions/supplemental-commands.json`.

```bash
# Akita: local lifetime protections and prior AT/TLB/cache boundaries
go test -mod=readonly -race -count=5 -v -run 'TestP9H|TestP9C' ./mem/vm/addresstranslator ./mem/vm/tlb ./mem/cache/writeback ./mem/cache/writearound
# MGPUSim: actual native copies, ACKs, RDMA/PMC, selected destination and P9B
go test -mod=readonly -race -count=5 -v -run 'TestP9H|TestP9G|TestP9F|TestP9B|TestP9C' ./research/libra ./driver ./timing/cp ./timing/rdma ./timing/pagemigrationcontroller
# Separately in each module, AFTER focused tests pass
go test -mod=readonly -count=1 ./...
# Explicit unmet retirement capabilities: expected exit1, not PASS
go test -mod=readonly -count=1 -tags=libra_retirement_experimental -v -run '^TestP9HRequire' ./research/libra
```

Both complete module suites PASS separately (29 Akita /34 MGPUSim test packages).
Focused native/AT/TLB/MSHR/cache/RDMA/PMC/ACK races run five times and PASS.
Figure8 and duplicate-trigger maintenance run five race repetitions and PASS.
Existing allocator, PID/birth/mapping, MMAT/estimator/PPC, visibility, epoch,
P9B/P9C and selected-destination regressions remain intact. Original FIR2/4
reference checks PASS. Full live/offline original audits and component states
match the preserved same-region/four-pair/two-handoff streams; replay issues no
physical operation. Fresh genuine ISA workload rechecks have all correct outputs,
initial identities and31/62/31 native copies; no injected workload evidence.

The new five strict retirement requirements FAIL/BLOCKED. Original physical-frame
retirement, repeated movement, post-control recovery, asynchronous AT fence and
full-aperture routing requirements also execute and remain FAIL/BLOCKED with
unchanged assertions. They are not suppressed or counted as successful features.

## Result and next step

**P9H BLOCKED — the old-frame reference cut is not proven.** No safe source-frame
release/reuse result exists, and no new retirement flag or allocator free was
added to pretend otherwise. This is a concrete full-global-path counterexample,
stronger than the earlier isolated page-scoped feasibility diagnostic.

Next: establish the existing native protocol's all-participant producer closure
and actual queued-physical-request drain BEFORE the final dirty flush/copy, with
source-linked completion/cancellation evidence. Source-PMC stale-pull admission
also needs its existing epoch identity carried to the source before physical
reuse. These must pass delayed-message/dirty/reuse tests before adding the one
checked allocator source-release endpoint and native-to-PPC SourceReleased proof.
The precise interfaces and constraints are in [the contract](09H-reference-retirement.md).

Permanent pinning, one-shot movement and fail-stop stay enforced. Repeated
migration, source reuse, general recovery, asynchronous page-scoped execution,
eight GPUs and the broad benchmark campaign remain unauthorized/unimplemented.
Historical P3 remains PARTIAL. **STOP after P9H.**
