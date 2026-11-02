# P8R real migration feasibility

**P8R PARTIAL — safe visibility-triggered workload migration is blocked.**
There are retrospective economic opportunities, but the actual online PPC chose
no migrations and the supported visibility/count population cannot move. No
unsafe admission, synthetic benchmark migration, frame release or unpinning was
introduced. Checkpoint: `b437b17a2d6bf782cd9503e95067c475668a0751` on `LIBRA`.

## C. Per-page opportunities, without influencing online decisions

`scripts/libra-phase8r-analyze.py` reads the complete genuine P8Q count-shadow
trace, request ledger and original handoffs. It checks original record order,
PID/GPU/VPN/4KiB page calculation and4352 observed RDMA transactions against
independent counters. Ownership/birth/version/PA come from native cold snapshots;
there were no owner transitions. The analysis uses future observations only
after capture. It cannot modify the simulator, emit online predictions or replace
the existing MMP/PPC. All453 native pages remain unchanged.

For each remote page, `analysis/per-page-opportunities.json` records PID/VPN,
owner/requester, physical address and native lifetime, data-request count perGPU,
actual RDMA count, first genuine visibility trigger, first original predicted
candidate time, first/last demands, last source completion, lead time, and
Equation2/transaction bounds. Exact future addresses/times remain in the original
complete trace rather than being copied into a large new archive.

Costs are the unchanged experiment's raw remote370ns and migration4648ns.
Equation2 is strictly `370*(highest-source)>4648`; it is not silently changed to
incremental latency. A separate traffic bound uses the old serialized local68ns
and incremental remote302ns probes. They are not a calibrated cost for every
real CU request. Fresh controlled native migration costs4765–4811ns, including
drain, invalidation, copy, restart and completion;4648ns slightly understates
these fixtures. Substituting4811ns in the retrospective bounds does not remove
the identified one-shot population. No online cost was changed.

Two different opportunity populations must be distinguished:

| Population | A: no established benefit | B: potential one-shot handoff | C: possible benefit requires round-trip/unsupported movement |
|---|---:|---:|---:|
|All453 allocated pages|388|33|32|
|Only65 pages with actual remote data transactions|0|33|32|
|At existing first-trigger/first-candidate windows only|33|16|16|

The first two rows use an ideal retrospective handoff after the source's last
completed use where possible. They are independent-page **oracle** bounds, not
an admission or frame-lifetime proof. A includes the388 pages with no remote
data demand in the observed workload. B comprises GPU1-owned odd input VPNs1–63
plus history VPN65: GPU1 finishes before GPU2 uses them. C comprises GPU2-owned
even input VPNs2–64: moving them for GPU1 would create later remote accesses for
GPU2. An additional move back might help, but permanent pinning/lifetime/recovery
remain blocked. No repeated-migration implementation is claimed.

The last row is a stricter scheduling diagnostic: migration completes at the
earliest recorded genuine trigger or original candidate time plus4648ns.
33 pages have no positive remaining transaction bound in that window,16 have
potential one-shot benefit and16 require a later move back. A here means no
established benefit **at that restricted window**, not no intrinsic opportunity.
Of the33 ideal B pages,15 have actual original candidates at least4648ns before
first demand; history's candidate is late. The rest were not predicted early.
Thus the workload does have a defensible opportunity population; PPC thresholds
and inputs were not searched or forced to create one.

The no-migration baseline has4352 RDMA data transactions and0 PMC bytes.
An independent-page oracle could remove at most2208 of those observed demand
transactions across33 one-shot moves, while copying135168bytes. Its summed
incremental-service surplus is513432ns under the302/4648 probes. **That sum is
not a GPU runtime saving:** operations overlap, global migration drains can
stall both GPUs, counterfactual source traffic is not measured, and33 copies
contend for resources. Assuming64-byte payloads,141312bytes of avoided demand
responses would be replaced by135168bytes of PMC payload: only6144bytes net,
before request/control overhead and135168bytes of destination writes. Do not
call2208 fewer demand transactions2208 transfers eliminated at no copy cost.

### Cache and count fidelity limit the opportunity

Typical input pages have1249 coalesced data CU demands perGPU but only67 actual
remote transactions. The builder's `connectL1ToL2` routes remote addresses through
the existing L1 caches to RDMA; writearound read fills can be reused. This differs
from the paper's uncached-remote-data assumption. `TestP8RRemoteReuseIsCached`
demonstrates one real cold remote RDMA request followed by eight correct same-line
CU reads with **zero additional RDMA**, unchanged owner/PA/birth/version, and no
policy action. Five race-enabled repeats pass. This is read-only reuse evidence,
not proof of arbitrary multi-writer coherence.

The request-ledger latency population independently has80896 remote-owner data
CU requests, median74ns, versus130048 owner-local requests, also median74ns;
tails differ. A remote-owner request is not necessarily a remote network
transaction. Multiplying all1249 CU accesses by370ns would seriously overstate
measured remote traffic and ignore cache/coalescing/parallelism. Existing MMAT
estimates predict access intensity, not an exact network-transaction count.
No cache policy was altered to manufacture migration benefit.

Actual online evidence differs from the future-aware oracle.
`analysis/actual-ppc-costs.json` retains98 known requester/source comparisons;
every one has requester≤owner. Examples: requester12/owner255 and28/255. All26
remote proposals are mapping-only with `owner_has_highest_demand`;72 local NoOps
and80 unknown deferrals remain. There are **zero profitable migration proposals**.
The earlier GPU's accumulated/saturated owner estimate remains high into the
later phase. No future remaining-access count replaced it, and no maintenance
schedule was added to force a destination change. Improving estimate recency
requires a separately justified experiment, not a different PPC equation.

Actual available alternatives were inspected rather than invented:
`benchmarks/amdappsdk/matrixtranspose/matrixtranspose.go` partitions launch work
and distributes buffers; `benchmarks/shoc/spmv/spmv.go` shares CSR/vector inputs
and has random input generation requiring a frozen saved fixture; BFS
`benchmarks/shoc/bfs/bfs.go:SelectGPU` explicitly rejects multiple GPUs. No new
benchmark sweep was run. The fixed streaming FIR already provides an oracle
opportunity; the safety boundary below prevents testing it online regardless of
which benchmark name is used. No parameters were searched for positive speedup.

## D. Exact incompatible interfaces

The original connection remains P3→MMP→estimator/MMAT→original Prediction→PPC→
original Decision→one executor. No component was replaced or reconstructed.

| Existing source | Supported behavior / demonstrated blocker |
|---|---|
| `akita/mem/vm/demandvisibility.go:RegisterPage/current/CheckMutation` | Requires non-unified, unpinned, stationary mapping version1. Native token binds owner/PA/birth/version. Ready holders and pending grants have no migration revocation/advance operation; registered-page mutation is rejected. |
| `akita/mem/vm/mmu/mmu.go:finalizePageWalk` | Unified pages with epochs bypass stationary visibility and use stock migration. Such a trigger is not a genuine visibility fault or paper far fault. |
| `akita/mem/vm/mmu/pageaction.go:parsePageAction` | Native migration requires unified, unpinned source and no active conflicting epoch. A genuine stationary visibility page is rejected. Mapping uses the existing visibility service, never copies data. |
| `akita/mem/vm/{migrationepoch,pagetable}.go`, `mmu/migrationepoch.go` | Exact native PID/birth/version/epoch, pending destination and commit barriers exist. They do not advance/revoke B1 stationary visibility tokens or its pending grants. |
| `mgpusim/driver/migrationepoch.go`, `driver/internal/migrationreservation.go`, CP/PMC migration code | Existing private reservation, correlated drain/flush/TLB/copy/restart ACKs and final publication. Source retained, permanent pin; post-control recovery unavailable. No new controller is necessary or authorized. |
| `research/libra/pipeline/localcounter.go:current/Process` | Deliberately excludes unified/migrating pages. Removing this guard without epoch-aware leases could admit stale counts. |
| `research/libra/active/executor.go:enqueue/Tick/complete` | Original identities, observations, expected native binding and both monitor leases checked. Full epoch proof and physical ACK required. The real FIR caller additionally leaves `AllowMigration` false; merely enabling it would not bridge native eligibility. |

Simply setting Unified on a registered page, bypassing CheckMutation, clearing
Ready entries, renaming a stock trigger, or enabling AllowMigration would violate
existing contracts. Late grants/TLB fills, pending translations, owner proof and
counter leases must agree with the committed epoch. A source retained for one-shot
movement avoids unsafe frame reuse, but it does not make stale Ready grants valid.

### Smallest preserved reproducer and actual integration diagnostic

From `mgpusim/`, with the existing local environment:

```bash
go test -mod=readonly -count=1 -tags=libra_moving_visibility_experimental \
  -v -run '^TestP8RRequireUnifiedVisibility$' ./research/libra
go test -mod=readonly -count=5 -race -v -run '^TestP8R' ./research/libra
```

The first command intentionally exits1:
`BLOCKED: ... cannot admit a migration-eligible native page: unsupported
stationary page; no epoch-bound grant/revoke/commit contract`.
It is an explicit missing-capability test, not a passing feature or skipped test.

The second passes both diagnostic tests five times. Real CU requests traverse
the original ROB/AT/L1/L2/MMU/cache/RDMA/DRAM paths. The unified source moves
GPU1→GPU2 through actual driver/CP/PMC:4096bytes, fresh mapping version, retained
source and pinned destination. It emits one stock migration trigger and no
visibility fault. A separate stationary remote page emits one correctly sourced
visibility fault and preserves owner1; its Ready mutation guard rejects moving.
The original pipeline sees both classes and shadow causes zero physical actions.
This proves the paths are disjoint today; it does not prove they are integrated.
Raw trace, original policy/action audit, page/epoch snapshots, physical events
and once-only response assertions are saved under `final-diagnostics/`.

No necessary interface can be made safe by a one-line eligibility change.
MilestoneD is therefore BLOCKED. MilestoneE's genuine workload migration trial
was **NOT RUN / BLOCKED by D**. No synthetic decision was substituted. The new
matched FIR trials still perform26 PTE requests/16 new services/15 useful timely
services,0 migrations and unchanged4352 RDMA requests. All outputs verify;
[performance report](08R-performance-fidelity.md) preserves every new raw time.

## Validation, safety limits and next task

Fresh checkpoint/final Go suites, repeated old MMU/TLB repairs, process-safe
regular/buddy allocation and rollback, B1/P7C, Figure8/maintenance, estimator/PPC,
P6 replay, P7 live/offline, P8 physical mapping/dirty migration and P8Q counter
tests pass. Complete commands/logs are under `results/libra/p08r/checkpoint/`,
`final-regressions/` and `commands.json`. Six analytical tests pass. Twelve real
FIR processes verify identical useful work, placement and outputs. No physical
workload migration completed or reduced remote traffic.

Three original tagged lifecycle tests still fail exactly as capability tests:
retired physical references, repeated migration and post-control recovery.
Their source bytes are unchanged. A retained old PMC request can still reach
source memory; a second migration stays pinned; incomplete copy remains4032
acknowledged bytes with no commit/PPC success. These are not new regressions,
and no reclamation, unpinning or recovery shortcut was applied.

**Single smallest required safety implementation:** extend the existing
requester-local visibility service to a bounded **one-shot epoch-aware unified
page** contract, reusing P7C and retaining frames/pins. At migration admission
close new/queued grants for that native birth/version; bind waiters to the epoch;
use the existing actual TLB/drain barriers to retire old visibility grants;
hold publication through copy/restart; only at committed publication advance
owner/PA/version and reject old tokens before releasing waiters. Preserve
pre-control rejection and explicit fail-stop after control begins.

Affected interfaces: `demandvisibility.go`, `mmu/{mmu,migrationepoch,pageaction}.go`,
TLB fill/use validation, existing epoch observation/native-binding APIs and
counter lease retirement. Once this is validated, extend the same modeled local
counter's eligibility/lease rebinding and explicitly enable the original executor
for those admitted pages. Do not add a second page table, coordinator or counter.
This is the next bounded correctness task, not an implementation completed here.

Required acceptance tests before activation: Ready old holders plus pending
demand/proactive grant at migration admission; late old grant/fill after commit;
several CUs/identical VPNs in distinct PIDs; stale birth/version/epoch; dirty4096B
copy with exact ACK barriers; no early owner/PPC confirmation; native failure
before control; explicit incomplete after control; original count/provenance
retirement and later correct demand; OFF timing/traffic preservation; exact
live/offline observed-state parity. Existing source retention/pinning are
prerequisites for this bounded scope, not permission to reclaim or repeat moves.

After that safety gate, rerun an unchanged real-workload policy trial to determine
whether causal estimates ever make Equation2 profitable. Retrospective counts
cannot supply the online evidence. Control-delivery timing and remotely cached
data also limit performance fidelity. Authentic paper far faults/counters,
CPU first-touch, L3/per-GPU GMMUs, matched networks/workloads and timed published
baselines remain unavailable. Historical P3 stays PARTIAL.

**STOP after P8R.** No Phase9, unrestricted migration or paper-reproduction claim.
