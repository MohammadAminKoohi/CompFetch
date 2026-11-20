# P10A evidence

See `docs/libra/10A-four-gpu-benchmark-suite.md` and
`docs/libra/10A-correctness-and-results.md` from repository root.

- `experiment-plan.json`, `plan-amendment.json`: frozen inputs and justified
  original-FIR/capacity amendments; no hardware/policy parameter search.
- `evaluation/`:90 valid complete runs, command/exit metadata, all raw timings,
  CPU hashes, identical-work verification, native/PPC and logical CU ledgers.
  Repetition1 retains detailed P3 traces; later repetitions retain compact data.
- `analysis/`: per-run metrics with exact denominators, bounded compact-order
  uncertainty, native mapping ledger and every paired runtime difference.
- `representative-validation/`: final native event-cursor captures and six exact
  replay comparisons using the existing P8V checker. `build.json` proves the
  sole post-timing Go change is read-only audit serialization. The90 measurements
  remain associated with `source-freeze.json` and its executable hash.
- `shared-regression/`: current real four-GPU independent pairs,62 physical4KiB
  migrations and source releases, verified output and actual native epoch data.
- `regressions/`, `final-source-checks/`: exact test/race/FIR argv and exit codes.
  Experimental recovery/AT-fence/routing failures are separate capability tests.
- `checkpoint/`: P9J entry review and fresh validation before checkpoint.
- `unified-pilot/`, `replicated-fir-blocked/`: incomplete original preflight
  reproducers. They are excluded from all benchmark statistics.
- `initial-pilots/`, `replicated-pilots/`, `pre-capacity-large-pilots/`: preserved
  development preflights, not extra repetitions in the final cohort. Their
  configurations identify the earlier replicated FIR schedule explicitly.
- `replay-before-boundary-fix/`, `replay-after-terminal-fix/` and
  `replay-native-boundary-counterexample.json`: unmodified failing causal evidence.
- `source-inventory.json`, `final-verification.json`: intended files and final gate.

Reproduce in a **fresh output directory**, from repository root, with local
Akita/MGPUSim dependencies unchanged:

```bash
export LIBRA_P10A_RESULTS=/tmp/libra-p10a-reproduction
python3 results/libra/p10a/run.py pilots
python3 results/libra/p10a/run.py large-pilots
python3 results/libra/p10a/run.py evaluation
python3 results/libra/p10a/analyze.py
```

Scripts reject existing workload directories. Paths/env affect host recording
only. `regressions.py` records scoped module tests and expected capability exits;
`validate_replay.py` documents the final recapture and exact-checker commands.
Those archival verification scripts intentionally validate the recorded cohort
and checkpoint, rather than silently replacing it with a new experiment.

No binaries, bulk traces or archives are intended for Git. Retain scripts,
reports, fixed definitions and compact review manifests when checkpointing.
