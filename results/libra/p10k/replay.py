#!/usr/bin/env python3
"""Exact established live/offline audit and complete counter/MMAT/PPC state."""
import subprocess,time
from run import OUT,MODULE,ENV,load,write,check_seal
seal=check_seal();folder=OUT/'replay';folder.mkdir(exist_ok=True);journal=folder/'commands.json';done=load(journal) if journal.exists() else []
checks={}
for name in ('1-global','1-early','1-selective'):
 p=folder/name;argv=['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(OUT/'pilots'/name),'0','ppc',str(p)]
 previous=next((x for x in done if x['name']==name),None)
 if previous:assert previous['argv']==argv and previous['exit_code']==0
 else:
  assert not p.exists(),'preserve failed replay '+str(p);start=time.monotonic()
  with (folder/(name+'.log')).open('w') as f:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=f,stderr=subprocess.STDOUT)
  done.append(dict(name=name,argv=argv,cwd=str(MODULE),exit_code=r.returncode,binary_sha256=seal,wall_seconds=round(time.monotonic()-start,3)));write(journal,done);print(name,r.returncode,done[-1]['wall_seconds'],flush=True);assert r.returncode==0
 q=load(p/'report.json');assert q['pass'] and all(q['checks'].values());checks[name]=q
write(folder/'PASS.json',checks);check_seal()
