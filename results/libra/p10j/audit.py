#!/usr/bin/env python3
"""Exhaustive retrospective join. No output is used by the online policy."""
import bisect,gzip,hashlib,json,statistics,sys
from collections import Counter,defaultdict
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent
P=ROOT/'results/libra/p10i/pilots/1-legacy-global'
def load(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def rows(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def source(r):return r['gpu_id'],r['sm_id'],r['process_id']
def bounds(xs):return dict(min=min(xs),median=statistics.median(xs),max=max(xs)) if xs else None

def main():
 r,c=load(P/'run.json'),load(P/'config.json');hs=r['handoffs'];assert len(hs)==64
 initial={x['Page']['VAddr']//4096:x for x in c['initial_mappings']}
 predicting={source(h['prediction']) for h in hs};pred={h['prediction']['event_id']:h for h in hs}
 lookups=defaultdict(list);done={};faults={};l2={};root={};scalar=defaultdict(list)
 for e in rows(P/'trace.jsonl.gz'):
  key=source(e)
  if key not in predicting:continue
  if e['event_type']=='demand_access':root[e['root_request_id']]=e
  if e['event_type']=='demand_complete':done[e['root_request_id']]=e
  if e['event_type']=='visibility_fault':faults[e['event_id']]=e
  if e['event_type']=='tlb_miss' and e['source_tlb_level']=='L2' and e['access_path']=='vector':l2[e['root_request_id']]=e
  if e['event_type'] not in ('tlb_hit','tlb_miss','tlb_merge') or e['source_tlb_level']!='L1':continue
  n=initial[e['vpn']];p,b=n['Page'],n['Binding']
  assert e['mapping_identity']==b
  if p['DeviceID']==e['gpu_id']:
   if e['access_path']=='vector':lookups[key].append(e)
   elif e['access_path']=='scalar':scalar[key].append(e)
 monitors=defaultdict(list);binds=defaultdict(list);reports=defaultdict(list);byPage=defaultdict(list);completions={};status=Counter();retires=defaultdict(list)
 for e in rows(P/'pipeline.jsonl.gz'):
  k,d=e['kind'],e['data']
  if k in ('monitor','local_counter_bind'):
   s=source(d)
   if s in predicting:(monitors if k=='monitor' else binds)[s].append(e)
  if k=='local_counter_retire' and source(d) in predicting:retires[source(d)].append(e)
  if k=='local_owner_estimate':
   s=source(d['Source']);reports[s].append(e);byPage[d['Page']['PID'],d['Page']['VPN'],s[0]].append(e)
  if k=='local_counter_lookup_completion' and source(d['Lookup']) in predicting:
   q=d['Lookup'];assert q['root_request_id'] not in completions;completions[q['root_request_id']]=e;status[d['Status']]+=1
 # Every raw, native-owner-local vector lookup has its real successful CU
 # completion and one explicit counter disposition (including no-monitor).
 for s,xs in lookups.items():
  for q in xs:
   assert q['root_request_id'] in done
   d=done[q['root_request_id']];assert d['classification']=='cu_memory_response_retrieved' and d['mapping_identity']==q['mapping_identity']
   assert q['root_request_id'] in completions,q
   x=completions[q['root_request_id']];assert x['data']['Lookup']==q and x['data']['Completion']==d
 ledger=[];primary=Counter();secondary=Counter();lookup_lags=[];report_lags=[];trigger_lags=[];valid_before=0
 for h in hs:
  p=h['prediction'];s=source(p);ev=p['event_id'];t=p['sim_time_s']*1e9
  pre=[x for x in lookups[s] if x['event_id']<ev];post=[x for x in lookups[s] if x['event_id']>ev]
  rp=[x for x in reports[s] if x['cause']['event_id']<ev];ra=[x for x in reports[s] if x['cause']['event_id']>ev]
  mon=next(x for x in reversed(monitors[s]) if x['cause']['event_id']<=ev and x['data']['way']==p['way'])
  token=mon['data'];native=initial[token['monitor_vpn']]
  assert not pre and not rp and p['initiating']['estimated_accesses'] is None
  assert native['Page']['DeviceID']!=s[0]
  assert not [x for x in retires[s] if x['cause']['event_id']<=ev]
  f=faults[ev];q=root[f['root_request_id']];lm=l2[f['root_request_id']]
  lookup_lags.append(post[0]['sim_time_s']*1e9-t);report_lags.append(ra[0]['cause']['sim_time_s']*1e9-t);trigger_lags.append(t-q['sim_time_s']*1e9)
  flags=['no_requester_local_vector_opportunity_before_decision','selected_monitor_exists_but_is_remote','same_CU_local_report_occurs_later','historical_stride_without_known_current_way_count']
  for i,d in enumerate(h['ppc']['Entries']):
   k=d['Request']['Page'];available=[x for x in byPage[k['PID'],k['VPN'],s[0]] if x['cause']['event_id']<=ev]
   valid_before+=len(available);assert not available
   assert d['UsedRequesterEstimate'] is None and d['Action']=='defer' and d['Reason']=='insufficient_requester_estimate'
   target=initial.get(k['VPN']);primary['no_requester_local_monitoring_opportunity']+=1
   for flag in flags:secondary[flag]+=1
   ledger.append(dict(evaluation_key=f"{ev}:{i}",original_decision=d,prediction_request_id=p['request_id'],prediction_event_id=ev,
    prediction_time_ns=t,CU=dict(GPU=s[0],CU=s[1],PID=s[2]),prediction_way=p['way'],initiating_VPN=p['vpn'],
    target_initial_binding=target,prediction_candidates=p['candidates'],selected_monitor=mon,monitor_native_page=native,
    original_demand=q,representative_L2_learning=lm,visibility_fault=f,
    classification='no_requester_local_monitoring_opportunity',secondary=flags,
    prior_eligible_local_lookups=0,prior_same_CU_reports=0,available_requester_page_reports=0,
    first_later_local_lookup=post[0],first_later_local_completion=done[post[0]['root_request_id']],first_later_local_report=ra[0],
    prior_local_scalar_lookups=sum(x['event_id']<ev for x in scalar[s]),
    matching_monitor_retired_before_decision=False,below_threshold_as_primary_cause=False,lost_valid_report=False))
 assert len(ledger)==320 and valid_before==0
 write(OUT/'p10i-320-evaluations.json',ledger)
 contexts={str(x['prediction_event_id']):{k:v for k,v in x.items() if k not in ('evaluation_key','original_decision','target_initial_binding')} for x in ledger}
 write(OUT/'p10i-prediction-contexts.json',contexts)
 write(OUT/'p10i-decision-ledger.json',[dict(key=x['evaluation_key'],context=str(x['prediction_event_id']),decision=x['original_decision'],target_initial_binding=x['target_initial_binding'],classification=x['classification']) for x in ledger])
 zero_categories=['eligible_local_opportunity_but_no_monitor','no_qualifying_local_access_after_local_monitor','below_report_threshold','report_after_decision_as_first_cause','wrong_CU_page_way_generation','correct_monitor_invalidation','lost_observation_report_or_transition','valid_report_incorrectly_rejected']
 for k in zero_categories:primary[k]=0
 write(OUT/'p10i-evidence-summary.json',dict(source_capture=str(P.relative_to(ROOT)),predictions=len(hs),evaluations=len(ledger),predicting_CUs=len(predicting),
  primary_categories=primary,secondary_nonexclusive=secondary,valid_requester_reports_available_but_rejected=valid_before,
  eligible_local_lookup_completions_reconciled=sum(len(x) for x in lookups.values()),counter_dispositions=status, prior_scalar_L1_lookup_counts=dict(Counter(x['prior_local_scalar_lookups'] for x in ledger)),
  first_local_lookup_minus_decision_ns=bounds(lookup_lags),first_local_report_minus_decision_ns=bounds(report_lags),original_demand_to_trigger_ns=bounds(trigger_lags),
  interpretation='All320 decisions precede any eligible requester-local vector lookup for their source CU. Their existing representative monitor is remote. Completion/report delay and threshold are downstream, not the first missing transition. Later reports cannot be backfilled; scalar timing is a separate population/fidelity question.'))
 print('PASS',len(ledger),'evaluations; no eligible local lookup or valid page report available before any decision')
if __name__=='__main__':
 if len(sys.argv)>1:
  P=Path(sys.argv[1]).resolve();OUT=Path(sys.argv[2]).resolve();OUT.mkdir(parents=True,exist_ok=True)
 main()
