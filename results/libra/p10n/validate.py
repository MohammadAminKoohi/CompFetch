#!/usr/bin/env python3
import json,os,subprocess,time,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent
ENV=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def load(p):return json.loads(p.read_text())
def write(p,x):p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def main():
 jobs=[dict(name=mod+'-all',cwd=str(ROOT/mod),argv=['go','test','-p=1','-mod=readonly','-count=1','-timeout=15m','./...'],expected_exit=0) for mod in ('akita','mgpusim')]
 wanted={'algorithms-race','cold-allocation-race','vm-cache-repair-race','CU-retry-race','replay-boundary','retire-repeat','recovery-blocked','AT-native-send-fence','routing-blocked','fir-2','fir-4','P10D-active-race','early-VM-cache-race','DMA-and-pair-race'}
 jobs += [{k:x[k] for k in ('name','cwd','argv','expected_exit')} for x in load(ROOT/'results/libra/p10k/validation/commands.json') if x['name'] in wanted]
 for mode in ('r9-tier1-selective','r9-gpu-selective','uncacheable-tier1-selective','uncacheable-gpu-selective'):
  jobs.append(dict(name='replay-'+mode,cwd=str(ROOT/'mgpusim'),argv=['go','run','-mod=readonly','../results/libra/p10n/replay.go',str(OUT/'pilots'/('1-'+mode)),'0','ppc',str(OUT/'replay'/mode)],expected_exit=0))
 jobs.insert(0,dict(name='remote-native-final',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-count=1','-timeout=10m','-v','-run','^TestP10M','./research/libra'],expected_exit=0))
 jobs.insert(1,dict(name='remote-native-race-final',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-timeout=10m','-run','^TestP10M','./research/libra'],expected_exit=0))
 jobs.insert(2,dict(name='remote-cache-race-final',cwd=str(ROOT/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=3','-timeout=5m','-run','^TestP10M','./mem/cache/writearound','./mem/cache/writethrough'],expected_exit=0))
 jobs.insert(3,dict(name='memory-components-race',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','./timing/rdma','./timing/pagemigrationcontroller'],expected_exit=0))
 jobs.insert(4,dict(name='DRAM-race',cwd=str(ROOT/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','./mem/dram/...'],expected_exit=0))
 jobs.insert(0,dict(name='GPU-page-native',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-count=1','-timeout=10m','-v','-run','^TestP10N','./research/libra'],expected_exit=0))
 jobs.insert(1,dict(name='GPU-page-native-race',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-timeout=15m','-v','-run','^TestP10N','./research/libra'],expected_exit=0))
 jobs.insert(2,dict(name='GPU-page-register-race',cwd=str(ROOT/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=3','-run','^TestP10N','./research/libra/estimator','./research/libra/pipeline','./research/libra/trace'],expected_exit=0))
 jobs.append(dict(name='selective-cache-parent-race',cwd=str(ROOT/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-run','^TestP10J|^TestP10K','./mem/cache/writearound','./mem/cache/writeback','./mem/cache/writethrough','./mem/vm/addresstranslator','./mem/vm/tlb','./sim'],expected_exit=0))
 components=len(sys.argv)>1 and sys.argv[1]=='components'
 if components:
  safe={'replay-r9-tier1-selective','replay-r9-gpu-selective','replay-uncacheable-tier1-selective','replay-uncacheable-gpu-selective','akita-all','algorithms-race','cold-allocation-race','vm-cache-repair-race','CU-retry-race','replay-boundary','AT-native-send-fence','early-VM-cache-race','remote-cache-race-final','memory-components-race','DRAM-race','GPU-page-register-race','selective-cache-parent-race'}
  jobs=[j for j in jobs if j['name'] in safe]
 folder=OUT/'validation';folder.mkdir(exist_ok=True);done=load(folder/'commands.json') if (folder/'commands.json').exists() else []
 for job in jobs:
  old=next((x for x in done if x['name']==job['name']),None)
  if old:assert old['exit_code']==job['expected_exit'] and old['argv']==job['argv'];continue
  t=time.monotonic()
  with (folder/(job['name']+'.log')).open('w') as log:r=subprocess.run(job['argv'],cwd=job['cwd'],env=(dict(ENV,LIBRA_P2_OUT=str(OUT/'native-raw'),LIBRA_P9J_OUT=str(OUT/'native-raw')) if job['name']=='remote-native-final' else ENV),stdout=log,stderr=subprocess.STDOUT)
  done.append(dict(job,exit_code=r.returncode,wall_seconds=round(time.monotonic()-t,3)));write(folder/'commands.json',done);print(job['name'],r.returncode,flush=True);assert r.returncode==job['expected_exit']
  if job['name'].startswith('replay-') and job['name']!='replay-boundary':
   q=load(OUT/'replay'/job['name'][7:] /'report.json');assert q['pass'] and all(q['checks'].values())
 if components:
  write(folder/'components-PASS.json',dict(commands=len(jobs),full_GPU_platform_fixtures=0));return
 for mode in ('r9-tier1-selective','r9-gpu-selective','uncacheable-tier1-selective','uncacheable-gpu-selective'):
  q=load(OUT/'replay'/mode/'report.json');assert q['pass'] and all(q['checks'].values())
 write(folder/'PASS.json',dict(commands=len(done),expected_blocked=['general post-control recovery','full-aperture routing'],native_remote_profile=True))
if __name__=='__main__':main()
