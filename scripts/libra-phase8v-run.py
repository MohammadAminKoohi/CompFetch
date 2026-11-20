#!/usr/bin/env python3
"""Fixed P8V old-hit/expanded-lookup model sensitivity; same existing GPU pilot."""
import argparse,concurrent.futures,hashlib,json,os,subprocess,time
from pathlib import Path
root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--out',required=True);opt=p.parse_args();out=Path(opt.out).resolve();out.mkdir(exist_ok=False)
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
binary='/tmp/libra-p08v-'+out.name;build=['go','build','-mod=readonly','-o',binary,'./samples/libra-performance']
with (out/'build.log').open('w') as f:r=subprocess.run(build,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
assert r.returncode==0
sha=hashlib.sha256(Path(binary).read_bytes()).hexdigest();freeze={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for module in ['akita','mgpusim'] for p in (root/module).rglob('*.go')}
(out/'source-freeze.json').write_text(json.dumps(dict(binary_sha256=sha,files=freeze,build=build,head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip(),environment={k:env[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']}),indent=2)+'\n')
variants=[('off','off',False),('visibility','visibility',False)]+[(pop+'-'+m,'count-'+m,pop=='lookup') for pop in ['hit','lookup'] for m in ['shadow','pte','migrate','combined']]
jobs=[(negative,v,trial) for trial in range(1,6) for negative in [False,True] for v in variants[trial-1:]+variants[:trial-1]]
(out/'predeclared-jobs.json').write_text(json.dumps(jobs,indent=2)+'\n')
def one(job):
 negative,(variant,mode,expanded),trial=job;work='owner-continues' if negative else 'handoff';name=f'{work}-{variant}-{trial}';dest=out/name
 assert hashlib.sha256(Path(binary).read_bytes()).hexdigest()==sha
 cmd=[binary,'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',mode,'-counter-lookups='+str(expanded).lower(),'-capture='+str(trial==1).lower(),'-out',str(dest)]
 if negative:cmd+=['-owner-continues']
 begin=time.monotonic()
 with (out/(name+'.log')).open('w') as f:r=subprocess.run(cmd,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT,timeout=600)
 command=dict(label=name,argv=cmd,cwd=str(root/'mgpusim'),exit_code=r.returncode,wall_seconds=time.monotonic()-begin)
 if r.returncode:return command,None
 run=json.load(open(dest/'run.json'));cfg=json.load(open(dest/'config.json'));kernels=544 if negative else 288
 assert run['correct'] and run['complete'] and run['synthetic_triggers']==0 and len(run['metrics']['Kernels'])==kernels and run['verified_shared_floats']==kernels*1024 and run['cu_completed_logical_requests']==kernels*336
 moves=(run.get('executor') or {}).get('Migrations',0);assert len(run.get('migration_history') or [])==moves
 if moves:
  assert expanded and mode in ['count-migrate','count-combined']
  assert run['metrics']['CopyBytes']==moves*4096 and run['metrics']['CopyPulls']==moves*64
  assert all(h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned'] for h in run['migration_history'])
 row=dict(directory=name,workload=work,variant=variant,mode=mode,expanded=expanded,trial=trial,workload_ns=run['workload_end_ns'],end_to_end_ns=run['total_end_to_end_ns'],kernel_span_ns=run['kernel_span_ns'],initialization_ns=run['initialization_end_ns'],engine_events=run['metrics']['EngineEvents'],rdma_requests=run['metrics']['RemoteRequests'],rdma_payload_bytes=run['metrics']['RemoteBytes'],pmc_payload_bytes=run['metrics']['CopyBytes'],maps=(run.get('executor') or {}).get('MapCompleted',0),migrations=moves,speculative_migrations=sum(u['kind']=='migrate' and u['speculative'] for u in run.get('operation_uses') or []),cu_attempts=run['cu_requests'],cu_replayed=run['cu_replayed_attempts'],cu_logical=run['cu_completed_logical_requests'],ppc=run.get('ppc'),free_pages=run['dram_capacity']['final_available_pages'],output_sha256=run['output_sha256'])
 return command,(row,(cfg['initial_mappings'],run['output_sha256']))
commands=[];rows=[];identities={}
with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
 for at in range(0,len(jobs),2):
  for command,value in list(pool.map(one,jobs[at:at+2])):
   commands.append(command);(out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
   assert value is not None,'native failure: stop later dependent runs; '+command['label']
   row,identity=value
   if row['workload'] not in identities:identities[row['workload']]=identity
   assert identities[row['workload']]==identity,'initial placement or useful computation changed'
   rows.append(row);(out/'measurements.json').write_text(json.dumps(rows,indent=2)+'\n');print(len(rows),len(jobs),row['directory'],row['workload_ns'],row['migrations'],flush=True)
assert all(hashlib.sha256((root/f).read_bytes()).hexdigest()==h for f,h in freeze.items()),'source changed during cohort'
(out/'verified.json').write_text(json.dumps(dict(runs=len(rows),source_frozen=True,binary_sha256=sha,matched_native_placement_and_output=True,threshold=4,costs_ns=[370,4648],maintenance_ns=0,quota_bytes=0,link_cycles=0),indent=2)+'\n')
