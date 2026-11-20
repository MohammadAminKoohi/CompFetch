#!/usr/bin/env python3
"""Final module tests, targeted races and separately classified capabilities."""
import json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10c/regressions';O.mkdir(exist_ok=True)
E=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2')
plan=[
 ('cold-allocation-race','mgpusim',['go','test','-mod=readonly','-race','-count=5','-run','TestP10C','./driver','./driver/internal'],0),
 ('cold-preflight-race','akita',['go','test','-mod=readonly','-race','-count=5','-run','TestP10C','./mem/vm'],0),
 ('cache-repair-race','akita',['go','test','-mod=readonly','-race','-count=5','-run','TestP10B','./mem/cache/writethrough'],0),
 ('cu-repair-race','mgpusim',['go','test','-mod=readonly','-race','-count=5','-run','TestP10B','./timing/cu','./research/libra/trace'],0),
 ('akita-all','akita',['go','test','-mod=readonly','-count=1','./...'],0),
 ('mgpusim-all','mgpusim',['go','test','-mod=readonly','-count=1','./...'],0),
 ('akita-race','akita',['go','test','-mod=readonly','-race','-count=3','-run','TestP10A|TestP10B|TestP9J|TestP9I|TestRepair','./mem/vm','./mem/vm/mmu','./mem/vm/tlb'],0),
 ('native-race','mgpusim',['go','test','-mod=readonly','-race','-count=1','-timeout=15m','-run','TestP9J|TestP9GOriginalPPCNonRequesterDestination|TestP9B','./driver','./driver/internal','./timing/cp','./timing/pagemigrationcontroller','./research/libra'],0),
 ('algorithms-race','mgpusim',['go','test','-mod=readonly','-race','-count=1','./research/libra/mmp','./research/libra/estimator','./research/libra/ppc','./research/libra/pipeline','./research/libra/trace'],0),
 ('replay-boundary','mgpusim',['go','test','-mod=readonly','../results/libra/p08v/replay.go','../results/libra/p08v/replay_boundary_test.go'],0),
 ('retire-repeat','mgpusim',['go','test','-mod=readonly','-tags=libra_active_lifecycle_experimental','-count=1','-run','TestP8FRequireRetiredPhysicalReferences|TestP8FRequireRepeatedMigration','./research/libra'],0),
 ('recovery-blocked','mgpusim',['go','test','-mod=readonly','-tags=libra_active_lifecycle_experimental','-count=1','-run','TestP8FRequirePostControlRecovery','./research/libra'],1),
 ('AT-fence-blocked','akita',['go','test','-mod=readonly','-tags=libra_page_scope_experimental','-count=1','-run','TestP9CRequire','./mem/vm/addresstranslator'],1),
 ('routing-blocked','mgpusim',['go','test','-mod=readonly','-tags=libra_capacity_boundary_experimental','-count=1','-run','TestP8URequire','./samples/runner'],1),
]
for g in [2,4]:plan.append(('fir-'+str(g),'mgpusim',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(g),'-length','1024','-page-bits','12'],0))
plan.append(('race-application-build','mgpusim',['go','build','-mod=readonly','-race','-o','/tmp/libra-p10c-race','./samples/libra-performance'],0))
for name,args in [('fir',['-length','1024','-fir-partitioned']),('transpose',['-transpose-width','256']),('transpose-unified',['-transpose-width','256','-unified','-epoch-visibility']),('transpose-distributed-unified',['-transpose-width','256','-unified','-transpose-distributed-unified','-epoch-visibility']),('convolution',['-convolution-width','62'])]:
 plan.append(('race-'+name,'mgpusim',['/tmp/libra-p10c-race','-num-gpus','4',*args,'-mode','count-combined','-counter-lookups','-restart-overlap','-capture=false','-out',str(O/('race-'+name))],0))
rows=[]
for name,mod,cmd,expected in plan:
 start=time.monotonic()
 with (O/(name+'.log')).open('w') as f:p=subprocess.run(cmd,cwd=R/mod,env=E,stdout=f,stderr=subprocess.STDOUT)
 rows.append(dict(name=name,argv=cmd,cwd=str(R/mod),exit_code=p.returncode,expected_exit=expected,wall_seconds=time.monotonic()-start));(O/'commands.json').write_text(json.dumps(rows,indent=2)+'\n');print(name,p.returncode,flush=True)
 if p.returncode!=expected:raise SystemExit('unexpected validation result: '+name)
