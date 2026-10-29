# Phase 2 — memory-system validation

**Decision: P2 FAIL. STOP before Phase 3.** Local/remote access and isolated
single-page migration work. Supplemental MMU-interface testing returns stale
data during migration; a bounded allocator test also fails rollback. Neither
shared component was repaired.

**Scoped result:** P2-A–D PASS; P2-E ordinary CU cases PASS, supplemental MMU
contract FAIL; P2-F PASS for tested readers; P2-G BLOCKED; P2-H FAIL; P2-I demand
mapping PASS, proactive PTE-only prefetch NOT IMPLEMENTED. The passing cases
are insufficient for general LIBRA integration readiness.

## Preparation and preservation

Date: 2026-10-29. Branch **LIBRA**, commit
`b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged. The complete roadmap,
STATUS, feasibility matrix, Phase 1 evidence and relevant checked-out sources
were reviewed before code. No AGENTS.md applied. [Initial provenance](../../results/libra/p02/provenance-start.json)
records the working tree, stashes, Go version, dependencies and prior evidence.
There were no tracked/staged modifications at entry; prior docs, paper/roadmap,
`llll.zip` and GRIT artifacts were already untracked.

Go 1.22.2 and the existing local MGPUSim/Akita v3 modules were used with
`GOTOOLCHAIN=local`, `-mod=readonly` and `-count=1`. No branch change, merge,
dependency update, baseline architecture change or LIBRA policy implementation
occurred. Final preservation checks and the exact artifact inventory are in
[final-validation.json](../../results/libra/p02/final-validation.json) and
[artifact-manifest.json](../../results/libra/p02/artifact-manifest.json).

## Harness, observations and scope

[memory_test.go](../../mgpusim/research/libra/memory_test.go) builds the stock
R9Nano platform: **GPU IDs 1 and 2**, 64 CUs/GPU, serial engine, 4 GiB/GPU,
**4096-byte pages**, 64-byte requests, existing ROB/AT/caches/TLBs/MMU/network.
CPU bookkeeping device 0 is never used as a GPU. No timing parameter was tuned.

Each fixture allocates one page through the real driver. Ordinary non-unified
allocation provides the existing no-migration mechanism; unified pages initially
reside on GPU 1. Initialization uses a real DMA H2D command into that GPU-resident
allocation, manually admitted before running the engine. This is **not CPU
first-touch migration**. No magic copy or direct backing-storage write is used.

Synthetic coalesced requests enter the actual CU vector-memory port. Native
`VectorMemAccessInfo` records let the real CU consume responses and perform
existing shadow-buffer replay. `CanWaitForCoalesce` is set, with no ISA lane or
register destination. Tests exercise the actual memory and migration protocols,
but do **not** prove live wavefront register restoration or instruction retirement.
FIR regressions execute real kernels but do not close this unified-memory gap.

The independent CPU byte reference is
`(i*37 + floor(i/64)*19 + seed*53) % 251 + 1`: seed 1 initializes, seed 2 is the
local overwrite, seed 7 the dirty migration. All bytes are nonzero and vary
across cache lines. Reads compare every byte. PMC payload hashes independently
check the copied data against that reference. Native IDs, replay IDs, response
counts, page snapshots and timestamps are retained.

The only production source addition is [driver/memoryinspection.go](../../mgpusim/driver/memoryinspection.go),
a value-only snapshot API for page-table state and migration bookkeeping.
It schedules no work and exposes no mutable object. Call it with the engine
stopped or on its serial event thread; it is not a parallel-engine API.
Existing port/engine hooks provide other observations, enabled only in tests
or the explicitly requested FIR observer. Ordinary FIR/platform code is unchanged.

`Engine.Run()` drains work between serialized operations. Access latency ends
at CU response retrieval, not at the later quiescence timestamp. A 100 μs
simulation bound is a fatal-failure guard, not a delay masking incomplete work.
Pending requests are event-triggered one 1 ns cycle after a real control send.

## Commands and evidence

From repository root, using a fresh output directory on each invocation:

```bash
python3 scripts/libra-phase2.py --section memory --out results/libra/p02/recheck-memory
python3 scripts/libra-phase2.py --section timing --out results/libra/p02/recheck-timing
python3 scripts/libra-phase2.py --section regression --out results/libra/p02/recheck-regression
python3 scripts/libra-phase2-report.py --root results/libra/p02
```

Memory/regression commands currently **exit 1** on genuine failures. The script
gates B on A, C on B, and D on C, continues independent checks, refuses to
overwrite results and never advances phases. Actual runs used `memory/`,
`timing/`, `regression/`, then `regression-final/` after adding native source replay.
Each contains exact argv/cwd/environment/exit codes in `commands.json` and raw
`.log` output. Test JSON retains assertions, failures, complete ordered port
events, operations and initial/final mappings. FIR observer event sequences
are compressed JSONL. [analysis.json](../../results/libra/p02/analysis.json) is
mechanically derived by [libra-phase2-report.py](../../scripts/libra-phase2-report.py).

For every matrix row, the exact focused command is the following, from
`mgpusim/`, replacing `A` with that row's selector suffix. H uses `./driver/internal`.

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local LIBRA_P2_OUT=<absolute-new-output-directory> \
  go test -mod=readonly -count=1 -run '^TestP2A$' -v ./research/libra
```

Supplemental selector: `'^TestP2E_MMUQueue$'`. Final ordinary pending selector:
`'^TestP2E$'`; see [pending-final.log](../../results/libra/p02/pending-final.log)
and [supplemental commands](../../results/libra/p02/supplemental-commands.json).

## A. Experiment summary

All integrated cases use one 4096-byte page at VA/aligned VA **0x1000**, initial
PA **0x100001000** on GPU 1. Migration allocates **0x200001000** on GPU 2.
Common assertions cover validity, page size, initial owner, reference data,
exactly one logical completion, positive simulated latency and empty final
driver migration bookkeeping. AT-bottom physical demands, outgoing RDMA demands
and PMC traffic are counted separately. RDMA responses reconcile one-for-one.

| Test / selector | Initial state; expected behavior | Actual assertions and metrics | Result / evidence |
| --- | --- | --- | --- |
| P2-A / `A` | GPU 1 non-unified page; read, overwrite, reread all lines; GPU 2 idle | 192 correct completions/physical demands; full PTE unchanged; 0 RDMA, 0 migration/copy; init 747 ns, final 18912 ns | **PASS** [A](../../results/libra/p02/memory/p2a/TestP2A.json) |
| P2-B / `B` | Same initial page; GPU 2 reads without migration | 64 correct reads and matched RDMA replies; 4096 reply payload bytes; owner/PA/full PTE unchanged; 0 PMC; final 28834 ns | **PASS**, five identical runs [B](../../results/libra/p02/memory/p2b/TestP2B.json) |
| P2-C / `C` | Unified GPU 1 page; warm source TLB, then GPU 2 triggers real migration | One migration; 64 unique source chunks/4096 actual payload bytes; 64 destination writes/ACKs; every byte correct; valid TLB PA/owner correct; final owner 2/pinned; later GPU 2 reads local. Primary control 4650 ns, PMC 592 ns | **PASS isolated move** [C](../../results/libra/p02/memory/p2c/TestP2C.json) |
| P2-D / `D` | Unified GPU 1 page; overwrite all bytes with seed 7, then migrate | 64 acknowledged CU writes; 64 dirty L2→DRAM flush writes with ACKs before copy; all copied payloads and destination bytes correct; control 4660 ns, PMC 589 ns | **PASS** [D](../../results/libra/p02/memory/p2d/TestP2D.json) |
| P2-E / `E` | Second GPU 2 or GPU 1 request after migration starts; additional source replay case after shootdown send | Destination request merges/waits; early source read completes safely. Source replay admitted 1894 ns, sent twice with different IDs, completed once at 5907 ns; no stale bytes | **PASS scoped ordinary cases** [pending-final](../../results/libra/p02/pending-final/) |
| P2-E supplemental / `E_MMUQueue` | Real migration plus second translation at existing L2 bottom port after new mapping publication; bypasses normal MSHR merging | MMU exposes incomplete destination; L2 accepts response for same PID/VA despite unmatched RespondTo. Last-line demand returns 64 zeros, completes 3719 ns; PMC completes 3798 ns | **FAIL**, aggregate E unsafe [reproducer](../../results/libra/p02/memory/p2e-mmu-contract/TestP2E_MMUQueue.json) |
| P2-F / `F` | Two readers of same page, serialized then admitted together at 748 ns; no shared writes | Both complete once correctly, exactly one migration; pinned owner 2; full destination verified. Serialized/concurrent final 14630/13770 ns | **PASS tested readers** [F](../../results/libra/p02/memory/p2f/) |
| P2-G / `G` | Unified page; ordered GPU 1→2→1→2 accesses | Owners `[1,1,2,2,2]`; one owner transition/migration; 4096 copy bytes; returning GPU 1 uses one RDMA demand; final owner 2, final 7775 ns | **BLOCKED repeated migration**; passing limitation assertion is not capability PASS [G](../../results/libra/p02/memory/p2g/TestP2G.json) |
| P2-H / `H` | Actual allocator/table, one frame/device, no timing platform | Full-destination panic preserves mappings, no fallback/eviction. Source frame retained after replacement+free. Failed two-page allocation leaves unreturned VA 0x2000→PA 0x3000 and consumes capacity | **FAIL rollback**, capacity recovery/reclamation BLOCKED [H](../../results/libra/p02/memory/p2h/TestP2H.json) |
| P2-I / `I` | GPU 1 non-unified page; GPU 2 demands mapping then reads two lines | First response equals original PTE; valid remote entries in GPU 2 L1/L2; second line reuses mapping without MMU request; 2 RDMA, 0 copies; final 2298 ns | **PASS demand mapping**, proactive PTE prefetch NOT IMPLEMENTED [I](../../results/libra/p02/memory/p2i/TestP2I.json) |

H is a functional allocator probe: no fabricated simulated timing or claim of
timed eviction/migration. No gigabytes were allocated to fill simulated memory.

## B. Remote-access proof

P2-B starts/ends with GPU 1 owner, PA 4294971392, valid, non-unified, unpinned,
not migrating. All GPU 2 RDMA reads target that original physical page.
Responses reconcile exactly once and match every reference byte. First read
1065 ns; remaining 63 reads 370 ns each. There are zero migration requests,
PMC pulls or copy responses. This proves owner-preserving demand remote access,
not a page transfer or LIBRA PTE prefetch.

## C. Migration ordering and visibility

Primary P2-C absolute times (ns):

| Boundary | Time |
| --- | ---: |
| GPU 2 trigger admission / MMU migration send | 1567 / 1967 |
| Driver drain sends / last drain ACK | 2118–2119 / 2711 |
| Shootdown send | 2712 |
| 112 cache-flush sends / last cache ACK | 3268 / 3381 |
| 97 TLB invalidation sends | 3382 |
| Shootdown complete; publish destination PA/owner, IsMigrating=true | 3775 |
| Copy command / PMC accepts | 3776 / 4072 |
| Last destination write ACK / PMC completion | 4663 / 4664 |
| GPU restart send / MMU destination translation | 4961 / 5113 |
| Triggering demand completes correctly | 5475 |
| Last RDMA restart ACK | 6617 |

Assertions verify drain-before-shootdown, cache-ACKs-before-TLB-invalidation,
shootdown-before-copy, all destination writes-before-PMC-completion and
copy-before-destination-translation/demand. **Early mapping publication was
observed, not assumed safe.** Ordinary merged demands wait, but the supplemental
MMU test exposes a hole. Destination demand can complete before final source/RDMA
restart; its data is correct in the isolated case. Full-control cost includes
that final restart, not just the PMC timer or demand completion.

Final global PTE is valid, pinned, non-migrating, owner 2. Source TLB entries
are invalidated; valid checked vector/L2 entries use current PA/owner.
**Cached flags are snapshots:** the first migration response still carries
`IsMigrating=true, IsPinned=false`, because MMU `processMigrationReturn` constructs
it before updating those fields. TLB flags therefore do not equal final global
flags. They must not be treated as a future migration-state oracle.

P2-D explicitly checks 64 dirty flush writes and ACKs before copy initiation,
then checks copied payload hashes and all destination bytes. Each migration
moves 4096 payload bytes; source DRAM reads and destination DRAM writes each
also total 4096 bytes. These memory-side bytes are not additional migrated payload.

## D. Timing repeatability

Unchanged two-GPU FIR command, all data checks PASS, all times **ns**:

| Run | Workload end | Verification interval | Final |
| --- | ---: | ---: | ---: |
| 1 | 12534 | 871 | 13405 |
| 2 | 12559 | 872 | 13431 |
| 3 | 12559 | 872 | 13431 |
| 4 | 12558 | 871 | 13429 |
| 5 | 12558 | 871 | 13429 |

| Run | A final | B final | C final | C full control | C PMC |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 18912 | 28834 | 14630 | 4648 | 590 |
| 2 | 18912 | 28834 | 14630 | 4648 | 590 |
| 3 | 18912 | 28834 | 14592 | 4610 | 552 |
| 4 | 18912 | 28834 | 14630 | 4648 | 590 |
| 5 | 18912 | 28834 | 14630 | 4648 | 590 |

A/B initialization, admissions and every latency repeat identically; analysis.json
retains all arrays. C varies by 38 ns with deterministic admission; its variation
occurs in the PMC interval in these runs. Host command submission alone cannot
explain all observed variation.

[The optional FIR observer](../../mgpusim/samples/libra-microbench/main.go) uses
the same FIR class/platform/input. Its workload times were **12559, 12559,
12559, 12533, 12559** ns, verification 872 ns each. It adds host observation
work, so this is a separate diagnostic cohort, not a replacement baseline.
All five driver traces have identical command order/admission and initialization:

- Initial H2D completions: 746, 1380, 2014 ns.
- Kernel setup copy starts: 2016/2016, 2706/2707, 3336/3338 ns.
- Kernel command starts: 3966/3968 ns; driver launch sends 3967/3969 ns.
- Kernel completions GPU 1/2: 11665/12558 ns in runs 1,2,3,5;
  11663/12532 ns in run 4. The difference is in execution, not initialization.
- Verification command duration: 870 ns each, plus 2 ns at public ROI boundaries.

Full event sequences first diverge as early as **455 ns**, event index 1733:
GPU 1 RDMA tick versus L2TLB tick at the same timestamp. Different event counts
can also yield the same final time. Serial execution does not imply stable
equal-time ordering.

Concrete source candidate chain: [PortOwnerBase.Ports](../../akita/sim/portowner.go)
iterates a Go map; [platform createGPU](../../mgpusim/samples/runner/timingplatform.go)
passes `gpu.Domain.Ports()` into the connector;
[EndPoint.sendFlitOut](../../akita/noc/networking/switching/endpoint.go) notifies
ports in slice order; [NotifyPortFree](../../akita/sim/ticker.go) schedules ticks;
[eventHeap.Less](../../akita/sim/eventqueue.go) compares time only, without a
stable tie breaker. Asynchronous driver admission is another potential ROI
boundary influence. **No controlled architectural intervention proves a single
cause.** The exact historical 36 ns pair remains unattributed. These runs
confirm real variation and narrow its location without assuming Go scheduling.

Do not average it into an apparent speedup. Local/remote costs are repeatable
in this fixture; migration and FIR performance comparisons need an approved
ordering investigation and explicit uncertainty policy.

## E. Calibration — isolated-path diagnostics

| Quantity / observation boundary | ns |
| --- | ---: |
| First local 64-byte read, cold translation/line, CU send→retrieve | 761 |
| First remote read, matched initial state | 1065 |
| Later distinct local cold line, warm translation | 68 |
| Later distinct remote cold line, warm translation | 370 |
| Incremental steady remote cost | **302** |
| AT→L1 translation round trip, first / warm hit | 696 / 2 |
| L2→MMU mapping round trip, no data migration | 690 |
| MMU request retrieve→translation send | 102 |
| Full migration control, five runs | 4648, 4648, 4610, 4648, 4648 |
| Triggering CU access, five runs | 3906, 3906, 3868, 3906, 3906 |
| PMC-only timer, five runs | 590, 590, 552, 590, 590 |

Translation-only intervals occur inside normal demand-driven translation;
there is no proactive PTE operation. Steady reads target distinct lines and
perform actual RDMA, not local cache hits. First remote-local difference is
304 ns; the denominator uses matched warm-translation lines 1–63, all 302 ns.

`N_break_even = full migration control ns / 302 ns per incremental remote read`

Individual ratios: **15.3907, 15.3907, 15.2649, 15.3907, 15.3907 accesses**.
Numerator: successful MMU migration send to last RDMA restart ACK retrieved by
driver, including drain/flush/invalidation/allocation/copy/restart. It excludes
the triggering page walk and includes control work after destination demand
may finish. This is a full-control diagnostic, not application stall or an
approved PPC parameter.

Difference from the paper's approximately 200 is unsurprising for 4 KiB pages,
64-byte lines, one outstanding demand, the stated cache/DRAM initialization and
a different network. The PCIe wrapper computes bandwidth fields without passing
its flit size into the generic connector; the latter defaults to 64-byte flits,
one channel and the configured 140-cycle switch stage. See
[pcie.go](../../akita/noc/networking/pcie/pcie.go) and
[connector.go](../../akita/noc/networking/networkconnector/connector.go).
No parameter sweep or architecture equivalence is claimed.

B measures 64 RDMA requests/responses and 4096 actual response payload bytes.
C measures 64 PMC pulls/responses and 4096 actual copy payload bytes, separately
from source reads/destination writes. Exact link utilization, flit overhead and
saturated bandwidth are **not measured**.

**General migration calibration/PPC use is blocked by the MMU failure.** These
numbers describe only the passing serialized path, not overlapping translations.

## F. Regressions and limits

Both modules ran separately with exactly `go test -mod=readonly -count=1 ./...`.
[Final commands](../../results/libra/p02/regression-final/commands.json) record
exit codes and raw output. Akita PASS; MGPUSim FAIL on the new capacity rollback
and MMU-contract reproducers. Existing allocator Ginkgo specs and other existing
packages pass. No failed assertion was weakened, skipped or opt-in hidden.
Original two-/four-GPU FIR checks both pass, with raw final logs in
`regression-final/`; earlier regression evidence is preserved too.

Development failures remain under `development/`: incorrect import/type/build
paths were corrected; missing CP-port observation was corrected by attaching
to public CP fields, which its builder does not register in `Ports()`. No
simulator repair was substituted. An initial source-replay regex also selected
the MMU test; its output was preserved before the correctly anchored E run.

Unverified: parallel/race-detector correctness; arbitrary backpressure;
multi-process, multi-page or >2-GPU migration stress; concurrent shared writes;
ISA-level migration replay. Native memory replay has two sends/one completion,
but instruction register restoration remains unverified. Permanent pinning
prevents safe repeated-copy pressure experiments without semantic changes.

## G. Minimal repair proposals — none applied

1. **Early MMU response and stale TLB response acceptance.**
   [MMU.sendMigrationToDriver](../../akita/mem/vm/mmu/mmu.go) checks same-owner/pinned
   before active migration, after [driver.preparePageForMigration](../../mgpusim/driver/driver.go)
   publishes the destination. Queue-only `markPageAsNotMigratingIfNotInTheMigrationQueue`
   can clear a marker while a copy remains active. [TLB.parseBottom](../../akita/mem/vm/tlb/tlb.go)
   matches PID/VA without checking `RespondTo` against `reqToBottom.ID`.
   Supplemental injection bypasses normal L2 merging; natural ordinary-CU
   reachability was not demonstrated, but the MMU interface contract fails:
   64 zero bytes escape before copying completes. Smallest proposed repair:
   hold queued responses for the active PID/VA until copy-write completion;
   track active state separately from queue membership, respect sender capacity,
   and construct completion PTEs after updating final flags. Independently reject
   mismatched TLB response IDs. This changes overlapping-translation latency;
   non-migrating behavior should remain unchanged. Verify this reproducer,
   ordinary merge/replay, full response-buffer backpressure, multiple pending
   requests, unrelated pages/PIDs, stale responses after flush/restart and FIR.
   **Explicit shared-protocol approval required.**

2. **Non-transactional allocation failure.**
   [memoryAllocatorImpl.allocatePages](../../mgpusim/driver/internal/memoryallocator.go)
   allocates/inserts one page at a time, advancing `nextVAddr` only on success.
   [Device.mustHaveSpaceLeft](../../mgpusim/driver/internal/device.go) panics on
   page two, leaving page one consumed and mapped with the virtual cursor
   unchanged. Proposed minimum: preflight capacity or roll back all frames and
   mappings on failure, including batch remap; preserve prior mappings/cursor.
   A structured error plus driver/MMU cancellation/fallback is a separate API
   decision. Successful allocation should be unchanged, failure behavior changes.
   Test zero/exact/one-short capacity, partial rollback, retry, batch remap and
   allocation bookkeeping. **Approval required; no eviction implemented.**

3. **Frame lifetime and pinning.** Replacement overwrites the old mapping;
   driver never frees saved source PA after copy success, and Free releases only
   the destination. Later repair needs explicit frame reservation/reclamation
   tied to confirmed copy success/rollback and protected outstanding users.
   Freeing the replaced VA is not a valid fix. Separately,
   [MMU.processMigrationReturn](../../akita/mem/vm/mmu/mmu.go) pins permanently.
   Any repeatable on-touch/unpin policy changes baseline semantics and requires
   approval plus sharer tracking, invalidation, repeated-migration and capacity
   validation. Pinning precludes credible repeated LIBRA versus timed-GRIT
   comparisons. Analytical GRIT remains a different comparator.

4. **Timing ordering.** Preserve traces; next investigation should observe actual
   registration order and equal-time event ordering before selecting a fix.
   Sorting ports or changing tie breaking affects timing/arbitration and was not
   applied as instrumentation. The Phase 1 exact 36 ns cause remains unresolved.

## H. Tier decision and Phase 3 prerequisites

**Stock demonstrated:** GPU-resident initialization, local read/write,
owner-preserving RDMA and demand mappings, isolated clean/dirty migration,
merged pending reads, native memory-request replay and two concurrent readers.

**Small unapproved shared changes:** active-migration gating, stale-ID rejection,
final PTE flags, allocator rollback, possibly deterministic ordering. Reclamation
and repeatable migration require coordinated lifetime/protocol choices.

**Tier-1 remaining blockers:** MMU and capacity correctness failures, pinning,
source-frame retention, timing uncertainty and unverified live instruction
replay. **NO-GO to Phase 3 under the P2-PASS entry gate.** Approve a bounded
repair/validation follow-up first.

**Tier-2 fidelity blockers:** CPU first-touch/memory service, per-GPU MMUs/walkers,
paper TLB hierarchy, SM/ISA equivalence, interconnect calibration, capacity/
eviction and timed comparator baselines remain as in [Phase 1](01-feasibility-matrix.md).
No exact paper reproduction is claimed.

Future Phase 3 can use existing hooks for CU-port accesses, L1/L2/MMU translation
messages, TLB hit/miss tasks, physical RDMA and migration control boundaries.
Original CU identity is not propagated through translations, and an L2 miss is
not automatically a paper-equivalent far fault. No authentic per-CU training
schema, far-fault classifier, MMAT, predictor, access estimator, PPC or active
prefetch was added. This bounded validation dump is not a Phase 3 training API.

**STOP for review. Phase 3 is neither authorized nor started.**
