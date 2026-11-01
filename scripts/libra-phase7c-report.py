#!/usr/bin/env python3
"""Summarize P7C raw evidence; cost numbers are simulated protocol observations."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import re
import statistics

ROOT = Path(__file__).resolve().parents[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--cohort", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()
    cohort = (ROOT / args.cohort).resolve()
    result = {"cohort": str(cohort.relative_to(ROOT)), "classification": "native timed protocol tests; no GPU speedup or active prefetch result", "captures": [], "repetitions": []}
    commands = json.loads((cohort / "commands.json").read_text())
    result["commands"] = commands
    result["all_commands_pass"] = all(c["exit_code"] == 0 for c in commands)
    result["test_log_counts"] = {p.name: dict(passed=len(re.findall(r"^--- PASS:", p.read_text(), re.M)), failed=len(re.findall(r"^--- FAIL:", p.read_text(), re.M))) for p in cohort.glob("*.log")}
    for directory in sorted((cohort / "live").iterdir()):
        if not (directory / "parity.json").exists():
            continue  # Explicitly incomplete failure diagnostic is reported separately.
        parity = json.loads((directory / "parity.json").read_text())
        physical = json.loads((directory / "physical.json").read_text())
        records = [json.loads(line) for line in (directory / "trace.jsonl").read_text().splitlines()]
        shadow = json.loads((directory / "shadow.json").read_text())
        row = {"name": directory.name, "parity": parity, "trace_counts": dict(Counter(r["event_type"] for r in records)), "schemas": sorted(set(r["schema_version"] for r in records)), "trace_records": len(records), "requests": len(physical["Operations"]), "completion_counts": dict(Counter(o["Completions"] for o in physical["Operations"])), "physical_port_events": len(physical["Events"]), "metrics": physical["Metrics"], "trace_complete": shadow["complete"] if shadow["enabled"] else None}
        assert parity["equal"] and not physical["Failures"]
        assert all(o["Completions"] == 1 for o in physical["Operations"])
        events = physical["Events"]
        pulls = [e for e in events if e["Action"] == "send" and e["Type"] == "*pagemigrationcontroller.DataPullReq"]
        writes = [e for e in events if e["Action"] == "send" and e["Type"] == "*mem.WriteReq" and "PMC" in e["Port"]]
        ack_ids = [e["RspTo"] for e in events if e["Action"] == "retrieve" and e["Type"] == "*mem.WriteDoneRsp" and "PMC" in e["Port"]]
        row["pmc"] = dict(pulls=len(pulls), pull_bytes=sum(e["Bytes"] for e in pulls), writes=len(writes), write_bytes=sum(e["Bytes"] for e in writes), unique_write_requests=len({e["ID"] for e in writes}), unique_received_write_ack_ids=len(set(ack_ids)), received_write_acks=len(ack_ids))
        if pulls:
            assert len(pulls) == len(writes) and len({e["ID"] for e in writes}) == len(writes)
            assert all(e["Bytes"] == 64 for e in pulls + writes)
            assert set(e["ID"] for e in writes).issubset(set(ack_ids))
        epoch = physical["Metrics"].get("epoch")
        if epoch:
            times = epoch["Times"]
            row["times_ns"] = {k: round(v * 1e9, 6) for k, v in times.items()}
            row["costs_ns"] = {"admission_to_mmu_release": round((times["complete"]-times["admitted"])*1e9, 6), "copy_issue_to_driver_copy_ack": round((times["copy_complete"]-times["copy_started"])*1e9, 6), "copy_ack_to_owner_commit": round((times["committed"]-times["copy_complete"])*1e9, 6)}
        if shadow["enabled"]:
            assert shadow["complete"]
            assert shadow["state"]["PPC"]["Confirmed"] == 0
        result["captures"].append(row)
    for log in sorted(cohort.glob("epochs-live-*.log")):
        text = log.read_text()
        epochs = [json.loads(s) for s in re.findall(r"actual_native_epoch=(\{[^\n]+\})", text)]
        probes = [dict(mode=m, run=int(n), end_ns=float(ns), engine_events=int(events), physical_port_events=int(ports)) for m,n,ns,events,ports in re.findall(r"mode=(\w+) run=(\d+) end_ns=([0-9.]+) engine_events=(\d+) physical_port_events=(\d+)", text)]
        comparisons = [dict(mode=m, end_ns=float(ns), engine_events=int(events), physical_port_events=int(ports)) for m,ns,events,ports in re.findall(r"mode=(\w+) end_ns=([0-9.]+) engine_events=(\d+) physical_port_events=(\d+)", text)]
        result["repetitions"].append(dict(log=log.name, epochs=epochs, untraced_controls=probes, on_off_shadow=comparisons))
    raw = [p["end_ns"] for run in result["repetitions"] for p in run["untraced_controls"]]
    result["untraced_raw_end_ns"] = raw
    result["untraced_end_summary_ns"] = dict(min=min(raw), max=max(raw), mean=statistics.mean(raw), population_stddev=statistics.pstdev(raw))
    result["failure_diagnostic"] = json.loads((cohort / "live/TestP7CIncompleteCopyRetainsSourceDiagnostic/diagnostic.json").read_text())
    result["historical_regression_failure"] = "validated-authoritative/mgpusim-all.log: MCCL needFlushing nil panic; checkpoint race reproduced in mccl-checkpoint-race.log; no unrelated repair"
    result["gate"] = "P7C PARTIAL/BLOCKED: tested bounded one-shot epochs correct; moving visibility, cancellation after synchronization, old-frame reachability and timing attribution unresolved"
    out = (ROOT / args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    (out / "analysis.json").write_text(json.dumps(result, indent=2) + "\n")
    manifest = {str(p.relative_to(cohort)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(cohort.rglob("*")) if p.is_file()}
    (out / "validated-artifacts.json").write_text(json.dumps(manifest, indent=2) + "\n")
    print(json.dumps({"commands": len(commands), "all_commands_pass": result["all_commands_pass"], "complete_capture_rows": len(result["captures"]), "enabled_complete_captures": sum(c["trace_complete"] is True for c in result["captures"]), "untraced_raw_end_ns": raw}, indent=2))


if __name__ == "__main__":
    main()
