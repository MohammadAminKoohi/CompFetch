#!/usr/bin/env python3
"""Check compact historical joins against existing full trace; page/MLP evidence."""
import collections,json,statistics,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;K=ROOT/'results/libra/p10k'
sys.path.insert(0,str(K));import run as old
load=old.load;write=old.write;rows=old.rows
# The existing full selective pilot is not another evaluation sample.
p=K/'pilots/1-selective';monitor=None;last={};learn={}
for e in rows(p/'pipeline.jsonl.gz'):
 d=e['data']
 if e['kind']=='monitor':monitor=e
 elif e['kind']=='learn':
  m=monitor['data'];assert monitor['cause']['event_id']==e['cause']['event_id'];key=tuple(m[k] for k in ('gpu_id','sm_id','process_id','way'))
  vpn=m['monitor_vpn'] if d['allocated'] else last[key]+d['stride'];last[key]=vpn;learn[e['cause']['event_id']]=dict(source=key[:3],vpn=vpn,request=e['cause']['id'].split(':')[2],result=d)
seen=0;observed=0
for e in rows(p/'trace.jsonl.gz'):
 assert e['event_id']==observed+1;observed=e['event_id']
 if e['event_id'] in learn:
  x=learn[e['event_id']];assert e['event_type']=='tlb_miss' and e['source_tlb_level']=='L2' and e['access_path']=='vector'
  assert x['source']==tuple(e[k] for k in ('gpu_id','sm_id','process_id')) and x['vpn']==e['vpn'] and x['request']==e['request_id'];seen+=1
assert seen==len(learn)==load(p/'run.json')['stream']['learned'] and observed==load(p/'run.json')['trace']['recorded']
write(OUT/'learning-full-trace-crosscheck.json',dict(capture=str(p.relative_to(ROOT)),matched_events=seen,complete_trace_records=observed,original_source_VPN_request_matches=True,new_simulator_execution=False))
# Real no-migration visibility data, with the same final executable/placement.
p=K/'control/bank-visibility-trace';r=load(p/'run.json');c=load(p/'config.json');q=old.logical(p);eligible={x['Page']['VAddr']//4096 for x in c['initial_mappings'] if x['Page']['Unified']};remote=[x for x in q if x['Path']!='instruction' and x['VA']//4096 in eligible and x['GPU']!=x['OwnerAtCompletion']]
assert len(remote)==161672 and not any(x['Write'] for x in remote)
per=collections.defaultdict(list);lines=collections.defaultdict(list);byid={}
for x in remote:per[x['GPU'],x['VA']//4096].append(x);lines[x['GPU'],x['CU'],x['VA']//64].append(x);byid[x['OriginalID']]=x
rdma=collections.Counter();line_services=collections.Counter();tlb=collections.Counter();l2=collections.Counter();events={};count=0
for e in rows(p/'trace.jsonl.gz'):
 assert e['event_id']==count+1;count=e['event_id']
 if e['event_type']=='remote_access':
  x=byid[e['root_request_id']];assert x['GPU']==e['gpu_id'] and x['VA']//4096==e['vpn'];rdma[e['gpu_id'],e['vpn']]+=1;line_services[x['GPU'],x['CU'],x['VA']//64]+=1
  events.setdefault((e['gpu_id'],e['vpn']),e)
 if e['access_path']=='vector' and e['vpn'] in eligible and e['source_tlb_level']=='L1' and e['event_type'].startswith('tlb_'):tlb[e['event_type']]+=1
 if e['event_type']=='tlb_miss' and e['source_tlb_level']=='L2' and e['access_path']=='vector':l2[e['gpu_id'],e['sm_id'],e['vpn']]+=1
assert sum(rdma.values())==r['metrics']['RemoteRequests']==8696 and set(line_services)==set(lines) and all(x==1 for x in line_services.values())
page_rows=[];after_first=0;before_first=0
for key,qs in sorted(per.items()):
 line_count=sum(k[0]==key[0] and k[2]*64//4096==key[1] for k in lines)
 page_rows.append(dict(GPU=key[0],VPN=key[1],logical_demands=len(qs),RDMA_transactions=rdma[key],unique_CU_lines=line_count,first_demand_ns=min(x['OriginalStartNS'] for x in qs),last_completion_ns=max(x['EndNS'] for x in qs),first_RDMA_event=events[key],example_original_request=qs[0]))
for xs in lines.values():
 first=min(x['EndNS'] for x in xs);after_first+=sum(x['OriginalStartNS']>first for x in xs);before_first+=sum(x['OriginalStartNS']<=first for x in xs)
# Real accepted-boundary physical MLP and service histogram, not logical latency sums.
prof=load(K/'evaluation/1-visibility/memory-profile.json');mlp={}
for typ in ('RDMA','DRAM'):
 values=[v for name,v in prof.items() if ('.RDMA.' in name)==(typ=='RDMA')];n=sum(v['Completed'] for v in values) if values and 'Completed' in values[0] else None
 hist=collections.Counter()
 for v in values:hist.update({int(k):v for k,v in v['LatencyHistogram'].items()})
 count=sum(hist.values());mlp[typ]=dict(completed=count,mean_latency_ns=sum(v['SumNS'] for v in values)/count,max_latency_ns=max(v['MaxNS'] for v in values),max_per_endpoint_outstanding=max(v['MaxOutstanding'] for v in values),mean_sum_outstanding=sum(v['OutstandingAreaNS'] for v in values)/load(K/'evaluation/1-visibility/run.json')['total_end_to_end_ns'])
write(OUT/'page-demand-versus-RDMA.json',dict(capture=str(p.relative_to(ROOT)),logical_remote_reads=len(remote),actual_RDMA_reads=sum(rdma.values()),unique_CU_remote_lines=len(lines),one_RDMA_per_CU_line=True,starts_after_first_completed_read_of_same_CU_line=after_first,starts_before_or_at_first_completion=before_first,L1_vector_TLB_population=dict(tlb),L2_vector_learning_events=sum(l2.values()),page_rows=page_rows,accepted_boundary_profile=mlp,limits='No cache-hit/MSHR task stream was captured. After-first-completion reuse is a conservative temporal subset, not an exact cache-stage hit count. Earlier overlapping demand may merge or hit after fill. Do not infer L2 hit counts, DRAM bandwidth utilization, or application savings by summing latency. Every existing remote response is normally filled/cached by the current R9 path; paper remote-cacheability differs.',new_simulator_execution=False))
print('full-trace learning provenance and 128 page/RDMA lifetimes reconciled',flush=True)
