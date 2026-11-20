# P10D evidence

The report is `docs/libra/10D-prefetch-pipeline-investigation.md`. The reviewed
P10C checkpoint is `82343c376faa6c1e67d51c58a822409f16e11ed9`.

Accepted measurements use only `source-freeze.json`, `/tmp/libra-p10d-final`
and `evaluation/`. `pilots/` are correctness gates, not extra timing samples.
`transpose-verified/` and `fir-verified/` are genuine ISA correctness/replay
controls built from the same accepted source and executable. Generated binaries
stay outside Git. Raw captures stay in the ignored evidence tree; they must not
be bulk-added to a checkpoint.

Reproducible commands, in a fresh output tree:

```sh
python3 results/libra/p10d/waiters.py
python3 results/libra/p10d/final_validate.py
python3 results/libra/p10d/analyze.py
python3 results/libra/p10d/lifecycle_audit.py
python3 results/libra/p10d/fir_control.py
```

The runner checks source and binary hashes, CPU outputs, useful vector-request
multisets, exact logical completion and full initial mappings. It runs simulator
processes sequentially. All commands use the original four-GPU default hardware,
4 KiB pages, unchanged inputs and original policy/costs/thresholds, with maintenance
disabled. `final_validate.py` records exact argv, cwd, exit codes and host elapsed
time. Host elapsed time is not simulated workload time.

`regressions/commands.json` records the broader regression/race/capability plan.
`verified-validation-commands.json` and `verified-*-all.log` are the full-suite
gates after the final source correction. `wire-identity-final-five.log` and
`wire-identity-race.log` cover the final identity guard. Earlier transport race
repetitions and focused native/replay checks are also retained.

Historical investigation and failed development evidence are separate:

- `checkpoint/` reviews P10C without rerunning its 60-run cohort.
- `historical-106-waiters.json` exhausts the original sealed P10C population.
- `failing-first.log`, `admitted-map-failing-first.log` and
  `transport-window-failing-first.log` preserve genuine pre-fix failures.
- `setup-*` logs record fixture mistakes, not production defects.
- `pre-transport-*` captures are excluded because development continued.
- `accepted-mgpusim-all.log` is the failed intermediate identity regression;
  `*-final/` and their candidate manifest belong to that intermediate source.
- The earlier `transpose-pilot/`, `fir-control/` and corresponding replays are
  development evidence, not accepted comparison samples.

No historical P10A/P10B/P10C dataset is overwritten. No timing from another
executable is pooled into the accepted comparison. Shadow and migration-only
preserve their original nonexecution/action-mask semantics, including intentionally
unexecuted pending mappings; these are not completed physical prefetches.
