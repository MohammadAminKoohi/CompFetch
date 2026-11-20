# Phase10O reproducibility

The prior P10N inventory (283 hashes,285 Git paths), final binary/source seal and
focused native/counter tests were checked before checkpoint `ec3f1bf`.
`checkpoint-p10n-focused.log` is fresh; historical cohorts were not rerun.

`preflight-plan.json` declares524,288 infeasible with the original retained
recorder, and one smaller candidate65,536 BEFORE policy execution. This is four
times actual original FIR work, not padding or monitor training. Hardware,
initial placement contract, original kernels and all original LIBRA algorithms
are preserved. Existing16,384 and one-tap controls remain available.

The failed development recordings and resource stops remain under development/;
none is an accepted performance measurement. Each fresh run directory is unique.
`freeze.json` seals the final executable and every Go/module source. The opt-in
no-retention memory profile is matched in all three primary configurations.

Commands (from repository root):

```
python3 results/libra/p10o/run.py freeze
python3 results/libra/p10o/run.py pilots
python3 results/libra/p10o/learning.py results/libra/p10o/pilots/1-uncacheable-gpu-selective
python3 results/libra/p10o/run.py evaluation
python3 results/libra/p10o/score.py pilots
python3 results/libra/p10o/score.py evaluation
python3 results/libra/p10o/investigate.py
python3 results/libra/p10o/validate.py
```

Each stage requires its predecessor's seal/acceptance and refuses to overwrite
an existing incomplete run. Large simulator processes must remain sequential.
GOMEMLIMIT is a host Go-runtime memory target; modeled4GiB/GPU is unchanged.
Full ancestry, every logical attempt, unused candidates/actions and native ACKs
remain accounted. Recorder Close is called only after CPU output and all native
CU attempts have completed; it releases no native request or physical resource.

Bulk compressed captures/binaries and unrelated changes are excluded from the
review whitelist. General recovery and full-aperture routing remain unsupported;
historical Phase3 remains PARTIAL. No paper-equivalent speedup claim is implied.

The second source correction removes the inherited global prepared-kernel
admission gate ONLY in healthy page-selective epochs. DMA and global/early
contracts remain. Failing-first unit and old-source-overlay native ISA tests,
plus independent/migrating input/no-retention native races, are retained.
`development/before-selective-launch/` contains the complete before-fix pilots,
replays, regressions and interrupted unaccepted cohort. Final timings must use
the revised freeze; before-fix pilot times are diagnostic only.

Additional bounded offline joins:

```
python3 results/libra/p10o/work.py RUN
python3 results/libra/p10o/learning_roles.py RUN
python3 results/libra/p10o/candidates.py RUN
python3 results/libra/p10o/candidate_opportunities.py RUN
python3 results/libra/p10o/remote_pages.py RUN
```

Run the large P8S scorer and exact replay sequentially; together their retained
identity ledgers can exceed the host budget. Full pilot detail JSON is a local
raw artifact, not compact review evidence.

`python3 results/libra/p10o/final_workflow.py` resumes final pilot scoring,
both-suite/native gates, two exact full-state replays, four original application
controls plus the declared same-executable small-bank causal control, and report/owner conservation. Only then does it publish
`feasibility.json` and run the declared15 measurements followed by their P8S
scores. Each score uses a fresh sequential process to release the preceding
diagnostic graph; definitions, requests and raw captures are unchanged.
`native_costs.py` produces final-source disjoint command-boundary partitions,
loaded memory service measurements and exact cache-child/driver-ACK joins.
These intervals are not described as additive application stall time.

The native endpoint correction wakes a blocked producer when message admission
becomes available, matching Send/CanSend, rather than waiting for unrelated
queued flits to drain. Its real endpoint/BufferedSender/link regression retains
the original512-byte write and correlated control parent; the complete source
fix also starts each newly created flit ancestry exactly once. Native FIFOs,
queue sizes and hardware service rates are unchanged. Original PCIe half-rate
assertions remain, now using two actual service clocks; an independent four-clock
quarter-rate assertion is added. The preserved test-only seal amendment is
byte-identical at the application executable level.

`development/before-endpoint-admission/` preserves the complete pre-endpoint
pilots, exact replays,27 regressions and two complete unaccepted cohort processes.
They never enter final numerical aggregates. Endpoint progress and ancestry
failing-first logs remain at the root; final comparisons require a fresh seal.
The complete final gate has29 validation commands (including full NoC races),
two fresh full-state replays and four original CPU-reference controls.

After all gates and15 complete independent measurements:

```
python3 results/libra/p10o/accept.py
/tmp/libra-p10h-plot-venv/bin/python results/libra/p10o/plot.py
python3 results/libra/p10o/launch_gaps.py
```

The two figures use accepted measurements only. `review-paths.txt` and
`inventory.json` whitelist source/tests/documentation, scripts, compact records
and raw content hashes. Full pilot diagnostic graphs, compressed traces,
executables and development recordings remain local, excluded from Git.

Final acceptance: **PASS**, with negative matched application performance.
All15 independent complete measurements, three large pilots,29 gated validation
commands, both full suites, two exact full-state replays and five controls pass.
The final executable SHA256 is
`d59d0ca068cb76c764835ff2bcc0833fa04e33ff499ce5a3a016bc2e00121e6e`.
Medians ns: visibility935,671; Tier1 1,056,785; GPU-page987,021. Active overhead
is12.94%/5.49% against matched visibility; no LIBRA speedup is claimed.

The small-bank causal plan is `working-set-causal-plan.json`. It compares the
existing16,384 input with the declared65,536 input on the SAME final executable,
not historical timings. Original-way learning and candidate scoring use genuine
L2-TLB receipts and exact full-trace event order. All original/Resume instances
remain separately identifiable; their totals reconcile with the P8S scorer.

`measurements.csv` and `accepted-summary.json` contain the complete timing and
pooled metric populations. `cohort-native-interpretation.json` retains physical
traffic per GPU, exact rejection classifications and actual observed reuse.
`native-costs/` includes disjoint post-kernel queue/output partitions. Its serial
service spans sum to that exposed pre-output interval; overlapping whole-run
native/RDMA durations are not called application stall time.

The completed native controller and allocator checks apply to every selected
copy. Per-control copy/release/capacity checks are recorded in
`control/native-accounting.json`. Current same-executable controls retain62/28
Tier1 and64/30 GPU-page copies/timely speculative copies; these populations are
separate from the16-tap bank. No policy-selected repeated move or benchmark frame
reuse is observed. Actual different-birth reuse remains in native integration tests.

The old correlation test assumed immediate success for three raw sends spaced
one nanosecond apart. Its test-only repair retains all original requests under
real backpressure with stronger exact-admission/response checks. Twenty races
pass; the application rebuild is byte-identical. Compact amendment records retain
test hashes; all failed original logs remain available under development/.

The two accepted figures are `complete-times.svg` and
`prediction-and-prefetch-utility.svg`; Matplotlib3.11.2/Python3.12.3 are recorded
in `environment.json`. Plot cache is confined to `/tmp/libra-p10o-matplotlib`.
The raw content manifest excludes no failed historical evidence from local
storage; Git review paths exclude bulk data, binaries and incomplete measurements.

Reproduction must use a fresh output directory; scripts deliberately refuse to
overwrite evidence. Existing command journals record exact executable arguments,
working directories and hashes. An individual case can be replayed by retaining
its recorded arguments and choosing a new `-out` path. Full-cohort scripts can be
copied with their plan/assets into a fresh `results/libra/` sibling directory
before freezing. Run large cases sequentially. No additional campaign starts here.
