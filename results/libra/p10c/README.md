# P10C reproducible evidence

Reviewed P10B checkpoint: `6f81cb391ff2613aff17f5b22be33ff1c68d869c`.
Definitions are frozen in `predeclared-plan.json`; no PPC/counter/hardware tuning.

From the repository root:

```
python3 results/libra/p10c/run.py freeze
python3 results/libra/p10c/run.py pilots
python3 results/libra/p10c/run.py evaluation
python3 results/libra/p10c/run.py larger-pilot
python3 results/libra/p10c/run.py larger-evaluation
python3 results/libra/p10c/analyze.py
python3 results/libra/p10c/causal_review.py
python3 results/libra/p10c/regressions.py
python3 results/libra/p10c/workloads.py
```

The runner requires fresh outputs and the sealed executable; it never overwrites
accepted runs with a different binary. Repetitions are sequential. Full traces
are retained for representative first repetitions; other runs keep compressed
CU requests, native/PPC audit and complete correctness/time records. `verified.json`
checks useful vector requests, initial placement, outputs and native lifecycle.
Historical P10A/P10B datasets remain at their original paths.

`allocation-failing-first.log` preserves genuine missing-capability assertions.
Setup mistakes are distinguished in `development-setup-errors.json`. The
`development-*` runs precede the final executable and are not measurements in
the accepted comparison. Final sources/executable are sealed in
`source-freeze.json`. The regression runner classifies recovery, asynchronous AT
fencing and full-aperture routing as failing capability requirements, separately
from ordinary passing suites. Supported native retirement/reuse/repeated movement
are tested positively.

`measurements.json`, `timings.json`, `native-mapping-ledger.json`,
`stock-native-ledger.json` and `causal-review.json` are read-only analyses.
They never provide future events or counts to the policy. A null accuracy value
means N/A (zero denominator) or explicitly bounded same-time order, not 0%.
No generated binary or large trace archive is intended for Git.
