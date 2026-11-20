# P10G evidence

Accepted experiments use `freeze.json` and only `pilots/` and `evaluation/`.
`pre-*`, `development/`, and earlier source-specific debug logs are preserved
counterexamples/development, **not** timing samples for the accepted executable.
The source seal rejects mixed versions. There is no favorable-run selection.

Reproduce from the recorded source using `python3 run.py freeze`, then
`python3 run.py pilots`, `python3 evaluate.py pilots`, `python3 run.py evaluation`,
and `python3 evaluate.py evaluation` in this directory (absolute paths are also
supported). Every simulator invocation is sequential and recorded with its exit
code and executable SHA256. Existing directories must first be preserved under
another name; the runner refuses to overwrite an incomplete capture.

`plan.json` fixes the original four-GPU FIR computation, cold placement, hardware,
policy, four modes and five repetitions. The final reports use whole simulated
execution times. Wall-clock process durations in the command journals are not
GPU performance results. Detailed first global/early streams support exact
live/offline state replay. Raw per-run outputs retain all native and PPC outcomes,
logical requests, CPU reference verdict and initial/final capacity.

Native controlled fixtures are separate from genuine ISA results. Large native
JSON receipts may be stored losslessly as `.json.gz`; the compression manifest
records hashes of the original bytes. No controlled action is scored as an
online policy-generated prefetch. Unsupported capability failures are classified
separately from ordinary passing test suites.
