#!/usr/bin/env python3
"""P9D descriptive scoring only. No future event feeds MMP/PPC or the simulator."""
import argparse
import bisect
from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path
import statistics

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("existing_p8v", ROOT/"scripts/libra-phase8v-analyze.py")
v = importlib.util.module_from_spec(spec)
spec.loader.exec_module(v)
records, ratio = v.records, v.ratio

def write(p, value):
    p.write_text(json.dumps(value, indent=2, sort_keys=True)+"\n")

def score(d, control):
    r=json.loads((d/"run.json").read_text());cfg=json.loads((d/"config.json").read_text())
    initial={(x["Page"]["PID"],x["Page"]["VAddr"]//4096):x for x in cfg["initial_mappings"]}
    qs=v.logical_requests(d);base=v.logical_requests(control)
    signature=lambda q:(q["GPU"],q["Path"],q["VA"],q["Bytes"])
    assert Counter(map(signature,qs))==Counter(map(signature,base))
    assert len(qs)==9216 and r["cu_replayed_attempts"]==0 and r["correct"] and r["complete"] and r["synthetic_triggers"]==0
    assert r["metrics"]["CopyBytes"]==r["metrics"]["CopyPulls"]==0
    remote=Counter((cfg["pid"],q["VA"]//4096,q["GPU"]) for q in base if q["Path"]!="instruction" and q["OwnerAtCompletion"]!=q["GPU"])
    target_remote={k:n for k,n in remote.items() if 1<=k[1]<=2*cfg["length"]*4//4096}
    summary=dict(mode=cfg["mode"],total_ns=r["total_end_to_end_ns"],correct=True,logical_completions=len(qs),remote_transactions=r["metrics"]["RemoteRequests"],remote_payload_bytes=r["metrics"]["RemoteBytes"],rdma_wire_bytes=r["metrics"]["RDMAWireBytes"],pmc_payload_bytes=0,pmc_chunks=0,native_migrations=0,
                 baseline_remote_data_page_lifetimes=len(remote),baseline_remote_data_accesses=sum(remote.values()),baseline_target_remote_pages=len(target_remote),baseline_target_remote_accesses=sum(target_remote.values()),native_migration_eligible_pages=0,
                 timely_local_data_page_coverage=ratio(0,len(remote)),timely_local_data_access_coverage=ratio(0,sum(remote.values())),strict_native_eligible_coverage=ratio(0,0),speculative_data_prefetch_accuracy=ratio(0,0),pte_prefetch_accuracy=ratio(0,0),native_operation_latency_ns=None,
                 initial_mapped_bytes=r["dram_capacity"]["initial_allocated_bytes_by_gpu"],final_native_available_pages=r["dram_capacity"]["final_available_pages"],capacity_note="legacy initial_allocated field measures current PTE mappings; native AvailablePages includes retained cold Remap frames. No allocations/frees/moves occur after cold command preparation in this run.")
    # Native capacity, not PTE population, includes original Distribute's retained
    # old frames. This is descriptive accounting, not a reclamation repair.
    summary["native_reserved_bytes_by_gpu"]={g:(1048576-n)*4096 for g,n in r["dram_capacity"]["final_available_pages"].items()}
    if cfg["mode"] in ["off","visibility"]:
        summary.update(genuine_tier1_faults=(r.get("visibility") or {}).get("Faults",0),predictions=0,candidates=0,unique_candidate_lifetimes=0,prediction_accuracy=ratio(0,0),ppc_proposals=0,physical_mappings=0)
        return summary
    events=list(records(d/"trace.jsonl.gz"));counts=Counter(e["event_type"] for e in events)
    assert counts==Counter(r["trace"]["recorded_counts"]) and counts["demand_complete"]==len(qs) and counts["remote_access"]==r["metrics"]["RemoteRequests"]
    future=defaultdict(list);sources=defaultdict(lambda:dict(locality=Counter(),first_local_lookup=None,first_l2_miss=None,first_local_completion=None,predictions=[],binds=[],owner_reports=0))
    def key(e):return f"{e['gpu_id']}:{e['sm_id']}:{e['process_id']}"
    def stamp(e):return dict(event_id=e["event_id"],time_ns=e["sim_time_s"]*1e9,vpn=e["vpn"])
    for e in events:
        if e["access_path"]!="vector":continue
        s=sources[key(e)];native=initial.get((e["process_id"],e["vpn"]))
        local=native is not None and native["Page"]["DeviceID"]==e["gpu_id"]
        if local and e["source_tlb_level"]=="L1" and e["event_type"] in ["tlb_hit","tlb_miss","tlb_merge"] and s["first_local_lookup"] is None:s["first_local_lookup"]=stamp(e)
        if e["event_type"]=="tlb_miss" and e["source_tlb_level"]=="L2" and s["first_l2_miss"] is None:s["first_l2_miss"]=stamp(e)
        if e["event_type"]=="demand_complete":
            s["locality"][("local" if local else "remote")+("_write" if e["is_write"] else "_read")]+=1
            if local and s["first_local_completion"] is None:s["first_local_completion"]=stamp(e)
    for e in events:
        if e["event_type"]=="demand_access" and e["access_path"]!="instruction":future[(e["process_id"],e["vpn"],e["gpu_id"])].append(e["event_id"])
    predictions={};instances=[];reasons=Counter();actions=Counter();known=0
    faults={e["request_id"]:e for e in events if e["event_type"]=="visibility_fault"}
    for h in r["handoffs"]:
        p=h["prediction"];f=faults[p["request_id"]]
        assert p["trigger_source"]=="tier1_demand_visibility_fault" and p["event_id"]==f["event_id"] and p["visibility"]==f["visibility"]
        assert h["ppc"]["Source"]=={k:p[k] for k in ["gpu_id","sm_id","process_id"]} and h["ppc"]["RequestID"]==p["request_id"]
        known+=p["initiating"]["estimated_accesses"] is not None
        sources[key(p)]["predictions"].append(dict(event_id=p["event_id"],time_ns=p["sim_time_s"]*1e9,request_id=p["request_id"],vpn=p["vpn"],way=p["way"],estimate=p["initiating"]["estimated_accesses"]))
        for c in p["candidates"]:
            native=initial.get((p["process_id"],c["vpn"]))
            life=(p["process_id"],c["vpn"],p["gpu_id"],native["Binding"]["Allocation"] if native else None)
            fs=future[life[:3]];used=bisect.bisect_right(fs,p["event_id"])<len(fs)
            predictions[life]=predictions.get(life,False) or used;instances.append(used)
        for decision in h["ppc"]["Entries"]:reasons[decision["Reason"]]+=1;actions[decision["Action"]]+=1
    assert sum(actions.values())==r["ppc"]["InputPages"]
    assert r["ppc"]["Proposals"]==0 and (r.get("executor") or {}).get("Issued",0)==0 and not r["operation_uses"]
    cold_capacity={}
    for a in records(d/"pipeline.jsonl.gz"):
        if a["kind"]=="capacity":cold_capacity[str(a["data"]["GPU"])]=a["data"]["FreePages"]
        if a["kind"]=="local_counter_bind":
            token=a["data"];sources[key(token)]["binds"].append(dict(token=token,cause=a["cause"]))
        if a["kind"]=="local_owner_estimate":sources[key(a["data"]["Source"])]["owner_reports"]+=1
    assert cold_capacity==r["dram_capacity"]["final_available_pages"]
    summary["initial_native_available_pages"]=cold_capacity
    final={(s["gpu_id"],s["sm_id"],s["process_id"]):s for s in r["mmat_state"]}
    for k,s in sources.items():s["final_mmat"]=final.get(tuple(map(int,k.split(":"))))
    grant_times={e["visibility"]["service_id"]:e["sim_time_s"] for e in events if e["event_type"]=="visibility_grant"}
    lat=[(grant_times[e["visibility"]["service_id"]]-e["sim_time_s"])*1e9 for e in faults.values()]
    summary.update(genuine_tier1_faults=len(faults),learning=r["stream"]["learned"],predictions=len(r["handoffs"]),known_estimate_predictions=known,candidates=len(instances),unique_candidate_lifetimes=len(predictions),prediction_accuracy=ratio(sum(predictions.values()),len(predictions)),instance_prediction_accuracy=ratio(sum(instances),len(instances)),ppc=r["ppc"],decision_reasons=reasons,decision_actions=actions,executor=r.get("executor"),physical_mappings=0,pte_new_proactive_services=r["proactive_services"],modeled_counter=r["modeled_counter"],estimator=r["estimator"],demand_visibility_latency_ns=dict(raw=lat,min=min(lat),max=max(lat),median=statistics.median(lat)),per_source=sources,counts=counts)
    assert len(faults)==r["visibility"]["Faults"]==r["stream"]["visibility_trigger_events"]
    assert r["modeled_counter"]["Unproven"]==r["modeled_counter"]["Stale"]==r["modeled_counter"]["Duplicate"]==0
    return summary

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument("--cohort",type=Path,required=True);ap.add_argument("--out",type=Path,required=True);a=ap.parse_args();a.out.mkdir(parents=True,exist_ok=True)
    rows=json.loads((a.cohort/"commands.json").read_text());assert len(rows)==30 and json.loads((a.cohort/"verified.json").read_text())["source_frozen"]
    results={};timing={}
    for row in rows:
        d=a.cohort/row["directory"];s=score(d,a.cohort/"visibility-1");results[row["directory"]]=s;write(a.out/(row["directory"]+".json"),s)
    for mode in sorted({r["mode"] for r in rows}):
        samples=[next(r for r in rows if r["mode"]==mode and r["trial"]==i)["total_ns"] for i in range(1,6)]
        timing[mode]=dict(raw_ns=samples,min_ns=min(samples),median_ns=statistics.median(samples),max_ns=max(samples),population_stddev_ns=statistics.pstdev(samples))
    for mode,x in timing.items():
        for control in ["off","visibility"]:
            x["paired_difference_vs_"+control]=[v-b for v,b in zip(x["raw_ns"],timing[control]["raw_ns"])]
            x["speedup_vs_"+control]=timing[control]["median_ns"]/x["median_ns"]
    write(a.out/"timing.json",timing)
    write(a.out/"summary.json",dict(gate="P9D PARTIAL: real two-GPU validation and cold registration PASS; no online physical prefetch selected",runs=30,source_frozen=True,all_correct=True,all_matching_data_requests=True,all_zero_native_actions=True,physical_data_migration="BLOCKED for original non-unified pages; no guard bypass",scoring_horizon="entire fixed workload after each observed event_id; retrospective only",modes={k:results[k+"-1"] for k in timing}))
    print("30 matched CPU-verified Transpose runs reconciled; original policy selects no physical action")

if __name__=="__main__":main()
