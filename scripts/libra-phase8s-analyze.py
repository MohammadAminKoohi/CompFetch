#!/usr/bin/env python3
"""Descriptive P8S accounting from existing captures; never feeds online policy."""
import argparse
import bisect
from collections import Counter, defaultdict
import gzip
import json
from pathlib import Path
import statistics


def records(path):
    with gzip.open(path, 'rt') as f:
        for line in f:
            yield json.loads(line)


def ratio(n, d):
    return dict(numerator=n, denominator=d, fraction=n/d if d else None)


def write(out, name, value):
    (out/name).write_text(json.dumps(value, indent=2, sort_keys=True)+'\n')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--cohort', type=Path, required=True)
    p.add_argument('--out', type=Path, required=True)
    a = p.parse_args(); a.out.mkdir(parents=True, exist_ok=True)
    rows = json.loads((a.cohort/'measurements.json').read_text())
    assert len(rows) == 18 and json.loads((a.cohort/'verified.json').read_text())['source_frozen']
    timing = {}
    for mode in ['off','visibility','count-shadow','count-pte','count-migrate','count-combined']:
        rs = [r for r in rows if r['mode']==mode]
        ts = [r['workload_ns'] for r in rs]
        timing[mode] = dict(raw_ns=ts,median_ns=statistics.median(ts),minimum_ns=min(ts),maximum_ns=max(ts),population_stddev_ns=statistics.pstdev(ts),kernel_span_ns=[r['kernel_span_ns'] for r in rs])
    for mode, v in timing.items():
        for control in ['off','visibility']:
            v['gain_vs_'+control+'_ns'] = timing[control]['median_ns']-v['median_ns']
            v['speedup_vs_'+control] = timing[control]['median_ns']/v['median_ns']
    write(a.out,'timings.json',timing)
    control = a.cohort/'visibility-1'
    cfg=json.loads((control/'config.json').read_text())
    initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
    # Visibility-only records the independent real CU request ledger, without
    # enabling policy/P3 tracing. This fixed workload has one actual config PID.
    remote_data=Counter()
    for r in records(control/'requests.jsonl.gz'):
        assert r['Completions']==1 and not r['ReplayedAs'] and not r['Replaces']
        k=(cfg['pid'],r['VA']//4096,r['GPU'])
        assert initial[k[:2]]['Page']['DeviceID']==r['Owner']
        if r['Path']!='instruction' and r['Owner']!=r['GPU']:remote_data[k]+=1
    control_run=json.loads((control/'run.json').read_text())
    assert control_run['metrics']['RemoteRequests']==4352
    denominators=dict(source='visibility-only independent CU ledger; single native PID from config',remote_page_lifetimes=len(remote_data),remote_owner_data_cu_accesses=sum(remote_data.values()),rdma_transactions=control_run['metrics']['RemoteRequests'])
    write(a.out,'coverage-denominators.json',denominators)
    # Captured active predictions are scored on their own subsequent demands;
    # the no-migration control is used ONLY for local-data coverage denominators.
    for mode in ['count-shadow','count-pte','count-migrate','count-combined']:
        d=a.cohort/(mode+'-1');run=json.loads((d/'run.json').read_text())
        assert run['complete'] and run['correct'] and run['synthetic_triggers']==0
        assert run['metrics']['CopyBytes']==0 and (run.get('executor') or {}).get('Migrations',0)==0
        times=defaultdict(list); access_ids=defaultdict(list); counts=Counter(); learning35=[]; last_id=0
        for r in records(d/'trace.jsonl.gz'):
            assert r['event_id']>last_id; last_id=r['event_id']
            counts[r['event_type']]+=1
            k=(r['process_id'],r['vpn'],r['gpu_id'])
            if r['event_type']=='demand_access' and r['access_path']!='instruction':
                times[k].append(r['sim_time_s']*1e9)
                access_ids[k].append(r['event_id'])
            if r['vpn']==35 and r['event_type'] in ['tlb_miss','visibility_fault','migration_epoch','migration_complete']:
                learning35.append({k:r.get(k) for k in ['event_id','sim_time_s','gpu_id','sm_id','process_id','vpn','event_type','source_tlb_level','request_id']})
        assert counts==Counter(run['trace']['recorded_counts'])==Counter(run['trace']['observed_counts'])
        assert counts['remote_access']==run['metrics']['RemoteRequests']
        assert counts['demand_access']==counts['demand_complete']==run['cu_requests']
        predictions={};instances=[];known=[];reasons=Counter();decision35=[]
        for h in run['handoffs']:
            pred=h['prediction']; t=pred['sim_time_s']*1e9
            for c in pred['candidates']:
                k=(pred['process_id'],c['vpn'],pred['gpu_id']);birth=initial[k[:2]]['Binding']['Allocation']
                life=(k[0],birth,k[1],k[2]);hits=access_ids[k]
                # Same-time records keep actual observed event-ID order. An
                # earlier demand at the trigger timestamp is not a future hit.
                used=bisect.bisect_right(hits,pred['event_id'])<len(hits)
                instances.append(used)
                if life not in predictions:predictions[life]=dict(pid=k[0],allocation=birth,vpn=k[1],requester=k[2],first_prediction_ns=t,used=used)
                else:predictions[life]['used'] |= used
            for dec in h['ppc']['Entries']:
                reasons[dec['Reason']]+=1
                src=dec.get('used_source_evidence');req=dec.get('UsedRequesterEstimate')
                if src is not None and req is not None:
                    own=src['Value'];benefit=370*(max(req,own)-own)
                    known.append(dict(vpn=dec['Request']['Page']['VPN'],requester=req,owner=own,equation2_benefit_ns=benefit,profitable=benefit>4648))
                if dec['Request']['Page']['VPN']==35:
                    decision35.append(dict(prediction=pred,decision=dec))
        uses=run['operation_uses'] or []
        ready=[u for u in uses if u['stages_ns']['native_completed']==u['stages_ns']['native_admitted']]
        joined=[u for u in uses if u not in ready and u['first_data_demand_ns']>=0 and u['stages_ns']['native_admitted']>=u['first_data_demand_ns']]
        new=[u for u in uses if u not in ready and u not in joined and u['speculative']]
        used=[u for u in new if u['later_data_demands']>0]
        timely=[u for u in used if u['native_complete_ns']<u['first_data_demand_ns']]
        assert len(new)==run['proactive_services']
        assert len({u['native_request_id'] for u in uses})==len(uses)
        assert len(uses)==(run.get('executor') or {}).get('Completed',0)
        for u in uses:
            assert u['native_binding']==initial[(u['pid'],u['vpn'])]['Binding']
            assert u['native_complete_ns']>=u['stages_ns']['native_admitted']
            assert u['confirmed_ns']>=u['native_complete_ns']
        result=dict(mode=mode,classification='real_fixed_FIR_genuine_Tier1_visibility_triggers_modeled_local_counts_not_paper_faults_or_counters',counts=counts,
            candidate_instances=len(instances),duplicate_lifetime_instances=len(instances)-len(predictions),prediction_accuracy=ratio(sum(x['used'] for x in predictions.values()),len(predictions)),future_hit_fraction_instances=ratio(sum(instances),len(instances)),
            trigger_events=counts['visibility_fault'],known_estimate_predictions=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in run['handoffs']),ppc=run['ppc'],known_comparisons=known,decision_reasons=reasons,
            executor=run.get('executor'),pte_requests_completed=len(uses),new_proactive_pte_services=len(new),joined_demands=len(joined),already_ready=len(ready),
            pte_prefetch_accuracy=ratio(len(used),len(new)),timely_pte_fraction=ratio(len(timely),len(new)),wasted_pte_services=len(new)-len(used),
            speculative_data_prefetch_accuracy=ratio(0,0),timely_local_data_page_coverage=ratio(0,len(remote_data)),timely_local_data_access_coverage=ratio(0,sum(remote_data.values())),
            physical_migration_completions=0,pmc_bytes=run['metrics']['CopyBytes'],remote_requests=run['metrics']['RemoteRequests'],remote_bytes=run['metrics']['RemoteBytes'],network_packets=run['metrics']['NetworkPackets'],network_bytes=run['metrics']['NetworkBytes'],
            capacity=run['dram_capacity'],counter=run.get('modeled_counter'),correct=run['correct'],complete=run['complete'],predictions=list(predictions.values()))
        assert not any(x['profitable'] for x in known), 'unexpected online migration opportunity: inspect, never force it'
        write(a.out,mode+'-metrics.json',result)
        if mode=='count-combined':
            # The first of these fixed original early candidates, not an input
            # search. Full proofs retained; event stream supplies time ordering.
            owner_reports=[];monitors=[];maintenance=[]
            for row in records(d/'pipeline.jsonl.gz'):
                if row['kind']=='local_owner_estimate' and row['data']['Page']['VPN']==35:
                    owner_reports.append(row)
                if row['kind'] in ['monitor','local_counter_bind']:
                    if row['data'].get('gpu_id')==1 and row['data'].get('sm_id')==8:monitors.append(row)
                if 'maintenance' in row['kind']:maintenance.append(row)
            first=min(x['prediction']['sim_time_s']*1e9 for x in decision35 if any(c['vpn']==35 for c in x['prediction']['candidates']))
            ds=times[(1,35,2)];os=times[(1,35,1)]
            write(a.out,'vpn35-causal-timeline.json',dict(page=initial[(1,35)],observations=learning35,monitor_events=monitors,first_owner_report=owner_reports[0],last_owner_report=owner_reports[-1],owner_report_count=len(owner_reports),maintenance_events=maintenance,decisions=decision35,
                first_candidate_ns=first,first_destination_demand_ns=ds[0],candidate_lead_ns=ds[0]-first,last_source_demand_ns=os[-1],owner_transition=None,migration=None,
                retrospective_only_remaining_demands_after_candidate=dict(owner=len(os)-bisect.bisect_left(os,first),requester=len(ds)-bisect.bisect_left(ds,first)),
                conclusion='Historical saturated way estimate remains 255; requester 12/28 cannot beat owner. No scheduled maintenance. Future remaining accesses are scoring-only and never supplied to PPC. Unchanged real pages remain stationary, so migration eligibility is independently absent.'))
    print(json.dumps(dict(timings=timing,denominators=denominators),indent=2))


if __name__=='__main__':main()
