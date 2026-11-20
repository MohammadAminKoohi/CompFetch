#!/usr/bin/env python3
"""Reproduce focused/native/regression checks; unmet capabilities stay exit 1."""
import json,os,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3]; O=R/'results/libra/p09i/regressions'
ENV=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2',LIBRA_P9H_OUT=str(O/'native-artifacts'),LIBRA_P8_OUT=str(O/'active-artifacts'))
def main():
 O.mkdir(exist_ok=True,parents=True); rows=[]
 jobs=[
 ('local-race','akita',['go','test','-mod=readonly','-race','-count=5','-v','-run','TestP9I|TestP9H|TestP9C','./sim','./mem/vm/addresstranslator','./mem/cache/writeback','./mem/cache/writearound','./mem/cache/writethrough','./mem/dram','./mem/vm/tlb'],0),
 ('native-race','mgpusim',['go','test','-mod=readonly','-race','-count=5','-timeout=15m','-v','-run','TestP9I|TestP9H|TestP9G|TestP9F|TestP9B|TestP9C','./driver','./timing/cp','./timing/rdma','./timing/pagemigrationcontroller','./research/libra'],0),
 ('figure-counter-replay','mgpusim',['go','test','-mod=readonly','-race','-count=5','-v','./research/libra/mmp','./research/libra/estimator','./research/libra/ppc','./research/libra/pipeline','./research/libra/replay','./research/libra/shadow'],0),
 ('akita-all','akita',['go','test','-mod=readonly','-count=1','./...'],0),
 ('mgpusim-all','mgpusim',['go','test','-mod=readonly','-count=1','./...'],0),
 ('retirement-blocked','mgpusim',['go','test','-mod=readonly','-count=1','-v','-tags=libra_retirement_experimental','-run','^TestP9HRequire','./research/libra'],1),
 ('lifecycle-blocked','mgpusim',['go','test','-mod=readonly','-count=1','-v','-tags=libra_active_lifecycle_experimental','-run','TestP8FRequire','./research/libra'],1),
 ('at-fence-blocked','akita',['go','test','-mod=readonly','-count=1','-v','-tags=libra_page_scope_experimental','-run','TestP9CRequire','./mem/vm/addresstranslator'],1),
 ('routing-blocked','mgpusim',['go','test','-mod=readonly','-count=1','-v','-tags=libra_capacity_boundary_experimental','-run','TestP8URequire','./samples/runner'],1)]
 for n in [2,4]:jobs.append((f'fir-{n}','mgpusim',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(n),'-length','1024','-page-bits','12'],0))
 for name,mod,argv,want in jobs:
  start=time.monotonic()
  with (O/(name+'.log')).open('w') as f:r=subprocess.run(argv,cwd=R/mod,env=ENV,stdout=f,stderr=subprocess.STDOUT)
  rows.append(dict(name=name,argv=argv,cwd=str(R/mod),exit_code=r.returncode,expected_exit=want,wall_seconds=time.monotonic()-start))
  (O/'commands.json').write_text(json.dumps(rows,indent=2)+'\n'); print(name,r.returncode,flush=True)
  if r.returncode!=want:raise SystemExit('unexpected result: '+name)
if __name__=='__main__':main()
