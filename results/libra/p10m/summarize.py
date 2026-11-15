#!/usr/bin/env python3
"""Compact actual measurements; no online policy input or counterfactual timing."""
import collections,csv,json,statistics
from pathlib import Path
from run import OUT,load,write,rows,logical,check_seal
check_seal();data=load(OUT/'evaluation-analysis/measurements.json');groups={};raw=[];useful=[]
CASES=['r9-visibility','r9-selective','uncacheable-visibility','uncacheable-selective']
for case in CASES:
 q=[x for x in data if x['case']==case];assert len(q)==5
 pooled={}
 for metric in ['unique_accuracy','instance_accuracy','data_accuracy','pte_accuracy','page_coverage','access_coverage']:
  n=sum(x[metric]['numerator'] for x in q);d=sum(x[metric]['denominator'] for x in q);pooled[metric]=dict(numerator=n,denominator=d,ratio=n/d if d else None)
 out=dict(raw_ns=[x['complete_ns'] for x in q],median_ns=statistics.median(x['complete_ns'] for x in q),pooled=pooled,copies=[x['completed_migrations'] for x in q],RDMA=[x['traffic']['RemoteRequests'] for x in q],copy_bytes=sum(x['traffic']['CopyBytes'] for x in q),source_releases=sum(x['source_releases'] for x in q),PPC=collections.Counter(),new_initiating_PTE=sum(x['pte'].get('new_initiating',0) for x in q),repeated_moves=sum(x['repeated_moves'] for x in q),native_intervals_ns=[x['synchronization']['native_interval_union_ns'] for x in q],CU_completions_strictly_inside_copy=sum(x['synchronization']['useful_CU_completions_inside_copy'] for x in q),copy_intervals_ns=[x['synchronization']['copy_union_ns'] for x in q],stages={},service={},raw_mean_RDMA_round_trip_ns=[])
 for x in q:out['PPC'].update(x['ppc'])
 for stage in set().union(*(x['stages'] for x in q)):
  v=[z for x in q for z in x['stages'].get(stage,{}).get('raw',[])];out['stages'][stage]=dict(min=min(v),median=statistics.median(v),max=max(v),count=len(v))
 for x in q:
  p=OUT/'evaluation'/x['name'];r=load(p/'run.json');services=load(p/'memory-profile.json')
  for kind,selector in [('RDMA',lambda k:'.RDMA.' in k),('DRAM',lambda k:'.DRAM[' in k)]:
   v=[z for k,z in services.items() if selector(k)];n=sum(z['Completed'] for z in v);s=sum(z['SumNS'] for z in v)
   out['service'].setdefault(kind,[]).append(dict(completed=n,weighted_mean_ns=s/n if n else None,max_ns=max(z['MaxNS'] for z in v),max_endpoint_depth=max(z['MaxOutstanding'] for z in v),read_bytes=sum(z['ReadBytes'] for z in v),write_bytes=sum(z['WriteBytes'] for z in v)))
  raw.append(dict(case=case,rep=x['repetition'],complete_ns=x['complete_ns'],RDMA=x['traffic']['RemoteRequests'],RDMA_wire_bytes=x['traffic']['RDMAWireBytes'],PMC_wire_bytes=x['traffic']['PMCWireBytes'],physical_copies=x['completed_migrations'],copy_bytes=x['traffic']['CopyBytes'],source_releases=x['source_releases'],data_useful=x['data_accuracy']['numerator'],data_completed_speculative=x['data_accuracy']['denominator'],pte_useful=x['pte_accuracy']['numerator'],pte_completed_new_speculative=x['pte_accuracy']['denominator']))
  assert all(h['Bytes']==4096 and h['SourceReleased'] and h['SourceRetired'] for h in (r.get('migration_history') or []))
  for o in r.get('operation_uses') or []:
   if o['kind']=='migrate' and o['speculative'] and o['destination_later_logical_data_demands']:
    h=next(h for h in r['migration_history'] if h['ActionID']==o['decision_id'])
    useful.append(dict(case=case,repetition=x['repetition'],operation=o,native=h,definition='actual completed speculative local-data use; not a counterfactual stall/speedup claim'))
 groups[case]=out
for case,g in groups.items():g['speedup_vs_same_profile_visibility']=groups[case.split('-')[0]+'-visibility']['median_ns']/g['median_ns']
write(OUT/'accepted-summary.json',dict(binary_sha256=check_seal(),groups=groups,definition='five independent complete processes per case, original fixed costs and hardware; all ratios use the same hardware visibility baseline'))
write(OUT/'useful-speculative-actions.json',useful)
with (OUT/'raw-measurements.csv').open('w',newline='') as f:
 w=csv.DictWriter(f,fieldnames=list(raw[0]),lineterminator='\n');w.writeheader();w.writerows(raw)
print(json.dumps({k:dict(median_ns=v['median_ns'],accuracy=v['pooled'],copies=v['copies'],RDMA=v['RDMA']) for k,v in groups.items()},indent=2))
