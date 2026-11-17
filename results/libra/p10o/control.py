import json,pathlib,subprocess,time,sys
from run import OUT,ROOT,ENV,BINARY,load,write,check_seal,logical
seal=check_seal(); old=load(ROOT/'results/libra/p10n/control/commands.json');chosen={'four-selective','four-gpu-counter-selective','transpose-stationary','convolution'}
f=OUT/'control';f.mkdir(exist_ok=True);j=f/'commands.json';done=load(j) if j.exists()else[]
for x in old:
 if x['name']not in chosen:continue
 if any(y['name']==x['name']for y in done):continue
 args=x['argv'].copy();args[0]=str(BINARY);args[-1]=str(f/x['name']);t=time.monotonic()
 with (f/(x['name']+'.log')).open('w')as log:r=subprocess.run(args,cwd=ROOT/'mgpusim',env=ENV,stdout=log,stderr=subprocess.STDOUT)
 done.append(dict(name=x['name'],argv=args,cwd=str(ROOT/'mgpusim'),binary_sha256=seal,exit_code=r.returncode,wall_s=time.monotonic()-t));write(j,done);assert r.returncode==0
 p=f/x['name'];r=load(p/'run.json');q=logical(p);assert r['correct']and r['complete']and not r['unfinished_cu_requests']and len(q)==r['cu_completed_logical_requests']
 write(p/'verified.json',dict(cpu_correct=True,exact_logical_completions=len(q),outputs=r.get('verified_shared_floats'),native_copies=r['metrics']['CopyPulls']//64,releases=r['dram_capacity']['source_frames_reclaimed_count'],RDMA=r['metrics']['RemoteRequests'],work=r['per_gpu_work'],output=r['output_sha256']))
 print(x['name'],r['total_end_to_end_ns'],flush=True)
name='small-bank-gpu-selective'
if not any(x['name']==name for x in done):
 p=f/name
 args=[str(BINARY),'-num-gpus','4','-fir-bank','2','-unified','-epoch-visibility','-length','16384','-mode','count-combined','-counter-lookups=true','-restart-overlap=true','-page-selective=true','-libra-remote-uncacheable=true','-gpu-page-counters=true','-capture=true','-causal-audit','-memory-profile','-out',str(p)]
 assert not p.exists(), 'preserve incomplete diagnostic control'
 t=time.monotonic()
 with (f/(name+'.log')).open('w')as log:r=subprocess.run(args,cwd=ROOT/'mgpusim',env=ENV,stdout=log,stderr=subprocess.STDOUT)
 done.append(dict(name=name,argv=args,cwd=str(ROOT/'mgpusim'),binary_sha256=seal,exit_code=r.returncode,wall_s=time.monotonic()-t));write(j,done);assert r.returncode==0
 r=load(p/'run.json');q=logical(p)
 assert r['correct']and r['complete']and not r['unfinished_cu_requests']and len(q)==r['cu_completed_logical_requests']==479232 and r['verified_shared_floats']==196608
 write(p/'verified.json',dict(cpu_correct=True,exact_logical_completions=len(q),outputs=r['verified_shared_floats'],native_copies=r['metrics']['CopyPulls']//64,releases=r['dram_capacity']['source_frames_reclaimed_count'],RDMA=r['metrics']['RemoteRequests'],work=r['per_gpu_work'],output=r['output_sha256'],purpose='same-executable input-size causal control; single diagnostic, not performance cohort'))
 print(name,r['total_end_to_end_ns'],flush=True)
for script in ('work.py','learning.py','learning_roles.py','candidates.py','candidate_opportunities.py'):
 subprocess.run([sys.executable,str(OUT/script),str(f/name)],env=ENV,check=True)
for x in done:
 p=f/x['name'];r=load(p/'run.json');c=load(p/'config.json');hist=r.get('migration_history')or[]
 assert r['correct']and r['complete']and not r['unfinished_cu_requests']
 assert r['metrics']['CopyBytes']==4096*len(hist)and r['metrics']['CopyPulls']==64*len(hist)
 assert r['dram_capacity']['source_frames_reclaimed_count']==len(hist)
 if hist:
  assert not c['legacy_migration']and c['migration_lifecycle']and c['physical_quiescence']
  assert all(h['Stage']=='complete'and h['Bytes']==4096 and h['SourceRetired']and h['SourceReleased']and not h['SourceRetained']and not h['Committed']['IsPinned']for h in hist)
  free={int(g):v for g,v in r['initial_native_available_pages'].items()}
  for h in hist:free[h['Token']['SourceGPU']]+=1;free[h['Token']['DestinationGPU']]-=1
  assert free=={int(g):v for g,v in r['dram_capacity']['final_available_pages'].items()}
 if r.get('ppc'):assert r['ppc']['Pending']==r['ppc']['Waiting']==0
write(f/'native-accounting.json',dict(binary_sha256=seal,runs=len(done),all_native_copy_and_release_flags=True,exact64pulls_and4096bytes_per_copy=True,per_GPU_capacity_conserved=True,all_PPC_waiters_settled=True))
write(f/'PASS.json',dict(binary_sha256=seal,runs=len(done)))
