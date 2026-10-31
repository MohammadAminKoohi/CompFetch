#!/usr/bin/env python3
"""Bounded P7B validation. Fresh output; exact expected exits; no dependency writes."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--out', required=True)
    ap.add_argument('--phase', choices=['b0','b1'], default='b0')
    args = ap.parse_args()
    out = Path(args.out).resolve()
    if out.exists(): ap.error('preserve previous evidence; choose a new output')
    if subprocess.check_output(['git','branch','--show-current'],cwd=ROOT,text=True).strip()!='LIBRA': ap.error('require LIBRA')
    out.mkdir(parents=True)
    env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local')
    commands=[]
    def run(label,argv,module='mgpusim',capture=False,expected=0,future=None):
        local=dict(env)
        if capture:
            local['LIBRA_P7_OUT']=str(out/label)
            local['LIBRA_P2_OUT']=str(out/(label+'-physical'))
        start=time.monotonic()
        with (out/(label+'.log')).open('wb') as f:
            p=subprocess.run(argv,cwd=ROOT/module,env=local,stdout=f,stderr=subprocess.STDOUT)
        commands.append(dict(label=label,argv=argv,cwd=str(ROOT/module),environment={k:v for k,v in local.items() if k in ['GOCACHE','GOTOOLCHAIN','LIBRA_P7_OUT','LIBRA_P2_OUT']},exit_code=p.returncode,expected_exit_code=expected,wall_seconds=time.monotonic()-start,future_capability=future))
        (out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
        print(label,p.returncode,flush=True)
        if p.returncode!=expected: raise SystemExit('failure: '+str(out/(label+'.log')))
        if future:
            text=(out/(label+'.log')).read_text()
            if '--- FAIL: '+future+' ' not in text or not any(x in text for x in ['NOT IMPLEMENTED','BLOCKED']): raise SystemExit('wrong negative failure: '+label)
    if args.phase=='b1':
        gate=json.loads((ROOT/'results/libra/p07b0/validated-final/gate.json').read_text())
        if gate['gate']!='P7B0 PASS':ap.error('B0 must pass first')
        sources={str(p.relative_to(ROOT)):hashlib.sha256(p.read_bytes()).hexdigest() for base in ['akita','mgpusim'] for p in (ROOT/base).rglob('*.go')}
        (out/'source-hashes.json').write_text(json.dumps(sources,indent=2)+'\n')
        run('state-repeat',['go','test','-mod=readonly','-count=5','-v','-run','^TestDemandVisibility','./mem/vm/...'],'akita')
        for i in range(1,6):run('live-repeat-'+str(i),['go','test','-mod=readonly','-count=1','-v','-run','^TestP7B1','./research/libra','./driver/internal'],capture=True)
        run('state-race',['go','test','-race','-mod=readonly','-count=1','-v','-run','^TestDemandVisibility|^TestRepair','./mem/vm/...'],'akita')
        run('live-race',['go','test','-race','-mod=readonly','-count=1','-v','-run','^TestP7B1','./research/libra'])
        run('allocator-race',['go','test','-race','-mod=readonly','-count=1','-v','-run','^TestP7B0|^TestP7B1|^TestRepairR3|^TestP2H','./driver','./driver/internal'])
        for name,module,package in [('TestArchitectureFutureGenuineFault','mgpusim','./research/libra'),('TestArchitectureFutureRepeatedMigration','mgpusim','./research/libra'),('TestArchitectureFutureGlobalAbsentResponse','akita','./mem/vm/mmu'),('TestP7B1FuturePaperFarFault','mgpusim','./research/libra'),('TestP7B1FutureCPUFirstTouch','mgpusim','./research/libra')]:
            run(name,['go','test','-tags=libra_arch_experimental','-mod=readonly','-count=1','-v','-run','^'+name+'$',package],module,expected=1,future=name)
        run('p7-regression',['python3',str(ROOT/'scripts/libra-phase7.py'),'--out',str(out/'p7-regression')],module='.')
        run('p7-report',['python3',str(ROOT/'scripts/libra-phase7-report.py'),'--cohort',str(out/'p7-regression'),'--out',str(out/'p7-summary')],module='.')
        for path,h in sources.items():assert hashlib.sha256((ROOT/path).read_bytes()).hexdigest()==h,('source changed',path)
        (out/'gate.json').write_text(json.dumps({'gate':'P7B1 scoped validation commands PASS','ordinary_failures':0,'expected_future_failures':5,'commands':len(commands),'historical_p3':'PARTIAL','active_phase8':False},indent=2)+'\n')
        (out/'artifact-manifest.json').write_text(json.dumps({str(p.relative_to(out)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.rglob('*')) if p.is_file()},indent=2)+'\n')
        return
    run('allocator-repeat',['go','test','-mod=readonly','-count=5','-v','-run','TestP7B0|TestRepairR3|TestRepairR4|TestP2H|TestArchitectureAllocator','./driver','./driver/internal'])
    run('allocator-race',['go','test','-race','-mod=readonly','-count=1','-v','-run','TestP7B0|TestRepairR3|TestRepairR4|TestP2H|TestArchitectureAllocator','./driver','./driver/internal'])
    run('mmu-tlb-repairs',['go','test','-mod=readonly','-count=1','-v','-run','^TestRepair','./mem/vm/mmu','./mem/vm/tlb'],'akita')
    run('previous-phases',['go','test','-mod=readonly','-count=1','-v','./research/libra','./driver/internal','./research/libra/trace','./research/libra/mmp/...','./research/libra/estimator','./research/libra/ppc','./research/libra/pipeline','./research/libra/replay','./cmd/libra-replay'],capture=True)
    for module in ['akita','mgpusim']:
        run(module+'-all',['go','test','-mod=readonly','-count=1','./...'],module)
    for n in [2,4]:
        run('fir-'+str(n),['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(n),'-length','1024','-page-bits','12'])
    (out/'gate.json').write_text(json.dumps({'gate':'P7B0 PASS','commands':len(commands),'unexpected_exits':0,'b1_started':False,'scope':'PID-aware allocator/driver and bounded buddy capacity repair; source frames retained'},indent=2)+'\n')
    (out/'artifact-manifest.json').write_text(json.dumps({str(p.relative_to(out)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.rglob('*')) if p.is_file()},indent=2)+'\n')


if __name__=='__main__': main()
