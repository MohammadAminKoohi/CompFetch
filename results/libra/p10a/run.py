#!/usr/bin/env python3
"""Frozen real applications; sequential processes, identical per-mode work."""
import hashlib, json, os, subprocess, sys, time, gzip
from collections import Counter
from pathlib import Path

R=Path(__file__).resolve().parents[3];O=Path(os.environ.get('LIBRA_P10A_RESULTS',str(R/'results/libra/p10a')));O.mkdir(parents=True,exist_ok=True);B=Path('/tmp/libra-p10a')
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
MODES=['off','visibility','count-shadow','count-pte','count-migrate','count-combined']
PROFILES={'fir-original':('-length',1024,4096),'transpose-original':('-transpose-width',256,512),'convolution-original':('-convolution-width',62,126)}
def load(p):return json.loads(p.read_text())
def write(p,v):p.write_text(json.dumps(v,indent=2,sort_keys=True)+'\n')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def check(dest,baseline):
 r,c=load(dest/'run.json'),load(dest/'config.json')
 assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
 assert c['gpu_ids']==[1,2,3,4] and c['gpu_quota_bytes']==0 and c['pcie_link_cycles']==0 and c['page_bytes']==4096
 assert all(r['per_gpu_work'][str(g)]['kernels']>0 and r['per_gpu_work'][str(g)]['verified_output_values']>0 for g in range(1,5))
 q={}
 with gzip.open(dest/'requests.jsonl.gz','rt') as f:
  for line in f:
   x=json.loads(line);q[x['ID']]=x
 sig=Counter()
 for x in q.values():
  if x['ReplayedAs']:
   assert x['Completions']==0 and q[x['ReplayedAs']]['Replaces']==x['ID'];continue
  assert x['Completions']==1
  sig[(x['GPU'],x['Path'],x['VA'],x['Bytes'],x['Write'])]+=1
 assert sum(sig.values())==r['cu_completed_logical_requests']
 sig_hash=hashlib.sha256(json.dumps(sorted(sig.items())).encode()).hexdigest()
 identity=(c['initial_mappings'],r['output_sha256'],sig_hash)
 if baseline is not None:assert identity==baseline,'placement, output or useful logical work differs'
 if c['active'] and c['mode'] in ['count-combined','count-migrate']:assert c['migration_lifecycle'] and c['physical_quiescence'] and not c['legacy_migration']
 copies=[s for s in r.get('migration_history',[]) or [] if s['Stage']=='complete']
 if copies and c['active']:
  assert all(s['SourceReleased'] and s['SourceRetired'] and not s['Committed']['IsPinned'] and s['Bytes']==4096 for s in copies)
 if not c['unified_input']:assert not copies and r['metrics']['CopyBytes']==0
 write(dest/'verified.json',dict(correct=True,all_four_useful=True,exactly_once=True,logical_signature_sha256=sig_hash,logical_completions=sum(sig.values()),initial_mapping_sha256=hashlib.sha256(json.dumps(c['initial_mappings'],sort_keys=True).encode()).hexdigest(),output_sha256=r['output_sha256'],complete_ns=r['total_end_to_end_ns']))
 return identity
def main():
 phase=sys.argv[1];assert phase in ['freeze','pilots','large-pilots','evaluation','unified-pilot','shared-regression']
 out=O/phase;out.mkdir(exist_ok=True)
 if phase in ['freeze','pilots']:
  cmd=['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance']
  with (out/'build.log').open('w') as f:subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,check=True)
  sources={str(p.relative_to(R)):sha(p) for mod in ['akita','mgpusim'] for p in sorted((R/mod).rglob('*.go'))}
  write(O/'source-freeze.json',dict(head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=R,text=True).strip(),sources=sources,binary_sha256=sha(B),build=cmd))
 frozen=load(O/'source-freeze.json');assert sha(B)==frozen['binary_sha256']
 if phase=='freeze':return
 jobs=[]
 if phase in ['pilots','large-pilots','evaluation']:
  for name,(flag,small,large) in PROFILES.items():
   for rep in range(1,2 if phase=='pilots' else 6):
    if phase=='large-pilots' and rep>1:break
    for mode in MODES:jobs.append((name,rep,mode,[flag,str(small if phase=='pilots' else large)]))
 elif phase=='unified-pilot':
  for mode in ['off','visibility','count-combined']:jobs.append(('transpose-unified',1,mode,['-transpose-width','256','-unified','-epoch-visibility']))
 else:jobs=[('original-shared-pairs',1,'count-combined',['-shared-handoff','-length','32768','-unified','-epoch-visibility'])]
 rows=[];identities={}
 for name,rep,mode,args in jobs:
  if phase=='evaluation':assert (O/'pilots'/f'{name}-1-{mode}'/'verified.json').exists()
  if name=='fir-original':args=args+['-fir-partitioned']
  key=f'{name}-{rep}-{mode}';dest=out/key
  full=phase!='evaluation' or rep==1
  cmd=[str(B),'-num-gpus','4',*args,'-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),'-capture='+str(full).lower(),'-causal-audit=true','-out',str(dest)]
  start=time.monotonic()
  with (out/(key+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,timeout=1800)
  row=dict(profile=name,rep=rep,mode=mode,argv=cmd,cwd=str(R/'mgpusim'),exit_code=p.returncode,wall_seconds=time.monotonic()-start)
  rows.append(row);write(out/'commands.json',rows);print(key,p.returncode,round(row['wall_seconds'],2),flush=True)
  if p.returncode:
   if phase=='unified-pilot':write(out/'BLOCKED.json',row);return
   raise SystemExit('invalid workload; preserve log and repair before evaluation')
  identities[name]=check(dest,identities.get(name))
  assert all(sha(R/p)==digest for p,digest in frozen['sources'].items()),'source changed during frozen workload cohort'
 write(out/'PASS.json',dict(runs=len(rows),correct=True,all_modes_work_matched=True,source_frozen=True))
if __name__=='__main__':main()
