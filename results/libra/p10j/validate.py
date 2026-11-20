#!/usr/bin/env python3
"""Sequential existing regression gate, explicit expected blocked capabilities."""
import subprocess,sys,time
from run import OUT,ROOT,MODULE,ENV,load,write,check_seal

def main(stage):
 check_seal();dest=OUT/('validation-'+stage);dest.mkdir(exist_ok=True)
 if stage=='all':
  jobs=load(OUT.parent/'p10i/validation-plan.json')
  jobs=[dict(x) for x in jobs]
  jobs.insert(0,dict(name='virtual-parent-drain-race',argv=['go','test','-mod=readonly','-race','-count=3','-run','^TestP10JVirtual','./samples/runner'],cwd=str(MODULE),expected_exit=0))
  jobs.insert(0,dict(name='action-ledger-limit',argv=['go','test','-mod=readonly','-race','-count=5','-run','^TestP10AActionLedgerCapacity$','./mem/vm/mmu'],cwd=str(ROOT/'akita'),expected_exit=0))
  jobs.insert(0,dict(name='writearound-discard-package-race',argv=['go','test','-mod=readonly','-race','-count=1','./mem/cache/writearound'],cwd=str(ROOT/'akita'),expected_exit=0))
  jobs.insert(1,dict(name='bank-contract-race',argv=['go','test','-mod=readonly','-race','-count=3','-run','^TestP10JFilterBankContract$','./samples/libra-performance'],cwd=str(MODULE),expected_exit=0))
  jobs.insert(2,dict(name='bank-native-CPU',argv=['go','test','-mod=readonly','-count=1','-v','-timeout=5m','-run','^TestP10JBankProgressDiagnostic$','./samples/libra-performance'],cwd=str(MODULE),expected_exit=0,env=dict(LIBRA_P10J_DIAGNOSTIC=str(dest/'bank-native-CPU'))))
 elif stage=='replay':
  jobs=[dict(name=n,argv=['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(OUT/'pilots'/n),'0','ppc',str(dest/n)],cwd=str(MODULE),expected_exit=0) for n in ('1-global','1-early')]
 else:raise ValueError(stage)
 journal=dest/'commands.json';done=load(journal) if journal.exists() else []
 for job in jobs:
  prev=next((x for x in done if x['name']==job['name']),None)
  if prev:assert prev['argv']==job['argv'] and prev['exit_code']==job['expected_exit'];continue
  start=time.monotonic()
  with (dest/(job['name']+'.log')).open('w') as log:r=subprocess.run(job['argv'],cwd=job['cwd'],env=dict(ENV,**job.get('env',{})),stdout=log,stderr=subprocess.STDOUT)
  done.append(dict(job,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3)));write(journal,done)
  print(job['name'],r.returncode,done[-1]['wall_seconds'],flush=True);assert r.returncode==job['expected_exit'],job['name']
 if stage=='replay':
  checks={}
  for n in ('1-global','1-early'):
   r=load(dest/n/'report.json');assert r['pass'] and all(r['checks'].values());checks[n]=r
  write(dest/'PASS.json',checks)
 check_seal()
if __name__=='__main__':main(sys.argv[1])
