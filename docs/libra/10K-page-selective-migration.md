# P10K — Page-selective migration

**PASS — safe opt-in page-selective migration, unrelated GPU progress during
isolation and copying, and verified source reclamation/reuse.** The five-run
16-tap bank median falls from 143,951 ns with global LIBRA to 102,997 ns with
selective LIBRA. Visibility-only remains faster at 85,703 ns: this is an
execution-protocol improvement, not a demonstrated net LIBRA prefetch benefit.
P9J global remains the default; P10G early restart and the new `-page-selective`
mode remain separate explicit options.

## Safety contract established before production changes

The sole authority remains `MigrationEpochs` and its immutable token `(PID,
VA, allocation birth, mapping version, epoch, source GPU/PA, destination GPU,
native request ID)`. One migration executes at a time. Physical caches retain
their existing PID0 address convention; the virtual instruction cache uses the
original PID/VA. A physical range is useful only while that exact source frame
remains exclusively reserved to the old allocation lifetime.

1. Bind every ordinary AT's existing actual-send fence before execution. Native
   Begin closes A. Already-translated but unsent requests must revalidate;
   logical A requests remain held with original ancestry and birth. B continues.
2. Drain accepted old-A descendants by their actual request/response parents,
   physical spans and **separate victim/fetch addresses**, including transport
   sender/receiver queues. An addressless reply must join its original parent.
   Empty local arrays and global-idle observations are insufficient.
3. Selectively finish/invalidate A cache state without resetting B directories,
   pipelines, MSHRs, responses or translations. A dirty victim is copied into
   its existing eviction transaction before its cache way may be reused. Its
   actual write ACK remains required even when the initiating demand is B.
4. Prevent new old-A fills/writes after that cut. Selective translation control
   must retain A waiters and preserve B; the virtual instruction-cache side
   must not serve/reinstall old A data while its downstream AT holds a miss.
5. A generation-bound certificate requires all required native participant and
   child ACKs, A's real physical retirement, clean/absent source state and the
   installed producer fences together. No timeout or Boolean ACK substitute.
6. Reuse the original 64-chunk PMC copy, source-pull lifetime validation,
   acknowledged 4096 bytes, authoritative ownership/version commit, requester
   mapping, checked source release and subsequent migration eligibility.
7. B must complete useful work during both isolation and copying. Neither a
   component test nor an intersecting kernel lifetime proves real CU progress.

The cache operation alone cannot authorize copying or release. The complete
producer, transport, cache, participant and source-PMC conjunction below is
required, and an incomplete proof fails closed.

## Entry checkpoint

P10J's 119 inventory hashes and 121 intended Git paths were verified. Fresh
writearound, virtual-parent and bank-contract race tests pass three repetitions.
Checkpoint `e65df79` contains only the reviewed P10J files; bulk captures,
binaries and the unrelated `RAW_EVIDENCE.md` deletion were excluded. The sealed
P10J cohort is the fixed historical reference, not a new P10K measurement.

## Source-level attribution correction

The existing global cache control resets whole directories/MSHRs/pipelines.
The TLB control is different: CP already sends only A's PID/VA in `WithVAddrs`.
Unrelated resident B translations are retained, but every addressed flush resets
all MSHRs/responding state and pauses the TLB; restart consumes queued traffic.
This phase must measure preservation of those live B lifetimes, not claim that
all resident B TLB translations were previously invalidated. Cache invalidation,
TLB-state loss, retries and real application/GL0 controls must remain distinct.

## Implemented protocol (explicit opt-in)

`Platform.EnablePageSelective` / `-page-selective` cold-binds the existing
native authority on the serial two/four-GPU R9 topology. It is mutually
exclusive with early restart; global migration remains the default. One native
migration executes at a time. Unsupported component topologies reject during
cold setup. The allocator/page table, MMP/MMAT, counter, estimator, PPC equation,
PPC Resume, workload ISA, placement, hardware capacities and timings are not
replaced or tuned.

The page-specific native sequence is:

1. **Admission and reservation.** Use the genuine current binding and existing
   allocator reservation. Reject overlapping authoritative source mappings.
   Native Begin closes A's visibility/grant lifetime. All ATs revalidate the
   physical send, including a previously translated send that was backpressured.
   The virtual instruction cache additionally holds A before its directory
   lookup, so an old cached instruction hit cannot bypass the downstream AT.
2. **Page close.** Four correlated CP joins invalidate only A's TLB entry and
   retain unrelated resident entries, MSHRs, responding entries and queued work.
   Delayed invalid A translations receive a negative translation-attempt
   disposition; the bound AT retains the original logical root/birth and later
   performs a genuine fresh translation. No CU/ROB flush or pause is issued.
3. **Initial page drain.** Existing RDMA controllers inspect actual A parents
   and transport queues without suspending B ingress. This is an initial
   observation, **not** the final source-snapshot certificate. A B miss may still
   create a dirty A victim while A cache data remains resident.
4. **Selective cache join.** Existing caches retire A demands, fills and victim
   descendants, write back dirty A bytes through their real banks/write buffers,
   and wait for actual memory ACKs. A dirty victim has separate physical
   identity even when B caused it. Immutable eviction metadata/data survives
   cache-way reuse. Clean A data is invalidated; B directories, pipelines,
   MSHRs, responses and valid data are retained. A virtual instruction MSHR may
   retain a purely logical miss at its closed AT; an old physical child,
   response or bank fill must first retire.
5. **Isolation.** The authoritative token, current source mapping, four actual
   control joins, page-specific physical drain, A-data absence and immutable
   AT/cache bindings must all hold. Accepted addressless responses join their
   existing parents. Source-PMC and DMA checks include every own transaction
   and queued endpoint transfer; unrelated endpoints on their shared memory
   buses do not count as outstanding PMC/DMA work. No global physical-idle
   condition or fixed wait substitutes for this conjunction.
6. **Copy and commit.** Only the existing epoch-validated source PMC may read
   the isolated source. The original native copy reads 64 chunks and requires
   all 4,096 acknowledged destination bytes. Ordinary B requests continue
   through the same cache/RDMA/DRAM arbiters. After copying, the certificate,
   page physical references and source-PMC descendants are checked again.
   Checked source retirement precedes ownership/version commit and exact
   allocator release; Finish reopens A and wakes retained original requests.
   Safe unpinning and a subsequent legitimate move use the existing P9J rules.

A held A request is removed from a shared directory/translation head while its
original logical transaction remains retained. This avoids making B wait on
that head. Finite cache/port/CU capacity and actual instruction dependencies
still apply. Old replies may complete an accepted **pre-admission** logical
read after its physical work has retired; that is not a new old-frame access
and is not scored as unrelated B progress or timely local-data prefetch use.

After isolation, B cannot evict dirty A data because no dirty/resident A block
or accepted old A fill remains. New A physical production is closed at the
actual AT send boundary. The virtual instruction cache prevents an A cache hit
or reinstall from escaping that cut. Native ordinary free remains subject to
its existing cache-clean/process guards; only the checked migration release
can recycle a migrated source. No arbitrary hot-free or physical-packet
injection capability is added.

## Necessary source connections

- Cache protocols carry an optional immutable native page token. Writeback
  flushing retains real eviction children through their actual write ACKs;
  writearound/writethrough selectively invalidate without hard reset.
- AT/TLB and virtual instruction-cache paths retain original roots, birth and
  retry ancestry. A later page control cannot strand an older delayed reply.
- Read-only physical-span/queue inspections cover actual requests, separate
  dirty victims/fetches, RDMA network parents, DRAM operations and addressless
  responses. They do not dequeue requests or generate completion credit.
- Existing CP/driver epoch state gains distinct page-close/page-drain/page-flush
  joins. No global restart ACK is synthesized. The same PMC, source-lifetime
  validation, allocator reservation/release and native action confirmation run.
- DMA and source-PMC reuse the endpoint-specific transport inspector already
  used by early restart. Their accepted own operations remain mandatory; whole
  connection idleness is retained for the original global/ordinary paths.
- Native evidence has an explicit `PageSelective` protocol discriminator and
  stage order. The existing causal audit records real CP→PMC command/ACK IDs,
  validates the actual selective terminal lifetime, and schedules no events.

## Failing-first results and preserved negative runs

Focused failures precede the selective dirty-cache, unrelated TLB/MSHR,
virtual-instruction hold, retained AT retry and older-page reply corrections.
A B-triggered dirty A victim test also exposes a wrong-source same-ID write ACK;
matching now includes the real eviction destination. Correct bytes and the
actual subsequent ACK remain required.

The first bank development failures are preserved. One rejected initial-drain
join confused an observation with final dirty isolation; the final certificate
still requires every real dirty descendant to finish after cache control. A
separate observer failure incorrectly expected global restart messages after a
selective operation; selective completion now validates its actual native
committed token, protocol response, full bytes and retirement/release.

The **first sealed cohort is excluded**, including its completed timings:
repetition 2/selective failed closed at isolation. A same-input reproducer and
new real-connection tests expose remaining connection-wide DMA/source-PMC idle
checks that incorrectly count unrelated B packets. Endpoint-specific inspection
repairs this integration while preserving own accepted requests and queued
physical sends. No failed certificate is ignored; no failed or incomplete run
is a performance sample. Original data/seals remain under
`pre-certificate-final-cohort/`. All accepted results below come from the fresh
final source/executable cohort. Temporary diagnostic logging was removed.

## Verification and measurement gate

Controlled native tests verify clean/dirty GPU1→2→3→1 movement, four real control
participants, complete source bytes, 64 source read descendants, 4,096-byte copy
ACKs, source release, actual allocator reuse under another birth, stale source
pull rejection, four retained A demands, and unrelated CU-port reads/writes
strictly during both isolation and copying. Additional A demands are admitted
during the copy and must wait for the committed binding. These are controlled
mechanism tests, not policy-generated benchmark prefetches.

The identical-action native comparison uses the same three moves and B reads
in global, early and selective modes. Global and early each force one DRAM
refetch of the warmed B line after each A move; selective forces none. Every
B root/request ID and native interval is recorded in the final
`validation/selective-native-race.log` and `matched-native-actions.json`.
This proves a specific collateral-cache cost. It does **not** assign all extra
application RDMA traffic to cache flushing: placement changes, A invalidation,
retries, normal eviction and policy feedback must remain distinct.

The final real-ISA gate uses the unchanged original one-tap FIR control and
P10J's 16-tap analysis bank. A fixed five-mode matrix and five sequential
repetitions follow correctness/trace integrity. Report native invalidation
**control commands** separately from cache-line counts; no line count is
inferred from a reset command. Native page-selective controls touch A only,
while ordinary application DMA/GL0 controls retain their existing semantics.
Exact first/last native PMC timestamps and original CU completion IDs establish
copy overlap; all-page-close ACK to isolation intervals establish selective
pre-copy progress. The completed gates and measurements follow.

## Accepted experiment and reproducibility

P10J is checkpointed at `e65df79d7837a6966d070ae4dedacc53e29ef39f`.
The final executable SHA256 is
`522245d568a1dfe1ea3ad06e01cd04ff26368135415999e2d75e528de342b57b`.
`freeze.json` hashes all Go sources/module files and the predeclared plan;
every process journal records its exact argv, cwd, exit and executable hash.
No production source changed after that seal. Five correctness pilots precede
25 accepted sequential measurements, five per mode, on the same executable.
The extra visibility trace is an attribution capture, not a sixth timing sample.

The original Hetero-Mark 16-tap FIR analysis bank uses `-fir-bank 2 -length
16384`: four GPUs, three useful kernels/GPU, 12 kernels total, all 64 CUs/GPU
issuing requests, and **196,608 independently CPU-verified outputs**. It retains
128 eligible remote destination-page lifetimes and 161,672 eligible remote
logical data accesses/run. The useful vector-operation, initial native mapping
and output signatures match across all modes. Each GPU initially has 323,584
allocated bytes; there is no capacity-pressure experiment. Replaced attempts
retain ancestry and have zero completions; terminal logical requests complete
once. Every accepted run ends with no unfinished CU request; active PPC pending
and waiting populations both end at zero.

Hardware remains four R9-based GPUs, 64 CUs/GPU, 4 GiB/GPU, 4 KiB pages, original
network/DRAM, original 370/4,648 ns PPC costs, threshold four and maintenance
zero. DMA-certificate mode remains OFF. Stock retains reactive physical demand
migration; visibility-only retains remote service. Neither is relabeled as the
other. Historical P10J medians (85,703/137,831/168,241 ns for visibility/global/
early) remain historical, not samples of this executable.

## Real GPU progress and native safety

The detailed selective pilot completes seven copies/releases. It records
**119,272 unrelated CU completions strictly after all page-close ACKs and before
isolation**, and **44,691 strictly inside real PMC copy command/complete-copy
ACK intervals**; six of seven copies have unrelated progress. These counts
come from original logical requests, not intersecting kernel lifetimes. They
are a correctness pilot, separate from the 25 timing samples.

For example, pilot decision `ppc-12` moves PID1 VA241,664, allocation59,
mapping1/epoch1, GPU2 PA8,590,045,184 to GPU1 PA4,295,294,976. CP command
`7770405` is sent at **28,786 ns**; complete-copy ACK `8463466` responds to that
exact command at **29,305 ns**. GPU4 vector request `7140561`, VA359,616,
completes at **28,787 ns** with correct output. During the preceding isolation,
GPU1 vector request `6313483`, VA221,184, completes at **26,587 ns** after all
page-close ACKs. Full tokens, participant joins, request identities and other
examples are in `pilots-analysis/1-selective-overlap.json`.

Controlled native tests separately verify all four participants, accepted old
writes and actual final source data, B reads/writes during isolation/copy,
B MSHR/cache/TLB retention, delayed/backpressured A sends, B-created dirty A
victims, missing/wrong/duplicate ACKs, stale PMC pulls, different requester and
selected destination, actual source-frame reuse under another allocation birth,
and clean/dirty **GPU1→GPU2→GPU3→GPU1** movement. Four new A demands per epoch
arrive during copying and complete once only after the committed binding.
The 64 source read descendants and all 4,096 destination bytes are checked;
retirement and allocator release cannot precede real copy completion. No
ordinary write to the isolated source is permitted until its checked release.

## Complete workload time

All values are simulated ns, including original initialization, computation,
synchronization and final output boundary. Ratios use medians; five runs show
observed variation, not paper-wide statistical generality.

| Mode | Raw complete times, repetitions 1–5 | Median | Stock/time | Visibility/time |
|---|---|---:|---:|---:|
| Stock | 384409, 384687, 384721, 384827, 383903 | 384687 | 1.000 | 0.223 |
| Visibility-only | 85703, 85703, 85715, 85729, 85699 | 85703 | 4.489 | 1.000 |
| Global LIBRA | 137831, 187109, 159361, 143951, 129735 | 143951 | 2.672 | 0.595 |
| Early restart | 187217, 149971, 137839, 137839, 142715 | 142715 | 2.695 | 0.601 |
| Page-selective LIBRA | 118087, 108825, 102997, 102997, 102997 | 102997 | 3.735 | 0.832 |

Selective median execution is **28.45% shorter than global** (1.398× ratio),
with nonoverlapping observed ranges in this cohort, but **20.18% slower than
visibility-only**. Native timing changes actual PPC evidence/action ordering;
the application contrast therefore includes policy feedback. The separate
matched-action test isolates the protocol mechanism. Stock's large gap includes
different reactive demand-management semantics and is not predictive speedup.

![Accepted workload time and RDMA traffic](../../results/libra/p10k/application-time-and-traffic.svg)

## Policy, accuracy and coverage

The following pools the five independent run populations; it does not collapse
five different lifetimes into one. Exact per-run denominators, original action
IDs, estimator evidence and decisions remain in `evaluation-analysis/` and the
compact native ledgers. Zero-action stock/visibility speculative accuracy is
**N/A (0/0)**. Conventional recall remains undefined without an established
prediction horizon/FN contract.

| Population, five runs | Global | Early restart | Page selective |
|---|---:|---:|---:|
| Genuine Tier-1 triggers / MMP requests | 492 / 492 | 505 / 496 | 633 / 615 |
| Unique candidate accuracy | 184/1472 (12.50%) | 190/1478 (12.86%) | 190/1747 (10.88%) |
| Candidate-instance accuracy | 208/1562 | 234/1587 | 230/2046 |
| PPC evaluations / resumptions | 2612 / 558 | 2618 / 535 | 4174 / 1513 |
| Safe deferrals | 818 | 795 | 1799 |
| Mapping proposals / completions | 1201 / 1201 | 1195 / 1194 | 1308 / 1307 |
| Migration proposals / completed copies | 97 / 46 | 71 / 51 | 95 / 46 |
| Native pre-control migration rejections | 51 | 20 | 49 |
| Cancelled before issue, mapping | 0 | 1 | 1 |
| Initiating-demand copies | 20 | 39 | 28 |
| Completed speculative copies | 26 | 12 | 18 |
| Completed speculative data accuracy | 9/26 | 4/12 | **0/18** |
| Completed new speculative PTE accuracy | 139/729 | 140/737 | 21/724 |
| Timely local-data page coverage | 9/640 | 4/640 | **0/640** |
| Timely local-data access coverage | 11376/808360 | 5056/808360 | **0/808360** |
| Checked source releases | 46 | 51 | 46 |

All migration rejections are joined to original stationary allocation births;
their native ineligibility remains intact. No failed/rejected action receives
PPC success. All completed copies include native retirement/release, and final
capacity reflects authoritative allocations rather than retained old frames.
Each current binding is revalidated; no real policy-selected repeated movement
occurs in this cohort. Controlled repeated movement is separate evidence.
All evaluated requester estimates are known in this bank. Deferrals instead
retain unavailable source estimates (255/255/276), pending actions
(558/535/1,513), or unknown owner state (5/5/10), respectively. They do not
borrow another CU's evidence; the existing Resume path resolves the terminal
waiting population without new prediction events.

The selective bank's 18 speculative copies contain 16 pages without any later
destination demand and two classified as late completion. Those two also lack
qualifying **post-completion** local use. For example, repetition1 decision
`ppc-159` has destination demand 47,154–49,138 ns but migration admission
75,373 ns and Finish79,395 ns. Its earlier valid prediction does not turn an
already-finished demand into subsequent prefetch use. Keep **0/18 accuracy**;
do not remove unused copies or count PTEs as resident data. The 17 new
initiating PTE services are excluded from selective speculative PTE accuracy.
Original PPC costs, causal counts, candidate generation and maintenance are
unchanged; reducing cache disruption is not a predictor-quality repair.

## Traffic and attribution

| Mode | RDMA requests, repetitions 1–5 | Native data copies, repetitions 1–5 |
|---|---|---|
| Stock | 9705, 9845, 9770, 9869, 9509 | 64 reactive copies each |
| Visibility-only | 8696, 8696, 8696, 8696, 8696 | 0 |
| Global LIBRA | 38484, 61472, 47933, 39259, 33136 | 8, 13, 11, 8, 6 |
| Early restart | 65519, 46064, 41489, 41489, 44011 | 16, 10, 8, 8, 9 |
| Page selective | 8896, 8764, 8964, 8964, 8964 | 12, 10, 8, 8, 8 |

Across the five active runs, global/early/selective acknowledge respectively
188,416/208,896/188,416 copied bytes, 2,944/3,264/2,944 valid pull chunks and
565,248/626,688/565,248 PMC wire bytes. RDMA wire bytes are
42,294,528/45,805,824/8,553,984. Per-GPU payload/wire/operation counts and
capacity records remain in the measurements; migration bytes are not inferred
from PTE counts.

The detailed pilot audit joins **every representative RDMA transaction** through
actual retry ancestry to its original useful vector operation, GPU/kernel/page,
physical address and read/write identity. Visibility/global/early/selective
contain 8,696/39,451/41,048/8,760 such transactions, with zero unmatched roots.
Global and early have 35,769 and 37,599 transactions on pages never migrated in
their respective pilot; selective has 7,744. These totals alone are not proof
that each access was caused by whole-cache reset. Matched original-operation
counts show both extra and avoided services; current placement, A invalidation,
retries, ordinary eviction, coalescing and policy feedback still matter.
`RDMA-page-and-root-attribution.json` preserves exact per-page/PA counts and
representative original event identities without supplying online evidence.

In controlled **identical-action** tests, each of the three moves forces one
warmed B-line DRAM refetch in global/early and zero in selective. Mean native
epoch times are 5,166/5,124/3,827 ns respectively. Selective reserved→copy-command
time is 1,996 ns versus 2,259 global and 3,272 early. These tests use the same
actual A moves and B operations and verify bytes, source release and IDs; they
are not policy-generated application prefetches.

![Controlled matched native actions](../../results/libra/p10k/matched-native-overhead.svg)

Migration endpoint controls per action remain 448 cache flushes and 388 TLB
flushes, now A-scoped. Global/early issue 256 CU flush and 256 CU restart
commands per action; selective issues none. The endpoint counts are **not
numbers of invalidated lines**. B resident TLB entries were already addressed
selectively in the older path; the new improvement also preserves B pending
miss/responding/queue state. Ordinary application DMA/GL0 controls remain;
the bank retains 48 ordinary driver flush requests in every mode.

Across accepted active copies, pooled median admission→Finish durations are
7,346/6,547/4,016.5 ns for global/early/selective; reserved→copy stages are
4,379/4,768/2,013 ns. These are per-action observations, **not additive workload
stall attribution**. B overlaps both selective control and copying. Page-A
waits retain original start/completion timestamps; issue dependencies and
finite MSHR/CU capacity still limit progress. No sum of overlapping request
waits or epoch durations is presented as application critical-path time.

## Positive control and final regression gate

The original one-tap FIR remains unchanged. Fresh four-GPU global and selective
controls both verify 589,824 outputs, identical useful vector/placement/output
signatures, 62 real 4 KiB migrations and checked releases, **28/28 useful timely
speculative copies**, 28/64 page coverage, 7,168/16,384 access coverage and
512 RDMA requests. Their single-run complete times are 3,850,053 and 3,779,615 ns.
These are correctness controls, not a five-run speedup claim. The original
two-GPU control verifies 294,912 outputs, 31 copies/releases and 14 useful timely
speculative copies at 1,931,385 ns. The difference in total instruction-request
attempts between global/selective is retained; useful vector work is identical.

- Complete Akita suite: **PASS**, 29 tested packages; complete MGPUSim suite:
  **PASS**, 34 tested packages. Exact commands/exits are in
  `full-suite-commands.json`; these use the final sealed sources.
- Sixteen focused regression commands: 14 PASS and two required exit1 BLOCKED
  capability tests. Native/cache/AT/TLB/transport/DRAM/allocator/driver races,
  P9I/P9J clean/dirty release/reuse/repeat, P10F/P10G/P10J, P10B immutable retries,
  P10C allocation, P10D Resume/cancellation, original MMP Figure8/MMAT/
  estimator/PPC and P10H/P10I controls pass. The original global assertions are
  retained; selective tests require their own real stage ordering.
- Exact live/offline replay: **PASS global, early and selective**, seven exact
  state/stream/native-audit comparisons each, including complete PPC, estimator,
  MMAT and counter state. Replay boundary regressions also pass.
- Original FIR2/4 CPU checks, four-GPU stationary Transpose width256 and original
  Simple Convolution width126 CPU references pass. A rejected width128
  Convolution invocation is preserved separately; it is not a successful run
  or timing sample. All accepted application controls have complete output and
  logical-request checks, not merely kernel-launch success.
- General post-control recovery and full-aperture routing still **fail their
  explicit capability requirements** and remain BLOCKED. Ordinary suite PASS
  does not imply those capabilities. The bound physical-send requirement
  passes; historical unfenced counterexamples and assertions remain.

Exact changed files and hashes are in `source-changes.json`: 66 Go files,
including 17 test files; no original predictor/estimator/PPC algorithm is edited.
`safety-requirements.json` maps the 21 boundary requirements to concrete tests.
Compact review inventory, raw timing tables, command journals, native action/
rejection ledgers, replay checks, two figures and analysis scripts are under
[`results/libra/p10k/`](../../results/libra/p10k/). Bulk captures, executable,
excluded first cohort and unrelated files are outside the intended Git list.

## Scope retained

The initial global clean cut is eliminated for GPU page migration; all four
participants still exchange A-specific control acknowledgments. Host command
admission and previously accepted host DMA are conservatively serialized using
the existing driver contract. Migration operations remain serialized. Neither
arbitrary concurrent host remapping nor multiple simultaneous migrations is
advertised. The global and early-restart modes remain available, source
reclamation/repeated movement is preserved, and the new mode stays opt-in.
General post-control recovery and full-aperture routing remain BLOCKED. The
paper's full fault/GMMU/interrupt hardware and historical Phase3 remain PARTIAL.
No eight-GPU experiment or subsequent architectural phase begins here.
