# P9I global migration synchronization

The opt-in global protocol now closes CU/AT production on every GPU before
pausing physical consumers. Accepted physical work drains before the final dirty
flush and real page copy. The P9H delayed-write counterexample passes the new
source-snapshot assertions. **This is a synchronization repair, not a complete
physical-frame retirement certificate. Source frames remain allocated.**

## Reviewed entry

Branch `LIBRA`, reviewed P9G HEAD
`867475bd350df81aab6a11868b8d29ac860f6305`. P9H's nine intended file hashes and
99 artifact hashes matched their manifests. Its controlled diagnostics, focused
race checks, separate complete module suites and original FIR2/4 checks were
rerun. The five tagged retirement requirements failed as documented. Exactly ten
reviewed files (tests, reports, analysis script, compact manifest) were committed
as **`7f5e49ce5e641b2d7dfb8fc92feee139e9c2b3b3`**. No production mechanism was
committed as P9H; unrelated files, bulk evidence and the pre-existing
`results/libra/RAW_EVIDENCE.md` deletion were excluded and preserved.

The new P9I work remains uncommitted. Full command metadata and logs are under
`results/libra/p09i/checkpoint/` and `regressions/`.

## Demonstrated original defect

The original RDMA drain immediately pauses `ToL1` and checks only its two
transaction arrays. A physical request in a direct-link sender buffer or paused
receive queue is outside those arrays. CU/AT closure happens later, followed by
cache flush/copy/restart. Thus an accepted old store can miss the copied image,
then create a dirty old-source line after the flush. P9B restart overlap may move
its ACK before Finish without retiring that dirty descendant.

P9I's failing-first assertion observes the original real old physical store ACK
at 12,189 ns after copy start at 8,748 ns. It uses the preserved P9H full-platform
fixture and native ports; no arbitrary latency or fake ACK. The default-OFF P9H
counterexample and strict unmet capability tests remain executable.

## Existing components and corrected ordering

`Platform.EnablePhysicalQuiescence()` is explicit serial-platform setup on the
existing native epoch authority. The pilot flag is `-physical-quiescence=true`;
its default is false. Default hardware, scheduler, page size, network, capacity,
predictor, estimator, maintenance, PPC equation and executor policy are unchanged.

```mermaid
sequenceDiagram
    participant D as Existing driver/epoch
    participant C as All registered GPU CPs
    participant A as CU / ROB / AT
    participant R as RDMA / caches / DRAM
    participant P as Existing PMC
    D->>C: Correlated producer-closure command
    C->>A: Native CU shadow flush, then AT/ROB closure
    A-->>C: Production stopped; accepted physical requests retained
    C-->>D: Every GPU producer-closure ACK
    D->>C: Existing RDMA drain, accepting old traffic
    C->>R: Keep physical consumers running
    R-->>C: Existing transactions, queues and responses drain
    C-->>D: All real drain ACKs
    D->>C: Existing final cache flush / TLB invalidation
    R-->>C: Dirty writes and actual matched DRAM ACKs
    C-->>D: All shootdown ACKs; physical idle rechecked
    D->>P: Existing timed 4096-byte native copy
    P-->>D: Matched complete-copy ACK
    D->>C: Existing guarded or P9B overlapping restart
    C-->>D: All required GPU and RDMA restart ACKs
    D->>D: Native ownership commit and Finish
```

1. Driver reserves the existing pending destination and closes visibility through
   the existing epoch. It sends the existing shootdown envelope with a new
   `ProducerClosure` flag to all registered GPUs. This phase does **not** perform
   cache reset, invalidate early, copy data or publish ownership. Epoch remains
   `reserved`. Parent/child IDs, GPU source port and native token still correlate
   every response. A separate closure ACK set must join before drain admission.
2. CP uses existing CU flush/shadow preservation, then closes existing ATs and
   ROBs. AT clears untranslated work for native CU replay, but retains its
   existing `inflightReqToBottom` records. While stopped, it consumes matching
   physical responses without sending them to a paused ROB. No old physical
   operation is removed merely to satisfy a predicate. Existing CU shadow state
   owns the logical retry; translated writes finish before the final snapshot.
3. Once every GPU closes production, the native RDMA drain keeps `ToL1` accepting
   old traffic. It waits on a serial read-only conjunction over **existing**
   state: AT physical inflight records; cache transactions, bank/stage buffers,
   writeback fetch/eviction records and pending senders; RDMA inside/outside
   parents and ingress; DRAM transactions; DMA and CP pending host-copy state;
   local direct-link queued sends and physical receive queues. It does not infer
   global idle from one empty receiver array. No second request ledger is added.
4. Direct connections are inspected including their sender-side buffers. Remote
   requests retain their existing RDMA/cache/AT parent until the response returns;
   an in-network request cannot disappear from the conjunction just because its
   receiving RDMA has not seen it yet. The existing tick polls the conjunction
   while other GPUs drain; no timer substitutes for completion and no simulator
   clock, scheduler or latency constant changes.
5. Only after real all-GPU drain ACKs join does CP perform the existing final
   dirty flush and TLB invalidation. It skips a second CU/AT discard, which would
   destroy retained shadow state. Resident dirty lines are allowed in the
   pre-flush idle check; the existing flusher must issue their actual writes and
   receive their exact ACKs. Driver rechecks physical idle after both the drain
   join and final flush join. Reopened/unaccounted traffic fails closed, retaining
   source/resources; it cannot start copying or commit ownership.
6. Existing PMC copy, 4096-byte ACK matching, guarded/P9B restart joins, ownership
   commit, visibility reopening, requester mapping and PPC confirmation remain
   authoritative. Closure does not change requester versus selected destination.

The existing driver already suspends new host command admission while a native
migration is active. Inspection additionally includes copies already buffered
in CP/DMA. Concurrent arbitrary external physical injection is not a supported
memory API; the safety tests deliberately insert a retained old physical request
at the actual ingress boundary to exercise the drain, without deleting it.

## Boundaries of the queue proof

The supported path is the serial R9 platform with its existing local direct
connections and registered two/four participants. Unknown physical component
inspectors are rejected during binding; unknown local transports conservatively
remain non-idle. AT/ROB virtual queues may retain cancelled translations for
native replay, but closed ATs cannot issue their old physical addresses. Existing
TLB generation/epoch guards and global restart still reject old grants/responses.

Global physical consumers must remain running through this join. This is not the
blocked P9C page-scoped AT fence or asynchronous execution. There is no new
migration controller, translation hierarchy, scheduler or page table. The
read-only predicates neither erase requests nor manufacture ACKs.

An accepted physical transaction that never returns can hold the drain join;
there is no invented timeout or recovery certificate. Reopened traffic detected
at a driver join is an explicit migration error. The controlled short-copy case
separately terminates incomplete through existing RunChecked diagnostics. General
missing-response recovery remains outside this bounded correctness result.

## Completion-observation correction

The longer correct closure/drain interval exposed pre-existing queued CU replies
whose request object had already been reissued under a new ID. Native CU handlers
reject those superseded IDs. The pilot audit and P3 completion observer previously
counted every retrieved receipt as a completed logical demand, creating a false
second completion and potentially false counter evidence.

A failing-first port-observation test preserves the exact old/retry object link.
The pilot now records such receipts separately. The existing bounded ancestry
node retains the **original native request object**; when its ID differs from an
old response ID, the collector records `superseded_receipts` in its summary and
emits no successful `demand_complete` for that rejected receipt. The real retry
must still complete once. No request is suppressed from the simulator; no count
is inferred from another CU or future history. The JSONL event schema and parser
are unchanged. Exact live/offline replay validates the corrected observed stream.

## Explicit stop at incomplete retirement

The corrected synchronization provides a stable source image for the tested
accepted CU/AT/cache/RDMA/DRAM traffic. It does **not** authorize old-frame reuse.
`DataPullReq` still contains only physical address/size/message metadata at the
source PMC. A captured old pull replayed after corrected Finish still initiates a
source read; destination rejection happens afterward. The enabled-path diagnostic
proves this remaining blocker. Source retention makes that read safe today.

No allocator source-release endpoint or retirement certificate is added. No frame
is reclaimed, no capacity is falsely credited, and no destination is freed.
Permanent pinning and the one-shot restriction remain. The smallest next action
is to carry/validate the existing native lifetime/token at **source PMC read
admission**, proving rejection of stale/wrong-source/wrong-epoch pulls before a
physical read. Then validate the complete queue/lifetime proof and a single
checked source release/reuse. Repeated movement remains a separate gate.
