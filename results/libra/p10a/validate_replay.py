#!/usr/bin/env python3
"""Recapture exact native boundaries; keep the90-run timing cohort immutable."""
import hashlib,json,os,subprocess,time
from pathlib import Path
from run import check
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10a';D=O/'representative-validation';D.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2');B=Path('/tmp/libra-p10a-final');commands=[]
def write(p,v):p.write_text(json.dumps(v,indent=2,sort_keys=True)+'\n')
def run(name,cmd):
 start=time.monotonic()
 with (D/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/'mgpusim',env=E,stdout=f,stderr=subprocess.STDOUT)
 commands.append(dict(name=name,argv=cmd,cwd=str(R/'mgpusim'),exit_code=p.returncode,wall_seconds=time.monotonic()-start));write(D/'commands.json',commands);print(name,p.returncode,flush=True)
 if p.returncode:raise SystemExit(p.returncode)
def main():
 frozen=json.loads((O/'source-freeze.json').read_text());changed=[]
 for path,digest in frozen['sources'].items():
  raw=(R/path).read_bytes()
  if hashlib.sha256(raw).hexdigest()==digest:continue
  assert path=='mgpusim/research/libra/active/executor.go'
  text='\n'.join(l for l in raw.decode().splitlines() if 'ObservedThrough' not in l)+'\n'
  restored=subprocess.check_output(['gofmt'],input=text.encode())
  assert hashlib.sha256(restored).hexdigest()==digest,'non-observation change after timing freeze'
  changed.append(path)
 assert len(changed)==1
 run('build',['go','build','-mod=readonly','-o',str(B),'./samples/libra-performance'])
 write(D/'build.json',dict(binary_sha256=hashlib.sha256(B.read_bytes()).hexdigest(),performance_binary_sha256=frozen['binary_sha256'],changed_after_performance=changed,only_native_audit_cursor=True))
 for name,args in [('fir-original',['-length','4096','-fir-partitioned']),('transpose-original',['-transpose-width','512']),('convolution-original',['-convolution-width','126'])]:
  dest=D/name
  run(name,[str(B),'-num-gpus','4',*args,'-mode','count-combined','-counter-lookups','-restart-overlap','-capture=true','-causal-audit=true','-out',str(dest)])
  check(dest,None)
  baseline=json.loads((O/'evaluation'/f'{name}-1-off'/'verified.json').read_text());actual=json.loads((dest/'verified.json').read_text())
  assert all(actual[k]==baseline[k] for k in ['logical_signature_sha256','initial_mapping_sha256','output_sha256'])
  run('replay-'+name,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(dest),'0','ppc',str(D/('replay-'+name))])
 # Existing complete real streams remain valid under the corrected adapter.
 for name,cap in [('prior-two',R/'results/libra/p09j/workloads/two'),('prior-same-region',R/'results/libra/p09j/workloads/shared'),('current-shared-pairs',O/'shared-regression/original-shared-pairs-1-count-combined')]:
  run('replay-'+name,['go','run','-mod=readonly','../results/libra/p08v/replay.go',str(cap),'0','ppc',str(D/('replay-'+name))])
 write(D/'PASS.json',dict(exact_replays=6,all_actual_rows_and_states_equal=True,three_new_CPU_verified_four_GPU_captures=True,performance90_unchanged=True,only_logging_changed_after_timing=True))
if __name__=='__main__':main()
