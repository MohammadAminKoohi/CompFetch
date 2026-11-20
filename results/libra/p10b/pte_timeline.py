#!/usr/bin/env python3
"""Read-only retrospective causality of P10A stationary MT PTEs; never policy input."""
import collections,gzip,json,statistics
from pathlib import Path
R=Path(__file__).resolve().parents[3];D=R/'results/libra/p10a/representative-validation/transpose-original';O=R/'results/libra/p10b'
def rows(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def ns(s):return round(s*1e9)
r=json.loads((D/'run.json').read_text());tr=list(rows(D/'trace.jsonl.gz'));pipe=list(rows(D/'pipeline.jsonl.gz'))
new={a['Native']['Request']['ID'] for a in rows(D/'actions.jsonl.gz') if a.get('Native') and a['Native'].get('NewMappingService')}
by_dec={dec['ID']:(h,dec) for h in r['handoffs'] for dec in h['ppc']['Entries'] if dec['ID']}
result=[]
for u in r['operation_uses']:
 if u['native_request_id'] not in new:continue
 h,dec=by_dec[u['decision_id']];p=h['prediction'];est=p['initiating']['estimate_evidence'];token=est['token']
 def same_token(x):return all(x.get(k)==v for k,v in token.items() if k not in ['allocation_generation','mapping_version'])
 monitor=next((x for x in pipe if x['kind'] in ['monitor','local_counter_bind'] and same_token(x['data'])),None)
 misses=[x for x in tr if x['gpu_id']==p['gpu_id'] and x['sm_id']==p['sm_id'] and x['event_type']=='tlb_miss' and x['source_tlb_level']=='L2' and x['access_path']=='vector']
 demands=[x for x in tr if x['event_type']=='demand_access' and x['access_path']!='instruction' and x['gpu_id']==u['requester'] and x['vpn']==u['vpn']]
 grants=[x for x in tr if x['event_type']=='visibility_grant' and x['gpu_id']==u['requester'] and x['vpn']==u['vpn']]
 trigger=next(x for x in tr if x['event_id']==p['event_id'])
 trigger_issue=next(x for x in tr if x['event_type']=='demand_access' and x['root_request_id']==trigger['root_request_id'])
 end=[x for x in tr if x['event_type']=='demand_complete' and x['access_path']!='instruction' and x['gpu_id']==u['requester'] and x['vpn']==u['vpn']]
 timeline=dict(native_id=u['native_request_id'],decision_id=dec['ID'],pid=u['pid'],vpn=u['vpn'],gpu=p['gpu_id'],cu=p['sm_id'],prediction_request=p['request_id'],prediction_event=p['event_id'],initiating_vpn=p['vpn'],speculative=u['speculative'],first_learning_miss=None if not misses else dict(id=misses[0]['request_id'],event=misses[0]['event_id'],time_ns=ns(misses[0]['sim_time_s'])),monitor=None if monitor is None else dict(cause=monitor['cause'],token=monitor['data']),estimate=est,requester_estimate=dec['UsedRequesterEstimate'],prediction_ns=ns(p['sim_time_s']),ppc_ns=ns(dec['Cause']['sim_time_s']),stages_ns=u['stages_ns'],complete_ns=u['native_complete_ns'],first_demand_id=demands[0]['root_request_id'],first_demand_event=demands[0]['event_id'],first_demand_ns=ns(demands[0]['sim_time_s']),last_completed_demand_ns=max(ns(x['sim_time_s']) for x in end),grant_times_ns=[ns(x['sim_time_s']) for x in grants])
 timeline['trigger_original_CU_request']=trigger['root_request_id']
 timeline['trigger_CU_issue_ns']=ns(trigger_issue['sim_time_s'])
 timeline['trigger_delivery_ns']=ns(p['sim_time_s'])-timeline['trigger_CU_issue_ns']
 timeline['prediction_after_first_demand']=p['event_id']>demands[0]['event_id']
 timeline['service_after_first_demand']=u['stages_ns']['native_admitted']>=timeline['first_demand_ns']
 timeline['native_service_ns']=u['native_complete_ns']-u['stages_ns']['native_admitted']
 timeline['admission_delay_ns']=u['stages_ns']['native_admitted']-timeline['prediction_ns']
 timeline['completion_before_last_response']=u['native_complete_ns']<=timeline['last_completed_demand_ns']
 result.append(timeline)
assert len(result)==135
all_ops=r['operation_uses'];ready=[u for u in all_ops if u['native_request_id'] not in new and round(u['native_complete_ns'])==round(u['stages_ns']['native_admitted'])];joins=[u for u in all_ops if u['native_request_id'] not in new and u not in ready]
reasons=collections.Counter((x['Action'],x['Reason']) for h in r['handoffs'] for x in h['ppc']['Entries'])
summary=dict(all_native_map_ACKs=len(all_ops),Ready_ACKs=len(ready),demand_service_joins=len(joins),PPC_decisions=[dict(action=k[0],reason=k[1],count=v) for k,v in sorted(reasons.items())],population='P10A preserved representative stationary MT512, actual new services only',services=len(result),predictions_after_first_demand=sum(x['prediction_after_first_demand'] for x in result),admissions_after_first_demand=sum(x['service_after_first_demand'] for x in result),before_last_response=sum(x['completion_before_last_response'] for x in result),service_ns=sorted(set(x['native_service_ns'] for x in result)),admission_delay_ns=dict(min=min(x['admission_delay_ns'] for x in result),median=statistics.median(x['admission_delay_ns'] for x in result),max=max(x['admission_delay_ns'] for x in result)))
(O/'stationary-pte-timelines.json').write_text(json.dumps(dict(summary=summary,operations=result),indent=2)+'\n');print(summary)
