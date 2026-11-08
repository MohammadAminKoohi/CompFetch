#!/usr/bin/env python3
"""Descriptive P9F scoring of actual operations; no online policy input."""
import argparse
import bisect
from collections import Counter, defaultdict
from importlib.machinery import SourceFileLoader
import json
from pathlib import Path
import statistics

v=SourceFileLoader('existing_p8v',str(Path(__file__).with_name('libra-phase8v-analyze.py'))).load_module()
records,ratio=v.records,v.ratio


def read(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def describe(xs):
    return dict(raw_ns=xs,min_ns=min(xs),median_ns=statistics.median(xs),max_ns=max(xs),population_stddev_ns=statistics.pstdev(xs)) if xs else None


def native_ack_audit(d,hist,gpus):
    """Reconcile existing P9A causal control observations, not a new hook."""
    path=d/'causal.jsonl.gz'
    if not path.exists():return None
    stages={'*protocol.RDMADrainRspToDriver':'drain','*protocol.ShootDownCompleteRsp':'shootdown','*protocol.PageMigrationRspToDriver':'copy','*protocol.GPURestartRsp':'gpu_restart','*protocol.RDMARestartRspToDriver':'rdma_restart'}
    sent={};acks=defaultdict(lambda:defaultdict(dict))
    for e in records(path):
        if e['Scope']!='driver_gpu' or not e['Epoch']:continue
        if e['Direction']=='send':sent[e['ID']]=e
        elif e['Type'] in stages:
            q=sent[e['RespondTo']]
            assert q['Epoch']==e['Epoch'] and q['Dst']==e['Src'] and q['Src']==e['Dst'] and q['sim_time_s']<=e['sim_time_s']
            stage=stages[e['Type']];bucket=acks[e['Epoch']['Epoch']][stage]
            assert e['GPU'] not in bucket
            bucket[e['GPU']]=e['sim_time_s']*1e9
    result=[]
    for h in hist:
        row=acks[h['Token']['Epoch']]
        for stage in ['drain','shootdown','gpu_restart','rdma_restart']:assert set(row[stage])==set(gpus)
        assert set(row['copy'])=={h['Token']['DestinationGPU']}
        assert h['Times']['committed']*1e9>=max(*row['gpu_restart'].values(),*row['rdma_restart'].values())
        result.append(dict(epoch=h['Token']['Epoch'],ack_times_ns=row,copy_ack_to_commit_ns=h['Times']['committed']*1e9-max(row['copy'].values())))
    return result


def score(d,control):
    r,cfg,base=read(d/'run.json'),read(d/'config.json'),read(control/'run.json')
    assert r['correct'] and r['complete'] and r['synthetic_triggers']==0
    assert cfg['initial_mappings']==read(control/'config.json')['initial_mappings'] and r['output_sha256']==base['output_sha256']
    native={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
    qs,bs=v.logical_requests(d),v.logical_requests(control)
    sig=lambda q:(q['GPU'],q['Path'],q['VA'],q['Bytes'])
    assert len(qs)==r['cu_completed_logical_requests'] and Counter(sig(q) for q in qs if q['Path']!='instruction')==Counter(sig(q) for q in bs if q['Path']!='instruction')
    per_gpu_completions=Counter(q['GPU'] for q in qs)
    per_gpu_data=Counter(q['GPU'] for q in qs if q['Path']!='instruction')
    assert set(per_gpu_completions)==set(cfg['gpu_ids']) and set(per_gpu_data)==set(cfg['gpu_ids'])
    shared={k for k,x in native.items() if x['Page']['Unified']}
    baseline=Counter((cfg['pid'],q['VA']//4096,q['GPU']) for q in bs if q['Path']!='instruction' and (cfg['pid'],q['VA']//4096) in shared and q['OwnerAtCompletion']!=q['GPU'])
    all_remote=Counter((cfg['pid'],q['VA']//4096,q['GPU']) for q in bs if q['Path']!='instruction' and q['OwnerAtCompletion']!=q['GPU'])
    hist=r.get('migration_history') or [];byaction={h['ActionID']:h for h in hist}
    assert len(byaction)==len(hist)
    assert len({(h['Token']['PID'],h['Token']['VAddr'],h['Token']['Allocation']) for h in hist})==len(hist)
    migrations=(r.get('executor') or {}).get('Migrations',0)
    assert migrations==len(hist)
    arrivals=defaultdict(list)
    for q in qs:
        if q['Path']!='instruction':arrivals[(cfg['pid'],q['VA']//4096,q['GPU'])].append(q)
    ledger=[];covered=set();used=timely=0;spec=0;latencies=[];copy_lat=[];sync_lat=[];transitions=Counter()
    for op in r.get('operation_uses') or []:
        if op['kind']!='migrate':continue
        h=byaction[op['decision_id']];t=h['Token'];times={k:n*1e9 for k,n in h['Times'].items()}
        assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned']
        assert (t['SourceGPU'],t['DestinationGPU']) in [(1,2),(3,4)] and h['Committed']['DeviceID']==t['DestinationGPU']
        assert t['SourcePA']//(4<<30)==t['SourceGPU'] and h['Committed']['PAddr']//(4<<30)==t['DestinationGPU']
        assert t['PID']==op['pid'] and native[(t['PID'],t['VAddr']//4096)]['Binding']==op['native_binding']
        assert t['RequestID']==op['native_request_id'] and t['Allocation']==op['native_binding']['Allocation'] and t['Mapping']==op['native_binding']['Version']
        assert op['confirmed_ns']>=op['native_complete_ns']>=times['complete']>=times['committed']>=times['copy_complete']
        assert times['committed']>=times['gpu_restarted'] and times['committed']>=times['rdma_restarted']
        order=['admitted','reserved','drained','invalidated','copy_started','copy_complete','gpu_restarted','rdma_restarted','committed','complete']
        assert all(times[a]<=times[b] for a,b in zip(order,order[1:]))
        key=(op['pid'],op['vpn'],op['requester']);related=arrivals[key];first=min((q['OriginalStartNS'] for q in related),default=None)
        later=[q for q in related if q['OriginalStartNS']>op['native_complete_ns']]
        assert all(q['OwnerAtCompletion']==t['DestinationGPU'] for q in later)
        is_used=bool(later);is_timely=first is not None and op['native_complete_ns']<first
        if op['speculative']:
            spec+=1;used+=is_used;timely+=is_timely and is_used
            if is_timely and is_used:covered.add(key)
        transitions[f"{t['SourceGPU']}->{t['DestinationGPU']}"]+=1
        latencies.append(times['complete']-times['admitted']);copy_lat.append(times['copy_complete']-times['copy_started']);sync_lat.append(times['copy_started']-times['admitted'])
        stage=op['stages_ns']
        ledger.append(dict(decision_id=op['decision_id'],prediction_request_id=op['prediction_request_id'],event_id=op['event_id'],pid=op['pid'],vpn=op['vpn'],requester=op['requester'],source=t['SourceGPU'],destination=t['DestinationGPU'],allocation=t['Allocation'],source_mapping=t['Mapping'],epoch=t['Epoch'],native_request_id=t['RequestID'],speculative=op['speculative'],complete_before_first_demand=is_timely,later_completed_local_demands=len(later),first_original_demand_ns=first,queued_ns=stage['queued'],issued_ns=stage['issued'],queue_wait_ns=stage['issued']-stage['queued'],queued_to_physical_complete_ns=op['native_complete_ns']-stage['queued'],physical_complete_ns=op['native_complete_ns'],ppc_confirmed_ns=op['confirmed_ns'],times_ns=times))
    assert len(ledger)==migrations
    assert covered<=set(baseline)
    # Global serialized source retention: exactly one extra native destination
    # frame per completed copy, no source capacity returned.
    for gpu in cfg['gpu_ids']:
        delta=r['initial_native_available_pages'][str(gpu)]-r['dram_capacity']['final_available_pages'][str(gpu)]
        expected=sum(1 for h in hist if h['Token']['DestinationGPU']==gpu)
        if cfg['mode']=='off':expected=sum(1 for p in r.get('input_pages',[]) if p['DeviceID']==gpu) if len(cfg['gpu_ids'])==2 else sum(1 for x in r['shared_region_final'] if x['Page']['DeviceID']==gpu and x['Page']['IsPinned'])
        assert delta==expected,(gpu,delta,expected)
    summary=dict(mode=cfg['mode'],correct=True,source_gpus=cfg['gpu_ids'],shared_pages=len(shared),useful_kernels=len(r['metrics']['Kernels']),verified_output_values=r['verified_shared_floats'],logical_completions=len(qs),per_gpu_work=r.get('per_gpu_work'),per_gpu_logical_completions=per_gpu_completions,per_gpu_completed_data_demands=per_gpu_data,total_ns=r['total_end_to_end_ns'],initialization_ns=r['initialization_end_ns'],kernel_span_ns=r['kernel_span_ns'],ppc=r.get('ppc'),executor=r.get('executor'),migration_transitions=transitions,migrations=migrations,migrated_bytes=migrations*4096,stock_demand_migrations=r['metrics']['CopyBytes']//4096 if cfg['mode']=='off' else 0,initiating_demand_migrations=migrations-spec,speculative_migrations=spec,speculative_data_prefetch_accuracy=ratio(used,spec),timely_speculative_migrations=timely,timely_local_data_page_coverage=ratio(len(covered),len(baseline)),timely_local_data_access_coverage=ratio(sum(baseline[k] for k in covered),sum(baseline.values())),baseline_all_remote_data_pages=len(all_remote),baseline_all_remote_data_accesses=sum(all_remote.values()),baseline_eligible_remote_pages=len(baseline),baseline_eligible_remote_accesses=sum(baseline.values()),rdma_transactions=r['metrics']['RemoteRequests'],rdma_payload_bytes=r['metrics']['RemoteBytes'],rdma_wire_bytes=r['metrics']['RDMAWireBytes'],pmc_payload_bytes=r['metrics']['CopyBytes'],pmc_chunks=r['metrics']['CopyPulls'],pmc_wire_bytes=r['metrics'].get('PMCWireBytes'),native_latency_ns=describe(latencies),copy_command_to_ack_ns=describe(copy_lat),synchronization_before_copy_ns=describe(sync_lat),initial_free_pages=r['initial_native_available_pages'],final_free_pages=r['dram_capacity']['final_available_pages'],matched_data_signatures=True,source_capacity_retained=True,physical_mappings=0,new_proactive_pte_services=0,native_participant_ack_audit=native_ack_audit(d,hist,cfg['gpu_ids']))
    if cfg['mode'] in ['off','visibility']:
        summary.update(predictions=0,known_prediction_estimates=0,unique_candidate_prediction_accuracy=ratio(0,0),pte_prefetch_accuracy=ratio(0,0),authentic_tier1_triggers=(r.get('visibility') or {}).get('Faults',0))
        return summary,ledger,[]
    # Strict parser/live validation is in the native caller and exact replay;
    # independent raw-point reconciliation below preserves original record order.
    origins={};faults={};counts=Counter();future=defaultdict(list);completion_times=[]
    moved={(h['Token']['PID'],h['Token']['VAddr']//4096):h for h in hist}
    local_grants=Counter();remote_by_gpu=Counter()
    for e in records(d/'trace.jsonl.gz'):
        counts[e['event_type']]+=1
        if e['event_type']=='demand_access':origins[e['root_request_id']]=e
        if e['event_type']=='visibility_fault':faults[e['request_id']]=e
        if e['event_type']=='demand_complete':completion_times.append(e['sim_time_s']*1e9)
        if e['event_type'] in ['remote_access','pte_map']:
            pa=e['physical_address'];assert pa is not None and 1<=pa//(4<<30)<=len(cfg['gpu_ids'])
            if e['event_type']=='remote_access':
                assert pa//(4<<30)!=e['gpu_id'];remote_by_gpu[e['gpu_id']]+=1
            h=moved.get((e['process_id'],e['vpn']))
            if h and e['gpu_id']==h['Token']['DestinationGPU'] and e['sim_time_s']>=h['Times']['complete']:
                # Verify physical locality independently of OwnerAtCompletion,
                # which is an authoritative page-table snapshot, not a PA.
                assert e['event_type']!='remote_access','post-commit demand routed to an old remote frame'
                assert pa==h['Committed']['PAddr'] and pa//(4<<30)==e['gpu_id'] and e['page_owner_after']==e['gpu_id']
                local_grants[e['vpn']]+=1
    assert counts==Counter(r['trace']['recorded_counts']) and counts['demand_complete']==len(qs) and counts['remote_access']==r['metrics']['RemoteRequests']
    assert len(local_grants)==len(hist) and sum(remote_by_gpu.values())==r['metrics']['RemoteRequests']
    summary['physical_locality']=dict(actual_rdma_by_requester=remote_by_gpu,migrated_pages_with_postcommit_local_mapping=len(local_grants),postcommit_local_mapping_responses=sum(local_grants.values()),postcommit_destination_rdma_for_moved_pages=0)
    for q in qs:
        if q['Path']!='instruction':future[(cfg['pid'],q['VA']//4096,q['GPU'])].append(origins[q['OriginalID']]['event_id'])
    for values in future.values():values.sort()
    candidates={};instances=[];reasons=Counter();proposals={};predictions={};sources=Counter();known=0
    for h in r['handoffs']:
        p=h['prediction'];f=faults[p['request_id']]
        assert p['event_id']==f['event_id'] and (p['gpu_id'],p['sm_id'],p['process_id'])==(f['gpu_id'],f['sm_id'],f['process_id']) and p['visibility']==f['visibility']
        assert h['ppc']['Source']=={k:p[k] for k in ['gpu_id','sm_id','process_id']} and h['ppc']['RequestID']==p['request_id']
        predictions[p['request_id']]=p;sources[f"{p['gpu_id']}:{p['sm_id']}"]+=1;known+=p['initiating']['estimated_accesses'] is not None
        reports={p['initiating']['vpn']:p['initiating']['estimated_accesses']}
        for c in p['candidates']:
            reports[c['vpn']]=c['estimated_accesses'];key=(p['process_id'],c['vpn'],p['gpu_id']);native_page=native.get(key[:2]);life=(*key,native_page['Binding']['Allocation'] if native_page else None)
            fs=future[key];hit=bisect.bisect_right(fs,p['event_id'])<len(fs);candidates[life]=candidates.get(life,False) or hit;instances.append(hit)
        for dec in h['ppc']['Entries']:
            assert dec['Request']['Reported']==reports[dec['Request']['Page']['VPN']]
            reasons[dec['Reason']]+=1
            if dec['ID']:proposals[dec['ID']]=dict(original_prediction=p,original_decision=dec)
    outcomes={}
    for a in records(d/'pipeline.jsonl.gz'):
        if a['kind']=='outcome':outcomes[a['data']['Input']['DecisionID']]=a['data']
    action_stages=defaultdict(list);native_requests={}
    action_file=d/'actions.jsonl.gz'
    for a in records(action_file) if action_file.exists() else []:
        dec=a.get('Decision');req=a.get('Request') or (a.get('Native') or {}).get('Request')
        aid=dec['ID'] if dec else req['DecisionID'] if req else (a.get('Epoch') or {}).get('ActionID')
        if aid:
            action_stages[aid].append(dict(stage=a['Stage'],time_ns=a['TimeS']*1e9,failure=a.get('Failure')))
            if dec and dec['ID'] in proposals:assert dec==proposals[dec['ID']]['original_decision']
            if a.get('Handoff'):assert a['Handoff']['prediction']==proposals[aid]['original_prediction']
            if req:native_requests[aid]=req
    proposal_rows=[]
    for aid,obj in proposals.items():
        cancelled=any(s['stage']=='cancelled_before_issue' for s in action_stages.get(aid,[]))
        if cfg['active']:assert aid in outcomes or cancelled,(aid,'unaccounted proposal')
        # Native binding invalidation can cancel PPC internally before issue;
        # retain that observed audit stage, without inventing an Outcome call.
        state='cancelled_before_issue' if cancelled else outcomes[aid]['Input']['Status'] if aid in outcomes else 'shadow_unexecuted'
        proposal_rows.append(dict(id=aid,**obj,observed_status=state,outcome=outcomes.get(aid),native_request=native_requests.get(aid),stages=action_stages.get(aid,[]),completed_native_epoch=byaction.get(aid)))
    assert len(proposals)==r['ppc']['Proposals'] and sum(o['Input']['Status']=='success' for o in outcomes.values())==r['ppc']['Confirmed']
    maps=[o for o in (r.get('operation_uses') or []) if o['kind']=='map'];proactive=[]
    for o in maps:
        # Same predeclared classification used in P8U/P8V: exclude Ready ACKs
        # and demand joins; retain unused genuinely new speculative services.
        ready=o['native_complete_ns']==o['stages_ns']['native_admitted']
        joined=o['first_data_demand_ns']>=0 and o['stages_ns']['native_admitted']>=o['first_data_demand_ns']
        if not ready and not joined and o['speculative']:proactive.append(o)
    assert len(proactive)==r['proactive_services']
    hidden=[]
    for h in hist:
        a,b=h['Times']['copy_started']*1e9,h['Times']['copy_complete']*1e9
        hidden.append(sum(a<t<b for t in completion_times))
    summary.update(authentic_tier1_triggers=len(faults),vector_learning_misses=r['stream']['learned'],predictions=len(r['handoffs']),known_prediction_estimates=known,predicting_sources=sources,candidate_instances=len(instances),unique_candidate_prediction_accuracy=ratio(sum(candidates.values()),len(candidates)),candidate_instance_accuracy=ratio(sum(instances),len(instances)),ppc_decision_reasons=reasons,physical_mappings=len(maps),new_proactive_pte_services=len(proactive),pte_prefetch_accuracy=ratio(sum(o['later_data_demands']>0 for o in proactive),len(proactive)),completed_cu_operations_during_copy_intervals=hidden)
    return summary,ledger,proposal_rows


def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--cohort',type=Path,required=True);p.add_argument('--larger',type=Path,help='separate corrected larger cohort; primary valid captures are preserved');p.add_argument('--out',type=Path,required=True);a=p.parse_args();a.out.mkdir(parents=True,exist_ok=True)
    summaries={}
    for profile,cohort in [('base',a.cohort),('larger',a.larger or a.cohort)]:
        for j in read(cohort/'measurements.json'):
            if j['profile']!=profile:continue
            control=cohort/f"{profile}-visibility-{j['trial']}"
            s,ledger,proposals=score(cohort/j['directory'],control)
            summaries[j['directory']]=s;write(a.out/(j['directory']+'.json'),s)
            write(a.out/(j['directory']+'-migrations.json'),ledger)
            write(a.out/(j['directory']+'-proposals.json'),proposals)
            print(j['directory'],s['migrations'],flush=True)
    timing={}
    for profile in ['base','larger']:
        for mode in ['off','visibility','count-shadow','count-pte','count-migrate','count-combined']:
            blocked=(a.larger or a.cohort)/'blocked-modes.json'
            if profile=='larger' and blocked.exists() and f'{profile}-{mode}' in read(blocked):
                timing[f'{profile}-{mode}']=read(blocked)[f'{profile}-{mode}']
                continue
            values=[summaries[f'{profile}-{mode}-{i}']['total_ns'] for i in range(1,6)]
            data=describe(values)
            for control in ['off','visibility']:
                base=[summaries[f'{profile}-{control}-{i}']['total_ns'] for i in range(1,6)]
                data['paired_difference_vs_'+control]=[x-y for x,y in zip(values,base)]
                data['speedup_vs_'+control]=statistics.median(base)/statistics.median(values)
            timing[f'{profile}-{mode}']=data
    write(a.out/'timing.json',timing)
    write(a.out/'summary.json',dict(runs=len(summaries),timing=timing,representative={k:v for k,v in summaries.items() if k.endswith('-1')},classification='timed Tier1 native operations; offline descriptive scoring only, no paper-equivalent hardware claim'))


if __name__=='__main__':main()
