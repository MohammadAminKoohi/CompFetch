#!/usr/bin/env python3
"""Phase 3 only: deterministic tests, bounded real traces, and regressions."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

ROOT=Path(__file__).resolve().parents[1]

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--out',required=True)
    args=ap.parse_args()
    out=Path(args.out).resolve()
    if out.exists():ap.error('output directory exists; preserve previous evidence')
    if subprocess.check_output(['git','branch','--show-current'],cwd=ROOT,text=True).strip()!='LIBRA':ap.error('require LIBRA branch')
    out.mkdir(parents=True)
    env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local')
    records=[]
    def run(label,argv,module='mgpusim'):
        started=time.monotonic()
        local=dict(env,LIBRA_P3_OUT=str(out/label),LIBRA_P2_OUT=str(out/(label+'-memory')))
        with (out/(label+'.log')).open('wb') as log:
            r=subprocess.run(argv,cwd=ROOT/module,env=local,stdout=log,stderr=subprocess.STDOUT)
        records.append(dict(label=label,argv=argv,cwd=str(ROOT/module),environment={k:local[k] for k in ['GOCACHE','GOTOOLCHAIN','LIBRA_P3_OUT','LIBRA_P2_OUT']},exit_code=r.returncode,wall_seconds=time.monotonic()-started))
        (out/'commands.json').write_text(json.dumps(records,indent=2)+'\n')
        print(label,r.returncode,flush=True)
        if r.returncode:raise SystemExit(r.returncode)
    for i in range(1,6):
        run(f'controlled-{i}',['go','test','-mod=readonly','-count=1','-run','^TestP3Controlled$','-v','./research/libra'])
    run('parser',['go','test','-mod=readonly','-count=1','-v','./research/libra/trace'])
    graph=out/'bfs-1024.txt'
    n=1024
    graph.write_text(''.join(f'{i} {j}\n' for i in range(n) for j in sorted(set([min(i+1,n-1),(i*17+3)%n,(i*i+7)%n]))))
    for i in range(1,6):
        for enabled in [False,True]:
            label=f'fir-{i}-'+('on' if enabled else 'off')
            cmd=['go','run','-mod=readonly','./samples/libra-trace','-benchmark','fir','-size','1024','-num-gpus','2','-engine-events','-out',str(out/label)]
            if enabled:cmd+=['-trace']
            run(label,cmd)
    for name,size,gpus in [('transpose',128,2),('bfs',1024,1)]:
        for enabled in [False,True]:
            label=name+'-'+('on' if enabled else 'off')
            cmd=['go','run','-mod=readonly','./samples/libra-trace','-benchmark',name,'-size',str(size),'-num-gpus',str(gpus),'-engine-events','-max-records','400000','-max-links','2000000','-out',str(out/label)]
            if enabled:cmd+=['-trace']
            if name=='bfs':cmd+=['-graph',str(graph)]
            run(label,cmd)
    for label in [f'fir-{i}-on' for i in range(1,6)]+['transpose-on','bfs-on']:
        run('validate-'+label,['go','run','-mod=readonly','./cmd/libra-trace-check',str(out/label/'trace.jsonl')])
    for module in ['akita','mgpusim']:
        run(module+'-all',['go','test','-mod=readonly','-count=1','./...'],module)
    for n in [2,4]:
        run(f'original-fir-{n}',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(n),'-length','1024','-page-bits','12'])

if __name__=='__main__':main()
