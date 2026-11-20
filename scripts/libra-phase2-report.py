#!/usr/bin/env python3
"""Derive Phase 2 measurements from raw results, without replacing any evidence."""
import argparse
import base64
import gzip
import itertools
import json
from pathlib import Path
import re
import statistics


def stats(values):
    return {"raw_ns": values, "min_ns": min(values), "max_ns": max(values),
            "mean_ns": statistics.mean(values), "population_stddev_ns": statistics.pstdev(values)}


def load(p):
    return json.loads(p.read_text())


def latency(o):
    return round(o["CompleteNS"] - o["AdmitNS"], 6)


def translation_intervals(j, suffix):
    starts = {}
    intervals = []
    for e in j["Events"]:
        if not e["Port"].endswith(suffix):
            continue
        if e["Type"] == "*vm.TranslationReq" and e["Action"] == "send":
            starts[e["ID"]] = e["NS"]
        if e["Type"] == "*vm.TranslationRsp" and e["Action"] == "retrieve":
            intervals.append(round(e["NS"] - starts.pop(e["RspTo"]), 6))
    assert not starts, "unanswered translation requests"
    return intervals


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", default="results/libra/p02")
    args = ap.parse_args()
    root = Path(args.root)
    timing = root / "timing"
    summary = {"time_unit": "ns", "page_bytes": 4096, "classification": "P2 FAIL: supplemental MMU ordering/data failure; allocator rollback failure; no Phase 3 approval", "repeatability": {}}
    rep = summary["repeatability"]
    baseline = []
    for i in range(1, 6):
        text = (timing / f"fir2-{i}.log").read_text()
        times = {k: round(float(v) * 1e9, 6) for k, v in re.findall(r"(\w+_seconds)=([0-9.]+)", text)}
        assert "Passed!" in text and len(times) == 3
        baseline.append(times)
    rep["fir_baseline_individual"] = baseline
    rep["fir_workload"] = stats([r["workload_end_seconds"] for r in baseline])
    cases = {}
    for c in "ABC":
        cases[c] = [load(timing / f"p2{c.lower()}-{i}" / f"TestP2{c}.json") for i in range(1, 6)]
        assert all(j["Status"] == "PASS" and not j["Failures"] and j["PageBytes"] == 4096 for j in cases[c])
        rep[c] = {"final": stats([j["Metrics"]["final_simulated_ns"] for j in cases[c]]),
                  "admissions_ns": [[round(o["AdmitNS"], 6) for o in j["Operations"]] for j in cases[c]],
                  "latencies_ns": [[latency(o) for o in j["Operations"]] for j in cases[c]]}
    # Matched A/B: same 64-byte offset, first sweep of untouched cache lines,
    # one request outstanding, identical GPU-resident DMA initialization.
    a, b = cases["A"][0], cases["B"][0]
    incremental = [round(latency(y)-latency(x), 6) for x, y in zip(a["Operations"][:64], b["Operations"])]
    assert all(o["Offset"] == i*64 for i, o in enumerate(b["Operations"]))
    assert len(set(incremental[1:])) == 1 and incremental[1] > 0
    costs = [round(j["Metrics"]["migration_full_control_ns"], 6) for j in cases["C"]]
    summary["calibration"] = {
        "scope": "isolated serialized single migration only; NOT a validated general migration/PPC model because supplemental MMU contract fails",
        "local_first_ns": latency(a["Operations"][0]), "remote_first_ns": latency(b["Operations"][0]),
        "local_steady_ns": sorted(set(latency(o) for o in a["Operations"][1:64])),
        "remote_steady_ns": sorted(set(latency(o) for o in b["Operations"][1:])),
        "incremental_remote_by_line_ns": incremental,
        "translation_at_to_l1tlb_first_and_steady_ns": translation_intervals(b, "L1VAddrTrans[0].TranslationPort"),
        "translation_l2_to_mmu_round_trip_ns": translation_intervals(b, "L2TLB.BottomPort"),
        "migration_full_control_ns": costs,
        "migration_trigger_access_ns": [round(j["Metrics"]["migration_trigger_access_ns"], 6) for j in cases["C"]],
        "pmc_timer_ns": [round(j["Metrics"]["pmc_timer_ns"], 6) for j in cases["C"]],
        "break_even_diagnostic_accesses": [c/incremental[1] for c in costs],
        "numerator": "MMU migration request successful send through last RDMA restart acknowledgement retrieved by driver",
        "denominator": "steady cold-line remote CU request completion minus matched local completion, including warm translation, ns/access",
        "remote_payload_bytes": sum(e["Bytes"] for e in b["Events"] if e["Action"] == "send" and e["Type"] == "*mem.DataReadyRsp" and e["Port"] == "GPU[1].RDMA.ToOutside"),
        "migration_payload_bytes": [j["Metrics"]["migration_copy_bytes"] for j in cases["C"]],
    }
    observed = [load(timing / f"fir-observed-{i}/fir.json") for i in range(1, 6)]
    rep["fir_observed"] = []
    for i, j in enumerate(observed, 1):
        commands = sorted((t for t in j["tasks"] if t["kind"] == "Driver Command"), key=lambda x:x["start_time"])
        rep["fir_observed"].append({"run": i, "workload_ns": j["workload_end_ns"], "verification_ns": round(j["verification_ns"], 6),
            "event_count": j["event_count"], "commands": [{"type": t["what"], "start_ns": round(t["start_time"]*1e9,6), "end_ns": round(t["end_time"]*1e9,6)} for t in commands],
            "driver_sends": [{"ns":e["NS"],"type":e["Type"],"dst":e["Dst"]} for e in j["ports"] if e["Port"]=="Driver.ToGPUs" and e["Action"]=="send"]})
    rep["first_event_divergence_vs_observed_1"] = []
    for i in range(2, 6):
        with gzip.open(timing / "fir-observed-1/events.jsonl.gz", "rt") as x, gzip.open(timing / f"fir-observed-{i}/events.jsonl.gz", "rt") as y:
            difference = None
            for k, (a_line, b_line) in enumerate(itertools.zip_longest(x, y)):
                if a_line != b_line:
                    difference = {"run":i,"event_index":k,"run1":json.loads(a_line) if a_line else None,"other":json.loads(b_line) if b_line else None}
                    break
            rep["first_event_divergence_vs_observed_1"].append(difference)
    bad = load(root / "memory/p2e-mmu-contract/TestP2E_MMUQueue.json")
    assert bad["Status"] == "FAIL" and bad["Failures"]
    op = bad["Operations"][0]
    expected, received = (base64.b64decode(op[k]) for k in ("Expected", "Received"))
    summary["mmu_reproducer"] = {"boundary":bad["Boundary"],"failures":bad["Failures"],
         "differing_bytes":sum(x!=y for x,y in zip(expected,received)),"read_bytes":len(received),
         "admit_ns":op["AdmitNS"],"complete_ns":op["CompleteNS"],
         "mmu_and_copy_events":[e for e in bad["Events"] if e["Port"]=="MMU.ToTop" or (e["Action"]=="send" and e["Type"]=="*pagemigrationcontroller.PageMigrationRspFromPMC")]}
    summary["capacity"] = load(root / "memory/p2h/TestP2H.json")
    regression_dir = root / "regression-final"
    if not regression_dir.exists():
        regression_dir = root / "regression"
    summary["regressions"] = load(regression_dir / "commands.json")
    target = root / "analysis.json"
    target.write_text(json.dumps(summary, indent=2) + "\n")
    print(target)
    print(json.dumps(summary["calibration"], indent=2))


if __name__ == "__main__":
    main()
