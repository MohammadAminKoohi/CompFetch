#!/usr/bin/env python3
"""Sequential final genuine-ISA regressions and one fixed changing-demand profile."""
import os,json,hashlib,subprocess,time
from collections import Counter
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09j/workloads';O.mkdir(exist_ok=True);B=Path('/tmp/libra-p09j-final')
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def main():
 cmd=['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance']
 with (O/'build.log').open('w') as f:subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,check=True)
 sources={str(p.relative_to(R)):sha(p) for mod in ['akita','mgpusim'] for p in sorted((R/mod).rglob('*.go'))}
 write(O/'freeze.json',dict(head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=R,text=True).strip(),binary_sha256=sha(B),sources=sources,build=cmd))
 jobs=[('two',2,False,False,'count-combined'),('pairs',4,False,False,'count-combined'),('shared',4,True,False,'count-combined'),('changing',4,True,True,'count-combined'),('changing-shadow',4,True,True,'count-shadow')]
 write(O/'plan.json',dict(jobs=jobs,length=32768,default_capacity=True,default_network=True,counter_threshold=4,maintenance_ns=0,costs=[370,4648],purpose='functional regression; one trial, no speedup claim'))
 out=[];prior=None
 for name,gpus,coord,changing,mode in jobs:
  dest=O/name
  cmd=[str(B),'-num-gpus',str(gpus),'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',mode,'-counter-lookups=true','-restart-overlap=true','-capture=true','-causal-audit=true','-out',str(dest)]
  if coord:cmd+=['-shared-coordination']
  if changing:cmd+=['-changing-handoff']
  start=time.monotonic()
  with (O/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,timeout=3600)
  write(O/(name+'-command.json'),dict(argv=cmd,cwd=str(R/'mgpusim'),exit_code=p.returncode,wall_seconds=time.monotonic()-start));print(name,p.returncode,flush=True)
  assert p.returncode==0,name
  r=json.loads((dest/'run.json').read_text());c=json.loads((dest/'config.json').read_text());hist=r.get('migration_history') or []
  assert r['correct'] and r['complete'] and r['synthetic_triggers']==0 and not r['unfinished_cu_requests']
  assert c['gpu_quota_bytes']==0 and c['pcie_link_cycles']==0 and c['page_bytes']==4096 and not c['legacy_migration']
  if mode=='count-combined':assert c['migration_lifecycle'] and c['physical_quiescence']
  kernels=800 if coord else 288*gpus//2
  assert len(r['metrics']['Kernels'])==kernels and r['verified_shared_floats']==kernels*1024
  assert {x['GPU'] for x in r['metrics']['Kernels']}==set(range(1,gpus+1))
  current={(x['Page']['PID'],x['Page']['VAddr'],x['Binding']['Allocation']):(x['Page']['DeviceID'],x['Page']['PAddr'],x['Binding']['Version']) for x in c['initial_mappings']}
  successful=[];pages=Counter();expected={int(k):v for k,v in r['initial_native_available_pages'].items()}
  for s in hist:
   if s['Stage']!='complete':continue
   t=s['Token'];key=(t['PID'],t['VAddr'],t['Allocation']);owner,pa,version=current[key]
   assert (t['SourceGPU'],t['SourcePA'],t['Mapping'])==(owner,pa,version)
   assert s['SourceRetired'] and s['SourceReleased'] and not s['SourceRetained'] and not s['Committed']['IsPinned'] and s['Bytes']==4096
   tm=s['Times'];assert tm['copy_complete']<=tm['source_retired']<=tm['gpu_restarted']<=tm['committed']<=tm['source_released']<=tm['complete']
   current[key]=(t['DestinationGPU'],s['Committed']['PAddr'],version+1);pages[key]+=1;expected[owner]+=1;expected[t['DestinationGPU']]-=1;successful.append(s)
  assert r['metrics']['CopyBytes']==4096*len(successful) and r['metrics']['CopyPulls']==64*len(successful)
  assert {int(k):v for k,v in r['dram_capacity']['final_available_pages'].items()}==expected
  assert r['dram_capacity']['source_frames_reclaimed_count']==len(successful)
  assert r['causal_audit']['complete']
  if changing:
   ident=(c['initial_mappings'],r['output_sha256'],r['verified_shared_floats'])
   if prior is None:prior=ident
   else:assert prior==ident,'changing controls differ in work or initial placement'
  out.append(dict(name=name,total_ns=r['total_end_to_end_ns'],kernels=kernels,verified_floats=r['verified_shared_floats'],logical_requests=r['cu_completed_logical_requests'],migrations=len(successful),source_releases=len(successful),repeated_moves=sum(n-1 for n in pages.values()),pages_moved=len(pages),copy_bytes=r['metrics']['CopyBytes'],remote_requests=r['metrics']['RemoteRequests'],PPC=r.get('ppc'),executor=r.get('executor'),stream=r.get('stream'),per_gpu_work=r.get('per_gpu_work'),final_capacity=expected))
  write(O/'summary.json',out)
  assert all(sha(R/p)==h for p,h in sources.items()),'source changed during capture'
 write(O/'verification.json',dict(runs=len(out),correct=True,source_frozen=True,native_capacity_conserved=True,no_synthetic_evidence=True,changing_shadow_work_matched=True))
if __name__=='__main__':main()
