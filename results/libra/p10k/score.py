#!/usr/bin/env python3
"""P8S denominators with explicit selective-native joins; no online inputs."""
import collections,importlib.util,inspect,statistics,sys
from run import OUT,ROOT,load,write,rows,check_seal
sys.path.insert(1,str(OUT.parent/'p10d'))
spec=importlib.util.spec_from_file_location('p10j_metric_adapter',OUT.parent/'p10j/analyze.py');j=importlib.util.module_from_spec(spec);spec.loader.exec_module(j)
g=j.g;original_native=g.native

def ns(e):return round(e['sim_time_s']*1e9,6)
def selective_native(path,r,cfg,initial):
 if not cfg.get('page_selective'):return original_native(path,r,cfg,initial)
 events=list(rows(path/'causal.jsonl.gz'));assert len(events)==r['causal_audit']['records'] and r['causal_audit']['complete']
 assert all(e['record_id']==i for i,e in enumerate(events,1))
 states={k:(v['Page']['DeviceID'],v['Page']['PAddr'],v['Binding']['Version']) for k,v in initial.items()}
 free={int(k):v for k,v in r['initial_native_available_pages'].items()};result={}
 for h in r['migration_history']:
  k=h['Token'];key=k['PID'],k['VAddr']//4096
  assert h['Stage']=='complete' and h['PageSelective'] and not h.get('EarlyRestart',False)
  assert states[key]==(k['SourceGPU'],k['SourcePA'],k['Mapping']) and initial[key]['Binding']['Allocation']==k['Allocation']
  assert h['Bytes']==4096 and h['SourceRetired'] and h['SourceReleased'] and not h['SourceRetained'] and not h['Committed']['IsPinned']
  t={a:round(b*1e9,6) for a,b in h['Times'].items()};order=['admitted','reserved','drained','invalidated','isolated','copy_started','copy_complete','source_retired','committed','source_released','complete']
  assert all(t[a]<=t[b] for a,b in zip(order,order[1:]))
  ev=[e for e in events if e['Epoch'] and e['Epoch']['Epoch']==k['Epoch']];assert ev and all(e['Epoch']==k for e in ev)
  groups={}
  for name,req,ack,closure in [('closure','ShootDownCommand','ShootDownCompleteRsp',True),('drain','RDMADrainCmdFromDriver','RDMADrainRspToDriver',False),('flush','ShootDownCommand','ShootDownCompleteRsp',False),('copy','PageMigrationReqToCP','PageMigrationRspToDriver',False)]:
   sent=[e for e in ev if e['Scope']=='driver_gpu' and e['Direction']=='send' and e['Type'].endswith('.'+req) and e.get('producer_closure',False)==closure]
   got=[e for e in ev if e['Scope']=='driver_gpu' and e['Direction']=='retrieve' and e['Type'].endswith('.'+ack) and e.get('producer_closure',False)==closure]
   wanted={k['DestinationGPU']} if name=='copy' else {1,2,3,4}
   assert len(sent)==len(got)==len(wanted) and {e['GPU'] for e in sent}==wanted and all(e.get('page_selective') for e in sent+got)
   byid={e['ID']:e for e in sent};assert {e['RespondTo'] for e in got}==set(byid)
   for a in got:
    q=byid[a['RespondTo']];assert (a['GPU'],a['Src'],a['Dst'])==(q['GPU'],q['Dst'],q['Src']) and ns(q)<=ns(a)
   groups[name]=dict(commands=sent,acks=got,first_send_ns=min(map(ns,sent)),last_ack_ns=max(map(ns,got)))
  assert groups['closure']['last_ack_ns']<=groups['drain']['first_send_ns'] and groups['drain']['last_ack_ns']<=groups['flush']['first_send_ns']
  assert groups['flush']['last_ack_ns']==t['invalidated']<=t['isolated']<t['copy_started']
  assert groups['copy']['first_send_ns']==t['copy_started'] and groups['copy']['last_ack_ns']==t['copy_complete']
  cc=groups['copy']['commands'][0];assert (cc['ReadPA'],cc['WritePA'],cc['PageBytes'])==(k['SourcePA'],h['Committed']['PAddr'],4096)
  child=[e for e in ev if e['Scope'].startswith('cp_')]
  assert not any(e['Scope'] in ('cp_cu','cp_at') for e in child),'whole-producer controls in selective mode'
  counts={}
  for scope in ('cp_cache','cp_tlb'):
   sent=[e for e in child if e['Scope']==scope and e['Direction']=='send' and e['Type'].endswith('.FlushReq')]
   got=[e for e in child if e['Scope']==scope and e['Direction']=='retrieve' and e['Type'].endswith('.FlushRsp')]
   # Selective child replies are not tagged independently by the original
   # cache/TLB protocol observer; join exact IDs in all captured child rows.
   ids={e['ID']:e for e in sent};got=[e for e in events if e['Scope']==scope and e['Direction']=='retrieve' and e['RespondTo'] in ids]
   assert sent and len(sent)==len(got) and {e['RespondTo'] for e in got}==set(ids)
   assert {e['GPU'] for e in sent}=={1,2,3,4}
   for a in got:
    q=ids[a['RespondTo']];assert (a['GPU'],a['Src'],a['Dst'])==(q['GPU'],q['Dst'],q['Src']) and ns(q)<=ns(a)
   counts[scope]=len(sent)
  pcm=[e for e in child if e['Scope']=='cp_pmc'];cmd=[e for e in pcm if e['Direction']=='send' and e['Type'].endswith('.PageMigrationReqToPMC')];ack=[e for e in pcm if e['Direction']=='retrieve' and e['Type'].endswith('.PageMigrationRspFromPMC')]
  assert len(cmd)==len(ack)==1 and ack[0]['RespondTo']==cmd[0]['ID'] and ack[0]['PageBytes']==4096
  assert t['copy_started']<=ns(cmd[0])<ns(ack[0])<=t['copy_complete']
  result[h['ActionID']]=dict(token=k,bytes=4096,times_ns=t,control=groups,committed=h['Committed'],native_protocol_request=h['ProtocolRequestID'],guaranteed_all_paused_ns=[0,0],first_cu_restart_ns=None,dirty_cache_flush_ns=groups['flush']['last_ack_ns']-groups['flush']['first_send_ns'],selective_control_counts=counts,actual_PMC_interval_ns=[ns(cmd[0]),ns(ack[0])])
  states[key]=(k['DestinationGPU'],h['Committed']['PAddr'],k['Mapping']+1);free[k['SourceGPU']]+=1;free[k['DestinationGPU']]-=1
 assert r['metrics']['CopyBytes']==len(result)*4096 and r['metrics']['CopyPulls']==len(result)*64 and r['dram_capacity']['source_frames_reclaimed_count']==len(result)
 assert free=={int(g):n for g,n in r['dram_capacity']['final_available_pages'].items()}
 for x in r['shared_region_final']:
  p=x['Page'];key=p['PID'],p['VAddr']//4096;assert (p['DeviceID'],p['PAddr'])==states[key][:2] and not p['IsMigrating'] and not p['IsPinned']
  if 'Binding' in x:assert x['Binding']==dict(Allocation=initial[key]['Binding']['Allocation'],Version=states[key][2])
 return result,[]
g.native=selective_native
source=j.source
old="""        assert all((pid,x['VA']//4096)!=key for x in inside), 'A physical use during protected copy'
        if not cfg['early_restart']: assert not inside"""
new="""        accepted_A_replies=[]
        during_isolation=[]
        if cfg.get('page_selective'):
            accepted_A_replies=[x for x in inside if (pid,x['VA']//4096)==key]
            assert all(x['OriginalStartNS']<=t['admitted'] for x in accepted_A_replies), 'new A demand completed before commit'
            actual_begin,actual_end=op['actual_PMC_interval_ns']
            inside=[x for x in inside if (pid,x['VA']//4096)!=key and actual_begin<round(x['EndNS'],6)<actual_end]
            during_isolation=[x for x in q if op['control']['closure']['first_send_ns']<round(x['EndNS'],6)<t['isolated'] and (pid,x['VA']//4096)!=key]
        else:
            assert all((pid,x['VA']//4096)!=key for x in inside), 'A physical use during protected copy'
            if not cfg['early_restart']: assert not inside"""
assert source.count(old)==1
source=source.replace(old,new)
needle="useful_completions_during_copy=inside))"
assert source.count(needle)==1
source=source.replace(needle,"useful_completions_during_copy=inside,useful_completions_during_isolation=during_isolation,accepted_pre_admission_A_response_completions=accepted_A_replies))")
exec(compile(source,'<P10K selective native P8S adapter>','exec'),g.__dict__)

def extra_overlap(path,detail):
    e=list(rows(path/'causal.jsonl.gz'));q=g.logical(path);r=load(path/'run.json');pid=load(path/'config.json')['pid'];out=[]
    for x in detail['completed_migrations']:
        n=x['native'];k=n['token'];key=k['PID'],k['VAddr']//4096;t=n['times_ns']
        cmd=[z for z in e if z['Scope']=='cp_pmc' and z['Direction']=='send' and z['Epoch']==k and z['Type'].endswith('.PageMigrationReqToPMC')]
        ack=[z for z in e if z['Scope']=='cp_pmc' and z['Direction']=='retrieve' and z['Epoch']==k and z['Type'].endswith('.PageMigrationRspFromPMC')]
        assert len(cmd)==len(ack)==1 and ack[0]['RespondTo']==cmd[0]['ID']
        begin,end=ns(cmd[0]),ns(ack[0]);assert begin<end and ack[0]['PageBytes']==4096
        useful=[z for z in q if begin<round(z['EndNS'],6)<end and (pid,z['VA']//4096)!=key]
        isolation=[z for z in q if n['control']['closure']['first_send_ns']<round(z['EndNS'],6)<t.get('isolated',t['copy_started']) and (pid,z['VA']//4096)!=key]
        after_close=[z for z in isolation if n['control']['closure']['last_ack_ns']<round(z['EndNS'],6)]
        out.append(dict(decision=x['decision']['ID'],token=k,actual_copy_command=cmd[0],actual_complete_copy_ack=ack[0],copy_interval_ns=[begin,end],B_completions_inside_copy=[dict(ID=z['OriginalID'],GPU=z['GPU'],CU=z['CU'],VA=z['VA'],write=z['Write'],path=z['Path'],start_ns=z['OriginalStartNS'],end_ns=z['EndNS']) for z in useful],B_completions_during_pre_copy=len(isolation),B_completions_after_all_page_close_ACKs=len(after_close),B_after_close_representatives=[dict(ID=z['OriginalID'],GPU=z['GPU'],CU=z['CU'],VA=z['VA'],path=z['Path'],end_ns=z['EndNS']) for z in after_close[:8]],per_GPU_copy_completions=dict(collections.Counter(z['GPU'] for z in useful))))
    return out

def main(stage):
    check_seal();folder=OUT/stage;assert load(folder/'PASS.json')['matched'];dest=OUT/(stage+'-analysis');dest.mkdir(exist_ok=True);summaries=[]
    for c in load(folder/'commands.json'):
        p=folder/c['name'];s,d=g.score(p,folder/f"{c['repetition']}-visibility")
        s.update(name=c['name'],case=c['case'],repetition=c['repetition'],page_selective=load(p/'config.json').get('page_selective',False),stages=j.a.stage_stats(d))
        overlap=extra_overlap(p,d)
        s['actual_PMC_overlap']=dict(copies=len(overlap),copies_with_unrelated_CU_completions=sum(bool(x['B_completions_inside_copy']) for x in overlap),unrelated_CU_completions=sum(len(x['B_completions_inside_copy']) for x in overlap),unrelated_completions_during_pre_copy=sum(x['B_completions_during_pre_copy'] for x in overlap),unrelated_completions_after_close_before_isolation=sum(x['B_completions_after_all_page_close_ACKs'] for x in overlap))
        controls=collections.Counter((x['Scope'],x['Type'].rsplit('.',1)[-1],x['Direction']) for x in rows(p/'causal.jsonl.gz'))
        s['native_control_records']=[dict(scope=k[0],type=k[1],direction=k[2],count=v) for k,v in sorted(controls.items())]
        s['control_metric_definition']='endpoint control commands/ACKs; cache line invalidation counts are not inferred from command counts; B retention and forced refetch causality have separate matched native/component tests'
        summaries.append(s)
        if stage=='pilots' or c['repetition']==1:write(dest/(c['name']+'.json'),d);write(dest/(c['name']+'-overlap.json'),overlap)
        print(c['name'],s['complete_ns'],s['completed_migrations'],s['data_accuracy'],s['actual_PMC_overlap'],flush=True)
    write(dest/'measurements.json',summaries)
    times={}
    for case in ('stock','visibility','global','early','selective'):
        raw=[x['complete_ns'] for x in summaries if x['case']==case];times[case]=dict(raw_ns=raw,min=min(raw),median=statistics.median(raw),max=max(raw))
    for v in times.values():
        v['speedup_vs_visibility']=times['visibility']['median']/v['median'];v['speedup_vs_stock']=times['stock']['median']/v['median'];v['speedup_vs_global']=times['global']['median']/v['median']
    write(dest/'timings.json',times)
if __name__=='__main__':main(sys.argv[1])
