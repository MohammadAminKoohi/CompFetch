# Phase 8R evidence

Gate: **P8R PARTIAL**. Reviewed P8Q checkpoint:
`b437b17a2d6bf782cd9503e95067c475668a0751`.
P8R does not change production simulator/policy code or claim stock speedup.

Read `docs/libra/08R-performance-fidelity.md` and
`docs/libra/08R-migration-feasibility.md` from the repository root.

## Evidence map

- `checkpoint/review.json`: fresh P8Q review, source/build parity,90-run audit,
  exact original raw median inputs and checkpoint exclusions.
- `checkpoint/regressions/commands.json`:22 successful regression groups and3
  **failing/blocked** lifecycle tests. Includes both full suites, old repair/
  policy/replay/active/race tests and five original FIR verifiers perGPU count.
- `checkpoint/extra-commands.json`: focused counter/Figure8/maintenance races,
  byte-identical source rebuild and exact same-stream shadow replay.
- `final-regressions/`: both full suites after new diagnostic tests, plus final
  reviewed MGPUSim rerun. All required old assertions remain passing.
- `final-diagnostics-five-race.log`: two integrated diagnostics ×5, passing
  actual stationary/unified boundary and remote-cache reuse assertions.
- `blocked-moving-visibility.log`: new tagged missing-capability test FAILS,
  because stationary visibility cannot admit a migration-eligible unified page.
  This failure blocks the dependent real-workload migration attempt.
- `boundary-first.log`: a development-only Go test field-name compile error;
  corrected without any production change. Not a simulator correctness failure.
- `analysis/`: per-page counts/owners/bindings/opportunities, original PPC cost
  inputs, duplicate full-proof owner reports, demand-created Ready evidence,
  hypothetical overlap/queue/serialization sensitivities and complete ROI times.
- `analysis-unit.log`: six small analytical function tests pass. These are not
  hardware or GPU performance tests.
- `matched/`:12 new independently executed real-kernel processes; original
  input/placement, costs, output hashes, causal pipeline/action audits, all raw
  times, useful/timely mapping counts and traffic. Three modes of control plus
  active PTE; no migration operation is claimed. Full representative address
  streams remain in P8Q rather than being duplicated here.
- `commands.json`, `files-changed.json`, `final-verification.json`: exact test
  scopes, all changed code/docs/helper paths and conservative final gate.
- `lossless-compression.json`: original byte lengths/SHA256 for109 large
  **new-task** physical/incomplete JSON captures stored as gzip. No older evidence changed.

The three original tagged lifecycle tests continue to fail for physical-frame
retirement, repeated movement and post-control recovery. Never call their
expected exits passing implementations. Normal diagnostic tests assert safe
rejection/disjoint service behavior; they do not implement the missing capability.

## Reproduction

From the root, use fresh output directories for simulator runs:

```bash
python3 scripts/libra-phase8.py --out results/libra/p08r/new-regressions --final --lifecycle
python3 scripts/libra-phase8-analyze.py results/libra/p08r/new-regressions
python3 scripts/test_libra_phase8r_analysis.py
python3 scripts/libra-phase8r-analyze.py --out results/libra/p08r/new-analysis
```

`run-matched.py` is the exact fixed12-run task driver. It deliberately refuses an
existing `matched/` destination and uses the verified frozen executable produced
by `checkpoint/revalidate.py` **before the Git checkpoint**. For a repeat on this
workspace, change only its output-directory literal to a fresh path. Do not reuse
a concurrent executable filename. Preserve SHA verification. For a fresh source
build after committing, the existing P8Q `run-final-workload.py` builds/freezes a
new executable per cohort and repeats the full90-run experiment; Git build
metadata can change its digest even when production file contents are identical.
The historical checkpoint's byte-parity assertion is not expected to survive a
different embedded Git revision. P8R re-audited the90 runs and added12 new runs.

From `mgpusim/`, set the local environment and run:

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go test -mod=readonly -count=5 -race -v -run '^TestP8R' ./research/libra
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go test -mod=readonly -count=1 -tags=libra_moving_visibility_experimental -v -run '^TestP8RRequireUnifiedVisibility$' ./research/libra
```

The second command must currently exit1 with the precise BLOCKED message.
The existing complete Go suites run separately from `akita/` and `mgpusim/`:
`go test -mod=readonly -count=1 ./...`.

The analysis never calls MMP to generate new predictions, changes PPC, or drives
online decisions. Its future-aware oracle is a fixed-trace service/traffic bound,
not simulated execution time or paper performance. CPU/notification/header costs
are hypothetical, and callback totals are not hardware interrupt counts.

Large new physical captures are lossless gzip. The original analyzer reads both
plain `physical.json` and `physical.json.gz`. For another consumer:

```python
import gzip, json
with gzip.open("path/to/physical.json.gz", "rt") as source:
    physical = json.load(source)
```

No ZIP, executable, downloaded dependency, parameter search, source-frame release,
unpinning, scheduler change or Phase9 implementation was created in P8R.
