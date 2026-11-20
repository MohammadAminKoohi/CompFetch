from pathlib import Path
import os,json,subprocess,time
root=Path.cwd();out=root/'results/libra/p10l/checkpoint';env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2');done=[]
for name,module,pkgs in [('page-cache-VM-race','akita',['./sim','./mem/vm','./mem/vm/addresstranslator','./mem/vm/tlb','./mem/cache/writeback','./mem/cache/writearound','./mem/cache/writethrough']),('page-native-race','mgpusim',['./driver','./timing/cp','./timing/pagemigrationcontroller','./research/libra','./samples/runner'])]:
 argv=['go','test','-p=1','-mod=readonly','-race','-count=1','-timeout=15m','-run','^TestP10K',*pkgs];t=time.monotonic()
 with (out/(name+'.log')).open('w') as f:r=subprocess.run(argv,cwd=root/module,env=env,stdout=f,stderr=subprocess.STDOUT)
 done.append(dict(name=name,cwd=str(root/module),argv=argv,exit_code=r.returncode,wall_seconds=round(time.monotonic()-t,3)));(out/'commands.json').write_text(json.dumps(done,indent=2)+'\n');print(name,r.returncode,flush=True);assert r.returncode==0
