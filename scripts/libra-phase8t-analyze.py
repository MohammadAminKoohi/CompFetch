#!/usr/bin/env python3
"""P8T descriptive accounting only. Future demands score, never drive, policy."""
import argparse,bisect,json,statistics
from collections import Counter,defaultdict
from pathlib import Path
from importlib.machinery import SourceFileLoader
s=SourceFileLoader('p8s',str(Path(__file__).with_name('libra-phase8s-analyze.py'))).load_module()
records,ratio,write=s.records,s.ratio,s.write

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--cohort',type=Path,required=True);p.add_argument('--out',type=Path,required=True);a=p.parse_args();a.out.mkdir(parents=True,exist_ok=True)
 rows=json.loads((a.cohort/'measurements.json').read_text());assert len(rows)==24
 assert json.loads((a.cohort/'verified.json').read_text())['source_frozen']
 timing={}
 for mode,period in sorted({(r['mode'],r['period_ns']) for r in rows}):
  rs=[r for r in rows if (r['mode'],r['period_ns'])==(mode,period)];ts=[r['workload_ns'] for r in rs]
  assert len(ts)==3
  timing[f'{mode}-{period}']=dict(raw_ns=ts,median_ns=statistics.median(ts),min_ns=min(ts),max_ns=max(ts),population_stddev_ns=statistics.pstdev(ts),kernel_span_ns=[r['kernel_span_ns'] for r in rs],end_to_end_ns=[r['end_to_end_ns'] for r in rs],initialization_ns=[r['initialization_ns'] for r in rs])
 for v in timing.values():
  for control in ['off','visibility']:
   base=timing[control+'-100000']['median_ns'];v['gain_vs_'+control+'_ns']=base-v['median_ns'];v['speedup_vs_'+control]=base/v['median_ns']
 write(a.out,'timings.json',timing)
 control=a.cohort/'visibility-100000-1';cfg=json.loads((control/'config.json').read_text());initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
 remote_data=Counter()
 for r in records(control/'requests.jsonl.gz'):
  assert r['Completions']==1 and not r['ReplayedAs'] and not r['Replaces']
  k=(cfg['pid'],r['VA']//4096,r['GPU']);assert initial[k[:2]]['Page']['DeviceID']==r['Owner']
  if r['Path']!='instruction' and r['GPU']!=r['Owner']:remote_data[k]+=1
 denominator=dict(source='matched visibility-only independent completed CU ledger; full workload',remote_page_lifetimes=len(remote_data),remote_owner_data_cu_accesses=sum(remote_data.values()))
 write(a.out,'coverage-denominators.json',denominator)
 for row in rows:
  if row['trial']!=1 or row['mode'] in ['off','visibility']:continue
  d=a.cohort/row['directory'];r=json.loads((d/'run.json').read_text());assert r['complete'] and r['correct'] and r['synthetic_triggers']==0
  # This fixed cohort retains stationary allocations. A native migration would
  # invalidate these denominators and must be investigated, never relabeled.
  assert r['metrics']['CopyBytes']==0 and (r.get('executor') or {}).get('Migrations',0)==0
  ids=defaultdict(list);times=defaultdict(list);counts=Counter();last=0
  for v in records(d/'trace.jsonl.gz'):
   assert v['event_id']>last;last=v['event_id'];counts[v['event_type']]+=1
   if v['event_type']=='demand_access' and v['access_path']!='instruction':
    k=(v['process_id'],v['vpn'],v['gpu_id']);ids[k].append(v['event_id']);times[k].append(v['sim_time_s']*1e9)
  assert counts==Counter(r['trace']['recorded_counts'])==Counter(r['trace']['observed_counts'])
  assert counts['demand_access']==counts['demand_complete']==r['cu_requests'] and counts['remote_access']==r['metrics']['RemoteRequests']
  predictions={};instances=[];known=[];reasons=Counter();timeline=[]
  for h in r['handoffs']:
   pred=h['prediction'];assert pred['trigger_source']=='tier1_demand_visibility_fault'
   for candidate in pred['candidates']:
    k=(pred['process_id'],candidate['vpn'],pred['gpu_id']);native=initial[k[:2]]['Binding'];life=(*k,native['Allocation'])
    used=bisect.bisect_right(ids[k],pred['event_id'])<len(ids[k]);instances.append(used);predictions[life]=predictions.get(life,False) or used
   for dec in h['ppc']['Entries']:
    reasons[dec['Reason']]+=1;owner=dec.get('used_source_evidence');req=dec.get('UsedRequesterEstimate')
    if owner is not None and req is not None:
     benefit=cfg['remote_cost_ns']*max(0,req-owner['Value']);known.append(dict(vpn=dec['Request']['Page']['VPN'],requester=req,owner=owner['Value'],benefit_ns=benefit,profitable=benefit>cfg['migration_cost_ns']))
    if dec['Request']['Page']['VPN']==35:
     proof=pred['initiating'].get('estimate_evidence');src=owner.get('Monitor') if owner else None
     for evidence in [proof,src]:
      if evidence:assert evidence['cause']['sim_time_s']<=pred['sim_time_s'] and evidence['cause']['event_id']<=pred['event_id']
     timeline.append(dict(event_id=pred['event_id'],time_ns=pred['sim_time_s']*1e9,request_id=pred['request_id'],gpu=pred['gpu_id'],cu=pred['sm_id'],candidate=dec['Request']['Speculative'],action=dec['Action'],reason=dec['Reason'],requester_count=req,requester_proof=proof,source=owner))
  uses=r.get('operation_uses') or [];ready=[u for u in uses if u['stages_ns']['native_completed']==u['stages_ns']['native_admitted']]
  joined=[u for u in uses if u not in ready and u['first_data_demand_ns']>=0 and u['stages_ns']['native_admitted']>=u['first_data_demand_ns']]
  new=[u for u in uses if u not in ready and u not in joined and u['speculative']];used=[u for u in new if u['later_data_demands']>0];timely=[u for u in used if u['native_complete_ns']<u['first_data_demand_ns']]
  assert len(new)==r['proactive_services'] and len(uses)==(r.get('executor') or {}).get('Completed',0)
  assert len({u['native_request_id'] for u in uses})==len(uses)
  for u in uses:assert u['confirmed_ns']>=u['native_complete_ns']>=u['stages_ns']['native_admitted'] and u['native_binding']==initial[(u['pid'],u['vpn'])]['Binding']
  maintenance=[];reports=[];kind_counts=Counter()
  for v in records(d/'pipeline.jsonl.gz'):
   kind_counts[v['kind']]+=1
   if 'maintenance' in v['kind']:maintenance.append(v)
   if v['kind']=='local_owner_estimate' and v['data']['Page']['VPN']==35:reports.append(v)
  first=next((v for v in timeline if v['candidate']),None);source_times=times[(cfg['pid'],35,1)];requester_times=times[(cfg['pid'],35,2)]
  result=dict(classification='real fixed FIR; actual Tier1 visibility faults; modeled local counters; untimed experimental maintenance; no authentic paper faults/counter interrupts',mode=row['mode'],period_ns=row['period_ns'],counts=counts,known_estimate_predictions=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in r['handoffs']),unique_candidate_pages=len(predictions),candidate_instances=len(instances),prediction_accuracy=ratio(sum(predictions.values()),len(predictions)),candidate_instance_hit_fraction=ratio(sum(instances),len(instances)),ppc=r['ppc'],decision_reasons=reasons,known_comparisons=known,pte_completed=len(uses),new_proactive_pte_services=len(new),joined_demands=len(joined),already_ready=len(ready),pte_prefetch_accuracy=ratio(len(used),len(new)),timely_pte_fraction=ratio(len(timely),len(new)),speculative_data_prefetch_accuracy=ratio(0,0),timely_local_data_page_coverage=ratio(0,len(remote_data)),timely_local_data_access_coverage=ratio(0,sum(remote_data.values())),physical_migrations=0,pmc_bytes=0,remote_transactions=r['metrics']['RemoteRequests'],remote_payload_bytes=r['metrics']['RemoteBytes'],network_packets=r['metrics']['NetworkPackets'],network_bytes=r['metrics']['NetworkBytes'],executor=r.get('executor'),counter=r['modeled_counter'],estimator=r['estimator'],operation_latency_ns=[u['native_complete_ns']-u['stages_ns']['native_admitted'] for u in uses],maintenance_records=len(maintenance),pipeline_kinds=kind_counts,capacity=r['dram_capacity'],correct=True,complete=True)
  write(a.out,row['directory']+'-metrics.json',result)
  write(a.out,row['directory']+'-vpn35.json',dict(decisions=timeline,maintenance=maintenance,owner_report_count=len(reports),first_owner_report=reports[0] if reports else None,last_owner_report=reports[-1] if reports else None,first_candidate=first,last_source_demand_ns=source_times[-1] if source_times else None,first_requester_demand_ns=requester_times[0] if requester_times else None,retrospective_only_remaining_after_prediction=dict(owner=len(source_times)-bisect.bisect_left(source_times,first['time_ns']),requester=len(requester_times)-bisect.bisect_left(requester_times,first['time_ns'])) if first else None))
 print(json.dumps(dict(timings=timing,coverage=denominator),indent=2))

if __name__=='__main__':main()
