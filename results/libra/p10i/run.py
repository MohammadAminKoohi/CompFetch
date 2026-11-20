#!/usr/bin/env python3
"""Frozen P10I original-ISA cascade, sequential processes; no policy tuning."""
import importlib.util,json,hashlib,subprocess,sys,time
from collections import Counter
from pathlib import Path
OUT=Path(__file__).resolve().parent
ROOT=OUT.parents[2]; MODULE=ROOT/'mgpusim'
spec=importlib.util.spec_from_file_location('prior_runner',OUT.parent/'p10g/run.py')
b=importlib.util.module_from_spec(spec);spec.loader.exec_module(b)
b.OUT=OUT;b.BINARY=Path('/tmp/libra-p10i')
ENV=b.ENV;load=b.load;write=b.write;check_seal=b.check_seal

def validate(p):
 r,c=load(p/'run.json'),load(p/'config.json');n=c['length']
 assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
 assert r['fir_cascade'] and c['taps']==16 and r['verified_shared_floats']==4*n and len(r['metrics']['Kernels'])==4
 assert c['gpu_ids']==[1,2,3,4] and c['gpu_quota_bytes']==c['pcie_link_cycles']==c['maintenance_period_ns']==0
 assert (c['remote_cost_ns'],c['migration_cost_ns'],c['page_bytes'])==(370,4648,4096)
 assert not c['proxy_counts'] and not c['legacy_migration']
 if c['active']:assert c['physical_quiescence'] and c['migration_lifecycle'] and not r['ppc']['Pending'] and not r['ppc']['Waiting']
 req=b.logical(p);assert len(req)==r['cu_completed_logical_requests']
 v=Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in req if x['Path']=='vector')
 assert {x[0] for x in v}=={1,2,3,4}
 initial=c['initial_mappings'];assert len({x['Page']['PAddr'] for x in initial})==len(initial)
 assert Counter(x['Page']['DeviceID'] for x in initial if x['Page']['Unified'])=={1:n//1024,3:n//1024}
 sig=dict(vectors=hashlib.sha256(json.dumps(sorted(v.items())).encode()).hexdigest(),initial=hashlib.sha256(json.dumps(initial,sort_keys=True).encode()).hexdigest(),output=r['output_sha256'],work=r['per_gpu_work'])
 write(p/'verified.json',dict(signature=sig,logical_requests=len(req),complete_ns=r['total_end_to_end_ns']))
 return sig

def main(stage):
 if stage=='freeze':
  if (OUT/'freeze.json').exists():check_seal()
  else:b.freeze()
  return
 seal=check_seal();plan=load(OUT/'plan.json');d=OUT/stage;d.mkdir(exist_ok=True)
 assert stage in ('small','pilots','evaluation','control')
 if stage=='evaluation':assert load(OUT/'pilots/PASS.json')['binary_sha256']==seal
 journal=d/'commands.json';cmds=load(journal) if journal.exists() else [];sig=None
 cases=plan['cases']
 if stage=='small':cases=[c for c in cases if c['ordered']]
 if stage=='control':cases=[c for c in cases if c['name'].endswith(('visibility','global','early'))]
 for rep in range(1,6 if stage=='evaluation' else 2):
  for c in cases:
   name=f"{rep}-{c['name']}";target=d/name;n=16384 if stage=='small' else 32768
   capture=stage in ('pilots','small','control') and c['mode']=='count-combined'
   argv=[str(b.BINARY),'-num-gpus','4','-unified','-epoch-visibility','-length',str(n),'-mode',c['mode'],
    '-counter-lookups='+str(c['mode'].startswith('count-')).lower(),'-restart-overlap='+str(c['mode']!='off').lower(),
    '-early-restart='+str(c['early']).lower(),'-dma-ordering='+str(c['ordered']).lower(),'-capture='+str(capture).lower(),'-causal-audit','-memory-profile','-out',str(target)]
   argv+=['-shared-handoff'] if stage=='control' else ['-fir-cascade']
   old=next((x for x in cmds if x['name']==name),None)
   if old: assert old['argv']==argv and old['binary_sha256']==seal and old['exit_code']==0
   else:
    assert not target.exists(),'preserve incomplete '+str(target)
    start=time.monotonic()
    with (d/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
    rec=dict(name=name,case=c,repetition=rep,argv=argv,cwd=str(MODULE),binary_sha256=seal,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3))
    cmds.append(rec);write(journal,cmds);print(name,r.returncode,rec['wall_seconds'],flush=True);assert r.returncode==0,name
   if stage!='control':
    s=validate(target)
    if sig is None:sig=s
    assert s==sig,'changed input/placement/useful vector work/output '+name
   else:
    r=load(target/'run.json');assert r['correct'] and r['complete'] and r['verified_shared_floats']==589824
   check_seal()
 write(d/'PASS.json',dict(binary_sha256=seal,runs=len(cmds),matched=stage!='control'))
if __name__=='__main__':main(sys.argv[1])
