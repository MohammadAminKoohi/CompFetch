#!/usr/bin/env python3
"""Describe existing P8 evidence without predictions, replay or cost modeling."""
import argparse
from collections import Counter
import hashlib
import gzip
import json
from pathlib import Path
import re

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("directory", type=Path)
a = p.parse_args()
out = a.directory.resolve()


def lines(path):
    return [json.loads(s) for s in path.read_text().splitlines()]


def read_json(path):
    # Large physical captures may be compacted losslessly after validation.
    if path.exists():
        return json.loads(path.read_text())
    with gzip.open(str(path) + ".gz", "rt") as source:
        return json.load(source)


def ns(t):
    return round(t * 1e9, 6)


runs = []
for i in range(1, 6):
    run = out / f"active-repeat-{i}"
    for path in sorted(run.rglob("summary.json")):
        summary = json.loads(path.read_text())
        records = lines(path.parent / "trace.jsonl")
        actions = lines(path.parent / "actions.jsonl")
        physical = read_json(path.parent / "physical.json")
        transactions = [e for e in physical["Events"] if e["Action"] == "send"]
        # Include original record order/time/source/VPN/class and causal links;
        # normalize opaque run IDs only, not the actual event order.
        ids = {}

        def identity(value):
            if value is None:
                return None
            return ids.setdefault(value, len(ids) + 1)

        sequence = [(r["event_id"], ns(r["sim_time_s"]), r["gpu_id"], r["sm_id"], r["vpn"], r["event_type"], r["source_tlb_level"], r["classification"], identity(r["request_id"]), identity(r["root_request_id"]), identity(r["related_request_id"])) for r in records]
        periods = []
        for row in actions:
            if row["Stage"] != "confirmed":
                continue
            req = row["Request"]
            related = [r for r in actions if (r.get("Request") or (r.get("Native") or {}).get("Request") or {}).get("ID") == req["ID"]]
            clocks = {r["Stage"]: ns(r["TimeS"]) for r in related}
            periods.append(dict(kind=req["Kind"], decision=req["DecisionID"], vpn=req["VAddr"] // 4096,
                                times_ns=clocks,
                                queued_to_confirm_ns=round(clocks["confirmed"] - clocks["queued"], 6),
                                service_to_confirm_ns=round(clocks["confirmed"] - clocks["native_admitted"], 6),
                                admitted_to_native_completion_ns=round(clocks["native_completed"] - clocks["native_admitted"], 6)))
        row = dict(run=i, test=str(path.parent.relative_to(run)),
                   executor=summary["executor"], ppc=summary["ppc"],
                   trace=summary["trace"], periods=periods,
                   epoch_times_ns=[{k: ns(v) for k, v in ep["Times"].items()} for ep in summary["epoch_history"]],
                   completed_demands=len(physical["Operations"]),
                   max_completions=max(o["Completions"] for o in physical["Operations"]),
                   remote_demands=physical["Metrics"]["rdma_demand_transactions_total"],
                   pmc_copy_requests=sum(e["Type"] == "*pagemigrationcontroller.DataPullReq" for e in transactions),
                   pmc_payload_bytes=sum(e["Bytes"] for e in transactions if e["Type"] == "*pagemigrationcontroller.DataPullRsp"),
                   control_packets=sum(e["Type"] in ["*vm.PageActionReq", "*vm.PageActionRsp"] for e in transactions),
                   final_ns=max(e["NS"] for e in physical["Events"]),
                   last_level_misses=sum(r["event_type"] == "tlb_miss" and r["source_tlb_level"] == "L2" and r["classification"] == "miss" for r in records),
                   source_cus=sorted({(r["gpu_id"], r["sm_id"]) for r in records}),
                   normalized_order_hash=hashlib.sha256(json.dumps(sequence).encode()).hexdigest(),
                   normalized_order_without_time_hash=hashlib.sha256(json.dumps([s[:1] + s[2:] for s in sequence]).encode()).hexdigest(),
                   per_cu_learning_vpns={str(source): [r["vpn"] for r in records if (r["gpu_id"], r["sm_id"]) == source and r["event_type"] == "tlb_miss" and r["source_tlb_level"] == "L2" and r["classification"] == "miss"] for source in sorted({(r["gpu_id"], r["sm_id"]) for r in records})})
        assert summary["trace"]["complete"] and not summary["trace"]["truncated"]
        assert summary["trace"]["observed_counts"] == summary["trace"]["recorded_counts"]
        assert all(o["Completions"] == 1 for o in physical["Operations"])
        runs.append(row)

fir = []
for n in [2, 4]:
    for i in range(1, 6):
        log = (out / f"fir-{n}-{i}.log").read_text()
        assert "Passed!" in log
        fir.append(dict(gpus=n, run=i,
                        **{key + "_ns": ns(float(re.search(key + r"_seconds=([0-9.]+)", log)[1])) for key in ["workload_end", "verification_copy_interval", "final_simulated"]}))
incomplete = [dict(run=i, **{k: v for k, v in read_json(out / f"active-repeat-{i}" / "TestP8DIncompleteCopyIsFatalDiagnostic" / "incomplete.json").items() if k != "physical"}) for i in range(1, 6)]
repeatability = {name: dict(normalized_order_hashes=sorted({r["normalized_order_hash"] for r in runs if r["test"] == name}), normalized_order_without_time_hashes=sorted({r["normalized_order_without_time_hash"] for r in runs if r["test"] == name}), per_cu_learning_sequences_identical=len({json.dumps(r["per_cu_learning_vpns"], sort_keys=True) for r in runs if r["test"] == name}) == 1, final_ns=[r["final_ns"] for r in runs if r["test"] == name]) for name in sorted({r["test"] for r in runs})}
(out / "analysis.json").write_text(json.dumps(dict(runs=runs, fir=fir, incomplete=incomplete, repeatability=repeatability), indent=2) + "\n")
print(json.dumps({"runs": len(runs), "fir": fir, "repeatability": repeatability}, indent=2))
