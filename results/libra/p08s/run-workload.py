#!/usr/bin/env python3
"""Fixed P8S matched FIR evaluation. No policy/workload parameter search."""
import argparse,hashlib,json,os,subprocess,time
from pathlib import Path

root=Path(__file__).resolve().parents[3]
args=argparse.ArgumentParser(); args.add_argument('--out',required=True); opt=args.parse_args()
out=Path(opt.out).resolve()
out.mkdir(exist_ok=False)
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local')
binary='/tmp/libra-p08s-'+out.name
commands=[]
def run(label,argv):
    start=time.monotonic()
    with (out/(label+'.log')).open('w') as f:p=subprocess.run(argv,cwd=root/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
    commands.append(dict(label=label,argv=argv,cwd=str(root/'mgpusim'),exit_code=p.returncode,wall_seconds=time.monotonic()-start))
    (out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
    assert p.returncode==0,label
run('build',['go','build','-mod=readonly','-o',binary,'./samples/libra-performance'])
digest=hashlib.sha256(Path(binary).read_bytes()).hexdigest()
paths=[p for module in ['akita','mgpusim'] for p in (root/module).rglob('*.go') if 'results' not in p.parts]
freeze={str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
(out/'source-freeze.json').write_text(json.dumps(dict(binary_sha256=digest,files=freeze),indent=2)+'\n')
base=None;rows=[]
modes=['off','visibility','count-shadow','count-pte','count-migrate','count-combined']
for trial in range(1,4):
    order=modes[trial-1:]+modes[:trial-1]
    for mode in order:
        label=f'{mode}-{trial}';dest=out/label
        assert hashlib.sha256(Path(binary).read_bytes()).hexdigest()==digest
        run(label,[binary,'-mode',mode,'-length','65536','-stream','-epoch-visibility','-capture='+str(trial==1).lower(),'-out',str(dest)])
        r=json.loads((dest/'run.json').read_text());cfg=json.loads((dest/'config.json').read_text())
        assert r['correct'] and r['complete'] and r['synthetic_triggers']==0
        assert r['cu_completed_logical_requests']==r['cu_requests']==319488 and r['cu_replayed_attempts']==0
        identity=(cfg['initial_mappings'],r['output_sha256'])
        if base is None:base=identity
        assert identity==base and r['output_sha256'][0]==r['output_sha256'][1]
        rows.append(dict(trial=trial,mode=mode,workload_ns=r['workload_end_ns'],kernel_span_ns=r['kernel_span_ns'],initialization_ns=r['initialization_end_ns'],remote_requests=r['metrics']['RemoteRequests'],remote_bytes=r['metrics']['RemoteBytes'],migration_bytes=r['metrics']['CopyBytes'],maps=r.get('executor',{}).get('MapCompleted',0),migrations=r.get('executor',{}).get('Migrations',0),proposals=r.get('ppc',{}).get('Proposals',0),defers=r.get('ppc',{}).get('Defers',0)))
        (out/'measurements.json').write_text(json.dumps(rows,indent=2)+'\n')
        print(label,rows[-1],flush=True)
assert all(hashlib.sha256((root/p).read_bytes()).hexdigest()==h for p,h in freeze.items()),'source changed during measurements'
(out/'verified.json').write_text(json.dumps(dict(runs=len(rows),matched_initial_states_and_outputs=True,source_frozen=True,binary_sha256=digest),indent=2)+'\n')
