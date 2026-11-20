#!/usr/bin/env python3
"""Changed native request path: original genuine ISA regressions and exact replay."""
import hashlib,json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10c';D=O/'workloads';D.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2');B=Path('/tmp/libra-p10c-final');commands=[]
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def run(name,cmd):
 start=time.monotonic()
 with (D/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT,timeout=1800)
 commands.append(dict(name=name,argv=cmd,cwd=str(R/'mgpusim'),exit_code=p.returncode,wall_seconds=time.monotonic()-start));write(D/'commands.json',commands);print(name,p.returncode,flush=True)
 if p.returncode:raise SystemExit(name+' incomplete')
frozen=json.loads((O/'source-freeze.json').read_text());assert hashlib.sha256(B.read_bytes()).hexdigest()==frozen['binary_sha256']
for name,gpus,args in [
 ('two',2,['-shared-handoff','-length','32768','-unified','-epoch-visibility']),
 ('pairs',4,['-shared-handoff','-length','32768','-unified','-epoch-visibility']),
 ('shared',4,['-shared-handoff','-shared-coordination','-length','32768','-unified','-epoch-visibility']),
 ('stationary-transpose',4,['-transpose-width','512']),
 ('GPU1-unified-transpose',4,['-transpose-width','256','-unified','-epoch-visibility']),
 ('original-fir',4,['-length','4096','-fir-partitioned']),
 ('original-convolution',4,['-convolution-width','126'])]:
 dest=D/name
 run(name,[str(B),'-num-gpus',str(gpus),*args,'-mode','count-combined','-counter-lookups','-restart-overlap','-capture=true','-causal-audit','-out',str(dest)])
 r=json.loads((dest/'run.json').read_text());assert r['complete'] and r['correct'] and not r['unfinished_cu_requests']
 for s in r.get('migration_history',[]) or []:
  if s['Stage']=='complete':assert s['SourceReleased'] and s['SourceRetired'] and s['Bytes']==4096 and not s['Committed']['IsPinned']
 run('replay-'+name,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(dest),'0','ppc',str(D/('replay-'+name))])
 report=json.loads((D/('replay-'+name)/'report.json').read_text());assert report['pass'] and report['matches_live_configuration'] and all(report['checks'].values())
for phase,width in [('evaluation',256),('larger-evaluation',512)]:
 cap=O/phase/f'{width}-1-count-combined'
 if (cap/'run.json').exists():
  name='replay-unified-'+str(width)
  run(name,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(cap),'0','ppc',str(D/name)])
  r=json.loads((D/name/'report.json').read_text());assert r['pass'] and r['matches_live_configuration'] and all(r['checks'].values())
write(D/'PASS.json',dict(genuine_regressions=7,all_correct=True,exact_replays=sum(x['name'].startswith('replay-') for x in commands)))
