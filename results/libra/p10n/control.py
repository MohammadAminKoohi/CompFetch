#!/usr/bin/env python3
"""Existing one-tap positive control and original application CPU references."""
import collections,hashlib,subprocess,time
from run import OUT,MODULE,BINARY,ENV,load,write,logical,check_seal

def main():
 seal=check_seal();folder=OUT/'control';folder.mkdir(exist_ok=True);journal=folder/'commands.json';done=load(journal) if journal.exists() else [];sigs={}
 jobs=[('four-global',['-num-gpus','4','-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap']),('four-selective',['-num-gpus','4','-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap','-page-selective']),('two-global',['-num-gpus','2','-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap']),('transpose-stationary',['-num-gpus','4','-transpose-width','256','-mode','off']),('convolution',['-num-gpus','4','-convolution-width','126','-mode','off'])]
 jobs += [('four-uncacheable-selective',['-num-gpus','4','-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap','-page-selective','-libra-remote-uncacheable']),('bank-uncacheable-stock',['-num-gpus','4','-fir-bank','2','-length','16384','-unified','-epoch-visibility','-mode','off','-libra-remote-uncacheable'])]
 jobs += [('four-gpu-counter-selective',['-num-gpus','4','-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-gpu-page-counters','-restart-overlap','-page-selective'])]
 for name,opts in jobs:
  p=folder/name;argv=[str(BINARY),*opts,'-capture='+str(name=='bank-visibility-trace').lower(),'-causal-audit','-out',str(p)]
  prev=next((x for x in done if x['name']==name),None)
  if prev:assert prev['argv']==argv and prev['binary_sha256']==seal and prev['exit_code']==0
  else:
   assert not p.exists(),'preserve incomplete '+str(p);start=time.monotonic()
   with (folder/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
   done.append(dict(name=name,argv=argv,cwd=str(MODULE),binary_sha256=seal,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3)));write(journal,done);print(name,r.returncode,done[-1]['wall_seconds'],flush=True);assert r.returncode==0,name
  r,c=load(p/'run.json'),load(p/'config.json');assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
  q=logical(p);assert len(q)==r['cu_completed_logical_requests']
  hist=r.get('migration_history') or [];uses=r.get('operation_uses') or []
  if 'shared-handoff' in opts or '-shared-handoff' in opts:
   ng=c['gpu_ids'][-1];assert r['verified_shared_floats']==ng//2*294912 and len(r['metrics']['Kernels'])==ng//2*288
   assert r['metrics']['CopyBytes']==4096*len(hist) and r['dram_capacity']['source_frames_reclaimed_count']==len(hist)
   assert all(x['Stage']=='complete' and x['SourceRetired'] and x['SourceReleased'] and not x['Committed']['IsPinned'] for x in hist)
   assert not r['ppc']['Pending'] and not r['ppc']['Waiting']
   if name in ('four-global','two-global'):assert len(hist)==31*(ng//2)
   spec=[x for x in uses if x['kind']=='migrate' and x['speculative']]
   v=collections.Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in q if x['Path']=='vector')
   sig=dict(vectors=hashlib.sha256(str(sorted(v.items())).encode()).hexdigest(),initial=hashlib.sha256(str(c['initial_mappings']).encode()).hexdigest(),output=r['output_sha256']);sigs[name]=sig
   write(p/'verified.json',dict(signature=sig,correct=True,complete_ns=r['total_end_to_end_ns'],native_migrations=len(hist),speculative=len(spec),useful_speculative=sum(x['destination_later_logical_data_demands']>0 for x in spec),timely_speculative=sum(x['destination_timely_before_first_demand'] for x in spec),source_releases=len(hist),RDMA_requests=r['metrics']['RemoteRequests']))
  else:write(p/'verified.json',dict(correct=True,logical_requests=len(q),complete_ns=r['total_end_to_end_ns'],output=r['output_sha256']))
  check_seal()
 assert sigs['four-global']==sigs['four-selective']==sigs['four-gpu-counter-selective'],'original useful work or placement changed'
 write(folder/'PASS.json',dict(correct=True,unchanged_original_control=True,matched_four_GPU_work=True,disposition='correctness control, not a five-run performance cohort'))
if __name__=='__main__':main()
