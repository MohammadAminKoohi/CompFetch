#!/usr/bin/env python3
"""Audit native count/prediction/PPC/physical receipts; no policy or predictions."""
import collections,gzip,json,statistics,sys
from pathlib import Path
base=Path(sys.argv[1]).resolve()
def records(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def dist(a):return None if not a else dict(n=len(a),min=min(a),median=statistics.median(a),max=max(a))
results={}
for d in sorted(base.iterdir()):
 if not (d/'run.json').exists():continue
 r=json.load(open(d/'run.json'));cfg=json.load(open(d/'config.json'));initial={x['Page']['VAddr']//4096:x for x in cfg['initial_mappings']}
 assert r['correct'] and r['complete'] and r['synthetic_triggers']==0
 assert r['cu_requests']==r['cu_completed_logical_requests'] and not r['unfinished_cu_requests']
 assert r['metrics']['CopyBytes']==r['metrics']['CopyPulls']==0
 assert all(p==initial[p['VAddr']//4096]['Page'] for p in r['input_pages'])
 hs=r['handoffs'] or [];reasons=collections.Counter(x['Reason'] for h in hs for x in (h['ppc']['Entries'] or []))
 uses=r['operation_uses'] or [];spec=[u for u in uses if u['speculative']];used=[u for u in spec if u['later_data_demands']>0];timely=[u for u in spec if u['timely_before_first_demand']]
 new_services=[u for u in spec if u['first_data_demand_ns']<0 or u['stages_ns']['native_admitted']<u['first_data_demand_ns']]
 assert len(new_services)==r.get('proactive_services',0)
 useful_new=[u for u in new_services if u['later_data_demands']>0]
 stages=[u['stages_ns'] for u in uses]
 for u in uses:assert u['native_complete_ns']<=u['confirmed_ns'] and u['kind']=='map'
 row=dict(decision_reasons=dict(reasons),known_predictions=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in hs),physical_maps=len(uses),completed_future_maps=len(spec),used_future_maps=len(used),timely_future_maps=len(timely),initiating_maps=len(uses)-len(spec),future_map_request_later_access_fraction=None if not spec else len(used)/len(spec),new_proactive_service_completions=len(new_services),useful_new_prefetches=len(useful_new),completed_prefetch_accuracy=None if not new_services else len(useful_new)/len(new_services),new_proactive_service_ns=dist([u['stages_ns']['native_completed']-u['stages_ns']['native_admitted'] for u in new_services]),timely_unique_pages=len(set((u['requester'],u['vpn']) for u in timely)),native_service_ns=dist([s['native_completed']-s['native_admitted'] for s in stages]),issue_to_confirmation_ns=dist([s['confirmed']-s['issued'] for s in stages]),queue_to_confirmation_ns=dist([s['confirmed']-s['queued'] for s in stages]))
 if (d/'trace.jsonl.gz').exists():
  faults={};completions={};counts=collections.Counter();last=0;time=0;roots={};hits={};qualified=set()
  for q in records(d/'trace.jsonl.gz'):
   assert q['event_id']==last+1 and q['sim_time_s']>=time;last=q['event_id'];time=q['sim_time_s'];counts[q['event_type']]+=1
   assert q['vpn']==q['virtual_address']//4096 and q['page_bytes']==4096
   if q['event_type']=='demand_access':roots[q['root_request_id']]=(q['gpu_id'],q['sm_id'],q['process_id'],q['vpn'])
   if q['event_type']=='tlb_hit' and q['source_tlb_level']=='L1' and q['access_path']=='vector':hits[q['root_request_id']]=q['event_id']
   if q['event_type']=='demand_complete':
    assert roots.pop(q['root_request_id'])==(q['gpu_id'],q['sm_id'],q['process_id'],q['vpn'])
    if q['access_path']=='vector':
     completions[q['event_id']]=(q['gpu_id'],q['sm_id'],q['process_id'],q['vpn'],q['sim_time_s'])
     if q['root_request_id'] in hits:qualified.add(q['event_id']);del hits[q['root_request_id']]
   if q['event_type']=='visibility_fault':faults[q['event_id']]=q
  if cfg['mode'] in ['count-shadow','count-pte','counter-disabled','prediction-disabled']:
   assert not roots and counts['demand_complete']==r['cu_requests']
  assert dict(counts)==r['trace']['recorded_counts']
  def proof_valid(proof,pred=None):
   assert proof['label']=='tier1_modeled_local_tlb_counter';t=proof['token'];s=proof['cause'];comp=completions[s['event_id']]
   assert comp[3]==t['monitor_vpn']
   assert s['event_id'] in qualified and comp[:3]==(t['gpu_id'],t['sm_id'],t['process_id']) and comp[4]==s['sim_time_s']
   native=initial[t['monitor_vpn']];assert t['allocation_generation']==native['Binding']['Allocation'] and t['mapping_version']==native['Binding']['Version'] and native['Page']['DeviceID']==t['gpu_id']
   if pred:assert t['gpu_id']==pred['gpu_id'] and t['sm_id']==pred['sm_id'] and t['process_id']==pred['process_id'] and s['event_id']<=pred['event_id'] and s['sim_time_s']<=pred['sim_time_s']
  owner_reports={};emitted=[]
  if (d/'pipeline.jsonl.gz').exists():
   for a in records(d/'pipeline.jsonl.gz'):
    if a['kind']=='local_owner_estimate':
     data=a['data'];proof_valid(data['Monitor']);comp=completions[a['cause']['event_id']]
     assert comp[:3]==(data['Source']['gpu_id'],data['Source']['sm_id'],data['Source']['process_id']) and comp[3]==data['Page']['VPN']
     assert initial[comp[3]]['Page']['DeviceID']==comp[0]
     owner_reports[a['cause']['id']]=data
    if a['kind']=='handoff':emitted.append(a['data'])
   assert emitted==hs
   for h in hs:
    p=h['prediction'];assert p['trigger_source']=='tier1_demand_visibility_fault';f=faults[p['event_id']]
    for k in ['gpu_id','sm_id','process_id','request_id','vpn']:assert p[k]==f[k]
    for c in [p['initiating']]+p['candidates']:
     if c['estimated_accesses'] is not None:proof_valid(c['estimate_evidence'],p)
    for decision in h['ppc']['Entries']:
     owner=decision.get('used_source_evidence')
     if owner:
      proof_valid(owner['Monitor'])
      if owner['Cause']['id'] in owner_reports:
       report=owner_reports[owner['Cause']['id']]
       assert owner['Value']==report['Count'] and report['Source']['gpu_id']==decision['From'] and report['Page']==decision['Request']['Page']
      else:
       prior=[q['prediction'] for q in hs if q['prediction']['event_id']==owner['Cause']['event_id'] and q['prediction']['gpu_id']==decision['From']]
       assert len(prior)==1 and prior[0]['event_id']<=p['event_id']
       candidates=[prior[0]['initiating']]+prior[0]['candidates']
       assert any(c['vpn']==decision['Request']['Page']['VPN'] and c['estimated_accesses']==owner['Value'] and c['estimate_evidence']==owner['Monitor'] for c in candidates)
   row['native_counter_and_original_handoff_proof']='PASS'
  if (d/'actions.jsonl.gz').exists():
   audit=list(records(d/'actions.jsonl.gz'));confirmed=[]
   for a in audit:
    if a['Stage']=='queued':assert a['Handoff'] in hs and a['Decision'] in a['Handoff']['ppc']['Entries']
    if a['Stage']=='confirmed':
     req=a['Request'];rsp=a['Response'];native=initial[req['VAddr']//4096]
     assert rsp['Page']==native['Page'] and rsp['Binding']==req['Expected']==native['Binding'] and rsp['Epoch'] is None
     confirmed.append(a)
   assert len(confirmed)==r['executor']['Completed']==len(uses)
   row['original_decision_to_native_receipt']='PASS'
 results[d.name]=row
(base/'causal-validation.json').write_text(json.dumps(results,indent=2)+'\n')
print('PASS native completion/identity/generation/count/provenance/decision/physical receipt audit;',len(results),'complete runs; no synthetic triggers')
