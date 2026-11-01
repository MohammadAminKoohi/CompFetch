# P8 timing and physical validation

**Gate: P8 PARTIAL. A–E bounded prototype PASS; F lifetime/repeated movement/
recovery BLOCKED.** These measurements are simulated protocol observations from
controlled Tier-1 tests, not LIBRA speedups or paper-calibrated results.

## Reproduce and inspect

From the repository root:

```sh
python3 scripts/libra-phase8.py --out results/libra/p08/new-validation --final --lifecycle
python3 scripts/libra-phase8-analyze.py results/libra/p08/new-validation
```

Each Go command uses existing local dependencies with `-mod=readonly -count=1`,
`GOTOOLCHAIN=local`, `GOCACHE=/tmp/libra-phase0-go-cache`. Exact commands,
environments, exit status and wall time are in
[validated/commands.json](../../results/libra/p08/validated/commands.json).
The three tagged future-capability tests intentionally exit1. Their **capabilities
remain failed/blocked**, even though the runner verifies the expected exits.

Final cohort:22 successful command groups,3 explicit blocked capability failures.
Both complete suites pass (Akita28 test packages, MGPUSim31). Final active race,
MMU/VM race, driver/allocator/MCCL race and five fresh active repetitions pass.
MCCL race execution takes62.485s of host wall time in the final cohort; host trace
I/O/race overhead is not simulated GPU time. Original full suites also passed
at A, B, C/D and E boundaries before dependent milestone work.

Every successful controlled capture has complete strict P3 JSONL, zero
unattributed events, matching observed/recorded counts and exactly one completion
for every issued CU demand. Full native physical event logs and payload hashes
are retained. Intentional incomplete-copy captures are explicitly INCOMPLETE,
not successful complete traces. Original P7C incomplete-copy diagnostic remains.

## Independent counts, final repetition1

The population includes setup learning/count reads after tracing starts and all
verification reads; counts are not equal to the number of candidate pages.
L2 miss means actual `tlb_miss`,level L2,class miss, never a merged/hit event.

| Experiment | Real CU demands, all complete once | L2 misses | P3 records | RDMA demands | Physical actions issued/admitted/completed | PMC pulls / payload bytes | PPC confirmations |
|---|---:|---:|---:|---:|---|---|---:|
| B map before demand |13|4|39|1|1/1/1 map|0/0|1|
| B demand joins pending |13|4|39|1|1/1/1 map|0/0|1|
| D dirty migration |165|5|347|1|1/1/1 migration|64/4096|1|
| E combined |67|6|153|1|2/2/2:1 map,1 migration|64/4096|2|

Counts are identical across all five repetitions. Map cases use two native
control send packets (request/ACK); combined uses four. The duplicate-ACK test
deliberately adds one rejected response. The lifetime diagnostic deliberately
replays one extra old pull and receives one rejected late response; it is not
included as useful migration bytes. PMC source response bytes and destination
unique write ACK bytes both equal4096 in successful ordinary active migrations.
Port sends/retrievals are distinguished to avoid counting a transfer twice.

Control messages use a bounded direct CPU/MMU link. Serialized header bytes for
the new control messages are **not modeled** (MsgMeta.TrafficBytes defaults0);
the packet count is real but is not a measured zero-bandwidth operation. PMC
data bytes are actual observed payload lengths. No claim of full router/header
bandwidth calibration is made. Existing PCIe/memory timing parameters are intact.

## PTE-only timing and meaning

All times below are simulated ns. For all five before-demand repetitions:

| Stage | Time |
|---|---:|
| Original PPC proposal/executor queue |6462|
| Native request sent |6463|
| Native MMU admission |6464|
| Requester-local mapping Ready / MMU completion |6496|
| Actual ACK received; PPC success confirmed |6498|

Native service is32ns; proposal→confirmation36ns. Raw service durations are
`[32,32,32,32,32]`; total durations `[36,36,36,36,36]`. The pending-demand case
has times `[6835,6836,6837,6869,6871]`, the same32/36ns intervals.

This installs P7B1 requester-local translation visibility, not a TLB entry. A later
demand may still incur normal L1/L2 misses and the current shared page walk; it
does not repeat the Absent→Pending visibility service. GPU1 remains owner and
physical location is unchanged. Subsequent correct GPU2 data is fetched remotely,
with zero PMC copying. Final repetition1 remote demand latency is1025ns in the
before-demand fixture; this includes its actual cold translation/cache path and
is not an isolated steady-state RDMA latency.

In the overlap case, demand was issued before mapping completion and joins the
pending service. That is correct merging, **not timely prefetch coverage**. The
before-demand test verifies readiness precedes demand by construction. Neither
test population is a benchmark prefetch-accuracy/coverage statistic.

## Complete migration timing

D dirty migration repetition1, actual recorded acknowledgements:

| Stage | Time ns | Required meaning |
|---|---:|---|
| PPC decision / queue |12160|Logical proposal only|
| Executor sends native request |12161|No ownership change|
| MMU admits epoch |12162|Owner1 committed, destination proposed|
| Driver reservation |12312|Destination private|
| All drain ACKs |12906|Actual per-GPU control correlation|
| Flush/shootdown/invalidation ACKs |13982|Existing CP cache/TLB protocol barrier|
| Copy issue |13983|64-byte PMC chunks|
| Final copy ACK |15126|64 unique writes /4096 bytes|
| GPU restart ACKs |16190|Copy completion alone was insufficient|
| RDMA restart ACKs / ownership commit |16784|Owner2 becomes authoritative|
| MMU terminal completion |16935|Epoch complete; correct final mapping|
| Executor receives actual ACK; PPC confirms |16937|First logical success confirmation|

The authoritative PTE is sampled during every active engine event: owner1 until
commit, then owner2. Destination every-byte validation, former owner CU1's refreshed
TLB/read, pin and source retention pass. Repetition1 proposal→confirmation4777ns;
copy issue→copy ACK1143ns; copy ACK→commit1658ns. The data-copy timer is only one
part of total operation cost. Flush completion is observed at the stock aggregate
shootdown ACK barrier, not an invented earlier per-cache timestamp.

All five raw D migration durations:

| Window | Values ns |
|---|---|
| MMU admitted→terminal completion |4773,4769,4811,4765,4773|
| Proposal queued→PPC actual success |4777,4773,4815,4769,4777|
| Copy issue→copy ACK |1143,1139,1181,1135,1143|
| Copy ACK→owner commit |1658,1658,1658,1658,1658|
| Whole controlled fixture final time |26722,26718,26760,26714,26722|

All five raw E combined durations:

| Window | Values ns |
|---|---|
| Map service |32,32,32,32,32|
| Migration admitted→terminal completion |4759,4801,4801,4801,4801|
| Migration proposal→success (includes waiting behind map) |4799,4841,4841,4841,4841|
| Whole controlled fixture final time |21267,21309,21309,21309,21309|

The E original candidate estimates are28 each. PPC maps P where owner demand28
ties requester28, and migrates U where owner4/requester28 gives diagnostic benefit
`(28-4)*370=8880ns` greater than configured nominal migration4759ns. Those costs
are explicitly labeled earlier Tier-1 diagnostics, not newly calibrated hardware
or forced paper agreement. The actual observed migration costs vary and are
reported separately. No new break-even number or speedup is claimed.

## Ordering and repeatability

The before-demand and overlap PTE tests have identical complete normalized P3
order/timestamps/correlations across five fresh processes (one hash each). Current D has four timestamp hashes and E two. The earlier pre-review final/
cohort remains separately preserved; current validated/ hashes are in analysis.json. Opaque request IDs are normalized
only for comparison; actual trace record order is never sorted or rewritten.
Counts, byte correctness, source identities, candidate estimates and logical
action outcomes remain invariant. All individual actions and epoch timestamps
are in [analysis.json](../../results/libra/p08/validated/analysis.json).
Removing only timestamps produces one normalized order/correlation hash in every
test, including D/E. Per-CU L2-miss VPN sequences match in all five repetitions.
Thus the measured D/E hash variation here is timing, not an observed change to
the training sequence; broader benchmark order nondeterminism is not disproven.

For D, admission, reservation, drain, invalidation and copy initiation are identical;
the first recorded aggregate barrier difference is copy completion. Later
restart/commit/ACK times shift correspondingly. This localizes this fixture's
variation, but does not prove the root cause in map iteration, ports or heap
ordering. No global scheduling change or constant-delay fix was made.

Original active-OFF FIR timing correctness, five fresh runs each:

| GPUs | Workload end ns | Verification interval ns | Final time ns |
|---|---|---|---|
|2|12532,12559,12559,12559,12559|871,872,872,872,872|13403,13431,13431,13431,13431|
|4|15460,15460,15460,15463,15460|871,871,871,872,871|16331,16331,16331,16335,16331|

Every FIR run reports Passed. Variance is preserved, not averaged away. The
original deterministic OFF remote control still asserts2298ns and1716 engine
events in `TestP7CFeatureOffAndShadowNoninterference/feature_off_original_control`.
Original shadow modes retain equal physical outputs/mappings/copy/RDMA counts;
existing full live/offline equality tests pass. Active execution deliberately
adds actual service/control/copy work; it is not expected to equal shadow timing.

## Blocked safety capabilities

The independent P8P checkpoint recheck is recorded in
[checkpoint-reviewed](../../results/libra/p08/checkpoint-reviewed/).
Its first race cohort exposed a test synchronization error: queue drain returns
before the asynchronous engine releases its execution lock. `FreeMemory` correctly
rejected the still-active engine. The new test now waits only on that documented
host-side busy refusal, with a finite deadline, and still requires every frame to
be freed. No simulated delay or production behavior changed. Ten race repetitions
and a fresh complete 25-command recheck pass their expected outcomes:22 successful
groups and the same3 explicitly blocked lifecycle capability failures.

The explicitly selected tagged tests each fail with a concrete actual simulator
observation, recorded under validated/:

- `TestP8FRequireRetiredPhysicalReferences`: replayed old source physical pull is
  still served once after commit; destination rejects it. Source retention is
  required until all reference domains have a validated retirement protocol.
- `TestP8FRequireRepeatedMigration`: owner2,pinned=true,actual migrations1 after
  GPU1's subsequent access. No pin removal or repeated movement implemented.
- `TestP8FRequirePostControlRecovery`: one copy ACK corrupted,4032 bytes acknowledged,
  one outstanding write,stage copy_started,owner1,PPC confirmations0/pending1.
  `RunChecked` rejects the incomplete experiment. No fabricated rollback.

Default diagnostic tests validate safe retention/fail-stop behavior; they do not
turn these missing mechanisms into passing capabilities. Full unrestricted active
execution, source reclamation, repeated migration, recovery and paper reproduction
remain unavailable. See [08-active-integration.md](08-active-integration.md) for
the actual source paths, interface contract and next safety task.
