# P9I synchronization and retirement results

**PARTIAL — Corrected migration synchronization.** The opt-in serial global
protocol repairs the reproduced late-write snapshot defect. It does not establish
safe frame reuse: an old source-PMC pull is still accepted before lifetime checks
at the physical-read boundary. No source is released, no pin is cleared, and no
retirement certificate is issued.

The reviewed P9H checkpoint is
`7f5e49ce5e641b2d7dfb8fc92feee139e9c2b3b3` on `LIBRA`. P9I changes remain
uncommitted for review. See [protocol and queue proof](09I-migration-synchronization.md)
for source paths, ordering and the observation correction.

## Evidence classes

The delayed physical stores, stale pulls, wrong ACKs and missing copy ACK are
controlled correctness stimuli on native simulator ports. They are not benchmark
triggers, hardware counter measurements or prediction-accuracy samples. The real
kernel checks separately run the existing FIR-ISA workloads with genuine GPU
observations, causal modeled Tier-1 counts and original PPC decisions. No
synthetic triggers, estimates or decisions are supplied to those workloads.

All commands use `-mod=readonly`, local dependencies, `GOTOOLCHAIN=local`,
`GOMAXPROCS=2` and `GOCACHE=/tmp/libra-phase0-go-cache`. Exact argv, working
directories, exit codes and raw logs are preserved in
[`results/libra/p09i/`](../../results/libra/p09i/).

## Failing-first and focused safety checks

| Requirement | Evidence and actual interpretation |
|---|---|
| Original global counterexample | `failing-first.log` records the old-store ACK after the source copy started. The original P9H diagnostic and strict tagged requirements remain unchanged and reproducible with the new feature OFF. |
| Hidden sender queue | `sim.TestP9IQueuedSendIsNotQuiescent` inspects a real direct-link sender buffer and receiver queue. An empty receiver alone is insufficient. No request is removed to force idle. |
| Delayed translated physical operation | `addresstranslator.TestP9IRetainsPhysicalWriteUntilMatchedResponse` retains the existing outstanding physical write across closure. Wrong and duplicate responses cannot retire another operation; only its real response removes the record. Existing delayed-translation/AT/TLB/MSHR generation tests remain intact. |
| Four participants | `driver.TestP9IFourParticipantClosureACKs` requires all four actual source identities and child IDs. Wrong epoch, wrong source, duplicate, late and missing-fourth ACKs cannot initiate drain. The full native probe separately captures all four participants in every phase. |
| Clean/dirty source and real ingress | `TestP9IStableSourceSnapshot`, guarded and P9B-overlap variants, sends an old physical store through the original RDMA connection. Its real ACK precedes drain/copy; every destination byte includes the old write; the next distinct-page flush produces no late old-source dirty eviction. |
| Outstanding CU requests | Four real waiting CU requests complete exactly once, after native Finish. Stale visibility grants remain invalid. Destination ownership is not published before its native commit barrier. |
| Native copy | All completed copies acknowledge exactly 4,096 bytes. Partial-copy tests leave the operation incomplete, source authoritative and PPC unconfirmed; recovery is not claimed. |
| Logical completion observation | `TestP9ISupersededCUReceiptIsNotLogicalCompletion` fails before the correction. Old receipts rejected by the native CU are now recorded separately, while the actual retried demand must complete once. Complete workload audits and original offline replay validate the resulting event stream. |
| Source lifetime | `TestP9ISourcePMCRetirementStillBlocked` replays a captured old pull after enabled-path Finish. The source still returns 64 bytes; destination rejects the stale response. This is a passing **blocker diagnostic**, not a passing retirement capability. |
| Reclamation/capacity | Zero source frames freed. Original allocator/capacity assertions still hold: each destination consumes one page and retained sources remain charged. Reclaimed-frame reuse, double-free prevention under reuse and different-birth stale-request exclusion remain BLOCKED. |

Detailed native timestamps, final commands and real-workload tables follow in the
evidence summary. They distinguish copy completion from full operation completion;
operation latencies are not summed as exposed application stall time.

## Measured native snapshot

The final five-repeat non-race log is `final-focused-five.log`. The last retained
native fixture from that command has these actual simulated timestamps (ns):

| Restart | Source | Old send | Old-write ACK | Drain join | Copy start | Copy ACK | Native Finish |
|---|---|---:|---:|---:|---:|---:|---:|
| Guarded | Clean | 8,237 | 9,129 | 9,428 | 10,235 | 11,416 | 13,231 |
| Guarded | Dirty | 10,004 | 10,896 | 11,195 | 12,011 | 13,146 | 14,961 |
| P9B overlap | Clean | 8,237 | 9,129 | 9,428 | 10,235 | 11,416 | 12,633 |
| P9B overlap | Dirty | 10,004 | 10,896 | 11,195 | 12,011 | 13,192 | 14,409 |

All four cases have four closure ACKs plus the four original all-GPU ACK sets,
four once-only waiting CU completions, a correct full destination image and zero
post-completion old-source dirty writebacks. Independent runs can vary in timing;
the raw logs preserve every repeat rather than treating the last fixture as a
distribution. `TestP9IAcceptedBeforeProducerClosure` additionally sends the old
write when GPU3 receives its closure command, before that participant closes its
CU/AT pipeline. Both restart modes include it in the final snapshot.

The enabled-path partial-copy diagnostic acknowledges 4,032 of 4,096 bytes, leaves
one copy write pending, keeps source ownership and rejects freeing the allocation.
PPC receives zero confirmations. This proves fail-stop behavior, not recovery.

## Original GPU-kernel regressions

`run-workloads.py` captures six source-frozen complete runs. All use the existing
length32,768 unified shared-handoff FIR ISA, default4GiB/GPU/network/page size,
original costs/thresholds, no periodic maintenance, and P9B restart overlap. The
only compared switch is `physical_quiescence`; OFF here means **the original
active P9B path**, not stock MGPUSim. This is a safety regression comparison,
not a new speedup experiment.

| Original profile | Quiescence OFF ns | Quiescence ON ns | Difference ns | Proposals / copies / PTE maps, both runs | Copy bytes | Remote data requests |
|---|---:|---:|---:|---|---:|---:|
| Two-GPU handoff | 1,914,073 | 1,933,199 | +19,126 | 34 / 31 / 0 | 126,976 | 256 |
| Four-GPU independent pairs | 3,811,617 | 3,846,795 | +35,178 | 68 / 62 / 0 | 253,952 | 512 |
| Four-GPU same-region sharing | 5,270,191 | 5,294,685 | +24,494 | 191 / 31 / 156 | 126,976 | 16,640 |

The useful work is respectively288/576/800 real kernels and294,912/589,824/819,200
CPU-checked float outputs, with all configured GPUs participating. Output hashes,
initial page identities/placement and complete per-GPU scalar/vector request
signatures match ON/OFF. Every logical retry chain has one successful leaf and no
successful superseded node. Corrected totals are96,768/193,564/268,800 logical
completions. The four-pair ON run has28 additional genuine instruction fetches;
OFF has193,536 total. This native restart effect is preserved rather than hidden
by assuming a historical instruction count. Useful vector/scalar work is identical.

Every native copy transfers/acknowledges exactly4,096 bytes. The original proposal
outcomes remain34=31 complete+2 failed pre-control+1 cancelled;68=62+4+2;
191=187 complete+3 failed pre-control+1 cancelled, where187=31 moves+156 maps.
There are no pending PPC outcomes at termination. No source frame is reclaimed.

Completed speculative data prefetches remain14/28/14, all useful and timely;
accuracy is14/14,28/28,14/14. Initiating-demand moves are17/34/17 and are excluded
from that denominator. This is not new coverage scoring against a new baseline;
the original P8S coverage definitions and historical evaluation remain unchanged.
Later destination accesses verify local ownership. Other requesters correctly
remain remote. Original prediction, decision, request and epoch identities remain
in `analysis/native-ledger.json`, including all native child ACKs, timestamps and
PPC confirmation after Finish. PTE mappings are never counted as local data.

Median enabled native operation phases, in ns, are:

| Profile | Admission → closure join | Physical drain | Final flush/invalidation | Copy | Copy ACK → commit | Total admission → Finish |
|---|---:|---:|---:|---:|---:|---:|
| Two-GPU | 1,002 | 594 | 804 | 1,181 | 1,064 | 4,797 |
| Four-pair | 1,004 | 598 | 806 | 1,135.5 | 1,066 | 4,762 |
| Four-share | 1,004 | 598 | 806 | 1,141 | 1,066 | 4,767 |

Raw phase distributions and all complete runtime values are retained. Waiting for
real accepted traffic costs time; this work makes no performance improvement or
critical-path overlap claim. One matched run per switch/profile cannot establish
statistical performance significance.

The raw Akita engine-event counts, OFF→ON, are6,821,361→6,875,280;
17,324,804→17,365,126;23,902,794→24,094,766. Extra closure/drain work is real timed
component activity, without changing the scheduler or hardware latency constants.
RDMA wire bytes remain49,152/98,304/3,194,880; PMC wire bytes380,928/761,856/380,928
and PMC packet counts3,968/7,936/3,968 are unchanged for each matched pair.

## Regression outcomes and exact commands

Both final complete commands exit0, run separately from their module directories:

```
# akita/
go test -mod=readonly -count=1 ./...
# mgpusim/
go test -mod=readonly -count=1 ./...
```

Akita passes29 test packages; MGPUSim passes34. These include the original
allocator/PID/buddy, MMU/TLB/MSHR, visibility/generation, native migration,
Figure8/maintenance, counters/estimator/PPC, replay and shadow tests. Complete
commands are not restricted by a test regex. Final full-suite wall durations are
7.078s and163.247s; host duration is not simulated GPU time.

| Validation | Command and result |
|---|---|
| Native new assertions ×5 | From MGPUSim: `go test -mod=readonly -count=5 -v -run '^TestP9I' ./research/libra ./driver`; exit0. Final ownership assertions and both pre-closure cases included. |
| Original native/local races ×5 | Exact package/regex argv in `regressions/commands.json`; every ordinary command exits0. AT/cache/RDMA/DRAM, four-GPU ACKs, P9B/P9C/P9G and standalone algorithm/replay races included. |
| Last-source native race | Command below, exact argv in `final-checks/commands.json`; exit0. Native non-requester clean/dirty cases also run with physical quiescence enabled. |
| Final P3 race ×5 | `go test -mod=readonly -race -count=5 -v ./research/libra/trace`; exit0. |
| Receipt reproducer race ×5 | `go test -mod=readonly -race -count=5 -v -run '^TestP9ISupersededCUReceiptIsNotLogicalCompletion$' ./samples/libra-performance`; exit0. |
| Original FIR reference | From MGPUSim: `go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12`, then the same with `-num-gpus 4`; both exit0 and verify output. Exact logs in `regressions/`. |
| Exact original live/offline replay | From MGPUSim: `go run -mod=readonly ../results/libra/p08v/replay.go ABS_CAPTURE 0 ppc ABS_OUTPUT`; final two/pairs/shared capture directories each exit0. Original audit, all MMAT/estimator/PPC state, count provenance and outcomes match;261,847/523,120/736,455 records. Exact resolved paths in `replay-commands.json`. |
| Known unmet requirements | Retirement tag still fails its five original strict B/C/D/F/G requirements on the preserved legacy path; lifecycle tag fails retirement/repeat/recovery; AT-fence and full-aperture routing tags fail. Expected exit1, explicitly BLOCKED, unchanged source assertions. Not included as passing capabilities. |

Final native race command from `mgpusim/`:

```
go test -mod=readonly -race -count=1 -timeout=15m -v -run 'TestP9I|TestP9GOriginalPPCNonRequesterDestination|TestP7CChildCorrelationAndParentBackpressure|TestP9B' ./driver ./timing/cp ./timing/rdma ./timing/pagemigrationcontroller ./research/libra
```

One overbroad race invocation was interrupted with exit130 because it included
five full real-kernel experiment reruns. Its partial log and exact command are
preserved in `final-checks/interrupted-command.json`; it is neither PASS nor an
assertion failure. The focused race commands above and both unrestricted ordinary
suites subsequently completed. Setup/format errors and first incomplete workload
evidence remain separately preserved, without being included in successful runs.

`preservation.json` confirms43 algorithm-source files, dependency files and the
known tagged capability sources match the reviewed checkpoint. No predictor,
PPC, estimator, executor or replay algorithm was replaced. Only three native test
files changed after the final workload source freeze; production binary/source
hashes remain the ones used by the captured experiments.

## Remaining lifetime boundary

`mgpusim/timing/pagemigrationcontroller/pmcprotocol.go:DataPullReq` carries a
physical address and size, without the existing native allocation/mapping/epoch
identity at source admission. In
`pmc.go:processReadPageReqFromAnotherPMC`, a stale request can start a physical
read before the destination's response guard rejects its reply. Retention makes
the diagnostic safe today; reusing that source frame would not be safe.

The next smallest task is source-side validation of the existing native lifetime
at **DataPullReq physical-read admission**, including stale/duplicate/wrong-origin
and post-reuse tests. Only then should the complete retirement proof authorize
one checked allocator release and reuse test. This phase deliberately stops
before that additional implementation.

Permanent pinning, one-shot movement, retained sources, global synchronization,
fail-stop incomplete epochs and requester/selected-destination separation remain.
Repeated migration, general post-control recovery, page-scoped AT fencing,
full-aperture routing and paper-equivalent fault/hierarchy reproduction remain
unsupported. Historical Phase 3 remains PARTIAL. No eight-GPU experiment or
benchmark campaign is started.

## Exact changed-file inventory

All paths are relative to the project root. `intended-files.json` also records
this inventory; bulk evidence and unrelated working-tree entries are excluded.

### Production

- `akita/mem/cache/writearound/quiescence.go`
- `akita/mem/cache/writeback/quiescence.go`
- `akita/mem/cache/writethrough/quiescence.go`
- `akita/mem/dram/quiescence.go`
- `akita/mem/mem/protocol.go`
- `akita/mem/vm/addresstranslator/addresstranslator.go`
- `akita/mem/vm/addresstranslator/quiescence.go`
- `akita/mem/vm/migrationepoch.go`
- `akita/mem/vm/physicalquiescence.go`
- `akita/sim/quiescence.go`
- `mgpusim/driver/driver.go`
- `mgpusim/driver/migrationepoch.go`
- `mgpusim/protocol/migrationepoch.go`
- `mgpusim/research/libra/trace/collector.go`
- `mgpusim/samples/libra-performance/causal_audit.go`
- `mgpusim/samples/libra-performance/main.go`
- `mgpusim/samples/runner/quiescence.go`
- `mgpusim/timing/cp/commandprocessor.go`
- `mgpusim/timing/cp/migrationepoch.go`
- `mgpusim/timing/cp/quiescence.go`
- `mgpusim/timing/rdma/comp.go`
- `mgpusim/timing/rdma/quiescence.go`
- `mgpusim/timing/rdma/rdmaprotocol.go`

### Tests

- `akita/mem/vm/addresstranslator/quiescence_test.go`
- `akita/sim/quiescence_test.go`
- `mgpusim/driver/quiescence_test.go`
- `mgpusim/driver/restart_barrier_test.go`
- `mgpusim/research/libra/active_lifetime_test.go`
- `mgpusim/research/libra/coordination_test.go`
- `mgpusim/research/libra/quiescence_test.go`
- `mgpusim/research/libra/retirement_test.go`
- `mgpusim/samples/libra-performance/replay_receipt_test.go`

### Documentation and reproduction scripts

- `docs/libra/09I-migration-synchronization.md`
- `docs/libra/09I-reference-retirement-results.md`
- `docs/libra/STATUS.md`
- `results/libra/p09i/README.md`
- `results/libra/p09i/analyze.py`
- `results/libra/p09i/run-checks.py`
- `results/libra/p09i/run-final-checks.py`
- `results/libra/p09i/run-workloads.py`

- `results/libra/p09i/verify.py`
