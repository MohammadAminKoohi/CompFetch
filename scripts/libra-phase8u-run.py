#!/usr/bin/env python3
"""Fixed P8U2x2 native shared-kernel study. No policy/input parameter search."""
import argparse,concurrent.futures,hashlib,json,os,subprocess,time
from pathlib import Path
root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--out',required=True);p.add_argument('--workers',type=int,default=2);opt=p.parse_args()
assert 1<=opt.workers<=3
out=Path(opt.out).resolve();out.mkdir(exist_ok=False)
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
binary='/tmp/libra-p08u-'+out.name
build=['go','build','-mod=readonly','-o',binary,'./samples/libra-performance']
with (out/'build.log').open('w') as f:r=subprocess.run(build,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
assert r.returncode==0
digest=hashlib.sha256(Path(binary).read_bytes()).hexdigest()
freeze={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for m in ['akita','mgpusim'] for p in (root/m).rglob('*.go')}
(out/'source-freeze.json').write_text(json.dumps(dict(binary_sha256=digest,files=freeze,environment={k:env[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']},build=build),indent=2)+'\n')
profiles=[('4g-default',0,0),('32m-default',33554432,0),('4g-reduced',0,4),('32m-reduced',33554432,4)]
modes=['off','visibility','count-shadow','count-pte','count-migrate','count-combined'];jobs=[]
for trial in range(1,4):
 for profile,quota,cycles in profiles:
  for mode in modes[trial-1:]+modes[:trial-1]:jobs.append((profile,quota,cycles,mode,trial,False))
for trial in range(1,6):
 for mode in modes:
  if trial<=3 or mode in ['visibility','count-pte','count-combined']:jobs.append(('4g-default',0,0,mode,trial,True))
(out/'predeclared-jobs.json').write_text(json.dumps(jobs,indent=2)+'\n')
def one(job):
 profile,quota,cycles,mode,trial,negative=job;workload='owner-continues' if negative else 'handoff';label=f'{workload}-{profile}-{mode}-{trial}';dest=out/label
 assert hashlib.sha256(Path(binary).read_bytes()).hexdigest()==digest
 cmd=[binary,'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',mode,'-gpu-quota-bytes',str(quota),'-link-cycles',str(cycles),'-capture='+str(trial==1).lower(),'-out',str(dest)]
 if negative:cmd+=['-owner-continues']
 start=time.monotonic()
 with (out/(label+'.log')).open('w') as f:r=subprocess.run(cmd,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
 command=dict(label=label,argv=cmd,cwd=str(root/'mgpusim'),exit_code=r.returncode,wall_seconds=time.monotonic()-start)
 if r.returncode:return command,None
 run=json.load(open(dest/'run.json'));cfg=json.load(open(dest/'config.json'))
 assert run['correct'] and run['complete'] and run['synthetic_triggers']==0 and run['cu_replayed_attempts']==0
 kernels=544 if negative else 288
 assert len(run['metrics']['Kernels'])==kernels and run['verified_shared_floats']==kernels*1024 and run['cu_completed_logical_requests']==run['cu_requests']==kernels*336
 identity=(cfg['initial_mappings'],run['output_sha256'])
 row=dict(directory=label,workload=workload,profile=profile,mode=mode,trial=trial,quota_bytes=quota,link_cycles=cycles,workload_ns=run['workload_end_ns'],end_to_end_ns=run['total_end_to_end_ns'],kernel_span_ns=run['kernel_span_ns'],initialization_ns=run['initialization_end_ns'],engine_events=run['metrics']['EngineEvents'],rdma_requests=run['metrics']['RemoteRequests'],rdma_payload_bytes=run['metrics']['RemoteBytes'],pmc_payload_bytes=run['metrics']['CopyBytes'],completed_local_data=run['completed_local_owner_data_demands'],completed_remote_data=run['completed_remote_owner_data_demands'],maps=(run.get('executor') or {}).get('MapCompleted',0),libra_migrations=(run.get('executor') or {}).get('Migrations',0),ppc=run.get('ppc'),output_sha256=run['output_sha256'],free_pages=run['dram_capacity']['final_available_pages'])
 return command,(row,identity)
commands=[];rows=[];identities={}
with concurrent.futures.ThreadPoolExecutor(max_workers=opt.workers) as pool:
 # Admit only a bounded batch; stop all dependent later batches on any failure.
 for at in range(0,len(jobs),opt.workers):
  results=list(pool.map(one,jobs[at:at+opt.workers]))
  for command,value in results:
   commands.append(command);(out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
   assert value is not None,command['label']+' FAILED; stop dependent comparisons'
   row,identity=value;key=row['workload']
   if key not in identities:identities[key]=identity
   assert identities[key]==identity,'different initial native placement or useful output'
   rows.append(row);(out/'measurements.json').write_text(json.dumps(rows,indent=2)+'\n');print(len(rows),len(jobs),row['directory'],row['workload_ns'],row['maps'],row['libra_migrations'],flush=True)
assert all(hashlib.sha256((root/p).read_bytes()).hexdigest()==h for p,h in freeze.items()),'source changed during cohort'
(out/'verified.json').write_text(json.dumps(dict(runs=len(rows),matched_native_states_and_outputs=True,source_frozen=True,binary_sha256=digest,policy_costs_frozen_ns=[370,4648]),indent=2)+'\n')
