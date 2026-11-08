#!/usr/bin/env python3
"""One predeclared four-GPU same-page FIR profile; sequential fixed trials."""
import hashlib,json,os,subprocess,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'results/libra/p09g/cohort'
ENV=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
 OUT.mkdir()
 binary=Path('/tmp/libra-p09g')
 build=['go','build','-mod=readonly','-o',str(binary),'./samples/libra-performance']
 with (OUT/'build.log').open('w') as f:subprocess.run(build,cwd=ROOT/'mgpusim',env=ENV,stdout=f,stderr=subprocess.STDOUT,check=True)
 sources={str(p.relative_to(ROOT)):sha(p) for module in ['akita','mgpusim'] for p in sorted((ROOT/module).rglob('*.go'))}
 write(OUT/'freeze.json',dict(head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),binary_sha256=sha(binary),go=sources,build=build))
 modes=['off','visibility','count-combined'];rows=[];identities={}
 # Rotate mode order without searching inputs or policy values. Include original
 # pair controls unchanged as separate single regression runs, not shared data.
 jobs=[('shared',m,t,4,True) for t in range(1,4) for m in modes[t-1:]+modes[:t-1]]
 jobs += [('pairs','count-combined',1,4,False),('two','count-combined',1,2,False)]
 write(OUT/'jobs.json',jobs)
 for profile,mode,trial,gpus,shared in jobs:
  name=f'{profile}-{mode}-{trial}';dest=OUT/name
  cmd=[str(binary),'-num-gpus',str(gpus),'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),'-capture='+str(trial==1).lower(),'-causal-audit='+str(trial==1).lower(),'-out',str(dest)]
  if shared:cmd.append('-shared-coordination')
  start=time.monotonic()
  with (OUT/(name+'.log')).open('w') as f:r=subprocess.run(cmd,cwd=ROOT/'mgpusim',env=ENV,stdout=f,stderr=subprocess.STDOUT,timeout=2400)
  write(OUT/(name+'-command.json'),dict(argv=cmd,cwd=str(ROOT/'mgpusim'),environment={k:ENV[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']},exit_code=r.returncode,wall_seconds=time.monotonic()-start))
  assert r.returncode==0,name
  r=json.loads((dest/'run.json').read_text());cfg=json.loads((dest/'config.json').read_text())
  assert r['correct'] and r['complete'] and r['synthetic_triggers']==0 and not r['unfinished_cu_requests']
  kernels=800 if shared else 288*(gpus//2)
  assert len(r['metrics']['Kernels'])==kernels and r['verified_shared_floats']==1024*kernels and r['cu_completed_logical_requests']==336*kernels
  assert {k['GPU'] for k in r['metrics']['Kernels']}==set(range(1,gpus+1))
  ident=(cfg['initial_mappings'],r['output_sha256']);identities.setdefault(profile,ident);assert identities[profile]==ident
  if trial==1:assert r['causal_audit']['complete']
  assert all(sha(ROOT/p)==h for p,h in sources.items()),'Go source changed during cohort'
  rows.append(dict(directory=name,profile=profile,mode=mode,trial=trial,total_ns=r['total_end_to_end_ns'],workload_ns=r['workload_end_ns'],initialization_ns=r['initialization_end_ns'],rdma_transactions=r['metrics']['RemoteRequests'],rdma_bytes=r['metrics']['RemoteBytes'],rdma_wire_bytes=r['metrics']['RDMAWireBytes'],copy_bytes=r['metrics']['CopyBytes'],copy_pulls=r['metrics']['CopyPulls'],executor=r.get('executor'),ppc=r.get('ppc'),per_gpu_work=r.get('per_gpu_work')))
  write(OUT/'measurements.json',rows)
  print(name,rows[-1]['total_ns'],rows[-1]['executor'],flush=True)
 write(OUT/'verified.json',dict(runs=len(rows),source_frozen=True,matched_placement_and_outputs=True))
if __name__=='__main__':main()
