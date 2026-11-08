# Phase 9I evidence

Gate: **PARTIAL — corrected migration synchronization; source reuse BLOCKED**.
P9H checkpoint: `7f5e49ce5e641b2d7dfb8fc92feee139e9c2b3b3`, branch LIBRA.
No P9I commit is authorized or created.

- `checkpoint/`: original status, reviewed P9H hashes, commands and independent validation.
- `failing-first.log`: genuine original late-write snapshot assertion failure.
- `receipt-failing-first.log`: superseded CU receipt incorrectly counted as logical completion.
- `final-focused-five.log`, `final-native/`, `final-active/`: actual 4-GPU snapshot/ACK/waiter/data/capacity checks repeated five times; enabled-path incomplete copy and remaining source-PMC stale-read blocker. Controlled safety stimuli, not benchmark evidence.
- `regressions/commands.json`: separate full suites, races x5, FIR2/4 and expected FAIL/BLOCKED capability commands. Ordinary diagnostics passing do not complete those capabilities.
- `final-checks/commands.json`: last-source native/receipt races and separate final full module suites.
- `workloads/plan.json`, `freeze.json`, `*-command.json`, `verified.json`: six fixed source-frozen original real-kernel runs, complete capture, original initialization and verified computation. `*-off` means existing active P9B synchronization, not stock OFF. `*-on` enables P9I physical quiescence. Three profiles, one matched pair/profile; not a performance distribution.
- `analysis/`: exact logical retry chains, useful data signatures, per-epoch native controls/times/actual 4096-byte copies and PPC confirmation; offline future-demand use is verification only.
- `replay-commands.json`, `replay-{two,pairs,shared}-on/`: existing full original P3→MMP→estimator→PPC live/offline equivalence, no alternative replay system.
- `preservation.json`: original algorithms/dependencies/known capability sources unchanged; workload binary source freeze and later test-only additions distinguished.
- `intended-files.json`: exact source/test/report/script inventory; excludes unrelated files and the pre-existing RAW_EVIDENCE.md deletion.

Reproduction from repository root:

```
python3 results/libra/p09i/run-checks.py
python3 results/libra/p09i/run-final-checks.py
python3 results/libra/p09i/run-workloads.py
python3 results/libra/p09i/analyze.py
python3 results/libra/p09i/verify.py
```

Use a fresh evidence destination or preserve the previous output before rerunning
these commands. Exact saved argv include working directories, environment and
exit codes. Workload sources were frozen before final additional native test
assertions; all post-freeze Go differences are tests only.

`workloads-first-incomplete/` preserves the original real-kernel observation
failure, not a successful experiment. `workloads-before-final-queue-check/` and
`replay-two-on-before-final/` are superseded development evidence. Setup/format
errors are preserved separately and are not counted as safety assertion failures
or successful validation. Only final `workloads/` is used in final comparisons.

No binaries, bulk traces or unrelated files are staged/committed. Raw data may be
stored with lossless gzip compression; compression manifests preserve original
SHA-256 and byte count. No negative result is discarded.
