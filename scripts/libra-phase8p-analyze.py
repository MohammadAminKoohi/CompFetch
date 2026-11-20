#!/usr/bin/env python3
"""Audit real-kernel P8P evidence. Reports zero actions without inventing coverage."""
import collections
import gzip
import hashlib
import json
from pathlib import Path
import statistics
import sys

root = Path(sys.argv[1]).resolve()


def read(path):
    with gzip.open(path, "rt") as f:
        for line in f:
            yield json.loads(line)


def dist(values):
    if not values:
        return None
    return dict(n=len(values), min=min(values), median=statistics.median(values), max=max(values))


analysis = {}
for d in sorted(root.iterdir()):
    if not (d / "run.json").exists():
        continue
    r = json.loads((d / "run.json").read_text())
    cfg = json.loads((d / "config.json").read_text())
    initial = {x["Page"]["VAddr"]: x["Page"] for x in cfg["initial_mappings"]}
    assert all(page == initial[page["VAddr"]] for page in r["input_pages"]), "input physical mapping/state changed"
    requests = {q["ID"]: q for q in read(d / "requests.jsonl.gz")}
    assert len(requests) == r["cu_requests"]
    assert sum(q["Completions"] for q in requests.values()) == r["cu_completed_logical_requests"]
    latencies = collections.defaultdict(list)
    for q in requests.values():
        assert (q["Completions"] == 1) != bool(q["ReplayedAs"])
        if q["Completions"]:
            assert q["EndNS"] > q["StartNS"]
            locality = "local" if q["GPU"] == q["Owner"] else "remote"
            latencies[q["Path"] + "_" + locality].append(q["EndNS"]-q["StartNS"])
    entry = dict(cu_latency_ns={k: dist(v) for k, v in latencies.items()},
                 request_correlations_verified=True,
                 completed_prefetches=0, timely_prefetches=0,
                 prefetch_accuracy=None, timely_coverage=None,
                 accuracy_reason="no completed proactive operations; denominators unavailable",
                 pte_action_latency_ns=None, libra_migration_latency_ns=None)
    if (d / "trace.jsonl.gz").exists():
        events = collections.Counter()
        sources = collections.defaultdict(list)
        faults, services, grants = {}, {}, []
        observed_order = hashlib.sha256()
        last_id, last_time = 0, 0
        for rec in read(d / "trace.jsonl.gz"):
            assert rec["event_id"] > last_id and rec["sim_time_s"] >= last_time
            last_id, last_time = rec["event_id"], rec["sim_time_s"]
            assert rec["vpn"] == rec["virtual_address"]//4096 and rec["page_bytes"] == 4096
            assert rec["gpu_id"] in [1, 2] and 0 <= rec["sm_id"] < 64 and rec["process_id"] == 1
            kind = rec["event_type"]
            observed_order.update(json.dumps([kind, rec["gpu_id"], rec["sm_id"], rec["vpn"],
                rec["access_path"], rec["classification"], rec["source_tlb_level"]]).encode())
            events[kind] += 1
            if kind == "tlb_miss" and rec["source_tlb_level"] == "L2":
                key = f"gpu{rec['gpu_id']}/cu{rec['sm_id']}/{rec['access_path']}"
                sources[key].append([rec["event_id"], rec["vpn"], rec["sim_time_s"], rec["request_id"]])
            if kind == "visibility_fault":
                faults[rec["event_id"]] = rec
                services[rec["visibility"]["service_id"]] = rec
            if kind == "visibility_grant":
                f = services[rec["visibility"]["service_id"]]
                assert f["process_id"] == rec["process_id"] and f["vpn"] == rec["vpn"]
                grants.append((rec["sim_time_s"]-f["sim_time_s"])*1e9)
        assert dict(events) == r["trace"]["recorded_counts"]
        entry.update(trace_counts=dict(events), l2_sequences_by_authentic_source=sources,
                     demand_visibility_service_ns=dist(grants),
                     observed_order_without_time_or_ids_sha256=observed_order.hexdigest())
        if (d / "pipeline.jsonl.gz").exists():
            handoffs, monitors = [], []
            for rec in read(d / "pipeline.jsonl.gz"):
                if rec["kind"] == "handoff":
                    handoffs.append(rec["data"])
                if rec["kind"] == "monitor":
                    monitors.append(rec["data"])
            assert handoffs == (r["handoffs"] or []), "changed original handoff: " + d.name
            reasons = collections.Counter()
            by_fault = {}
            for h in handoffs:
                pred = h["prediction"]
                decisions = h["ppc"]["Entries"] or []
                reasons.update(x["Reason"] for x in decisions)
                for dec in decisions:
                    assert dec["Request"]["Event"]["request_id"] == pred["request_id"]
                    assert dec["Request"]["Event"]["event_id"] == pred["event_id"]
                if pred["trigger_source"] == "tier1_demand_visibility_fault":
                    f = faults[pred["event_id"]]
                    for name in ["gpu_id", "sm_id", "process_id", "request_id", "vpn"]:
                        assert pred[name] == f[name], "fault-to-prediction identity changed"
                    assert all(x["Action"] == "defer" for x in decisions)
                    by_fault[str(f["event_id"])] = dict(request_id=f["request_id"],
                        source=[f["gpu_id"], f["sm_id"]], initiating=pred["initiating"],
                        candidates=pred["candidates"], decisions=decisions)
            if (d / "actions.jsonl.gz").exists():
                audits = list(read(d / "actions.jsonl.gz"))
                for a in audits:
                    assert a["Stage"] == "no_physical_action"
                    assert a["Handoff"] in handoffs, "executor did not receive original prediction/batch"
                    assert a["Decision"] in a["Handoff"]["ppc"]["Entries"]
                assert len(audits) == r["executor"]["Offered"]
                entry["original_handoff_reached_executor"] = True
            entry.update(ppc_reasons=dict(reasons), monitors=monitors,
                         native_fault_to_original_prediction_and_ppc=by_fault)
    analysis[d.name] = entry
(root / "causal-analysis.json").write_text(json.dumps(analysis, indent=2)+"\n")
repeatability = {}
for mode in ["trace", "shadow", "native", "proxy-shadow", "proxy-pte"]:
    selected = [v for k, v in analysis.items() if k.startswith(mode+"-")]
    signatures = [json.dumps({k: [x[1] for x in seq] for k, seq in r["l2_sequences_by_authentic_source"].items()
                            if k.endswith("/vector")}, sort_keys=True) for r in selected]
    repeatability[mode] = dict(runs=len(selected),
        per_cu_vector_learning_sequences_identical=len(set(signatures)) == 1,
        distinct_global_observed_orderings=len(set(r["observed_order_without_time_or_ids_sha256"] for r in selected)),
        distinct_count_sets=len(set(json.dumps(r["trace_counts"],sort_keys=True) for r in selected)))
(root / "sequence-repeatability.json").write_text(json.dumps(repeatability, indent=2)+"\n")
print("PASS evidence identity, strict observed order, original handoffs, counters and request accounting;", len(analysis), "runs; zero active actions")
