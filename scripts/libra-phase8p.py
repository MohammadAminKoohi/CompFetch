#!/usr/bin/env python3
"""Matched, small real FIR-kernel feasibility experiment; never seeds policy.

Every mode runs in an independent process. Costs are diagnostic parameters, not
architectural timing changes. A zero-action run is not an active LIBRA result.
"""
import argparse
import csv
import gzip
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
MODES = ["off", "trace", "shadow", "visibility", "native", "proxy-shadow", "proxy-pte"]
p = argparse.ArgumentParser(description=__doc__)
p.add_argument("--out", required=True, help="new output directory")
p.add_argument("--repeats", type=int, default=10)
args = p.parse_args()
assert args.repeats >= 10, "at least ten independent processes per mode"
out = Path(args.out).resolve()
out.mkdir(parents=True, exist_ok=False)
env = dict(os.environ, GOCACHE="/tmp/libra-phase0-go-cache", GOTOOLCHAIN="local")
commands, rows = [], []


def save(name, value):
    (out / name).write_text(json.dumps(value, indent=2) + "\n")


def call(label, argv, expected=0):
    start = time.monotonic()
    with (out / (label + ".log")).open("w") as f:
        r = subprocess.run(argv, cwd=ROOT / "mgpusim", env=env,
                           stdout=f, stderr=subprocess.STDOUT)
    commands.append(dict(label=label, cwd=str(ROOT / "mgpusim"), argv=argv,
                         environment={k: env[k] for k in ["GOCACHE", "GOTOOLCHAIN"]},
                         exit_code=r.returncode, expected_exit=expected,
                         wall_seconds=time.monotonic()-start))
    save("commands.json", commands)
    assert r.returncode == expected, label


def records(path):
    with gzip.open(path, "rt") as f:
        for line in f:
            yield json.loads(line)


save("plan.json", dict(
    modes=MODES, repeats=args.repeats, length=4096, taps=16, page_bytes=4096,
    primary_interval="simulator start through second real LaunchKernelRsp/quiescence, before equal verification",
    secondary_intervals=["first real LaunchKernelReq through last Rsp", "all initialization and verification"],
    order="rotate fixed mode order by trial; each launch is a fresh process",
    warmup="none; identical cold allocations and initialization in every process",
    counter_evidence="none in native; actual local-demand proxies only in labeled proxy modes",
    sensitivity_remote_ns=[185, 370, 740], sensitivity_migration_ns=[2324, 4648, 9296],
    safety="stationary non-unified input; no unpin/reclaim/recovery; original executor only"))
binary = Path("/tmp/libra-p08p-real-fir")
call("build", ["go", "build", "-mod=readonly", "-o", str(binary), "./samples/libra-performance"])
call("help", [str(binary), "-help"])
initial, output_hash = None, None


def trial(label, mode, repeat, extra=()):
    dest = out / label
    argv = [str(binary), "-mode", mode, "-length", "4096", "-out", str(dest), *extra]
    call(label, argv)
    r = json.loads((dest / "run.json").read_text())
    cfg = json.loads((dest / "config.json").read_text())
    assert r["correct"] and r["complete"] and not (dest / "INCOMPLETE").exists()
    assert r["cu_requests"] == r["cu_completed_logical_requests"] == 19968
    assert r["cu_replayed_attempts"] == 0 and not r["unfinished_cu_requests"]
    assert r["metrics"]["RemoteRequests"] == 272
    assert r["metrics"]["CopyPulls"] == r["metrics"]["CopyBytes"] == 0
    assert all(x["DeviceID"] == 1 and not x["IsMigrating"] for x in r["input_pages"])
    global initial, output_hash
    if initial is None:
        initial, output_hash = cfg["initial_mappings"], r["output_sha256"]
    assert cfg["initial_mappings"] == initial, "unequal initial bindings/placement/generations"
    by_va = {x["Page"]["VAddr"]: x["Page"] for x in initial}
    assert all(page == by_va[page["VAddr"]] for page in r["input_pages"]), "input mapping changed"
    assert r["output_sha256"] == output_hash and output_hash[0] == output_hash[1]
    counts = r["trace"]["recorded_counts"] or {}
    if mode not in ["off", "visibility"]:
        assert r["trace"]["complete"] and not r["trace"]["truncated"]
        assert counts["demand_access"] == 19968 and counts["remote_access"] == 272
    if mode in ["native", "proxy-pte"]:
        assert r["executor"]["Issued"] == r["executor"]["Admitted"] == r["executor"]["Completed"] == 0
        assert r["ppc"]["Pending"] == 0 and r["proactive_services"] == 0
    if mode == "native":
        assert r["synthetic_triggers"] == 0
        assert r["stream"]["visibility_trigger_events"] == 5
        assert r["estimator"]["Samples"] == 0
        assert r["ppc"]["Proposals"] == 0 and r["ppc"]["Defers"] == 9
    row = dict(label=label, repeat=repeat, mode=mode,
               workload_ns=r["workload_end_ns"], kernel_span_ns=r["kernel_span_ns"],
               initialization_ns=r["initialization_end_ns"], total_ns=r["total_end_to_end_ns"],
               wall_seconds=r["wall_seconds"], engine_events=r["metrics"]["EngineEvents"],
               cu_attempts=r["cu_requests"], rdma_requests=r["metrics"]["RemoteRequests"],
               rdma_bytes=r["metrics"]["RemoteBytes"], pmc_bytes=r["metrics"]["CopyBytes"],
               l2_misses=r.get("stream", {}).get("l2_misses", 0),
               learned=r.get("stream", {}).get("learned", 0),
               visibility_faults=r.get("visibility", {}).get("Faults", 0),
               synthetic_triggers=r["synthetic_triggers"],
               proposals=r.get("ppc", {}).get("Proposals", 0),
               executor_completed=r.get("executor", {}).get("Completed", 0))
    if not extra:
        rows.append(row)
        with (out / "all-trials.csv").open("w") as f:
            w = csv.DictWriter(f, fieldnames=rows[0].keys())
            w.writeheader()
            w.writerows(rows)
    print(label, row["workload_ns"], "ns; correct; actions", row["executor_completed"], flush=True)
    return row


for i in range(args.repeats):
    for mode in MODES[i % len(MODES):] + MODES[:i % len(MODES)]:
        trial(f"{mode}-{i+1:02}", mode, i+1)

# This sweep changes PPC arithmetic only. Unknown counts must still defer;
# it cannot establish active performance sensitivity in the absence of actions.
sweep = []
for remote in [185, 370, 740]:
    for migration in [2324, 4648, 9296]:
        sweep.append(trial(f"sensitivity-{remote}-{migration}", "native", 1,
                           ["-remote-ns", str(remote), "-migration-ns", str(migration)]))
save("cost-sensitivity.json", sweep)
call("require-native-physical-action", ["python3", "-c",
     "import json,sys; r=json.load(open(sys.argv[1])); assert r['executor']['Completed'] > 0, 'BLOCKED: real kernel generated native triggers, but no PPC action completed; inspect unknown access estimates'",
     str(out / "native-01" / "run.json")], expected=1)
summary = {}
for mode in MODES:
    selected = [r for r in rows if r["mode"] == mode]
    times = [r["workload_ns"] for r in selected]
    ratios = [next(r["workload_ns"] for r in rows if r["mode"] == "off" and r["repeat"] == row["repeat"])/row["workload_ns"] for row in selected]
    summary[mode] = dict(raw_workload_ns=times, median_ns=statistics.median(times),
                         min_ns=min(times), max_ns=max(times), mean_ns=statistics.mean(times),
                         stdev_ns=statistics.pstdev(times), paired_off_over_mode=ratios,
                         median_paired_ratio=statistics.median(ratios),
                         ratio_interpretation="control timing only: zero LIBRA physical actions; NOT active speedup")
save("timing-summary.json", summary)
save("verification.json", dict(trials=len(rows), sensitivity_trials=len(sweep),
                               identical_initial_mappings=True, identical_verified_outputs=True,
                               all_cu_requests_completed_once=True, physical_libra_actions=0,
                               gate="P8P BLOCKED", explanation="all native PPC requests lack access estimates"))
manifest = []
for f in sorted(out.rglob("*")):
    if f.is_file():
        manifest.append(dict(path=str(f.relative_to(out)), bytes=f.stat().st_size,
                             sha256=hashlib.sha256(f.read_bytes()).hexdigest()))
save("manifest.json", manifest)
