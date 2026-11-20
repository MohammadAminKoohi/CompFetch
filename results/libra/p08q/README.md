# P8Q evidence

**P8Q MEASURED, bounded Tier-1 PTE-only.** Actual modeled local count evidence
and genuine Tier-1 visibility faults cause original MMP/PPC decisions to complete
real mapping operations. Active streaming is faster than visibility-enabled
controls, slower than stock OFF. Not paper reproduction or hardware interrupts.

## Authoritative artifacts

- `checkpoint.json`, `initial.json`, `initial-git-status.txt`: fresh audit and
  reviewed P8P SHA `0da609a9e06710123d1f0b69d0394a94482ffc32`.
- `checkpoint/commands.json`, raw logs:22 successful groups plus3 unchanged
  failing lifecycle capabilities before the P8P checkpoint.
- `opportunity-before-code.json`, `opportunity-fir-65536/`,
  `opportunity-offline.log`: original read-only trace/opportunity check. Offline
  synthetic triggers are explicitly diagnostic, never online evidence.
- `workload-freeze.json`: initial undertraining diagnosis and one structural
  enlargement from16 to64 streaming page tiles, costs/placement/predictor fixed.
- **`validated/`**:90 final independent processes;5 per pilot mode,10 per
  streaming mode. Six modes:OFF,visibility,count shadow,active PTE,counter off,
  prediction off. `plan.json`, exact `commands.json`, `all-trials.csv`,
  `timing-summary.json`, `verification.json` preserve every run/ratio.
- Per-run config/workload/run JSON: CPU correctness, identical useful work,
  native page bindings, original handoffs, physical outcome/timing and per-page
  later-demand use. All trials keep streaming policy/action audits; trial1
  additionally keeps full gzip P3 trace and CU request ledger. Capture-free
  repetitions retain live parser/state/count/completion assertions, not a fake
  complete trace file.
- `validated/causal-validation.json`, `causal-validation-final.log`: independent
  native identity/generation/completed-hit/sample/owner-estimate/original
  Prediction/PPC/native receipt and later-demand reconciliation;90 PASS.
- `validated/stream-count-shadow-1/shadow-replay-equivalence.json`: original
  parser/MMP/estimator/PPC/counter same-stream replay matches all component
  summaries and entire pipeline audit SHA. No physical outcomes synthesized.
- `validated/binary-*.json`: final executable start hash, current-source rebuild
  parity and unchanged executable. `source-freeze.json` inventories15 Go files.
- `validated-regressions/`:25 exact command groups;22 success,3 expected
  FAIL/BLOCKED lifecycle capabilities. Full Akita/MGPUSim, races, five physical
  repeats, five FIR2 and five FIR4 all PASS within the documented scope.
- `final-counter-race.log`, `controlled-count-map-first.log`: focused
  counter/parser/owner-report/retention/identity tests and actual native timed
  map with real counts but explicitly synthetic controlled-test trigger.

Interpret counts carefully:26 completed mapping requests are **16 new proactive
services**,9 demand joins and1 already-Ready redundant request. Fifteen of16 new
prefetches are subsequently used and timely; accuracy15/16, not16/17 or
26/26. RDMA data traffic is unchanged. The4096 pilot still performs0 actions.

## Development evidence retained, excluded from final performance

- `stream-shadow-first/`: initial16-page diagnostic, one initial tile per CU,
  insufficient same-CU learning; not a tuned positive benchmark.
- `stream64-active-first.log`: explicit finite registration bound rejection
  before control; larger workload uses supported512 registration bound.
- `stream64-active-second/`, `stream-opportunity-causal-blocker.json`:48 real
  count-bearing predictions but missing owner estimates;31 unique remote future
  pages have retrospective lead. No future events were supplied to the policy.
- `long-monitor-before.log`: failing-first regression for an old resident
  monitor whose LastVPN advanced past the matching threshold; fixed without
  changing learning or rotating the monitor. Repeated repaired tests preserved.
- `owner-bridge-real-first/INCOMPLETE`: actual operations occurred, but report
  decoding wrongly tried to reconstruct live Port interfaces from JSON.
  Scalar-only report decoding corrected; incomplete run not claimed successful.
- `owner-bridge-real-fixed/`: complete development positive, prior to final
  cohort freeze; its raw metrics are not pooled into final timing statistics.
- `paired/COHORT_SUPERSEDED.json`: preliminary overlapping runner used a shared
  temporary binary path that was replaced by the final build. Its mixed-source
  cohort is excluded completely from pooled conclusions. All raw files remain.
  Final `validated/` was built last, never overwritten and independently
  source/hash verified. New scripts isolate and check binary paths.
- `host-runtime-single-core/`: separate host GOMAXPROCS diagnostic, not included
  in final timing cohort. The authoritative environment uses the unchanged
  default host runtime, local toolchain and readonly dependencies.
- Earlier log-only build/path/analyzer errors remain diagnostics, not successful
  simulator evidence. In particular the first causal auditor omitted the valid
  prior-original-prediction source-estimate path; repaired audit checks both
  causal report and original-prediction paths strictly.

## Reproduction

From repository root, choose **fresh** output directories:

```bash
python3 results/libra/p08q/run-final-workload.py --out results/libra/p08q/new-run
python3 results/libra/p08q/analyze-validated.py results/libra/p08q/new-run
python3 scripts/libra-phase8.py --out results/libra/p08q/new-tests --final --lifecycle
python3 scripts/libra-phase8-analyze.py results/libra/p08q/new-tests
```

Exact focused race/source commands and dependency hashes are in the final
verification/command metadata. Shadow replay from `mgpusim/`:

```bash
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local go run -mod=readonly ../results/libra/p08q/replay-shadow.go ../results/libra/p08q/validated/stream-count-shadow-1
```

Large new raw regression `physical.json`/JSONL and opportunity traces are
losslessly gzip-compressed after their analyses. `compression-index.json`
records original paths/bytes/SHA and compressed paths/SHA with verified
roundtrip. No historical phase directory was compacted or overwritten.
Restore only if a tool requires uncompressed names:

```python
from pathlib import Path
import gzip, hashlib, json
base = Path("results/libra/p08q")
for row in json.loads((base / "compression-index.json").read_text()):
    raw = gzip.decompress((base / row["compressed"]).read_bytes())
    assert hashlib.sha256(raw).hexdigest() == row["raw_sha256"]
    target = base / row["original"]
    assert not target.exists()
    target.write_bytes(raw)
```

No artifacts are speedup claims relative to the paper. P3/P7C/full P8 stay
PARTIAL; source retention, pinning, fail-stop and the three failing capability
tests remain. No P8Q commit or Phase9 execution is authorized automatically.
