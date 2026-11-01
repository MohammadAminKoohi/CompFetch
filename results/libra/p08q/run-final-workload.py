#!/usr/bin/env python3
"""One fixed P8Q real-kernel paired experiment; no parameter search or policy."""
import argparse,csv,hashlib,json,os,statistics,subprocess,time
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('--out',required=True);a=p.parse_args()
root=Path.cwd();out=Path(a.out).resolve();out.mkdir(parents=True,exist_ok=False)
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local')
modes=['off','visibility','count-shadow','count-pte','counter-disabled','prediction-disabled'];cmds=[];rows=[]
def save(n,v):(out/n).write_text(json.dumps(v,indent=2)+'\n')
def call(label,argv):
 s=time.monotonic()
 if argv[0]==binary and 'binary_digest' in globals():assert hashlib.sha256(Path(binary).read_bytes()).hexdigest()==binary_digest,'executable changed during cohort'
 with (out/(label+'.log')).open('w') as f:r=subprocess.run(argv,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
 cmds.append(dict(label=label,argv=argv,cwd=str(root/'mgpusim'),environment={k:env[k] for k in ['GOCACHE','GOTOOLCHAIN']},exit_code=r.returncode,wall_seconds=time.monotonic()-s));save('commands.json',cmds);assert r.returncode==0,label
binary='/tmp/libra-p08q-'+out.name+'-measured'
call('build',['go','build','-mod=readonly','-o',binary,'./samples/libra-performance']);binary_digest=hashlib.sha256(Path(binary).read_bytes()).hexdigest();call('help',[binary,'-help'])
save('plan.json',dict(modes=modes,trials=dict(pilot=5,stream=10),workloads=dict(pilot=4096,stream=65536),tile_floats=1024,costs_ns=[370,4648],threshold=4,source='tier1_modeled_local_tlb_counter',trigger='actual Tier-1 visibility only; no synthetic trigger',initial_placement='pilot owner1; stream alternating initial native allocation',order='fixed rotating mode order per trial, separate full processes',binary_sha256=hashlib.sha256(Path(binary).read_bytes()).hexdigest()))
for work,length in [('pilot',4096),('stream',65536)]:
 initial=None;output=None
 for trial in range(1,(6 if work=='pilot' else 11)):
  order=modes[(trial-1)%len(modes):]+modes[:(trial-1)%len(modes)]
  for mode in order:
   label=f'{work}-{mode}-{trial}';dest=out/label
   argv=[binary,'-mode',mode,'-length',str(length),'-capture='+str(trial==1).lower(),'-out',str(dest)]
   if work=='stream':argv.append('-stream')
   call(label,argv);r=json.load(open(dest/'run.json'));cfg=json.load(open(dest/'config.json'))
   assert r['complete'] and r['correct'] and not (dest/'INCOMPLETE').exists()
   assert r['cu_replayed_attempts']==0 and r['cu_requests']==r['cu_completed_logical_requests']
   assert r['metrics']['CopyBytes']==0 and r['metrics']['CopyPulls']==0
   assert r['synthetic_triggers']==0
   if initial is None:initial=cfg['initial_mappings'];output=r['output_sha256']
   assert cfg['initial_mappings']==initial and r['output_sha256']==output and output[0]==output[1]
   original={x['Page']['VAddr']:x['Page'] for x in initial}
   assert all(page==original[page['VAddr']] for page in r['input_pages'])
   if mode not in ['off','visibility']:assert r['trace']['complete'] and r['trace']['unattributed']==0 and r['trace']['recorded_counts']['demand_complete']==r['cu_requests']
   if mode=='counter-disabled':assert r['estimator']['Samples']==0
   if mode=='prediction-disabled':assert r['ppc']['Proposals']==0 and r['stream']['prediction_requests']==0
   row=dict(workload=work,mode=mode,trial=trial,workload_ns=r['workload_end_ns'],kernel_span_ns=r['kernel_span_ns'],total_ns=r['total_end_to_end_ns'],wall_seconds=r['wall_seconds'],requests=r['cu_requests'],engine_events=r['metrics']['EngineEvents'],remote_requests=r['metrics']['RemoteRequests'],remote_bytes=r['metrics']['RemoteBytes'],network_packets=r['metrics']['NetworkPackets'],network_bytes=r['metrics']['NetworkBytes'],pmc_bytes=r['metrics']['CopyBytes'],faults=r.get('visibility',{}).get('Faults',0),l2_misses=r.get('stream',{}).get('l2_misses',0),vector_learning=r.get('stream',{}).get('learned',0),triggers=r.get('stream',{}).get('prediction_requests',0),counted_predictions=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in (r['handoffs'] or [])),samples=r.get('estimator',{}).get('Samples',0),proposals=r.get('ppc',{}).get('Proposals',0),defers=r.get('ppc',{}).get('Defers',0),maps=r.get('executor',{}).get('MapCompleted',0),migrations=r.get('executor',{}).get('Migrations',0),timely=sum(x['timely_before_first_demand'] for x in (r['operation_uses'] or [])))
   rows.append(row)
   with (out/'all-trials.csv').open('w') as f:w=csv.DictWriter(f,fieldnames=row);w.writeheader();w.writerows(rows)
   print(label,row['workload_ns'],'ns; samples',row['samples'],'predicted-with-count',row['counted_predictions'],'proposals',row['proposals'],'maps',row['maps'],flush=True)
summary={}
for work in ['pilot','stream']:
 summary[work]={}
 for mode in modes:
  xs=[r for r in rows if r['workload']==work and r['mode']==mode];times=[r['workload_ns'] for r in xs]
  ratios={}
  for control in ['off','visibility','count-shadow']:
   ratios[control]=[next(r['workload_ns'] for r in rows if r['workload']==work and r['mode']==control and r['trial']==x['trial'])/x['workload_ns'] for x in xs]
  summary[work][mode]=dict(raw_ns=times,median_ns=statistics.median(times),range_ns=[min(times),max(times)],mean_ns=statistics.mean(times),population_sd_ns=statistics.pstdev(times),paired_control_over_mode=ratios,median_control_ratios={k:statistics.median(v) for k,v in ratios.items()},no_action_interpretation='if zero physical actions, these are control ratios, not prefetch benefit')
save('timing-summary.json',summary);save('verification.json',dict(raw_trials=len(rows),all_outputs_and_initial_states_equal=True,all_complete=True))
