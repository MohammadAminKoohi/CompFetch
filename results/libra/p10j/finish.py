#!/usr/bin/env python3
"""Strict sequential acceptance; resume journals, never overwrite old runs."""
import subprocess,sys
from pathlib import Path
p=Path(__file__).resolve().parent
jobs=[]
if not (p/'freeze.json').exists():jobs.append(('freeze','run.py',['freeze']))
jobs += [('pilots','run.py',['pilots']),('pilot-analysis','analyze.py',['pilots']),('evidence','evidence.py',[]),('evaluation','run.py',['evaluation']),('evaluation-analysis','analyze.py',['evaluation']),('regressions','validate.py',['all']),('replay','validate.py',['replay']),('original-controls','control.py',[])]
enabled=len(sys.argv)==1
for name,script,args in jobs:
 if not enabled:
  if name!=sys.argv[1]:continue
  enabled=True
 print('START',name,flush=True)
 with (p/('final-'+name+'.log')).open('a') as f:r=subprocess.run([sys.executable,str(p/script),*args],stdout=f,stderr=subprocess.STDOUT)
 print('END',name,r.returncode,flush=True)
 if r.returncode:sys.exit(r.returncode)
