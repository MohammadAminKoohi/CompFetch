#!/usr/bin/env python3
"""Original one-tap migration control; a descriptive regression, not a new cohort."""
import hashlib
from collections import Counter
from run import OUT,load,write,b,check_seal
import importlib.util
spec=importlib.util.spec_from_file_location("p10i_analysis",OUT/"analyze.py")
analysis=importlib.util.module_from_spec(spec);spec.loader.exec_module(analysis)
g,a,controls=analysis.g,analysis.a,analysis.controls

def main():
 check_seal();cohort=OUT/'control';dest=OUT/'control-analysis';dest.mkdir(exist_ok=True);ss=[];signature=None
 for cmd in load(cohort/'commands.json'):
  p=cohort/cmd['name'];r=load(p/'run.json');c=load(p/'config.json');q=b.logical(p)
  assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['verified_shared_floats']==589824 and len(r['metrics']['Kernels'])==576
  v=Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in q if x['Path']=='vector')
  import json
  s=dict(vectors=hashlib.sha256(json.dumps(sorted(v.items())).encode()).hexdigest(),initial=hashlib.sha256(json.dumps(c['initial_mappings'],sort_keys=True).encode()).hexdigest(),output=r['output_sha256'],work=r['per_gpu_work'])
  if signature is None:signature=s
  assert signature==s,'changed original control work/placement/output'
  write(p/'verified.json',dict(signature=s,logical_requests=len(q),complete_ns=r['total_end_to_end_ns']))
 # Score only after ALL signatures are available.
 for cmd in load(cohort/'commands.json'):
  p=cohort/cmd['name'];r=load(p/'run.json');c=cmd['case'];base=cohort/f"1-{'ordered' if c['ordered'] else 'legacy'}-visibility"
  s,d=g.score(p,base);s.update(name=cmd['name'],dma=r['dma_ordering_stats'],driver=controls(p,r),runtime=a.runtime(r),stages=a.stage_stats(d))
  for x in s['driver'].values():x['latency'].pop('raw',None)
  write(dest/(cmd['name']+'.json'),d);ss.append(s)
  ledger=[]
  for row in d['completed_migrations']:
   n=row['native'];t=n['token'];ledger.append(dict(decision_id=row['decision']['ID'],prediction_event=row['prediction']['event_id'],token=t,role=row['role'],bytes=n['bytes'],times_ns=n['times_ns'],native_request=n['native_protocol_request'],requester=row['decision']['Request']['Event']['gpu_id'],selected_destination=t['DestinationGPU'],committed=n['committed'],later_local_uses=len(row['later_local_use_ids']),CU_completions_during_copy=len(row['useful_completions_during_copy']),participants={stage:dict(commands=[x['ID'] for x in z['commands']],acks=[x['ID'] for x in z['acks']],first_send_ns=z['first_send_ns'],last_ack_ns=z['last_ack_ns']) for stage,z in n['control'].items()}))
  write(dest/(cmd['name']+'-native-ledger.json'),ledger)
  print(cmd['name'],s['complete_ns'],s['completed_migrations'],s['data_accuracy'],s['synchronization'],flush=True)
 write(dest/'measurements.json',ss)
 write(dest/'PASS.json',dict(matched_useful_work=True,disposition='single-run native/CPU regression, not five-trial performance inference'))
if __name__=='__main__':main()
