#!/usr/bin/env python3
import subprocess,sys,time
from run import ENV,OUT,MODULE,load,write,check_seal

def main(stage):
 check_seal();directory=OUT/('validation-'+stage);directory.mkdir(exist_ok=True)
 jobs=load(OUT/'validation-plan.json')
 if stage=='replay':
  names=['1-legacy-global','1-ordered-global','1-ordered-early']
  jobs=[dict(name=n,argv=['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(OUT/'pilots'/n),'0','ppc',str(directory/n)],cwd=str(MODULE),expected_exit=0) for n in names]
 elif stage=='control-replay':
  names=['1-ordered-global','1-ordered-early']
  jobs=[dict(name=n,argv=['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(OUT/'control'/n),'0','ppc',str(directory/n)],cwd=str(MODULE),expected_exit=0) for n in names]
 elif stage!='all':raise ValueError(stage)
 journal=directory/'commands.json';done=load(journal) if journal.exists() else []
 for job in jobs:
  prev=next((x for x in done if x['name']==job['name']),None)
  if prev:assert prev['argv']==job['argv'] and prev['exit_code']==job['expected_exit'];continue
  start=time.monotonic()
  with (directory/(job['name']+'.log')).open('w') as log:r=subprocess.run(job['argv'],cwd=job['cwd'],env=ENV,stdout=log,stderr=subprocess.STDOUT)
  result=dict(job,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3));done.append(result);write(journal,done)
  print(job['name'],r.returncode,flush=True);assert r.returncode==job['expected_exit'],job['name']
 if 'replay' in stage:
  checks={}
  for n in names:
   r=load(directory/n/'report.json');assert r['pass'] and all(r['checks'].values());checks[n]=dict(pass_=r['pass'],checks=r['checks'],audit_sha256=r['audit_sha256']);checks[n]['pass']=checks[n].pop('pass_')
  write(directory/'PASS.json',checks)
 check_seal()
if __name__=='__main__':main(sys.argv[1])
