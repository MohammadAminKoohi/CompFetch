# P8Q workload evidence

**P8Q MEASURED — bounded Tier-1 PTE-only actions on real FIR kernels.**
The causal counter/monitor/owner-report connection now causes actual timed
mapping operations and verified later demands. The larger workload is faster
than matched visibility-enabled controls, but **slower than stock OFF**.
This is conditional Tier-1 modeled-counter evidence, not NVIDIA hardware
interrupts, paper-equivalent far faults or paper-comparable LIBRA speedup.
Historical P3/P7C/full P8 remain PARTIAL. Stop after P8Q.

## Checkpoint and opportunity audit

Branch `LIBRA`. Reviewed P8P checkpoint/current HEAD:
`0da609a9e06710123d1f0b69d0394a94482ffc32`, parent
`639aa2fc4ed8243e29c97bb37f0b64b87bd285e7`.
Only the intended eight P8P source/script/doc files were committed, after fresh
full suites, focused/race/physical tests, FIR2/4 and actual P8P pilots.
P8Q work is uncommitted; unrelated files/deletion and all old evidence are preserved.

Before production edits, the existing shared4096 pilot again produced5 genuine
Tier-1 visibility faults but almost no useful future remote candidates. Its
only later candidate-page access was already local. Ordinary partitioned65536
FIR tracing produced130 vector L2 learning events but only1 RDMA transaction,
with placement local to consumers; no visibility feature/fault was enabled in
that existing tool. `opportunity-before-code.json` preserves every first/last
page-demand time and per-CU sequence. The existing MMP offline diagnostic was
explicitly synthetic-triggered, used only to inspect opportunity, not online input.

A streaming adaptation of the **same existing FIR ISA kernel** creates actual
future page demands. The initial16384-float diagnostic did not revisit CUs:
existing round-robin admission assigned one tile to each CU. A single enlargement
to65536 floats/64 page tiles gives repeated CU observations. Costs, thresholds,
placement pattern, tile size and MMP settings were not searched or tuned.
All intermediate negative results are retained. See
[counter/monitor contract](08Q-causal-counter-and-monitor.md).

## Work and configuration

Pilot: original4096 floats,16 taps, GPU1-owned input, two actual GPU kernels,
independent output buffers and CPU reference, as in P8P.

Streaming:65536 floats,16 taps,1024-float tiles,128 actual kernel launches
(64 per GPU, GPU1 then GPU2). Each initially allocated input page alternates
GPU1/GPU2; allocation occurs directly on that GPU, without remapping. Pages
remain stationary. Input addresses are checked contiguous. One page-sized
output per GPU is copied back before reuse; precomputed tile-boundary history
preserves the exact full FIR function. All131072 resulting floats are checked
independently. Inputs/coefficients are the same deterministic integer-valued
float pattern as P8P. No synthetic trigger, future count or preselected decision
enters the online path.

Shared input256KiB, output scratch8KiB, boundary history4KiB and coefficients128B;
453 allocated physical pages including code/arguments/dispatch setup (about
1.77MiB total). This differs substantially from the paper's38MB/GPU FIR.
All modes have identical initial page ownership, native allocation/mapping
generations, memory footprint, kernel work, copies and verified output hashes.

Fixed architecture:2 actual GPUs IDs1/2,64 CUs/GPU, serial engine,4KiB pages,
original L1/L2 TLBs/shared MMU/PCIe/DRAM, GPU-resident initialization. No magic
copies. Default counter4, access saturation255, four ways/four strides,
distance512,25% depth threshold. Existing diagnostic PPC costs370ns remote and
4648ns migration are unchanged. Bounds are explicit in the contract.

The streaming primary interval is simulation start through the last output
delivery, including initialization, code/argument transfers,128 kernels,
synchronization and all output copies. The pilot retains its original primary
interval ending before equal verification copies. These different workloads are
never compared as equivalent work. Per-kernel request/response boundaries,
initialization, kernel-span and total simulated times remain in each run.json.
Host wall-clock is separate. `Platform.RunChecked`, physical-executor checks,
CPU comparison, once-only CU completion and strict live trace validation apply.

## Complete connected result

The actual chain is:

`real CU request → successful L1 vector-TLB hit → actual CU completion →
native locality/lifetime check → existing estimator threshold drain → existing
MMAT update → genuine Tier-1 visibility fault → original MMP Prediction →
existing PPC Equation2 using distinct requester/owner evidence → original
Decision → existing executor/PageActionReq → timed MMU visibility service →
native ACK → existing PPC outcome → later correct kernel demand`.

The owner-report handoff was necessary: initially48 predictions carried valid
counts, but PPC deferred164 pages for missing source estimates. On a completed
local access, the repaired connection supplies **that owner's own current MMAT
estimate** for the actually accessed page. It neither predicts nor populates
unseen future pages. This is a documented Tier-1 reporting assumption, not a
fabricated far fault. Original prediction and monitor proof remain unchanged.

Representative active streaming run; these key populations remain constant in
all ten active trials:

| Population | Actual evidence |
|---|---:|
| CU memory requests and matched logical completions |319488 each;0 replay/duplicate/lost completions |
| L2 misses / vector misses used for learning |518 /132 |
| Genuine Tier-1 visibility faults/prediction requests |50 (65 in controls) |
| Original predictions with known modeled access estimates |33 (48 in shadow, which retains the faults) |
| Future candidate instances |128; initiating pages50 kept distinct |
| Estimator admitted observations / threshold samples |5868 /1455; threshold4, residuals/saturation explicitly accounted |
| Causal owner estimate reports |22029; not hardware interrupts |
| PPC evaluations / proposals / confirmations |178 /26 /26 |
| PPC unknown deferrals |80:17 requester unknown,63 source unknown |
| PPC already-local NoOps |72 |
| Physical map requests issued/admitted/completed |26/26/26;0 failed,0 pending |
| New proactive mapping service starts/completions |16 |
| Speculative completed map requests |17:16 new services plus1 already-Ready redundant request |
| Initiating-page requests joined with demand service |9; not future prefetches |
| New prefetched pages later accessed / timely |15 /15;1 unused new prefetch |
| Actual page migrations / PMC pulls / copied bytes |0 /0 /0 |

Completed-prefetch accuracy for this small population is **15/16=93.75%**:
the denominator is actual new proactive services, not188/128 candidate counts,
not all26 request completions and not the redundant already-Ready history map.
That redundant request is reported, not hidden. It reveals that PPC's mapping
ledger does not yet consume every demand-created Ready state. All15 used new
prefetches complete before first demand. Unique protected remote first-demand
opportunities are15/65=23.08% of the visibility-control fault population;
this is a scoped first-visibility-fault measure, not full memory-access coverage.

The16 new proactive services each take32ns. Across all26 map requests, native
service includes0ns for already-Ready, about31ns for demand joins and32ns for
new service. Issue→PPC confirmation ranges3–35ns (median35); queue→confirmation
ranges35–143ns (median71), reflecting the real serial executor queue. No
constant delay was inserted. Native completion and later ACK/confirmation are
recorded separately. Source ownership/frame and data remain unchanged.

Demand RDMA remains4352 transactions /278528 payload bytes in every streaming
mode. The observed RDMA port sends8704 packets /348160 modeled TrafficBytes;
this is not all DMA/control/header wire traffic. Mapping adds52 real control
messages (26 request/ACK pairs), whose serialized header bytes are unmodeled in
the existing direct control link. No migration traffic or full migration cost
is inferred. Fifteen demand visibility services are avoided, consistent with
15×32=480ns median improvement over visibility-only.

## Reproducible timing and negative controls

Authoritative cohort: `results/libra/p08q/validated/`,90 fresh processes:
5 trials ×6 modes for the pilot,10 trials ×6 modes for streaming. Commands,
configurations, exact binary SHA, raw CSV and every individual time are retained.
No outlier or negative result was removed. Only trial1 in each mode writes full
representative traces/request ledgers; every trial retains configuration,
assertions, metrics, original policy/action audit and output hashes.

Streaming primary times (ns, trial order1–10):

| Mode | All raw times | Median | Range | Population SD |
|---|---|---:|---|---:|
| OFF |1404801,1404801,1404801,1404801,1404801,1404873,1404801,1404903,1404801,1404903|1404801|1404801–1404903|42.87|
| Visibility-only |1406899,1407023,1406655,1406899,1406655,1406899,1406899,1406899,1406899,1406899|1406899|1406655–1407023|110.09|
| Modeled-count shadow |1406899,1406899,1407023,1406899,1406655,1406655,1406899,1406899,1406697,1406655|1406899|1406655–1407023|130.07|
| Active PTE |1406279,1406419,1406419,1406419,1406217,1406175,1406419,1406419,1406175,1406473|1406419|1406175–1406473|110.53|
| Counter disabled |1406947,1406949,1406697,1406949,1406899,1406899,1406697,1407023,1406899,1406899|1406899|1406697–1407023|101.26|
| Prediction disabled |1406899,1406899,1407023,1406655,1406815,1406899,1406697,1406697,1406953,1406873|1406886|1406655–1407023|115.55|

Median-time ratio `T_OFF/T_active=0.99884956`: active is about**0.115% slower**
than stock OFF. `T_visibility/T_active=1.00034129`: about**0.0341% faster**
under the matched visibility architecture. All ten paired active runs are
faster than visibility/shadow and slower than OFF. Paired median OFF/active
ratio0.99890291 differs from ratio-of-medians; both and all individual ratios
are in `timing-summary.json`. This is evidence of actual PTE-action benefit
within the visibility model, not net improvement over the original stock
machine. CPU/report/interrupt transport overhead is omitted, so the small gain
does not establish paper-level or complete timed LIBRA performance.

Shadow learns/counts and proposes26 maps but physically executes0; its pending
logical proposals are not fake confirmations. Counter-disabled acquires0
samples/proposals. Prediction-disabled keeps the1455 samples but emits0
predictions/proposals. Both controls retain65 real demand faults,4352 RDMA and
correct identical work. Their times confirm that visibility-only changes must
not be attributed to LIBRA prediction. No migration/combined comparison is
invented: stationary B1 pages cannot move, and unified pages lack this supported
visibility/count path. Those native modes are **BLOCKED**, not passing results.

The original4096 pilot stays negative:287 causal samples arrive, but all five
fault-trigger predictions have null requester estimates at their own time;
9 deferrals,0 proposals/actions. Active times26292,26271,26271,26296,26293ns
(median26292); OFF26297,26346,26342,26346,26345 (median26345);
visibility26291,26284,26281,26292,26284 (median26284). The no-action differences
are control variability, not prefetch benefit. All remaining pilot mode times
and raw kernel/total intervals are retained in the same CSV/summary.

## Identity, replay, regressions and integrity

`analyze-validated.py` checks all90 runs and all saved representative records:
native event/order/source/PID/VPN/lifetime, exact completed-hit source for each
MMAT sample, real owner-report or prior original-prediction provenance for each
source estimate, equality of the entire original handoff/Decision at the
executor, current physical ACK/frame identity and actual later demand times.
Zero synthetic triggers. The original parser and streaming interfaces are reused.

Exact same-stream shadow replay independently reuses the original parser/MMP/
counter/estimator/PPC with only the captured cold stationary native snapshots.
Counter state, estimator, PPC, stream summary and **entire pipeline JSONL audit
digest** match. No physical outcomes are synthesized for this shadow check.

Both complete Go suites pass separately: Akita28 tested packages, MGPUSim31.
Final25-group regression command manifest has22 successful groups and3 retained
expected FAIL/BLOCKED lifecycle tests. New focused counter/parser/source-owner
tests, Figure8 and maintenance regressions pass repeated race diagnostics;
real P8 physical tests repeat five times including the modeled-count controlled
mapping test. Full suites preserve MMU/TLB/allocator/buddy/PID/epochs/replay/shadow.
Original FIR verification passes five times each: GPU2 workload ns
12524,12559,12559,12523,12559; GPU4 ns15460,15463,15462,15461,15458.
All verification/total times remain raw. Source retention/pinning/incomplete
copy tests remain genuinely BLOCKED, not skipped or relabeled PASS.

Development failures are retained: a long-monitor distance/lifetime bug has its
failing-first test and repaired repetitions; an early report decoder incorrectly
tried to reconstruct live Port interfaces from JSON, so that capture remains
INCOMPLETE and excluded. Scalar receipt decoding fixed only report code.

The preliminary `paired/` cohort is **excluded from pooled conclusions** because
two task scripts initially reused a temporary executable filename. It can mix
pre-owner-report and repaired executables. Its raw runs remain intact and marked
`COHORT_SUPERSEDED.json`. Final `validated/` was built last and its executable
hash is unchanged and byte-identical to an independent current-source rebuild.
Reproduction scripts now isolate/check executable paths. No final source changed
during authoritative measurements. This correction did not change parameters
or remove unfavorable final measurements.

## Commands, artifacts and stop

From repository root, use **new** output paths when reproducing:

```bash
python3 results/libra/p08q/run-final-workload.py --out results/libra/p08q/new-validation
python3 results/libra/p08q/analyze-validated.py results/libra/p08q/new-validation
python3 scripts/libra-phase8.py --out results/libra/p08q/new-regressions --final --lifecycle
python3 scripts/libra-phase8-analyze.py results/libra/p08q/new-regressions
```

From `mgpusim/`, exact representative shadow verification:

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ../results/libra/p08q/replay-shadow.go ../results/libra/p08q/validated/stream-count-shadow-1
```

Raw command manifests include cwd/environment/exit status. Compact storage and
restoration are documented in `results/libra/p08q/README.md`; lossless gzip
indexes retain original byte checksums. The source inventory is in
`source-freeze.json`/`files-changed.json`, final results in `final-verification.json`.
No old phase evidence, dependencies, scheduling, GPU timing or memory policies
were altered. Counter/tracing/action features remain default OFF.

**Single next task:** model and validate timed counter/owner-report delivery and
coordinator overhead using the existing control path, then repeat this exact
visibility/active comparison. The measured gain is only480ns; omitted costs
must be bounded before stronger performance claims. One-shot data migration
still requires a separately approved unified visibility/count integration;
source retirement, unpinning/repeated movement and recovery remain blocked.
Do not begin Phase9 or paper evaluation from this Tier-1 result.
