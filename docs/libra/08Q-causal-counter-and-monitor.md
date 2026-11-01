# P8Q causal counter and monitor contract

## Pre-code design and opportunity gate

P8P checkpoint: `0da609a` (full SHA in `results/libra/p08q/checkpoint.json`).
Fresh22 successful regression groups,3 preserved blocked lifecycle failures,
full Akita/MGPUSim suites, race groups, FIR2/4 and three real P8P pilots passed.
Only the intended eight P8P source/script/doc files were committed.

Before production edits, original tracing tools executed shared4096-float FIR
and ordinary65536-float partitioned FIR. `opportunity-before-code.json` records
all page-demand times, real faults, per-CU L2 VPN sequences and owner-known local
hits. Shared FIR:18 vector L2 misses,5 real visibility faults; only four future
candidates, of which only VPN17 is later accessed by GPU2 (already local).
Partitioned larger FIR:138 total L2 walks,1 remote transaction and no visibility
feature/fault observations. Its normal placement avoids sustained remote sharing.
The original offline MMP diagnostic is explicitly synthetic-triggered and is
retrospective opportunity evidence only. No future event enters live decisions.

Neither tested workload establishes useful proactive remote mapping opportunity.
An initial second workload was a streaming form of the existing FIR
ISA:16384 floats (64KiB shared input),1024-float page tiles, alternating initial
input-page owners, GPU1 then GPU2, one page-sized reusable output per GPU.
Every tile is copied back and CPU-verified before output reuse. Its16 sequential
page demands are separated by real kernel/copy execution, allowing a32ns mapping
to precede demand. Precomputed boundary history preserves the exact full FIR
function. Baselines use the identical tile launches, initial placement and work.
This is a small Tier-1 streaming diagnostic, not the paper's38MB/GPU FIR.
That diagnostic revealed one first tile per CU under the existing round-robin
dispatcher. A single structural enlargement to65536 floats/64 tiles (256KiB
input) provides four visits to each participating CU without changing scheduling.
Placement, tiling, costs, threshold4 and predictor defaults are unchanged;
`workload-freeze.json` records the choice before comparisons. No parameter
search was performed. The initial16-page negative diagnostic remains preserved.

## Exact observation, identity and state ownership

Add one optional default-OFF P3 CU `demand_complete` observation, emitted only
on actual response retrieval. Existing tracing, scheduling and default records
are unchanged when disabled. The strict parser accepts and correlates this real
event; no artificial hardware interrupt or fake fault is created.

The modeled counter joins a real successful **L1 vector data-TLB hit** with its
original CU request completion. Count one hit representative, once, at that
completion. This conservative population excludes instruction/scalar, PMC/DMA,
L1 misses/MSHR/AT-merged nonrepresentatives, rejected requests and superseded
attempts without a terminal response. It approximates part of the paper's local
TLB-lookup population; it is not an NVIDIA register/interrupt implementation.
Provenance is `tier1_modeled_local_tlb_counter`. Threshold delivery is a host
callback at the actual completion event; separate interrupt/control overhead is
not modeled and must be reported as omitted.

At the hit and completion, inspect the current native page binding. Require
stationary non-unified valid memory, owner=requesting GPU, non-migrating page,
same PID/VPN/allocation birth/mapping version and physical frame. Unknowns do
not count. Per-origin CU/PID/GPU and native lifetime stay on the monitor token,
sample and original MMP candidate evidence. No GPU/CU's count is borrowed.

MMP continues to own ways/strides/counts. Estimator retains only subscriptions
and residuals. The counter owns only bounded hit correlation and lease evidence;
it calls existing estimator/MMAT live-update APIs. It never trains on a hit,
changes LastVPN, predicts, chooses a PPC action or issues physical operations.

If an existing learned way's monitor is remote/unknown/stale, the first later
completed eligible local hit can bind that page to the closest existing way
(same strict512 threshold and tie policy). Binding retires the old token,
accounts discarded residuals and clears unknown count without changing strides.
An eligible local monitor remains selected across long sequential streams.
No arbitrary monitor rotation or future resident-page selection is allowed.
Owner/remap/allocation changes retire evidence before a later trigger; late
samples for retired generations cannot update MMAT. Rebinding rules are a
documented Tier-1 implementation assumption where the paper lacks detail.

Processing order: real P3 record → native-binding/lease validation → real L2
learning/normal monitor acquisition → modeled completed-hit observation when
applicable → estimator threshold drain → existing MMAT update → later genuine
Tier-1 visibility trigger → actual Prediction → original PPC → original executor
→ native service/ACK → PPC outcome. All derived sample stamps are anchored to
the current authentic event. Native faults remain distinct from paper far faults.

PPC still requires both requester and owner evidence and current ownership.
Stationary cold binding snapshots may provide actual ownership/version but never
access counts. The striped streaming workload allows real GPU1 visibility
triggers to place its original predictions/counts in PPC before GPU2 accesses;
missing source estimates continue to defer. No new PPC policy is introduced.

## Validation results

This document recorded the initial design/population before production changes;
the following bounded connection repair was driven by actual first larger-kernel
failure evidence. Final commands and results are recorded in
`results/libra/p08q/validated-regressions/commands.json`,
`final-counter-race.log` and the companion workload report.

## Missing owner-report handoff found during integration

The first64-page native run produced48 original predictions with valid modeled
counts, but164 page decisions deferred for `insufficient_source_estimate`.
Retrospective analysis finds46 candidate instances/31 unique future remote pages
with more than36ns lead; those future events never feed the live model.
The source GPU already completed local accesses to many candidate pages, but
PPC acquired counts only from `SubmitPrediction`. GPU-resident owners need not
fault/predict on their own pages. Fixing monitor selection alone left this
existing component connection incomplete.

The narrow additional handoff is a **Tier-1 modeled owner report**, not a new
predictor or a fabricated fault. On an actual eligible local completed hit:
read that same CU/GPU/PID/way's current existing MMAT estimate and monitor proof;
record it for this actually accessed owner-local page in the existing PPC.
Do not populate counts for unseen predicted pages. The estimate extrapolates
the monitored page's count to its learned way, as MMP does; it is not a measured
future-access count. This reporting channel is an explicit implementation
assumption for GPU-resident Tier-1 initialization, not a claim about NVIDIA UVM
interrupts or the paper's precise report transport.

`PPC.RecordLocalEstimate` validates owner/source/PID, native monitor lifetime,
bounded count, causal order, duplicate/conflicting report IDs and proof time.
It cannot fill another GPU's requester estimate, trigger prediction, decide an
action or change ownership. Equation2 and all unknown-state deferrals remain
unchanged. Original MMP Predictions still reach `SubmitPrediction` untouched.
The PPC Decision retains the specific owner estimate/proof used in the cost
comparison. The executor revalidates both requester and owner monitor lifetimes
before issue. Retirement withdraws dependent PPC estimates/pending proposals;
post-issue uncertainty remains fail-stop, never speculative recovery.

Two scoped observation bugs were also corrected: acquired native lifetime must
survive later `Ensure` calls, and a valid retained monitor must keep counting
after its way's sequential LastVPN advances beyond512. The latter has a saved
failing-first test (`long-monitor-before.log`); all original long-stream,
Figure8 and duplicate-trigger-maintenance behavior remains required.

## Implementation inventory and bounds

| File under `mgpusim/` | Purpose |
|---|---|
| `research/libra/trace/{collector,schema}.go` | Optional CU response-retrieval record, strict correlation/duplicate validation. Additive `demand_complete` type in existing v1/v3 envelope; absent unless explicitly enabled. No fake threshold or far-fault records. |
| `research/libra/mmp/{mmat,monitor}.go` | Read-only existing-way/count access; explicitly labeled modeled evidence and optional native allocation/mapping fields on original monitor token. Same original prediction algorithm. |
| `research/libra/estimator/estimator.go` | Preserve acquired lifetime across Ensure, explicit monitor retirement/residual accounting, strict CU/native-lifetime routing for new population. Existing P5 proxy fanout remains unchanged. |
| `research/libra/pipeline/localcounter.go` | Bounded hit→completion join, current locality/lifetime validation, resident rebind/retention, original estimator/MMAT update and owner-report handoff. No duplicate prediction/counter-estimation algorithm. |
| `research/libra/pipeline/nativebinding.go` | Explicit actual cold ownership/lifetime snapshots for valid future operation admission; no supplied counts, and no overwriting a live different lifetime. |
| `research/libra/ppc/{coordinator,types,lifecycle}.go` | Validate causal owner reports, retain the exact owner proof used by Equation2, withdraw retired proof-dependent state. Existing decisions/profit test/unknown handling remain authoritative. |
| `research/libra/active/executor.go` | Recheck requester and source monitor leases before issue. Metadata origin-ledger ceiling increases from100k to1M; this pilot explicitly bounds it at750k. Physical action ceiling remains256 (pilot128), one in flight, no unrestricted migration. |
| `samples/libra-performance/main.go` | Original pilot plus fixed streaming workload, modeled-counter/ablation options, actual request-completion accounting, physical completion/first-demand metrics. No default benchmark behavior change. |

The streaming capture is bounded at1M records/3M ancestry links,200k completed
vector requests in the counter,512 stationary registrations and750k executor
origin identities. These are finite metadata limits, not changes to GPU memory,
network/DRAM timing, page size, lookup/replacement policy or simulation scheduler.
Source data frames remain retained and permanent pinning remains unchanged.

No counting is performed on instruction/scalar accesses, MMU copy traffic,
unified/migrating pages, unknown bindings, failed hits without a response,
superseded IDs or predictions. L1 misses/merges are intentionally undercounted
by this first model. Counting occurs on the successful representative's CU
completion rather than the earlier lookup. Pending uncompleted joins remain
bounded and cannot produce an estimate. The tested active workloads use only
stationary registered pages. Moving/unified counter service is not implemented.

## Focused correctness matrix

| Scenario | Explicit test/evidence | Result |
|---|---|---|
| Remote first→unknown; later local→fresh monitor, learning intact | `TestP8QRemoteFirstLocalRebindThresholdAndRetention` |PASS |
| Exact threshold4, residual3, second report, stable local monitor | Same test; estimator accounting and native token assertions |PASS |
| L2/miss/merged-only/instruction/incomplete attempt excluded | `TestP8QCounterExclusionsAndLifetimeReuse` plus actual P3 population reconciliation |PASS |
| Native allocation reuse/owner change/stale sample | Same test: old generation cannot update, new birth/token distinct |PASS |
| GPU/CU/PID separation; count before versus after trigger | `TestP8QCounterSourceIsolationAndCausalTrigger` |PASS |
| Long sequential stream retains and continues counting old monitor | `TestP8QLongResidentMonitorContinuesCounting`; failing-first log then five race repetitions |PASS |
| Owner report separate from requester, no trigger, idempotent retry/conflicting/future/unseen rejected | `TestP8QOwnerReportRemainsSeparateAndCausal` |PASS |
| Disabled/invalid counter | `TestP8QCounterDisabledAndMalformed` |PASS |
| Strict response identity and duplicate completion | `TestP8QStrictCUCompletion` |PASS |
| Actual MMAT count→original Prediction/PPC→native map→later bytes | `TestP8QModeledCounterOriginalPPCPhysicalMap`, actual CU/TLB/MMU path with explicitly synthetic test trigger |PASS; controlled wiring evidence |
| Actual ISA→modeled count→real visibility fault→original Prediction/PPC→physical completion→later ISA demand | Final streaming workload and full causal audit |PASS; Tier-1 modeled evidence |
| Unknown source/requester, no counter, no prediction | Original pilot and counter/prediction-disabled matched runs; all deferrals preserved |PASS |
| Exact live/offline same-stream counter/policy audit | Existing parser/MMP/pipeline reused by task-specific shadow replay; entire JSONL audit digest identical |PASS |
| Existing Figure8/maintenance/MMU/TLB/allocator/epochs/replay/shadow/physical/race/FIR | Both complete suites, five P8 repeats, original FIR2/4 and focused races |PASS |

The controlled wiring test uses real lookups/completions/count updates/native
service but an explicit synthetic trigger. It is not part of native performance
statistics. The actual streaming experiment has zero synthetic triggers.

Threshold-report transport, MMAT logic and CPU coordinator evaluation remain
untimed host callbacks. Their omitted latency/bandwidth/energy are assumptions,
not proven zero overhead. The existing PageAction control link counts real
messages but does not model serialized header bytes. Paper-equivalent faults,
NVIDIA interrupts, per-GPU GMMUs and an L3 TLB remain unavailable; P3 stays
historically PARTIAL. Reclamation, repeated migration and post-control recovery
remain explicitly blocked by the three unchanged failing capability tests.
