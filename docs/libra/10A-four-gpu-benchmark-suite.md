# P10A four-GPU application suite

Entry branch LIBRA; reviewed P9J checkpoint
`c84b19f22b75ffbf01245718f9d4d082b75af0ee`, parent
`588100652f86ab84cc36d77b21f1933e77b638ae`. All36 P9J intended inventory
hashes matched, fresh native/lifetime checks and separate full Akita/MGPUSim
suites passed before the38-file checkpoint. Only intended source, tests,
scripts, documents and small manifests were committed. Bulk evidence and the
unrelated pre-existing RAW_EVIDENCE.md deletion were excluded. P10A is uncommitted.

## Applications and fixed definitions

| Profile | Original application/ISA | Small pilot | Evaluation | Four-GPU useful partition |
|---|---|---:|---:|---|
| `fir-original`, `-fir-partitioned` | Hetero-Mark `FIR`,16 taps |1024 outputs|4096 outputs|One distributed input/output; native global offsets;256/1024 outputs per GPU|
| `transpose-original` | AMD APP SDK `matrixTranspose` |256² values|512² values|Original workgroup X-offset partition;16384/65536 outputs per GPU|
| `convolution-original` | AMD APP SDK `simpleNonSeparableConvolution`,3×3 mask |62² outputs,64² padded input|126² outputs,128² padded input|Original padded-grid split; first three GPUs1024/4096 outputs each, fourth772/3588|

FIR uses the benchmark's original input[i]=i, coefficient[i]=i and native
distributed non-unified allocation. It is distinct from P8P's replicated
full-input FIR schedule and the existing unified shared-handoff mechanism tests.
Transpose preserves original uint32(i) input bytes, ISA, local block storage,
four concurrent grid partitions and square-transpose reference. Convolution
preserves the original all-one integer image, all-one float mask, padding,
native distributed input/output, local mask per GPU, original offsets and ISA.
Its CPU reference performs the independent2D nine-tap calculation for every
output. These are applications already present in the repository, not new
memory-access generators. No hsaco binary is modified or rebuilt.

The existing SHOC stencil implementation was inspected but not selected: its
host exec launches on the last selected GPU, despite creating multiple queues.
Making it a useful four-GPU stencil would require a new decomposition/halo
contract. Existing Convolution already provides a four-GPU application partition.

All primary allocations are **stationary non-unified**. They remain migration
ineligible. Existing cold finalized version2 registration proves exact native
PID, allocation birth, version, owner and PA; the migration guard is not bypassed.
Proactive remote PTE mapping remains supported. A zero-migration policy result
does not authorize converting these pages into unified memory.

## Host admission and baselines

Adapters reuse the existing performance harness, collectors, MMAT/MMP,
estimator, PPC, executor and native services. Original kernels and their queues
are parked before engine admission so requester-local visibility can be
registered on a genuinely cold hierarchy. Per-GPU copies precede their dependent
kernels; all four application partitions are then admitted together, followed
by complete output delivery and CPU checks. This cold host admission is an
explicit evaluation profile, not a claim that its absolute timing equals the
unmodified sample CLI's blocking initialization sequence.

Stock, visibility-only, shadow, PTE-only, migration-only and combined modes
execute identical useful computation and native initial placement. Every mode
retains the independent CU request ledger and CPU output hash. All four GPUs
must complete useful kernels and actual vector writes. The mode checker compares
initial mappings, output hashes and complete logical-request multisets, including
read/write, address, GPU and byte count. It verifies exactly-once completion and
preserves any native retry ancestry.

Full ROI starts at simulated time0 and ends after final output delivery. It
includes initialization, kernels, synchronization and verification-copy traffic.
Kernel span and initialization are reported separately. They never replace ROI.
Simulated capacity stays4GiB/GPU; original network, page size4096, scheduling,
costs370/4648ns, threshold4 and maintenance0 are fixed. Counter delivery and CPU
PPC software callbacks remain untimed modeled Tier-1 evidence, not hardware
interrupt measurements. Historical P3 stays PARTIAL.

## Preflights, amendments and unsupported variants

Definitions were recorded before execution in `results/libra/p10a/experiment-plan.json`.
The initial FIR plan inadvertently referred to the P8P replicated harness as
`fir-original`. That raw profile is identifiable by `fir_partitioned=false`.
Its4096-element four-GPU stock run quiesced with a kernel pending and is invalid
as a timing result. The repository's actual partitioned FIR passed a separate
native16384-element diagnostic. `plan-amendment.json` therefore adopts the
existing original partition/inputs for primary FIR, keeping the declared sizes;
it does not search input/policy values for speedup. Initial replicated pilots
and their failed larger run are preserved separately, excluded from evaluation.

Larger512 Transpose passed stock/visibility/shadow, then hit the existing
256-action retained identity limit. This was a bookkeeping bound, not native
queue capacity. A cold finite upper limit4096 is now accepted by the same
executor and MMU endpoint; the application harness requests it. Existing shared
pilot defaults remain128/256, native command/response ports remain16 and native
migration-history limits are unchanged. Positive boundary tests accept256/4096,
reject4097 and reject repeated warm setup. The failed actual workload and its
successful rerun establish the practical need. No policy or timing changes.

The explicitly separate `transpose-unified` pilot uses the benchmark's existing
AllocateUnifiedMemory alternative, initially GPU1-resident, without Distribute
or stationary-proof bypass. Its true stock control installs no LIBRA epochs.
That width256 stock run stops with `Transpose kernel pending` after engine
quiescence, before output verification. The INCOMPLETE marker, exact command,
configuration and stack are retained in `unified-pilot/`. Active comparisons
are **BLOCKED** without a valid matched stock baseline. This phase does not
repair stock unified kernel fault/restart progress or silently select another
baseline. No incomplete capture contributes to performance or accuracy.

## Metric contract and recording

P8S finite-workload denominators apply. Candidates exclude initiating pages;
unique keys are PID/allocation birth/VPN/requester, and instance accuracy is
reported separately. Future demands are retrospective scoring only. Full
captures use actual event-ID order even at equal times. Compact repetitions
use strictly later simulated timestamps. Same-time-only candidates without
retained event order receive explicit lower/upper accuracy bounds. Exact primary
accuracy comes from representative full streams; no ordering is invented.
Unallocated/unused candidates remain in the denominator.

One read-only field, `PageActionObservation.NewMappingService`, records whether
the actual existing visibility Admit incremented its proactive-service counter.
Tests distinguish new admission from an already-Ready ACK. This field changes
no service, packet, latency or policy. It prevents native mapping acknowledgments
and demand joins from being misreported as new prefetches. Completed new services
include unused ones in PTE accuracy; no PTE is counted as local data. The native
counter and admission receipts must agree. Existing timestamps distinguish
zero-service Ready ACKs from pending demand joins. A demand that arrives during
a new service can use that PTE while being late: successful completion after the
grant establishes use; first-demand issue before grant is not timely coverage.

Timely data coverage uses the matched visibility-only logical remote-owner data
demands, not RDMA transactions. Zero completed speculative migrations gives
data accuracy N/A (0/0) and zero data coverage where denominators are nonzero.
Native mappings, source/destination/requester, proposals, failures, deferrals,
physical bytes and synchronization are separately reported. Migration-only
retains the existing explicit mapping-action mask; shadow executes no proposals.
Their unexecuted logical proposals are distinguished from pending physical work.

After small and large mode correctness checks, the fixed evaluation is3
applications ×6 modes ×5 independent processes =90 complete runs, executed
sequentially. Representative repetition1 preserves full policy/visibility
traces; repetitions2–5 retain compact CU, pipeline, native and timing ledgers.
All raw simulated times are retained, including negative results. Source and
executable hashes are frozen. No polished research figures are produced.

The original two/four-GPU shared-handoff and same-region profiles remain
regressions, not extra diverse applications. P9J's actual native lifetime tests
remain authoritative for retirement/reuse/repeated movement. No unrestricted
recovery, asynchronous/page-scoped execution, full-aperture routing, eight-GPU
execution or published23-benchmark reproduction is claimed.
