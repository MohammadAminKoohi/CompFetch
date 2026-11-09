#!/usr/bin/env python3
"""Final scoped validation; exact argv/exit codes, no policy or hardware tuning."""
import os,json,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09j/validation';O.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2',LIBRA_P9J_OUT=str(O/'native'),LIBRA_P8_OUT=str(O/'active'))
plan=[
 ('akita-all','akita',['go','test','-mod=readonly','-count=1','./...'],0),
 ('mgpusim-all','mgpusim',['go','test','-mod=readonly','-count=1','./...'],0),
 ('native-race','mgpusim',['go','test','-mod=readonly','-race','-count=1','-timeout=15m','-v','-run','^TestP9J|TestP9GOriginalPPCNonRequesterDestination/lifecycle|TestP9B','./driver','./driver/internal','./timing/cp','./timing/pagemigrationcontroller','./research/libra','./research/libra/trace'],0),
 ('pilot-race','mgpusim',['go','test','-mod=readonly','-race','-count=1','-v','-run','TestP9JChangingPhasePlan|TestP9ISuperseded|TestP9GSharedCoordinationPlan','./samples/libra-performance'],0),
 ('original-retire-repeat','mgpusim',['go','test','-mod=readonly','-tags=libra_active_lifecycle_experimental','-count=1','-v','-run','TestP8FRequireRetiredPhysicalReferences|TestP8FRequireRepeatedMigration','./research/libra'],0),
 ('recovery-blocked','mgpusim',['go','test','-mod=readonly','-tags=libra_active_lifecycle_experimental','-count=1','-v','-run','TestP8FRequirePostControlRecovery','./research/libra'],1),
 ('at-fence-blocked','akita',['go','test','-mod=readonly','-tags=libra_page_scope_experimental','-count=1','-v','-run','TestP9CRequire','./mem/vm/addresstranslator'],1),
 ('routing-blocked','mgpusim',['go','test','-mod=readonly','-tags=libra_capacity_boundary_experimental','-count=1','-v','-run','TestP8URequire','./samples/runner'],1),
 ('legacy-retirement-boundary','mgpusim',['go','test','-mod=readonly','-tags=libra_retirement_experimental','-count=1','-v','-run','TestP9HRequireReferenceRetirement','./research/libra'],1),
]
for g in [2,4]:plan.append(('fir-'+str(g),'mgpusim',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(g),'-length','1024','-page-bits','12'],0))
rows=[]
for name,mod,cmd,expected in plan:
 start=time.monotonic()
 with (O/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/mod,env=E,stdout=f,stderr=subprocess.STDOUT)
 rows.append(dict(name=name,cwd=str(R/mod),argv=cmd,exit_code=p.returncode,expected_exit=expected,wall_seconds=time.monotonic()-start));(O/'commands.json').write_text(json.dumps(rows,indent=2)+'\n');print(name,p.returncode,flush=True)
 if p.returncode!=expected:raise SystemExit('unexpected result: '+name)
