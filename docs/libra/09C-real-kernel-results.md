# P9C — real-kernel results and unsupported overlap

**P9C BLOCKED: no page-scoped active mode was admitted past Gate 1.** There is
no new P9C workload speedup or positive copy/computation-overlap result.
The data below are fresh revalidation of existing P9B modes, not a substituted
page-scoped implementation. See [source audit and counterexamples](09C-page-scoped-overlap.md).

## Frozen baseline and reviewed checkpoint

Entry LIBRA at `637c13b138d126bc69eafadbb864ff924f3c1ee5`. Independently reviewed
P9B implementation checkpoint:
**`298e1ac6c102c61770a8263bde29279f1bcf2c30`**. P9C adds tests/docs only;
no simulator production, policy, dependency, timing or workload code is changed.
Review metadata: [checkpoint validation](../../results/libra/p09c/checkpoint/checkpoint-validation.json).

The actual workload remains the P8V/P9B two-GPU shared-page ISA producer,
local training and four consumer passes:32 initially GPU1-owned unified 4 KiB
pages, 288 launches, 294912 CPU-reference-verified floats and 96,768 exactly-once
logical CU completions. Same original input/placement/physical PAs/births,
4 GiB/GPU, ideal default network,64 CUs/GPU,370/4648 ns PPC costs, threshold 4,
maintenance 0, one-shot pinning and source retention. Original MMP/estimator/PPC/
executor make every active decision. Synthetic evidence count remains 0.
No smaller capacity, bandwidth adjustment, new predictor/controller or input
search was performed. No new microbenchmark was written after the stop gate.

Twenty new independent processes replay the exact **command flags**, not future
addresses or policy outcomes, from P9B's 20 primary trials. Only executable/output
paths change. The rebuilt pre-checkpoint executable is byte-identical to the
original P9B binary; all 882 Go files stay frozen during these runs. Commands,
Go source/binary manifest, exit statuses and wall time:
[`checkpoint/workload/`](../../results/libra/p09c/checkpoint/workload/).
The reviewed commit records these validated file contents; the executable's
embedded VCS metadata belongs to the pre-checkpoint build, not a new code path.

## Every fresh complete-workload time

| Existing mode | Trial1 | Trial2 | Trial3 | Trial4 | Trial5 | Median ns |
|---|---:|---:|---:|---:|---:|---:|
|Stock OFF|1912883|1913291|1913035|1912883|1912645|1912883|
|Visibility-only|1850423|1850293|1850293|1850423|1850293|1850293|
|P9B guarded|1932487|1932485|1932485|1932529|1930741|1932485|
|P9B restart-overlap|1914073|1914051|1914073|1914051|1912645|1914051|

ROI remains simulation start through the complete final output delivery and
CPU-reference verification, including initialization, all launches/output copies
and native migration work. `workload_end_ns == total_end_to_end_ns`; initialization
is 19763 ns. Kernel-only spans are not substituted for this boundary. Initial
mappings and output SHA256 match in every run:
`ed31e6b44f4b1eb542426866668faad8b4955f478c3a54af6ab6ebd10d87c194`.

Existing restart-overlap−guarded paired deltas are
−18414,−18434,−18412,−18478,−18096 ns, median−18414 ns; difference of medians
is−18434 ns. This revalidates P9B's bounded improvement, not a new P9C optimization.
Restart-overlap−stock: **+1190,+760,+1038,+1168,0 ns**. Difference of medians
is+1168 ns, about0.061% slower. No fresh paired trial is faster than stock.
Visibility median 1850293 ns is also faster than active 1914051 ns. Five ordinal
independent trials are not common-random-seed counterfactuals or an established
statistical model of native event ties. We make no stock-baseline benefit claim.

Historical P9B medians were stock 1914507,visibility 1850293,guarded 1932485,
optimized 1914073 ns, with optimized−stock paired deltas straddling 0. These results
are preserved. Code is unchanged; the different fresh timing bucket is not an
optimization/regression attributed to P9C and was not discarded. All raw runs,
including negative improvements, remain available.

## Real native operations and distinct metrics

| Existing mode | Native physical migrations | Copy payload bytes | Demand RDMA transactions / bytes |
|---|---:|---:|---:|
| Stock |32 demand|131072|0 /0|
| Visibility |0|0|8192 /524288|
| Guarded |31|126976|256 /16384|
| Restart-overlap |31|126976|256 /16384|
| **P9C page-scoped** |**BLOCKED/NOT RUN**|**N/A**|**N/A**|

All active trials retain 34 original proposals, 31 native completions, two explicit
pre-control rejections and one pre-issue cancellation. The 17 initiating-demand
moves are not called speculative. All 14 speculative completions are used later
and timely. Each actual move transfers 4096 bytes in 64 matched chunks (1984 pulls
total), commits the correct new owner/version/pin, retains the source frame and
confirms PPC only after native completion. Final output correctness is checked;
there is no fake logical completion or future-derived policy input.

Unchanged [S metric contract](08S-metrics-contract.md), representative complete
streams independently reanalyzed:

| Metric | Guarded | Restart-overlap | New P9C mode |
|---|---:|---:|---|
| Candidate prediction accuracy |17/63=26.984%|17/63=26.984%|N/A|
| Completed speculative data accuracy |14/14=100%|14/14=100%|N/A|
| Timely local-data page coverage |14/32=43.75%|14/32=43.75%|N/A|
| Timely local-data access coverage |3584/8192=43.75%|3584/8192=43.75%|N/A|
| PTE-prefetch accuracy |N/A:0 completed maps|N/A:0 completed maps|N/A|
| Complete native proposal accounting |34=31+2+1|34=31+2+1|N/A|

RDMA reduction is 96.875% relative to visibility, not stock (stock already has0).
A remote PTE is not local data; predicted pages are not completed prefetches.
All unused candidates remain in prediction accuracy's denominator. A failed or
cancelled proposal is kept in outcome accounting, not in completed-data accuracy.
Full action/prediction/provenance/epoch ledgers are in
[`analysis/`](../../results/libra/p09c/analysis/).

## Actual CU completion checks during copying

For each representative guarded and restart-overlap stream, reconcile 96,768 P3
`demand_complete` events with authentic GPU/CU/PID identities and 31 native copy
episodes. There are **0 completed CU operations on any page, and 0 on unrelated
VPNs B, within every driver-copy-issue→full-copy-ACK envelope**. Both GPUs supply
64 CU flush ACKs before the envelope, and the first CU restart follows its end.
Source `ComputeUnit.runPipeline` gates every useful unit while paused.

For example, the speculative VPN50 operation (native epoch3) in the fresh first
trial has these timestamps, rounded to the simulator's ns resolution:

| Existing mode | Driver copy issued, ns | Full copy ACK, ns | First CU restart, ns | CU completions inside copy envelope |
|---|---:|---:|---:|---:|
| Guarded |1045403|1046584|1047287|0|
| P9B restart-overlap |1044215|1045396|1046099|0|

These are different complete executions. Earlier absolute timestamps in the
restart-overlap trial reflect earlier operations' shorter restart tails, not
concurrent computation during this copy. The new P9C mode has no timestamps:
it was not implemented after the failed safety gate.

The envelope includes the **complete actual PMC transfer**, including all 4096
bytes, plus command/control transport. Its endpoints are not misrepresented as
exact first/last PMC data-packet times. Zero completions anywhere in this larger
interval also proves zero completions in its contained physical copy. Kernel
lifetime overlap is not counted as computation. No positive overlap or percentage
is inferred from a live kernel or queued host command.

Evidence per target VPN/native epoch with actual timestamps:
`analysis/{guarded,optimized}/completed-cu-copy-overlap.json`.
The original-copy timing medians remain 1660 versus 1065 ns from copy ACK to MMU
response for guarded/restart-overlap. These are P9B restart-tail measurements;
none denotes computation hidden during copying. P9C new timing/overlap is N/A.
No postprocessed service sum or callback cost is called GPU speedup.

## Preserved complete connection and tests

The native workload connection is unchanged:
GPU demand→authentic Tier-1 visibility fault/P3 observation→original MMP/MMAT→
causal estimator→original PPC Decision→original executor→real native epoch/PMC→
committed owner→physical completion receipt. Full same-stream audit SHA and final
MMAT/estimator/counter/PPC/stream state match original replay in both fresh active
representative streams. No second replay algorithm was built; `analyze.py` only
calls existing P9A/V/S retrospective functions and counts recorded completions.

Before checkpoint: both full suites PASS, P9B ACK/native race×five PASS, native
P8 race+five repetitions PASS, VM/driver/internal/MCCL races PASS, FIR 2/4×five PASS.
The three lifecycle tests still FAIL/BLOCKED and routing diagnostic FAIL/BLOCKED.
`checkpoint/regressions/commands.json` records 25 commands (22 normal successes,
three explicitly executed capability failures); the routing check is additional.

After the new boundary tests: both full readonly uncached suites PASS in their
separate modules (Akita 29, MGPUSim 34 test packages). Five race repetitions of the
five boundary diagnostics pass as **observations of current behavior**, not
page-scoped capability. The new tagged AT fence requirement fails both read and
write cases. It remains FAIL/BLOCKED. No assertion was weakened and no runtime
behavior was added only for tests. Existing Figure 8, Triggered Table maintenance,
MMU/TLB repairs, allocator/PID/buddy, visibility/epoch/dirty-copy, estimator/PPC,
replay/shadow and native active tests remain passing in complete suites.

Commands are in [new test metadata](../../results/libra/p09c/commands.json),
[checkpoint regressions](../../results/libra/p09c/checkpoint/regressions/commands.json).
The boundary tests use isolated native methods/mock ports; the real-kernel
verification above is a distinct **timed MGPUSim** result. Neither is paper
reproduction. Missing paper faults, authentic hardware counter interrupts, CPU
first-touch, L3/per-GPU GMMU equivalence and matched published baselines remain
scientific limitations; these are not substituted as the specific P9C stop reason.

## Gate and next task

Gate 0 review/checkpoint PASS. Gate 1 native reference/scoped-control proof
**BLOCKED**. Gates2/3 page-scoped implementation and new overlap kernel
**NOT RUN because their prerequisite did not pass**. Thus overall **P9C BLOCKED**.
The requested new functionality and its performance effect remain unimplemented;
no complete P9C PASS is inferred from ordinary suites or existing active migration.

No source-frame reclamation, unpinning, repeated movement, recovery, hardware
change or Phase 10 was started. The single next task is the native AT physical-send
fence/retry proof described in the source report, followed by separately verified
cache/TLB/RDMA target preservation before activation. That fence alone will not
establish whole page-scoped migration. **STOP after P9C.**
