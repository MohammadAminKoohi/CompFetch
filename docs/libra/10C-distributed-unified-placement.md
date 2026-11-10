# P10C cold distributed-unified placement

The new `Driver.AllocateUnifiedMemoryDistributed(ctx, bytes, gpuIDs)` creates a
fresh logical unified buffer with contiguous, balanced whole-page blocks in the
supplied physical GPU order. Earlier partitions receive remainder pages. It
accepts one to four distinct registered physical GPUs. It never remaps an
existing virtual address. `AllocateMemory`, `AllocateUnifiedMemory`,
`AllocateUnifiedMemoryOnGPU`, `Distribute` and `Remap` keep their existing behavior.

P10B was independently reviewed and checkpointed as
`6f81cb391ff2613aff17f5b22be33ff1c68d869c` on branch `LIBRA`, after focused cache,
immutable-retry/completion, native repeated-movement and original-application
checks. Its 60 measurements and P10A's 90 measurements were reviewed without
rerunning either dataset. Bulk results, unrelated user files and the existing
`results/libra/RAW_EVIDENCE.md` deletion were excluded. See
`results/libra/p10b/checkpoint-review.json` and `results/libra/p10c/checkpoint/`.

## Native allocation contract

The existing driver owns one buffer entry and a consecutive VA range. The
existing native allocator reserves all physical groups before inserting any
mapping. The native page table gives each page its normal unique allocation
birth and mapping version 1. Birth is per page, as in the existing allocator;
there is no invented buffer-wide generation. PID, VA, PA and physical owner
remain authoritative in the original page table and allocator reverse mapping.
Every data page is born `Unified=true`, valid, unpinned and not migrating.
No later flag toggle or visibility-guard exception is used.

The optional allocator capability leaves the original allocator interface and
its existing callers/mocks unchanged. The driver excludes engine execution,
requires an actually registered nonzero-PID context, time zero and empty,
non-running command queues. The native preflight rejects existing mappings,
range/birth overflow and any installed visibility/migration/mutation authority.
This is serial cold setup, before registration and computation, rather than a
concurrent hot-placement API. A second fresh buffer is permitted during this
setup; replacing an existing buffer is impossible through this interface.

Frames come from the existing regular or buddy allocator and retain the
original physical aperture geometry. If a later GPU reservation fails, its own
reservation rollback and the outer earlier-group rollback return every frame.
No VA cursor or driver buffer is published on failure. The publication error
path removes any already-inserted pages and restores frames; the monotonically
increasing birth serial is never rolled backward or reused.

There is no source buffer or materialized data to move during this fresh
allocation. Initial placement has no physical copy and introduces no artificial
delay. The application subsequently initializes the buffer through its existing
real timed H2D path. This follows the original allocation contract; it does not
copy initialized bytes through an unrecorded host shortcut.

## Three distinct Transpose profiles

| Profile | Initial allocation | Native identity | Eligibility |
|---|---|---|---|
| Original stationary distributed | Existing AllocateMemory + Distribute/Remap | Non-unified, finalized version 2 | Stationary; data migration rejected |
| GPU1-resident unified (P10B) | Existing AllocateUnifiedMemory | Unified, birth/version 1 | Native migration eligible |
| `transpose-distributed-unified` (P10C) | New fresh allocation API | Unified, birth/version 1, block owners 1–4 | Native migration eligible |

The new harness flag is `-transpose-distributed-unified`, together with
`-transpose-width 256` (or conditionally 512), `-num-gpus 4 -unified
-epoch-visibility`. Both input and output use equal contiguous blocks. These
sizes divide four exactly, so block boundaries match the original stationary
application distribution. Placement is an explicit application configuration,
independent of future traces, prediction, counters or PPC. Original ISA,
uint32(i) input bytes, workgroup offsets, four useful kernels and independent
CPU transpose verification are preserved. Auxiliary code/argument allocations
retain their original stationary behavior and are not misclassified as unified
data pages.

## Tests and evidence

The failing-first native test reports the missing allocation capability in both
allocators (`allocation-failing-first.log`). That initial invocation also contains
a driver-test compile setup error (bool compared with nil); it is not claimed
as driver behavioral evidence. The corrected driver tests and all native
allocation tests subsequently pass. Early application-test failures were test
setup errors: counter flags in non-counter modes and treating auxiliary code
pages as unified data. The application assertions were corrected to test the
actual declared data range; no production guard was weakened.

`TestP10CDistributedUnifiedAllocation` and `FailureIsolation` verify four owners,
valid independent physical frames, native births/versions, PID/VA collisions,
free/double-free behavior, invalid GPU lists, overflow, late-group OOM rollback,
uneven blocks, overlap rejection, ordinary cold unified registration and
rejection after lifetime authority setup. Both regular and buddy implementations
are exercised. Driver tests additionally check one logical buffer, context
identity, failed allocation cleanup, legacy API behavior, queued-command and
warm-clock rejection. VM tests check range/birth overflow and PID isolation.
The real application test uses the original four-GPU ISA in stock, visibility
and combined modes, checks initial identities, all outputs, useful work and
existing exactly-once completion assertions. Focused allocation/preflight race
checks run five times.

Exact commands, executable/source freeze, pilots, matched measurements and
final regression results are in `results/libra/p10c/`. The application report
records the actual original PPC outcome; migration eligibility does not imply
that the policy chooses a physical migration.
