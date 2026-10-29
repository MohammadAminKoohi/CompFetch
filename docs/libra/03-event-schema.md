# Phase 3 — authentic Tier-1 memory and translation tracing

**Gate: P3 PARTIAL — Trace collection works; far-fault trigger unavailable.**
The far-fault subgate is **BLOCKED — Authentic far-fault trigger unavailable**.
Authentic CU attribution, actual L1/L2 events, bounded streaming, strict parsing,
count reconciliation, representative traces and regressions pass. This does not
satisfy the roadmap's full P3 gate or authorize Phase 4.

Branch: **LIBRA**. Commit: `b3687632a033ed1e823cc1adde022b6e6600c930`, unchanged.
The user approved Phase 3 only. The uncommitted Phase 2R repairs were verified
against their recorded source hashes before editing. Initial full status, diff,
stashes, dependency/source hashes and prior-evidence hashes are in
[initial.json](../../results/libra/p03/initial.json). Existing Go 1.22.2,
MGPUSim v3 and sibling Akita v3.0.0-alpha.31 are retained. No dependency, branch,
architecture, allocation/migration policy or scheduler change was made.

**Final evidence is `results/libra/p03/validated-metadata/`**, plus top-level analysis,
bounded-output and preservation checks. Earlier `development/`, `validation/`,
`validation-final/` and `validated/` are retained earlier cohorts; they are not the final
validated traces. [analysis.json](../../results/libra/p03/analysis.json) identifies
all final measurements. Original P2/P2R evidence and original test assertions
remain preserved. No commit, GRIT merge, predictor, MMAT, PPC or prefetching.

## A. Actual path and observation points

The vector path is CU → vector ROB → address translator → L1V TLB → GPU L2 TLB
→ shared MMU/page table; translated data uses L1V cache → local L2/DRAM or
RDMA → owner GPU L2/DRAM. Scalar CUs share a shader-array ROB/translator/L1S
cache/TLB. Instruction fetch uses a shared virtual L1I cache **before** its
translator/TLB. Therefore instruction demand counts need not equal translated
instruction counts. There is no L3. L2 is the **Tier-1 last-level proxy**, not
the paper's L3/GPC/TPC organization.

| Point | Actual source/function | Observation semantics |
| --- | --- | --- |
| Vector generation | `mgpusim/timing/cu/defaultcoalescer.go`, `generateReadReqs/generateWriteReqs`; `vectormemoryunit.go`, `executeFlatLoad/executeFlatStore/sendRequest` | Actual successfully sent coalesced CU requests, not individual ISA lanes |
| Scalar and instruction origins | `scalarunit.go:executeSMEMLoad`; `scheduler.go:DoFetch` | Actual CU `ToScalarMem` / `ToInstMem` source ports |
| Source registration | `mgpusim/research/libra/trace/collector.go:Attach` | Explicit mapping of actual builder GPU/CU component objects and their three ports |
| ROB cloning | `mgpusim/timing/rob/rob.go:topDown`, `duplicateReadReq/duplicateWriteReq` | Native TraceReqReceive/TraceReqInitiate parent IDs link cloned request to original |
| Address translation | `akita/mem/vm/addresstranslator/addresstranslator.go:translate/parseTranslation` | Native parent IDs link virtual request, translation request and physical request |
| TLB hit | `akita/mem/vm/tlb/tlb.go:handleTranslationHit` | Native `hit` step after successful response; stalls do not inflate counts |
| TLB miss | `handleTranslationMiss/fetchBottom` | New read-only hook after successful bottom admission; records exact incoming and downstream IDs |
| MSHR merge | `processTLBMSHRHit` | New read-only hook records original request and the existing bottom request shared by that population |
| MMU walk admission | `mmu.go:parseFromTop/startWalking`; Top port retrieval | A real admitted shared-MMU walk; not a far fault |
| Mapping response | MMU Top successful send | Actual TranslationRsp, owner and PA; local or remote mapping classified from observed owner/requester |
| Migration decision | `mmu.go:addTransactionToMigrationQueue` | Successful new stock migration-trigger admission, excluding waiters on an existing move |
| Migration start | `sendMigrationToDriver` | Successful MMU→driver send; stock drain/flush/copy protocol starts |
| Migration completion | `processMigrationReturn` | Driver/PMC copy complete, final page flags published; this precedes all possible source/RDMA restart ACKs |
| Remote transaction | `mgpusim/timing/rdma/comp.go:traceInsideOutStart` | Actual outgoing demand RDMA request; PMC copying is a separate path |

Existing tracing infrastructure is `akita/tracing/api.go` and `tracehook.go`.
New typed synchronous hooks are declared in
[observation.go](../../akita/mem/vm/observation.go). They neither schedule work
nor mutate requests. Their callers are guarded by `NumHooks()>0`.
All new collection is default-off via `Config.Enabled` / CLI `-trace=false`.

## B. Authentic CU attribution and merging

Message definitions (`akita/mem/vm/protocol.go`) carry GPU/PID/VA but no source
CU. TLB cloning changes source ports, and ROB cloning drops generic Info.
Instead of changing those protocols, the collector follows **existing explicit
parent request/task IDs**. A root is registered only on a successful send from
an actual CU vector/scalar/instruction port. Its GPU, CU component name, PID,
virtual address and access kind are copied into immutable host-side ancestry.
No source is inferred from an address, GPU identity alone, partition or timing.

`sm_id` is the builder's stable flattened CU registry index, 0–63; CU name is
also recorded and validated: `GPU[g].SA[sm_id/4].CU[sm_id%4]`. GPU IDs are 1..N;
0 is CPU bookkeeping. The name/registry agreement is mandatory. This is a GCN
CU identifier, not evidence of NVIDIA SM/ISA equivalence.

The native TLB announces a child before its `req_in` parent on one path. The
bounded sidecar resolves those explicit edges lazily. It never guesses a parent
from arrival order or retroactively reorders events. Unknown required ancestry
increments `unattributed`, marks output incomplete, and fails the producer's
completeness check. No message field is modified or propagated by new code.

Two-CU tests check exact source names/indices **and addresses independently known
from the submitted CU ports**. For a shared VPN: two distinct CU demand roots,
two L1 misses, one L2 miss and one L2 merge are recorded. Miss and merge retain
their distinct incoming/root IDs and share the same actual downstream request
ID. No extra downstream miss/walk is invented for the second CU.

Cache coalescing and instruction-cache sharing can combine callers. Remote RDMA
records name the actual native tracing tree's representative request and carry
classification `demand_rdma_transaction_representative`. They do not enumerate
all coalesced contributors or claim one remote transaction per CU instruction.
CU replay is a new successful send with a new real request ID; these are attempt
records, not a fabricated logical-retirement count. P2R independently checks
native replay completion.

## C. Event definitions and far-fault limitation

Supported emitted types:

- `demand_access`: successful CU send, after native lane coalescing; includes
  access_path `vector`, `scalar`, or `instruction`.
- `tlb_hit`: accepted native hit; `tlb_miss`: accepted miss issuing one bottom
  request; `tlb_merge`: accepted request joining an existing MSHR. Record L1/L2.
  Only `tlb_miss` at **L2** is a last-level miss.
- `page_walk`: MMU admits a TranslationReq; `pte_map`: MMU sends its actual
  TranslationRsp. This is a demand mapping response/TLB-fill path, not proactive
  PTE prefetch or a new per-GPU page-table installation.
- `remote_access`: native outgoing demand RDMA transaction, distinct from PMC.
- `migration_trigger`, `migration_start`, `migration_complete`: the observed
  stock unified-page decision/protocol boundaries above.

The shared page table already maps allocated pages globally. A non-unified
remote page returns an owner-preserving mapping. A unified, unpinned page owned
by another GPU triggers stock migration. A pinned remote page remains remote.
An absent global PTE panics (`finalizePageWalk`); there is no modeled per-GPU
missing-PTE/far-fault service or CPU first-touch endpoint.

Thus **no genuine paper-equivalent far-fault observation point exists** in the
validated path. Migration events explicitly say
`stock_unified_on_demand_not_paper_far_fault`. The schema rejects `far_fault`
records in this version instead of accepting fabricated triggers. Genuine
far-fault counts are **null/unavailable**, not measured zero. Neither ordinary
L2 misses nor remote mappings are labeled far faults. `prefetch_issue` and
`prefetch_complete` are also unsupported: no prefetch operation exists.

Controlled remote and migration cases both have one actual L2 miss/walk. Remote
has two RDMA transactions and zero migrations; migration has one decision/start/
completion, correct GPU 1→2 contents/owner and zero demand RDMA for those reads.
Ordering is walk → trigger → start → copy-ack/final-state completion → mapping
response. Raw records and P2R write-ACK tests verify the real protocol boundaries.

## D. Version 1 JSONL schema

Implementation: [schema.go](../../mgpusim/research/libra/trace/schema.go).
One UTF-8 JSON object per line, including final newline. Every field below is
present; unavailable optional observations are explicit JSON `null`.

| Field | Meaning / units |
| --- | --- |
| schema_version | Integer 1 |
| event_id | Trace-local monotonically consecutive integer, starting at 1; observed order |
| sim_time_s | Finite nonnegative simulated seconds, not wall time |
| gpu_id / sm_id / cu_name | Actual source registry identity; GPU≥1, CU 0–63 and matching name |
| process_id | Actual PID from originating virtual request, positive |
| request_id | Actual request observed at this level |
| root_request_id | Actual originating CU-send request ID |
| related_request_id | Actual downstream request for miss/merge; initiating MMU translation ID for migration correlation; otherwise null |
| virtual_address / vpn | Byte VA and `floor(VA/4096)`; translation/migration records page aligned; demand preserves original byte VA |
| page_bytes | 4096, checked against actual driver page size; other sizes rejected in this scoped version |
| event_type / classification | Observed operation and explicit semantic label; not a predictor decision |
| source_tlb_level | L1/L2 for TLB records, otherwise null |
| page_owner_before / page_owner_after | Observed snapshot owner at that point; not guessed from address; absent observations null |
| is_write | Known originating write/read kind, including false for instruction fetch |
| physical_address | Actual mapping base or RDMA physical address when directly observed; otherwise null |
| access_path / component | Origin vector/scalar/instruction path and actual observation component/port |

Stock `PageMigrationReqToDriver` has no generated request ID. The existing
initiating **translation ID** is therefore the migration start/completion token;
no simulator ID is invented or added. Start captures source owner, completion
captures destination owner. Missing counterpart ownership is null, recoverable
from related records rather than fabricated at the observation point.

## E. Strict parser and bounded collector

`trace.Read` streams input and reports **record numbers**. It rejects unknown
versions/types/fields, duplicate JSON keys, malformed/oversized JSON, absent or
null mandatory fields, invalid CU/name/port/path identities, wrong page size/VPN,
misalignment, invalid timestamps, duplicate/missing/reordered event IDs and
truncated final lines. Empty trace is valid but not proof of workload coverage.
It preserves same-time record order.

Protocol checks require a consistent earlier demand root, miss/merge downstream
correlation, a miss before a walk, a matching walk before mapping, and matching
migration start/completion with PID/VPN/root agreement. End-of-file with an
outstanding migration is incomplete. Root/transaction tables have explicit
one-million-entry bounds; pending migrations are bounded to 4096. These limits
fail loudly rather than silently forgetting correlation. JSONL line limit is
64 KiB. Analysis scripts consume only traces already checked by the Go parser.

Tests include valid/empty input, optional nulls, malformed/missing fields,
GPU/CU/name mismatch, unknown type/version, negative/non-numeric times, VPN/page
errors, duplicate IDs/keys, positive decreasing time, invalid migration order,
truncation/no newline, record/link bounds, disabled attachment and disk errors.
The independent CLI is `mgpusim/cmd/libra-trace-check`.

`Attach` installs no hooks and returns nil immediately when disabled. Enabled
collection supports the serial engine and streams JSONL synchronously without
scheduling simulation work. It stores a bounded ancestry sidecar, not the output
records. `MaxRecords` bounds recorded events; `MaxLinks` bounds all ancestry
nodes/edges. Metadata has exact recorded and observed counts, truncation reason,
unattributed count and completeness. If ancestry capacity is exceeded, observation
stops and later counts are not asserted complete. Collector failures are never
converted into successful complete traces.

Completeness is a **JSONL plus run.json contract**, not inferred from a parseable
prefix. An intentional FIR max-records=1 run recorded exactly one of 4261 observed
events, `truncated=true`, `complete=false`, reason `record limit`, no unattributed
events. Producer exits 2 (go run exits 1); evidence is
`bounded-record-limit-final/` and its log. A missing manifest is not a complete
trace. A prefix ending during migration also fails strict protocol validation.
The wrapper saves its manifest, including a validation-error string, before
exiting nonzero for an invalid/incomplete prefix. A separate max-links=1 run
also reports incomplete output with exactly one ancestry entry and one recorded
event (`bounded-link-limit-final/`); later counts are explicitly incomplete.

## F. Independent counter reconciliation

`tracing_test.go:p3Run` attaches separate counters to native successful CU/RDMA
sends, MMU port retrieval/send, and native TLB task steps. The collector uses
its own ancestry/encoding and the new miss/merge hooks. Counts below agree with
both independent observations and assertions, in all five final repetitions.
`misses` includes L1+L2; LL is L2 only; trigger count equals start in these
one-page fixtures. All genuine far faults remain unavailable.

| Fixture | Demands | L1+L2 misses | Hits | Merges | LL misses / walks / maps | RDMA | Migrations | Recorded |
| --- | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: |
| local | 1 | 2 | 0 | 0 | 1 / 1 / 1 | 0 | 0 | 5 |
| cached second line | 2 | 2 | 1 | 0 | 1 / 1 / 1 | 0 | 0 | 7 |
| second CU, L2 hit | 2 | 3 | 1 | 0 | 1 / 1 / 1 | 0 | 0 | 8 |
| two CUs, separate pages | 2 | 4 | 0 | 0 | 2 / 2 / 2 | 0 | 0 | 10 |
| one CU, multiple pages | 2 | 4 | 0 | 0 | 2 / 2 / 2 | 0 | 0 | 10 |
| two CUs, simultaneous shared page | 2 | 3 | 0 | 1 | 1 / 1 / 1 | 0 | 0 | 8 |
| remote, owner preserved | 2 | 2 | 1 | 0 | 1 / 1 / 1 | 2 | 0 | 9 |
| single migration | 2 | 2 | 1 | 0 | 1 / 1 / 1 | 0 | 1 | 10 |
| access after source invalidation | 3 | 6 | 0 | 0 | 3 / 3 / 3 | 1 | 1 | 19 |

Every controlled trace has zero unexplained missing/duplicate events. Counts
need not equal demand instructions: coalescing, instruction-cache hits, TLB hits
and MSHR merging alter the populations. Independent memory correctness/completion
checks remain in the original Phase 2 harness.

## G. Representative real benchmark traces

All are actual existing kernels with their original CPU verifiers. Trace ROI
covers CU activity across workload setup/execution and verification; reported
workload end includes setup/copies and is not kernel-only performance.
No benchmark policy or kernel was changed. Every final trace is complete,
strict-parser valid, with zero unattributed events and no prefetches.

| Trace directory under `validated-metadata/` | Input / GPUs | Events | CUs | L2 misses | Workload ns |
| --- | --- | ---: | ---: | ---: | ---: |
| fir-1-on | length 1024 / GPUs 1,2 | 4261 | 4 | 13 | 12524 |
| fir-2-on | same | 4261 | 4 | 13 | 12535 |
| fir-3-on | same | 4261 | 4 | 13 | 12559 |
| fir-4-on | same | 4261 | 4 | 13 | 12524 |
| fir-5-on | same | 4261 | 4 | 13 | 12559 |
| transpose-on | width 128 / GPUs 1,2 | 5144 | 4 | 54 | 18984 |
| bfs-on | explicit 1024-node directed graph / GPU 1 | 86523 | 11 | 40 | 308975 |

FIR: 2496 CU demands, 30 total TLB misses, 13 walks/maps and 66 RDMA demands
in each run. Hit counts are **1459,1456,1459,1459,1457**; merge counts are
**184,187,184,184,186**. The hit/merge split is timing-sensitive, despite stable
total records and L2-miss populations. Transpose: 2304 demands, 124 misses,
1478 hits, 604 merges,
54 walks/maps, 526 RDMA demands. BFS: 67181 demands, 132 misses, 18588 hits,
542 merges and 40 walks/maps, no RDMA. BFS only supports one GPU; repeated
kernel launches distribute work across eleven actual CU components. Initial
128-node pilots preceded the final 1024-node graph for greater page diversity.

Every directory includes `trace.jsonl`, `run.json`, `analysis.json` and compressed
engine-event order. A compact [summary table](../../results/libra/p03/benchmark-summary.csv)
is saved alongside the full analysis. `commands.json` records exact flags, environment and exit
codes. The reproducible graph is `validated-metadata/bfs-1024.txt`: directed edges from
node i to unique sorted `{min(i+1,1023), (17*i+3)%1024, (i*i+7)%1024}`. No random
input is used; verifier searches the complete bounded graph.

`libra-trace-analyze.py` uses only trace records for participating GPU/CU counts,
unique VPNs/CU, observed L2 misses, repeated VPNs, descriptive 2 MiB page regions
and signed VPN-stride histograms. It splits vector/scalar/instruction paths.
Genuine far-fault count is null. No future prediction, MMAT or accuracy metric.

Plausibility checks: FIR vector strides are mostly 0 (1290), +1 (19), -1 (15),
as expected for a very small regular footprint. Transpose exposes 18 data VPNs
per participating CU, with +1 (204), -7 (20), ±3/−5 (8 each) and larger jumps
among vector requests. BFS data footprints vary from 6 to 9 VPNs/CU, with a
broader vector stride mix (±1, ±6, ±3, ±5, ±4). These are descriptive observed
request-order statistics, not prefetch accuracy. Large L2 TLB capacity and shared
mapping/merging make last-level miss streams much sparser than all accesses.

## H. Repeatability and behavior preservation

Five final local traces match in counts, source identity, normalized request
correlations, classifications, VPNs, timestamps and observed order. The same
holds for cached, lower-hit, separate-page, multiple-page, shared-page and remote
fixtures in the final cohort. Native request IDs/PIDs are preserved raw; only
cross-process comparison canonicalizes their names by first occurrence.
No trace file is rewritten or sorted for comparison.

Stable traced/untraced microbenchmarks match full data hashes, page state/owner,
memory/migration/RDMA counts, completed-request counts, simulated latency and
engine-event count. Examples: local end 1566 ns / 887 events; remote end 2298 ns /
1716 events, identical in both modes across five runs. The concurrent separate-page
fixture has known event-count variability: an earlier **off/off** control showed
1052 versus 1048 ticks with identical 2318 ns end/latencies/data/transactions.
The strict count-equality assumption for that nondeterministic fixture was
replaced only after that independent control; stable fixtures retain exact checks.

Migration and post-invalidation pairs retain identical functional state and
transaction/completion counts but can vary in time/tick count with existing
ordering variability. Five final migration off/on ends include 5876–5922 ns;
copy content remains correct. Collector/hook code never calls Schedule, Tick,
Send, Recv or a state-mutating simulator API. The separate native event counter
plus unchanged transaction populations and exact stable-case comparisons establish
no added simulated requests/events; equal-time scheduling variability is retained.

FIR five-run distributions (workload ns):

- tracing off: **12559,12559,12559,12559,12559**; mean 12559, population stddev 0.
- tracing on: **12524,12535,12559,12524,12559**; mean 12540.2, stddev 15.8669.

Host workload wall times were approximately 0.340–0.392 s off and 0.380–0.411 s
on; this host overhead is not simulated latency or a speedup claim. Single
transpose off/on times were 18988/18984 ns; BFS off/on both 308975 ns.
Five samples do not prove equality of performance distributions or causal
attribution of their difference.

FIR demand, L2-miss, walk/map and RDMA counts match across runs; hit/merge
counts differ as listed above. **Each CU's data VPN sequence and
L2 data-miss VPN sequence match exactly** in this cohort. Full global traces
can differ: first timing difference at remote record index 444 in one run, and request
interleaving differences in another. Engine traces diverge as early as 455 ns.
Thus a future per-CU stride learner sees the same sequence in this small FIR
cohort, but cross-CU coordination, time-window sampling and other workloads may
be sensitive. No general determinism guarantee is asserted or manufactured.

Development failures are preserved: initial missing ancestry revealed the native
child-before-parent ordering; deferred explicit-ID resolution fixed it. A Go
1.20 loop capture initially mislabeled source **ports** while CU/path were correct;
the repeatability comparison caught it, a local port capture and schema identity
check fixed it, and all final traces were regenerated under `validated-metadata/`.
Earlier cohorts remain historical, not successful final evidence.

## I. Commands, regressions and reproduction

From repository root, use a fresh results destination:

```bash
python3 scripts/libra-phase3.py --out results/libra/p03-recheck/validated-metadata
# From mgpusim/, intentional incomplete-output check (go run exits 1):
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ./samples/libra-trace -benchmark fir -size 1024 -num-gpus 2 -trace -max-records 1 -out ../results/libra/p03-recheck/bounded-record-limit-final
# Back at repository root:
python3 scripts/libra-phase3-report.py --root results/libra/p03-recheck
```

Real trace example from `mgpusim/` (omit `-trace` for the disabled control):

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ./samples/libra-trace -benchmark transpose -size 128 -num-gpus 2 -trace -engine-events -out <new-output-directory>
go run -mod=readonly ./cmd/libra-trace-check <trace.jsonl>
python3 ../scripts/libra-trace-analyze.py <trace.jsonl> --out <analysis.json>
```

Final `validated-metadata/commands.json` has **31 successful commands**, including five
controlled test runs, parser tests, five FIR on/off pairs, transpose/BFS pairs,
seven strict trace validations, both full module suites and original 2-/4-GPU FIR.
Full suites: separately `go test -mod=readonly -count=1 ./...` in Akita and
MGPUSim, with local toolchain/cache. Akita 28 ok packages; MGPUSim 22 ok packages;
both exit 0, including all P2/P2R reproducers and correlation/rollback tests.
Targeted `go test -mod=readonly -count=1 -race ./research/libra/trace` passes;
this is not a proof of parallel-engine support.

Additional final verbose checks pass: in MGPUSim,
`go test -mod=readonly -count=1 -run '^Test(P2.*|RepairR.*)$' -v ./research/libra ./driver/internal`;
in Akita,
`go test -mod=readonly -count=1 -run '^TestRepairR[12]' -v ./mem/vm/mmu ./mem/vm/tlb`.
Both original reproducers explicitly pass in `final-p2r-integrated.log`.
Exact commands for these checks, race diagnostics and the two deliberate
incomplete-output runs are in `supplemental-final-commands.json`.

Original FIR verifiers both pass: 2 GPUs workload 12523 ns, verification 872 ns,
final 13395 ns; 4 GPUs workload 15460 ns, verification 871 ns, final 16331 ns.
These retain the original workload/flags and expected CPU results.

Final verification checks Go formatting, script syntax, all JSON, local links,
branch/HEAD, initial dependency/source/evidence hashes and the bounded-output
manifest. [final-validation.json](../../results/libra/p03/final-validation.json)
and [artifact-manifest.json](../../results/libra/p03/artifact-manifest.json)
provide preservation and exact file inventory. Baseline P2R failures were rerun
before edits (`baseline-reproducers.log`) and remain fixed afterward.

## J. Changes and remaining limitations

Existing production edits in this phase: only observation calls in
`akita/mem/vm/mmu/mmu.go` and `akita/mem/vm/tlb/tlb.go`; all P2R repairs remain.
New production files: `akita/mem/vm/observation.go`,
`mgpusim/research/libra/trace/{collector.go,schema.go}`,
`mgpusim/samples/libra-trace/main.go`, `mgpusim/cmd/libra-trace-check/main.go`.
New tests: `mgpusim/research/libra/tracing_test.go`,
`mgpusim/research/libra/trace/schema_test.go`. New scripts:
`libra-phase3.py`, `libra-phase3-report.py`, `libra-trace-analyze.py`.
Docs: this file and STATUS. GRIT formats/code and original tests are untouched.

Scope is serial stock Tier-1, 4096-byte pages and 64 CUs/GPU. CPU first-touch,
per-GPU MMUs/page-table visibility, paper L3, frame reclamation, repeated movement,
eviction and active prefetch remain absent or blocked. Pinning is unchanged.
Live ISA-level migration register restoration remains outside these memory-level
fixtures. Trace source attribution has bounds and representative merge semantics;
it is not a hardware SM access counter or per-lane instruction trace.

## K. Phase 4 readiness and STOP

The validated L2-miss streams and strict parser are suitable for **standalone
per-CU learning/unit experiments**, with the data/instruction population selected
explicitly. The authentic far-fault trigger required by the full MMP training/
trigger split remains unavailable. An explicit user decision is needed before
using a labeled Tier-1 migration-trigger approximation or authorizing architectural
visibility/fault work. Do not silently treat migration or every miss as a far fault.

**Full P3 PASS is not earned; do not advance automatically to Phase 4.** Full
timed LIBRA integration and paper reproduction also remain blocked on the P2R
lifetime/pinning/capacity and Tier-2 differences. **STOP for review.**
