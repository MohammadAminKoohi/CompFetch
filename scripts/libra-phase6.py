#!/usr/bin/env python3
"""Bounded Phase 6 tests/CLI matrix. No simulator policy or performance run."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time
ROOT = Path(__file__).resolve().parents[1]

def sha(path):
    h=hashlib.sha256()
    with Path(path).open('rb') as f:
        for b in iter(lambda:f.read(1048576),b''):h.update(b)
    return h.hexdigest()

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--out',required=True);args=ap.parse_args()
    out=Path(args.out).resolve()
    if out.exists():ap.error('fresh output directory required')
    if subprocess.check_output(['git','branch','--show-current'],cwd=ROOT,text=True).strip()!='LIBRA':ap.error('require LIBRA')
    out.mkdir(parents=True);(out/'inputs').mkdir();(out/'bin').mkdir();commands=[]
    env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local')
    def run(label,argv,module='mgpusim',expect=0):
        local=dict(env,LIBRA_P6_OUT=str(out/(label+'-artifacts')),LIBRA_P5_OUT=str(out/(label+'-p05')),LIBRA_P4_OUT=str(out/(label+'-p04')),LIBRA_P3_OUT=str(out/(label+'-p03')),LIBRA_P2_OUT=str(out/(label+'-p02')))
        start=time.monotonic()
        with (out/(label+'.log')).open('wb') as f:r=subprocess.run(argv,cwd=ROOT/module,env=local,stdout=f,stderr=subprocess.STDOUT)
        commands.append(dict(label=label,argv=argv,cwd=module,environment={k:local[k] for k in local if k.startswith('LIBRA_P') or k in ['GOCACHE','GOTOOLCHAIN']},exit_code=r.returncode,expected_exit=expect,wall_seconds=time.monotonic()-start))
        (out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
        print(label,r.returncode,flush=True)
        if r.returncode!=expect:raise SystemExit(f'{label}: unexpected exit {r.returncode}')
    for n in range(1,6):run(f'focused-{n}',['go','test','-mod=readonly','-count=1','-json','./research/libra/replay','./cmd/libra-replay'])
    binary=out/'bin/libra-replay';run('build-cli',['go','build','-mod=readonly','-o',str(binary),'./cmd/libra-replay'])
    def cli(label,flags,expect=0):run(label,[str(binary)]+flags+['--out',str(out/label)],expect=expect)
    fixtures=out/'focused-1-artifacts/fixtures'
    for case in sorted(fixtures.iterdir()):
        if case.name.startswith('L-'):continue
        cli('synthetic-'+case.name,['--mode','synthetic_fixture','--fixture',str(case/'fixture.json'),'--model',str(case/'model.json'),'--costs',str(case/'costs.json'),'--estimator-evidence','synthetic_counter_threshold'])
    # Repeat exactly the same CLI/input in fresh destinations; output paths do not
    # enter effective config, online decisions or normalized metrics/audit.
    case=fixtures/'B-stride16'
    for n in range(1,6):cli(f'cli-repeat-{n}',['--mode','synthetic_fixture','--fixture',str(case/'fixture.json'),'--model',str(case/'model.json'),'--costs',str(case/'costs.json'),'--estimator-evidence','synthetic_counter_threshold'])
    for budget in [1,2]:cli(f'budget-sensitivity-{budget}',['--mode','synthetic_fixture','--fixture',str(case/'fixture.json'),'--model',str(case/'model.json'),'--costs',str(case/'costs.json'),'--estimator-evidence','synthetic_counter_threshold','--candidate-budget',str(budget)])
    # Figure 8's supplied checkpoint is extracted as an explicit fixture.
    fig=json.loads((out/'focused-1-artifacts/TestP6C02Figure8Bridge.json').read_text())['Input'];figpath=out/'inputs/figure8.json';figpath.write_text(json.dumps(fig,indent=2)+'\n')
    cli('figure8',['--mode','synthetic_fixture','--fixture',str(figpath)])
    inventory=[]
    for name in [f'fir-{n}-on' for n in range(1,6)]+['transpose-on','bfs-on']:
        base=ROOT/'results/libra/p03/validated-metadata'/name;trace=base/'trace.jsonl';manifest=base/'run.json'
        binding={'trace_sha256':sha(trace),'manifest_sha256':sha(manifest)};bindingfile=out/'inputs'/f'{name}-binding.json';bindingfile.write_text(json.dumps(binding,indent=2)+'\n')
        with trace.open() as f:rows=[json.loads(line) for line in f]
        data=[r for r in rows if r['event_type']=='tlb_miss' and r['source_tlb_level']=='L2' and r['access_path']!='instruction']
        inventory.append(dict(name=name,trace=str(trace.relative_to(ROOT)),manifest=str(manifest.relative_to(ROOT)),binding=binding,records=len(rows),data_L2=len(data),native_triggers=sum(r['event_type']=='migration_trigger' for r in rows),owners=sum(r['page_owner_after'] is not None for r in rows),page_bytes=sorted({r['page_bytes'] for r in rows}),sources=sorted({(r['gpu_id'],r['sm_id'],r['process_id']) for r in rows})))
        for family,trigger,evidence in [('obs','none','none'),('stock','stock_migration_trigger_proxy','none'),('sensitivity','synthetic_first_miss','none'),('proxy','synthetic_first_miss','tier1_observed_demand_proxy')]:
            cli(f'{family}-{name}',['--trace',str(trace),'--manifest',str(manifest),'--integrity',str(bindingfile),'--trigger',trigger,'--estimator-evidence',evidence])
    (out/'trace-inventory.json').write_text(json.dumps(inventory,indent=2)+'\n')
    # Real controlled P3 trace with a separately labeled synthetic counterfactual sidecar.
    case=fixtures/'L-actual-p3-counterfactual';base=ROOT/'results/libra/p03/validated-metadata/controlled-1'
    flags=['--trace',str(base/'TestP3Controlled_remote-on.jsonl'),'--manifest',str(base/'TestP3Controlled_remote-on.json'),'--integrity',str(case/'binding.json'),'--format','controlled','--model',str(case/'model.json'),'--costs',str(case/'costs.json')]
    cli('counterfactual-actual-p3',flags+['--mode','counterfactual','--trigger','synthetic_first_miss','--fixture',str(case/'sidecar.json'),'--estimator-evidence','synthetic_counter_threshold'])
    cli('oracle-actual-p3',flags+['--mode','oracle_bound','--policy','oracle_bound'])
    cli('reject-genuine-trigger',['--trace',str(base/'TestP3Controlled_remote-on.jsonl'),'--manifest',str(base/'TestP3Controlled_remote-on.json'),'--integrity',str(case/'binding.json'),'--format','controlled','--trigger','far_fault'],1)
    cli('reject-output-limit',['--mode','synthetic_fixture','--fixture',str(figpath),'--max-output-records','1'],1)
    # Real stock-trigger experiment; no rename to genuine fault.
    base_trace=base/'TestP3Controlled_migration-on.jsonl';base_manifest=base/'TestP3Controlled_migration-on.json';bindingfile=out/'inputs/controlled-migration-binding.json';bindingfile.write_text(json.dumps({'trace_sha256':sha(base_trace),'manifest_sha256':sha(base_manifest)},indent=2)+'\n')
    cli('stock-controlled-migration',['--trace',str(base_trace),'--manifest',str(base_manifest),'--format','controlled','--integrity',str(bindingfile),'--trigger','stock_migration_trigger_proxy'])
    run('race',['go','test','-mod=readonly','-count=1','-race','./research/libra/replay','./cmd/libra-replay','./research/libra/pipeline','./research/libra/mmp/...','./research/libra/estimator','./research/libra/ppc'])
    run('prior-mmu-tlb',['go','test','-mod=readonly','-count=1','-v','-run','^TestRepairR[12]','./mem/vm/mmu','./mem/vm/tlb'],'akita')
    for module in ['akita','mgpusim']:run(module+'-all',['go','test','-mod=readonly','-count=1','./...'],module)
    for n in [2,4]:run(f'fir-{n}-baseline',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(n),'-length','1024','-page-bits','12'])

if __name__=='__main__':main()
