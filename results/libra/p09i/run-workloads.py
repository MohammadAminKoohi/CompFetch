#!/usr/bin/env python3
"""Unchanged real kernels; only default-OFF P9I synchronization varies."""
import hashlib,json,os,subprocess,time,gzip
from collections import Counter
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09i/workloads';B=Path('/tmp/libra-p09i')
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def write(p,v):p.write_text(json.dumps(v,indent=2,sort_keys=True)+'\n')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
 O.mkdir(parents=True,exist_ok=True); build=['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance']
 with (O/'build.log').open('w') as f:subprocess.run(build,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,check=True)
 sources={str(p.relative_to(R)):sha(p) for mod in ['akita','mgpusim'] for p in sorted((R/mod).rglob('*.go'))}
 write(O/'freeze.json',dict(head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=R,text=True).strip(),binary_sha256=sha(B),sources=sources,build=build))
 # Native regression, not a performance search. Same inputs/placement, all real
 # observations; no proxy triggers/counts. Full capture for one corrected stream.
 jobs=[('two-on',2,False,True,True),('pairs-on',4,False,True,True),('shared-on',4,True,True,True),('two-off',2,False,False,True),('pairs-off',4,False,False,True),('shared-off',4,True,False,True)]
 write(O/'plan.json',dict(length=32768,jobs=jobs,purpose='data/synchronization regression, no speedup claim',costs_unchanged=True))
 rows=[];ident={}
 for name,gpus,shared,on,capture in jobs:
  dest=O/name
  cmd=[str(B),'-num-gpus',str(gpus),'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode','count-combined','-counter-lookups=true','-restart-overlap=true','-physical-quiescence='+str(on).lower(),'-capture='+str(capture).lower(),'-causal-audit=true','-out',str(dest)]
  if shared:cmd+=['-shared-coordination']
  start=time.monotonic()
  with (O/(name+'.log')).open('w') as f:r=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,timeout=3600)
  write(O/(name+'-command.json'),dict(argv=cmd,cwd=str(R/'mgpusim'),exit_code=r.returncode,wall_seconds=time.monotonic()-start));print(name,r.returncode,flush=True)
  assert r.returncode==0,name
  run=json.loads((dest/'run.json').read_text());cfg=json.loads((dest/'config.json').read_text())
  assert run['correct'] and run['complete'] and not run['unfinished_cu_requests'] and run['synthetic_triggers']==0
  kernels=800 if shared else 288*(gpus//2)
  assert len(run['metrics']['Kernels'])==kernels and run['verified_shared_floats']==kernels*1024
  assert {k['GPU'] for k in run['metrics']['Kernels']}==set(range(1,gpus+1))
  # Instruction fetch populations can change after native pipeline replay.
  # Require exact useful vector/scalar population, request-chain completion and
  # per-GPU data-access signatures instead of assuming instruction fetch count.
  qs=[json.loads(line) for line in gzip.open(dest/'requests.jsonl.gz','rt')]
  done=[q for q in qs if q['Completions']==1];paths=Counter(q['Path'] for q in done)
  assert len(done)==run['cu_completed_logical_requests'] and all(not q.get('ReplayedAs') for q in done)
  assert paths['vector']==128*kernels and paths['scalar']==80*kernels,paths
  signatures=Counter((q['GPU'],q['Path'],q['VA'],q['Bytes']) for q in done if q['Path']!='instruction')
  key=(gpus,shared);identity=(cfg['initial_mappings'],run['output_sha256']);ident.setdefault(key,(identity,signatures));assert ident[key]==(identity,signatures)
  assert cfg['physical_quiescence']==on
  assert run['causal_audit']['complete']
  assert all(sha(R/p)==h for p,h in sources.items()),'source changed'
  rows.append(dict(completed_by_path=dict(paths),discarded_old_cu_receipts=run['metrics']['DiscardedCUResponses'],name=name,quiescence=on,total_ns=run['total_end_to_end_ns'],verified_floats=run['verified_shared_floats'],completed_logical_requests=run['cu_completed_logical_requests'],executor=run.get('executor'),ppc=run.get('ppc'),per_gpu_work=run.get('per_gpu_work'),metrics={k:v for k,v in run['metrics'].items() if k!='Kernels'}))
  write(O/'summary.json',rows)
 write(O/'verified.json',dict(runs=len(rows),outputs=True,matched_placement=True,sources_frozen=True))
if __name__=='__main__':main()
