# P10G safe global cut and early restart

The initial synchronization remains the P9J **global** cut. The opt-in protocol
isolates the migrating source binding after that cut and permits unrelated
computation during the real copy. It does not implement fully selective pre-copy
quiescence. Global migration remains the default and supported comparison path.
**PASS — safe early restart and genuine copy/computation overlap.** The new
mode remains opt-in. It demonstrates useful GPU work during copying, preserves
checked source release/reuse and repeated native movement, and passes the
matched correctness gate. No net speedup over stock or visibility is demonstrated.

## Entry and scope

P10F's14 intended file hashes and source inventory were reviewed. Fresh AT/cache
race checks×5 and native delayed-write/frame-reuse checks passed. P10F was
checkpointed on LIBRA as `292e057e8e24026463977ecbbdc769212f15f6e3`, parent
`ea9a454551817247bbed93d08baad7d6155fb5dd`. Bulk captures, binaries, historical
archives and the unrelated RAW_EVIDENCE deletion were excluded. The sealed P10E
and P10F datasets are preserved; checkpoint evidence is in `p10g/checkpoint/`.

The original MMP/MMAT, estimator, PPC, maintenance, thresholds and costs are
unchanged. The existing executor and P10D Resume connection are reused. The
four-GPU workload is the original two independent FIR producer-consumer pairs;
no training, placement search, altered computation or synthetic policy input was
added. Hardware remains4GiB/GPU,4096-byte pages and the original network.

## Safety invariant and native order

Authority is the existing native token `(PID, VA, allocation birth, mapping
version, epoch, source GPU/PA, selected destination, native request identity)`.
Ownership remains at the source until the actual copy and required joins finish.

1. Existing P9J all-participant CU/ROB/AT producer closure, transport-inclusive
   physical drain and final complete dirty flush/TLB invalidation finish.
2. A distinct `isolated` native transition verifies global physical idleness,
   paused producers, completed cache controls, empty/invalid cache directories,
   source-PMC idleness and installed immutable AT fences. An ACK alone cannot
   certify this cut. The certificate is bound to the exact active native token;
   a failed protection check irreversibly invalidates it for that epoch.
3. All four GPUs restart receivers (cache→TLB→AT/ROB) and RDMA with real child
   acknowledgments. CUs remain paused. The driver joins **all** receiver and
   RDMA responses as `early_receivers_ready` before any compute restart. Otherwise
   B from one GPU could arrive while a remote receiver still resets its queues.
4. After that join, the driver issues compute-only restart and the original PMC
   copy concurrently. `early_restarted` records all real compute restart ACKs.
   Copy issue/completion retain their original meanings. No post-copy global
   cache/AT reset may discard resumed B work.
5. Complete copying plus actual source-PMC retirement and every restart ACK are
   required for `early_copy_joined`. Commit, checked source release and terminal
   Finish follow. A mappings reopen only under the authoritative new lifetime.

The explicit ordered stages are `admitted → reserved → drained → invalidated →
isolated → copy_started → copy_complete → early_copy_joined → committed →
complete`. Receiver-ready and compute-restarted are additional correlated facts;
compute restart may finish before or after copying. Evidence and replay validate
both facts and their ordering. The original global stage semantics are retained.

## Physical-send and dirty-data proof

Every native AT revalidates a unified PTE at the **actual physical Send attempt**,
including retries after physical backpressure. A translation accepted before
closure cannot later issue its retired PA. An unsupported cross-page request
cannot use B's valid PTE to span into A. Already accepted physical packets are
not cancelled by this check: the initial P9J transport-inclusive drain must
complete their real descendants before isolation.

A requests remain in the existing AT transaction list, retaining their original
logical identity and allocation birth. Stale responses are consumed from the
translation FIFO while the logical transaction remains, so B is not trapped
behind A at the head. The native terminal event wakes A; a real fresh translation
is then issued through the existing hierarchy. An obsolete allocation birth
receives a fault rather than access to a reused frame. There are no retry timers,
new prediction events or logical completion credits from holding a request.

At isolation no old-A physical packet, accepted fetch, dirty resident, pending
victim or unacknowledged writeback remains. B therefore cannot evict an A dirty
victim. An immutable downstream AT fence prevents a new old-A fill. The virtual
instruction-cache side is also empty at the cut; a later logical A miss may be
held without installing source bytes. Physical caches use the native PID0
convention; virtual instruction caches use the original PID/VA.

Only the existing validated source-PMC copy lifetime may read A after the
ordinary producer cut. P9J source-pull token/port/PA/span validation remains
mandatory before physical-read admission. All64 actual source reads and4096
acknowledged destination bytes must finish. The new source-idleness inspector
excludes unrelated B packets on a shared bus while still checking the PMC's own
sender/receiver queues and every accepted source-pull descendant. It is not a
bus-empty observation substituted for retirement.

Retirement now selects either the original global physical-idle proof or the
checked early-mode isolation proof plus actual source-PMC completion. It does
not waive allocator identity, complete-copy, retirement, exactly-once release or
stale-pull checks. The same checked allocator release, actual frame reuse and
safe unpinning support the next authorized ownership transition.

The proof covers supported serial two/four-GPU native producer paths. Arbitrary
host injection of new uncorrelated raw physical writes is not a memory API.
Accepted upstream writes, stale translations and stale source pulls are tested
through their real paths. Host memory-command admission remains closed during
the epoch. No independent owner registry, page table, migration controller or
scheduler was introduced.

## Changed native paths

The exact 38-file source/test inventory and SHA256 values are in
[changed-source-inventory.json](../../results/libra/p10g/changed-source-inventory.json).
The production changes are confined to:

| Path | Purpose |
|---|---|
| `akita/mem/vm/earlyrestart.go`, `migrationepoch.go`, `migrationlifetime.go`, `migrationobservation.go` | Existing epoch authority gains checked isolation, independent ready/restart facts, copy join and matching evidence validation. |
| `akita/mem/vm/addresstranslator/{addresstranslator,migrationfence}.go` | Immutable native binding, actual-send revalidation, retained A requests and the shared original translation issue budget. |
| `akita/mem/cache/isolation.go`, each existing cache's `isolation.go`, `vm/tlb/migrationcut.go`; `mgpusim/timing/{cu,rob}/migrationcut.go` | Read-only native cut/source-absence inspections. Cache geometry and ordinary cache behavior are unchanged. |
| `mgpusim/driver/{driver,migrationepoch}.go`, `protocol/migrationepoch.go`, `timing/cp/{commandprocessor,migrationepoch,quiescence}.go` | Correlated receiver/compute subphases, actual all-participant joins and fail-closed ACK admission. |
| `akita/sim/quiescence.go`, `mgpusim/timing/pagemigrationcontroller/source_lifetime.go` | Inspect the source PMC's own queued traffic on a bus that may also carry unrelated B requests. |
| `mgpusim/samples/runner/earlyrestart.go`, `samples/libra-performance/{main,causal_audit}.go` | Cold opt-in wiring, actual-terminal wake, mode selection and complete read-only control capture. |
| `mgpusim/research/libra/trace/migration.go` | Preserve and validate the selected native stage order and immutable mode in replay. |

The existing allocator's checked release/unpin/reuse operations are reused;
there is no second allocator or ownership authority. Added tests extend existing
fixtures, preserve global cases and retain the original negative counterexamples.

## Implementation and failing-first evidence

`results/libra/p10g/` retains commands, logs and source/executable seals. Native
controlled fixtures prove the mechanism; genuine ISA captures prove its use by
production kernels. Those evidence classes are kept separate.

- AT: delayed old translations, backpressured send revalidation, unsupported
  cross-page bypass, A hold with B progress and same-birth retry/retired-birth
  fault. The strict original P9C send assertion is now exercised with a real
  native fence binding; its assertion was not relaxed. The unbound negative
  control and P10F accepted-transport counterexample remain intact.
- Cache: original P10F B-evicts-dirty-A counterexamples remain. A separate actual
  complete-flush/write-ACK/restart test proves subsequent B reads/writes cannot
  create an old-A victim after the clean cut. No selective cache flush was added.
- Authority/driver/CP: dirty/nonidle cut rejection, broken-isolation latch,
  wrong/missing/duplicate epoch/source/phase ACKs, receiver readiness before CU
  restart, retained final child ACK under parent backpressure, incomplete copy
  and missing source completion, and no duplicate source release.
- Native memory: clean/dirty1→2→3→1, four participants and waiting CUs,
  previously accepted delayed write included in the snapshot, concurrent local
  and remote B reads/writes, A during copying, exact destination image, actual
  source release/reuse, stale-source pulls after reuse, and requester2 with
  selected destination3. Retirement is checked while unrelated traffic remains
  physically active; global idle is not assumed after restart.

The cross-page fence also rejects stationary B spans: a separate failing-first
test proved that checking only unified B would permit an unsupported request to
reach neighboring A bytes. Native kernel cache-line/page splitting is preserved.

A discovered unknown-ID/nil-source driver ACK could compare two nil ports and
advance the old join. The failing-first test is preserved; the join now requires
an existing nonnil expected source. A second failing control test showed P9B's
legacy allowed-stage rule could override early-mode rejection at copy-complete.
That rule now affects only the global allowed stage, before all identity/phase
checks. Both are native correlation repairs, not policy changes.

A development implementation waited for all compute restart ACKs before issuing
copy. It passed controlled memory tests but showed **zero** copy/CU overlap in
FIR: useful B requests finished before the last ACK. The final protocol retains
the essential all-receiver join, then issues compute restart and copying
concurrently and requires both before commit. This causal negative pilot and the
pre-final-control/span-fix pilots are preserved separately, excluded from final timing.
The read-only causal audit now records child controls through the early-mode
terminal response rather than ending at the earlier receiver-ready join.

## Validation and matched evaluation

All four final pilots and20 measured runs complete correctly. Development
samples are excluded from the accepted timing cohort. `run.py` freezes sources, executable and the four-mode plan, checks
CPU output/useful-vector-demand/initial-placement parity, and refuses changed
source seals or incomplete captures. Each accepted run uses the same executable.

The new mode is explicit `-early-restart`; it is off by default. Unsupported
configurations reject cold before admission, with no mid-epoch fallback.
General post-control recovery and full-aperture routing remain BLOCKED.
Fully selective page quiescence, concurrent page copies, paper-equivalent GPU
faults/GMMUs and hardware counter interrupts remain outside this implementation.
Historical Phase3 remains PARTIAL. No paper-comparable speedup is claimed.


The retry path and fresh translation admissions share the original AT issue
budget. A failing-first real-port test reproduced two sends for a one-request
cycle budget; the paths now consume one common budget. The superseded cohort
is preserved under `pre-issue-budget-fix/` and excluded from final measurements.
This repair preserves hardware throughput rather than changing its parameters.


## Genuine four-GPU results

The final executable SHA256 is
`9d539ee8c7be52d9cd103af52e12d80dd3bd5a8a56d11889e564962718585ca5`.
`freeze.json` seals974 Go source/module files; `isa-assets.json` seals the original
FIR source and ISA asset. `changed-source-inventory.json` lists every changed
production/test file and its SHA256. No original MMP, MMAT, estimator, PPC or
pipeline source changed.

All24 final processes (four pilots,20 measured) verify589824 output values,
identical useful vector requests and matched cold placement. GPUs1/3 each run32
kernels and verify32768 values; GPUs2/4 each run256 kernels and verify262144 values.
The two regions are the original independent GPU1→2 and GPU3→4 pairs; this is
not claimed as four-way contention for one page. Native controlled tests
separately exercise four holders and requester≠destination.

Each active run records36 genuine Tier-1 triggers/prediction handoffs,133
candidate instances and129 unique lifetimes. All169 PPC evaluations have known
requester estimates:68 migrations,33 insufficient-source-evidence deferrals and
68 already-local no-ops. All68 proposals receive a disposition:62 completed
copies, four pre-control `unsupported_or_conflicting_migration` rejections and
two cancellations before issue. Pending/waiting end at0. These populations match
between execution modes without altered counts, costs or decisions.

| Metric, each global/early run | Verified result |
|---|---:|
| Unique candidate accuracy |34/129(26.36%)|
| Candidate-instance accuracy |34/133(25.56%)|
| Completed speculative data-prefetch accuracy |28/28(100%)|
| Genuinely new PTE-prefetch accuracy |N/A(0/0)|
| Timely local-data page coverage |28/64(43.75%)|
| Timely local-data access coverage |7168/16384(43.75%)|
| Initiating-demand / speculative migrations |34 /28|
| Complete native bytes / source chunks |253952 /3968|
| Checked source-frame releases |62|
| Real PPC-selected repeated moves |0|

All28 speculative copies complete before first destination demand and are used
locally. Initiating-demand moves are excluded from speculative accuracy and
timely coverage. Unused candidates remain in candidate denominators. A remote
PTE is never counted as local data. Counts are estimates from original MMAT
ways, not exact page-specific future accesses.

Visibility-only has16384 remote RDMA requests; both active modes have512,
a96.875% decrease. Active RDMA wire bytes are98304 and PMC wire bytes761856;
copy payload is253952 bytes. Per-GPU traffic and actual free-page accounting
are retained in every run. Checked source release is not automatically counted
as observed frame reuse: actual reuse for another allocation birth is proved
by the controlled native fixture. Stock performs64 reactive copies, retains
its sources and has0 RDMA data requests in this workload. Its demand-migration
semantics differ from visibility-only; a stock-relative comparison alone cannot
attribute a benefit to speculative prefetching.

### Actual useful progress strictly inside copying

Every early repetition has4032 logical CU memory completions inside28 of62
native copy command-to-full-ACK intervals:3584 vector requests(1792 reads and
1792 writes), plus448 instruction fetches. GPUs2 and4 each contribute2016.
Every such request concerns B, not the currently migrating A. Global mode has0
inside all62 intervals. The34 initiating-demand copies have no independent
completion in this fixed workload; none is manufactured.

An exact example from the first final early run (also `causal-example.json`):

| Event | Identity / simulated ns |
|---|---|
| Prediction / action |145215 / `ppc-4`|
| Page A |PID1, VPN50, birth50, mapping1, epoch3; GPU1/PA4295172096→GPU2|
| Native request |6205857|
| Isolation / all receivers ready |1046283 /1047291|
| Real copy command / complete-copy ACK |1047297 /1048428|
| All compute restart ACKs |1047951|
| Useful B read |original6203913→attempt6269792, GPU2, VA139264,64 bytes, completes1047657 once|
| Useful B write |request6278112, VA413696,64 bytes, completes1047911 once|
| Commit / checked source release |1048428; destination mapping2|
| Native Finish / PPC confirmation |1048579 /1048581|
| First later A demand |7857289, starts1273583, ends1274345, actual ownerGPU2|

Thus useful B data operations complete during a real A transfer. Kernel lifetime
intersection alone is not used as proof. The controlled byte-image tests prove
absence of post-cut source writes and actual retirement/reuse with unrelated
physical traffic active; the genuine ISA runs independently prove correct
complete CPU output, native action correlation and later local A use.

Logical request accounting remains exactly once. The representative stock,
visibility and early runs have193536 normalized completions; global has193564.
All useful vector and scalar populations match. The difference is28 instruction
fetches in14 GPU4 launches containing speculative copies, recorded in
`instruction-fetch-differences.json`. The unchanged CU fetch/shadow machinery
and different restart timing can change instruction-fetch/control traffic;
this is not additional useful application computation. Global records588
discarded response receipts separately, early0. Those receipts are not credited
as successful logical operations or counter evidence. No request is deleted to
satisfy a drain.

### All complete-workload timings

All values below are raw simulated ns, in repetition order, from the same
executable. The boundary is initialization through final verified output
delivery/quiescence. CPU reference arithmetic and host bookkeeping are not
modeled as additional GPU cycles. Native control/copy messages are timed;
new identity checks/inspectors reuse the existing pipeline/control stages and
have no separately calibrated hardware latency. No analytical pause subtraction
is included.

| Mode | Five raw complete times in ns | Median | Min–max |
|---|---|---:|---:|
| stock | 3812243, 3812243, 3812371, 3810381, 3810381 | 3812243 | 3810381–3812371 |
| visibility | 3675565, 3667607, 3683559, 3683647, 3683559 | 3683559 | 3667607–3683647 |
| global | 3848641, 3848295, 3849985, 3846795, 3850011 | 3848641 | 3846795–3850011 |
| early | 3844443, 3844481, 3844365, 3844363, 3844489 | 3844443 | 3844363–3844489 |

Early-minus-global paired differences are
-4198, -3814, -5620, -2432, -5522ns.
Early-minus-stock differences are
32200, 32238, 31994, 33982, 34108ns;
early-minus-visibility differences are
168878, 176874, 160806, 160716, 160930ns.

Early's median is0.109% below global, but remains
0.845% slower than stock and4.368% slower than visibility-only.
All five early times are below the global sample range; however, the smallest
paired reduction is smaller than global's3216ns within-mode range. With only
five repetitions, this is reported as a small observed global-relative
reduction, not a robust general speedup claim. The much larger stock- and
visibility-relative slowdowns exceed the observed variation in every pair.
No net LIBRA speedup has been established.

### Remaining causal cost

In the first matched pair, global native admission-to-Finish union is
296900ns, copy union71920ns and guaranteed all-GPU pause
202616ns. Early has292004, 70310 and
167896ns respectively. The pause interval is a conservative lower bound from
last CU-closure ACK to first CU-restart command, not assumed exposed application
stall. These are unions of actual intervals, not summed overlapping latencies.

Median reserve-to-copy increases from2259 to3272ns: receiver restart is moved
before copying. Median copy-to-Finish shrinks from1217 to151ns. Copy latency is
measured from real source/destination work and can contend with B; it is not a
timer. Initial global closure, drain, cache/TLB reset and receiver readiness
remain exposed overhead.

Early reduces serialized kernel service by14027ns, while original inter-kernel
gaps increase by9829ns. The disjoint complete-workload reduction in this pair
is4198ns. `Platform.RunChecked` still waits for quiescence after each original
launch/output sequence; finishing B during a future-A copy does not immediately
launch another kernel. Full page-selective pre-copy quiescence is **not required
to establish copy overlap**, but remains unimplemented. This result does not
prove it is necessary for all future speedups; it shows the retained global cut
and host boundaries remain substantial limits in this workload. Removing them
would require separate correctness work, not another change during P10G.

## Final regression and acceptance gate

- Complete Akita and MGPUSim suites: exit0, final source (`full-suites.json`).
  Original FIR/Transpose/Convolution reference checks and P9J/P10B/P10C/P10D
  regressions are included in those suites.
- Final native races: clean/dirty movement/reuse, four participants,
  requester≠destination, driver/CP ACK joins and source-PMC transport proof:
  exit0 (`native-accepted.log`). AT send/hold/retry/budget races×5 and strict
  tagged P9C send requirement: exit0 (`AT-shared-budget-final.log`).
- Earlier full focused race gate is retained under `pre-issue-budget-fix/`.
  The final delta is only three AT files; unchanged algorithm/counter/cache/
  allocator/PPC source and their race results remain recorded. The affected AT
  and native integration paths and both full suites were rerun after the repair.
- Fresh original FIR2/4 CPU references, replay-boundary and tagged retirement/
  repeated-movement requirements: exit0 (`validation-accepted/commands.json`).
- General post-control recovery and full-aperture routing capability assertions:
  exit1, honestly BLOCKED. Their expectations were not weakened.
- Exact fresh global and early live/offline replay: all seven checks pass:
  stream, counter, estimator, full MMAT, PPC, full PPC page state and entire
  ordered pipeline audit (`replay/PASS.json`).
- Four pilots and20 measured processes: exit0, matched CPU output, native
  placement and useful vector work. All raw timing and negative outcomes remain.

The opt-in implementation meets P10G's overlap objective while preserving the
P9J global reference. Controlled native tests establish actual source reuse and
clean/dirty repeated movement; the real FIR policy produces no repeated move.
General recovery, fully selective quiescence, concurrent migrations, eight-GPU
activation, full-aperture routing and paper-equivalent translation/fault/counter
hardware are not completed. Historical Phase3 remains PARTIAL. No paper-level
performance reproduction or subsequent phase is started.

P10G source/tests/reports remain uncommitted for review. `review.json` whitelists
intended files for a later checkpoint; bulk evidence and binaries are excluded.
The pre-existing RAW_EVIDENCE deletion and unrelated user files are preserved.
