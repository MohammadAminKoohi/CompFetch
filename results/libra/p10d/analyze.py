#!/usr/bin/env python3
"""P8S retrospective scoring; does not supply anything to the online policy."""
import bisect,collections,gzip,json,statistics
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10d'
def load(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def rows(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def ratio(n,d):return dict(numerator=n,denominator=d,value=n/d if d else None)
def logical(d):
 q={r['ID']:r for r in rows(d/'requests.jsonl.gz')};out=[]
 for x in q.values():
  if x['ReplayedAs']:assert x['Completions']==0;continue
  assert x['Completions']==1
  root=x;seen=set()
  while root['Replaces']:
   assert root['ID'] not in seen;seen.add(root['ID']);root=q[root['Replaces']]
  out.append(dict(x,OriginalID=root['ID'],OriginalStartNS=round(root['StartNS'])))
 return out
def main():
 results=[];timings={};ledgers=[];populations=[];diagnostics=[]
 for phase in ['evaluation']:
  E=O/phase
  if not (E/'PASS.json').exists():continue
  commands=load(E/'commands.json');assert len(commands)==30
  width=commands[0]['width'];base=E/f'{width}-1-visibility'
  bc=load(base/'config.json');eligible={x['Page']['VAddr']//4096 for x in bc['initial_mappings'] if x['Page']['Unified'] and x['Page']['Valid']}
  all_remote=collections.Counter((x['VA']//4096,x['GPU']) for x in logical(base) if x['Path']!='instruction' and x['Owner']!=x['GPU'])
  remote=collections.Counter({k:v for k,v in all_remote.items() if k[0] in eligible})
  vc=collections.Counter((x['GPU'],x['Write'],x['Owner']==x['GPU']) for x in logical(base) if x['Path']=='vector' and x['VA']//4096 in eligible)
  populations.append(dict(width=width,counts=[dict(gpu=k[0],write=k[1],local=k[2],requests=v) for k,v in sorted(vc.items())]))
  for c in commands:
   d=E/f"{width}-{c['rep']}-{c['mode']}";r,cfg=load(d/'run.json'),load(d/'config.json');req=logical(d)
   assert r['correct'] and r['complete'] and len(req)==r['cu_completed_logical_requests']
   initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
   demands=collections.defaultdict(list);trace_counts=collections.Counter();remote_data=collections.Counter();first_events=collections.defaultdict(list)
   for x in req:
    if x['Path']!='instruction':demands[(cfg['pid'],x['VA']//4096,x['GPU'])].append(x['OriginalStartNS'])
   for ts in demands.values():ts.sort()
   faults={}
   if (d/'trace.jsonl.gz').exists():
    last=0
    for x in rows(d/'trace.jsonl.gz'):
     assert x['event_id']==last+1;last=x['event_id'];trace_counts[x['event_type']]+=1
     if x['event_type']=='demand_access' and x['access_path']!='instruction':first_events[(x['process_id'],x['vpn'],x['gpu_id'])].append(x['event_id'])
     if x['event_type']=='visibility_fault':faults[x['request_id']]=x
     if x['event_type']=='remote_access' and x['access_path']!='instruction':remote_data[x['gpu_id']]+=1
    assert dict(trace_counts)==r['trace']['recorded_counts']
   unique={};instances=[];known=unknown=0;reasons=collections.Counter();predicting=set();resumed=[]
   for h in r.get('handoffs') or []:
    p=h['prediction'];assert p['trigger_source']=='tier1_demand_visibility_fault';predicting.add((p['gpu_id'],p['sm_id']))
    if faults:
     f=faults[p['request_id']];assert (p['process_id'],p['gpu_id'],p['sm_id'],p['event_id'],p['visibility'])==(f['process_id'],f['gpu_id'],f['sm_id'],f['event_id'],f['visibility'])
    for can in p['candidates']:
     k=(p['process_id'],can['vpn'],p['gpu_id']);cold=initial.get(k[:2]);birth=None if cold is None else cold['Binding']['Allocation'];life=(k[0],birth,k[1],k[2])
     if first_events:used=bisect.bisect_right(first_events[k],p['event_id'])<len(first_events[k])
     else:
      ts=demands[k];t=round(p['sim_time_s']*1e9);used=bisect.bisect_right(ts,t)<len(ts)
      if not used and bisect.bisect_left(ts,t)!=bisect.bisect_right(ts,t):used=None
     instances.append(used);old=unique.get(life,False);unique[life]=True if used is True or old is True else None if used is None or old is None else False
    for dec in h['ppc']['Entries']:
     reasons[(dec['Action'],dec['Reason'])]+=1
     if dec['UsedRequesterEstimate'] is None:unknown+=1
     else:known+=1
   if (d/'pipeline.jsonl.gz').exists():
    for audit in rows(d/'pipeline.jsonl.gz'):
     if audit['kind']=='native_resume':resumed.extend(audit['data']['Decisions'])
   assert len(resumed)==(r.get('ppc') or {}).get('Resumed',0)
   for dec in resumed:
    reasons[(dec['Action'],dec['Reason'])]+=1
    if dec['UsedRequesterEstimate'] is None:unknown+=1
    else:known+=1
   def score(xs):
    xs=list(xs);n=sum(x is True for x in xs);u=sum(x is None for x in xs);den=len(xs)
    return dict(numerator=n if not u else None,denominator=den,value=n/den if den and not u else None,lower=n/den if den else None,upper=(n+u)/den if den else None,unknown_order=u)
   uses=r.get('operation_uses') or [];maps=[x for x in uses if x['kind']=='map'];moves=[x for x in uses if x['kind']=='migrate']
   assert not moves,'new data migration needs full lifecycle classification before accepting analysis'
   new_ids=set();failures=[]
   for a in rows(d/'actions.jsonl.gz') if (d/'actions.jsonl.gz').exists() else []:
    n=a.get('Native')
    if n and n.get('NewMappingService'):new_ids.add(n['Request']['ID'])
    if (a.get('Response') or {}).get('Failure'):failures.append(a['Response']['Failure'])
   new=[u for u in maps if u['native_request_id'] in new_ids]
   assert len(new)==len(new_ids)==r.get('proactive_services',0),'native service receipts incomplete'
   assert all(u['speculative'] for u in new),'initiating demand must not enter speculative PTE denominator'
   used=[u for u in new if any(x['GPU']==u['requester'] and x['VA']//4096==u['vpn'] and x['Path']!='instruction' and x['EndNS']>u['native_complete_ns'] for x in req)]
   timely=[u for u in new if u['timely_before_first_demand']]
   ready=[u for u in maps if u not in new and round(u['native_complete_ns'])==round(u['stages_ns']['native_admitted'])]
   joined=[u for u in maps if u not in new and u not in ready]
   for u in maps:
    assert u['native_complete_ns']<=u['confirmed_ns']
    assert u['native_binding']==initial[(u['pid'],u['vpn'])]['Binding']
    ledgers.append(dict(width=width,rep=c['rep'],mode=c['mode'],new_PTE_service=u['native_request_id'] in new_ids,**u))
   if cfg['visibility']:
    assert r['dram_capacity']['final_available_pages']==r['initial_native_available_pages'],'unexplained native capacity change'
    for x in r['input_pages']:assert x==initial[(x['PID'],x['VAddr']//4096)]['Page'],'unexplained ownership change'
   hist=r.get('migration_history') or []
   assert not hist,'new native epoch needs full lifecycle ledger before accepting analysis'
   if cfg['visibility']:assert r['metrics']['CopyBytes']==0
   assert r['metrics']['CopyBytes']%4096==0
   all_est=[h['prediction']['initiating']['estimated_accesses'] for h in (r.get('handoffs') or [])]
   if cfg['mode'] in ['count-pte','count-combined']:
    assert r['ppc']['Pending']==0 and r['ppc']['Waiting']==0
    assert r['executor']['WaitingRetained']==r['executor']['Resumed']+r['executor']['RetiredWaiters']
   if cfg['mode'] in ['count-shadow','count-migrate']:
    states=r['ppc_page_state'];n=sum(len(s['Waiting'] or []) for s in states)
    assert n==r['ppc']['Waiting'] and not any(s['Waiting'] and s['Pending'] is None for s in states)
    diagnostics.append(dict(mode=cfg['mode'],rep=c['rep'],waiters=n,pending=r['ppc']['Pending'],eligible_without_pending=0,native_operations=(r.get('executor') or {}).get('Completed',0)))
   if r.get('ppc'):assert sum(reasons.values())==r['ppc']['Evaluations']
   results.append(dict(width=width,rep=c['rep'],mode=c['mode'],complete_ns=round(r['total_end_to_end_ns']),kernel_span_ns=round(r['kernel_span_ns']),initialization_ns=round(r['initialization_end_ns']),correct=True,complete=True,logical_requests=len(req),vector_requests=sum(x['Path']=='vector' for x in req),replayed_attempts=r['cu_replayed_attempts'],per_gpu_work=r['per_gpu_work'],triggers=r.get('stream',{}).get('visibility_trigger_events',((r.get('trace') or {}).get('recorded_counts') or {}).get('visibility_fault',0)),offered_triggers=r.get('stream',{}).get('offered_triggers',0),learned_L2_misses=r.get('stream',{}).get('learned',0),predictions=len(all_est),known_prediction_estimates=sum(x is not None for x in all_est),unknown_prediction_estimates=sum(x is None for x in all_est),reported_known_requester_inputs=sum(z['Request']['Reported'] is not None for h in (r.get('handoffs') or []) for z in h['ppc']['Entries']),requester_unknown_deferrals=sum(v for k,v in reasons.items() if k[1]=='insufficient_requester_estimate'),source_unknown_deferrals=sum(v for k,v in reasons.items() if k[1]=='insufficient_source_estimate'),resumed_evaluations=len(resumed),resumed_dispositions=[dict(action=k[0],reason=k[1],count=v) for k,v in sorted(collections.Counter((z['Action'],z['Reason']) for z in resumed).items())],known_requester_evaluations=known,unknown_requester_evaluations=unknown,predicting_CUs=sorted(predicting),candidate_unique_accuracy=score(unique.values()),candidate_instance_accuracy=score(instances),ppc=r.get('ppc'),decision_reasons=[dict(action=k[0],reason=k[1],count=v) for k,v in sorted(reasons.items())],mapping_proposals=(r.get('ppc') or {}).get('MappingProposals',0),mapping_completions=len(maps),new_PTE_services=len(new),ready_ACKs=len(ready),demand_joins=len(joined),timely_PTE_services=len(timely),native_failure_reasons=failures,executor=r.get('executor'),new_PTE_service_latencies_ns=[u['native_complete_ns']-u['stages_ns']['native_admitted'] for u in new],data_migrations=len(moves),proactive_services=r.get('proactive_services',0),PTE_accuracy=ratio(len(used),len(new)),data_accuracy=ratio(0,0),all_remote_data_page_lifetimes=len(all_remote),all_remote_data_accesses=sum(all_remote.values()),ineligible_auxiliary_remote_page_lifetimes=len(all_remote)-len(remote),ineligible_auxiliary_remote_data_accesses=sum(all_remote.values())-sum(remote.values()),timely_local_page_coverage=ratio(0,len(remote)),timely_local_access_coverage=ratio(0,sum(remote.values())),native_copy_bytes=r['metrics']['CopyBytes'],native_4KiB_copies=r['metrics']['CopyBytes']//4096,LIBRA_source_releases=r['dram_capacity']['source_frames_reclaimed_count'],remote_RDMA_all_paths=r['metrics']['RemoteRequests'],remote_payload_bytes_all_paths=r['metrics']['RemoteBytes'],RDMA_wire_bytes=r['metrics']['RDMAWireBytes'],PMC_wire_bytes=r['metrics']['PMCWireBytes'],representative_remote_data_transactions=dict(remote_data) if first_events else None,per_gpu_traffic=r['metrics']['PerGPU'],modeled_counter=r.get('modeled_counter'),capacity=r['dram_capacity']))
  modes=['off','visibility','count-shadow','count-pte','count-migrate','count-combined'];timings[width]={}
  for m in modes:
   xs=[x['complete_ns'] for x in results if x['width']==width and x['mode']==m]
   assert len(xs)==5;timings[width][m]=dict(raw=xs,minimum=min(xs),median=statistics.median(xs),maximum=max(xs))
  for m in modes:
   for base in ['off','visibility']:
    a,b=timings[width][m],timings[width][base];diff=[y-x for x,y in zip(a['raw'],b['raw'])]
    a['gains_vs_'+base+'_ns']=diff;a['median_speedup_vs_'+base]=b['median']/a['median']
 write(O/'data-access-populations.json',populations);write(O/'native-mapping-ledger.json',ledgers);write(O/'measurements.json',results);write(O/'timings.json',timings);write(O/'diagnostic-pending-review.json',diagnostics)
 import subprocess
 subprocess.run(['python3',str(O/'native_ledger.py')],check=True)
 print('verified measurements',len(results))
if __name__=='__main__':main()
