"""Original positive/negative ISA controls, separate from the larger-bank cohort."""
import subprocess,time
from run import OUT,ROOT,ENV,BINARY,load,write,check_seal,logical
seal=check_seal();f=OUT/'control';f.mkdir(exist_ok=True);journal=f/'commands.json';done=load(journal)if journal.exists()else[]
for x in load(ROOT/'results/libra/p10n/control/commands.json'):
 if x['name']not in {'four-selective','four-gpu-counter-selective','transpose-stationary','convolution'}:continue
 argv=x['argv'].copy();argv[0]=str(BINARY);argv[-1]=str(f/x['name'])
 old=next((y for y in done if y['name']==x['name']),None)
 if old:assert old['exit_code']==0 and old['binary_sha256']==seal and old['argv']==argv
 else:
  assert not(f/x['name']).exists()
  start=time.monotonic()
  with(f/(x['name']+'.log')).open('w')as log:ret=subprocess.run(argv,cwd=ROOT/'mgpusim',env=ENV,stdout=log,stderr=subprocess.STDOUT)
  done.append(dict(name=x['name'],argv=argv,cwd=str(ROOT/'mgpusim'),exit_code=ret.returncode,binary_sha256=seal,wall_s=time.monotonic()-start));write(journal,done);assert ret.returncode==0
 p=f/x['name'];r=load(p/'run.json');c=load(p/'config.json');q=logical(p);hist=r.get('migration_history')or[]
 assert r['correct']and r['complete']and not r['unfinished_cu_requests']and len(q)==r['cu_completed_logical_requests']
 assert r['metrics']['CopyBytes']==4096*len(hist)and r['metrics']['CopyPulls']==64*len(hist)and r['dram_capacity']['source_frames_reclaimed_count']==len(hist)
 if hist:
  assert not c['legacy_migration']and c['migration_lifecycle']and c['physical_quiescence']
  assert all(h['Stage']=='complete'and h['Bytes']==4096 and h['SourceRetired']and h['SourceReleased']and not h['SourceRetained']and not h['Committed']['IsPinned']for h in hist)
  free={int(g):v for g,v in r['initial_native_available_pages'].items()}
  for h in hist:free[h['Token']['SourceGPU']]+=1;free[h['Token']['DestinationGPU']]-=1
  assert free=={int(g):v for g,v in r['dram_capacity']['final_available_pages'].items()}
 if r.get('ppc'):assert r['ppc']['Pending']==r['ppc']['Waiting']==0
 u=[x for x in (r.get('operation_uses')or[])if x['kind']=='migrate'and x['speculative']]
 write(p/'verified.json',dict(binary_sha256=seal,cpu_correct=True,logical_roots=len(q),outputs=r.get('verified_shared_floats'),copies=len(hist),source_releases=len(hist),speculative=len(u),eventually_used=sum(x['destination_later_logical_data_demands']>0 for x in u),timely=sum(x['destination_timely_before_first_demand']for x in u),RDMA=r['metrics']['RemoteRequests'],complete_ns=r['total_end_to_end_ns'],output_sha256=r['output_sha256'],purpose='Single correctness/native identity control; not part of performance cohort'))
 print(x['name'],r['total_end_to_end_ns'],len(hist),flush=True);check_seal()
write(f/'PASS.json',dict(binary_sha256=seal,runs=len(done),all_CPU_outputs_and_native_copy_release_checks=True))
