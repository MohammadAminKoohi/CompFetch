#!/usr/bin/env python3
"""Retrospective P9E identity/monitor audit; never supplies online evidence.

Uses the existing P8V JSONL reader. It neither replays policy nor creates a
monitor, miss, count or prediction. Original event and request IDs are retained.
The existing strict Go parser and same-stream checker validate protocol state.
"""
import argparse
from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("existing_p8v", ROOT / "scripts/libra-phase8v-analyze.py")
v = importlib.util.module_from_spec(spec)
spec.loader.exec_module(v)


def source(e):
    return (e["gpu_id"], e["sm_id"], e["process_id"])


def audit(d, selected):
    run = json.loads((d / "run.json").read_text())
    cfg = json.loads((d / "config.json").read_text())
    events = list(v.records(d / "trace.jsonl.gz"))
    audits = list(v.records(d / "pipeline.jsonl.gz"))
    byid = {e["event_id"]: e for e in events}
    assert len(byid) == len(events)
    assert all(a["event_id"] < b["event_id"] and a["sim_time_s"] <= b["sim_time_s"] for a, b in zip(events, events[1:]))
    initial = {(x["Page"]["PID"], x["Page"]["VAddr"] // 4096): x for x in cfg["initial_mappings"]}

    def local(e):
        return initial[(e["process_id"], e["vpn"])]["Page"]["DeviceID"] == e["gpu_id"]

    vector = [e for e in events if e["access_path"] == "vector"]
    for e in vector:
        assert e["process_id"] > 0 and e["gpu_id"] in [1, 2] and 0 <= e["sm_id"] < 64
        assert e["vpn"] == e["virtual_address"] // e["page_bytes"] and e["page_bytes"] == 4096
    completions = [e for e in vector if e["event_type"] == "demand_complete"]
    assert len(completions) == len({e["root_request_id"] for e in completions}) == 8192
    misses = {e["event_id"]: e for e in vector if e["event_type"] == "tlb_miss" and e["source_tlb_level"] == "L2"}
    learns = {a["cause"]["event_id"]: a for a in audits if a["kind"] == "learn"}
    assert set(learns) == set(misses)  # No invented miss for a merged CU.
    monitors = defaultdict(list)
    bindings = {}
    statuses = Counter()
    source_status = defaultdict(Counter)
    observations = {a["cause"]["event_id"]: a for a in audits if a["kind"] == "observation"}
    eligible = set()
    for a in audits:
        kind, data, cause = a["kind"], a["data"], a["cause"]
        if kind == "monitor":
            e = misses[cause["event_id"]]
            assert source(data) == source(e) and data["way"] == learns[cause["event_id"]]["data"]["way"]
            monitors[source(data)].append(a)
        if kind == "local_counter_bind":
            bindings[data["generation"]] = a
        if kind != "local_counter_lookup_completion":
            continue
        l, c, token, status = (data[k] for k in ["Lookup", "Completion", "Monitor", "Status"])
        assert l == byid[l["event_id"]] and c == byid[c["event_id"]]
        assert l["event_id"] < c["event_id"] == cause["event_id"] and l["sim_time_s"] <= c["sim_time_s"]
        assert source(l) == source(c) and l["vpn"] == c["vpn"] and l["root_request_id"] == c["root_request_id"]
        assert l["mapping_identity"] == c["mapping_identity"] == initial[(c["process_id"], c["vpn"])]["Binding"]
        assert local(l) and c["classification"] == "cu_memory_response_retrieved"
        assert c["root_request_id"] not in eligible
        eligible.add(c["root_request_id"])
        statuses[status] += 1
        source_status[source(c)][status] += 1
        if token is None:
            assert status == "no_monitor_at_lookup"
            # In this unchanged cohort, no source learning existed at lookup.
            assert not any(m["cause"]["event_id"] <= l["event_id"] for m in monitors[source(l)])
        else:
            b = bindings[token["generation"]]
            assert b["data"] == token and b["cause"]["event_id"] <= l["event_id"]
            assert source(token) == source(l) and token["allocation_generation"] > 0 and token["mapping_version"] > 0
            if status == "admitted":
                assert token["monitor_vpn"] == l["vpn"]
                o = observations[c["event_id"]]["data"]
                assert source(o["Input"]["Origin"]) == source(c)
                assert o["Input"]["Page"] == dict(PID=c["process_id"], GPU=c["gpu_id"], VPN=c["vpn"])
                assert o["Input"]["Delta"] == o["Result"]["routed"] == 1 and o["Input"]["Owner"] == c["gpu_id"]
                assert o["Input"]["native_lifetime"] == dict(Allocation=token["allocation_generation"], Mapping=token["mapping_version"])
            else:
                assert status == "ignored_unmonitored" and token["monitor_vpn"] != l["vpn"]
    stats = run["modeled_counter"]
    assert len(eligible) == sum(local(c) for c in completions) == 6144
    assert statuses["admitted"] == stats["Counted"] == run["estimator"]["InputUnits"]
    assert statuses["ignored_unmonitored"] == stats["Unmonitored"]
    assert statuses["no_monitor_at_lookup"] == stats["Lookup"]["NoMonitor"]
    assert run["estimator"]["InputUnits"] == run["estimator"]["SampledUnits"] + run["estimator"]["PendingUnits"]
    summaries = {}
    predictions = defaultdict(list)
    for h in run["handoffs"]:
        p = h["prediction"]
        assert p["initiating"]["estimated_accesses"] is None
        predictions[source(p)].append(p)
        for decision in h["ppc"]["Entries"]:
            assert decision["Request"]["Reported"] is None and decision["Reason"] == "insufficient_requester_estimate"
    for s in sorted(set(map(source, vector))):
        ev = [e for e in vector if source(e) == s]
        local_ev = [e for e in ev if local(e)]
        def first(pred):
            return next((e for e in ev if pred(e)), None)
        summaries[":".join(map(str, s))] = dict(
            local_completions=sum(e["event_type"] == "demand_complete" for e in local_ev),
            l1_counts=dict(Counter(e["event_type"] for e in ev if e["source_tlb_level"] == "L1")),
            l2_counts=dict(Counter(e["event_type"] for e in ev if e["source_tlb_level"] == "L2")),
            first_local_lookup=first(lambda e: local(e) and e["source_tlb_level"] == "L1"),
            first_local_completion=first(lambda e: local(e) and e["event_type"] == "demand_complete"),
            first_learning_miss=first(lambda e: e["event_id"] in misses),
            monitor_acquisitions=len(monitors[s]), native_bindings=sum(source(b["data"]) == s for b in bindings.values()),
            completion_statuses=dict(source_status[s]), predictions=len(predictions[s]),
            first_prediction=predictions[s][0] if predictions[s] else None)
    examples = {}
    for s in selected:
        key = ":".join(map(str, s))
        first = summaries[key]["first_local_lookup"]
        root = first["root_request_id"]
        chain = [e for e in vector if e["root_request_id"] == root]
        l2 = next(e for e in chain if e["source_tlb_level"] == "L2")
        representative = next((e for e in misses.values() if e["related_request_id"] == l2["related_request_id"]), None)
        assert representative is not None
        if l2["event_type"] == "tlb_merge":
            assert representative["event_id"] < l2["event_id"] and representative["request_id"] != l2["request_id"]
        examples[key] = dict(original_request_chain=chain, actual_l2_miss_representative=representative,
                             first_mmat_monitor=monitors[s][0] if monitors[s] else None,
                             first_native_binding=next((b for b in bindings.values() if source(b["data"]) == s), None))
    # Reading a missing source above creates an empty defaultdict entry; only
    # actual emitted predictions belong to the predicting population.
    predicting = {s for s, values in predictions.items() if values}
    known = {source(a["data"]["Source"]) for a in audits if a["kind"] == "local_owner_estimate"}
    assert not predicting & known
    return dict(source=d.name, note="retrospective diagnostic; no events/counts supplied to policy",
                checks=dict(original_identity=True, exactly_once=True, native_local_lifetime=True, learning_only_actual_l2_misses=True,
                            no_retroactive_monitor=True, all_eligible_completions_accounted=True, estimator_conservation=True),
                vector_completions=len(completions), eligible_local_completions=len(eligible), completion_statuses=dict(statuses),
                estimator=run["estimator"], known_sources=sorted(known), predicting_sources=sorted(predicting),
                sources=summaries, examples=examples)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--cohort", type=Path, required=True)
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--plan", type=Path, required=True)
    a = p.parse_args()
    selected = [tuple(s) for s in json.loads(a.plan.read_text())["sources"]]
    a.out.mkdir(parents=True, exist_ok=True)
    rows = []
    for job in json.loads((a.cohort / "commands.json").read_text()):
        if not job["mode"].startswith("count-"):
            continue
        report = audit(a.cohort / job["directory"], selected)
        if job["directory"] != "count-combined-1":
            report.pop("examples")
        (a.out / (job["directory"] + ".json")).write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
        rows.append({k: report[k] for k in ["source", "checks", "completion_statuses", "known_sources", "predicting_sources"]})
    (a.out / "summary.json").write_text(json.dumps(rows, indent=2, sort_keys=True) + "\n")
    print(f"{len(rows)} authentic streams audited; no missing valid monitor notification demonstrated")


if __name__ == "__main__":
    main()
