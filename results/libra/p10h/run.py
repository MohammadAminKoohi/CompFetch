#!/usr/bin/env python3
"""Fixed P10H sequential experiment; no policy input from analysis."""
import hashlib
import importlib.util
import json
import subprocess
import sys
import time
from pathlib import Path

OUT=Path(__file__).resolve().parent
ROOT=OUT.parents[2]
MODULE=ROOT/'mgpusim'
sys.path.insert(0,str(OUT.parent/'p10g'))
spec=importlib.util.spec_from_file_location('p10g_runner',OUT.parent/'p10g/run.py')
base=importlib.util.module_from_spec(spec); spec.loader.exec_module(base)
base.OUT=OUT; base.BINARY=Path('/tmp/libra-p10h')
ENV=base.ENV; load=base.load; write=base.write; check_seal=base.check_seal

def validate(target):
    r,c=load(target/'run.json'),load(target/'config.json')
    assert r['correct'] and r['complete'] and not r['unfinished_cu_requests']
    assert c['gpu_ids']==[1,2,3,4] and c['page_bytes']==4096 and c['gpu_quota_bytes']==0
    assert (c['remote_cost_ns'],c['migration_cost_ns'],c['maintenance_period_ns'])==(370,4648,0)
    assert not c['proxy_counts'] and not c['legacy_migration'] and c['unified_input']
    assert r['verified_shared_floats']==589824 and len(r['metrics']['Kernels'])==576
    req=base.logical(target)
    from collections import Counter
    vectors=Counter((q['GPU'],q['VA'],q['Bytes'],q['Write']) for q in req if q['Path']=='vector')
    assert {k[0] for k in vectors}=={1,2,3,4} and len(req)==r['cu_completed_logical_requests']
    initial=c['initial_mappings']; assert len({x['Page']['PAddr'] for x in initial})==len(initial)
    assert Counter(x['Page']['DeviceID'] for x in initial if x['Page']['Unified'])=={1:32,3:32}
    if c['active']: assert c['physical_quiescence'] and c['migration_lifecycle'] and not r['ppc']['Pending'] and not r['ppc']['Waiting']
    sig=dict(vectors=hashlib.sha256(json.dumps(sorted(vectors.items())).encode()).hexdigest(),
      initial=hashlib.sha256(json.dumps(initial,sort_keys=True).encode()).hexdigest(),output=r['output_sha256'],work=r['per_gpu_work'])
    write(target/'verified.json',dict(signature=sig,logical_requests=len(req),complete_ns=r['total_end_to_end_ns']))
    return sig

def main(stage):
    if stage=='freeze': base.freeze(); return
    seal=check_seal(); plan=load(OUT/'plan.json'); directory=OUT/stage; directory.mkdir(exist_ok=True)
    assert stage in ('pilots','evaluation')
    if stage=='evaluation': assert load(OUT/'pilots/PASS.json')['binary_sha256']==seal
    journal=directory/'commands.json'; commands=load(journal) if journal.exists() else []
    signature=None
    for rep in range(1,2 if stage=='pilots' else 6):
      for c in plan['cases']:
        if stage=='evaluation' and rep>c['reps']: continue
        name=f"{rep}-{c['name']}"; target=directory/name
        detailed=stage=='pilots' and c['mode']=='count-combined'
        argv=[str(base.BINARY),'-num-gpus','4','-shared-handoff','-length','32768','-unified','-epoch-visibility',
          '-mode',c['mode'],'-counter-lookups='+str(c['mode'].startswith('count-')).lower(),
          '-restart-overlap='+str(c['mode']!='off').lower(),'-early-restart='+str(c['early']).lower(),
          '-pair-rounds='+str(c['rounds']).lower(),'-link-cycles',str(c['link']),'-memory-profile',
          '-capture='+str(detailed).lower(),'-causal-audit','-out',str(target)]
        old=next((x for x in commands if x['name']==name),None)
        if old: assert old['argv']==argv and old['binary_sha256']==seal and old['exit_code']==0
        else:
          assert not target.exists(), 'preserve incomplete run '+str(target)
          begin=time.monotonic()
          with (directory/(name+'.log')).open('w') as log: p=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
          rec=dict(name=name,repetition=rep,case=c,argv=argv,cwd=str(MODULE),binary_sha256=seal,exit_code=p.returncode,wall_seconds=round(time.monotonic()-begin,3))
          commands.append(rec); write(journal,commands); print(name,rec['exit_code'],rec['wall_seconds'],flush=True)
          assert p.returncode==0,name
        s=validate(target)
        if signature is None: signature=s
        assert signature==s, 'changed useful work, input placement or CPU output: '+name
        check_seal()
    write(directory/'PASS.json',dict(binary_sha256=seal,runs=len(commands),matched=True))

if __name__=='__main__': main(sys.argv[1])
