# P10J evidence

This directory separates retrospective monitoring attribution, real application
measurements and controlled native regressions. Nothing here supplies online
counts or decisions to LIBRA.

- `checkpoint/`: verified P10I checkpoint `868a2450d3c258bea2ca9b4551359fd4e576b854`.
- `audit.py`, `p10i-decision-ledger.json`, `p10i-prediction-contexts.json`,
  `p10i-evidence-summary.json`: all 320 original decisions and 64 original
  prediction contexts, joined to actual lookups, completions and monitor reports.
  `crosscheck-summary.json` checks the three other preserved detailed P10I pilots.
- `plan.json`, `freeze.json`: the two declared candidates and final source,
  executable, policy and hardware seal. The accepted binary SHA256 is
  `93bdb15ae3d955898c36a7f7c57a6f53f028efad7ddae13532ec8a6eeb9bedee`.
- `pilots/`: four completed correctness pilots. `evaluation/`: twenty completed
  independent measurements, five each stock, visibility, global and early.
  `commands.json` records exact arguments, exit status and executable hash;
  `PASS.json` records matched useful work, cold native placement and outputs.
  These measurements use the original DMA path, not the P10I certificate.
- `evaluation-analysis/measurements.json` and `timings.json`: all accepted raw
  times, accuracy denominators, decisions, native outcomes, traffic and timing
  unions. `application-times.png` shows every raw time, median and range.
- `workload-evidence.json`: all 64 shared pages, three real GPU users per page,
  actual per-GPU/CU useful work and the independently reconciled remote cache-line
  reuse. Participation is not a cycle-utilization metric.
- `cohort-migration-ledger.json`, `cohort-decision-dispositions.json`: every
  migration proposal and terminal outcome in the accepted cohort, retaining
  original PPC requests, native identities and current bindings. Rejections are
  not counted as copies. `representative-migration-timelines.json` retains all
  fourteen completed run-1 operations, first demand, useful progress and source
  evidence. The run-3 early ledger includes the real non-requester destination.
- `bank-unknown-decisions.json`: the nine later unknown decisions in this new
  cohort, separate from P10I's 320. Earlier unmonitored completions are not
  counted retroactively.
- `validation-all/`, `validation-replay/`, `control/`: final command journals,
  actual outputs, expected BLOCKED capability failures and original positive
  FIR/control regressions. Passing ordinary suites do not prove recovery or
  full-aperture routing.

Failing-first logs and incomplete development captures are retained. In
particular, `pre-virtual-drain-fix/` belongs to an older executable and is
excluded from every accepted timing/accuracy cohort. The preserved Ginkgo
`-count=5` package invocation error is a harness error, not a passing regression;
the final package race run uses `-count=1`, while focused new cases run repeatedly.

## Reproduction

Run from the repository root. The scripts use the established environment
`GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local GOMAXPROCS=2` and existing
P8S/P10G/P10H scorers. Go sources must match `freeze.json`. Simulation processes
run sequentially; the four modeled GPUs retain 4 GiB each and default hardware.

```sh
python3 results/libra/p10j/audit.py
# For a new evidence destination only: run.py freeze creates a new seal.
python3 results/libra/p10j/run.py pilots
python3 results/libra/p10j/run.py evaluation
python3 results/libra/p10j/analyze.py evaluation
python3 results/libra/p10j/compact.py
python3 results/libra/p10j/validate.py all
python3 results/libra/p10j/validate.py replay
python3 results/libra/p10j/control.py
```

Existing sealed simulation runs are checked and reused, never overwritten; the
freeze command deliberately rejects an existing seal. Use a separate
evidence destination when collecting a new cohort. Detailed compressed requests,
pipeline/native captures and executables are local evidence, not Git content.
The review path list and inventory identify the intended compact files; unrelated
user changes and historical datasets are outside that list.
