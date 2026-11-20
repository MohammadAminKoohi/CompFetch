# Phase 7 independent revalidation

**Fresh source/test review: PASS within limited Tier-1 shadow scope.** P3 remains
PARTIAL. This is a fresh, skeptical source review and rerun by Codex in the same
workspace, not an external peer review or a paper-fidelity certification.
P7A architecture work begins only after the review/checkpoint/bundle below.

Entry branch `LIBRA`, HEAD `819781cb005fec69cde931134d7c4480c3a25d46`; one Git
root owns Akita/MGPUSim; one worktree, no submodules, empty index. Initial full
status/diff/stashes, module/toolchain metadata and instruction/PDF hashes are in
`results/libra/p07-review/initial.json`. All21 previous P7 source/doc inventory
hashes matched before changes. Local Go1.22.2, Akita alpha.31/`../akita`, MGPUSim
v3,64CUs,4096-byte pages and serial timing are unchanged. No branch switch/reset/
stash/GRIT merge/dependency or architectural change.

## Source review and independent evidence

| Reviewed boundary | Finding and independent check |
| --- | --- |
| `trace/collector.go:Attach/emit/resolve` | Actual CU port registry and existing ancestry, native L1/L2 hooks, request/root/downstream/PID/VA/time; no inferred CU. Enabled serial/page-size guards. Nil listener/OFF returns before hooks/model allocation. |
| `trace/schema.go:Read/Validator`, `mmp/traceadapter:Stream.Process` | Same strict causal checks and original ordered learning; L2 data miss only, hit/merge/instruction populations distinct. No sorting or future reads. |
| `replay/shadow.go:NewShadowSession`, `pipeline.New` | Exactly one MMP pointer passed to both connection and estimator; one actual PPC. No duplicate policy code. |
| `Connection.Observe/afterLearning/Trigger/Handoff` | Existing Ensure/Observe/Drain/ApplyAccessUpdate then actual Prediction directly into SubmitPrediction, with count/null/provenance. Counted live fixture and original Figure8 independently exercise values. |
| `shadow/live.go:Attach` | Direct synchronous callback during Engine.Run; tests reject audit writes outside active engine events. No file replay pretending to be live. No simulator action API. |
| Ownership/capacity/cost | Causal P3 snapshots or labeled serial fixture snapshots; pending migration withdraws locality. Native unknowns stay null. Synthetic counts/capacity/costs remain explicit. PPC proposal never confirms ownership. |
| Lifecycle | Monitor generations, trigger maintenance dedup, logical timeout/resume/stale outcomes and reset tested. Incarnation counters are observer bookkeeping, not architectural PID/translation epochs. |
| `ReplayShadow/VerifyShadowFiles` | Same original connection with exact causal frames and full audit/state comparison. Found and repaired file-integrity defects below. |
| `samples/libra-trace/{main,roi}.go` | Opt-in shadow/trace/ROI controls; kernel sends/completions/receipt separately observed. Verifier and measurement boundaries preserved. |
| `shadow_test.go`, prior tests and report utility | Physical assertions/counters use actual CU/MMU/RDMA/PMC messages independently of the prediction audit. Shared live/replay implementation agreement alone is insufficient; these checks and independent predictor goldens are required. |

The collector invokes the callback under its mutex on the serial thread. Current
provider/State paths never call Collector.Finish/emit, acquire simulator mutation
locks, schedule work or re-enter the collector. External callbacks/writers remain
trusted host code: re-entry could deadlock; slow I/O increases wall time and can
interact with existing asynchronous host admission. No broad scheduler change is
justified. Parallel-engine support and arbitrary callbacks are not validated.

## Newly reproduced integrity bug and bounded repair

`replay/shadow_files.go:VerifyShadowFiles` checked trace/frame hashes only before
replay. A callback could alter either file while buffered readers still consumed
the original bytes; audit/state parity matched and verification returned success.
Also, a map keyed by input path collapsed two named bindings if both arguments
aliased the same path, allowing the trace binding to go unchecked.

`shadow_integrity_review_test.go` reproduces both: change byte0 during replay for
each input, and supply an empty aliased input with an incorrect trace binding.
**Before: all four named test outcomes FAIL**, preserved in
`results/libra/p07-review/integrity-before.log`. Repair: check both named bindings
sequentially, and rehash both files after a successful replay. **After PASS** in
`integrity-after.log`; five repeats with race detector pass in
`integrity-repeat-race.log`. No earlier assertion changed. Only the P7 file
verifier and this new regression test were modified during independent review.

This establishes stable-file input integrity in the tested window, not protection
against a malicious adversarial filesystem with transient change-and-restore.
Use immutable captures/trusted provenance; hashes do not authenticate arbitrary
unknown inputs. No simulator state, policy, timing or migration repair occurred.

## Fresh S01–S20 matrix

Authoritative review cohort:
`results/libra/p07-review/validated-after-integrity-repair/`.
`revalidation/` preserves the first rerun, which passed existing tests before the
new source-review reproducer was added. Original P7 cohorts are unchanged.

| Scenario | Fresh result / decisive evidence |
| --- | --- |
| S01 | PASS: OFF nil instance/zero callbacks and exact physical signature. |
| S02 | PASS: one authentic data L2 learning step, actual source/request/VPN/time. |
| S03 | PASS: cached/L2-hit/merged paths do not fabricate downstream learning. |
| S04 | PASS: two-CU/two-GPU origins, merged representatives and cross-CU trigger dedup. |
| S05 | PASS: +1,+16,−4 actual virtual streams match original standalone outputs. |
| S06 | PASS: one actual stock trigger/migration; labeled proxy, no genuine fault claim. |
| S07 | PASS: labeled synthetic logical trigger → actual Prediction/PPC during live run. |
| S08 | PASS: null evidence/defer, no fabricated zero/CPU owner or capacity snapshot. |
| S09 | PASS: local proxy threshold/residual/generation and actual candidate counts. |
| S10 | PASS: actual counted prediction, Eq2 and2/4-GPU destination/tie; physical owner unchanged. |
| S11 | PASS: duplicate/maintenance/pending/timeout/resume/stale-token invariants. |
| S12 | PASS in observer scope: process/workload resets and two real FIR kernels. Architectural PID reuse/TLB lifetime is not established. |
| S13 | PASS: original dirty-copy bytes/ACK/order/protocol; one baseline move, no shadow move. |
| S14 | PASS:2/4-GPU remote bytes/owner/PA/traffic unchanged. |
| S15 | PASS:38 saved exact state/audit matches; additional repeats and two-kernel comparisons. Independent125 physical counter equalities also pass. |
| S16 | PASS: bounds/writer/provider/cancel/malformed capture explicit incomplete; GPU requests complete correctly. New integrity rejection tests pass. |
| S17 | PASS: OFF/trace/native/diagnostic controls have identical2298ns/1716events and physical state. |
| S18 | PASS: real FIR/MT/BFS verify, complete authenticated traces; native trigger0 correctly insufficient. |
| S19 | PASS: five deterministic repeat hashes identical; raw variable FIR/migration times preserved. |
| S20 | PASS: complete modules, P2R/P3/Figure8/maintenance/P5/P6 regressions, focused races and original FIR2/4. |

The final review runner executes46 commands with every expected exit (one deliberate
incomplete CLI),794 named PASS observations including repetitions, zero named
failures/skips. Akita28 tested packages/21 without tests; MGPUSim31/84. No previous
test deleted, skipped or weakened. Source-hash stability checks cover the cohort.
The source review's extra integrity repeat/race command is recorded separately.

Reproduction from root, using a new destination:

```bash
python3 scripts/libra-phase7.py --out <fresh-cohort>
python3 scripts/libra-phase7-report.py --cohort <fresh-cohort> --out <fresh-summary>
# mgpusim/, supplemental review regression
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go test -race -mod=readonly -count=5 -v -run '^TestShadowReview' ./research/libra/replay
```

Exact module commands include separately `go test -mod=readonly -count=1 ./...`
in Akita and MGPUSim, the unchanged P7 focused selectors, full prior-component
tests, real workloads and original FIR commands in the cohort `commands.json`.

## Timing, scientific limits and checkpoint

Raw FIR workload-end ns:

- OFF:12558,12559,12558,12532,12560.
- Trace:12559,12559,12559,12535,12560.
- Native:12535,12523,12554,12535,12559.

Kernel launch/GPU completion/driver receipt, verifier interval/final/quiescent time
and host wall time are separately retained. No significance/speedup inference.
Original FIR2 workload/verify/final12559/872/13431ns; FIR4 15460/871/16331ns;
both CPU verifiers pass. Native pilots retain4261/5144/86523 records and13/54/40
L2 misses (11/52/29 data), zero stock migration triggers. Synthetic diagnostics
remain separately labeled; no genuine far fault or hardware count is claimed.

All2677 original P7 evidence artifacts match their recorded hashes/sizes. Protected
architecture/dependencies and original MMP/estimator/PPC algorithms remain unchanged.
The approved P7 checkpoint stages only reviewed code/tests/scripts/docs and small
metadata; ZIP/raw large outputs stay local. Its exact SHA/tree/status are recorded
after committing in `results/libra/p07-review/checkpoint.json`. The compact review
ZIP is generated from those reviewed sources and the complete small native and
synthetic-positive captures; its checksum/size and deterministic validation are
recorded in `bundle.json`. Neither the ZIP nor unrelated user archives are committed.

**Limits:** no exhaustive formal proof, no external reviewer, no parallel engine,
no arbitrary shared writes, no architectural PID/allocation/frame epochs, no safe
reclamation/repeated movement, no proactive PTE/CPU endpoint, no paper hierarchy
or comparable performance. P7 PASS is bounded live shadow validation. P7A designs
must address these missing contracts without changing production semantics.

**P7-Audit gate:** fresh code/evidence validation passes after the bounded verifier
repair; checkpoint and compact-bundle metadata provide the remaining publication
evidence. STOP active work at the approved P7A design boundary; no Phase8.
