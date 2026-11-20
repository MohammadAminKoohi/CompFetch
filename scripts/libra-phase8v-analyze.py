#!/usr/bin/env python3
"""P8V descriptive scoring and native-state assertions, no online policy input."""
import argparse,json,statistics
from collections import Counter,defaultdict
from pathlib import Path
from importlib.machinery import SourceFileLoader
u=SourceFileLoader('u',str(Path(__file__).with_name('libra-phase8u-analyze.py'))).load_module()
records,ratio,write=u.records,u.ratio,u.write

def logical_requests(d):
 qs={q['ID']:q for q in records(d/'requests.jsonl.gz')};out=[]
 for key,q in qs.items():
  if q['Completions']!=1:continue
  assert not q.get('ReplayedAs')
  original=q;visited=set()
  while original.get('Replaces'):
   assert original['ID'] not in visited;visited.add(original['ID']);original=qs[original['Replaces']]
  if original is not q:assert q['GPU']==original['GPU'] and q['Path']==original['Path'] and q['VA']==original['VA'] and q['Bytes']==original['Bytes']
  out.append(dict(q,OriginalID=original['ID'],OriginalStartNS=original['StartNS']))
 return out

def detailed(d,control,out):
 out.mkdir(parents=True,exist_ok=True)
 s=u.analyze(d,control,out);r=json.load(open(d/'run.json'));cfg=json.load(open(d/'config.json'));initial={(v['Page']['PID'],v['Page']['VAddr']//4096):v for v in cfg['initial_mappings']};qs=logical_requests(d);base=logical_requests(control)
 assert len(qs)==r['cu_completed_logical_requests']
 sig=lambda q:(q['GPU'],q['Path'],q['VA'],q['Bytes'])
 assert Counter(sig(q) for q in qs if q['Path']!='instruction')==Counter(sig(q) for q in base if q['Path']!='instruction'), 'unmatchable useful data requests'
 roots={q['OriginalID']:q for q in qs};events={};learn=[];classes=Counter();producer_complete=set();joins={};source_reports=Counter();statuses=Counter()
 for e in records(d/'trace.jsonl.gz'):
  if e['event_type']=='demand_access':events[e['root_request_id']]=e
  if e['event_type']=='tlb_miss' and e['source_tlb_level']=='L2' and e['access_path']=='vector':learn.append(e)
  if e['gpu_id']==1 and e['access_path']=='vector' and e['is_write'] and 33<=e['vpn']<=64:
   if e['source_tlb_level']=='L1' and e['event_type'] in ['tlb_hit','tlb_miss','tlb_merge']:classes[e['event_type']]+=1
   if e['event_type']=='demand_complete':producer_complete.add(e['root_request_id'])
 predictions={};instances=[]
 future=defaultdict(list)
 for q in qs:
  if q['Path']!='instruction':future[(cfg['pid'],q['VA']//4096,q['GPU'])].append(events[q['OriginalID']]['event_id'])
 for h in r['handoffs']:
  p=h['prediction']
  for c in p['candidates']:
   k=(p['process_id'],c['vpn'],p['gpu_id']);native=initial.get(k[:2]);life=(*k,native['Binding']['Allocation'] if native else None);hit=any(i>p['event_id'] for i in future[k]);instances.append(hit);predictions[life]=predictions.get(life,False) or hit
 for e in records(d/'pipeline.jsonl.gz'):
  if e['kind']=='local_counter_lookup_completion':
   look=e['data']['Lookup'];done=e['data']['Completion'];assert look['root_request_id']==done['root_request_id'] and look['event_id']<done['event_id'];statuses[e['data']['Status']]+=1
   if look['root_request_id'] in producer_complete:assert look['root_request_id'] not in joins;joins[look['root_request_id']]=e['data']
  if e['kind']=='local_owner_estimate':source_reports[e['data']['Source']['gpu_id']]+=1
 if cfg.get('counter_lookups'):assert len(joins)==len(producer_complete)
 uses=r.get('operation_uses') or [];moves=[x for x in uses if x['kind']=='migrate'];spec=[x for x in moves if x['speculative']];hist=r.get('migration_history') or [];assert len(moves)==len(hist)
 history={h['Token']['RequestID']:h for h in hist};assert len(history)==len(hist) and len({h['Token']['VAddr'] for h in hist})==len(hist)
 remote_base=Counter((cfg['pid'],q['VA']//4096,q['GPU']) for q in base if q['Path']!='instruction' and q['OwnerAtCompletion']!=q['GPU'])
 covered=set();data_used=0;timely=0;native=[]
 for op in moves:
  h=history[op['native_request_id']];t=h['Token'];assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned'] and h['Committed']['DeviceID']==2 and t['SourceGPU']==1
  order=['admitted','reserved','drained','invalidated','copy_started','copy_complete','gpu_restarted','rdma_restarted','committed','complete'];times={k:v*1e9 for k,v in h['Times'].items()};assert all(times[a]<=times[b] for a,b in zip(order,order[1:]))
  assert t['Allocation']==op['native_binding']['Allocation'] and t['Mapping']==op['native_binding']['Version'] and h['ActionID']==op['decision_id'] and op['confirmed_ns']>=op['native_complete_ns']>=times['complete']>=times['committed']
  stages=op['stages_ns'];assert stages['queued']<=stages['issued']<=stages['native_admitted']<=op['native_complete_ns']<=op['confirmed_ns']
  relevant=[q for q in qs if q['GPU']==op['requester'] and q['VA']//4096==op['vpn'] and q['Path']!='instruction'];first=min(q['OriginalStartNS'] for q in relevant) if relevant else None;later=[q for q in relevant if q['OriginalStartNS']>op['native_complete_ns']]
  assert all(q['OwnerAtCompletion']==2 for q in later)
  if op['speculative']:
   data_used+=bool(later)
   if first is not None and first>op['native_complete_ns']:timely+=1;covered.add((op['pid'],op['vpn'],op['requester']))
  native.append(dict(pid=op['pid'],vpn=op['vpn'],epoch=t['Epoch'],allocation=t['Allocation'],source_mapping=t['Mapping'],decision=op['decision_id'],original_prediction_request=op['prediction_request_id'],native_request=t['RequestID'],speculative=op['speculative'],times_ns=times,ppc_confirmation_ns=op['confirmed_ns'],first_logical_demand_ns=first,later_completed_local_demands=len(later),lead_ns=None if first is None else first-op['native_complete_ns'],queued_ns=stages['queued'],issued_ns=stages['issued'],queue_wait_ns=stages['issued']-stages['queued'],issue_to_native_complete_ns=op['native_complete_ns']-stages['issued'],queued_to_native_complete_ns=op['native_complete_ns']-stages['queued'],admission_to_commit_ns=times['committed']-times['admitted'],admission_to_native_complete_ns=times['complete']-times['admitted']))
 assert r['metrics']['CopyBytes']==4096*len(hist) and r['metrics']['CopyPulls']==64*len(hist)
 # The existing service is serialized. Sum is service occupancy, not a GPU
 # critical-path saving. Actual full-workload time remains a separate metric.
 occupancy=sum(x['admission_to_native_complete_ns'] for x in native)
 halted_copy=sum(x['times_ns']['copy_complete']-x['times_ns']['invalidated'] for x in native)
 kernel_intervals=[(k['BeginNS'],k['EndNS']) for k in r['metrics']['Kernels']]
 overlap=sum(max(0,min(kb,n['times_ns']['complete'])-max(ka,n['times_ns']['admitted'])) for n in native for ka,kb in kernel_intervals)
 s.update(prediction_accuracy=ratio(sum(predictions.values()),len(predictions)),instance_accuracy=ratio(sum(instances),len(instances)),scoring_population='completed logical CU data roots, using original pre-replay demand event/time; no retry as a new future access',matched_data_signatures=True,producer_lookup_classes=classes,producer_eligible_joins=len(joins),lookup_join_statuses=statuses,source_reports=source_reports,speculative_data_prefetch_accuracy=ratio(data_used,len(spec)),timely_data_fraction=ratio(timely,len(spec)),timely_local_data_page_coverage=ratio(len(covered.intersection(remote_base)),len(remote_base)),timely_local_data_access_coverage=ratio(sum(n for k,n in remote_base.items() if k in covered),sum(remote_base.values())),migration_service_occupancy_ns=occupancy,migration_interval_overlap_with_live_kernel_ns=overlap,invalidated_to_copy_complete_all_gpu_halt_window_ns=halted_copy,native_migrations=native,logical_demand_count=len(qs),cu_attempts=r['cu_requests'],superseded_attempts=r['cu_replayed_attempts'])
 write(out,d.name+'-metrics.json',s);return s

def main():
 p=argparse.ArgumentParser();p.add_argument('--cohort',type=Path,required=True);p.add_argument('--out',type=Path,required=True);a=p.parse_args();a.out.mkdir(parents=True,exist_ok=True);rows=json.load(open(a.cohort/'measurements.json'));assert len(rows)==100 and json.load(open(a.cohort/'verified.json'))['source_frozen']
 checks=[];timing={}
 for row in rows:
  d=a.cohort/row['directory'];r=json.load(open(d/'run.json'));cfg=json.load(open(d/'config.json'));hist=r.get('migration_history') or [];stock=row['mode']=='off';moved={h['Token']['VAddr']:h for h in hist};initial={v['Page']['VAddr']:v for v in cfg['initial_mappings']};assert len(moved)==len(hist)
  for page in r['input_pages']:
   h=moved.get(page['VAddr']);expected=2 if stock or h else 1;assert page['Valid'] and not page['IsMigrating'] and page['DeviceID']==expected and page['IsPinned']==(expected==2) and page['PAddr']//(4<<30)==expected
   if expected==1:assert page['PAddr']==initial[page['VAddr']]['Page']['PAddr']
  count=32 if stock else len(hist);assert r['metrics']['CopyBytes']==count*4096 and r['metrics']['CopyPulls']==count*64
  uses=r.get('operation_uses') or [];native={h['Token']['RequestID']:h for h in hist};spec=[]
  for op in uses:
   if op['kind']!='migrate':continue
   h=native[op['native_request_id']];assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['ActionID']==op['decision_id'] and h['Token']['Allocation']==op['native_binding']['Allocation'] and h['Token']['Mapping']==op['native_binding']['Version']
   times=h['Times'];order=['admitted','reserved','drained','invalidated','copy_started','copy_complete','gpu_restarted','rdma_restarted','committed','complete'];assert all(times[a]<=times[b] for a,b in zip(order,order[1:]))
   assert op['confirmed_ns']>=op['native_complete_ns']>=times['complete']*1e9
   if op['speculative']:
    assert op['later_data_demands']>0 and op['first_data_demand_ns']>op['native_complete_ns'];spec.append(op)
  counter=r.get('modeled_counter');est=r.get('estimator')
  if counter and counter.get('Lookup'):
   assert counter['Pending']==0 and counter['Duplicate']==0 and counter['Lookup']['WrongSource']==0 and counter['Lookup']['Failed']==0
   assert counter['Counted']==est['InputUnits']==est['Admitted'] and est['InputUnits']==est['SampledUnits']+est['PendingUnits']+est['DroppedUnits']
  free={str(g):1048576-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-(count if g==2 else 0) for g in [1,2]};assert free==r['dram_capacity']['final_available_pages']
  checks.append(dict(run=row['directory'],physical_migrations=count,stock_demand_migrations=32 if stock else 0,libra_migrations=len(hist),speculative_completed_used_timely=len(spec),source_retained_by_capacity=True,free_pages=free,logical_completions=r['cu_completed_logical_requests'],superseded=r['cu_replayed_attempts']))
 for work,variant in sorted({(r['workload'],r['variant']) for r in rows}):
  rs=[r for r in rows if (r['workload'],r['variant'])==(work,variant)];ts=[r['workload_ns'] for r in rs];timing[work+'-'+variant]=dict(workload=work,variant=variant,raw_ns=ts,median_ns=statistics.median(ts),min_ns=min(ts),max_ns=max(ts),stddev_ns=statistics.pstdev(ts),kernel_span_ns=[r['kernel_span_ns'] for r in rs],end_to_end_ns=[r['end_to_end_ns'] for r in rs],all_runs=rs)
 for x in timing.values():
  for control in ['off','visibility']:
   base=timing[x['workload']+'-'+control]['median_ns'];x['saving_vs_'+control+'_ns']=base-x['median_ns'];x['speedup_vs_'+control]=base/x['median_ns']
 write(a.out,'timings.json',timing);write(a.out,'native-state-checks.json',checks)
 for row in rows:
  if row['trial']==1 and row['mode'] not in ['off','visibility']:detailed(a.cohort/row['directory'],a.cohort/(row['workload']+'-visibility-1'),a.out)
 print('P8V100 raw runs, native ownership/capacity and logical-demand metrics reconciled')
if __name__=='__main__':main()
