# P9C evidence — BLOCKED at the reference-safety gate

P9B was independently revalidated and checkpointed as
`298e1ac6c102c61770a8263bde29279f1bcf2c30` on LIBRA. No P9C production protocol
or new runtime mode was enabled. The positive page-scoped kernel experiment
remains NOT RUN because the necessary admission/retirement certificate is absent.

Reports:
[reference audit](../../../docs/libra/09C-page-scoped-overlap.md),
[real-kernel baselines](../../../docs/libra/09C-real-kernel-results.md).

## Authoritative evidence

- `checkpoint/checkpoint-validation.json`: reviewed files, hashes, original
  reanalysis, new complete regressions and 20 real-kernel runs before commit.
  `checkpoint-sha.txt` records the resulting checkpoint.
- `checkpoint/regressions/commands.json`: exact 25 original regression commands;
  22 normal successes, three executed FAIL/BLOCKED lifecycle capabilities. Logs
  preserve every failure. `checkpoint/routing-capability.log` separately retains
  the full-aperture routing FAIL/BLOCKED diagnostic.
- `checkpoint/p9b-five-race.log`: original P9B ACK/native clean/dirty and stale
  response tests, five race repetitions.
- `checkpoint/workload/commands-and-times.json`: all 20 actual subprocess
  commands, outputs, raw simulated times and wall times. Five trials each of
  unchanged stock, visibility, guarded and P9B restart-overlap. Representative
  complete authentic traces are retained. No new synthetic kernel was run.
- `checkpoint/replay-primary-{guarded,optimized}-1/`: original replay matches
  each corresponding complete live audit and component state.
- `commands.json`: final new diagnostic/full-suite commands, environments,
  exit status and authoritative logs. Both full suites PASS; normal boundary
  diagnostics pass five race repetitions. The explicitly tagged
  `TestP9CRequireEpochFenceBeforePhysicalSend` FAILS for both reads and writes.
  This is an unmet proposed asynchronous capability, not a failure of the
  preserved global execution. It is not counted as implemented functionality.
- `analysis/`: original P9A/V/S action/metric functions applied to the new
  streams; complete request/prediction/epoch ledgers and CU-completion/copy
  envelopes. All 31 real copies in each representative active stream contain
  zero completed CU operations. Kernel lifetime is not used as useful overlap.
- `final-verification.json`: final source/evidence preservation, Git, formatting,
  link, full-suite and new-capability results.

## Reproduction

Use the existing local Go toolchain and dependencies. Final test commands are in
`commands.json`; Gate0 native, race, FIR and capability commands are in
`checkpoint/regressions/commands.json`. Standard environment is
`GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local GOMAXPROCS=2`.

Run retrospective analysis from the repository root:

```bash
python3 results/libra/p09c/analyze.py
```

This script uses only recorded events and existing analysis routines. It does
not feed future events into MMP/PPC or implement a replacement replay system.
The recorded executable was built before the checkpoint and matches the
original P9B executable byte-for-byte. Rebuilding after committing can change
embedded VCS metadata; its validated source contents are checkpointed.

`lossless-fixture-compression.json` identifies any large newly generated
regression fixture saved as gzip, with original byte size and SHA256. Unzip for
tools that require a literal original filename. Compression never changes
historical P9B evidence. Raw timing, outcome and complete trace information is
retained; no archive or simulator binary was added to Git.

## Preserved development failures

`akita-boundaries-five-race.log` contains an initial cache-test fixture panic:
the new fixture lacked a simulator engine. Adding the existing builder's
`WithEngine(sim.NewSerialEngine())` corrects setup without changing assertions.
Earlier capability failures are retained alongside the authoritative failure.
The final AT fixture supplies correct response ports, request correlation and
read/write metadata, and requires a blocked logical request to remain retained.
No simulator behavior was changed to produce a test result.

The three original lifecycle requirements (frame retirement, repeated migration,
post-control recovery) and upper-aperture routing remain FAIL/BLOCKED. Source
retention, permanent pinning, one-shot limits, policy and hardware are unchanged.
Historical P3 remains PARTIAL. No P9C production changes were committed.
