#!/usr/bin/env python3
"""Descriptive real P3 populations. No online inputs or future-aware decisions."""
from pathlib import Path
import json,gzip,collections,hashlib
root=Path(__file__).resolve().parents[3];out=Path(__file__).resolve().parent/'opportunities';rows=[]
files=[('transpose256',out.parent/'transpose256/trace-1/trace.jsonl'),('transpose128',out/'transpose128/trace.jsonl'),('bfs',root/'results/libra/p03/validated-metadata/bfs-on/trace.jsonl'),('FIR',root/'results/libra/p08s/workload-final/count-shadow-1/trace.jsonl.gz')]
for name,p in files:
 counts=collections.Counter();paths=collections.Counter();gpus=set();cus=set();remote=collections.Counter();l2=collections.Counter();vpn=collections.defaultdict(set);stride=collections.Counter();last={};demands=collections.defaultdict(list);triggers={};owners={}
 with (gzip.open(p,'rt') if p.suffix=='.gz' else p.open()) as f:
  for r in map(json.loads,f):
   typ=r['event_type'];counts[typ]+=1;paths[(typ,r['access_path'])]+=1;gpus.add(r['gpu_id']);cus.add((r['gpu_id'],r['sm_id']));k=(r['process_id'],r['vpn'],r['gpu_id'])
   if typ=='remote_access' and r['access_path']!='instruction':remote[k]+=1
   if typ=='pte_map' and r['page_owner_after'] is not None:
    owner=r['page_owner_after'];page=k[:2]
    assert owners.get(page,owner)==owner,'moving page needs epoch-aware analysis'
    owners[page]=owner
   if typ=='demand_access' and r['access_path']!='instruction':demands[k].append(r['sim_time_s']*1e9)
   if typ=='visibility_fault':triggers.setdefault(k,r['sim_time_s']*1e9)
   if typ=='tlb_miss' and r['source_tlb_level']=='L2' and r['access_path']=='vector':
    s=(r['process_id'],r['gpu_id'],r['sm_id']);l2[s]+=1;vpn[s].add(r['vpn'])
    if s in last:stride[r['vpn']-last[s]]+=1
    last[s]=r['vpn']
 row=dict(workload=name,trace=str(p.relative_to(root)),sha256=hashlib.sha256(p.read_bytes()).hexdigest(),counts=counts,counts_by_path=[dict(event=k[0],path=k[1],count=v) for k,v in sorted(paths.items())],gpu_count=len(gpus),cu_count=len(cus),remote_data_pages=len(remote),remote_per_page=[dict(pid=k[0],vpn=k[1],requester_gpu=k[2],owner=owners.get(k[:2]),data_rdma_transactions=n,first_data_ns=demands[k][0] if demands[k] else None,last_data_ns=demands[k][-1] if demands[k] else None,first_visibility_fault_ns=triggers.get(k)) for k,n in sorted(remote.items())],vector_l2_misses=sum(l2.values()),per_cu_unique_vpns=[dict(pid=k[0],gpu=k[1],cu=k[2],vpns=len(vpn[k]),misses=l2[k]) for k in sorted(l2)],vector_l2_vpn_strides=dict(sorted(stride.items())),ownership_join='retrospective join with actual owner-preserving PTE responses; never an online forecast')
 rows.append(row)
(out/'characterization.json').write_text(json.dumps(rows,indent=2)+'\n')
print([(x['workload'],x['gpu_count'],x['vector_l2_misses'],x['remote_data_pages']) for x in rows])
