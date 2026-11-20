#!/usr/bin/env python3
"""Compact retrospective evidence. Never imported by online policy."""
import importlib.util,json
from collections import Counter,defaultdict
from run import OUT,ROOT,b,load,write,check_seal
spec=importlib.util.spec_from_file_location('j_analysis',OUT/'analyze.py');a=importlib.util.module_from_spec(spec);spec.loader.exec_module(a)

def main():
 check_seal();p=OUT/'pilots/1-visibility';r=load(p/'run.json');c=load(p/'config.json');q=b.logical(p)
 initial={x['Page']['VAddr']//4096:x for x in c['initial_mappings']};eligible={v for v,x in initial.items() if x['Page']['Unified']}
 perGPU=defaultdict(Counter);users=defaultdict(lambda:defaultdict(Counter));lines=set();remote=0;cus=defaultdict(set)
 for x in q:
  if x['Path']!='vector':continue
  cus[x['GPU']].add(x['CU']);perGPU[x['GPU']]['write' if x['Write'] else 'read']+=1
  v=x['VA']//4096
  if v in eligible:
   users[v][x['GPU']]['write' if x['Write'] else 'read']+=1
   if x['OwnerAtCompletion']!=x['GPU']:
    assert not x['Write'];remote+=1;lines.add((x['GPU'],x['CU'],x['VA']//64))
 assert len(users)==64 and all(len(x)==3 for x in users.values())
 assert remote==161672 and len(lines)==r['metrics']['RemoteRequests']==8696
 write(OUT/'workload-evidence.json',dict(kernels=r['metrics']['Kernels'],CPU_verified_values=r['verified_shared_floats'],per_GPU_work=r['per_gpu_work'],issuing_CUs={g:sorted(v) for g,v in cus.items()},CU_counts={g:len(v) for g,v in cus.items()},vector_requests=perGPU,shared_pages=[dict(VPN=v,native=initial[v],GPU_requests=dict(us)) for v,us in sorted(users.items())],remote_logical_vector_reads=remote,unique_per_CU_remote_cachelines=len(lines),measured_RDMA_requests=r['metrics']['RemoteRequests'],initial_allocated_bytes=r['dram_capacity']['initial_allocated_bytes_by_gpu'],warning='CU participation is not cycle utilization. Local lookup counts are not independent network transactions.'))
 for mode in ('global','early'):
  p=OUT/'pilots'/('1-'+mode);r=load(p/'run.json');d=load(OUT/'pilots-analysis'/('1-'+mode+'.json'))
  proofs=[]
  for h in r['handoffs']:
   pr=h['prediction']
   if pr['suppressed']:assert pr['initiating'] is None;continue
   t=pr['initiating']['estimate_evidence'];tok=t['token']
   assert (tok['gpu_id'],tok['sm_id'],tok['process_id'])==(pr['gpu_id'],pr['sm_id'],pr['process_id'])
   assert t['cause']['event_id']<pr['event_id'] and t['cause']['sim_time_s']<=pr['sim_time_s']
   proofs.append(dict(prediction_event=pr['event_id'],prediction_request=pr['request_id'],GPU=pr['gpu_id'],CU=pr['sm_id'],PID=pr['process_id'],VPN=pr['vpn'],count=pr['initiating']['estimated_accesses'],monitor=t))
  write(OUT/(mode+'-known-predictions.json'),proofs)
  ledger=[]
  migrated={x['decision']['ID']:x for x in d['completed_migrations']}
  for id,x in d['actions'].items():
   q=x['Request'];dec=x['Decision'];row=dict(decision_id=id,stage=x['Stage'],failure=x['Failure'],decision=dec,original_request=q,requester_evidence=x.get('RequesterEvidence'),response=x.get('Response'))
   if id in migrated:
    m=migrated[id];row.update(role=m['role'],native=m['native'],prediction=m['prediction'],first_destination_demand=m['first_destination_demand'],prediction_lead_ns=m['prediction_lead_ns'],completion_lead_ns=m['completion_lead_ns'],later_uses=len(m['later_local_use_ids']),CU_completions_inside_copy=len(m['useful_completions_during_copy']))
   ledger.append(row)
  write(OUT/(mode+'-native-ledger.json'),ledger)
  write(OUT/(mode+'-migration-evidence.json'),d['completed_migrations'])
 print('PASS:64 shared pages each have3 real GPU users; all nonsuppressed initiating estimates have earlier same-CU native monitor evidence')
if __name__=='__main__':main()
