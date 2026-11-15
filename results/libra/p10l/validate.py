#!/usr/bin/env python3
import json,os,subprocess,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent
ENV=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
def load(p):return json.loads(p.read_text())
def write(p,x):p.parent.mkdir(parents=True,exist_ok=True);p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def main():
 jobs=[dict(name=mod+'-all',cwd=str(ROOT/mod),argv=['go','test','-p=1','-mod=readonly','-count=1','-timeout=15m','./...'],expected_exit=0) for mod in ('akita','mgpusim')]
 wanted={'algorithms-race','cold-allocation-race','vm-cache-repair-race','CU-retry-race','replay-boundary','retire-repeat','recovery-blocked','AT-native-send-fence','routing-blocked','fir-2','fir-4','P10D-active-race','early-VM-cache-race','DMA-and-pair-race'}
 jobs += [{k:x[k] for k in ('name','cwd','argv','expected_exit')} for x in load(ROOT/'results/libra/p10k/validation/commands.json') if x['name'] in wanted]
 for mode in ('global','early','selective'):
  jobs.append(dict(name='replay-'+mode,cwd=str(ROOT/'mgpusim'),argv=['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(ROOT/'results/libra/p10k/pilots'/('1-'+mode)),'0','ppc',str(OUT/'replay'/mode)],expected_exit=0))
 folder=OUT/'validation';folder.mkdir(exist_ok=True);done=load(folder/'commands.json') if (folder/'commands.json').exists() else []
 for job in jobs:
  old=next((x for x in done if x['name']==job['name']),None)
  if old:assert old['exit_code']==job['expected_exit'] and old['argv']==job['argv'];continue
  t=time.monotonic()
  with (folder/(job['name']+'.log')).open('w') as log:r=subprocess.run(job['argv'],cwd=job['cwd'],env=ENV,stdout=log,stderr=subprocess.STDOUT)
  done.append(dict(job,exit_code=r.returncode,wall_seconds=round(time.monotonic()-t,3)));write(folder/'commands.json',done);print(job['name'],r.returncode,flush=True);assert r.returncode==job['expected_exit']
  if job['name'] in ('replay-global','replay-early','replay-selective'):
   q=load(OUT/'replay'/job['name'][7:] /'report.json');assert q['pass'] and all(q['checks'].values())
 for mode in ('global','early','selective'):
  q=load(OUT/'replay'/mode/'report.json');assert q['pass'] and all(q['checks'].values())
 write(folder/'PASS.json',dict(commands=len(done),expected_blocked=['general post-control recovery','full-aperture routing'],fresh_checkpoint_races=load(OUT/'checkpoint/commands.json')))
if __name__=='__main__':main()
