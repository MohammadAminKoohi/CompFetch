# P8T evidence

Gate: PARTIAL; no real-kernel migration or stock-baseline speedup.
Reviewed P8S checkpoint3501640c960a095df5028c82fea05ea7a35c9c7b.
T code remains uncommitted. Original historical evidence is preserved.

- `checkpoint/`: fresh pre-checkpoint suites, S executable/source hashes, source review and exact original analysis/replay verification.
- `regressions/commands.json`:22 successful groups plus3 original failing/BLOCKED lifecycle commands; complete raw logs.
- `focused-commands.json`, `connected-focused-final.log`, `focused-race-repeat.log`: new test inputs, race repetitions and outcomes.
- `controlled-final/`, `control-summary.json`, `control-repeated-times.json`: actual CU/native copy cases, explicitly synthetic triggers, no kernel-speedup claim.
- `workload-final/commands.json`, `measurements.json`, `verified.json`:24 real FIR processes, all raw times, full representative captures, exact matched state/output assertions.
- `analysis/`: full-ROI distinct prediction/PTE/data/coverage denominators and causal VPN35 timelines.
- `offline-maintenance*/`: fixed original stream sensitivity; four post-repair repeats are byte-identical in complete audit and all component outputs.
- `live-replay-100000/`, `live-replay-400000/`: exact full original live/offline audit/component equality.
- `transpose256/`: three correct OFF/trace controls; active registration BLOCKED in `transpose-blocker.log`.
- `opportunities/`: trace hashes and original P6 replay diagnostics; synthetic modes are explicitly separate.
- `requester-cu8-local-population.json`: local versus remote completed-request audit, not online count injection.
- `files-changed.json`, `source-review.json`, `final-verification.json`: implementation inventory and final gate checks.

From repository root, use the existing cached Go1.22.2 toolchain/dependencies:

```text
python3 scripts/libra-phase8.py --out <fresh-regression-directory> --final --lifecycle
python3 results/libra/p08t/run-workloads.py --out <fresh-cohort>
python3 scripts/libra-phase8t-analyze.py --cohort <cohort> --out <analysis>
python3 results/libra/p08t/characterize-workloads.py
```

To reproduce fixed-stream maintenance, from mgpusim/:

```text
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go build -mod=readonly -o /tmp/libra-p08t-replay ../results/libra/p08t/replay-maintenance.go
/tmp/libra-p08t-replay ../results/libra/p08s/workload-final/count-shadow-1 100000 ppc <fresh-output>
```

Other exact cwd/argv/period/scope values are in each command manifest. Reports:
`docs/libra/08T-count-recency-and-maintenance.md`, `08T-workload-selection.md`,
`08T-performance-results.md`. All predeclared raw timings are preserved.

Large repeated historical-format captures are losslessly compressed; `lossless-compression.json`
records original path/byte length/SHA256 and compressed path. `gzip -dc <compressed>` restores
exact original bytes. The generic physical.json Final field is serialized before legacy fixture
cleanup; use correlated native epoch committed snapshots/outcomes, not that default field,
for migration ownership evidence, as documented in the performance report.
