#!/usr/bin/env python3
"""Fixed four-channel bank; sequential original-ISA processes, one source seal."""
import hashlib,importlib.util,json,subprocess,sys,time
from collections import Counter
from pathlib import Path
OUT=Path(__file__).resolve().parent;ROOT=OUT.parents[2];MODULE=ROOT/'mgpusim'
spec=importlib.util.spec_from_file_location('runner_p10g',OUT.parent/'p10g/run.py');b=importlib.util.module_from_spec(spec);spec.loader.exec_module(b)
b.OUT=OUT;b.BINARY=Path('/tmp/libra-p10j');ENV=b.ENV;load=b.load;write=b.write;check_seal=b.check_seal

def validate(p,branches=2):
 r,c=load(p/'run.json'),load(p/'config.json');n=c['length']
 assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
 assert r['fir_bank_branches']==branches and c['taps']==16 and r['verified_shared_floats']==4*(branches+1)*n
 assert len(r['metrics']['Kernels'])==4*(branches+1) and not c['dma_ordering']
 assert c['gpu_ids']==[1,2,3,4] and c['gpu_quota_bytes']==c['pcie_link_cycles']==c['maintenance_period_ns']==0
 assert (c['remote_cost_ns'],c['migration_cost_ns'],c['page_bytes'])==(370,4648,4096) and not c['proxy_counts'] and not c['legacy_migration']
 if c['active']: assert c['physical_quiescence'] and c['migration_lifecycle'] and not r['ppc']['Pending'] and not r['ppc']['Waiting']
 req=b.logical(p);assert len(req)==r['cu_completed_logical_requests']
 v=Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in req if x['Path']=='vector')
 assert {x[0] for x in v}=={1,2,3,4}
 initial=c['initial_mappings'];assert len({x['Page']['PAddr'] for x in initial})==len(initial)
 assert Counter(x['Page']['DeviceID'] for x in initial if x['Page']['Unified'])=={g:n//1024 for g in range(1,5)}
 assert all(x['Binding']['Allocation']>0 and x['Binding']['Version']==1 for x in initial)
 sig=dict(vectors=hashlib.sha256(json.dumps(sorted(v.items())).encode()).hexdigest(),initial=hashlib.sha256(json.dumps(initial,sort_keys=True).encode()).hexdigest(),output=r['output_sha256'],work=r['per_gpu_work'])
 write(p/'verified.json',dict(signature=sig,logical_requests=len(req),complete_ns=r['total_end_to_end_ns']))
 return sig

def main(stage):
 if stage=='freeze':
  assert not (OUT/'freeze.json').exists(),'do not overwrite a cohort seal'
  b.freeze();return
 seal=check_seal();d=OUT/stage;d.mkdir(exist_ok=True)
 assert stage in ('pilots','evaluation')
 if stage=='evaluation':assert load(OUT/'pilots/PASS.json')['binary_sha256']==seal
 journal=d/'commands.json';cmds=load(journal) if journal.exists() else [];sig=None
 for rep in range(1,6 if stage=='evaluation' else 2):
  for label,mode,early in [('stock','off',False),('visibility','visibility',False),('global','count-combined',False),('early','count-combined',True)]:
   name=f'{rep}-{label}';target=d/name
   argv=[str(b.BINARY),'-num-gpus','4','-fir-bank','2','-unified','-epoch-visibility','-length','16384','-mode',mode,
    '-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),
    '-early-restart='+str(early).lower(),'-capture='+str(stage=='pilots' and mode.startswith('count-')).lower(),'-causal-audit','-memory-profile','-out',str(target)]
   prev=next((x for x in cmds if x['name']==name),None)
   if prev:assert prev['argv']==argv and prev['binary_sha256']==seal and prev['exit_code']==0
   else:
    assert not target.exists(),'preserve incomplete '+str(target)
    start=time.monotonic()
    with (d/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
    rec=dict(name=name,repetition=rep,case=label,argv=argv,cwd=str(MODULE),binary_sha256=seal,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3))
    cmds.append(rec);write(journal,cmds);print(name,r.returncode,rec['wall_seconds'],flush=True);assert r.returncode==0,name
   s=validate(target)
   if sig is None:sig=s
   assert sig==s,'useful work, output or initial placement changed '+name
   check_seal()
 write(d/'PASS.json',dict(binary_sha256=seal,runs=len(cmds),matched=True))
if __name__=='__main__':main(sys.argv[1])
