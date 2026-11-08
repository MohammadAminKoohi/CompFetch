# P9H physical-reference retirement contract and stop gate

**BLOCKED — native completion is not a physical-reference retirement proof.**
No production reclamation path, retirement certificate or frame-reuse feature
was enabled. Source retention, permanent pinning and all current global barriers
remain. This is not PARTIAL implementation of a valid certificate.

## Reviewed entry and checkpoint

Entry branch LIBRA, HEAD `888f64a5fa1e725e0191e10bc2d042c6174c1944`.
All19 P9G intended file hashes and188 evidence hashes matched. Actual source,
P7C/P8F/P9B/P9C contracts and the original paper were reviewed. Both full Go
suites, focused native races×five, original algorithm races, FIR2/4 and exact
P9G replay passed. Fresh genuine same-region/four-pair/two-handoff runs verified
outputs, identical initial placement and the original191/68/34 proposal and
31/62/31 native-completion accounting. Rebuilt executable hash matches P9G.

P9G checkpoint: **`867475bd350df81aab6a11868b8d29ac860f6305`**, parent
`888f64a5fa1e725e0191e10bc2d042c6174c1944`. Exactly20 reviewed files, including
one compact manifest. No bulk evidence, binary, archive or unrelated deletion
was staged. Commands/inventory are in `results/libra/p09h/checkpoint/`.

The paper's IV-C relies on UVM migration support; VI-B describes pipeline flush,
cache/TLB invalidation and copying as migration overhead. It does not supply a
source-frame retirement protocol for this checkout. The conditions below derive
from actual source and adversarial queue tests, not paper speedup assumptions.

## Existing native reference paths

| Boundary / actual source | Existing protection and missing retirement fact |
|---|---|
| `akita/mem/vm/addresstranslator/addresstranslator.go` | Original virtual requests and translation IDs are tracked until global discard. Physical requests use PID0 and preserve opaque Info. Global discard/restart rejects delayed old translation responses; it does not recall a physical request already accepted by a lower connection/cache. |
| `akita/mem/vm/tlb/{tlb.go,tlbmshr.go}` | Mapping birth/version and native epoch checks protect lookups/fills/response correlation, including merged requests. Flush clears resident/MSHR state and restart drains queues. Neither a TLB ACK nor a current PTE says every old physical descendant has retired. |
| `akita/mem/cache/writearound/`, `writeback/{bankstage,flusher,writebufferstage}.go` | Native dirty flush waits pending/issued evictions, fetches and bank work. A matched actual WriteDone releases the tracked eviction. Physical cache tags do not retain the logical allocation/mapping generation. Old ingress processed AFTER the flush can create a new dirty old-frame line. |
| `mgpusim/timing/rdma/comp.go` | Initial drain pauses ToL1 ingress and waits two transaction arrays. It does not include the paused receive queue or accepted-but-undelivered producer traffic. Restart ACK unpauses traffic without certifying old-frame quiescence. Clones preserve PA/data but omit original PID/Info; physical PID0 is a convention, not process identity. |
| `akita/sim/directconnection.go`; existing `akita/noc/networking/` connections/ports | An accepted packet can remain in a connection-end buffer, receive queue or network path. These are physical references even before an RDMA transaction array contains them. The native driver has no joined producer/transport retirement acknowledgment. |
| `akita/mem/dram/memcontroller.go` | Inflight transactions retain physical read/write messages; write completion performs storage.Write before sending WriteDone. There is no allocation/mapping/epoch admission check on an old physical packet. A response can also remain in a connection after the controller completes it. |
| `mgpusim/timing/pagemigrationcontroller/{pmc.go,pmcprotocol.go,migrationepoch.go}` | Destination matches real64 pulls/writes and4096-byte ACKs. Source DataPullReq contains PA/size/message metadata but no migration token. The preserved P8F replay can still read the retained old source after commit; destination rejection of the late response occurs AFTER that source read. |
| `akita/mem/vm/{migrationepoch,demandvisibility_epoch,migrationobservation}.go`; MMU epoch/action handlers | Native PID/VA/birth/version/epoch protects authoritative ownership, grants, waits and commits. Visibility Ready/holders describe translation grants, not all cached/in-network physical references. Native Finish reopens new mappings without certifying old source-frame retirement. |
| `mgpusim/driver/{migrationepoch.go,internal/migrationreservation.go}`; CP epoch code | Exact child-ID/source-port/token joins prevent false operation completion. Source frames remain allocated; allocator commit replaces the logical reverse mapping and retains the old frame. FreeMemory(PID,VA) now addresses the authoritative DESTINATION, so it must not be used to release a retained source. |
| Existing executor/PPC/trace/replay | Current receipts require SourceRetained, Outcome.SourceReleased is false, and strict epoch/visibility evidence assumes retained sources. Future release must carry actual native proof through these interfaces; flipping a bool or capacity counter is insufficient. Algorithms themselves need no change. |

## What the real global-path reproducer establishes

`research/libra/retirement_test.go:p9hLifetimeProbe` uses the existing four-GPU
platform, global epoch/CP/RDMA protocol, caches, native network/DRAM and two real
4KiB copies of DISTINCT pages. It is a controlled native protocol test, not a
benchmark, original-PPC prediction or modeled counter population.

1. Two unified pages initially belong to GPU1. The first has real CU accesses and
   Ready mappings on all four GPUs. Initial source data is tested both clean and
   dirty. A physical write is formed against its actual old native binding before
   the epoch begins. It has a unique existing message ID and physical PID0.
2. On GPU3's real correlated local drain command, that previously formed message
   is sent through the existing L1↔L2 direct connection. It arrives in paused
   RDMA ToL1 BEFORE the all-four drain join and before CU/AT/cache synchronization.
   No artificial link delay, omitted barrier or early restart is introduced.
3. It is still present when actual page copying starts. The original native copy,
   all four control ACK sets, owner commit, invalidation and Finish complete.
4. The queued old write is processed on restart and its original ID receives
   exactly one real acknowledgment. A real remote physical read verifies its new
   bytes in the OLD source location. The test client matches and consumes only
   its own read/write receipts; no cache request or unknown response is deleted.
5. A later native migration of the SECOND page performs a real global flush. The
   first frame's new dirty line then emits an actual source-DRAM writeback AFTER
   the first epoch's Finish. It is observed with its real write request ID/PA/data.
   Thus waiting for an earlier cache-flush ACK or a transaction-array drain ACK
   cannot certify that this old-frame reference no longer exists.
6. Four real CU requests issued during reservation complete exactly once after
   Finish with correct destination data. Old visibility tokens fail validation.
   Source capacity does not increase; the destination is never freed. A fresh
   allocation gets another frame and a new birth. No physical reuse is forced.

In guarded mode, the old write ACK is about444ns AFTER Finish. With P9B restart
overlap, that ACK can precede Finish by16ns, but the dirty old-frame writeback
still follows Finish by several microseconds. A timer or restart-tail delay is
not a substitute for a reference proof. No sum of these diagnostic times is a
workload performance measurement.

This deliberately controlled old physical message is not a new kernel access
or an assertion that ordinary P9G kernels bypass their native TLB checks. The
physical queue state is admissible in the existing pre-CU/AT-freeze window; the
interface supplies no source-linked cancellation/retry certificate for it. Source
retention prevents reclamation corruption, but is not by itself a proof that an
arbitrary late store has been reconciled into the copied destination.

## Required retirement condition — NOT implemented

For source `(PID,VA,allocation birth,mapping version,PA,migration epoch)` a valid
certificate must establish ALL of the following, with actual native evidence:

1. Old translation/grant/physical-send admission is closed on every participant,
   with the original logical requests retained for exactly-once retry as needed.
2. Every previously accepted old physical producer, connection buffer, ingress
   item, cache request/dirty holder, RDMA/network/DRAM request and response is
   completed or safely cancelled/retained with no later old-frame access.
3. Old writes/writebacks are incorporated before copying, or an explicit correct
   retry contract applies to the new mapping. Merely waiting for a late write
   after the copy does not repair the destination's data.
4. The original copy and all required native ACKs/ownership barriers complete;
   source PMC acceptance cannot serve a stale pull for the wrong lifetime.
5. The proof still matches the exact current logical birth, source mapping and
   epoch, not just a physical address, message count or GPU holder set.
6. Exactly one allocator release names the RETAINED SOURCE frame, never the new
   reverse-mapped destination; failed/incomplete/stale epochs cannot release it.
7. Actual release flows to the existing executor/PPC/observer/replay lifecycle and
   capacity accounting. Post-release stale packets cannot act on a reused frame.

Conditions2–4 are not established by current native Finish. Therefore no new
certificate, release endpoint, shadow free or SourceRetained=false receipt was
added. Permanent pinning remains independently enforced.

## Smallest next implementation task

Implement an explicit **all-participant CU/AT admission-closed join before the
physical drain/copy boundary**, using the existing driver/CP native child-ACK
machinery. Then extend that existing drain to cover accepted producer/connection
queues and cache descendants, ensuring old queued writes complete BEFORE the
final dirty flush/copy. Do not pause one receiver and acknowledge it while other
producers can still send into it. The test's old message must complete safely or
have an actual exactly-once retry disposition, never be dropped to pass a test.

This needs coordinated changes to the current driver/CP control ordering and
RDMA/transport drain contract, not one local fullyDrained predicate. A separate
source-PMC token/duplicate-admission repair is also required before stale pulls
can be trusted across physical reuse. A source-only token filter or a PA-only
retired-address table cannot repair the queued-write/cache-reference case.

These are implementation-sized follow-ups using existing components; they are
not a claim that global retirement is impossible, nor authorization for another
controller/scheduler. This phase stops at the demonstrated missing certificate.
After those changes, rerun the strict lifetime tests, add actual allocator reuse
and stale-frame tests, and only then connect one checked source-release operation.
Repeated migration/unpinning is a separate task even after reclamation works.
