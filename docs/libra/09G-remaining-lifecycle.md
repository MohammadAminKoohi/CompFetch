# P9G remaining lifecycle and research limits

The new connection permits a single selected move to a GPU different from the
requesting CU. It does not authorize moving the page again. Native destination
pinning, retained source frames, one-shot visibility generations, global migration
serialization and complete drain/flush/copy/restart barriers remain unchanged.

Permanent pinning prevents subsequent ownership changes; it is **not evidence
that PPC avoids ping-pong**. Four-way demand can change after a successful move,
but the current native lifetime cannot follow that change. A later requester can
receive a correct remote mapping, not an unrestricted second data migration.

| Remaining behavior | Existing affected code | Smallest necessary follow-up / proof |
|---|---|---|
| Physical-reference retirement | `akita/mem/vm/addresstranslator/addresstranslator.go`, existing TLB/cache/writebuffer code, `mgpusim/timing/rdma/comp.go`, Akita direct/network queues and DRAM controller, PMC | Establish a native lifetime certificate covering translated-but-unsent requests, queued/in-flight physical traffic, dirty evictions/writebacks, late responses and all grants for the old allocation/mapping. Existing global acknowledgments and PTE visibility holders do not prove this. Reproduce delayed read/write/eviction/network references and reject them or finish them safely before retirement. |
| Safe repeated move of the same page | `akita/mem/vm/{migrationepoch,demandvisibility_epoch}.go`, MMU/driver/CP epoch code, allocator, original executor/PPC lifecycle | After retirement proof, extend the existing one-shot generation/epoch transition with complete requester invalidation and capacity/rollback rules. Verify1→2→3 and return movement, dirty data, same VPN/PID collisions, old grant/ACK rejection and exact capacity conservation. Do not clear IsPinned in isolation. |
| Reclamation/reuse | `mgpusim/driver/internal/memoryallocator.go`, driver epoch reservations, native page-table birth/version handling | Only after retirement is certified, release exactly the retired source frame once; exercise delayed references after reuse, OOM/retry, wrong process/generation and no double free. Source retention remains required today. |
| Post-control failure recovery | Driver/CP/PMC epoch and native ACK joins | Define safe partial-copy/missing-ACK/late-response cancellation or failover before any GPU resumes uncertain mappings; existing experiments fail-stop instead. No general rollback is implemented. |
| Page-scoped asynchronous execution | AT/TLB/cache/RDMA physical-send fencing and non-target state preservation; P9C diagnostics | Requires the separately blocked page-range admission/reference proof. P9B overlaps restart tails only. No useful computation during copy is inferred from kernel lifetime overlap. |
| Full-aperture routing | Existing platform GPU address routing boundary | Fix and independently test the final-frame/aperture boundary before larger physical-address coverage. Current small allocations do not exercise that unsupported boundary. |
| Paper-equivalent observations | Current two-level TLB/shared MMU and modeled completed-local-L1 counter path | Tier-1 visibility faults and modeled local samples are real simulator events, but not the paper's per-GPU fault architecture or NVIDIA counter interrupts. Historical P3 stays PARTIAL. |

The next indispensable lifecycle task is a **bounded native physical-reference
retirement proof**, beginning at the demonstrated AT physical-send boundary and
covering downstream references. It is a prerequisite for safe reclamation and
unpinning, not work performed in P9G. If the next scientific experiment only
needs another page's first movement, the present bounded model can be used with
explicit limits; repeated movement is essential only for evaluating changing
ownership of the *same* page.

No eight-GPU activation, source reclamation, repeated movement, asynchronous
page-scoped migration, general recovery or replacement LIBRA component was
implemented. No live no-coordination ablation with original semantics exists;
the paper's ablation remains unavailable rather than being replaced by a new
policy. A positive workload result is not required for functional correctness,
and no paper-comparable performance claim follows from these tests.
