# P10L — read-only utility audit

This phase uses the accepted P10K executable/data, not a new performance cohort.
P10K checkpoint: `8efa3dfb3f6f75fd1b961fd0c41a6796fa21ac2d`.
Accepted executable SHA256:
`522245d568a1dfe1ea3ad06e01cd04ff26368135415999e2d75e528de342b57b`.
Global remains default; early/page-selective execution remains opt-in.
No Go production, algorithm, policy, allocation, hardware or ISA change.

Run from the repository root, preserving the existing P10K captures:

```sh
python3 results/libra/p10l/audit.py
python3 results/libra/p10l/crosscheck.py
python3 results/libra/p10l/synthesize.py
python3 results/libra/p10l/monitor-patterns.py
MPLCONFIGDIR=/tmp/libra-p10l-mpl /tmp/libra-p10h-plot-venv/bin/python results/libra/p10l/plot.py
python3 results/libra/p10l/validate.py
python3 results/libra/p10l/finish.py
```

The analyzer imports the existing P10K/P10J/P8S scoring adapters, preserving
birth/requester identity, excluded initiating pages, strict event ordering and
valid grant/data-use lifetime. It verifies against recorded state/outcomes;
it is not an alternate predictor, estimator, coordinator or online data source.
Original full event streams are not edited or reordered.

- `unique-candidates.csv`: all 1,747 unique lifetimes, classification, original
  source/way/monitor/binding and referenced decisions/learning events.
- `candidate-instances.csv`: all 2,046 original instances with native owner/PA/
  version, original event/request, CU, monitoring birth/generation, historical
  stride paths and valid count provenance. Deduplication does not lose instances.
- `18-speculative-migrations.csv`: every original speculative copy, source/
  requester/destination, selected estimate, prediction/Resume/queue/isolation,
  real PMC command and full-copy ACK IDs/times, commit/Finish/release and use.
- `speculative-PTE-services.csv`: every one of 724 new speculative services;
  request/ACK and grant generation/PA, lifetime, native service, issue queue,
  first demand, actual last completion and use. Ready/join/initiating services
  remain excluded. Last-start and last-completion requests are kept distinct.
- `policy-outcome-axes.json`: nonexclusive native/deferral flags over unique
  candidates, separate from exclusive temporal classes.
- `stride-and-counter-provenance.json`: every selected/source count matches
  actual qualifying same-CU/generation units; original learning examples.
- `learning-full-trace-crosscheck.json`: all 400 learning mutations independently
  joined to the existing full selective pilot; every source/VPN/request agrees.
- `page-demand-versus-RDMA.json`: 128 page/destination lifetimes, original roots,
  physical services and MLP, with explicit cache-task observability limits.
- `PTE-and-native-costs.json`: actual per-run disjoint elapsed and native service
  partitions. Native occupancy overlaps GPU computation and is not app stall.
- `runs/*/queue-partitions.json`: disjoint measured service behind each individual
  queued action. Queue waits overlap across actions; never sum them as slowdown.
- `runs/*/page-local-waits.json`: actual A-page logical arrivals inside closed
  epochs, all completing after Finish under the authoritative owner.
- `validation/commands.json`: both complete suites, relevant fresh races,
  original reference checks, explicit BLOCKED capability failures and three
  exact live/offline replays; `checkpoint/` contains the fresh P10K review races.

Detailed derived per-run JSON retains the complete contexts and native records
for local inspection/reproduction. The review whitelist prefers normalized
ledgers and small evidence, excluding duplicative large derived JSON, PNG
figure duplicates, original compressed captures, executable and old datasets.
Only two SVG figures are accepted. Sealed P10K data and excluded cohorts remain
untouched. P10L analysis setup errors are preserved as development logs; they
are not simulator regressions or passing checks. The validation harness's
initial replay-boundary-name collision is also separate from native outcomes.

No new application performance process or input search was needed. The native
unit/race and original CPU-reference executions are required regression checks,
not new policy/performance samples. No current-phase files are committed or
staged automatically. The unrelated RAW_EVIDENCE.md deletion remains excluded.
Stop after P10L; recovery/full-aperture stay BLOCKED and P3 stays PARTIAL.
