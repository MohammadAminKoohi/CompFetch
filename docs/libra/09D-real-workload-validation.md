# P9D — genuine two-GPU Matrix Transpose validation

**P9D PARTIAL.** Cold finalized-mapping compatibility and genuine two-GPU
execution are validated. The original online policy selects no physical LIBRA
action on this workload. No additional data-prefetch result or speedup is claimed.
P9C remains BLOCKED and historical P3 remains PARTIAL.

## Reviewed P9C checkpoint

Entry branch LIBRA, HEAD `298e1ac6c102c61770a8263bde29279f1bcf2c30`.
Reviewed the actual six P9C tests, reports, source boundaries and original paper
(especially IV–VI). Verified 1,294 P9C evidence hashes and reproduced all 17
analysis outputs byte-for-byte. Fresh full module suites passed, as did P9C
boundary races ×5, P9B native races ×5, the original migration/allocator/counter/
replay regressions and original FIR 2/4 GPUs ×5. The AT-fence requirement still
fails for reads and writes; three lifecycle requirements and routing also remain
FAIL/BLOCKED. Fresh old shared-kernel stock/optimized runs remain CPU-correct:
1,914,507 / 1,912,351 ns, 32 / 31 copies, original 34/31/2/1 active accounting.
This one pair does not replace the prior five-trial timing distributions.

Reviewed P9C checkpoint: **`e98376bf08352e1bd5afb7b7582eff999c889bc9`**.
Twelve intended files only: six tests, two reports, STATUS, the small P9C
analysis/README and checkpoint manifest. No simulator production changes, bulk
results, archive or unrelated deletion entered that commit. Review metadata is
in `results/libra/p09d/checkpoint/` and the committed
`results/libra/p09c/checkpoint-reviewed.json`. P9D remains uncommitted.

## Workload selection before activation

The sizes were predeclared: pilot width 128, evaluation width 256; two actual GPUs,
one PID, 4096-byte pages, original 4 GiB capacities and ideal network. No input,
placement, latency, threshold, maintenance or cost search was performed.

Actual source: `mgpusim/benchmarks/amdappsdk/matrixtranspose/matrixtranspose.go`,
`initMem` and `exec`. Both GPU queues receive an original `matrixTranspose` ISA
kernel before either queue is drained. Each grid covers half the useful work;
GroupXOffset distinguishes them. The initial source is `uint32(i)`, both buffers
use AllocateMemory followed by Distribute, and the CPU reference is a transpose.

The unchanged original benchmark was run through the existing P3 trace CLI at
both sizes, including its CPU verifier and launch/completion observation. Width256
has 4,096 vector requests/GPU and 2,048 remote vector transactions in total.
All 192 observed GPU/page vector-access lifetimes have repeated accesses. Thus
this is a real remote-page workload, not a choice based merely on regular strides.
SpMV substitution was unnecessary; no second benchmark was implemented.

Retrospective examination finds 64 output pages shared by both GPUs, with 32
vector requests from each GPU to each shared page. Both GPUs' input reads are
local; their output writes create the remote traffic. Balanced whole-workload
counts do not prove a profitable move. They are not future estimates supplied
to PPC or a claim about critical-path savings.

Evidence: `predeclared-plan.json`, `original-commands.json`,
`original-characterization.json`, `retrospective-per-page.json` in the new results.

## Minimal compatibility change and its safety boundary

Original Distribute finalizes native mapping **version 2**, before any GPU demand.
The existing RegisterPage deliberately rejects it. That original API and its
`TestP8TTransposeVisibilityBoundary` rejection assertions remain unchanged.

The new `DemandVisibility.RegisterFinalizedPage(page,binding,writable)` accepts
only a cold **non-unified version 2** page whose complete expected Page and
MappingIdentity exactly match the current native table. It checks PID, VA, PA,
owner, validity, page size, allocation birth and mapping version. Existing
started/sealed admission and mutation guards remain. Wrong identity, hot setup,
changed mapping, and ABA reuse with identical final PA/owner/version are rejected.
Registration neither allocates nor copies memory and does not change ownership.

This uses the same visibility row and native authority. `cold_registration`
contains the actual accepted Page/Binding and BeforeCUAdmission evidence, copied
into the existing VisibilityProof. It is not a new page table or holder directory.
The shared proof validator and strict P3 parser require that evidence for this
specific later-version stationary case. Missing fields (including false-valued
page flags), stale identities, and attempted unified/epoch substitutions fail.
Legacy version 1 proofs and completed unified-epoch proofs retain their contracts.

The trust boundary is the existing cold serial platform setup, not an arbitrary
boolean in an input trace: EnableDemandVisibility checks all TLB coldness, and
the adapter parks all kernels before running the engine. The service mints the
proof only after native equality and admission checks. Every subsequent grant
and TLB use still rechecks the current native lifetime/token. Free/remap protection
remains installed. This proof certifies stationary setup, **not page-scoped
physical-reference retirement or safe moving registrations**.

## Real caller and unchanged component connection

`samples/libra-performance/transpose.go` adapts host admission for the original
benchmark's existing kernel binary, exact arguments/grids, local storage, input
bytes and AllocateMemory+Distribute placement. The common performance harness
continues to own the existing collector, MMP, estimator, PPC, executor, request
watcher and reporting; none is duplicated. Both parked kernels are submitted
together, followed by complete output delivery and CPU-reference verification.

The host float slice is only a byte carrier: Float32frombits(uint32(i)) reproduces
the original uint32 bytes, and verification compares Float32bits against the
independent integer transpose reference. It does not numerically convert or
change the original input. The actual 8,192 vector request signatures and all
128 data-page native PAs/owners match the unchanged original width 256 benchmark.
All six modes have identical initial mappings and output hashes. This manual
host adapter is disclosed; no exact original-runner event-order identity or
paper-level timing equivalence is asserted.

The exercised chain is real CU demand → P3 L2 learning/visibility observation →
original per-CU MMP/MMAT → causal estimator → original Prediction/PPC batch →
existing executor. It reaches 320 safe deferrals, **not native LIBRA admission**.
Ordinary demands receive 67 real timed visibility services. They are not proactive
prefetch completions. No synthetic trigger, count, prediction or decision is used.

The new real-kernel integration test reconciles both GPUs' useful writes, all
logical completions, exact observed fault/prediction identity, native proof,
per-candidate nullable estimates and original PPC entries. Existing replay.go
reproduces the entire audit SHA and full MMP/estimator/counter/PPC/stream state
for all four policy modes and the original shared-page optimized stream.

## Why no operation is selected

Representative width 256: 67 genuine Tier-1 faults, 192 vector L2 learning misses,
64 predictions and 256 candidate instances. All 320 PPC entries defer for
`insufficient_requester_estimate`; proposals, native admissions, confirmations,
rejections, cancellations and outstanding actions are all zero.

The local evidence path is functioning: 8,192 successful vector lookups split
into 6,144 local and 2,048 remote roots. Local eligibility is
4,480 hits + 384 misses + 1,280 merges. Of the 6,144 local roots, 3,595 have no
monitor at lookup, 2,460 do not address the monitored VPN, and 89 contribute to
the existing estimator. Nineteen threshold samples apply 76 units, with 13 pending.
There are no stale, unproven, wrong-source or duplicate units.

The six CUs with known estimates differ from the eight CUs issuing predictions.
For GPU 2/CU 4: local input lookup is at 10540 ns and completion at 11299 ns; its
first actual L2 learning miss is at 15001 ns for remote output VPN 77, with a
visibility prediction at 15396 ns. It has no local bound monitor and no owner
report. Earlier local translations were merged/cached, without a new downstream
L2 miss attributed to this CU. Its MMAT way appears only for remote output work.
Other CUs' valid samples cannot be borrowed to fill this estimate. The same
pattern occurs on GPU 1; source-specific causal details are in the analysis JSON.

This is not an observed saturation, wrong-PID, mapping-generation, maintenance
or Equation2 arithmetic defect. Unknown is never converted to zero. The physical
path has an additional, independent limitation: these original allocations are
non-unified/stationary. `mmu/pageaction.go:parsePageAction` and
`MigrationEpochs.Begin` still reject their migration. **That guard did not cause
the 320 deferrals**: no proposal reaches it in this experiment. No unsafe flag
flip, mapping-version bypass or injected decision was used to exercise it.

## Changes and validation

Production changes:

- `akita/mem/vm/demandvisibility.go`: explicit cold finalized registration and
  native binding proof in the existing service.
- `mgpusim/research/libra/trace/{schema.go,jsonkeys.go}`: strict optional proof
  validation; no fabricated event or changed trigger classification.
- `mgpusim/samples/libra-performance/main.go` and new `transpose.go`: opt-in
  original benchmark adapter reusing all existing pipeline/reporting machinery.

New tests: `akita/mem/vm/finalized_visibility_test.go`,
`mgpusim/research/libra/trace/finalized_visibility_test.go`,
`mgpusim/samples/libra-performance/transpose_test.go`.
New scripts: `scripts/libra-phase9d-{run,analyze}.py`.

The absent finalized-registration interface fails first in
`finalized-registration-before.log`; its final native/identity/race tests pass.
The ABA fixture specifically preserves PA/owner/version 2 while changing birth.
Parser tests reject missing/malformed proof and wrong native identities.
The native service still waits its existing32 cycles and completes exactly once.

Final full `go test -mod=readonly -count=1 ./...` suites pass separately: Akita29,
MGPUSim34 tested packages. Native/VM, standalone pipeline, driver/allocator,
P9B, P9C and new identity races pass. Figure 8/maintenance pass five explicit race
repetitions. A race-built actual width 256 kernel passes. Original FIR 2/4 CPU
checks pass at final13431/16331 ns. Five known tagged capabilities still FAIL:
AT fence, physical retirement, repeated migration, post-control recovery, and
full-aperture routing. Normal PASS is never counted as their implementation.

Exact commands/statuses: `results/libra/p09d/regressions/commands.json`,
`replay-commands.json` and the evidence README. No unapproved dependencies,
scheduler, latency, memory capacity, migration policy, pinning, reclamation,
recovery or page-scoped execution change was made.

## Remaining gate and next task

Broader active data evaluation still needs an explicitly reviewed migratable
finalized-distribution contract; current non-unified registrations are stationary.
First, however, resolve the demonstrated cold-start/merged-translation monitoring
contract for the actual predicting CUs, preserving authentic origin and causal
counts. Changing Equation2, borrowing counts or inventing a miss is not a repair.
Even known estimates might correctly reject moves for this balanced workload.

Page-scoped execution is **not demonstrated necessary for the next milestone
by this zero-action result**. It cannot supply the missing evidence or make
stationary pages eligible. It remains important for hiding already-selected
copies in the separate shared-page workload, where P9C's proof is still absent.
Source retention, pinning, fail-stop restrictions, routing and paper-fidelity
differences remain. **STOP after P9D.**
