# P7C evidence

Gate: **PARTIAL/BLOCKED**. No active LIBRA execution, reclamation or unpinning.
Reviewed P7B checkpoint/current HEAD: `37eb8c99622ac04ede52d0a2b4d85599ad8296c3`.
P7C source remains uncommitted.

- `initial.json`, `checkpoint.json`, `checkpoint-validation/`: mandatory preparation,
  original state, input hashes, reviewed checkpoint and eight fresh baseline commands.
- `validated-final/commands.json`: authoritative final17 command groups; all exit0.
  `source-hashes.json` freezes the tested sources; `gate.json` records partial status.
- `validated-final/live/`: small complete native traces/frames/audits/manifests and
  independent physical port evidence. Ten enabled captures have exact P6/P7 parity.
  OFF/trace-only rows do not pretend to be active shadow results.
- `validated-final/live/TestP7CIncompleteCopyRetainsSourceDiagnostic/`: intentionally
  incomplete capture. Diagnostic assertions pass; recovery capability is BLOCKED.
- `analysis.json`, `validated-artifacts.json`: independently reconciled counts,
  raw timing sequences, costs, final command outcomes and evidence hashes.
- `post-review/`: three supplemental Akita groups (five abort-waiter repeats,
  targeted race, fresh full suite). Its source/scope manifest identifies the sole
  added unit test after the final cohort; production/MGPUSim sources are unchanged.
- `files-changed.md`, `files-changed.json`: complete66-file purpose/hash inventory,
  including all43 production files. No old Go test assertions changed.
- `validated-authoritative/`: earlier cohort, including a real MCCL full-suite failure.
  It is preserved, not counted as a passing complete run.
- `mccl-checkpoint-reproducer.json`, `mccl-checkpoint-race.log`: checkpoint-source
  isolation proves the pre-existing asynchronous buffer metadata race. Exit1 is
  a diagnostic failure, not a successful race check or an applied repair.
- Root-level `*-before.log`/`*-after.log`, admission/control logs and development
  captures: failing-first evidence and bug isolation. Setup logs explicitly saying
  no tests ran are retained but never counted as validation.

Reproduce final validation in a **fresh** output directory:

```bash
python3 scripts/libra-phase7c.py --out results/libra/p07c/new-validation
python3 scripts/libra-phase7c-report.py --cohort results/libra/p07c/new-validation --out results/libra/p07c/new-summary
```

The runner uses existing local dependencies/toolchain and readonly resolution.
It stops on an ordinary failure and preserves its raw output. It never skips a
failure or silently retries it into PASS. Historical P2/P2R/P3/P4/P5/P6/P7/P7A/P7B
evidence was not copied wholesale or modified. Reports and C01–C24 scope:
`docs/libra/07C-migration-contract.md`, `docs/libra/07C-migration-validation.md`.
