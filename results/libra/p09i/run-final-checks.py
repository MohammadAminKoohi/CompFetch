#!/usr/bin/env python3
import json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09i/final-checks';O.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2',LIBRA_P9H_OUT=str(O/'native-artifacts'),LIBRA_P8_OUT=str(O/'active-artifacts'))
plan=[('native-race','mgpusim',['go','test','-mod=readonly','-race','-count=1','-timeout=15m','-v','-run','TestP9I|TestP9GOriginalPPCNonRequesterDestination|TestP7CChildCorrelationAndParentBackpressure|TestP9B','./driver','./timing/cp','./timing/rdma','./timing/pagemigrationcontroller','./research/libra']),('observation-race','mgpusim',['go','test','-mod=readonly','-race','-count=5','-v','./research/libra/trace']),('receipt-race','mgpusim',['go','test','-mod=readonly','-race','-count=5','-v','-run','^TestP9ISupersededCUReceiptIsNotLogicalCompletion$','./samples/libra-performance']),('akita-all','akita',['go','test','-mod=readonly','-count=1','./...']),('mgpusim-all','mgpusim',['go','test','-mod=readonly','-count=1','./...'])]
out=json.loads((O/'commands.json').read_text()) if (O/'commands.json').exists() else []
for name,mod,cmd in plan:
 if any(x['name']==name and x['argv']==cmd and x['exit_code']==0 for x in out):continue
 start=time.monotonic()
 with (O/(name+'.log')).open('w') as f:x=subprocess.run(cmd,cwd=R/mod,env=E,stdout=f,stderr=subprocess.STDOUT)
 out.append(dict(name=name,cwd=str(R/mod),argv=cmd,exit_code=x.returncode,wall_seconds=time.monotonic()-start));(O/'commands.json').write_text(json.dumps(out,indent=2)+'\n');print(name,x.returncode,flush=True)
 assert x.returncode==0,name
