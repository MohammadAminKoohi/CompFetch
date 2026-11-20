#!/usr/bin/env python3
"""Final source gates then matched sequential experiments; never reuse another binary."""
import hashlib,json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10d';E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2');commands=[];B=Path('/tmp/libra-p10d-candidate-verified')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def run(name,cmd,cwd='mgpusim'):
 start=time.monotonic()
 with (O/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/cwd,env=E,stdout=f,stderr=subprocess.STDOUT)
 commands.append(dict(name=name,argv=cmd,cwd=str(R/cwd),exit_code=p.returncode,wall_seconds=time.monotonic()-start));write(O/'verified-validation-commands.json',commands);print(name,p.returncode,round(time.monotonic()-start,1),flush=True)
 if p.returncode:raise SystemExit(name+' failed; preserve evidence')
sources={str(p.relative_to(R)):sha(p) for m in ['akita','mgpusim'] for p in (R/m).rglob('*.go')}
run('verified-candidate-build',['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance'])
write(O/'candidate-verified-source.json',dict(sources=sources,binary_sha256=sha(B),replay_sha256=sha(R/'results/libra/p08v/replay.go')))
for name,extra in [('transpose-verified',['-transpose-width','512','-transpose-distributed-unified']),('fir-verified',['-shared-handoff','-length','32768'])]:
 d=O/name
 run(name,[str(B),'-num-gpus','4',*extra,'-unified','-epoch-visibility','-mode','count-combined','-counter-lookups','-restart-overlap','-capture=true','-causal-audit','-out',str(d)])
 r=json.loads((d/'run.json').read_text());assert r['correct'] and r['complete'] and r['ppc']['Waiting']==0 and r['ppc']['Pending']==0
 if name=='fir-verified':assert r['metrics']['CopyBytes']==62*4096 and r['dram_capacity']['source_frames_reclaimed_count']==62
for name in ['transpose-verified','fir-verified']:
 run('replay-'+name,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(O/name),'0','ppc',str(O/('replay-'+name))])
 r=json.loads((O/('replay-'+name)/'report.json').read_text());assert r['pass'] and all(r['checks'].values())
for mod in ['akita','mgpusim']:run('verified-'+mod+'-all',['go','test','-mod=readonly','-count=1','./...'],mod)
assert all(sha(R/p)==h for p,h in sources.items()),'source changed during final validation'
fs=json.loads((O/'final-production-scope.json').read_text());write(O/'final-production-scope.json',{p:sha(R/p) for p in fs})
for stage in ['freeze','pilots','evaluation']:
 run(stage,['python3',str(O/'run.py'),stage],'.')
 if stage=='freeze':assert sha(Path('/tmp/libra-p10d-final'))==sha(B),'accepted executable differs from correctness executable'
for mode in ['count-combined','count-pte','count-migrate']:
 run('replay-evaluation-'+mode,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(O/'evaluation'/('512-1-'+mode)),'0','ppc',str(O/('replay-evaluation-'+mode))])
 r=json.loads((O/('replay-evaluation-'+mode)/'report.json').read_text());assert r['pass'] and all(r['checks'].values())
write(O/'final-stages-PASS.json',dict(correct=True,source_stable=True,correctness_executable_matches_evaluation=True,exact_replays=5,measurements=30))
