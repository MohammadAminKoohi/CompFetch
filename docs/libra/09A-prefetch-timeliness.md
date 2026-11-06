# P9A — action reconciliation and prefetch timeliness

All34 original proposals are reconciled against the **original P8V** complete
event stream, not a new predictor simulation. Fresh P9A runs independently
reproduce the same34/31/2/1 lifecycle and page-role population. See
[performance attribution](09A-performance-attribution.md) for raw runtimes,
control timing, regressions and scientific limits.

## Identity and count evidence

Every ledger row preserves the actual Tier-1 visibility fault and original
prediction object, causal event/request IDs, GPU2/originating CU/PID1, candidate
or initiating role, both monitored-count proofs, owner/requester estimates,
PPC decision ID, allocation/mapping generation, physical request ID and native
epoch. No prediction is reconstructed from VPNs. Assertions compare the original
handoff with the executor's queued/issued audit object and native binding.
The native histories and first logical pre-replay request IDs independently
establish completion, ownership and use. The two processes with the same VA
cannot be conflated; this fixed experiment has one PID and unique allocation
births. Full future scoring is retrospective only.

Every original migration proposal uses owner12/requester60, benefit17760 ns,
cost4648 ns. These are quantized representative MMAT-way counts, not exact
future per-page demand. Their causal proof events precede the triggering fault.
Requesters/owner monitors and candidate allocation births are checked separately.

Artifacts:

* [Original full34-action ledger](../../results/libra/p09a/original-p8v-attribution/action-ledger.json),
  [compact CSV](../../results/libra/p09a/original-p8v-attribution/action-ledger.csv).
* [Fresh ledger](../../results/libra/p09a/analysis/count-combined/action-ledger.json),
  [fresh CSV](../../results/libra/p09a/analysis/count-combined/action-ledger.csv).
* Both have original prediction/request evidence, each decision's action
  timeline and, for completions, actual native source/pending/committed mapping,
  retained frame, all barrier timestamps and original request use history.

## All original proposals

All are GPU1→GPU2 proposals, PID1,4096-byte pages. `Lead` is native completion
to **first original logical CU demand**, not to its post-flush replay. A positive
value is timely. `Later local` counts later logical data demands beginning
after native completion. Initiating requests are excluded from speculative
accuracy regardless of usefulness. Numbers below are original V trial1 ns.

| Decision | VPN | Role | Actual outcome | Lead ns | Later local |
|---|---:|---|---|---:|---:|
|ppc-1|33|initiating|complete|−5203|192|
|ppc-2|14|speculative|pre-control rejection|N/A|N/A|
|ppc-3|34|initiating|complete|−5203|192|
|ppc-4|50|speculative|complete|226770|256|
|ppc-5|35|initiating|complete|−5203|192|
|ppc-6|51|speculative|complete|218034|256|
|ppc-7|36|initiating|complete|−5203|192|
|ppc-8|52|speculative|complete|209298|256|
|ppc-9|37|initiating|complete|−5203|192|
|ppc-10|53|speculative|complete|200562|256|
|ppc-11|38|initiating|complete|−5203|192|
|ppc-12|54|speculative|complete|191826|256|
|ppc-13|39|initiating|complete|−5203|192|
|ppc-14|55|speculative|safe pre-issue cancellation|N/A|N/A|
|ppc-15|40|initiating|complete|−5203|192|
|ppc-16|56|speculative|complete|178670|256|
|ppc-17|41|initiating|complete|−5203|192|
|ppc-18|57|speculative|complete|169934|256|
|ppc-19|42|initiating|complete|−5203|192|
|ppc-20|58|speculative|complete|161198|256|
|ppc-21|43|initiating|complete|−5203|192|
|ppc-22|59|speculative|complete|152462|256|
|ppc-23|44|initiating|complete|−5203|192|
|ppc-24|60|speculative|complete|143726|256|
|ppc-25|45|initiating|complete|−5203|192|
|ppc-26|61|speculative|complete|134990|256|
|ppc-27|46|initiating|complete|−5203|192|
|ppc-28|62|speculative|complete|126254|256|
|ppc-29|47|initiating|complete|−5203|192|
|ppc-30|63|speculative|complete|117518|256|
|ppc-31|48|initiating|complete|−5203|192|
|ppc-32|64|speculative|complete|108782|256|
|ppc-33|49|initiating|complete|−5203|192|
|ppc-34|30|speculative|pre-control rejection|N/A|N/A|

The rejected VPN14/30 allocations are non-unified seed pages, explicitly
ineligible for the bounded physical migration path. They never enter
synchronization or copy. Their timed request/rejection audit is retained.
PPC records two failures, no ownership change. Rejection does not become a
successful PTE action.

VPN55's source representative monitor observes VPN39. Admission of VPN39's
migration retires that monitor generation while55 waits behind it; existing
PPC evidence invalidation cancels55, and the executor verifies that the pending
proposal no longer exists before issue. The ledger includes that actual
`local_counter_retire` event. No native action for55 is submitted. Later55
faults and remains remote because owner evidence is unknown, never assumed0.

Thus31 completions comprise **17 initiating-demand** operations (VPN33–49) and
**14 speculative** operations (VPN50–54,56–64). Independent timestamps verify
all17 initiate after demand starts, not an inference from subtraction31−14.
All31 are used later, unique and non-redundant as physical relocations. None
has a duplicate native completion, an unchanged final owner, or an unused
completed data page. This does not imply every relocation is cost-beneficial.
The17 initiating pages cause actual requester stalls; the14 speculative ones
avoid a future cold migration but consume exposed earlier service time.

## Metric denominators

Use the existing [P8S metric contract](08S-metrics-contract.md), applied to this
fixed shared program rather than the historical streaming-FIR input:

| Metric | Population and result |
|---|---|
| Candidate prediction accuracy |17 future-used unique candidate lifetimes /63 unique candidate lifetimes =26.984%; instances17/65. Initiating pages excluded; unused candidates included. |
| Completed speculative data accuracy |14 used physical speculative page moves /14 completed speculative moves =100%. |
| Speculative proposal completion yield |14 completed /17 speculative migration proposals. Two rejected and one cancelled remain in proposal accounting. |
| Timely fraction of completed data prefetches |14 completed before first logical demand /14 completed speculative moves =100%. |
| Timely local-data page coverage |14 /32 baseline remote-demand page lifetimes =43.75%. |
| Timely local-data access coverage |3584 /8192 eligible baseline remote-owner logical data demands =43.75%. |
| PTE-prefetch accuracy |N/A:0 completed genuinely new proactive mapping services. A local data copy is not a PTE prefetch. |

Logical useful requests are joined by actual request-object replay lineage.
There are96768 completions and1088 superseded attempts in active,97856 total
attempts. All1088 are64 GPU2 vector inputs on each initiating page33–49.
Their retry starts are not new first demands or future observations for scoring.
For valid cross-mode pairing only uniquely identified vector roots are used:
kernel ordinal/GPU/path/VA/size,36864 pairs. Repeated scalar loads lack CU in
the legacy ledger and are explicitly unpaired; they remain in total accounting.
Actual Phase3 source CU identities and count proofs are preserved unchanged.

## Complete causal timeline

Fresh combined trial1, all times ns; these are actual native history/port and
PPC audit points, not postulated control costs:

| Event | Initiating VPN33 | Speculative VPN50 |
|---|---:|---:|
| Genuine Tier-1 trigger / MMP prediction / PPC queue |1027334|1038732|
| Physical executor issues original decision |1027335|1043501|
| Native admission |1027336|1043502|
| Destination reserved, owner still source |1027486|1043652|
| Both RDMA drain ACKs |1028080|1044248|
| Invalidation/shootdown ACKs |1029145|1045326|
| Copy command issued |1029146|1045327|
| Full copy ACK (writes complete) |1030290|1046470|
| GPU restart ACKs |1031354|1047534|
| RDMA restart ACKs / ownership commit |1031949|1048128|
| Native terminal completion |1032100|1048279|
| PPC confirms real result |1032102|1048281|

Prediction and decision are synchronous at the observed fault timestamp;
this is untimed CPU bookkeeping, not measured hardware processing latency.
VPN50 waits4769 ns to issue behind the real demand migration. It still has
225706 ns before its first original demand, so lack of prediction lead is not
its problem. Native-to-PPC terminal delivery is measured, not replaced with a
logical success at proposal time. Owner changes only at the native commit.
Copy issue→ACK includes actual command/service/PMC transport and completion;
it is not claimed as a pure isolated DRAM/link serialization timer.

Every operation's stages and containing kernel ordinal (or explicit null when
between kernels), queue wait, first use, completion lead and later local demand
counts are recorded in the full ledgers. Control traces preserve actual
per-GPU flush and ACK identities. All source frames remain retained and every
successfully moved page remains pinned.

## Hidden work versus exposed work

| Fresh trial1 population | Service occupancy | Overlap with kernel lifetime | Outside kernel lifetime | Copy phase outside kernel |
|---|---:|---:|---:|---:|
|17 initiating |80988 ns|80988 ns|0|0|
|14 speculative |66878 ns|13454 ns|53424 ns|16002 ns|
|Total |147866 ns|94442 ns|53424 ns|16002 ns|

The original V figures are149044 ns total service,95088 ns kernel-lifetime
overlap,53956 ns between kernels; speculative service67410 ns and speculative
copy16534 ns. These are separate executions with known tie-order variation.

**Kernel-lifetime overlap is not hidden useful GPU computation.** Actual
CU flush ACKs precede each copy, and no CU restart occurs until afterwards.
Both GPUs' pipelines are paused during all31 active copy phases. Thus measured
copy overlap with useful CU pipeline execution is0 under the current protocol.
Memory/control work can proceed; this is not a claim of zero host activity.

The14 timely moves remove native service from their *later* first-demand path,
but that does not mean66878 ns is saved. Matched first-use kernels are43202 ns
shorter than stock's reactive path and5921 ns shorter than visibility's remote
path. Mean first-use input latency805.06 ns compares with3890.92/1184.29 ns;
64 accesses/page overlap. These are observed paired elapsed comparisons, not
the sum of individual request savings. The17 initiating first-use kernels
instead add30071/75342 ns versus stock/visibility. Later-pass improvements and
all gap differences are included in the complete workload accounting.

An **exact isolated causal demand-stall saving** for the14 prefetches is not
identifiable from the six existing modes: none is an otherwise identical
epoch-reactive-only execution with precisely those speculative actions removed.
We explicitly store null for that counterfactual rather than label overlapping
service as saved time. No new decision mask, predictor, or future-aware control
was added merely to obtain an attractive attribution.

The full measured explanation and next correctness-constrained task are in
[09A-performance-attribution.md](09A-performance-attribution.md). There is no
claim of net speedup, full Phase8 completion, or paper fidelity. Stop at P9A.
