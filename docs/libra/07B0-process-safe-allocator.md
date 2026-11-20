# P7B0 process-safe allocator

Pre-code contract, after separate validated P7A checkpoint
`b95c85614566151996de6136083ba84902503db6`. Branch LIBRA, existing local v3/alpha31
modules unchanged. Original diagnostic is preserved verbatim under
`results/libra/p07b0/original-p7a-allocator-diagnostic.go.txt`.

Reverse page identity becomes `(native PID, page-aligned byte VA)`. Add a PID-aware,
atomic range-release method; Driver.FreeMemory supplies ctx.pid and the allocated
buffer's full size. Invalid/unowned/non-base/already-freed pointer returns an error,
without setting freed. Every page is validated before any physical release. Legacy
Free/RemovePage remain one-page operations, supported only for an unambiguous VA;
ambiguous release panics before any mutation. Remap uses process-aware identity,
preserves atomic capacity rollback and continues retaining replaced source frames.

Driver release is a host/quiescent operation: reject active engine/queued work,
known dirty GPU buffers and migrating pages. This is conservative restriction,
not a newly invented flush/reclamation protocol. Arbitrary untracked direct CU
requests or concurrent host use/free are not proven safe. P7B1 must additionally
guard its real pending services and granted holders. No changes to pinning or copy.

The final gate, exact commands and source inventory follow below. P7B1 began
only after the separate B0 PASS manifest was written.

## Implemented repairs

`driver/internal/memoryallocator.go` now uses `pageKey{PID,VAddr}` for every reverse
lookup/publication, validates remap/replacement identity before reserving frames,
and adds `FreeRangeForPID(pid,base,bytes) error`. It prevalidates the entire rounded
page range and current mappings before removing any entry or returning frames.
The legacy methods scan only to establish uniqueness, never to choose an arbitrary
PID; two matches fail before mutation. Existing reservation/rollback remains intact.

`driver/api.go:FreeMemory` checks the registered context/process, live allocation
base, queued work/engine/dirty/migration preconditions; it passes native PID and
whole buffer size to the allocator, then marks only the owning buffer freed.
Contexts sharing a PID can release that process's buffer; an unregistered context
cannot impersonate it. Interior pointers/partial buffer frees are rejected. The
internal PID-aware range API supports whole-page ranges for internal callers;
legacy Free remains one page. This repairs the old public multi-page buffer leak
without changing legacy one-page behavior.

A new conservation test exposed an additional necessary buddy correctness bug:
`devicebuddymemstate.go:allocateMultiplePages` marked a parent's occupied-child bit
only when the selected free block exactly matched the requested level. Selecting
a larger non-root child and splitting it failed to mark the parent. Later freeing
its sibling could coalesce over live frames. The correction updates that parent
whenever a non-root free block is removed, whether or not it will be split.
`TestP7B0BuddyLiveSibling` reproduces physical overcommit before the one-condition
repair and passes afterward. No eviction, timing or migration policy changed.

## Validation matrix

| Case | Actual assertions / tests |
|---|---|
| B0-01/02 | `TestP7B0DriverCrossPID`, both freeing orders, regular/buddy; actual Driver.Init/AllocateMemory/FreeMemory, equal VA, distinct frames, other PID bytes/mapping/buffer unchanged, both frames reusable |
| B0-03 | `TestP7B0DriverInvalidAndAtomic`, `TestP7B0AllocatorIdentity`: unallocated wrong PID/context cannot release another PID |
| B0-04 | Invalid/non-base/interior/zero/duplicate pointers rejected; failed/migrating middle page leaves whole buffer/range untouched |
| B0-05 | Original R3 exact-fit/short/OOM/retry/cursor tests retained;20 allocation/free cycles for both allocators; new live-sibling overcommit regression |
| B0-06 | Both PIDs' identical-VA Remap/AllocatePageWithGivenVAddr preserve the other's reverse/PTE identity |
| B0-07 | Original H rollback and R3/R4 tests; only two reverse-map test lookups changed to explicit PID keys. Original P7A bug test saved verbatim, then converted to strict permanent correctness assertions |
| B0-08 | Buffer marked freed only after full release success; wrong context, pending queue, active engine, dirty and migrating-page errors preserve live buffer |
| B0-09 | Remap explicitly retains original source frames; release targets destination only. R4 retention remains BLOCKED capability |
| B0-10 | Five focused repeats, targeted race, old phase regressions, complete modules, original FIR2/4 via the runner below |

Evidence class: bounded driver/allocator unit and backing-storage correctness,
plus actual timed baseline regressions. Driver cross-PID byte checks do not claim
a timed memory migration or a new process/TLB lifetime protocol. Buddy tests use
power-of-two backing capacities; existing non-power-of-two/non-4-KiB buddy behavior
is not generalized by these results. Unsafe lifecycle preconditions remain explicit.

Failing-first outputs: `results/libra/p07b0/driver-before.log`, `buddy-before.log`,
and the initial `focused-after.log`. No failing assertion was deleted or weakened.
The diagnostic's original source and previous evidence remain available. The only
existing mock API extension is in `driver/mock_internal_test.go`.

Reproduce from root, fresh output:

```bash
python3 scripts/libra-phase7b.py --out results/libra/p07b0/new-cohort
```

Final authoritative commands/results: `results/libra/p07b0/validated-final/`.
All Go commands use GOCACHE=/tmp/libra-phase0-go-cache, GOTOOLCHAIN=local,
`-mod=readonly -count=1` (focused repeat explicitly `-count=5`). No dependencies
or previous result files changed. Exact B0 gate is recorded after the runner ends;
there is no P7B code commit without user review.

**P7B0 PASS before B1 starts:** all8 authoritative commands exit0, including5
focused repetitions/race, both full suites and original FIR2/4. Entry evidence for
B1 is saved separately in results/libra/p07b1/initial.json. B0 code stays uncommitted.

## Final evidence and review boundary

[P7A checkpoint metadata](../../results/libra/p07b0/p7a-checkpoint.json),
[all8 B0 command argv/env/exits](../../results/libra/p07b0/validated-final/commands.json),
[B0 gate](../../results/libra/p07b0/validated-final/gate.json), and
[full source inventory and purposes](../../results/libra/p07b1/files-changed.json).
The B1 final regressions rerun B0 on the combined implementation, including the
stationary holder guard and regular/buddy conservation tests.

Original FIR2/4 commands (from `mgpusim/`) remain:

```bash
go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12
go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 4 -length 1024 -page-bits 12
```

Both CPU verifiers passed. B0-only workload/verify/final ns:2GPUs
12524/871/13395;4GPUs15460/871/16331. Functional correctness, not exact FIR timing,
is the regression gate. The B1 final cohort records its fresh timings separately.

No source frame is reclaimed after remapping. This repair covers process identity,
atomic release/rollback and the demonstrated buddy occupancy defect; it does not
supply arbitrary concurrent CPU/GPU use/free, process-lifetime invalidation,
migration epoch tracking or eviction. P7B code is left uncommitted pending review.
