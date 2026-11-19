# P10P reproducibility and evidence

Final acceptance is pending. Both complete Go suites,34 regression commands and
two exact replays pass on the final source; all15 matched measurements and scoring
have completed. Final aggregate presentation and report acceptance remain pending.
Consult the integrated report for current status.

The fixed plan is `preflight-plan.json`; `freeze.json` seals the original ISA,
Go sources, executable and environment. `run.py` permits only sequential large
processes and checks exact CPU outputs, useful request identity and cold placement.
`finish_experiments.py` fails closed on a failed gate and never fabricates retries.

Reproduction from the reviewed source uses:

```sh
python3 results/libra/p10p/run.py freeze
python3 results/libra/p10p/run.py pilots
python3 results/libra/p10p/finish_experiments.py
python3 results/libra/p10p/cost_summary.py
python3 results/libra/p10p/summarize.py
/tmp/libra-p10h-plot-venv/bin/python results/libra/p10p/plot.py
python3 results/libra/p10p/accept.py
```

Use a fresh evidence directory when reproducing; existing sealed evidence is never
overwritten. The source paths and fixed workload remain identical. The gate will
resume only completed commands belonging to the same executable and exact argv.
A fresh full cohort has three pilots followed by fifteen measurements; original
application controls and full regressions precede performance acceptance.

`migration-timelines.json`, `timing-summary.json`, the original first-touch and
learning/report joins describe **sealed historical P10O**. Files prefixed
`pilots-` or `evaluation-` describe the final P10P executable. Independent native
cost fixtures do not use FIR's future access stream or change policy inputs.

`development/` contains preserved excluded prototypes, incomplete processes and
pre-correction pilots. They are not accepted performance samples. No large raw
traces, binaries, historical archives or unrelated user changes belong in the
review paths. Original P10O data is retained unchanged.
