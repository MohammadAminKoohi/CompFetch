#!/usr/bin/env python3
"""Final sequential read-only analysis journal; no benchmark launch."""
import hashlib,json,os,subprocess,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;done=[]
for name in ('audit','crosscheck','synthesize','monitor-patterns','plot'):
 argv=['/tmp/libra-p10h-plot-venv/bin/python' if name=='plot' else 'python3',str(OUT/(name+'.py'))];t=time.monotonic()
 with (OUT/(name+'-accepted.log')).open('w') as f:r=subprocess.run(argv,cwd=ROOT,env=dict(os.environ,MPLCONFIGDIR='/tmp/libra-p10l-mpl'),stdout=f,stderr=subprocess.STDOUT)
 done.append(dict(name=name,argv=argv,cwd=str(ROOT),script_sha256=hashlib.sha256((OUT/(name+'.py')).read_bytes()).hexdigest(),exit_code=r.returncode,wall_seconds=round(time.monotonic()-t,3),new_performance_processes=0));(OUT/'analysis-commands.json').write_text(json.dumps(done,indent=2)+'\n');print(name,r.returncode,flush=True);assert r.returncode==0,name
