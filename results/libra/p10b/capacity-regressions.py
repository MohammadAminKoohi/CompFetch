#!/usr/bin/env python3
"""Final suites after the application-only recording-bound correction."""
import json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10b/final-capacity-checks';O.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
plan=[('akita-all','akita',['go','test','-mod=readonly','-count=1','./...']),('mgpusim-all','mgpusim',['go','test','-mod=readonly','-count=1','./...']),('race-build','mgpusim',['go','build','-mod=readonly','-race','-o','/tmp/libra-p10b-race-final','./samples/libra-performance']),('race-unified512','mgpusim',['/tmp/libra-p10b-race-final','-num-gpus','4','-transpose-width','512','-unified','-epoch-visibility','-mode','count-pte','-counter-lookups','-restart-overlap','-capture=false','-out',str(O/'race-unified512')])]
commands=[]
for name,mod,cmd in plan:
 start=time.monotonic()
 with (O/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/mod,env=E,stdout=f,stderr=subprocess.STDOUT,timeout=1800)
 commands.append(dict(name=name,argv=cmd,cwd=str(R/mod),exit_code=p.returncode,wall_seconds=time.monotonic()-start));(O/'commands.json').write_text(json.dumps(commands,indent=2)+'\n');print(name,p.returncode,flush=True)
 if p.returncode:raise SystemExit(name+' failed')
