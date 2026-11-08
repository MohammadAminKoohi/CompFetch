# P9G accuracy, coverage and complete-workload performance

## Fixed genuine shared-region experiment

One32-page unified allocation, initially GPU1, is accessed by **all four GPUs**.
GPU1 executes32 producer kernels. GPUs2/3/4 each execute128 local-training and128
shared-consumer kernels using the original one-tap FIR ISA. Shared consumer
order is pass→page→GPU2,3,4. Each GPU therefore performs useful, CPU-verified work;
this is not two independent pairs or idle configured GPUs. It is a controlled
real-ISA FIR profile, not the paper's full FIR benchmark or concurrent GPU launches.
Original host RunChecked/output-copy dependencies remain.

All modes use identical input, native cold mappings, output hashes and computation:
800 kernels,819200 independently checked float results and268800 logical CU
requests completed exactly once. The representative active run has269888 real
issue attempts, including1088 authenticated superseded attempts. Retries are not
new future-use evidence. Per-GPU logical completions are10752/86016/86016/86016.
Every shared page receives64 producer write requests and256 read requests from
each of GPU2/3/4 over the fixed horizon.

Four actual GPUs, default4GiB/GPU and network,4KiB pages, costs370/4648ns,
threshold4, original monitoring/maintenance/predictor/PPC configuration and P9B
restart overlap are fixed. There are no injected benchmark triggers/counts/
predictions/decisions. Faults are genuine Tier-1 requester-local visibility
faults; samples are the labeled modeled completed-local-L1-lookup source, not
NVIDIA hardware interrupts or paper-equivalent far faults.

## Original policy and native outcomes

Representative combined run:

| Population | Actual |
|---|---:|
| Genuine visibility triggers / original predictions |54 /54 |
| Predictions with known estimates |54 |
| Vector L2 learning misses |276 |
| Candidate instances / unique lifetime candidates |201 /193 |
| PPC evaluations |255 |
| Proposals |191 =35 migrations +156 remote mappings |
| Success confirmations |187 =31 native migrations +156 mappings |
| Pre-control rejection / safe pre-issue cancellation |3 /1 |
| No-op / safe deferral |56 /8 (unknown source estimates) |
| Initiating-demand / speculative completed migrations |17 /14 |
| Native data movement |31×4096 =126976 bytes,1984 PMC chunks |
| Real migrations to a non-requester destination |0 |

The35 migration proposals account for31 successful GPU1→GPU2 moves, one safely
cancelled GPU2 candidate (VPN55), and three ineligible stationary-page proposals
from GPU4 (VPN10,3,26). Those native non-unified migration guards remain intact.
All156 mapping proposals complete. Every original prediction/decision, native
request/birth/version/epoch and actual outcome is retained in the action ledger.
No proposal is counted as a completed prefetch.

All32 shared pages retain GPU1/2/3/4 demand entries in PPC;30 have all four
estimates known. VPN39/55 correctly retain unknown retired source1 estimates,
not zeros. For
example VPN35 has owner estimate12 and consumer way estimates60/60/60. These are
causal MMAT **way estimates**, not exact future accesses to that VPN. After the
first move, ties favor current owner2 and recent-migration protection remains.
Mapping GPU3/GPU4 to GPU2 is correct; it does not make their data local. No
non-requester *data-migration destination* is selected by this real workload.
The clean/dirty original-PPC controlled fixture separately proves requester2,
selected destination3 and a real native copy plus requester2 remote mapping.
It is not included in workload performance or accuracy.

## Explicit scoring denominators

The existing [P8S contract](08S-metrics-contract.md) is unchanged. Logical root
request identities and original pre-replay demand event IDs/times establish future
use. Future events are used only for retrospective scoring; the online pipeline
never reads them. Candidate accuracy follows the predicting GPU. Data accuracy
and local coverage follow the **selected physical destination**. A remote PTE
never supplies local-data coverage.

| Metric | Numerator / denominator | Value |
|---|---:|---:|
| Unique candidate prediction accuracy |45 /193 |23.316% |
| Candidate instance accuracy |45 /201 |22.388% |
| Completed speculative data-prefetch accuracy |14 /14 |100% |
| Timely local-data page coverage |14 /96 baseline remote page/GPU lifetimes |14.583% |
| Timely local-data access coverage |3584 /24576 baseline remote logical data accesses |14.583% |
| Completed new speculative PTE-prefetch accuracy |28 /122 |22.951% |

All unused candidates and completed speculative services remain in their accuracy
denominators. The156 PTE action receipts include122 genuinely new speculative
services; already-Ready acknowledgments/demand joins are separate. PTE use is
scored before any subsequent native epoch closes its token. There is no attached
non-requester migration mapping in this real stream, so none is miscounted as a
standalone PTE prefetch.

Coverage's96 lifetimes are32 shared pages×three consumers, not32 physical pages.
Each consumer has8192 eligible remote data accesses in the visibility control.
Only GPU2 receives local data from the14 timely speculative moves. GPU3/GPU4
correctly remain remote. The17 initiating-page moves are demand-path operations,
not speculative prefetches. All14 speculative moves precede their destination's
first real demand and are later used. No useful CU completion occurs during any
actual copy interval; this is not page-scoped asynchronous execution.

## Actual physical traffic and capacity

Representative full-stream measurements:

| Mode | Demand RDMA transactions | RDMA payload B / wire B | Native copy B / PMC wire B |
|---|---:|---:|---:|
| Stock OFF |16384 |1048576 /3145728 |131072 /393216 |
| Visibility-only |24576 |1572864 /4718592 |0 /0 |
| Combined |16640 |1064960 /3194880 |126976 /380928 |

Active per-requester RDMA is GPU2=256, GPU3=8192, GPU4=8192. The7936-transaction
reduction is relative to visibility, **not stock**: stock demand-migrates all32
pages to GPU2 and has256 fewer demand RDMA transactions than active. All31 active
moves transfer exactly4KiB, keep their source frame and pin their destination.
Post-commit destination PTE responses point at the actual destination aperture;
there is zero post-commit RDMA from that selected destination for moved pages.
All four drain/shootdown/GPU-restart/RDMA-restart ACK sets match exact epochs,
ports and message ancestry before ownership commit. Copy ACKs come from the
selected destination. The native ACK audit is independent of PPC counters.

No capacity experiment is performed. Native cold allocation use is667648 B on
GPU1 and3284992 B each on GPUs2/3/4, far below4GiB/GPU. Active final free pages are
1048413/1047743/1047774/1047774: only GPU2 consumes31 extra frames, and no source
frame is reclaimed. Virtual/physical allocation identities remain independent.
The final committed page mappings, birth/version transitions and capacity are
checked against actual native snapshots, not inferred from prediction lists.

Representative native admission→Finish latency is4161–4184ns, median4161ns;
copy-start→copy-ACK latency is1130–1135ns, median1130ns. Synchronization and request
release remain distinct; summing these per-page times is not workload slowdown.
Counter/report/CPU-PPC callbacks remain untimed host bookkeeping with the already
documented control-overhead limitations. Actual mapping/copy/native control
traffic is timed. No analytical overhead estimate is substituted for execution.

## Repetitions, controls and replay

Raw complete-workload times and paired differences are generated in
`results/libra/p09g/analysis/timings.json`. Three sequential independent trials
per mode are predeclared; complete captures are saved for trial1 only. Later
trials retain all physical/action/outcome ledgers and raw times. Host recording
limits do not change GPU memory size, useful work or hardware timing.

Primary complete-workload times, ns, in trial order:

| Mode | Trial1 | Trial2 | Trial3 | Median | Min–max |
|---|---:|---:|---:|---:|---:|
| Stock OFF |5267871 |5260449 |5261457 |5261457 |5260449–5267871 |
| Visibility-only |5214011 |5206613 |5213749 |5213749 |5206613–5214011 |
| Combined |5267157 |5270139 |5275977 |5270139 |5267157–5275977 |

Combined minus stock paired differences are−714,+9690,+14520ns. Combined minus
visibility differences are+53146,+63526,+62228ns. Median runtime is8682ns
(0.1650%) above stock and56390ns (1.0816%) above visibility. Stock-relative speedup
ratio is0.998353; visibility-relative ratio is0.989300. **No reliable stock-relative
speedup is demonstrated.** Three trials are a small variability characterization,
not a statistical paper-level result. The slight first-trial stock saving changes
sign and is smaller than the observed ranges. Visibility-relative slowdown is
consistent across all trials. No favorable time is selected or negative run dropped.

Exact offline replay of the representative shared stream matches the complete
live audit, counter, estimator, full MMAT and PPC page state with no replay-issued
physical operations. The full pipeline audit SHA256 is
`d82db094987e3bd7fc19847399f3fba74f8ed18aa246d3ceeebe63478e97724c`.
Unchanged pair-control results are recorded separately below.

There is no original live no-coordination ablation in this implementation. No
alternative destination policy is invented for a comparison. Permanent pinning
is a native lifetime restriction, not demonstrated policy-level ping-pong avoidance.

## Preserved independent-pair and two-GPU regressions

| Separate profile | Fresh complete time, ns | Proposals / native copies | Initiating / timely speculative | Data accuracy | Timely page / access coverage | RDMA / copy bytes | CPU-verified output values |
|---|---:|---:|---:|---:|---:|---:|---:|
| Original four-GPU two independent pairs |3810205 |68 /62 |34 /28 |28/28 |28/64;7168/16384 =43.75% |512 /253952 |589824 |
| Original two-GPU shared handoff |1914073 |34 /31 |17 /14 |14/14 |14/32;3584/8192 =43.75% |256 /126976 |294912 |

The four-GPU control preserves4 safe pre-control rejections and2 cancellations;
the two-GPU control preserves2 and1. No PTE actions are selected in these separate
controls. The original data-root scorer checks unchanged cold native mappings and
actual useful request signatures against the preserved P9F four-GPU and P8V
two-GPU visibility captures. These are explicitly reused controls, not new
visibility timing trials. No control's runtime is compared against the new
shared-region workload, which performs different work. Existing larger P9F
measurements remain historical evidence; no new size or policy sweep is run.

Full existing same-stream replay matches all three representative active streams:
new shared region, unchanged four-GPU pairs and unchanged two-GPU handoff.

The cohort reporter initially assumed the optional four-GPU `per_gpu_work` key
also existed in the legacy two-GPU report. Its Python collection exited1 after
the last native command had already exited0 and passed output verification. The
reporter now uses `.get`; the existing result was independently validated and
collected without rerunning or replacing any simulation. The original traceback,
all11 native exit0 records, recovery metadata and every raw time are retained.
This reporting error does not turn an incomplete simulation into a valid one.

**Gate: PASS — Genuine bounded four-GPU coordination.** Same-page sharing,
original multi-GPU evidence/decisions and applicable physical outcomes are
validated. Non-requester destination copying is implemented and physically
validated in explicitly controlled clean/dirty tests; it was not selected as a
data move in this fixed real workload. No reliable net speedup, paper reproduction
or unrestricted repeated ownership changes are claimed. Stop after P9G.
