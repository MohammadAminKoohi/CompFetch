# P10K reproducibility and evidence

Final source/executable seal: `freeze.json`. P10J checkpoint:
`e65df79d7837a6966d070ae4dedacc53e29ef39f`. All accepted native applications
use executable SHA256
`522245d568a1dfe1ea3ad06e01cd04ff26368135415999e2d75e528de342b57b`.
The supported global mode remains default. `-page-selective` is explicit,
mutually exclusive with `-early-restart`, and restricted to the verified serial
two-/four-GPU topology. Algorithms, hardware, ISA and computation are unchanged.

Run from the repository root with Python3. The Go journals record module cwd,
arguments, cache/toolchain settings, expected capability failures and exits.
Existing P8V/P10D/P10J replay/metric adapters remain dependencies; no alternate
accuracy definition is introduced here.

```sh
python3 results/libra/p10k/validate.py
python3 results/libra/p10k/run.py pilots
python3 results/libra/p10k/score.py pilots
python3 results/libra/p10k/run.py evaluation
python3 results/libra/p10k/score.py evaluation
python3 results/libra/p10k/replay.py
python3 results/libra/p10k/control.py
python3 results/libra/p10k/attribution.py
MPLCONFIGDIR=/tmp/libra-p10k-mpl /tmp/libra-p10h-plot-venv/bin/python results/libra/p10k/plot.py
python3 results/libra/p10k/finish.py
```

These scripts verify existing completed runs before reusing them; they refuse
to overwrite incomplete captures or mix a different executable/source seal.
For a new cohort, use a separate evidence directory and freeze a new binary;
do not delete or silently regenerate the accepted records. `run.py freeze`
builds the executable only for a new empty cohort. Full Go-suite commands and
logs are separate in `full-suite-commands.json`, `akita-all.log` and
`mgpusim-all.log`; they are not rerun by `finish.py`.

- `pilots/commands.json`: five complete correctness/trace pilots.
- `evaluation/commands.json`: 25 sequential matched measurements.
- `evaluation-analysis/measurements.json`, `timings.json`: all raw times,
  per-run accuracy/coverage denominators, traffic, ownership/capacity and stages.
- `native-action-ledger.json`, `native-rejections.json`: actual native token,
  original decision/request/provenance, binding and source-retirement evidence;
  every rejected migration is stationary and remains ineligible.
- `pilots-analysis/*-overlap.json`: exact actual PMC command/complete-copy ACKs
  and original useful CU requests strictly inside copy/isolation intervals.
- `RDMA-page-and-root-attribution.json`: per-page physical RDMA accounting,
  original vector-operation joins through recorded retry ancestry and the
  attribution limits of comparing policy-driven application executions.
- `matched-native-actions.json`: controlled identical-action mechanism results,
  extracted from the final `validation/selective-native-race.log`; no online
  policy predictions or application performance are inferred from this fixture.
- `validation/commands.json`: 16 commands, including the two explicit expected
  BLOCKED capability failures. `replay/PASS.json`: three exact live/offline
  comparisons, seven state/stream/audit checks each.
- `control/`: unchanged one-tap FIR, original FIR2/4 references through the
  validation journal, Transpose and Convolution CPU checks. Single-run controls
  are not a repeated performance cohort.

`review-paths.txt` is the explicit intended review whitelist;
`review-inventory.json` hashes its content files without self-hashing the
manifest. It excludes executable, PNG duplicates, compressed traces/actions/
requests, raw per-run captures, pending-state dumps, historical datasets and
the excluded first sealed cohort. The two SVG figures are the accepted figures.
No P10K files are staged or committed automatically by these scripts.

`pre-certificate-final-cohort/` preserves the earlier sealed binary's excluded
cohort and fail-closed isolation diagnostic. Root development logs preserve
failing-first and setup failures, explicitly separate from final PASS evidence.
The rejected Convolution width128 invocation is retained with its separate
exit record; width126 is the accepted original-application control.

The pre-existing deletion of `results/libra/RAW_EVIDENCE.md` and unrelated user
files are preserved and excluded. General post-control recovery and
full-aperture routing remain BLOCKED. Historical Phase3 remains PARTIAL.
Stop after Phase10K.
