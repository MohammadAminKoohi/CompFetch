#!/usr/bin/env python3
"""Retrospective compact action receipts; never consumed by online LIBRA."""
import gzip
import json
from collections import Counter
from pathlib import Path

P = Path(__file__).resolve().parent
load = lambda p: json.loads(p.read_text())


def write(name, value):
    (P / name).write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def main():
    summaries = load(P / "evaluation-analysis/measurements.json")
    commands = load(P / "evaluation/commands.json")
    ledger = []
    outcomes = []
    for command in commands:
        if command["case"] not in ("global", "early"):
            continue
        name = command["name"]
        path = P / "evaluation" / name
        terminal = {}
        with gzip.open(path / "actions.jsonl.gz", "rt") as f:
            for line in f:
                x = json.loads(line)
                decision = x.get("Decision")
                if decision and decision.get("ID"):
                    terminal[decision["ID"]] = x
        counts = Counter()
        for identity, action in terminal.items():
            decision, request = action["Decision"], action.get("Request")
            counts[(action["Stage"], action.get("Failure", ""))] += 1
            if decision["Action"] != "migrate":
                continue
            response = action.get("Response")
            epoch = response.get("Epoch") if response else None
            row = dict(run=name, decision=decision, stage=action["Stage"],
                       failure=action.get("Failure", ""), request=request,
                       requester_monitor=action.get("RequesterEvidence"))
            if epoch:
                assert request["ID"] == response["RespondTo"]
                assert identity == response["DecisionID"] == epoch["ActionID"]
                assert epoch["Bytes"] == 4096
                assert epoch["SourceRetired"] and epoch["SourceReleased"]
                assert response["Page"]["DeviceID"] == request["Destination"]
                row.update(epoch=epoch, binding=response["Binding"],
                           visibility=response["Visibility"],
                           native_response_ns=response["SendTime"] * 1e9,
                           confirmation_ns=action["TimeS"] * 1e9)
            ledger.append(row)
        summary = next(x for x in summaries if x["name"] == name)
        assert sum(n for (stage, _), n in counts.items() if stage == "confirmed") == summary["ppc"]["Confirmed"]
        outcomes.append(dict(run=name, reasons=summary["decision_reasons"],
                             native=[dict(stage=s, failure=f, count=n)
                                     for (s, f), n in sorted(counts.items())]))
    write("cohort-migration-ledger.json", ledger)
    write("cohort-decision-dispositions.json", outcomes)
    examples = []
    for name in ("1-global", "1-early"):
        detail = load(P / "evaluation-analysis" / (name + ".json"))
        for migration in detail["completed_migrations"]:
            native = migration["native"]
            progress = migration["useful_completions_during_copy"]
            examples.append(dict(
                run=name, decision=migration["decision"],
                prediction=migration["prediction"],
                requester_monitor=migration["requester_monitor"],
                source_monitor=migration["source_monitor"],
                token=native["token"], times_ns=native["times_ns"],
                copy_bytes=native["bytes"], role=migration["role"],
                first_demand=migration["first_destination_demand"],
                prediction_lead_ns=migration["prediction_lead_ns"],
                completion_lead_ns=migration["completion_lead_ns"],
                later_local_uses=len(migration["later_local_use_ids"]),
                progress_by_path=dict(Counter(x["Path"] for x in progress)),
                useful_vector_example=next((x for x in progress if x["Path"] == "vector"), None)))
    write("representative-migration-timelines.json", examples)
    print("PASS compact native receipts", len(ledger), "migration proposals;", len(examples), "complete timelines")


if __name__ == "__main__":
    main()
