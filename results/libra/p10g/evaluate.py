#!/usr/bin/env python3
"""P10G read-only native joins and P8S scoring; no input to online policy."""
import bisect
import importlib.util
import json
import statistics
import sys
from collections import Counter, defaultdict
from pathlib import Path
from run import ROOT, OUT, load, write, check_seal

# Reuse the sealed P10E demand ancestry, candidate and policy evidence scorers.
sys.path.insert(1, str(ROOT / 'results/libra/p10e'))
spec = importlib.util.spec_from_file_location('p10e_scoring', ROOT / 'results/libra/p10e/evaluate.py')
old = importlib.util.module_from_spec(spec)
spec.loader.exec_module(old)
logical, rows, ratio, ns = old.logical, old.rows, old.ratio, old.ns
GPUS = {1, 2, 3, 4}


def native(path, r, cfg, initial):
    if not cfg['early_restart']:
        return old.native_state(path, r, cfg, initial)
    by_epoch, children = defaultdict(list), []
    for ordinal, e in enumerate(rows(path / 'causal.jsonl.gz'), 1):
        assert ordinal == e['record_id']
        if e['Epoch']:
            by_epoch[e['Epoch']['Epoch']].append(e)
        elif e['Scope'].startswith('cp_'):
            children.append(e)
    assert ordinal == r['causal_audit']['records'] and r['causal_audit']['complete']
    states = {key: (x['Page']['DeviceID'], x['Page']['PAddr'], x['Binding']['Version']) for key, x in initial.items()}
    free = {int(g): n for g, n in r['initial_native_available_pages'].items()}
    result = {}
    for h in r['migration_history']:
        assert h['Stage'] == 'complete' and h['EarlyRestart']
        k = h['Token']; key = k['PID'], k['VAddr'] // 4096
        assert states[key] == (k['SourceGPU'], k['SourcePA'], k['Mapping'])
        assert initial[key]['Binding']['Allocation'] == k['Allocation']
        t = {stage: round(x*1e9, 6) for stage, x in h['Times'].items()}
        order = ['admitted','reserved','drained','invalidated','isolated','early_receivers_ready',
                 'copy_started','copy_complete','source_retired','early_copy_joined',
                 'committed','source_released','complete']
        assert all(t[a] <= t[b] for a,b in zip(order,order[1:]))
        assert t['early_receivers_ready'] <= t['early_restarted'] <= t['early_copy_joined']
        assert h['Bytes'] == k['PageBytes'] == 4096 and h['SourceRetired'] and h['SourceReleased']
        assert not h['SourceRetained'] and not h['Committed']['IsPinned']
        assert h['Committed']['DeviceID'] == k['DestinationGPU'] and h['Committed']['PAddr'] != k['SourcePA']
        ev = by_epoch[k['Epoch']]; assert all(e['Epoch'] == k for e in ev)
        groups = {}
        for label, req, ack, closure, part, before in [
            ('closure','ShootDownCommand','ShootDownCompleteRsp',True,'',False),
            ('drain','RDMADrainCmdFromDriver','RDMADrainRspToDriver',False,'',False),
            ('flush','ShootDownCommand','ShootDownCompleteRsp',False,'',False),
            ('receivers','GPURestartReq','GPURestartRsp',False,'receivers',True),
            ('rdma','RDMARestartCmdFromDriver','RDMARestartRspToDriver',False,'',True),
            ('compute','GPURestartReq','GPURestartRsp',False,'compute',True),
            ('copy','PageMigrationReqToCP','PageMigrationRspToDriver',False,'',False)]:
            def select(e, typ, direction):
                return (e['Scope']=='driver_gpu' and e['Direction']==direction and e['Type'].endswith('.'+typ)
                    and e.get('producer_closure',False)==closure and e.get('restart_part','')==part
                    and e.get('before_copy',False)==before)
            sent=[e for e in ev if select(e,req,'send')]; acks=[e for e in ev if select(e,ack,'retrieve')]
            wanted={k['DestinationGPU']} if label=='copy' else GPUS
            assert len(sent)==len(acks)==len(wanted) and {e['GPU'] for e in sent}==wanted
            lookup={e['ID']:e for e in sent}; assert {e['RespondTo'] for e in acks}==set(lookup)
            for a in acks:
                q=lookup[a['RespondTo']]
                assert (a['GPU'],a['Src'],a['Dst'])==(q['GPU'],q['Dst'],q['Src']) and ns(q)<=ns(a)
            groups[label]=dict(commands=sent,acks=acks,first_send_ns=min(map(ns,sent)),last_ack_ns=max(map(ns,acks)))
        assert groups['closure']['last_ack_ns'] <= groups['drain']['first_send_ns']
        assert groups['drain']['last_ack_ns'] <= groups['flush']['first_send_ns']
        assert groups['flush']['last_ack_ns'] == t['invalidated'] <= t['isolated']
        assert max(groups[x]['last_ack_ns'] for x in ('receivers','rdma')) == t['early_receivers_ready']
        assert t['early_receivers_ready'] <= groups['compute']['first_send_ns']
        assert groups['compute']['last_ack_ns']==t['early_restarted']
        assert groups['copy']['first_send_ns']==t['copy_started'] and groups['copy']['last_ack_ns']==t['copy_complete']
        copy=groups['copy']['commands'][0]
        assert (copy['ReadPA'],copy['WritePA'],copy['PageBytes'])==(k['SourcePA'],h['Committed']['PAddr'],4096)
        child=[e for e in children if t['reserved']<=ns(e)<=t['complete']]
        closed=[e for e in child if e['Type'].endswith('.CUPipelineFlushRsp') and ns(e)<=groups['closure']['last_ack_ns']]
        restart=[e for e in child if e['Type'].endswith('.CUPipelineRestartReq')]
        assert Counter(e['GPU'] for e in closed)==Counter({g:64 for g in GPUS})
        assert Counter(e['GPU'] for e in restart)==Counter({g:64 for g in GPUS})
        assert min(map(ns,restart))>=t['early_receivers_ready']
        flush=[e for e in child if e['Scope']=='cp_cache' and groups['flush']['first_send_ns']<=ns(e)<=t['invalidated']]
        sent=[e for e in flush if e['Type'].endswith('.FlushReq') and e['Direction']=='send']
        ack=[e for e in flush if e['Type'].endswith('.FlushRsp') and e['Direction']=='retrieve']
        assert sent and len(sent)==len(ack)
        first=min(map(ns,restart))
        result[h['ActionID']]=dict(token=k,bytes=h['Bytes'],times_ns=t,control=groups,committed=h['Committed'],
             native_protocol_request=h['ProtocolRequestID'],guaranteed_all_paused_ns=[groups['closure']['last_ack_ns'],first],
             first_cu_restart_ns=first,dirty_cache_flush_ns=max(map(ns,ack))-min(map(ns,sent)))
        states[key]=(k['DestinationGPU'],h['Committed']['PAddr'],k['Mapping']+1)
        free[k['SourceGPU']]+=1; free[k['DestinationGPU']]-=1
    assert r['metrics']['CopyBytes']==len(result)*4096 and r['metrics']['CopyPulls']==len(result)*64
    assert r['dram_capacity']['source_frames_reclaimed_count']==len(result)
    assert free=={int(g):n for g,n in r['dram_capacity']['final_available_pages'].items()}
    for x in r['shared_region_final']:
        p=x['Page']; key=p['PID'],p['VAddr']//4096
        assert (p['DeviceID'],p['PAddr'])==states[key][:2]
        if 'Binding' in x:
            assert x['Binding']==dict(Allocation=initial[key]['Binding']['Allocation'],Version=states[key][2])
        assert p['Unified'] and p['Valid'] and not p['IsMigrating'] and not p['IsPinned']
    return result, []


def score(path, visibility):
    r,cfg=load(path/'run.json'),load(path/'config.json'); base=load(visibility/'run.json')
    q,bq=logical(path),logical(visibility); pid=cfg['pid']
    assert load(path/'verified.json')['signature']==load(visibility/'verified.json')['signature']
    initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
    eligible={k for k,v in initial.items() if v['Page']['Unified']}
    demands=defaultdict(list)
    for x in q:
        if x['Path']!='instruction': demands[(pid,x['VA']//4096,x['GPU'])].append(x)
    for v in demands.values(): v.sort(key=lambda x:x['OriginalStartNS'])
    remote=[x for x in bq if x['Path']!='instruction' and (pid,x['VA']//4096) in eligible and x['GPU']!=x['OwnerAtCompletion']]
    remote_pages={(pid,x['VA']//4096,x['GPU']) for x in remote}
    ops,legacy=native(path,r,cfg,initial)
    trace,faults=old.trace_evidence(path,r,q)
    h=r.get('handoffs') or []
    unique,instances=old.prediction_scores(h,initial,demands,trace)
    by_event,decisions,evidence,context=old.policy_records(path,h)
    assert len(decisions)==(r.get('ppc') or {}).get('Evaluations',0)
    terminal,queued,new=old.terminal_actions(path,decisions,by_event,cfg['active'])
    uses={u['decision_id']:u for u in r.get('operation_uses') or []}
    assert set(uses)=={k for k,a in terminal.items() if a['Stage']=='confirmed'}
    assert set(ops)=={k for k,u in uses.items() if u['kind']=='migrate'}
    assert len(new)==r.get('proactive_services',0)
    timelines=[]; timely={}; data_used=spec_count=0; pte=Counter()
    ends=sorted(x['EndNS'] for x in q)
    for id,a in terminal.items():
        if id not in uses: continue
        u=uses[id]; d=a['Decision']; p=by_event[d['Request']['Event']['event_id']]['prediction']; request=a['Request']
        assert request['DecisionID']==id and request['PredictionRequestID']==p['request_id'] and request['EventID']==p['event_id']
        assert u['native_request_id']==request['ID'] and round(u['confirmed_ns'],6)>=round(u['native_complete_ns'],6)
        key=d['Request']['Page']['PID'],d['Request']['Page']['VPN']
        if u['kind']=='map':
            pte['completed']+=1
            if u['native_request_id'] in new:
                pte['new']+=1; assert u['speculative']
                pte['used']+=any(x['EndNS']>u['native_complete_ns'] for x in demands[(*key,u['requester'])])
                pte['timely']+=u['timely_before_first_demand']
            continue
        op=ops[id]; t=op['times_ns']; token=op['token']; dest=token['DestinationGPU']
        assert d['From']==token['SourceGPU'] and d['To']==dest==u['destination']
        assert request['ID']==token['RequestID'] and u['native_binding']==dict(Allocation=token['Allocation'],Version=token['Mapping'])
        assert round(u['native_complete_ns'],6)>=t['complete']
        first=next(iter(demands[(*key,dest)]),None)
        later=[x for x in demands[(*key,dest)] if x['OriginalStartNS']>t['complete']]
        assert all(x['OwnerAtCompletion']==dest for x in later)
        role='initiating_demand'
        if u['speculative']:
            spec_count+=1; data_used+=bool(later)
            role='unused' if first is None else 'early_complete' if t['complete']<first['OriginalStartNS'] else 'late_complete' if ns(p)<first['OriginalStartNS'] else 'late_prediction'
            if role=='early_complete': timely[(*key,dest)]=t['complete']
        inside=[x for x in q if t['copy_started']<round(x['EndNS'],6)<t['copy_complete']]
        assert all((pid,x['VA']//4096)!=key for x in inside), 'A physical use during protected copy'
        if not cfg['early_restart']: assert not inside
        proof=queued[id].get('RequesterEvidence'); source=d.get('used_source_evidence') or {}
        assert proof and source.get('Monitor') and int(d['Benefit'])>cfg['migration_cost_ns']
        timelines.append(dict(decision=d,prediction=p,role=role,native=op,
          requester_monitor=evidence(proof,d['Cause']),source_monitor=evidence(source['Monitor'],d['Cause']),
          first_destination_demand=first,later_local_use_ids=[x['OriginalID'] for x in later],
          prediction_lead_ns=first['OriginalStartNS']-ns(p) if first else None,
          completion_lead_ns=first['OriginalStartNS']-t['complete'] if first else None,
          useful_completions_during_copy=inside))
    ap=old.vector_pairs(q,r['metrics']['Kernels']); bp=old.vector_pairs(bq,base['metrics']['Kernels']); assert ap.keys()==bp.keys()
    scored=set(timely)&remote_pages
    accessed=sum((pid,x['VA']//4096,x['GPU']) in scored and x['GPU']!=x['OwnerAtCompletion'] and
        ap[k]['OriginalStartNS']>timely[(pid,x['VA']//4096,x['GPU'])] and ap[k]['GPU']==ap[k]['OwnerAtCompletion'] for k,x in bp.items())
    key_by_id={x['OriginalID']:k for k,x in ap.items()}
    pairs=[]
    for x in timelines:
        first=x['first_destination_demand']
        k=key_by_id[first['OriginalID']]; a,b=ap[k],bp[k]
        pairs.append(dict(role=x['role'],decision_id=x['decision']['ID'],launch=k[0],
          active_request=a['OriginalID'],visibility_request=b['OriginalID'],gpu=a['GPU'],va=a['VA'],
          active_memory_ns=a['EndNS']-a['OriginalStartNS'],visibility_memory_ns=b['EndNS']-b['OriginalStartNS'],
          active_kernel_ns=r['metrics']['Kernels'][k[0]]['EndNS']-r['metrics']['Kernels'][k[0]]['BeginNS'],
          visibility_kernel_ns=base['metrics']['Kernels'][k[0]]['EndNS']-base['metrics']['Kernels'][k[0]]['BeginNS']))
    parts,base_parts=old.previous.runtime(r),old.previous.runtime(base)
    parts['quiescence_after_output_ns']=r['total_end_to_end_ns']-r['workload_end_ns']
    base_parts['quiescence_after_output_ns']=base['total_end_to_end_ns']-base['workload_end_ns']
    delta={k:parts[k]-base_parts[k] for k in parts}
    assert abs(sum(delta.values())-(r['total_end_to_end_ns']-base['total_end_to_end_ns']))<.01
    spans=[(x['times_ns']['admitted'],x['times_ns']['complete']) for x in ops.values()]
    copies=[(x['times_ns']['copy_started'],x['times_ns']['copy_complete']) for x in ops.values()]
    sync=dict(native_interval_union_ns=old.previous.duration(spans),copy_union_ns=old.previous.duration(copies),
        all_paused_union_ns=old.previous.duration([x['guaranteed_all_paused_ns'] for x in ops.values()]),
        overlap_copies=sum(bool(x['useful_completions_during_copy']) for x in timelines),
        useful_CU_completions_inside_copy=sum(len(x['useful_completions_during_copy']) for x in timelines))
    reasons=Counter((x['Action'],x['Reason']) for x in decisions)
    summary=dict(mode=cfg['mode'],early_restart=cfg['early_restart'],complete_ns=r['total_end_to_end_ns'],
      logical_requests=len(q),output=r['output_sha256'],per_gpu_work=r['per_gpu_work'],unique_accuracy=unique,instance_accuracy=instances,
      triggers=(r.get('stream') or {}),predictions=len(h),ppc=r.get('ppc'),
      known_initiating=sum(x['prediction']['initiating']['estimated_accesses'] is not None for x in h),
      known_requester_decisions=sum(x['UsedRequesterEstimate'] is not None for x in decisions),
      decision_reasons=[dict(action=k[0],reason=k[1],count=v) for k,v in sorted(reasons.items())],
      native_outcomes=dict(Counter(x['Stage'] for x in terminal.values())),migration_roles=dict(Counter(x['role'] for x in timelines)),
      completed_migrations=len(ops),legacy_copies=len(legacy),source_releases=len(ops),
      repeated_moves=sum(n-1 for n in Counter((x['token']['PID'],x['token']['VAddr']) for x in ops.values()).values()),
      data_accuracy=ratio(data_used,spec_count),pte_accuracy=ratio(pte['used'],pte['new']),pte=dict(pte),
      page_coverage=ratio(len(scored),len(remote_pages)),access_coverage=ratio(accessed,len(remote)),synchronization=sync,
      traffic={k:r['metrics'][k] for k in ['RemoteRequests','RemoteBytes','CopyBytes','CopyPulls','RDMAWireBytes','PMCWireBytes','PerGPU']},
      capacity=r['dram_capacity'],disjoint_time_delta_visibility_ns=delta)
    return summary,dict(actions=terminal,completed_migrations=timelines,first_demand_pairs=pairs,legacy=legacy)


def main():
    phase=sys.argv[1] if len(sys.argv)>1 else 'evaluation'; binary=check_seal(); cohort=OUT/phase
    assert load(cohort/'PASS.json')['binary_sha256']==binary
    destination=OUT/(phase+'-analysis'); destination.mkdir(exist_ok=True)
    summaries=[]
    for c in load(cohort/'commands.json'):
        s,detail=score(cohort/c['name'],cohort/f"fir-{c['repetition']}-visibility")
        s.update(name=c['name'],repetition=c['repetition']); summaries.append(s)
        # Detailed representative ledgers only; repetitions retain compact raw receipts.
        if c['repetition']==1: write(destination/(c['name']+'.json'),detail)
        print(c['name'],s['complete_ns'],s['synchronization'],flush=True)
    times={}
    for label in ('stock','visibility','global','early'):
        raw=[s['complete_ns'] for s in summaries if s['name'].endswith('-'+label)]
        times[label]=dict(raw_ns=raw,**old.bounds(raw))
    for label in times:
        for baseline in ('stock','visibility','global'):
            times[label]['minus_'+baseline+'_ns']=[a-b for a,b in zip(times[label]['raw_ns'],times[baseline]['raw_ns'])]
    write(destination/'measurements.json',summaries); write(destination/'timings.json',times)

if __name__=='__main__': main()
