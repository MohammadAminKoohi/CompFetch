# Phase 10E — Four-GPU data-prefetch evaluation

**PASS.** The 30 FIR and 15 Simple Convolution measurements pass the matched
work and native identity gates. The FIR copies are accurate and timely. The
two migration-active modes run slower than stock and visibility-only in every
repetition. Convolution has genuine shared reads and zero policy-selected moves.

## Checkpoint and experiment design

P10D is checkpointed at `6278401a6c6ebb8bcde359b4d521f3e24c428755`. Its parent
is the reviewed P10C commit `82343c376faa6c1e67d51c58a822409f16e11ed9`.
The staged inventory contained the 25 hash-verified files and the P10D review
manifest. Fresh focused tests covered native identity guards, deferred requests,
in-flight PTE cancellation and repeated ownership. The pre-existing deletion
of `results/libra/RAW_EVIDENCE.md` remains outside the checkpoint.

The plan fixes four GPUs, 4 GiB per GPU, 4 KiB pages, the default network,
370 ns remote cost, 4,648 ns migration cost, threshold 4 and maintenance period
zero. Each comparison uses the same original ISA, input, cold physical
mappings and useful vector request multiset. Simulation time runs from setup
through final output delivery and engine quiescence. The executable SHA-256 is
`8ff71674dc4478f4b5f56e3d0b9770a632fd633be19e8048c78fd06ea00d43ea`.
The seal records Go sources and dependency files. The kernel input manifest
records the original checked-in FIR and Simple Convolution code objects.

| Profile | Useful work | Cold placement | Modes |
|---|---|---|---|
| FIR handoff | Original FIR ISA, 576 launches, 589,824 CPU-verified floats | Two independent producer-consumer pairs, each with 32 unified shared pages on its producer | Stock, visibility-only, shadow, PTE-only, migration-only, combined |
| Simple Convolution | Original AMD APP SDK non-separable 3×3 ISA, 126×126 outputs, four concurrent kernel launches | 128×128 padded input in four contiguous 16 KiB unified blocks, distributed stationary output, local masks | Stock, visibility-only, combined |

The FIR control retains the established producer, local-input and shared-input
phases. GPUs 1 and 3 each produce one 32-tile region. GPUs 2 and 4 each run four
local-input passes and four passes over the producer's output. Every launch
produces a checked output. The staged reuse is part of this control's declared
schedule. The convolution exposes reuse through the original stencil and grid
partition. Its input placement follows contiguous page blocks and was declared
before policy execution. Input, mask, computation and output partition match the
existing application. The harness uses `AllocateUnifiedMemoryDistributed` for
the input and records the final page owners and allocation/mapping identities.
The original stationary convolution also passes its CPU reference in stock mode.
Distributed unified Transpose remains a negative result. Its P10D decisions
observed a maximum positive benefit of 1,480 ns against a 4,648 ns migration
cost. Simple Convolution was selected for its stencil reuse across ownership
boundaries. [Transpose evidence](10D-prefetch-pipeline-investigation.md)

Nine correctness pilots precede the evaluation. The daemon restart interrupted
one migration-only pilot. The partial output is preserved in `interrupted-pilots/`
and the missing pilot was rerun from the same seal. The seven completed pilots
were reused. The measured cohort starts after the pilot gate.

## Accuracy and evidence rules

P8S candidate scores use later data demand at the same PID, allocation birth,
VPN and requester. The analysis counts unique lifetimes and candidate instances.
Full traces preserve event order at equal timestamps. Compact captures report
order bounds if equal-time events leave a candidate ambiguous. Logical demand
starts use the original request ancestry through immutable retries.

Data-prefetch accuracy counts completed speculative native copies subsequently
used at the selected destination. Initiating-demand moves have their own count.
New PTE accuracy counts genuinely new services and uses the applicable mapping
lifetime. Ready acknowledgments and demand joins have separate counts. Empty
accuracy denominators are N/A. Timely page coverage uses eligible remote page
lifetimes in visibility-only. FIR access coverage pairs the original vector
request by launch ordinal, GPU, address, size and read/write direction. A matched
request counts when the speculative copy completes before first demand and the
request subsequently uses data at its local owner.

The raw handoffs and ordered pipeline records retain original decisions and
resumptions. The action audit retains the corresponding rejection, cancellation,
withheld mapping or native completion. Each completed copy is joined to its
actual control commands and acknowledgments. The analysis validates copy bytes,
current owners, source-frame releases and final allocator capacity. RDMA payload,
RDMA wire bytes and PMC wire bytes are measured separately. Logical CU locality
is based on the physical owner at completion and includes cache hits.

## Simple Convolution results

All 15 runs verify 15,876 outputs. GPUs 1 through 4 contribute 4,096, 4,096,
4,096 and 3,588 verified values. The combined reference capture has 29,852
completed logical requests and the same useful vector accesses and initial
placement as its two controls. The table reports shared input reads in
visibility-only.

| Input VPN | Initial owner | Non-owner read requests | Owner read requests |
|---:|---:|---|---:|
| 5 | 2 | GPU 1, 124 | 574 |
| 9 | 3 | GPU 2, 169 | 529 |
| 13 | 4 | GPU 3, 214 | 484 |

Those 507 remote logical reads produce 174 RDMA requests. Each combined run
observes three visibility faults, no stride candidates and three PPC deferrals
for `insufficient_requester_estimate`. In the detailed run, the faults on VPNs
5, 9 and 13 arrive 403, 405 and 487 ns after the respective original first
demands. Those requests carry no usable initiating estimate. All three enter
PPC as initiating demands. The selected CU ways have preceding learning
events `17189`, `17256` and `17992`, with zero matching local counter bindings
before the corresponding faults. Candidate, data and PTE accuracy are N/A. Timely
local-data page coverage is 0/3 and access coverage is 0/507. Final input
bindings stay at version 1 in the visibility and combined runs.

| Mode | Five complete times in ns | Median in ns | Copies per run | RDMA requests per run |
|---|---|---:|---:|---:|
| Stock | 24753, 24741, 24761, 24785, 24755 | 24755 | 3 reactive | 192 |
| Visibility-only | 16927, 16931, 16927, 16929, 16927 | 16927 | 0 | 174 |
| Combined | 16933, 16929, 16927, 16929, 16927 | 16929 | 0 | 174 |

Stock moves 12,288 bytes on demand. Both visibility modes serve the halo reads
remotely. Combined is 2 ns slower at the median than visibility-only. The
paired differences are +6, −2, 0, 0 and 0 ns. This application demonstrates
real read reuse and valid unified ownership with zero policy-selected moves.
Per-GPU combined local/remote data-request counts are 3954/124, 3912/169,
3867/214 and 3621/0. The corresponding RDMA request counts are 43, 58, 73
and 0. The original stationary stock check completes in 16,897 ns and is
kept separately from the unified comparison.

## FIR native outcomes and lead time

In the first combined evaluation, the 64 unified pages have 64 producer writes
and 256 consumer reads each in the matched visibility run. All 16,384 eligible
remote logical reads pair exactly with the active run. Each combined copy moves
one 4 KiB page to its consumer. The operation ledger accounts for 68 proposals,
62 copies, four pre-control rejections and two cancellations before issue.
All 62 source frames are reclaimed. The completed moves comprise 34 initiating
demands and 28 speculative prefetches. The speculative population has zero late
completions and zero predictions after first demand.

Unique candidate accuracy is 34/129 and instance accuracy is 34/133. Physical
data-prefetch accuracy is 28/28. Timely page coverage is 28/64 and access
coverage is 7,168/16,384, both 43.75%. The completed moves yield 253,952 copy
bytes and 512 RDMA requests. The visibility comparison has 16,384 RDMA requests.
The combined path uses 98,304 RDMA wire bytes and 761,856 PMC wire bytes.
The four-GPU allocator ledger confirms the matching source and destination
capacity changes at each epoch. Repeated ownership changes have their own
count in the measurements.

Across the 28 speculative copies in this capture, prediction lead ranges from
118,285 to 236,345 ns, with median 175,011 ns. Finish precedes the first relevant
destination request by 108,762 to 226,794 ns, with median 165,474 ns. The timeline
retains monitor creation, the earliest eligible local observation, first
reported count, source and requester evidence, the original prediction and
PPC decision, native request and epoch IDs, every joined control acknowledgment,
ownership commit and first and later destination request identities.

For example, decision `ppc-4` uses prediction event `145215` for VPN 50, allocation
50, mapping 1, at 1,038,820 ns. Equation 2 uses requester and owner estimates of
60 and 12 and yields a benefit of 17,760 ns against the 4,648 ns cost. Native
request `6204734` moves GPU 1's page to GPU 2 in epoch 3.
The copy runs from 1,046,002 to 1,047,126 ns while launch ordinal 161 is live.
Ownership commits at 1,048,192 ns and Finish occurs at 1,048,343 ns. The first
destination demand is request `7853409` at 1,274,711 ns. The epoch releases the
source and leaves the destination at the next mapping version. The evidence
includes the same identity joins for every completed speculative copy and
bounded examples of unknown estimates and owner-dominant decisions.

## Global synchronization and elapsed time

The representative combined capture records the following native intervals.
All elapsed stages use the first relevant command and last correlated
acknowledgment unless the row names explicit native epoch timestamps.

| Interval | Min / median / max in ns |
|---|---:|
| Admission to Finish | 4754 / 4765 / 4776 |
| Producer closure | 853 / 853 / 859 |
| Physical RDMA drain | 597 / 597 / 597 |
| Final shootdown and flush | 805 / 805 / 805 |
| Cache flush commands through final cache ACK | 116 / 116 / 116 |
| Page-copy command through full-copy ACK | 1122 / 1139 / 1144 |
| GPU restart | 1065 / 1065 / 1065 |
| RDMA restart | 601 / 601 / 601 |

The cache flush interval is inside the shootdown interval. GPU and RDMA restart
overlap. The union from admission through Finish occupies 295,456 ns. Actual
copy command-to-ACK intervals occupy 70,476 ns, about 24% of that envelope.
The interval from the last
producer-closure acknowledgment to the first CU restart request in each epoch
provides 201,172 ns of guaranteed all-GPU pause in total. These unions measure
protocol occupancy. The matched launch durations below measure elapsed
application changes.

Each copy follows closure from all four GPUs and 64 acknowledged CU pauses per
GPU. All CU restart requests follow the full-copy acknowledgment. The CU
sets its pause flag before sending the flush response and gates its compute
pipeline on that flag. No logical CU request completes anywhere in the copy
envelopes. All copy envelopes intersect live launch intervals in this capture.
The pauses therefore exclude useful work on the current kernel during copying,
even when the copy is a prefetch for a later page.

Matched first requests to timely prefetched pages complete in 762 ns, compared
with 1,095 ns under visibility-only. The median first-use launch saves 447.5 ns.
An initiating-demand move puts the copy protocol on the original request's
path. Those first requests take a median 5,563 ns under combined and 1,095 ns
under visibility-only.

The 34 distinct launches intersecting copies account for 257,966 ns of added
kernel time versus their matched visibility launches. The other 542 save
87,773 ns. Their disjoint net is 170,193 ns of added kernel time. Inter-kernel
gaps save 39 ns and the other end-to-end components are unchanged in this pair.
The application takes 170,154 ns longer. This directly exposes the cost of
pausing a live launch, including when it initiates a copy that benefits later
launches. Accurate future placement and lower first-demand latency coexist
with a longer elapsed workload. The measured pause gives a concrete reason to
investigate page-scoped overlap once the existing AT fencing gate is satisfied.

## FIR matched repetitions

All 30 runs verify the same 589,824 output floats and useful vector requests.
Each row gives the five independent simulated times in repetition order.

| Mode | Five complete times in ns | Median in ns |
|---|---|---:|
| Stock | 3809403, 3808781, 3810381, 3811027, 3810873 | 3810381 |
| Visibility-only | 3676571, 3683559, 3675565, 3676569, 3683685 | 3676571 |
| Shadow | 3675569, 3667657, 3683555, 3683559, 3683783 | 3683555 |
| PTE-only | 3683651, 3683559, 3683555, 3683561, 3683561 | 3683561 |
| Migration-only | 3848545, 3846933, 3849971, 3849969, 3848641 | 3848641 |
| Combined | 3846725, 3848641, 3848655, 3848149, 3846437 | 3848149 |

Combined's median is 0.99% slower than stock and 4.67% slower than
visibility-only. Paired added times versus stock are 37,322, 39,860, 38,274,
37,122 and 35,564 ns. Versus visibility-only they are 170,154, 165,082,
173,090, 171,580 and 162,752 ns. Both migration-active modes are slower than
both baselines in each repetition. The paired differences exceed each of the
stock, visibility and combined within-mode timing ranges.

| Mode | PPC migration proposals | Physical copies | Source frames released | Speculative / timely | RDMA requests | PMC wire bytes |
|---|---:|---:|---:|---:|---:|---:|
| Stock | 0 | 64 reactive | 0 | 0 / 0 | 0 | 786432 |
| Visibility-only | 0 | 0 | 0 | 0 / 0 | 16384 | 0 |
| Shadow | 70 | 0 | 0 | 0 / 0 | 16384 | 0 |
| PTE-only | 100 | 0 | 0 | 0 / 0 | 16384 | 0 |
| Migration-only | 68 | 62 | 62 | 28 / 28 | 512 | 761856 |
| Combined | 68 | 62 | 62 | 28 / 28 | 512 | 761856 |

The counts in the table hold in every repetition. Shadow records its logical
proposals. The existing PTE-only mode declines the 100 migration proposals
before native admission. PPC issues zero mapping proposals in this FIR cohort.
PTE accuracy is N/A throughout. Shadow and PTE-only candidate accuracy is
34/163 unique and 38/253 by instance. The migration-active modes score 34/129
and 34/133. These scores hold across all five repetitions per mode and the
compact captures have zero unresolved ordering ties.

Data-prefetch accuracy is 140/140 across the five combined repetitions and
140/140 across migration-only. Every active repetition has timely page coverage
28/64 and access coverage 7,168/16,384. The native outcomes comprise 620
completed copies across the ten active repetitions, with zero repeated
ownership moves. The copy windows intersect live launches throughout this
population and contain zero logical CU completions. The representative combined
PPC log has 68 migration proposals, 68 already-local owner-dominant no-ops and
33 unknown-source deferrals. It has zero below-cost mapping decisions. Four
proposals end in `unsupported_or_conflicting_migration` before control and two
cancel before issue.

Stock's 64 reactive moves transfer 262,144 bytes and retain their source frames.
The two active paths move 253,952 bytes and release 62 frames per run through P9J.

Combined cuts RDMA requests by 96.875% versus visibility. Total observed
RDMA plus PMC wire traffic falls from 3,145,728 to 860,160 bytes. The combined
total exceeds stock's 786,432 bytes because stock moves all 64 pages and
subsequently serves the consumer reads locally. Each producer ends with 31
more free pages and each consumer with 31 fewer in the active runs. These
changes conserve total capacity.

| GPU | Visibility local / remote logical data requests | Combined local / remote logical data requests | RDMA requests, visibility / combined |
|---:|---:|---:|---:|
| 1 | 6656 / 0 | 6656 / 0 | 0 / 0 |
| 2 | 45056 / 8192 | 52992 / 256 | 8192 / 256 |
| 3 | 6656 / 0 | 6656 / 0 | 0 / 0 |
| 4 | 45056 / 8192 | 52992 / 256 | 8192 / 256 |

The locality table uses the first repetition. The per-run ledger carries the
full request, traffic, accuracy and coverage populations, including both
ablation and baseline modes. The paired launch comparison captures elapsed time
under each mode's actual cache, retry and migration state. It establishes the
observed loss while copying and benefit at later local demand. An asynchronous
speed estimate would require its own measured execution.

## Scope of the performance result

The paper evaluates 23 default-input applications on a four-GPU model with
108 SMs per GPU, private GMMUs and page tables, three TLB levels, 300 GB/s
NVLink and DRAM sized to 70% of the application footprint. The paper's reported
averages and TBNP/GRIT comparisons therefore cover a different workload and
hardware population. Here the R9 Nano timing model uses 64 CUs per GPU,
fixed default memory and interconnect, Tier-1 visibility observations and
modeled local counters. The fixed FIR handoff and small stencil case occupy
a small part of GPU capacity. P8S coverage here measures baseline remote
lifetimes and paired accesses. The evaluation retains untimed host policy
callbacks and global copy synchronization. [LIBRA paper, Sections V and VI](../../LIBRA.pdf)

The preserved experimental failures cover post-control recovery, physical
send fencing for page-scoped execution and full-aperture routing. The matched
cases use validated native apertures and the serial global lifecycle. Repeated
movement capability is checked independently in the native regression suite.

## Reproduction and evidence

Both complete `go test -mod=readonly -count=1 ./...` suites pass with Go 1.22.2.
Akita reports 29 passing packages and MGPUSim reports 34. Focused race runs cover
MMP/MMAT, estimation, PPC, P10D deferred and PTE cancellation paths, the native
driver and migration controller, allocation, VM/cache repair and immutable CU
retries. The native regression gate passes physical retirement, reclaim and
reuse, clean and dirty copies, repeated movement and four-GPU destination
selection. The original Transpose and Convolution checks pass in the MGPUSim
suite. The separate two- and four-GPU original FIR reference checks pass and
complete in 13,431 and 16,331 simulated ns.

All five representative streams match live/offline replay exactly. These are
the first shadow, PTE-only, migration-only and combined FIR runs and the first
combined convolution run. The checks compare the complete ordered pipeline
audit, MMAT state, PPC page state, estimator and counter state, and stream
summary. The three expected capability failures remain visible in the logs.
[Component commands](../../results/libra/p10e/validation-components/commands.json)
· [Application commands](../../results/libra/p10e/validation-applications/commands.json)

The scripts run the declared cases sequentially and verify the seal and
matched signatures. They record exact argument lists, working directories,
exit codes and host times. Use a fresh evidence directory for a separate
reproduction. The final timing cohort and the correctness pilots have separate
command journals.

```sh
python3 results/libra/p10e/run.py freeze
python3 results/libra/p10e/run.py pilots
python3 results/libra/p10e/run.py evaluation
python3 results/libra/p10e/validate.py components
python3 results/libra/p10e/validate.py applications
python3 results/libra/p10e/validate.py replay
python3 results/libra/p10e/evaluate.py evaluation
```

The configuration, per-run CPU-reference status, original handoffs and native
ownership snapshots are in each evaluation directory. `pipeline.jsonl.gz`
contains the policy audit. `actions.jsonl.gz` contains executor outcomes in
active modes. `causal.jsonl.gz` and `requests.jsonl.gz` contain the physical
control and logical request records. The first policy run of each mode also
retains the complete P3 trace. The analysis provides the exact native and
first-demand joins, all scores and the raw timings.

- [Frozen executable and source inventory](../../results/libra/p10e/freeze.json)
- [Workload plan](../../results/libra/p10e/plan.json)
- [Evaluation command journal](../../results/libra/p10e/evaluation/commands.json)
- [Per-run metrics](../../results/libra/p10e/evaluation-analysis/measurements.json)
- [Full timing distributions](../../results/libra/p10e/evaluation-analysis/timings.json)
- [Representative combined FIR timeline](../../results/libra/p10e/evaluation-analysis/fir-1-count-combined.json)
- [Exact replay comparisons](../../results/libra/p10e/replay/PASS.json)
- [Final review and evidence hashes](../../results/libra/p10e/final-review.json)
