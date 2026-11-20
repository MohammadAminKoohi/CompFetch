#!/usr/bin/env python3
"""Read-only exhaustive audit of accepted P10K records. Never online policy input."""
import bisect,collections,gzip,hashlib,json,statistics,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;K=ROOT/'results/libra/p10k'
sys.path.insert(0,str(K));import run as old;import score as scoring
load=old.load;write=old.write;rows=old.rows;ns=lambda x:round(x*1e9,6)
def small(x):return None if x is None else {k:x[k] for k in ('OriginalID','ID','GPU','CU','VA','Bytes','Write','Path','OriginalStartNS','EndNS','OwnerAtCompletion')}
def span_union(xs):
 out=[]
 for a,b in sorted(xs):
  assert b>=a
  if out and a<=out[-1][1]:out[-1][1]=max(out[-1][1],b)
  else:out.append([a,b])
 return sum(b-a for a,b in out)
def region(v,cfg):
 for i,r in enumerate(cfg['shared_regions']):
  if r['Address']//4096<=v<(r['Address']+r['Bytes'])//4096:return dict(kind='shared_frontend',channel=i+1,producer=r['Producer'],consumers=r['Consumers'])
 return dict(kind='other_allocation')
def run_audit(rep):
 name=f'{rep}-selective';p=K/'evaluation'/name;r=load(p/'run.json');cfg=load(p/'config.json');assert r['complete'] and r['correct'] and not r['unfinished_cu_requests']
 metric=next(x for x in load(K/'evaluation-analysis/measurements.json') if x['name']==name)
 initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']};pid=cfg['pid']
 history=collections.defaultdict(list)
 for h in r['migration_history']:history[h['Token']['PID'],h['Token']['VAddr']//4096].append(h)
 def binding(key,t):
  v=initial.get(key)
  if v is None:return None
  owner,pa,version=v['Page']['DeviceID'],v['Page']['PAddr'],v['Binding']['Version'];pending=None
  for h in history[key]:
   if ns(h['Times']['committed'])<=t:owner,pa,version=h['Committed']['DeviceID'],h['Committed']['PAddr'],h['Token']['Mapping']+1
   elif ns(h['Times']['admitted'])<=t:pending=h['ActionID']
  return dict(PID=key[0],VPN=key[1],allocation=v['Binding']['Allocation'],mapping=version,owner=owner,PA=pa,unified=v['Page']['Unified'],pending=pending)
 q=old.logical(p);demands=collections.defaultdict(list)
 for x in q:
  if x['Path']!='instruction':demands[pid,x['VA']//4096,x['GPU']].append(x)
 for v in demands.values():v.sort(key=lambda x:(x['OriginalStartNS'],x['OriginalID']))
 handoffs={h['prediction']['event_id']:h for h in r['handoffs']};decisions=[d for h in r['handoffs'] for d in h['ppc']['Entries']]
 contexts={};learns=[];ways={};monitor=None;binds={};first_obs={};reports={};owner_reports={};local_counts=collections.Counter();learn_by_event={};proofs={};ppc_reports=collections.defaultdict(dict);selection={}
 def capture_decision(d):
  key=d['Request']['Page']['PID'],d['Request']['Page']['VPN'];table=ppc_reports[key];gpu=d['Request']['Event']['gpu_id']
  assert d['UsedRequesterEstimate']==table.get(gpu,{}).get('value'),(d,table)
  if d['Reason']=='insufficient_source_estimate':assert table.get(d['From'],{}).get('value') is None
  if d['Reason']=='insufficient_requester_estimate':assert table.get(gpu,{}).get('value') is None
  if d['ID']:
   selection[d['ID']]={str(g):v.copy() for g,v in table.items()}
   if d['Action']=='migrate':
    high=max(v['value'] for v in table.values() if v['value'] is not None);source=table[d['From']]['value']
    assert table[d['To']]['value']==high and int(d['Benefit'])==370*(high-source)>4648
 # Replay recorded MMAT learning mutations for provenance only. No candidate or
 # policy decision is generated. Full-trace pilot independently checks each VPN.
 for e in rows(p/'pipeline.jsonl.gz'):
  kind,d=e['kind'],e['data'];cause=e['cause'];eid=cause['event_id']
  if kind=='monitor':monitor=e
  elif kind=='owner' and d.get('Reassigned'):ppc_reports[d['Page']['PID'],d['Page']['VPN']]={}
  elif kind=='learn':
   assert monitor['cause']['event_id']==eid and d['way']==monitor['data']['way'] and not d['duplicate']
   m=monitor['data'];source=tuple(m[k] for k in ('gpu_id','sm_id','process_id'));wk=(*source,d['way']);prev=ways.get(wk)
   vpn=m['monitor_vpn'] if d['allocated'] else prev['VPN']+d['stride'];assert vpn>=0
   row=dict(run=name,source=list(source),way=d['way'],VPN=vpn,prior_VPN=prev['VPN'] if prev else None,original_request=cause['id'].split(':')[2],cause=cause,learning=d,monitor=m,region=region(vpn,cfg))
   learns.append(row);learn_by_event[eid]=row;ways[wk]=row
  elif kind=='local_counter_bind':binds[d['generation']]=e
  elif kind=='observation' and d['Result']['status']=='admitted':
   v=d['Input'];key=tuple(v['Origin'][k] for k in ('gpu_id','sm_id','process_id'))+(v['Page']['VPN'],v['native_lifetime']['Allocation'],v['native_lifetime']['Mapping']);first_obs.setdefault(key,e)
  elif kind=='local_owner_estimate' and d.get('Monitor'):
   reports.setdefault(d['Monitor']['cause']['id'],e);owner_reports[cause['id']]=e
   ppc_reports[d['Page']['PID'],d['Page']['VPN']][d['Source']['gpu_id']]=dict(value=d['Count'],CU=d['Source']['sm_id'],monitor=d['Monitor'],cause=cause,kind='completed_local_owner_way_report')
  elif kind=='local_counter_retire':
   for table in ppc_reports.values():
    for value in table.values():
     if value['monitor'] and value['monitor']['token']==d:value['value']=None;value['retired_cause']=cause
  elif kind=='local_counter_lookup_completion':local_counts[d['Status']]+=1
  elif kind=='native_resume':
   decisions.extend(d['Decisions'])
   for decision in d['Decisions']:capture_decision(decision)
  elif kind=='handoff':
   pred=d['prediction'];assert handoffs[eid]==d
   src=tuple(pred[k] for k in ('gpu_id','sm_id','process_id'));way=pred['way'];prior=[x for x in learns if tuple(x['source'])==src and x['way']==way]
   contexts[eid]=dict(run=name,prediction=pred,learning_events=[x['cause']['event_id'] for x in prior],last_learning=prior[-1] if prior else None,way_last_VPN=ways[(*src,way)]['VPN'] if way is not None else None)
   if not pred['suppressed']:
    for candidate in [pred['initiating'],*pred['candidates']]:
     ppc_reports[pred['process_id'],candidate['vpn']][pred['gpu_id']]=dict(value=candidate['estimated_accesses'],CU=pred['sm_id'],monitor=candidate.get('estimate_evidence'),cause=d['ppc']['Entries'][0]['Cause'],kind='original_prefetch_report',prediction_event=pred['event_id'])
   for decision in d['ppc']['Entries']:capture_decision(decision)
 # Final-state equality proves compact recorded-learning reconstruction did not
 # infer a different historical page stream from stride compression.
 for state in r['mmat_state']:
  src=tuple(state[k] for k in ('gpu_id','sm_id','process_id'))
  for w,way in enumerate(state['ways']):
   if way['valid']:assert ways[(*src,w)]['VPN']==way['last_vpn']
 for state in r['ppc_page_state']:
  key=state['Page']['PID'],state['Page']['VPN'];table=ppc_reports[key]
  assert set(table)=={int(g) for g in state['Demands']}
  for g,value in state['Demands'].items():
   receipt=table[int(g)];assert receipt['value']==value['Value'] and receipt['CU']==value['CU'] and receipt['monitor']==value.get('Monitor')
 assert len(learns)==r['stream']['learned'] and len(decisions)==r['ppc']['Evaluations']
 def evidence(proof,at):
  if proof is None:return None
  t=proof['token'];assert proof['cause']['event_id']<=at['event_id'] and proof['cause']['sim_time_s']<=at['sim_time_s']
  b=binds[t['generation']];assert b['data']==t
  native=binding((t['process_id'],t['monitor_vpn']),ns(proof['cause']['sim_time_s']))
  assert native and (native['allocation'],native['mapping'],native['owner'])==(t['allocation_generation'],t['mapping_version'],t['gpu_id'])
  key=tuple(t[k] for k in ('gpu_id','sm_id','process_id','monitor_vpn','allocation_generation','mapping_version'))
  obs=first_obs[key];assert b['cause']['event_id']<=obs['cause']['event_id']<=proof['cause']['event_id']
  # Every native report used here is emitted at a genuine successfully
  # completed local lookup, matched by its original report/token identity.
  report=reports.get(proof['cause']['id']);assert report and report['data']['Monitor']==proof and report['cause']['event_id']<=at['event_id']
  out=dict(used=proof,binding_cause=b['cause'],first_observation=obs,report=report)
  proofs[t['generation'],proof['cause']['id']]=out
  return dict(monitor_generation=t['generation'],report_id=proof['cause']['id'])
 for eid,c in contexts.items():
  p0=c['prediction'];ev=p0.get('initiating') or {};c['requester_provenance']=evidence(ev.get('estimate_evidence'),dict(event_id=eid,sim_time_s=p0['sim_time_s']))
 # Original action stages/IDs only; replace duplicate full handoffs with refs.
 actions={};native_by_id={};native_times=collections.defaultdict(dict);new=set();stage_rows=collections.defaultdict(list)
 for a in rows(p/'actions.jsonl.gz'):
  d=a.get('Decision');n=a.get('Native')
  if n:
   native_by_id[n['Request']['ID']]=n
   native_times[n['Request']['ID']][a['Stage']]=ns(a['TimeS'])
   if n.get('NewMappingService'):new.add(n['Request']['ID'])
  if d and d['ID']:
   z=actions.setdefault(d['ID'],dict(decision=d));assert z['decision']==d
   stage_rows[d['ID']].append(dict(stage=a['Stage'],time_ns=ns(a['TimeS']),observed_through=a['ObservedThrough'],failure=a['Failure']))
   if a['Stage'] in ('queued','issued','confirmed','rejected','cancelled_before_issue'):
    z[a['Stage']]={k:a.get(k) for k in ('Request','Response','RequesterEvidence','Failure','ObservedThrough')}
 for id,a in actions.items():
  d=a['decision'];a['stages']=stage_rows[id]
  for stage in ('queued','issued'):
   if stage in a:evidence(a[stage]['RequesterEvidence'],d['Cause'])
  source=d.get('used_source_evidence')
  if source:
   evidence(source['Monitor'],d['Cause']);report=owner_reports.get(source['Cause']['id'])
   if report:
    assert report['data']['Page']==d['Request']['Page'] and report['data']['Count']==source['Value'] and report['data']['Source']['gpu_id']==d['From']
    assert report['cause']['event_id']<=d['Cause']['event_id'];a['source_owner_report']=report
   else:
    prior=handoffs[source['Cause']['event_id']]['prediction']
    assert prior['gpu_id']==d['From'] and prior['sm_id']==source['CU']
    estimate=next(x for x in [prior['initiating'],*prior['candidates']] if x and x['vpn']==d['Request']['Page']['VPN'])
    assert estimate['estimated_accesses']==source['Value'] and estimate['estimate_evidence']==source['Monitor']
    a['source_owner_report']=dict(kind='previous_original_PPC_prefetch_report',prediction_event=prior['event_id'],request=prior['request_id'],source_GPU=prior['gpu_id'],source_CU=prior['sm_id'],candidate=estimate)
 # Unique candidate population uses exactly P8S birth/requester key and ROI.
 candidates={};instances=[];dec_by_ctx=collections.defaultdict(list)
 for d in decisions:dec_by_ctx[d['Request']['Event']['event_id'],d['Request']['Page']['VPN']].append(d)
 for eid,h in handoffs.items():
  pred=h['prediction'];t=ns(pred['sim_time_s']);gpu=pred['gpu_id']
  for c in pred['candidates']:
   key=(pid,c['vpn']);b=binding(key,t);life=(pid,b['allocation'] if b else None,c['vpn'],gpu)
   future=[x for x in demands[*key,gpu] if x['OriginalStartNS']>t];assert not any(x['OriginalStartNS']==t for x in demands[*key,gpu])
   stripes=[dict(stride=s['stride'],count=s['count'],total=s['total'],depth=s['depth'],step=(c['vpn']-pred['vpn'])//s['stride']) for s in pred['stride_predictions'] if s['stride'] and (c['vpn']-pred['vpn'])%s['stride']==0 and 1<=(c['vpn']-pred['vpn'])//s['stride']<=s['depth']];assert stripes
   inst=dict(event=eid,CU=pred['sm_id'],request=pred['request_id'],prediction_ns=t,candidate=c,binding=b,actual_future_same_requester=bool(future),stride_paths=stripes,decisions=dec_by_ctx[eid,c['vpn']])
   z=candidates.setdefault(life,dict(run=name,lifetime=list(life),instances=[]));z['instances'].append(inst);instances.append(inst)
 for life,z in candidates.items():
  _,birth,vpn,gpu=life;ds=demands[pid,vpn,gpu];others=[x for g in cfg['gpu_ids'] if g!=gpu for x in demands[pid,vpn,g]];hit=any(x['actual_future_same_requester'] for x in z['instances'])
  cat='future_same_requester' if hit else 'same_requester_only_before_predictions' if ds else 'only_other_GPU' if others else 'allocated_never_GPU_data_demanded' if birth is not None else 'unallocated_never_GPU_data_demanded'
  z.update(classification=cat,requester_total_demands=len(ds),other_GPU_demands=dict(collections.Counter(x['GPU'] for x in others)),first_requester_demand=small(ds[0]) if ds else None,last_requester_demand=small(ds[-1]) if ds else None,region=region(vpn,cfg),owner_changes=[dict(action=h['ActionID'],token=h['Token'],times=h['Times']) for h in history[pid,vpn]])
 counts=collections.Counter(x['classification'] for x in candidates.values());assert len(candidates)==metric['unique_accuracy']['denominator'] and counts['future_same_requester']==metric['unique_accuracy']['numerator']
 assert len(instances)==metric['instance_accuracy']['denominator'] and sum(x['actual_future_same_requester'] for x in instances)==metric['instance_accuracy']['numerator']
 # Every completed map has a real native grant; only genuinely new speculative
 # services enter the P8S 724-service denominator.
 ptes=[];moves=[];byuse={u['decision_id']:u for u in r['operation_uses']}
 for id,u in byuse.items():
  a=actions[id];d=a['decision'];pred=handoffs[d['Request']['Event']['event_id']]['prediction'];t=ns(pred['sim_time_s']);key=(u['pid'],u['vpn']);gpu=u['requester'];ds=demands[*key,gpu]
  stages={x['stage']:x['time_ns'] for x in a['stages']};stages.update(native_times[u['native_request_id']]);assert all(abs(stages[k]-v)<1e-5 for k,v in u['stages_ns'].items() if k in stages),(id,stages,u['stages_ns'])
  fin=u['native_complete_ns'];row=dict(run=name,decision=d,PPC_reports_at_decision=selection[id],original_prediction_event=pred['event_id'],prediction_ns=t,request=a['confirmed']['Request'],response=a['confirmed']['Response'],stages_ns=stages,source_owner_report=a.get('source_owner_report'),first_requester_demand=small(ds[0]) if ds else None,last_requester_demand=small(ds[-1]) if ds else None,last_requester_completion=small(max(ds,key=lambda x:x['EndNS'])) if ds else None,region=region(key[1],cfg))
  if u['kind']=='map':
   if u['native_request_id'] not in new or not u['speculative']:continue
   token=a['confirmed']['Response']['Visibility'];h=next((h for h in history[key] if h['Token']['Mapping']==token['Mapping']),None)
   page=a['confirmed']['Response']['Page'];request=a['confirmed']['Request']
   assert (token['PID'],token['VAddr'],token['Allocation'],token['Mapping'],token['Owner'],token['PAddr'])==(request['PID'],request['VAddr'],request['Expected']['Allocation'],request['Expected']['Version'],page['DeviceID'],page['PAddr'])
   stop=ns(h['Times']['admitted']) if h else float('inf');cut=ns(h['Times']['copy_started']) if h else float('inf')
   used=[x for x in ds if x['EndNS']>fin and x['OriginalStartNS']<stop and x['EndNS']<cut and x['OwnerAtCompletion']==token['Owner']]
   assert bool(used)==scoring.j.pte_used_in_grant_lifetime(u,dict(Request=a['confirmed']['Request'],Response=a['confirmed']['Response']),demands,{h['ActionID']:dict(token=h['Token'],times_ns={k:ns(v) for k,v in h['Times'].items()}) for h in r['migration_history']})
   if used:cat='used_in_valid_grant_lifetime'
   elif not ds:cat='requester_never_data_demands_page'
   elif all(x['EndNS']<=fin for x in ds):cat='all_requester_work_finished_before_service'
   elif h and any(x['EndNS']>=cut or x['OriginalStartNS']>=stop for x in ds):cat='later_demand_outside_old_mapping_lifetime'
   else:cat='later_completion_does_not_use_granted_owner_lifetime'
   row.update(classification=cat,used_count=len(used),first_use=small(used[0]) if used else None,grant_lifetime_end_ns=stop if h else None,cut_copy_ns=cut if h else None,genuinely_new=True,already_Ready_or_demand_join=False,service_ns=fin-stages['native_admitted'],queue_ns=stages['issued']-stages['queued'],first_demand_before_prediction=bool(ds and ds[0]['OriginalStartNS']<t),first_demand_before_completion=bool(ds and ds[0]['OriginalStartNS']<fin))
   ptes.append(row)
  elif u['kind']=='migrate' and u['speculative']:
   h=next(h for h in r['migration_history'] if h['ActionID']==id);dest=h['Token']['DestinationGPU'];destds=demands[*key,dest];later=[x for x in destds if x['OriginalStartNS']>ns(h['Times']['complete'])]
   assert not later
   row.update(native=h,destination_demands=len(destds),first_destination_demand=small(destds[0]) if destds else None,last_destination_demand=small(destds[-1]) if destds else None,last_destination_completion=small(max(destds,key=lambda x:x['EndNS'])) if destds else None,post_completion_local_uses=0,selected_destination_is_declared_consumer=dest in region(key[1],cfg).get('consumers',[]),selected_destination_is_any_actual_user=bool(destds),native_queue_ns=stages['issued']-stages['queued'],all_destination_work_done_before_native_admission=bool(destds and max(x['EndNS'] for x in destds)<ns(h['Times']['admitted'])),requester_evidence=a['queued']['RequesterEvidence'],classification='no_destination_demand' if not destds else 'destination_work_already_finished')
   moves.append(row)
 assert len(ptes)==metric['pte_accuracy']['denominator'] and sum(x['used_count']>0 for x in ptes)==metric['pte_accuracy']['numerator']
 assert len(moves)==metric['data_accuracy']['denominator'] and sum(x['post_completion_local_uses'] for x in moves)==0
 # Real interval partition: migration lifetimes are serialized. Kernel/native
 # intersections are not summed with each other as independent workload stalls.
 role_spans=collections.defaultdict(list);copy_spans=[]
 for h in r['migration_history']:
  role='speculative' if byuse[h['ActionID']]['speculative'] else 'initiating_demand';role_spans[role].append((ns(h['Times']['admitted']),ns(h['Times']['complete'])));copy_spans.append((ns(h['Times']['copy_started']),ns(h['Times']['copy_complete'])))
 allspans=sum(role_spans.values(),[]);assert span_union(allspans)==sum(b-a for a,b in allspans)
 ppc_categories=collections.Counter((d['Action'],d['Reason']) for d in decisions)
 facts=dict(run=name,unique_candidate_categories=dict(counts),unique_total=len(candidates),unique_TP=counts['future_same_requester'],instance_total=len(instances),instance_TP=sum(x['actual_future_same_requester'] for x in instances),PTE_categories=dict(collections.Counter(x['classification'] for x in ptes)),PTE_total=len(ptes),PTE_used=sum(x['used_count']>0 for x in ptes),data_categories=dict(collections.Counter(x['classification'] for x in moves)),speculative_data=len(moves),native_migrations=len(r['migration_history']),learning_events=len(learns),learning_skipped=dict(collections.Counter(x['learning'].get('skipped','tracked_or_allocated') for x in learns)),ways_used=dict(collections.Counter(str(x['way']) for x in learns)),local_completion_status=dict(local_counts),native_role_union_ns={k:span_union(v) for k,v in role_spans.items()},native_interval_union_ns=span_union(allspans),copy_union_ns=span_union(copy_spans),complete_ns=r['total_end_to_end_ns'],PPC_decision_categories=[dict(action=k[0],reason=k[1],count=v) for k,v in sorted(ppc_categories.items())],proof_receipts=len(proofs),estimated_control_CPU_time='unmodeled',new_simulator_runs=0)
 write(OUT/'runs'/name/'candidates.json',list(candidates.values()));write(OUT/'runs'/name/'prediction-contexts.json',list(contexts.values()));write(OUT/'runs'/name/'learning.json',learns);write(OUT/'runs'/name/'monitor-evidence.json',[dict(key=list(k),**v) for k,v in proofs.items()]);write(OUT/'runs'/name/'PTE-services.json',ptes);write(OUT/'runs'/name/'speculative-data.json',moves);write(OUT/'runs'/name/'summary.json',facts)
 print(name,json.dumps(facts),flush=True)
 return facts
if __name__=='__main__':
 old.check_seal();summary=[run_audit(i) for i in range(1,6)];write(OUT/'summary.json',summary);assert sum(x['unique_total'] for x in summary)==1747 and sum(x['unique_TP'] for x in summary)==190 and sum(x['PTE_total'] for x in summary)==724 and sum(x['PTE_used'] for x in summary)==21 and sum(x['speculative_data'] for x in summary)==18
