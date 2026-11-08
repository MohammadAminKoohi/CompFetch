#!/usr/bin/env python3
"""Retrospective P9G scoring only. Reuse logical-root and native-ACK readers."""
import bisect,json,statistics
from collections import Counter,defaultdict
from importlib.machinery import SourceFileLoader
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
v=SourceFileLoader('p9g_existing_v',str(Path(__file__).with_name('libra-phase8v-analyze.py'))).load_module()
f=SourceFileLoader('p9g_existing_f',str(Path(__file__).with_name('libra-phase9f-analyze.py'))).load_module()
records,ratio=v.records,v.ratio
OUT=ROOT/'results/libra/p09g/analysis';COHORT=OUT.parent/'cohort'
def read(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def desc(xs):return dict(raw_ns=xs,minimum_ns=min(xs),median_ns=statistics.median(xs),maximum_ns=max(xs),stddev_ns=statistics.pstdev(xs))
def score(d,control):
 r,cfg=read(d/'run.json'),read(d/'config.json');base=read(control/'run.json')
 assert r['correct'] and r['complete'] and r['synthetic_triggers']==0
 assert cfg['initial_mappings']==read(control/'config.json')['initial_mappings'] and r['output_sha256']==base['output_sha256']
 native={(e['Page']['PID'],e['Page']['VAddr']//4096):e for e in cfg['initial_mappings']}
 shared={k for k,e in native.items() if e['Page']['Unified']}
 qs,bs=v.logical_requests(d),v.logical_requests(control)
 sig=lambda q:(q['GPU'],q['Path'],q['VA'],q['Bytes'])
 assert Counter(sig(q) for q in qs if q['Path']!='instruction')==Counter(sig(q) for q in bs if q['Path']!='instruction')
 assert len(qs)==r['cu_completed_logical_requests']
 arrivals=defaultdict(list);baseline=Counter();shared_access=defaultdict(Counter)
 for q in bs:
  k=(cfg['pid'],q['VA']//4096,q['GPU'])
  if q['Path']!='instruction' and k[:2] in shared and q['OwnerAtCompletion']!=q['GPU']:baseline[k]+=1
 for q in qs:
  if q['Path']!='instruction':
   k=(cfg['pid'],q['VA']//4096,q['GPU']);arrivals[k].append(q)
   if k[:2] in shared:shared_access[k[1]][q['GPU']]+=1
 assert all(set(a)=={1,2,3,4} for a in shared_access.values()),'not genuine same-page sharing'
 hist=r.get('migration_history') or [];byaction={h['ActionID']:h for h in hist}
 assert len(byaction)==len(hist) and len({(h['Token']['PID'],h['Token']['VAddr'],h['Token']['Allocation']) for h in hist})==len(hist)
 covered=set();speculative=[];moves=[];allcopy=[];source_retained=Counter()
 for op in r.get('operation_uses') or []:
  if op['kind']!='migrate':continue
  h=byaction[op['decision_id']];t=h['Token'];ts={k:x*1e9 for k,x in h['Times'].items()}
  assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned']
  assert h['Committed']['DeviceID']==t['DestinationGPU']==op['destination'] and t['SourceGPU']==1 and t['DestinationGPU'] in [2,3,4]
  assert t['PID']==op['pid'] and t['Allocation']==op['native_binding']['Allocation'] and t['Mapping']==op['native_binding']['Version']
  assert h['Committed']['PAddr']//(4<<30)==t['DestinationGPU'] and t['SourcePA']//(4<<30)==t['SourceGPU']
  order=['admitted','reserved','drained','invalidated','copy_started','copy_complete','gpu_restarted','rdma_restarted','committed','complete']
  assert all(ts[a]<=ts[b] for a,b in zip(order,order[1:]))
  assert op['confirmed_ns']>=op['native_complete_ns']>=ts['complete']
  if op['destination']!=op['requester']:assert op['native_complete_ns']>=ts['complete']+31
  dest=(op['pid'],op['vpn'],op['destination']);relevant=arrivals[dest]
  first=min((q['OriginalStartNS'] for q in relevant),default=None)
  later=[q for q in relevant if q['OriginalStartNS']>ts['complete']]
  assert all(q['OwnerAtCompletion']==op['destination'] for q in later)
  assert op['destination_later_logical_data_demands']==len(later)
  row=dict(action=op['decision_id'],requester=op['requester'],destination=op['destination'],vpn=op['vpn'],epoch=t['Epoch'],allocation=t['Allocation'],mapping=t['Mapping'],speculative=op['speculative'],native_times_ns=ts,ppc_confirm_ns=op['confirmed_ns'],requester_map_complete_ns=op['native_complete_ns'],destination_first_demand_ns=first,destination_later_demands=len(later),useful=bool(later),timely=first is not None and ts['complete']<first,copy_latency_ns=ts['copy_complete']-ts['copy_started'],service_latency_ns=ts['complete']-ts['admitted'])
  moves.append(row);allcopy.append((ts['copy_started'],ts['copy_complete']));source_retained[op['destination']]+=1
  if op['speculative']:
   speculative.append(row)
   if row['timely']:covered.add(dest)
 assert len(moves)==len(hist)==(r.get('executor') or {}).get('Migrations',0)
 assert r['metrics']['CopyBytes']==4096*len(moves) and r['metrics']['CopyPulls']==64*len(moves)
 free={str(g):1048576-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-source_retained[g] for g in [1,2,3,4]}
 assert free==r['dram_capacity']['final_available_pages']
 origins={};faults={};counts=Counter();remote=Counter();postlocal=Counter();completion_times=[];cu_counts=Counter()
 for e in records(d/'trace.jsonl.gz'):
  counts[e['event_type']]+=1
  if e['event_type']=='demand_access':origins[e['root_request_id']]=e
  if e['event_type']=='visibility_fault':faults[e['request_id']]=e
  if e['event_type']=='demand_complete':completion_times.append(e['sim_time_s']*1e9);cu_counts[f"{e['gpu_id']}:{e['sm_id']}"]+=1
  if e['event_type'] in ['pte_map','remote_access']:
   pa=e['physical_address'];assert pa is not None and 1<=pa//(4<<30)<=4
   if e['event_type']=='remote_access':assert pa//(4<<30)!=e['gpu_id'];remote[e['gpu_id']]+=1
   for h in hist:
    if (e['process_id'],e['vpn'],e['gpu_id'])==(h['Token']['PID'],h['Token']['VAddr']//4096,h['Token']['DestinationGPU']) and e['sim_time_s']>=h['Times']['complete']:
     assert e['event_type']!='remote_access' and pa==h['Committed']['PAddr'] and e['page_owner_after']==e['gpu_id'];postlocal[e['vpn']]+=1
 assert counts==Counter(r['trace']['recorded_counts']) and counts['demand_complete']==len(qs) and sum(remote.values())==r['metrics']['RemoteRequests']
 future=defaultdict(list)
 for q in qs:
  if q['Path']!='instruction':future[(cfg['pid'],q['VA']//4096,q['GPU'])].append(origins[q['OriginalID']]['event_id'])
 for xs in future.values():xs.sort()
 candidate={};instances=[];reasons=Counter();proposals={};known=0;selected=Counter()
 for h in r['handoffs']:
  p=h['prediction'];event=faults[p['request_id']]
  assert (p['event_id'],p['gpu_id'],p['sm_id'],p['process_id'])==(event['event_id'],event['gpu_id'],event['sm_id'],event['process_id']) and p['visibility']==event['visibility']
  known+=p['initiating']['estimated_accesses'] is not None
  reports={p['initiating']['vpn']:p['initiating']['estimated_accesses']}
  for c in p['candidates']:
   k=(p['process_id'],c['vpn'],p['gpu_id']);page=native.get(k[:2]);life=(*k,page['Binding']['Allocation'] if page else None);fs=future[k];hit=bisect.bisect_right(fs,p['event_id'])<len(fs)
   candidate[life]=candidate.get(life,False) or hit;instances.append(hit);reports[c['vpn']]=c['estimated_accesses']
  for dec in h['ppc']['Entries']:
   assert dec['Request']['Reported']==reports[dec['Request']['Page']['VPN']]
   reasons[dec['Reason']]+=1
   if dec['ID']:proposals[dec['ID']]=dict(original_prediction=p,original_decision=dec);selected[f"{p['gpu_id']}->{dec['To']}"]+=1
 outcomes={}
 for a in records(d/'pipeline.jsonl.gz'):
  if a['kind']=='outcome':outcomes[a['data']['Input']['DecisionID']]=a['data']
 stages=defaultdict(list);requests={}
 for a in records(d/'actions.jsonl.gz'):
  dec=a.get('Decision');q=a.get('Request') or (a.get('Native') or {}).get('Request');aid=dec['ID'] if dec else q['DecisionID'] if q else (a.get('Epoch') or {}).get('ActionID')
  if not aid:continue
  stages[aid].append(dict(stage=a['Stage'],time_ns=a['TimeS']*1e9,failure=a.get('Failure')))
  if dec:assert dec==proposals[aid]['original_decision']
  if a.get('Handoff'):assert a['Handoff']['prediction']==proposals[aid]['original_prediction']
  if q:requests[aid]=q
 ledger=[]
 for aid,obj in proposals.items():
  cancelled=any(e['stage']=='cancelled_before_issue' for e in stages[aid]);assert aid in outcomes or cancelled
  status='cancelled_before_issue' if cancelled else outcomes[aid]['Input']['Status']
  ledger.append(dict(id=aid,**obj,native_request=requests.get(aid),outcome=outcomes.get(aid),status=status,stages=stages[aid],native_epoch=byaction.get(aid)))
 assert len(proposals)==r['ppc']['Proposals'] and sum(e['Input']['Status']=='success' for e in outcomes.values())==r['ppc']['Confirmed']
 maps=[o for o in r.get('operation_uses') or [] if o['kind']=='map'];ptes=[]
 for op in maps:
  ready=op['native_complete_ns']==op['stages_ns']['native_admitted'];joined=op['first_data_demand_ns']>=0 and op['stages_ns']['native_admitted']>=op['first_data_demand_ns']
  if not ready and not joined and op['speculative']:
   close=min((h['Times']['admitted']*1e9 for h in hist if h['Token']['PID']==op['pid'] and h['Token']['VAddr']//4096==op['vpn'] and h['Times']['admitted']*1e9>op['native_complete_ns']),default=float('inf'))
   later=[q for q in arrivals[(op['pid'],op['vpn'],op['requester'])] if op['native_complete_ns']<q['OriginalStartNS']<close]
   ptes.append(dict(op,used_before_invalidation=bool(later),invalidation_ns=None if close==float('inf') else close))
 timing=dict(copy_latency=desc([x['copy_latency_ns'] for x in moves]) if moves else None,service_latency=desc([x['service_latency_ns'] for x in moves]) if moves else None)
 summary=dict(completed_cu_distribution=cu_counts,predicting_cu_distribution=Counter(f"{h['prediction']['gpu_id']}:{h['prediction']['sm_id']}" for h in r['handoffs']),shared_pages_with_all_four_ppc_demands=sum(set(['1','2','3','4'])<=set(s['Demands']) for s in r['ppc_page_state'] if (s['Page']['PID'],s['Page']['VPN']) in shared),shared_pages_with_all_four_known_estimates=sum(all(s['Demands'].get(str(g),{}).get('Value') is not None for g in [1,2,3,4]) for s in r['ppc_page_state'] if (s['Page']['PID'],s['Page']['VPN']) in shared),same_shared_pages=len(shared_access),per_page_accesses=shared_access,per_gpu_logical=Counter(q['GPU'] for q in qs),genuine_tier1_triggers=len(faults),predictions=len(r['handoffs']),known_prediction_estimates=known,candidate_instances=len(instances),prediction_accuracy=ratio(sum(candidate.values()),len(candidate)),candidate_instance_accuracy=ratio(sum(instances),len(instances)),ppc_reasons=reasons,proposal_selected_requester_destination=selected,proposals=len(proposals),outcomes=Counter(e['status'] for e in ledger),native_migrations=len(moves),initiating_demand_migrations=sum(not x['speculative'] for x in moves),speculative_migrations=len(speculative),nonrequester_migrations=sum(x['destination']!=x['requester'] for x in moves),data_prefetch_accuracy=ratio(sum(x['useful'] for x in speculative),len(speculative)),timely_local_data_page_coverage=ratio(len(covered.intersection(baseline)),len(baseline)),timely_local_data_access_coverage=ratio(sum(n for k,n in baseline.items() if k in covered),sum(baseline.values())),physical_pte_completions=len(maps),new_speculative_pte_services=len(ptes),pte_prefetch_accuracy=ratio(sum(o['used_before_invalidation'] for o in ptes),len(ptes)),rdma_by_requester=remote,pmc_bytes=r['metrics']['CopyBytes'],per_gpu_migrations=source_retained,postcommit_destination_local_mappings=postlocal,free_pages=free,actual_cu_completions_during_copy=[sum(a<t<b for t in completion_times) for a,b in allcopy],native_ack_audit=f.native_ack_audit(d,hist,[1,2,3,4]),timing=timing)
 write(OUT/'pte-ledger.json',ptes);write(OUT/'action-ledger.json',ledger);write(OUT/'native-ledger.json',moves);write(OUT/'metrics.json',summary)
 return summary

def main():
 OUT.mkdir(exist_ok=True)
 rows=read(COHORT/'measurements.json');timings={};checks=[]
 for row in rows:
  d=COHORT/row['directory'];r,cfg=read(d/'run.json'),read(d/'config.json');hist=r.get('migration_history') or []
  assert r['correct'] and r['complete'] and r['synthetic_triggers']==0 and not r['unfinished_cu_requests']
  assert r['cu_requests']==r['cu_completed_logical_requests']+r['cu_replayed_attempts']
  if row['mode']=='off':
   copies=32 if row['profile']=='shared' else 32*len(cfg['gpu_ids'])//2
   extra=Counter({2:copies}) if row['profile']=='shared' else Counter({g:32 for g in cfg['gpu_ids'] if g%2==0})
  else:
   copies=len(hist);extra=Counter(h['Token']['DestinationGPU'] for h in hist)
   assert copies==(r.get('executor') or {}).get('Migrations',0)
   assert len({(h['Token']['PID'],h['Token']['VAddr'],h['Token']['Allocation']) for h in hist})==copies
   for h in hist:
    assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned'] and h['Committed']['DeviceID']==h['Token']['DestinationGPU']
   for op in r.get('operation_uses') or []:
    if op['kind']=='migrate':assert op['confirmed_ns']>=op['native_complete_ns']>=op['data_complete_ns']
  assert r['metrics']['CopyBytes']==copies*4096 and r['metrics']['CopyPulls']==copies*64
  free={str(g):1048576-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-extra[g] for g in cfg['gpu_ids']};assert free==r['dram_capacity']['final_available_pages']
  counter=r.get('modeled_counter')
  if counter:
   assert counter['Pending']==counter['Duplicate']==counter['Lookup']['Failed']==counter['Lookup']['WrongSource']==0
   est=r['estimator'];assert counter['Counted']==est['InputUnits']==est['Admitted'] and est['InputUnits']==est['SampledUnits']+est['PendingUnits']+est['DroppedUnits']
  if row['profile'] in ['two','pairs']:
   pair_count=len(cfg['gpu_ids'])//2;assert copies==31*pair_count and r['ppc']['MigrationProposals']==34*pair_count and r['ppc']['Failed']==2*pair_count and r['ppc']['Cancelled']==pair_count
   spec=[o for o in r['operation_uses'] if o['kind']=='migrate' and o['speculative']]
   assert len(spec)==14*pair_count and all(o['destination_timely_before_first_demand'] and o['destination_later_logical_data_demands']>0 for o in spec)
  checks.append(dict(directory=row['directory'],logical_completions=r['cu_completed_logical_requests'],copies=copies,per_gpu_migrations=extra,free_pages=free,correct=True,source_retained=True))
 write(OUT/'all-run-native-checks.json',checks)
 for mode in ['off','visibility','count-combined']:
  rs=[r for r in rows if r['profile']=='shared' and r['mode']==mode]
  timings[mode]=desc([r['total_ns'] for r in rs]);timings[mode]['runs']=rs
 for mode,x in timings.items():
  x['stock_speedup']=timings['off']['median_ns']/x['median_ns'];x['visibility_speedup']=timings['visibility']['median_ns']/x['median_ns']
  for control in ['off','visibility']:
   b={r['trial']:r['total_ns'] for r in timings[control]['runs']};x['paired_cost_vs_'+control+'_ns']=[r['total_ns']-b[r['trial']] for r in x['runs']]
 write(OUT/'timings.json',timings)
 score(COHORT/'shared-count-combined-1',COHORT/'shared-visibility-1')
 # Reuse the old pair scorer and preserved matched visibility controls. These
 # controls have identical native cold mappings and data-request signatures.
 for name,control,label in [('pairs-count-combined-1',ROOT/'results/libra/p09f/cohort/base-visibility-1','four-pair-control'),('two-count-combined-1',ROOT/'results/libra/p08v/workload-verified/handoff-visibility-1','two-control')]:
  summary,moves,actions=f.score(COHORT/name,control)
  for suffix,value in [('metrics',summary),('migrations',moves),('actions',actions)]:write(OUT/(label+'-'+suffix+'.json'),value)
 print('P9G matched data roots, original objects, all outcomes, native ACKs, destination locality and metrics reconciled')
if __name__=='__main__':main()
