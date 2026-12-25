# Verification Checklist — CompFetch (Executable Audit Guide)

This document gives an external review or verification agent a **step-by-step, copy-pasteable protocol** to independently verify CompFetch's Go codebase, hardware RTL, `350/350` Track A benchmark results, `105/105` Track B benchmark results, determinism, and scientific integrity claims.

Read alongside [`REVIEWER_GUIDE.md`](REVIEWER_GUIDE.md).

---

## 0. Orientation & Safety Rules

```sh
git clone https://github.com/MohammadAminKoohi/CompFetch.git
cd CompFetch
git checkout main
```

- **Authoritative ground truth**: [`results/micro27-tracka/{REPORT.md,results.csv,summary.json}`](results/micro27-tracka/REPORT.md) (`350/350`), [`results/compfetch-sw/summary.csv`](results/compfetch-sw/summary.csv) (`105/105`), [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md) (`Yosys 0.72+post` + `364/364 iverilog`), and current `akita/`, `mgpusim/`, and `hardware/sdma_filter/rtl/` source code.
- **Stale drafts (do NOT audit as current numbers)**: [`paper/main.tex`](paper/main.tex), [`paper/main.pdf`](paper/main.pdf), [`paper/generate_figures.py`](paper/generate_figures.py), [`README.md`](README.md), [`AGENT_HANDOFF.md`](AGENT_HANDOFF.md), [`COMPFETCH_SW_PAPER_REPORT.md`](COMPFETCH_SW_PAPER_REPORT.md), and [`docs/knowledge-base/micro27-rebuttal-matrix.md`](docs/knowledge-base/micro27-rebuttal-matrix.md) predate Stage 2B.
- **Non-negotiable rules**:
  1. **Never mix Track A (`CompFetch-SDMA` + `LIBRA`) and Track B (`CompFetch-SW`) numbers** in any table, speedup claim, or hardware budget.
  2. **Never delete [`TEST_INFRA.md`](TEST_INFRA.md)** (`mgpusim/tests/e2e/tier1_features_test.go` uses it to locate the repo root).
  3. **NEVER run `python3 scripts/run_micro27_tracka.py --help`** — the script parses flags manually without `argparse` and will immediately launch all 350 runs! Always use `--dry-run` to inspect jobs.
  4. **Do NOT clobber `results/micro27-tracka/`** when running spot-checks; use the non-clobbering Python snippet in Tier 4 (which calls `execute_job()` directly).

---

## Tier 1 — Fast Go Unit Tests, Race Detector & Targeted Vet (~1–2 min)

Run all five commands from the repository root:

```sh
# 1. Akita core (includes MaxPageActionHistory=32768 limit test)
go -C akita test ./...

# 2. Track A concurrency/race checks (PPC coordinator, trace ancestry, pipeline)
go -C mgpusim test -race ./research/libra/ppc ./research/libra/trace ./research/libra/pipeline

# 3. Track B physical SDMA ring, CU, emulator, ISA, and scenario runner
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment

# 4. Track B phase2 kernel/oracle/bounds unit tests (skip sequential DrainCommandQueue hangs)
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1

# 5. Targeted go vet (avoids untouched upstream compile error in dma_lifecycle_test.go:37)
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2
```

**Expected result**: All 5 commands exit `0`.

**Known pre-existing exclusions (do NOT treat as new regressions, but note in report)**:
- `mgpusim/samples/libra-performance/dma_lifecycle_test.go:37`: untouched upstream `prepareSharedFour` arg-count compile error breaks `go vet ./...`.
- `TestP8AConcurrentRealCopiesAndDisjointFree` & `TestPersistentFastCodecsOnGFX803`: known sequential `DrainCommandQueue` hang (`driver/api.go:360`) when executed back-to-back in one Go test binary.
- `TestP10DUnknownAfterCancellationHasOneDisposition` (`mgpusim/research/libra/active`): pre-existing failure under faithful LIBRA init-0 behavior.

---

## Tier 2 — Automated Data Audit of Committed Results (<10 sec)

This self-contained script validates **all invariants** across the committed `350/350` Track A CSV and `105/105` Track B artifacts and recomputes every headline geomean from raw CSV rows:

```sh
python3 - <<'PY'
import csv, glob, json, math
from pathlib import Path

# === TRACK A: results/micro27-tracka/results.csv ===
csv_path = Path("results/micro27-tracka/results.csv")
with csv_path.open() as f:
    rows = list(csv.DictReader(f))

assert len(rows) == 350, f"Expected 350 Track A rows, got {len(rows)}"
assert all(r["ok"] == "True" for r in rows), "Found ok!=True row"
assert all(r["correct"] == "True" for r in rows), "Found correct!=True row"
assert all(r["pmc_local_unpack_errors"] == "0" for r in rows), "Found unpack error"
assert all(r["pmc_local_unpack_crc_errors"] == "0" for r in rows), "Found CRC error"
assert all(r["backing_slots_functional_only"] == "False" for r in rows), "Found functional-only backing slots"
assert all(r["backing_slots_pages"] == "0" for r in rows), "Found nonzero backing_slots_pages"
assert all(r["staging_frames_unread"] == "False" for r in rows), "Found unread staging frames"

# Verify strict NoDup F=U+P physical pool budget wherever budget > 0
for r in rows:
    budget = int(r["ppc_pool_budget_bytes"])
    if budget > 0:
        combined_bytes = int(r["ppc_pool_peak_combined_frames"]) * 4096
        assert combined_bytes <= budget, f"Pool budget violated in {r['run_id']}: {combined_bytes} > {budget}"

by_wlt = {}
for r in rows:
    k = (r["workload"], float(r["nominal_gbps"]), r["tier"])
    if k not in by_wlt or r["group"] in ("O1_oversub", "X1_xrc4", "OX1_xrc4_oversub", "M1_classic_w1_w7", "M4_neg_controls"):
        by_wlt[k] = r

# Check W7 fix (no speculative migration regression)
w7 = by_wlt[("W7_transpose_512_dist", 16.0, "T3_Unified")]
assert float(w7["work_ns"]) == 86344.0 and int(w7["migrations"]) == 0, f"Unexpected W7: {w7['work_ns']}ns, mig={w7['migrations']}"

# Check M4 negative controls: 0 unpacks across all T3_Unified rows
m4_rows = [r for r in rows if r["group"] == "M4_neg_controls" and r["tier"] == "T3_Unified"]
assert len(m4_rows) > 0 and all(int(r["pmc_local_unpacks"]) == 0 for r in m4_rows), "Found unpacks on M4 negative controls"

def gm(xs):
    return math.exp(sum(math.log(x) for x in xs) / len(xs))

print("[PASS] Track A: 350/350 ok=True, correct=True, 0 unpack/CRC errors, 0 phantom DRAM, pool budget intact")
print(f"[PASS] W7_transpose_512_dist@16G: {float(w7['work_ns']):.0f} ns, {w7['migrations']} migs")
print(f"[PASS] M4 negative controls: {len(m4_rows)} T3_Unified rows, 0 unpacks")

suites = {
    "O1": sorted(set(r["workload"] for r in rows if r["group"] == "O1_oversub")),
    "X1": sorted(set(r["workload"] for r in rows if r["group"] == "X1_xrc4")),
    "OX1": sorted(set(r["workload"] for r in rows if r["group"] == "OX1_xrc4_oversub")),
}
for s, ws in suites.items():
    links = sorted(set(float(r["nominal_gbps"]) for r in rows if r["workload"] in ws and r["tier"] == "T3_Unified"))
    for bw in links:
        for t in ("T3_Unified", "T3_LinkPTE"):
            sp = {b: gm([float(by_wlt[(w, bw, b)]["work_ns"]) / float(by_wlt[(w, bw, t)]["work_ns"]) for w in ws])
                  for b in ("T1", "GRIT", "T2", "T2_Batch")}
            print(f"  {s:3s} {int(bw):2d}G {t:10s}: vsT1={sp['T1']:.3f}x vsGRIT={sp['GRIT']:.3f}x vsT2={sp['T2']:.3f}x vsT2B={sp['T2_Batch']:.3f}x")

# Post-hoc 0-SRAM R3 selector across all 32 O1+X1+OX1 (workload, link) cells
cells = [(w, bw) for s, ws in suites.items() for w in ws for bw in (4.0, 8.0, 16.0, 32.0)
         if (w, bw, "T3_Unified") in by_wlt and (w, bw, "T3_LinkPTE") in by_wlt]
assert len(cells) == 32, f"Expected 32 O1+X1+OX1 cells, got {len(cells)}"
r3_sp = {}
for b in ("T1", "GRIT", "T2", "T2_Batch"):
    ratios = []
    for w, bw in cells:
        ru = by_wlt[(w, bw, "T3_Unified")]
        rl = by_wlt[(w, bw, "T3_LinkPTE")]
        use_u = (bw <= 8.0) and (float(ru["pmc_local_unpacks"]) / max(1.0, float(ru["migrations"])) <= 6.0)
        chosen = ru if use_u else rl
        ratios.append(float(by_wlt[(w, bw, b)]["work_ns"]) / float(chosen["work_ns"]))
    r3_sp[b] = gm(ratios)
print(f"[INFO] Post-hoc 0-SRAM R3 (32 cells): vsT1={r3_sp['T1']:.3f}x vsGRIT={r3_sp['GRIT']:.3f}x vsT2={r3_sp['T2']:.3f}x vsT2B={r3_sp['T2_Batch']:.3f}x")

# === TRACK B: results/compfetch-sw/ ===
b_jsons = sorted(glob.glob("results/compfetch-sw/*__*.json"))
assert len(b_jsons) == 105, f"Expected 105 Track B JSONs, got {len(b_jsons)}"
with Path("results/compfetch-sw/summary.csv").open() as f:
    brows = list(csv.DictReader(f))
assert len(brows) == 15, f"Expected 15 Track B summary rows, got {len(brows)}"
assert all(r["Verified"] == "True" for r in brows), "Found unverified Track B row"
spmv4 = next(r for r in brows if r["Case"] == "contended-spmv-4g")
assert abs(float(spmv4["SpeedupVsRawPrefetch"]) - 1.1527) < 0.001
assert abs(float(spmv4["PCIeWireReductionPct"]) - 95.93) < 0.05
assert int(spmv4["CompressedPoolHits"]) == 198
bypassed = sum(1 for r in brows if int(r["CompressedPoolHits"]) == 0)
print(f"[PASS] Track B: {len(b_jsons)} JSONs, {len(brows)}/15 Verified=True, contended-spmv-4g={spmv4['SpeedupVsRawPrefetch']}x ({spmv4['PCIeWireReductionPct']}% wire saved, {spmv4['CompressedPoolHits']} hits)")
print(f"[INFO] Track B bypassed (0 pool hits): {bypassed}/15 cases (disclosed s_memtime regression)")
print("ALL TIER 2 CHECKS PASSED")
PY
```

**Expected result**: Exits `0` ending with `ALL TIER 2 CHECKS PASSED`.

---

## Tier 3 — Hardware RTL Simulation & Yosys Gate-Count Verification (~10–30 sec)

```sh
# 1. Functional RTL simulation (requires iverilog + vvp)
bash hardware/sdma_filter/synth/run_sim.sh

# 2. Gate-level synthesis (requires yosys)
bash hardware/sdma_filter/synth/run_yosys.sh
```

**Expected outputs to confirm** (compare against [`hardware/sdma_filter/REPORT.md`](hardware/sdma_filter/REPORT.md), [`results/sim.log`](hardware/sdma_filter/results/sim.log), and [`results/yosys_synth.log`](hardware/sdma_filter/results/yosys_synth.log)):
- `iverilog` simulation: `passed=364 failed=0 (round-trip beats checked=348)` and `OVERALL: PASS`.
- `Yosys 0.72+post`:
  - `sdma_filter_top`: `42,486.0 GE`, `1,081` FFs, `0` memory cells (`mem = 0`).
  - `sdma_decoder_top`: `28,399.0 GE`, `514` FFs, `0` memory cells (`mem = 0`).
  - **Subtotal (Yosys-synthesized)**: **`70,885.0 GE`**, `1,595` FFs, `0` SRAM.
- Verify **strict honesty separation** in documentation:
  - `+3,176 GE` (256-bit parallel IEEE 802.3 CRC32 tree) and `+884 GE` (`+136 FFs` Stage 2 control registers: `+64` unpack queue, `+24` fragment mask, `+48` BW telemetry) are **analytical allowances** (total `74,945 GE`), NOT yet re-synthesized in Yosys.
  - 7 nm area (`0.00300–0.00450 mm²`, `<0.0019%` of 520–750 mm² die incl. 2× SoC margin) and power (`3.22–13.04 mW @ 1 GHz, 0.75 V`) are **literature-grounded scaling estimates**, NOT post-PnR silicon sign-off.
  - Unmapped Yosys logic depth (`95` / `62` 2-input levels) should be checked against the `15 ns` inline PMC latency assumption.
- Cross-check Track B's `Config.SRAMBytes()` in [`mgpusim/timing/compression/physical/controller.go`](mgpusim/timing/compression/physical/controller.go#L62): `33,056 B` base / `33,120 B` streaming.

---

## Tier 4 — Live Simulation Spot-Checks & Determinism Verification (~5–15 min)

First verify the job count safely without running simulations:

```sh
python3 scripts/run_micro27_tracka.py --dry-run
```

Then run a **non-clobbering** live spot-check that builds `/tmp/libra-perf-micro27`, tests `3×` back-to-back determinism on `Oversub_LLMKV_FP32`, and verifies 3 key fixed/headline runs against [`results/micro27-tracka/results.csv`](results/micro27-tracka/results.csv):

```sh
python3 - <<'PY'
import csv, sys
from pathlib import Path
sys.path.insert(0, "scripts")
import run_micro27_tracka as ta

ta.build_binary()
jobs = {j["run_id"]: j for j in ta.build_jobs()}
with Path("results/micro27-tracka/results.csv").open() as f:
    expected = {r["run_id"]: r for r in csv.DictReader(f)}

# 1. Determinism: 3x identical run on previously racy pool workload
det_id = "O1__Oversub_LLMKV_FP32__T3_Unified__L_G4_X16"
det_times = []
for i in range(3):
    rec = ta.execute_job(jobs[det_id], timeout_sec=600)
    assert rec["ok"] and rec["correct"], f"Run {i} failed: {rec}"
    assert rec["pmc_local_unpack_errors"] == 0 and rec["pmc_local_unpack_crc_errors"] == 0
    det_times.append(rec["work_ns"])
    print(f"Determinism {i+1}/3 {det_id}: {rec['work_ns']:.0f} ns (wall={rec['wall_seconds']:.1f}s)")
assert len(set(det_times)) == 1, f"Non-deterministic! {det_times}"
assert det_times[0] == float(expected[det_id]["work_ns"]), f"Mismatch vs CSV: {det_times[0]} vs {expected[det_id]['work_ns']}"
print("[PASS] 3/3 exact 0 ns determinism matching results.csv")

# 2. Key regression & headline spot-checks
for rid in [
    "M1_classic__W7_transpose_512_dist__T3_Unified__L_G3_X16",
    "X1__XRC4_BF16_KV__T3_LinkPTE__L_G3_X8",
    "OX1__OX1_LLMKV_BF16__T3_Unified__L_G3_X16",
]:
    rec = ta.execute_job(jobs[rid], timeout_sec=600)
    exp = float(expected[rid]["work_ns"])
    assert rec["ok"] and rec["correct"], f"Failed {rid}: {rec}"
    assert rec["pmc_local_unpack_errors"] == 0 and rec["pmc_local_unpack_crc_errors"] == 0
    assert rec["work_ns"] == exp, f"{rid}: got {rec['work_ns']} vs expected {exp}"
    print(f"[PASS] {rid}: {rec['work_ns']:.0f} ns (exact match, mig={rec['migrations']}, unpk={rec['pmc_local_unpacks']})")
PY
```

**Optional full 350-run reproduction** (long-running; shard across workers/hosts):

```sh
python3 scripts/run_micro27_tracka.py --shard 1/5 --workers 4
# ... repeat for 2/5, 3/5, 4/5, 5/5 ...
python3 scripts/run_micro27_tracka.py --merge-shards
```

**Optional Track B analyzer check** (fast, reads committed 105 JSONs):

```sh
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py
```

---

## Tier 5 — Code & Scientific Integrity Audit Checklist

Inspect the following files directly and confirm or flag issues:

| Area | Files to Inspect | What to Verify |
| :--- | :--- | :--- |
| **Baseline Fairness** | [`mgpusim/research/libra/ppc/coordinator.go`](mgpusim/research/libra/ppc/coordinator.go), [`grit.go`](mgpusim/research/libra/ppc/grit.go), [`scripts/run_micro27_tracka.py`](scripts/run_micro27_tracka.py) | `migration_ns=4648`, `page_selective=True`, `maintenance_ns=500000`, `2p` concurrent epochs, eviction enabled on `GRIT`/`T2`/`T2_Batch`/`T3*`; `T2_Batch` allows `B<=4` uncompressed within `W_max=16 KiB` vs `T3*` `B<=16` compressed; no phantom discount on `HintUntested`; `contiguousReadyRun` clamping. |
| **Zero Phantom DRAM** | [`mgpusim/samples/libra-performance/main.go`](mgpusim/samples/libra-performance/main.go), [`mgpusim/research/libra/pipeline/pipeline.go`](mgpusim/research/libra/pipeline/pipeline.go), [`trace/collector.go`](mgpusim/research/libra/trace/collector.go) | No `backingSlots*4`, no unread `stagingPAddr`, no stop-the-world unpack barrier; authentic `mem.Storage` compact/unpack + IEEE 802.3 CRC32; `PeakActiveFrames + PeakPoolFrames <= dest_free_pages`; cross-GPU `:evict` ancestry properly attributed. |
| **Coherence & Flush Races** | [`mgpusim/timing/cp/commandprocessor.go`](mgpusim/timing/cp/commandprocessor.go), [`akita/mem/cache/writearound/controlstage.go`](akita/mem/cache/writearound/controlstage.go), [`akita/mem/vm/pageaction.go`](akita/mem/vm/pageaction.go) | Strict 4-phase demote flush (`TLB -> AT.PagePhysicalIdle -> L1V/L1S -> L2`), `postCoalesceTransactions`, `MaxPageActionHistory = 32768`. |
| **Inline SDMA Filter & RTL** | [`mgpusim/timing/pagemigrationcontroller/pmc.go`](mgpusim/timing/pagemigrationcontroller/pmc.go), [`hardware/sdma_filter/rtl/`](hardware/sdma_filter/rtl/) | `15 ns / >= Link_BW` model matches RTL `3 cyc enc / 2 cyc dec`; `89`-FF `100 µs / min_pages=4` congestion gate; exact `64 B` flit formula; `4,096 B` late-flit-bypass rollback honesty (re-stream vs optional `4 KiB` SRAM); canonical 2-bit PTE hint encoding (`00/01/10/11`). |
| **Track B Fairness & Regression** | [`mgpusim/compression/kernels/persistent.cl`](mgpusim/compression/kernels/persistent.cl), [`mgpusim/benchmarks/phase2/gpu/scenarios.cl`](mgpusim/benchmarks/phase2/gpu/scenarios.cl) | Fair Bimodal CLOCK on Raw baselines, strict `EqualBudgetRawFrames`, root cause of `s_memtime` Stage 4/5 false-bypass on `11/15` cases (`3–11` helper-frame tax + `3–4` reserved `CompFrames`). |
| **Open P0/P1 Gaps** | [`paper/main.tex`](paper/main.tex), [`REVIEWER_GUIDE.md`](REVIEWER_GUIDE.md) | Confirm stale `paper/*.tex` claims to update, evaluate leading with `T3_LinkPTE` vs implementing online `0`-SRAM `R3` adaptive pool gate, assess PCIe Gen5 `64 GB/s` sensitivity gap, and recommend Track B framing (fix vs negative/motivational limit study). |

---

## Report Template for the Verifying Agent

Please return your findings in this structure:

1. **Verification Matrix**: `Tier 1` / `Tier 2` / `Tier 3` / `Tier 4` / `Tier 5` → `PASS` / `WARN` / `FAIL` with exact evidence (command exit status, any mismatch, exact file:line).
2. **Confirmed Claims vs. Discrepancies**: Flag any number in `REVIEWER_GUIDE.md` or `results/micro27-tracka/REPORT.md` that could not be reproduced.
3. **Prioritized Findings (`P0` / `P1` / `P2`)**:
   - `P0` (submission blockers: correctness, fairness, stale manuscript numbers)
   - `P1` (strong reviewer objections: `32 GB/s` pool crossover / online `R3`, Track B `s_memtime` regression, Yosys analytical allowances, `64 GB/s` Gen5 sensitivity)
   - `P2` (polish, test cleanup, `dma_lifecycle_test.go`)
4. **MICRO 2027 Verdict**: Concise assessment of readiness and the smallest high-leverage sequence of actions before submission.
