# P9F — four-GPU correctness and regression evidence

This report concerns the existing bounded global epoch protocol. It does not
certify page-scoped execution, frame retirement, repeated movement or recovery.
The original algorithms, thresholds, maintenance and two-GPU profile are retained.

## Evidence classes

The isolated native tests submit controlled requests at actual CU/action ports
to test protocol boundaries; they are explicitly not real-workload prediction
results. The fixed workload experiments execute original GPU ISA and contain no
injected trigger, count, prediction or decision. The descriptive scorer uses
future events only after execution. The original replay checker issues no
physical actions and must match the captured live pipeline exactly.

## Required safety cases

| Case | Explicit assertion and evidence |
|---|---|
| Four real participants | Base/larger cold plan has four queues and actual kernel commands on every GPU. Each native kernel run verifies every output and checks9×pages×pairs launch counts,336 logical completions/launch and useful output counts perGPU. |
| Distinct pairs and initial owners | New native GPU3 unified allocation creates mapping1 directly. Cold VA/PA sets are disjoint; all PAs route to their stated GPU aperture. Regions retain original allocation birth and can finish only at their producer or consumer. |
| Process identity and allocation accounting | Real driver/API tests cover regular/buddy, identical VA in different PIDs, wrong-process free, OOM with no consumed capacity and correct subsequent free. Old rollback/PID allocator tests remain unchanged and pass. |
| Ready/Pending/Absent | Four-GPU VM unit: GPU3 obtains Ready for a GPU1 page, GPU3/GPU4 wait while it moves, old token becomes invalid, and both demands complete once against new mapping/epoch after Finish. Unrelated GPU3-owned page remains unchanged. |
| Native GPU3→GPU4 copy | Actual four-GPU CU/AT/TLB/cache/RDMA/driver/CP/PMC test covers clean and dirty source data,64 actual64B pulls/writes/unique write ACKs, exactly4096 bytes and correct full destination reads. |
| Third GPU holder | Actual GPU1 CU gets a Ready mapping of GPU3 data before migration. During3→4 movement, requests on GPUs1–4 are held; old grant fails validation. After commit/Finish, all four waiting CUs complete once; GPU1/3 remote reads and GPU4 local reads return correct data. |
| No premature ownership/grant | After every real engine event, current source PA/owner must remain until committed stage. Waiting requests complete no earlier than native Finish. Old native binding/grant cannot validate afterwards. |
| All-participant synchronization | Actual native integration observes four distinct drain, shootdown, GPU restart and RDMA restart replies, not merely a participant-count setter. Existing copy verifier checks each GPU's cache flush precedes its TLB flush, and all shootdown precedes copy. |
| Wrong/duplicate/delayed ACKs | Existing real reservation/epoch fixture parameterized to4: wrong source port and epoch consume no slot; duplicate does not advance; missing fourth drain prevents shootdown; delayed fourth GPU restart prevents commit even after RDMA restart finishes. |
| Actual completion before PPC success | Native receipts contain the matching original action/request/epoch/birth/version; workload ledger checks native completion≤confirmation and full copy/restart≤commit. Original Prediction/Decision objects, source/count evidence and native request are retained. |
| Retention and one-shot lifetime | Native capacity changes by one destination frame per completed copy; source GPU capacity is not returned. Destination remains pinned, old source storage is not reclaimed. Tagged repeated-move and retirement requirements still fail. |
| Post-control failure | Four-participant explicit restart failure preserves source authority, outstanding reservation and no terminal MMU response. A later positive ACK cannot revive it. This is fail-stop, not recovery; recovery capability still fails. |
| Correct source domain | Failing-first native test showed Begin accepting GPU5 source with a4-GPU configuration. Repaired source-domain validation rejects before mutation/epoch admission. |
| Original component preservation | Complete original MMAT/Figure8/maintenance, estimator/PPC, native migration, parser, shadow and replay regression packages are exercised. No alternate algorithm or moving stationary registration was added. |

## Development failures retained, not hidden

`results/libra/p09f/development/` preserves all initial failures and corrected
runs. Legitimate failing-first cases are missing explicit GPU placement, rejected
four-GPU moving registration, and out-of-domain owner admission.

One introduced regression imposed the new physical-device type check on the
legacy unified API's existing fixture. The original API body/semantics were
restored; only the new explicit API performs that stricter check. Original driver
assertions were not changed. Corrected affected packages and the full suite pass.

New-fixture setup errors were also preserved: wrong module path; attempted
nonexistent storage inspection (replaced with actual full CU reads); action
endpoint enabled after CU traffic (moved to cold setup, guard retained); newly
added action port not observed by the old fixture watcher (explicitly watched);
and a mistaken expected stage before a delayed fourth restart (copy_complete is
the correct held state). The new cold workload-plan test initially used the wrong
working directory for the existing kernel loader. It now temporarily uses the
module directory and restores it. A full-suite run compiled before that correction
fails for the same setup error; its log remains, and the final full-module rerun
passes. None was suppressed by changing migration barriers or weakening old tests.

The larger capture failure is also retained, including the diagnostic
`trace-summary.json` proving ancestry-limit exhaustion rather than missing
physical completion. The read-only bound was raised for the declared larger
case; failed/incomplete streams are not used as measurements.

The existing offline helper initially retained two-GPU capacity-count and
MMAT-snapshot loops after its domain field was extended. All four initial
replays therefore rejected the capture before event processing. The corrected
helper requires exactly the actual GPU capacity set, rejects duplicates, and
compares all configured MMAT states. Fresh primary shadow/PTE/migration/combined
streams match the entire audit, counter, estimator, full MMAT and PPC state.
Failure logs remain; no simulated protocol or trace order was changed.

The corrected larger PTE-only run subsequently reaches the unchanged256-action
executor bound while rejecting original PPC migration intents. That run remains
INCOMPLETE/BLOCKED; it is neither a successful physical implementation nor a valid
performance result. The other five larger modes use the same fixed workload and
complete within their existing safety limits.

## Commands and results

Use the installed local Go1.22.2 toolchain and dependencies:
`GOTOOLCHAIN=local GOMAXPROCS=2 GOCACHE=/tmp/libra-phase0-go-cache`.
`regressions/commands.json` retains exact commands/environment/exit codes,
including the initial setup failure and five intentionally failing capabilities.
The final MGPUSim rerun, including the capture-bound correction, is
`regressions/mgpusim-all-capture-fix.log` (34 test packages PASS). Akita has
29 test packages PASS. The earlier corrected run is also retained.

```bash
# In akita and mgpusim separately; final suites PASS.
go test -mod=readonly -count=1 ./...

# In mgpusim: native4/API/ACK tests, five race repetitions.
go test -mod=readonly -race -count=5 -v -run '^TestP9F' ./driver ./research/libra

# In akita: four-GPU visibility/domain tests, five race repetitions.
go test -mod=readonly -race -count=5 -v -run '^TestP9F' ./mem/vm

# In mgpusim: both cold workload sizes, race enabled.
go test -mod=readonly -race -count=1 -v -run '^TestP9F' ./samples/libra-performance

# Original FIR verifier, repeated with num-gpus4.
go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024 -page-bits 12
```

The race-built actual four-GPU combined kernel also passes (193,536 logical
completions, 589,824 verified values, 62 native copies, zero race reports); see
`race-kernel-commands.json` and `race-kernel-run.log`. Its binary used the
complete primary3M-link capture setup; native/algorithm/hardware source matches
the final6M setup. The final ordinary full module was rerun after that read-only
bound/summary change. This is not a claim that an older binary tested the new
incomplete-output diagnostic path.

VM/MMU/TLB correlation, driver/buddy/rollback, original standalone components,
P9B native restart tests and P9C boundary races are included. Figure8 and the
duplicate-trigger-after-maintenance tests retain five explicit race repetitions.

## Known unsupported capabilities

These original tagged requirements still execute and FAIL/BLOCKED:

- `TestP8FRequireRetiredPhysicalReferences` — retained old physical references
  remain reachable; no retirement proof/reclamation implemented.
- `TestP8FRequireRepeatedMigration` — destination is permanently pinned.
- `TestP8FRequirePostControlRecovery` — no safe general post-control rollback.
- `TestP9CRequireEpochFenceBeforePhysicalSend` — no page-scoped AT send fence.
- `TestP8URequireDefaultFullApertureRouting` — default last-frame boundary
  routing remains incorrect; experiments stay within verified low-address ranges.

Ordinary suite PASS is not evidence those capabilities exist. Historical P3
remains PARTIAL and P9C remains BLOCKED. No page-scoped protocol was activated.

The fixed workload results, exact action ledgers, full replay comparisons,
repeated timings and final gate are in
[accuracy/coverage/performance](09F-accuracy-coverage-performance.md) and
`results/libra/p09f/`. Broader three-way ownership competition/eight-GPU activation
requires the separately identified steps in
[implementation/readiness](09F-four-gpu-implementation.md).
