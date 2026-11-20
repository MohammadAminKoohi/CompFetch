#!/usr/bin/env python3
"""Read-only final gates and compact intended Git inventory; never stage bulk."""
import hashlib,json,subprocess
from pathlib import Path
from run import OUT,ROOT,load,write,check_seal,b

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
 seal=check_seal();assert subprocess.check_output(['git','branch','--show-current'],cwd=ROOT,text=True).strip()=='LIBRA'
 assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()=='d8440991fc5d0d891fcf375c24b39dfed86c0fc1'
 assert not subprocess.check_output(['git','diff','--name-only','--','mgpusim/research/libra'],cwd=ROOT,text=True).strip()
 counts={}
 for stage,n in [('small',4),('pilots',8),('evaluation',40),('control',6)]:
  cmds=load(OUT/stage/'commands.json');assert len(cmds)==n
  assert load(OUT/stage/'PASS.json')['binary_sha256']==seal
  for c in cmds:
   p=OUT/stage/c['name'];assert c['exit_code']==0 and c['binary_sha256']==seal and not (p/'INCOMPLETE').exists()
   r=load(p/'run.json');assert r['correct'] and r['complete'] and not r['unfinished_cu_requests']
   assert not load(p/'config.json')['legacy_migration']
  counts[stage]=n
 tests=load(OUT/'validation-all/commands.json');assert len(tests)==len(load(OUT/'validation-plan.json'))
 assert all(x['exit_code']==x['expected_exit'] for x in tests)
 for stage in ('validation-replay','validation-control-replay'):
  for name,r in load(OUT/stage/'PASS.json').items():assert r['pass'] and all(r['checks'].values())
 assert load(OUT/'validation-timing/command.json')['exit_code']==0
 # Historical data files must match the reviewed, committed P10H inventory.
 previous=load(OUT.parent/'p10h/review.json')
 old_hashes=previous['intended_files']
 if isinstance(old_hashes,list):old_hashes={x['path']:x['sha256'] for x in old_hashes}
 checked=0
 for path,h in old_hashes.items():
  if path.startswith('results/libra/p10h/'):
   if isinstance(h,dict):h=h['sha256']
   assert sha(ROOT/path)==h,path;checked+=1
 write(OUT/'final-audit.json',dict(classification='PASS: safe opt-in DMA deduplication and genuine four-GPU evaluation; no speedup',binary_sha256=seal,completed_runs=counts,regression_jobs=len(tests),historical_compact_hashes_preserved=checked,algorithm_source_unchanged=True,expected_blocked=[x['name'] for x in tests if x['expected_exit']!=0],source_seal_valid=True))
 source=load(OUT/'changed-source-inventory.json');assert all(sha(ROOT/p)==h for p,h in source.items())
 names=['run.py','analyze.py','causal.py','control.py','validate.py','finish.py','complete-validation.py','report.py','final_audit.py','plot.py','dma_wait_test.go','dma_timing_test.go','payload.go',
  'freeze.json','plan.json','contract.json','application-identities.json','changed-source-inventory.json','findings.json','causal-estimates.json','payload.json','physical-bytes.json','workload-memory.json','dma-native-timing.json','measurements.json','final-audit.json','validation-plan.json','plot-requirements.txt','application-times.svg','ordinary-flushes.svg',
  'dirty-before.log','hot-free-before.log','hot-free-final.log','accepted-focused-race.log','live-DMA-final.log','plot.log','control-analysis-final.log','checkpoint/checkpoint.json','checkpoint/paired-race.log','checkpoint/native.log',
  'evaluation-analysis/timings.json','control-analysis/measurements.json','control-analysis/PASS.json','validation-all/commands.json','validation-replay/commands.json','validation-replay/PASS.json','validation-control-replay/commands.json','validation-control-replay/PASS.json','validation-timing/command.json','validation-timing/native-timing.log']
 for stage in ('small','pilots','evaluation','control'):names.extend([stage+'/commands.json',stage+'/PASS.json'])
 names.extend(str(x.relative_to(OUT)) for x in (OUT/'validation-all').glob('*.log'))
 names.extend(str(x.relative_to(OUT)) for x in (OUT/'control-analysis').glob('*-native-ledger.json'))
 names.extend(str(x.relative_to(OUT)) for d in ('validation-replay','validation-control-replay') for x in (OUT/d).glob('*.log'))
 files=set(source)|{'docs/libra/10I-runtime-overhead-and-workload.md','docs/libra/STATUS.md'}
 files.update(str((OUT/n).relative_to(ROOT)) for n in names)
 inventory={p:sha(ROOT/p) for p in sorted(files)}
 write(OUT/'review.json',dict(classification='PASS, negative performance outcome retained',checkpoint='d8440991fc5d0d891fcf375c24b39dfed86c0fc1',binary_sha256=seal,files=inventory,total_bytes=sum((ROOT/p).stat().st_size for p in files),source_test_files=len(source),excluded=['all detailed captures','all bulk run/trace/request/pipeline records','all development/superseded datasets','binaries','PNG previews','caches','unrelated RAW_EVIDENCE deletion and other user files'],commit='P10H checkpoint committed; P10I inventory prepared for review, not staged'))
 print('PASS',len(files),'intended files',sum((ROOT/p).stat().st_size for p in files),'bytes',counts)
if __name__=='__main__':main()
