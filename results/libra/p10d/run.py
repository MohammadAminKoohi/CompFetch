#!/usr/bin/env python3
"""Frozen unified Transpose experiments; original inputs, sequential processes."""
import collections,gzip,hashlib,json,os,subprocess,sys,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10d';B=Path('/tmp/libra-p10d-final')
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
MODES=['off','visibility','count-shadow','count-pte','count-migrate','count-combined']
def write(p,v):p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(v,indent=2,sort_keys=True)+'\n')
def load(p):return json.loads(p.read_text())
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def check(d,baseline=None):
 r,c=load(d/'run.json'),load(d/'config.json')
 assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
 assert c['transpose_distributed_unified']
 assert c['gpu_ids']==[1,2,3,4] and c['unified_input'] and c['gpu_quota_bytes']==0 and c['pcie_link_cycles']==0 and c['page_bytes']==4096
 assert all(r['per_gpu_work'][str(g)]['kernels']==1 and r['per_gpu_work'][str(g)]['verified_output_values']==c['transpose_width']**2//4 for g in range(1,5))
 qs={}
 with gzip.open(d/'requests.jsonl.gz','rt') as f:
  for l in f:
   x=json.loads(l);qs[x['ID']]=x
 sig=collections.Counter();completed=0
 for id,x in qs.items():
  if x['ReplayedAs']:
   assert x['Completions']==0 and qs[x['ReplayedAs']]['Replaces']==id;continue
  assert x['Completions']==1,(id,x)
  completed+=1
  if x['Path']=='vector':sig[(x['GPU'],x['VA'],x['Bytes'],x['Write'])]+=1
 assert completed==r['cu_completed_logical_requests']
 sig_hash=hashlib.sha256(json.dumps(sorted(sig.items())).encode()).hexdigest()
 owners=collections.Counter(x['Page']['DeviceID'] for x in c['initial_mappings'] if x['Page']['Unified'])
 assert owners=={g:c['transpose_width']**2*4//4096//2 for g in range(1,5)},owners
 assert all(x['Binding']['Version']==1 and x['Page']['Unified'] for x in c['initial_mappings'] if x['Page']['VAddr']<=2*c['transpose_width']**2*4)
 ident=(c['initial_mappings'],r['output_sha256'],sig_hash)
 if baseline is not None:assert ident==baseline,'placement/output/useful vector demand mismatch'
 if c['mode'] in ['count-combined','count-pte']:
  assert r['ppc']['Waiting']==0 and r['ppc']['Pending']==0
  assert r['executor']['WaitingRetained']==r['executor']['Resumed']+r['executor']['RetiredWaiters']
 if c['active'] and c['mode'] in ['count-migrate','count-combined']:
  assert c['migration_lifecycle'] and c['physical_quiescence'] and not c['legacy_migration']
 for x in r.get('migration_history',[]) or []:
  if x['Stage']=='complete':assert x['Bytes']==4096 and x['SourceRetired'] and x['SourceReleased'] and not x['Committed']['IsPinned']
 write(d/'verified.json',dict(correct=True,all_four_useful=True,exactly_once=True,logical_completions=completed,vector_signature_sha256=sig_hash,output_sha256=r['output_sha256'],complete_ns=r['total_end_to_end_ns']))
 return ident
def main():
 phase=sys.argv[1];assert phase in ['freeze','pilots','evaluation']
 if phase=='freeze':
  reviewed=load(O/'final-production-scope.json')
  assert all(sha(R/p)==h for p,h in reviewed.items()),'production changed after review; rerun affected gates before freezing'
  subprocess.run(['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance'],cwd=R/'mgpusim',env=E,check=True)
  sources={str(p.relative_to(R)):sha(p) for mod in ['akita','mgpusim'] for p in sorted((R/mod).rglob('*.go'))}
  write(O/'source-freeze.json',dict(checkpoint=subprocess.check_output(['git','rev-parse','HEAD'],cwd=R,text=True).strip(),sources=sources,binary_sha256=sha(B)));return
 frozen=load(O/'source-freeze.json');assert sha(B)==frozen['binary_sha256']
 width=512
 jobs=[(rep,mode) for rep in range(1,6 if phase in ['evaluation','larger-evaluation'] else 2) for mode in MODES]
 out=O/phase;out.mkdir(exist_ok=True)
 seal=out/'build.json'
 if seal.exists():
  assert load(seal)['binary_sha256']==frozen['binary_sha256'],'cannot reuse results from another executable'
  assert load(seal)['source_freeze_sha256']==sha(O/'source-freeze.json'),'cannot reuse another source freeze'
 else:
  assert not (out/'commands.json').exists(),'unsealed existing results: use a fresh output directory'
  write(seal,dict(binary_sha256=frozen['binary_sha256'],source_freeze_sha256=sha(O/'source-freeze.json')))
 commands=load(out/'commands.json') if (out/'commands.json').exists() else [];baseline=None
 for rep,mode in jobs:
  if phase in ['evaluation','larger-evaluation']:assert (O/'pilots'/f'{width}-1-{mode}'/'verified.json').exists()
  d=out/f'{width}-{rep}-{mode}'
  full=rep==1
  cmd=[str(B),'-num-gpus','4','-transpose-width',str(width),'-unified','-transpose-distributed-unified','-epoch-visibility','-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),'-capture='+str(full).lower(),'-causal-audit=true','-out',str(d)]
  existing=next((x for x in commands if x['rep']==rep and x['mode']==mode),None)
  if existing is not None:
   assert existing['argv']==cmd and existing['exit_code']==0
   baseline=check(d,baseline);print('validated existing',phase,width,rep,mode,flush=True);continue
  start=time.monotonic()
  with (out/f'{width}-{rep}-{mode}.log').open('w') as f:p=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,timeout=1800)
  commands.append(dict(argv=cmd,cwd=str(R/'mgpusim'),width=width,rep=rep,mode=mode,exit_code=p.returncode,wall_seconds=time.monotonic()-start));write(out/'commands.json',commands)
  print(phase,width,rep,mode,p.returncode,round(time.monotonic()-start,2),flush=True)
  if p.returncode:raise SystemExit('incomplete run: preserve before continuing')
  baseline=check(d,baseline)
  assert all(sha(R/p)==v for p,v in frozen['sources'].items()),'source changed after freeze'
 write(out/'PASS.json',dict(runs=len(jobs),matched=True,correct=True,width=width))
if __name__=='__main__':main()
