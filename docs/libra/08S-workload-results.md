# P8S — fixed workload results and performance gate

**8S VISIBILITY PASS — bounded one-shot epoch-aware visibility validated.**
**8S REAL MIGRATION PERFORMANCE: NO ONLINE MIGRATION.**
There is still no net LIBRA speedup over stock MGPUSim, no physical workload
data prefetch, and no basis for a full Phase9/paper evaluation. Source retention,
pinning and fail-stop remain essential. Historical P3/P7C/full P8 stay PARTIAL.

Reviewed P8R checkpoint/current HEAD on `LIBRA`:
`63e23a5f75801981c196e1cfd40dba1ef52457cc`. P8S is uncommitted.
See [unified contract, code inventory and A–L validation](08S-unified-visibility.md)
and the predeclared [metric contract](08S-metrics-contract.md).

## Work and controls

The primary experiment retains the P8Q/P8R FIR source,65536 input floats,16 taps,
1024-float tiles,64 launches per GPU (128 total), GPU1 thenGPU2, and original
alternating input placement. Each mode performs the same131072 useful output
floats; both GPU outputs match the independent CPU reference and identical
hashes. All453 initial native page bindings agree across18 fresh processes.
Each completes319488 logical CU requests exactly once with zero replay attempts
and no unfinished request. There are no synthetic triggers in these runs.

The complete measured ROI starts at simulation zero and ends after both GPU
outputs have been copied back. Initialization48491ns, launch gaps, all kernels,
control work and final output delivery are included. The first-to-last kernel
span is also retained separately in `analysis/timings.json`; subtracting that
span from the full ROI gives52699ns in every run. No shortened ROI is used to
claim improvement. Host wall time and each exact command remain in
`workload-final/commands.json`.

Three independent trials per mode, rotating mode order, were fixed before
measurement. The unchanged costs are remote370ns/migration4648ns, threshold4,
no scheduled maintenance. The existing service latency is32 MMU cycles.
`-epoch-visibility` explicitly enables the new capability, but does not convert
regular allocations into unified allocations. These original streaming pages
remain stationary; that guard remains an independent native eligibility
constraint even if a future PPC proposal were profitable. No silent placement,
page type, cache, network, DRAM, scheduler or dependency change occurred.

`count-migrate` masks execution of original mapping decisions; it does not make
PPC choose migration. Its26 withheld map proposals remain pending in the original
ledger. This is a diagnostic migration-only control, not a second policy or an
unrestricted migration baseline. `count-combined` executes both supported
actions, but the actual unchanged PPC chooses only mappings. Shadow executes
none. All modes use the same MMP/estimator/MMAT/PPC and actual native executor.

## Every raw simulated workload time

Positive gain means control time minus mode time; negative is a slowdown.

| Mode | Raw ns, trials1–3 | Median ns | Gain vs stock ns | Gain vs visibility ns |
|---|---|---:|---:|---:|
| off | 1404569, 1404801, 1404801 | 1404801 | 0 | 1990 |
| visibility | 1406949, 1406791, 1406759 | 1406791 | -1990 | 0 |
| count-shadow | 1406655, 1406899, 1407023 | 1406899 | -2098 | -108 |
| count-pte | 1406419, 1406419, 1406469 | 1406419 | -1618 | 372 |
| count-migrate | 1406899, 1406899, 1406899 | 1406899 | -2098 | -108 |
| count-combined | 1406419, 1406419, 1406217 | 1406419 | -1618 | 372 |

Active PTE/combined are1618ns slower than stock median, approximately0.1152%
longer runtime (`stock/active=0.99884956`). Their372ns visibility-relative median
gain (about0.02645%) is **not** a stock speedup. The preceding P8Q/P8R480ns gain
and1618ns stock deficit remain preserved historical measurements; this new
cohort's visibility median differs. Raw spreads and population standard
deviations are retained, including negative results. With three trials, no
statistical generalization or confidence interval is claimed. Every active time
is above every stock time in this cohort.

Counts, functional state and traffic are invariant where expected despite known
same-time event-order variation. Shadow timing also varies without physical
actions, so its timing difference is not an optimization. Exact historical
causes remain unproven; no event order or timing parameter was changed.

## Original policy and physical operations

Each PTE/combined run observes50 real Tier-1 visibility faults,132 vector L2
learning misses (518 total L2 misses incl scalar/instruction),33 predictions
with known modeled estimates,178 PPC entry evaluations,26 map proposals,72 NoOps
and80 unknown deferrals. All26 are actually issued/admitted/completed and
confirmed from native ACKs; zero rejected/duplicate completions. Of26 maps,16
are new proactive services,9 join demand-created work, and1 finds an already
Ready mapping. That last redundant request remains visible; no second mapping
ledger was introduced. Full captures have857008 correctly attributed events,
complete and untruncated. Counter provenance remains modeled completed local
L1-hit representatives, not NVIDIA counter interrupts.1455 threshold samples,
22029 owner-estimate reports,5868 monitored increments and zero retired leases
occur in this stationary workload.

Every mode has4352 actual demand RDMA transactions,278528 RDMA payload bytes,
8704 observed data-network packets/348160 bytes. Native PMC page-copy bytes,
migration proposals, admissions and completions are all **zero**. No remote data
traffic was removed. Native action/control message headers and CPU reporting/
processing are still incompletely timed/accounted: those network figures refer
to the existing observed data path, not total system control traffic.

The26 mapping native admitted-to-completed intervals sum791ns, and original
queued-to-confirmed intervals sum1850ns in the representative combined run.
These intervals overlap computation/demand work and are **not additive GPU
critical-path overhead**. Useful mappings have169852–340328ns of completion
lead. Migration overhead is zero for FIR; measured controlled migrations below
are not substituted for application time. The P8R hypothetical control-overhead
sensitivity remains a limitation: additional exposed overhead can erase a few
hundred ns of translation benefit; callbacks are not automatically serialized
CPU interrupts, nor proven free hardware operations.

## Accuracy and coverage have different populations

The fixed finite-workload scoring horizon is all later same-PID/destination data
demands until this full ROI ends. Initiating pages are excluded from candidate
accuracy. False/unused candidates remain in the denominator; no end-of-trace
censoring is used. Future observations score only after capture, never drive
online decisions. Lifetimes use native allocation birth, VPN, PID and target.

| Metric | PTE/combined numerator / denominator | Value |
|---|---|---:|
| Unique future candidate prediction accuracy |33 subsequently demanded /80 unique candidate lifetimes |41.25% |
| Instance future-hit fraction |43 correct future candidates /128 candidate instances |33.59375% |
| Duplicate lifetime instances |48 repeats /128 instances |reported separately, not physical completions |
| New PTE-prefetch accuracy |15 later used /16 genuinely new completed proactive services |93.75% |
| Timely PTE fraction |15 completed before first data demand /16 new services |93.75% |
| Speculative data-prefetch accuracy |0 later used /0 completed speculative data migrations |N/A |
| Timely local-data page coverage |0 made local by earlier speculative migration /65 eligible remote page lifetimes in matched visibility control |0% |
| Timely local-data access coverage |0 /80896 remote-owner data CU demands in that control |0% |

One new PTE service for VPN67 is unused; do not exclude it. Nine demand joins and
one already-Ready response are not new PTE prefetches. A valid remote PTE does
not make data local. Prediction populations differ with physical PTE activity:
shadow/migration-only have188 candidate instances and95 unique candidates,
33 future-used/95=34.7368% unique accuracy and51/188=27.1277% instance future
hits. Removing future demand faults through PTE services changes later trigger
populations; the two denominators must not be silently pooled.

Coverage's counterfactual denominator is measured independently from the matched
visibility-only CU ledger (single native config PID), cross-checked against cold
owner/birth snapshots. Its80896 remote-owner CU demands are distinct from4352
RDMA transactions. With no migrations the local-data numerator is unambiguously
zero; this is not an invented event-by-event match between reordered runs.
No prefetch coverage of physical data or paper accuracy is inferred from VPN
prediction success. `analysis/*-metrics.json` retains full candidate lifetimes,
all98 known comparisons, separate native counters and explicit N/A values.

## Causal diagnostic for VPN35

VPN35 is one of P8R's15 original early-candidate handoff pages. Native PID1,
birth35/version1, ownerGPU1 remains unchanged. The combined capture shows:

- GPU1/CU8 way0's representative monitor is VPN3, generation7/birth3/version1. Its MMAT report saturates at255, with sample proof at80082ns; this is a way estimate, not255 exact accesses to VPN35.
- VPN35's first owner report is412680ns and there are285 reports for that page. GPU1's last demand is416045ns; all reports were causal local completed events.
- At921380ns, actual GPU2/CU8 visibility fault for VPN19 triggers the original MMP. It predicts VPN35 with estimate12 from GPU2's own way0 monitor VPN261, generation41/birth261/version1; the original source proof/cause is retained.
- The original PPC still holds source255. `370*(max(255,12)-255)=0`, below4648ns, so it chooses `map_remote_pte_only / owner_has_highest_demand`. Across all98 known comparisons requester≤owner; no migration proposal exists.
- First GPU2 demand for35 is1091525ns:170145ns candidate lead. No scheduled PPC maintenance/decay event occurs in this pilot. The owner makes zero later demands after the candidate, while requester makes1249, but those are **retrospective** facts never supplied to PPC.

Thus early lead alone is insufficient: historical cumulative/saturated way
evidence and absent scheduled aging differ from future remaining demand. The
paper describes periodic PPC right shifts and recent-use maintenance (Section
IV-C/Fig13), but its exact interval is not specified. The current standalone
maintenance implementation is tested; this pilot does not schedule it. P8S
does not choose an interval, reset255 to zero, borrow counts or change Equation2
to produce migration. `vpn35-causal-timeline.json` preserves learning/misses,
monitor, binding, owner/requester proofs and decision identities.

## Native unified capability versus benchmark selection

Controlled simulator tests demonstrate actual original MMP/PPC-selected unified
migration, including real causal modeled counters (source4/requester28), dirty
4096B transfer,64 unique acknowledgements, source retention, destination pin,
all real barriers and PPC confirmation only after native Finish. Triggers for
those positive-action fixtures are explicitly synthetic diagnostic stimuli.
They are mechanism validation, not native workload performance.

A separate **real1024-float unified-input FIR diagnostic** uses the same final
executable with `-unified -epoch-visibility -mode count-combined`. It verifies
correct computation,4992 exactly completed CU demands, six vector L2 learning
events, two genuine Tier-1 faults (one unified epoch visibility, one stationary),
298 actual monitored local increments/318 owner reports and zero synthetic
triggers. Six PPC entries all defer for unknown requester evidence; zero issued
physical actions,68 RDMA transactions. End-to-end24706ns is an unpaired path
diagnostic, **not a performance comparison**. This confirms real unified kernel
requests now reach the new service and original online pipeline without stock
on-touch migration; it cannot establish migration profitability. Its exact
command, proofs and native classification are separately retained.

## DRAM capacity audit

Stock timing builder retains4GiB/GPU, GPU address offsets `index*4GiB`,12GiB
global backing address space for two GPUs+CPU bookkeeping, and4GiB RDMA/PMC bank
strides. Actual GPUs are1 and2. Runner/allocator/network capacity/layout sources
are unchanged.453 allocated4KiB frames total1855488B: GPU1 has227 frames/929792B,
GPU2 has226/925696B. Final free frames are1048349 and1048350 respectively.
Initial allocated plus final free exactly equals1048576 frames/GPU, confirming
no hidden consumption in the zero-migration primary workload. Utilization is
about0.02165%/0.02155%, far from capacity pressure. No failed allocation, reserve
rejection, eviction or oversubscription occurs. Capacity does not explain the
zero migration proposals. No smaller-capacity sensitivity or size change was
performed. Retained-source capacity loss remains relevant for future migrations,
not a current primary-workload limiter.

## Regression and reproducibility record

`python3 scripts/libra-phase8.py --out results/libra/p08s/final-regressions
--final --lifecycle` completes22 successful groups and preserves3 expected
capability failures. Separate complete commands: `go test -mod=readonly -count=1
./...` in `akita/` and `mgpusim/`, both PASS. Race groups include the full VM
subtree and driver/internal/MCCL. All original MMU/TLB correlation/visibility,
allocator rollback/PID/buddy, B1/P7C, Figure8, duplicate-trigger maintenance,
estimator/PPC, replay, shadow and physical P8/P8Q/P8R assertions remain intact.
New native/PPC/parser cases run five race-enabled repetitions; seven integrated
P8S families run five uncached repetitions plus a race run.

FIR2 workload times12524,12559,12523,12559,12559ns; FIR4
15460,15461,15461,15459,15464ns, all CPU-verified. Full final-copy times are
separate in `fir-regressions.json`. Default-OFF deterministic control remains
2298ns/1716 engine events. Full shadow replay for the actual captured FIR is
byte-identical for the entire pipeline audit and counter/estimator/PPC/stream
statistics; active controlled cases additionally compare original full audit,
MMAT, native bindings and real outcome receipts. No alternate replay was built.

The final runtime binary SHA256 is
`e927087c36e92e420acfc908326099fe3778b2e7d20a7cea8720f28ed3debf35`.
All861 snapshotted Go files match after the18 runs. One additional parser-only
test was added after that build; runtime source was unchanged, and rebuilding
the final executable independently yields the identical SHA256. Source/dependency/
paper/lifecycle-test hashes and command manifests are retained. The analysis
is byte-identical on repetition. Original P2/P2R/P3/P8Q/P8R evidence is preserved.

The earlier `workload/` development cohort retained its own immutable earlier
binary while source was being corrected; its final source-freeze assertion
FAILS. Every raw timing remains retained and excluded from the18-run cohort.
No negative or unvalidated measurement is silently pooled. Development failures
for old parser restrictions, missing PPC cleanup and an invalid paused-CU test
fixture are preserved and explained in the unified contract. Lossless gzip of
new large raw test records is indexed with hashes, not deletion of evidence.

Three preserved lifecycle tests remain genuine FAIL/BLOCKED capabilities:
old physical source references still reach retained storage, a second move
remains pinned, and incomplete copy has no safe recovery. Their sources are
unchanged. No ownership commit or PPC success is invented for incomplete work.

## Recommendation and stop

The demonstrated one-shot moving-visibility correctness interface is now usable
within its explicit restrictions. The next **single research task** should
define and validate a causally justified count-recency/maintenance schedule
against the paper before a separately declared workload experiment: preserve
raw owner/requester proofs, unknown handling and Equation2, fix the schedule
before timing, and include saturation/phase-change negative controls. This is
a proposal, not an aging/tuning change made in P8S. A later migration experiment
must also explicitly choose a matched unified allocation profile; existing
stationary streaming pages must not be silently converted.

Frame retirement, repeated migration, post-control recovery, authentic paper
fault/counter delivery, CPU first-touch, per-GPU GMMUs/L3/108SM/NVLink and
matched timed baselines remain separate blockers. Remote L1 cache reuse remains
unchanged and differs from the paper's uncached-remote assumption. Full Phase9
is not justified. **STOP after P8S for review.**
