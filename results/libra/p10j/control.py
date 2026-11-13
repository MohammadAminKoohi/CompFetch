#!/usr/bin/env python3
"""Original one-tap regression only; not part of the new bank timing cohort."""
import hashlib,subprocess,time
from collections import Counter
from run import OUT,MODULE,ENV,b,load,write,check_seal

def main():
 seal=check_seal();dest=OUT/'control';dest.mkdir(exist_ok=True);journal=dest/'commands.json';done=load(journal) if journal.exists() else []
 for name,ng,mode,early in [('four-visibility',4,'visibility',False),('four-global',4,'count-combined',False),('two-early',2,'count-combined',True)]:
  p=dest/name;argv=[str(b.BINARY),'-num-gpus',str(ng),'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap','-early-restart='+str(early).lower(),'-capture=false','-causal-audit','-out',str(p)]
  prev=next((x for x in done if x['name']==name),None)
  if prev:assert prev['argv']==argv and prev['exit_code']==0 and prev['binary_sha256']==seal
  else:
   assert not p.exists();start=time.monotonic()
   with (dest/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
   done.append(dict(name=name,argv=argv,cwd=str(MODULE),exit_code=r.returncode,binary_sha256=seal,wall_seconds=time.monotonic()-start));write(journal,done);assert r.returncode==0
  r,c=load(p/'run.json'),load(p/'config.json');assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
  assert r['verified_shared_floats']==ng//2*294912 and len(r['metrics']['Kernels'])==ng//2*288
  h=r.get('migration_history') or [];ops=r.get('operation_uses') or []
  if mode.startswith('count-'):
   assert len(h)==31*(ng//2) and r['metrics']['CopyBytes']==len(h)*4096 and r['dram_capacity']['source_frames_reclaimed_count']==len(h)
   assert all(x['Stage']=='complete' and x['SourceRetired'] and x['SourceReleased'] and x['Bytes']==4096 and not x['Committed']['IsPinned'] for x in h)
   assert sum(x['kind']=='migrate' and x['speculative'] and x['timely_before_first_demand'] for x in ops)==14*(ng//2)
   assert all(x['destination_later_logical_data_demands']>0 and x['destination_timely_before_first_demand'] for x in ops if x['kind']=='migrate' and x['speculative'])
   assert not r['ppc']['Pending'] and not r['ppc']['Waiting']
  q=b.logical(p);assert len(q)==r['cu_completed_logical_requests']
  vectors=Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in q if x['Path']=='vector')
  sig=dict(vectors=hashlib.sha256(str(sorted(vectors.items())).encode()).hexdigest(),initial=hashlib.sha256(str(c['initial_mappings']).encode()).hexdigest(),output=r['output_sha256'])
  write(p/'verified.json',dict(signature=sig,verified_values=r['verified_shared_floats'],logical_requests=len(q),complete_ns=r['total_end_to_end_ns'],copies=len(h),source_releases=len(h),ppc=r.get('ppc'),use_counts={str(k):v for k,v in Counter((x['kind'],x['speculative'],x['timely_before_first_demand']) for x in ops).items()}))
  print(name,r['total_end_to_end_ns'],len(h),flush=True)
 a,z=load(dest/'four-visibility/verified.json'),load(dest/'four-global/verified.json');assert a['signature']==z['signature']
 assert load(dest/'four-visibility/run.json')['metrics']['RemoteRequests']==16384
 assert load(dest/'four-global/run.json')['metrics']['RemoteRequests']==512
 write(dest/'PASS.json',dict(original_control_unchanged=True,single_run=True,disposition='correctness/action regression; not a new performance claim'))
 # Two targeted P10I16-tap regressions, not its40-run campaign.
 reference=None
 for ordered in (False,True):
  name='cascade-'+('certificate' if ordered else 'default');p=dest/name
  argv=[str(b.BINARY),'-num-gpus','4','-fir-cascade','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap','-dma-ordering='+str(ordered).lower(),'-capture=false','-causal-audit','-out',str(p)]
  prev=next((x for x in done if x['name']==name),None)
  if prev:assert prev['argv']==argv and prev['exit_code']==0 and prev['binary_sha256']==seal
  else:
   assert not p.exists();start=time.monotonic()
   with (dest/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
   done.append(dict(name=name,argv=argv,cwd=str(MODULE),exit_code=r.returncode,binary_sha256=seal,wall_seconds=time.monotonic()-start));write(journal,done);assert r.returncode==0
  r=load(p/'run.json');c=load(p/'config.json')
  assert r['correct'] and r['complete'] and r['verified_shared_floats']==131072 and len(r['metrics']['Kernels'])==4
  assert r['ppc']['Evaluations']==320 and r['ppc']['Proposals']==0 and not r['migration_history']
  assert all(x['prediction']['initiating']['estimated_accesses'] is None for x in r['handoffs'])
  v=Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in b.logical(p) if x['Path']=='vector')
  sig=(sorted(v.items()),c['initial_mappings'],r['output_sha256'])
  if reference is None:reference=sig
  assert sig==reference
  write(p/'verified.json',dict(original_P10I_computation=True,correct=True,values=131072,unknown_requester_decisions=320,DMA_certificate=ordered))
  print(name,r['total_end_to_end_ns'],flush=True)
 check_seal()
if __name__=='__main__':main()
