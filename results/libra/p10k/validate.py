#!/usr/bin/env python3
"""Sequential existing regressions, explicit expected BLOCKED capabilities."""
import subprocess,sys,time
from run import OUT,ROOT,MODULE,ENV,load,write,check_seal

def main():
 check_seal();folder=OUT/'validation';folder.mkdir(exist_ok=True)
 old=load(OUT.parent/'p10i/validation-plan.json')
 names={'algorithms-race','cold-allocation-race','vm-cache-repair-race','CU-retry-race','replay-boundary','retire-repeat','recovery-blocked','AT-native-send-fence','routing-blocked','fir-2','fir-4','P10D-active-race','early-VM-cache-race','DMA-and-pair-race'}
 jobs=[x for x in old if x['name'] in names]
 jobs[:0]=[
 dict(name='selective-cache-VM-transport-race',argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-run','^TestP10K|^TestP10F|^TestP10G|^TestP9I|^TestP9J|^TestP10J','./sim','./mem/vm','./mem/vm/addresstranslator','./mem/vm/tlb','./mem/cache/writeback','./mem/cache/writearound','./mem/cache/writethrough','./mem/dram'],cwd=str(ROOT/'akita'),expected_exit=0),
 dict(name='selective-native-race',argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-timeout=15m','-v','-run','^TestP10K|^TestP9GOriginalPPCNonRequesterDestination/page-selective|^TestP9I|^TestP9J|^TestP10G|^TestP10F','./driver','./timing/cp','./timing/rdma','./timing/pagemigrationcontroller','./research/libra','./samples/runner'],cwd=str(MODULE),expected_exit=0)]
 journal=folder/'commands.json';done=load(journal) if journal.exists() else []
 for job in jobs:
  found=next((x for x in done if x['name']==job['name']),None)
  if found:assert found['argv']==job['argv'] and found['exit_code']==job['expected_exit'];continue
  start=time.monotonic()
  with (folder/(job['name']+'.log')).open('w') as log:r=subprocess.run(job['argv'],cwd=job['cwd'],env=dict(ENV,**job.get('env',{})),stdout=log,stderr=subprocess.STDOUT)
  rec=dict(job,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3));done.append(rec);write(journal,done);print(job['name'],r.returncode,rec['wall_seconds'],flush=True);assert r.returncode==job['expected_exit'],job['name']
 check_seal();write(folder/'PASS.json',dict(commands=len(done),expected_blocked=[x['name'] for x in done if x['expected_exit']==1],classification='ordinary and focused regressions pass; recovery/routing capability failures remain BLOCKED'))
if __name__=='__main__':main()
