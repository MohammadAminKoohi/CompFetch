# P8P reproduction gap — actual workload activation

**P8P BLOCKED.** A real, verified two-GPU FIR workload generates authentic
Tier-1 demand-visibility faults and reaches the existing MMP/PPC/executor.
It does **not** generate a physically actionable LIBRA decision with currently
available native evidence. No workload prefetch speedup is established.
Historical P3, P7C and full P8 remain PARTIAL.

Reviewed P8 A–E checkpoint: `639aa2fc4ed8243e29c97bb37f0b64b87bd285e7`,
parent `233983aae27f1fa17dfdf626b97e855f7311edbb`, branch `LIBRA`.
P8P experiment changes are uncommitted. See [workload report](08P-first-real-workload.md)
for exact commands, all timing populations, tests and evidence locations.

## Scientific capability map

The middle column describes evidence that must retain its diagnostic label;
it must never be silently promoted to native hardware behavior.

| Proven in integrated simulator | Available only with labeled injected/proxy evidence | Unimplemented or unsafe |
|---|---|---|
| P3 CU-origin demand, true L2 last-level misses, MSHR merges, walks, mapping/remote events and original request correlations. Real FIR kernel uses32 participating GPU/CU pairs. | Synthetic cached-hit MMP triggers can exercise the original API; they are additional explicitly counted stimuli. | Paper-equivalent L3/GMMU/CPU far faults. An L2 miss or stock migration trigger is not a paper far fault. |
| P7B1 registered stationary non-unified pages: requester-local Absent→Pending→Ready, actual32-cycle service, authentic visibility-fault/grant observations. Native FIR generates5 faults. | These are usable **Tier-1** triggers, not the paper's UVM fault/interrupt machinery. | Moving P7B1 registrations, CPU backing and CPU first-touch. Unified migration and stationary visibility are distinct paths in `mmu.finalizePageWalk`. |
| Original P4 MMAT/MMP learns18 vector L2 misses in this workload;5 visibility triggers produce5 original Prediction objects and4 future candidates. Figure8 and maintenance regressions remain passing. | Original P5 local-demand-send proxy supplies estimates on proven-local monitored pages;6 additional synthetic cached-hit triggers in each proxy trial. | Native hardware access-counter reports/threshold interrupts. Native runs have0 estimator samples; estimates stay null, not zero. |
| Original P5 PPC and P8 physical consumer receive those actual Prediction/Decision objects. Identity and full handoff equality reconcile against independently parsed P3/pipeline/action streams. | Prior P8 Go-driven CU-port fixtures, repeated fresh here, complete real maps, dirty migrations and combined actions using explicit controlled trigger/count evidence. | No **real-kernel** positive active run established: native9 decisions defer; proxy27 decisions are9 already-local,9 unknown-owner and9 unknown-requester-count. |
| Actual proactive MMU map service exists; P8 physical test32ns service/36ns full request→PPC confirmation, owner/frame unchanged, no copy. This is requester visibility, not an L1/L2 TLB preload. | Positive mapping tests use controlled fixtures. The real workload's5 grants are **demand** service, never counted as prefetches. | An active PTE-only workload result: requested native/proxy PTE modes issue0 PageActionReq. |
| P7C private destination and commit barriers, real CP/PMC4096-byte copy, source retention and destination pin. A separate small real unified FIR diagnostic completes one **stock demand** migration correctly. | Positive original-PPC dirty-migration and combined fixtures exercise the real native path and confirmation, with controlled estimates/triggers. | That stock demand migration is not caused by PPC. Real-kernel PPC migration/combined performance remains blocked; stationary pages cannot be silently made migratable. |
| Exactly-once logical completion checked at real CU ports; during unified migration, the same native request object is reissued under a new ID and explicitly correlated. | Earlier P8 memory tests are real timing components driven by Go, not kernel/ISA benchmark executions. | General kernel fault recovery, post-control cancellation/rollback and unrestricted concurrency are not established by one successful diagnostic. |
| Serial engine,2 actual GPUs,64 CUs/GPU,4KiB pages, shared MMU, L1/L2 TLBs, PCIe3×16 with stock140-cycle switch latency, GPU-resident initialization. | Costs370ns remote and4648ns stock full migration are separately measured Tier-1 diagnostics; a nine-point sweep changes PPC arithmetic only. | Paper108-SM architecture, L3 hierarchy, per-GPU GMMUs/NVLink, matched capacities/workloads, genuine hardware counters/faults, timed GRIT/Forest and23-workload evaluation. |
| Reviewed source-PMC late-reference test still demonstrates reachability of the retained old frame after commit; duplicate/stale destinations fail closed. | None: retained frames and pinning are deliberate safety restrictions, not successful lifecycle implementations. | Reclaim/reuse, repeated migration and post-control recovery. Three tagged failing tests remain unchanged and BLOCKED. |

## Source-confirmed activation blocker

Native path actually executed:

`FIR ISA/CU request → P3 → L2 miss learning → MMP monitor → MMU visibility_fault
→ existing traceadapter → original Prediction → original PPC → original
active.Executor.enqueue → no_physical_action`.

This is not a disconnected-policy failure. Every native fault's GPU/CU/PID,
event/request ID, initiating VPN and candidates match the P3 record and the full
handoff arriving at the executor. All9 page decisions have
`insufficient_requester_estimate`;0 proposals/issued/admitted/completed actions,
0 pending PPC operations,0 synthetic triggers and0 native estimator samples.

Relevant source:

- `mgpusim/research/libra/pipeline/pipeline.go`: `NewTraceStream` feeds native
  observations into the existing composition; only explicit `DemandProxy`
  routes CU sends into the estimator. Native mode does not assert interrupts
  that do not exist. `Handoff` passes the original Prediction to PPC and sink.
- `mgpusim/research/libra/estimator/estimator.go`: `Ensure` retains the first
  learned monitor page until retirement/replacement; `Observe` admits only
  owner-verified local accesses to that monitor. Unknown owner and remote
  accesses are explicitly excluded.
- `mgpusim/research/libra/mmp/monitor.go`: live counts remain unknown until a
  valid sample; per-GPU/per-CU state prevents borrowing GPU1's count as GPU2's.
- `mgpusim/research/libra/ppc/coordinator.go`: `SubmitPrediction`/page evaluation
  conservatively defer missing evidence. `active/executor.go:enqueue` preserves
  that result and does not manufacture a physical proposal.

The separate proxy trial is also informative. GPU2's first vector miss selects
remote input VPN1/2/3/4 as its monitor (CU0/4/8/12). Later local filter/output
references are in the same way region; retaining the first monitor never makes
that remote page local. The estimator correctly excludes5056 remote CU sends;
local GPU1 estimates do not populate GPU2's independent MMAT. Positive GPU1
proxy estimates therefore produce already-local/no-owner decisions, not a
remote action. No estimate was seeded and no monitor rebound to force success.

The small training population also limits utility: the first four remote faults
have no learned future candidates. Only the later history-page fault predicts
VPN9/13/17/21, not a prelearned future input stream. Enabling arbitrary counts
would not by itself prove useful or timely prefetching.

Small reproducer, from `mgpusim/` (fresh output directory required):

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ./samples/libra-performance -mode native -out ../results/libra/p08p/reproduce-native
```

The application passes CPU verification. The preserved, intentionally failing
physical-activation assertion is
`results/libra/p08p/paired/require-native-physical-action.log`, with exact argv,
expected/actual exit1 in `paired/commands.json`. Read `native-01/run.json`,
`pipeline.jsonl.gz`, `actions.jsonl.gz` and `causal-analysis.json` to see why;
this is a capability FAIL/BLOCKED, not a simulator functional FAIL.

## Prioritized gap and single next task

**A — immediate activation:** authorize a narrowly scoped **causal access-count
acquisition/monitor-selection experiment** through the existing estimator/MMP.
Select a genuinely resident monitored page from observed accesses, retain the
monitor's generation, count only admitted owner-verified local demand events,
and deliver threshold reports before a later native requester visibility fault.
Define what to do when the first selected page is remote; do not silently
reset working monitor state or treat remote sends as local counts. Keep a
Tier-1 proxy label until real hardware-counter service exists. Test remote-first
bootstrapping, preserved monitoring regressions, sample/owner changes, saturation,
causal report→actual Prediction→PPC→physical completion and later real-kernel
demand. Preserve null/deferral when no valid estimate exists. This task is
recommended, **not implemented or authorized automatically here**.

**B — lifecycle:** frame-retirement/quarantine proof and delayed-reference tests
must precede any reclaim/reuse or unpinning. Then repeated movement and
post-control recovery need separate synchronization/rollback validation.
Relevant files are VM/driver `migrationepoch.go`, allocator reservations,
TLB/AT/cache/RDMA/network/DRAM/PMC paths and the three retained P8F reproducers.

**C — paper reproduction:** authentic counters/faults, matched L3/per-GPU GMMU,
fabric/capacity, input sizes/partition/initial placement and timed baselines
remain separate requirements. No publication speedup, prefetch coverage or
paper-comparable performance follows from this gate.

Stop after P8P. Do not proceed to Phase9 or unrestricted active execution.
