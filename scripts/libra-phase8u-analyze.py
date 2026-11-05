#!/usr/bin/env python3
"""Descriptive P8U accounting. No future observation reaches online policy."""
import argparse,bisect,json,statistics
from collections import Counter,defaultdict
from pathlib import Path
from importlib.machinery import SourceFileLoader
common=SourceFileLoader('p8s',str(Path(__file__).with_name('libra-phase8s-analyze.py'))).load_module()
records,ratio,write=common.records,common.ratio,common.write

def analyze(d,control,out):
 r=json.load(open(d/'run.json'));cfg=json.load(open(d/'config.json'));cr=json.load(open(control/'run.json'))
 initial={(v['Page']['PID'],v['Page']['VAddr']//4096):v for v in cfg['initial_mappings']}
 shared={k for k,v in initial.items() if v['Page']['Unified']}
 assert len(shared)==32 and r['correct'] and r['complete'] and r['synthetic_triggers']==0
 baseline=Counter()
 for v in records(control/'requests.jsonl.gz'):
  if v['Path']!='instruction' and v['Completions']==1 and v['OwnerAtCompletion']!=v['GPU']:baseline[(cfg['pid'],v['VA']//4096,v['GPU'])]+=1
 learning_sources=Counter();trigger_sources=Counter();counts=Counter();times=defaultdict(list);ids=defaultdict(list);demand_roots=set();rdma_roots=set();source_write=set();source_complete=set();source_hit=set();last=0
 for v in records(d/'trace.jsonl.gz'):
  assert v['event_id']>last;last=v['event_id'];counts[v['event_type']]+=1
  k=(v['process_id'],v['vpn'],v['gpu_id'])
  if v['event_type']=='tlb_miss' and v['source_tlb_level']=='L2' and v['access_path']=='vector':learning_sources[f"{v['gpu_id']}:{v['sm_id']}"]+=1
  if v['event_type']=='visibility_fault':trigger_sources[f"{v['gpu_id']}:{v['sm_id']}"]+=1
  if v['event_type']=='demand_access' and v['access_path']!='instruction':
   times[k].append(v['sim_time_s']*1e9);ids[k].append(v['event_id']);demand_roots.add(v['root_request_id'])
   if v['gpu_id']==1 and v['is_write'] and k[:2] in shared:source_write.add(v['root_request_id'])
  if v['event_type']=='demand_complete' and v['root_request_id'] in source_write:source_complete.add(v['root_request_id'])
  if v['event_type']=='tlb_hit' and v['source_tlb_level']=='L1' and k[:2] in shared and v['gpu_id']==1 and v['access_path']=='vector':source_hit.add(v['root_request_id'])
  if v['event_type']=='remote_access' and v['access_path']!='instruction':rdma_roots.add(v['root_request_id'])
 assert counts==Counter(r['trace']['recorded_counts'])==Counter(r['trace']['observed_counts'])
 assert counts['demand_access']==r['cu_requests'] and counts['demand_complete']==r['cu_completed_logical_requests']
 assert counts['remote_access']==r['metrics']['RemoteRequests']
 assert sum(learning_sources.values())==r['stream']['learned']
 assert sum(trigger_sources.values())==r['stream']['visibility_trigger_events']
 assert all(int(k.split(':')[0]) in [1,2] and 0<=int(k.split(':')[1])<64 for k in list(learning_sources)+list(trigger_sources))
 predictions={};instances=[];reasons=Counter();actions=Counter();known=[];first=None
 for h in r['handoffs']:
  p=h['prediction'];assert p['trigger_source']=='tier1_demand_visibility_fault'
  for v in p['candidates']:
   k=(p['process_id'],v['vpn'],p['gpu_id']);native=initial.get(k[:2]);life=(*k,native['Binding']['Allocation'] if native else None)
   used=bisect.bisect_right(ids[k],p['event_id'])<len(ids[k]);instances.append(used);predictions[life]=predictions.get(life,False) or used
  for dec in h['ppc']['Entries']:
   reasons[dec['Reason']]+=1;actions[dec['Action']]+=1;source=dec.get('used_source_evidence');req=dec.get('UsedRequesterEstimate')
   if source is not None and req is not None:known.append(dict(vpn=dec['Request']['Page']['VPN'],source=source['Value'],requester=req,equation2_benefit_ns=cfg['remote_cost_ns']*max(0,req-source['Value'])))
   key=(dec['Request']['Page']['PID'],dec['Request']['Page']['VPN'])
   if first is None and dec['Request']['Speculative'] and key in shared:
    dest=(key[0],key[1],p['gpu_id']);owner=(key[0],key[1],1)
    first=dict(prediction=p,original_decision=dec,first_destination_demand_ns=times[dest][0] if times[dest] else None,last_producer_demand_ns=times[owner][-1] if times[owner] else None,retrospective_only_future_demands=len(ids[dest])-bisect.bisect_right(ids[dest],p['event_id']))
 uses=r.get('operation_uses') or [];assert len({x['native_request_id'] for x in uses})==len(uses)
 for u in uses:assert u['confirmed_ns']>=u['native_complete_ns']>=u['stages_ns']['native_admitted']
 maps=[u for u in uses if u['kind']=='map'];migrations=[u for u in uses if u['kind']=='migrate'];spec=[u for u in migrations if u['speculative']]
 ready=[u for u in maps if u['native_complete_ns']==u['stages_ns']['native_admitted']]
 joined=[u for u in maps if u not in ready and u['first_data_demand_ns']>=0 and u['stages_ns']['native_admitted']>=u['first_data_demand_ns']]
 proactive=[u for u in maps if u not in ready and u not in joined and u['speculative']]
 used=[u for u in proactive if u['later_data_demands']>0];timely=[u for u in used if u['native_complete_ns']<u['first_data_demand_ns']]
 data_used=[u for u in spec if u['later_data_demands']>0];data_timely=[u for u in data_used if u['native_complete_ns']<u['first_data_demand_ns']]
 covered={(u['pid'],u['vpn'],u['requester']) for u in data_timely};covered_accesses=sum(n for k,n in baseline.items() if k in covered)
 assert len(proactive)==r['proactive_services'] and len(uses)==(r.get('executor') or {}).get('Completed',0)
 assert len(migrations)==(r.get('executor') or {}).get('Migrations',0)
 kinds=Counter();source_reports=Counter();sample_sources=Counter()
 for v in records(d/'pipeline.jsonl.gz'):
  kinds[v['kind']]+=1
  if v['kind']=='local_owner_estimate':source_reports[v['data']['Source']['gpu_id']]+=1
  if v['kind']=='local_counter_bind':sample_sources[v['data']['gpu_id']]+=1
 lat=[];remote_roots=set()
 for v in records(d/'requests.jsonl.gz'):
  if v['Path']!='instruction' and v['Completions']==1:
   lat.append(v['EndNS']-v['StartNS'])
   if v['OwnerAtCompletion']!=v['GPU']:remote_roots.add(v['ID'])
 # Absence of an independent RDMA representative can mean a cache hit OR an
 # MSHR/coalescer merge. Never report it as an exact cache-hit counter.
 reuse=remote_roots-rdma_roots
 phase=defaultdict(list)
 for label,k in zip(cfg['launch_phases'],r['metrics']['Kernels']):phase[label].append(k)
 summary=dict(workload='owner-continues' if cfg['owner_continues'] else 'handoff',mode=cfg['mode'],quota_bytes=cfg['gpu_quota_bytes'],link_cycles=cfg['pcie_link_cycles'],correct=True,complete=True,genuine_tier1_triggers=counts['visibility_fault'],paper_far_faults=False,known_estimate_predictions=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in r['handoffs']),event_counts=counts,vector_l2_misses_by_gpu_cu=learning_sources,tier1_faults_by_gpu_cu=trigger_sources,vector_l2_learning_events=r['stream']['learned'],prediction_accuracy=ratio(sum(predictions.values()),len(predictions)),instance_accuracy=ratio(sum(instances),len(instances)),unique_candidate_lifetimes=len(predictions),candidate_instances=len(instances),ppc=r['ppc'],decision_reasons=reasons,decision_actions=actions,known_comparisons=known,executor=r.get('executor'),pte_completed=len(maps),pte_new_proactive=len(proactive),pte_demand_joins=len(joined),pte_already_ready=len(ready),pte_prefetch_accuracy=ratio(len(used),len(proactive)),timely_pte_fraction=ratio(len(timely),len(proactive)),unused_pte_services=len(proactive)-len(used),libra_native_migrations=len(migrations),speculative_data_prefetch_accuracy=ratio(len(data_used),len(spec)),timely_local_data_page_coverage=ratio(len(covered.intersection(baseline)),len(baseline)),timely_local_data_access_coverage=ratio(covered_accesses,sum(baseline.values())),baseline_remote_owner_completed_data=sum(baseline.values()),baseline_remote_data_page_lifetimes=len(baseline),remote_owner_completed_data=r['completed_remote_owner_data_demands'],local_owner_completed_data=r['completed_local_owner_data_demands'],rdma_transactions=r['metrics']['RemoteRequests'],rdma_payload_bytes=r['metrics']['RemoteBytes'],rdma_padded_wire_bytes=r['metrics']['RDMAWireBytes'],pmc_payload_bytes=r['metrics']['CopyBytes'],pmc_wire_bytes=r['metrics']['PMCWireBytes'],data_remote_stall_avoided_by_speculation='zero: no data migrations' if not spec else 'not inferred from summed access latency',data_completion_latency_ns=dict(min=min(lat),median=statistics.median(lat),max=max(lat),sum_diagnostic_not_gpu_time=sum(lat)),remote_owner_roots_without_distinct_rdma_representative=len(reuse),reuse_population_definition='may include cache hits or merges; not an invented exact cache-hit count',source_shared_write_demands=len(source_write),source_shared_write_completions=len(source_complete),source_shared_l1_hit_roots=len(source_hit),local_owner_reports_by_gpu=source_reports,local_counter_leases_by_gpu=sample_sources,counter=r['modeled_counter'],capacity=r['dram_capacity'],native_operation_latencies_ns=[u['native_complete_ns']-u['stages_ns']['native_admitted'] for u in uses],phase_timings={k:dict(kernel_service_sum_ns=sum(x['EndNS']-x['BeginNS'] for x in ks),span_ns=ks[-1]['EndNS']-ks[0]['BeginNS'],kernels=len(ks)) for k,ks in phase.items()})
 write(out,d.name+'-metrics.json',summary);write(out,d.name+'-timeline.json',first)
 return summary

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--cohort',type=Path,required=True);p.add_argument('--out',type=Path,required=True);a=p.parse_args();a.out.mkdir(parents=True,exist_ok=True)
 rows=json.load(open(a.cohort/'measurements.json'));assert len(rows)==96 and json.load(open(a.cohort/'verified.json'))['source_frozen']
 states=[]
 for row in rows:
  d=a.cohort/row['directory'];r=json.load(open(d/'run.json'));cfg=json.load(open(d/'config.json'))
  initial={p['Page']['VAddr']:p['Page'] for p in cfg['initial_mappings']};pages=r['input_pages'];stock=row['mode']=='off'
  assert len(pages)==32 and all(p['Valid'] and p['Unified'] and not p['IsMigrating'] and p['PageSize']==4096 for p in pages)
  assert all(p['DeviceID']==(2 if stock else 1) and p['PAddr']//(4<<30)==p['DeviceID'] and p['IsPinned']==stock for p in pages)
  if not stock:assert all(p['PAddr']==initial[p['VAddr']]['PAddr'] for p in pages)
  assert r['metrics']['CopyPulls']==(2048 if stock else 0) and r['metrics']['CopyBytes']==(131072 if stock else 0)
  limit=(row['quota_bytes'] or (4<<30))//4096
  expected={str(g):limit-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-(32 if stock and g==2 else 0) for g in [1,2]}
  assert r['dram_capacity']['final_available_pages']==expected
  assert r['cu_completed_logical_requests']==r['cu_requests'] and r['cu_replayed_attempts']==0
  states.append(dict(directory=row['directory'],pages=32,final_owner=2 if stock else 1,source_retained=True,pinned=stock,free_pages=expected,copy_bytes=r['metrics']['CopyBytes'],exactly_once_cu_completions=r['cu_completed_logical_requests']))
 write(a.out,'native-state-checks.json',states)
 timing={}
 for work,profile,mode in sorted({(r['workload'],r['profile'],r['mode']) for r in rows}):
  rs=[r for r in rows if (r['workload'],r['profile'],r['mode'])==(work,profile,mode)];ts=[r['workload_ns'] for r in rs]
  timing[f'{work}-{profile}-{mode}']=dict(workload=work,profile=profile,mode=mode,raw_ns=ts,median_ns=statistics.median(ts),min_ns=min(ts),max_ns=max(ts),population_stddev_ns=statistics.pstdev(ts),kernel_span_ns=[r['kernel_span_ns'] for r in rs],end_to_end_ns=[r['end_to_end_ns'] for r in rs],all_runs=rs)
 for v in timing.values():
  for control in ['off','visibility']:
   base=timing[f"{v['workload']}-{v['profile']}-{control}"]['median_ns'];v['gain_vs_'+control+'_ns']=base-v['median_ns'];v['speedup_vs_'+control]=base/v['median_ns']
 write(a.out,'timings.json',timing)
 for row in rows:
  if row['trial']!=1 or row['mode'] in ['off','visibility']:continue
  control=a.cohort/f"{row['workload']}-{row['profile']}-visibility-1"
  analyze(a.cohort/row['directory'],control,a.out)
 print('P8U metrics reconciled; no prediction candidate counted as physical completion')
if __name__=='__main__':main()
