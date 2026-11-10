#!/usr/bin/env python3
"""Exhaust actual deferred dispositions and native PTE timing; offline only."""
import collections,gzip,hashlib,json,statistics
from pathlib import Path
O=Path(__file__).resolve().parent
def rows(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def key(r):
 e=r['Event'];p=r['Page'];return (p['PID'],p['VPN'],e['gpu_id'],e['sm_id'],e['event_id'],e['request_id'],r['Kind'],r['Speculative'])
def digest(x):return hashlib.sha256(json.dumps(x,sort_keys=True).encode()).hexdigest()
def review(d):
 r=json.loads((d/'run.json').read_text());wait={};res=[];retired=[];terminal={};native={};times={};new=set();admissions={}
 for a in rows(d/'actions.jsonl.gz'):
  dec=a.get('Decision') or {};h=a.get('Handoff');q=a.get('Request') or {};stage=a['Stage'];t=round(a['TimeS']*1e9)
  if stage=='no_physical_action' and dec['Reason']=='pending_action':
   k=key(dec['Request']);assert k not in wait;wait[k]=dict(original=dec,prediction_sha256=digest(h['prediction']),retained_ns=t)
  if stage=='resumed':
   k=key(dec['Request']);assert k in wait;w=wait[k];assert digest(h['prediction'])==w['prediction_sha256']
   assert dec['Request']['Event']=={k:v for k,v in h['prediction'].items() if k in ['gpu_id','sm_id','process_id','event_id','sim_time_s','request_id','vpn']}
   assert dec['Cause']['event_id']>=dec['Request']['Event']['event_id'] and dec['Cause']['sim_time_s']>=dec['Request']['Event']['sim_time_s']
   res.append(dict(identity=k,original_prediction_sha256=w['prediction_sha256'],retained_ns=w['retained_ns'],resumed_ns=t,original_blocker=w['original']['RelatedPending'],decision=dec))
   del wait[k]
  if stage=='retired_waiter':retired.append(a)
  if q.get('ID'):times.setdefault(q['ID'],{})[stage]=t
  if stage=='queued' and q.get('ID'):native[q['ID']]=a
  n=a.get('Native')
  if n and n.get('NewMappingService'):new.add(n['Request']['ID'])
  if stage in ['confirmed','rejected','cancelled_before_issue'] and dec.get('ID'):terminal[dec['ID']]=stage
 assert len(res)==r['ppc']['Resumed']==r['executor']['Resumed']
 assert not wait and r['ppc']['Waiting']==0 and r['ppc']['Pending']==0
 assert r['executor']['WaitingRetained']==len(res)+len(retired)
 for w in res:
  assert w['original_blocker'] in terminal
  if w['decision']['ID']:
   assert w['decision']['ID'] in terminal
   w['native_outcome']=terminal[w['decision']['ID']]
 # Earliest native local sample and binding for the ACTUALLY used estimate.
 pipe=list(rows(d/'pipeline.jsonl.gz'));binds={};observations=[];learn=[];known=[]
 for a in pipe:
  if a['kind']=='local_counter_bind':binds[a['data']['generation']]=a
  if a['kind']=='observation':observations.append(a)
  if a['kind']=='monitor':learn.append(a)
  if a['kind']=='local_owner_estimate':known.append(a)
 timelines=[]
 for u in r['operation_uses'] or []:
  if u['kind']!='map' or u['native_request_id'] not in new:continue
  q=native[u['native_request_id']];pred=q['Handoff']['prediction'];proof=q.get('RequesterEvidence') or pred['initiating'].get('estimate_evidence');first=None;bound=None;monitor=None;first_known=None
  if proof:
   token=proof['token'];bound=binds.get(token['generation']);start=bound['cause']['event_id'] if bound else 0
   same=lambda s:all(s[z]==token[z] for z in ['gpu_id','sm_id','process_id'])
   first=next((a for a in observations if a['data']['Result']['status']=='admitted' and same(a['data']['Input']['Origin']) and a['data']['Input']['Page']['VPN']==token['monitor_vpn'] and start<=a['cause']['event_id']<=proof['cause']['event_id']),None)
   candidates=[a for a in learn if same(a['data']) and a['data']['way']==token['way'] and a['cause']['event_id']<=(bound or {'cause':proof['cause']})['cause']['event_id']]
   monitor=candidates[-1] if candidates else None
   first_known=next((a for a in known if (a['data'].get('Monitor') or {}).get('token')==token),None)
  t=dict(operation=u,original_prediction_event=pred['event_id'],original_prediction_ns=round(pred['sim_time_s']*1e9),prediction_request_id=pred['request_id'],used_estimate=proof,preceding_way_monitor_event=monitor,local_counter_binding=bound,earliest_eligible_observation=first,first_known_monitor_estimate=first_known,native_audit_times=times[u['native_request_id']])
  t['earlier_predictions_before_first_demand']=[v for h in r['handoffs'] for v in h['ppc']['Entries'] if (v['Request']['Page']['PID'],v['Request']['Page']['VPN'],v['Request']['Event']['gpu_id'])==(u['pid'],u['vpn'],u['requester']) and round(v['Request']['Event']['sim_time_s']*1e9)<u['first_data_demand_ns']]
  timelines.append(t)
 decisions=[v for h in r['handoffs'] for v in h['ppc']['Entries']]+[x['decision'] for x in res]
 assert len(decisions)==r['ppc']['Evaluations']
 benefits=collections.Counter(v['Benefit'] for v in decisions if v['Benefit'])
 positive=[int(b) for b in benefits if int(b)>0]
 def span(xs):
  xs=list(xs);return dict(count=len(xs),minimum=min(xs),median=statistics.median(xs),maximum=max(xs)) if xs else dict(count=0)
 timing=dict(prediction_after_original_first_demand_ns=span(x['original_prediction_ns']-x['operation']['first_data_demand_ns'] for x in timelines if x['operation']['first_data_demand_ns']>=0),PPC_decision_after_prediction_ns=span(round(native[x['operation']['native_request_id']]['Decision']['Cause']['sim_time_s']*1e9)-x['original_prediction_ns'] for x in timelines),native_PTE_service_ns=span(x['operation']['native_complete_ns']-x['operation']['stages_ns']['native_admitted'] for x in timelines),retained_to_resumed_ns=span(x['resumed_ns']-x['retained_ns'] for x in res),known_monitor_before_first_demand=sum(x['first_known_monitor_estimate'] is not None and round(x['first_known_monitor_estimate']['cause']['sim_time_s']*1e9)<x['operation']['first_data_demand_ns'] for x in timelines),known_monitor_after_or_at_first_demand=sum(x['first_known_monitor_estimate'] is not None and round(x['first_known_monitor_estimate']['cause']['sim_time_s']*1e9)>=x['operation']['first_data_demand_ns'] for x in timelines),known_monitor_report_unavailable=sum(x['first_known_monitor_estimate'] is None for x in timelines))
 policy=dict(evaluations=len(decisions),actions_and_reasons=dict(collections.Counter(v['Action']+':'+v['Reason'] for v in decisions)),signed_benefits_ns=dict(benefits),largest_positive_benefit_ns=max(positive) if positive else None,configured_migration_cost_ns=4648,requester_unknown=sum(v['UsedRequesterEstimate'] is None for v in decisions),source_evidence_known=sum(v.get('used_source_evidence') is not None for v in decisions),note='MMAT way estimates are causal historical estimates, not exact future page counts; all future demand scoring is offline only')
 return dict(source=str(d),correct=True,original_predictions=len(r['handoffs']),retained=r['executor']['WaitingRetained'],resumed=len(res),retired=len(retired),remaining=0,dispositions=dict(collections.Counter(x['decision']['Action']+':'+x['decision']['Reason'] for x in res)),resumed_requests=res,new_PTE_services=len(new),PTE_timelines=timelines,predictions_after_first_demand=sum(x['operation']['first_data_demand_ns']>=0 and x['original_prediction_ns']>=x['operation']['first_data_demand_ns'] for x in timelines),pages_with_earlier_predictions_before_first_demand=sum(bool(x['earlier_predictions_before_first_demand']) for x in timelines),timely=sum(x['operation']['timely_before_first_demand'] for x in timelines),timing=timing,policy=policy)
if __name__=='__main__':
 d=O/'evaluation/512-1-count-combined';v=review(d);(O/'lifecycle-and-timeliness.json').write_text(json.dumps(v,indent=2)+'\n');print({k:v[k] for k in ['retained','resumed','remaining','dispositions','new_PTE_services','predictions_after_first_demand','timely']})
 reviews=[]
 for mode in ['count-pte','count-combined']:
  for rep in range(1,6):
   d=O/'evaluation'/f'512-{rep}-{mode}';a=v if mode=='count-combined' and rep==1 else review(d)
   reviews.append({k:a[k] for k in ['source','correct','retained','resumed','retired','remaining','dispositions','resumed_requests']})
 (O/'all-resumption-review.json').write_text(json.dumps(reviews,indent=2)+'\n')
 print('exact original-provenance/blocker/outcome checks:',len(reviews),'runs,',sum(a['resumed'] for a in reviews),'resumptions')
