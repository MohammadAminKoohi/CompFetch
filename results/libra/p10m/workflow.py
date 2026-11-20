#!/usr/bin/env python3
"""Sequential accepted pipeline; every stage is fail-closed and journaled."""
import json,subprocess,time
from pathlib import Path
from run import OUT,ROOT,ENV,load,write,check_seal
assert load(OUT/'pilots/PASS.json')['matched']
steps=[('pilot-scoring','score.py','pilots'),('evaluation','run.py','evaluation'),('evaluation-scoring','score.py','evaluation'),('original-controls','control.py'),('full-validation','validate.py')]
done=load(OUT/'workflow.json') if (OUT/'workflow.json').exists() else []
for name,script,*args in steps:
 if any(x['name']==name and x['exit_code']==0 for x in done):continue
 check_seal();argv=['python3',str(OUT/script),*args];t=time.monotonic()
 with (OUT/(name+'.log')).open('w') as log:r=subprocess.run(argv,cwd=ROOT,env=ENV,stdout=log,stderr=subprocess.STDOUT)
 done.append(dict(name=name,argv=argv,exit_code=r.returncode,wall_seconds=round(time.monotonic()-t,3)));write(OUT/'workflow.json',done)
 print(name,r.returncode,flush=True);assert r.returncode==0,name
 check_seal()
