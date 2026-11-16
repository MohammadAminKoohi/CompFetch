#!/usr/bin/env python3
"""Fixed original-ISA experiment; sequential processes, one source/executable seal."""
import collections,gzip,hashlib,json,os,subprocess,sys,time,types
from pathlib import Path
OUT=Path(__file__).resolve().parent;ROOT=OUT.parents[2];MODULE=ROOT/'mgpusim';BINARY=Path('/tmp/libra-p10n-final2')
ENV=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def load(p):return json.loads(p.read_text())
def write(p,v):p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(v,indent=2,sort_keys=True)+'\n')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def rows(p):
 with gzip.open(p,'rt') as f:
  for line in f:yield json.loads(line)
def logical(p):
 q={x['ID']:x for x in rows(p/'requests.jsonl.gz')};out=[]
 for x in q.values():
  if x['ReplayedAs']:assert x['Completions']==0;continue
  assert x['Completions']==1
  root=x;seen=set()
  while root['Replaces']:
   assert root['ID'] not in seen;seen.add(root['ID']);root=q[root['Replaces']]
  out.append(dict(x,OriginalID=root['ID'],OriginalStartNS=round(root['StartNS'])))
 return out
b=types.SimpleNamespace(logical=logical,ENV=ENV)
def freeze():
 assert not (OUT/'freeze.json').exists()
 argv=['go','build','-mod=readonly','-o',str(BINARY),'./samples/libra-performance'];subprocess.run(argv,cwd=MODULE,env=ENV,check=True)
 sources={str(p.relative_to(ROOT)):sha(p) for mod in ('akita','mgpusim') for p in [*(ROOT/mod).rglob('*.go'),ROOT/mod/'go.mod',ROOT/mod/'go.sum']}
 write(OUT/'freeze.json',dict(checkpoint=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),binary_sha256=sha(BINARY),sources=sources,plan_sha256=sha(OUT/'plan.json'),build=dict(argv=argv,cwd=str(MODULE),exit_code=0),environment={k:ENV[k] for k in ('GOCACHE','GOTOOLCHAIN','GOMAXPROCS')}))
def check_seal():
 s=load(OUT/'freeze.json');assert all(sha(ROOT/x['path'])==x['sha256'] for x in load(OUT/'runtime-assets.json')['files']);assert sha(BINARY)==s['binary_sha256'] and sha(OUT/'plan.json')==s['plan_sha256'];assert all(sha(ROOT/p)==h for p,h in s['sources'].items()),'frozen source changed';return s['binary_sha256']
def validate(p):
 r,c=load(p/'run.json'),load(p/'config.json');assert r['correct'] and r['complete'] and not r['unfinished_cu_requests'] and r['synthetic_triggers']==0
 assert r['fir_bank_branches']==2 and c['taps']==16 and r['verified_shared_floats']==196608 and len(r['metrics']['Kernels'])==12
 assert not c['dma_ordering'] and not c['legacy_migration'] and c['gpu_ids']==[1,2,3,4]
 assert c['gpu_quota_bytes']==c['pcie_link_cycles']==c['maintenance_period_ns']==0 and (c['remote_cost_ns'],c['migration_cost_ns'],c['page_bytes'])==(370,4648,4096)
 if c['active']:assert c['physical_quiescence'] and c['migration_lifecycle'] and not r['ppc']['Pending'] and not r['ppc']['Waiting']
 q=logical(p);assert len(q)==r['cu_completed_logical_requests'];vec=collections.Counter((x['GPU'],x['VA'],x['Bytes'],x['Write']) for x in q if x['Path']=='vector');assert {x[0] for x in vec}=={1,2,3,4}
 initial=c['initial_mappings'];assert len({x['Page']['PAddr'] for x in initial})==len(initial)
 assert collections.Counter(x['Page']['DeviceID'] for x in initial if x['Page']['Unified'])=={g:16 for g in (1,2,3,4)}
 assert all(x['Binding']['Allocation']>0 and x['Binding']['Version']==1 for x in initial)
 signature=dict(vectors=hashlib.sha256(json.dumps(sorted(vec.items())).encode()).hexdigest(),initial=hashlib.sha256(json.dumps(initial,sort_keys=True).encode()).hexdigest(),output=r['output_sha256'],work=r['per_gpu_work'])
 write(p/'verified.json',dict(signature=signature,logical_requests=len(q),complete_ns=r['total_end_to_end_ns']));return signature
CASES=[('r9-visibility','visibility',False,False,False,False),('r9-tier1-selective','count-combined',False,True,False,False),('r9-gpu-selective','count-combined',False,True,False,True),('uncacheable-visibility','visibility',False,False,True,False),('uncacheable-tier1-selective','count-combined',False,True,True,False),('uncacheable-gpu-selective','count-combined',False,True,True,True)]
def main(stage):
 if stage=='freeze':freeze();return
 seal=check_seal();assert stage in ('pilots','evaluation')
 if stage=='evaluation':assert load(OUT/'pilots/PASS.json')['binary_sha256']==seal
 folder=OUT/stage;folder.mkdir(exist_ok=True);journal=folder/'commands.json';done=load(journal) if journal.exists() else [];signature=None
 for rep in range(1,6 if stage=='evaluation' else 2):
  for label,mode,early,selective,uncacheable,gpu in CASES:
   name=f'{rep}-{label}';p=folder/name
   argv=[str(BINARY),'-num-gpus','4','-fir-bank','2','-unified','-epoch-visibility','-length','16384','-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),'-early-restart='+str(early).lower(),'-page-selective='+str(selective).lower(),'-libra-remote-uncacheable='+str(uncacheable).lower(),'-gpu-page-counters='+str(gpu).lower(),'-capture='+str(stage=='pilots' and mode.startswith('count-')).lower(),'-causal-audit','-memory-profile','-out',str(p)]
   old=next((x for x in done if x['name']==name),None)
   if old:assert old['argv']==argv and old['binary_sha256']==seal and old['exit_code']==0
   else:
    assert not p.exists(),'preserve incomplete '+str(p);start=time.monotonic()
    with (folder/(name+'.log')).open('w') as f:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=f,stderr=subprocess.STDOUT)
    done.append(dict(name=name,case=label,repetition=rep,argv=argv,cwd=str(MODULE),binary_sha256=seal,exit_code=r.returncode,wall_seconds=round(time.monotonic()-start,3)));write(journal,done);print(name,r.returncode,done[-1]['wall_seconds'],flush=True);assert r.returncode==0,name
   s=validate(p)
   assert load(p/'config.json')['remote_uncacheable']==uncacheable
   assert load(p/'config.json')['gpu_page_counters']==gpu
   if signature is None:signature=s
   assert s==signature,'work/placement/output mismatch '+name
   check_seal()
 write(folder/'PASS.json',dict(binary_sha256=seal,runs=len(done),matched=True))
if __name__=='__main__':main(sys.argv[1])
