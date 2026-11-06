#!/usr/bin/env python3
"""P9B fixed primary comparison and separately labeled FIFO phase submission.

No policy inputs, synthetic observations or hardware parameters are varied.
"""
import concurrent.futures, hashlib, json, os, subprocess, time
from pathlib import Path
import argparse

ROOT = Path(__file__).resolve().parents[1]


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--out', type=Path, required=True)
    args = p.parse_args(); out = args.out.resolve(); out.mkdir(exist_ok=False)
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local', GOMAXPROCS='2')
    binary = '/tmp/libra-p09b-cohort'
    digest = lambda path: hashlib.sha256(path.read_bytes()).hexdigest()
    build = ['go','build','-mod=readonly','-o',binary,'./samples/libra-performance']
    with (out/'build.log').open('w') as log:
        subprocess.run(build,cwd=ROOT/'mgpusim',env=env,stdout=log,stderr=subprocess.STDOUT,check=True)
    sha = digest(Path(binary))
    freeze = {str(p.relative_to(ROOT)): digest(p) for m in ['akita','mgpusim'] for p in (ROOT/m).rglob('*.go')}
    def write(name, value): (out/name).write_text(json.dumps(value,indent=2,sort_keys=True)+'\n')
    write('source-freeze.json',dict(files=freeze,binary_sha256=sha,build=build,head=subprocess.check_output(['git','rev-parse','HEAD'],text=True,cwd=ROOT).strip(),environment={k:env[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']}))
    modes = ['stock','visibility','guarded','optimized']
    jobs = [(group,mode,i,True) for group,n in [('primary',5),('phase-submit',3)] for i in range(1,n+1) for mode in modes[(i-1)%4:]+modes[:(i-1)%4]]
    jobs += [('primary','optimized',0,False),('phase-submit','optimized',0,False)]
    write('predeclared-jobs.json',jobs)
    def one(job):
        group,mode,i,audit = job
        name = f'{group}-{mode}-{i}' if audit else f'{group}-{mode}-observer-off'
        dest = out/name; native = dict(stock='off',visibility='visibility',guarded='count-combined',optimized='count-combined')[mode]
        cmd = [binary,'-shared-handoff','-length','32768','-unified','-epoch-visibility','-mode',native,
            '-counter-lookups='+str(native.startswith('count-')).lower(),'-restart-overlap='+str(mode=='optimized').lower(),
            '-stage-submit='+str(group=='phase-submit').lower(),'-capture='+str(i==1 or not audit).lower(),
            '-causal-audit='+str(audit).lower(),'-out',str(dest)]
        assert digest(Path(binary)) == sha
        begin = time.monotonic()
        with (out/(name+'.log')).open('w') as log:
            r = subprocess.run(cmd,cwd=ROOT/'mgpusim',env=env,stdout=log,stderr=subprocess.STDOUT,timeout=600)
        command = dict(label=name,argv=cmd,cwd=str(ROOT/'mgpusim'),exit_code=r.returncode,wall_seconds=time.monotonic()-begin)
        assert r.returncode == 0, command
        r = json.loads((dest/'run.json').read_text()); cfg = json.loads((dest/'config.json').read_text())
        assert r['correct'] and r['complete'] and r['synthetic_triggers']==0
        assert cfg['stage_submit']==(group=='phase-submit') and cfg['restart_overlap']==(mode=='optimized')
        assert (cfg['remote_cost_ns'],cfg['migration_cost_ns'],cfg['maintenance_period_ns'],cfg['gpu_quota_bytes'],cfg['pcie_link_cycles'],cfg['page_bytes'])==(370,4648,0,0,0,4096)
        assert len(r['metrics']['Kernels'])==288 and r['verified_shared_floats']==294912 and r['cu_completed_logical_requests']==96768
        assert r['cu_requests']==r['cu_completed_logical_requests']+r['cu_replayed_attempts']
        n=len(r.get('migration_history') or []); actual=32 if mode=='stock' else n
        assert r['metrics']['CopyBytes']==4096*actual and r['metrics']['CopyPulls']==64*actual
        assert n==(r.get('executor') or {}).get('Migrations',0)
        for h in r.get('migration_history') or []:
            assert h['Stage']=='complete' and h['SourceRetained'] and h['Committed']['IsPinned'] and h['Bytes']==4096
        if audit: assert r['causal_audit']['complete']
        row=dict(directory=name,group=group,mode=mode,trial=i,audit=audit,workload_ns=r['workload_end_ns'],end_to_end_ns=r['total_end_to_end_ns'],
            initialization_ns=r['initialization_end_ns'],kernel_span_ns=r['kernel_span_ns'],engine_events=r['metrics']['EngineEvents'],
            rdma_requests=r['metrics']['RemoteRequests'],rdma_bytes=r['metrics']['RemoteBytes'],pmc_bytes=r['metrics']['CopyBytes'],
            migrations=n,executor=r.get('executor'),ppc=r.get('ppc'),cu_logical=r['cu_completed_logical_requests'],
            cu_attempts=r['cu_requests'],cu_replayed=r['cu_replayed_attempts'],completed_local=r['completed_local_owner_data_demands'],
            completed_remote=r['completed_remote_owner_data_demands'],output_sha256=r['output_sha256'])
        return command,row,(cfg['initial_mappings'],r['output_sha256'])
    commands=[]; rows=[]; identity=None
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        for start in range(0,len(jobs),2):
            for command,row,original in pool.map(one,jobs[start:start+2]):
                if identity is None: identity=original
                assert identity==original, 'placement or useful outputs differ'
                commands.append(command);rows.append(row);write('commands.json',commands);write('measurements.json',rows)
                print(len(rows),len(jobs),row['directory'],row['workload_ns'],flush=True)
    assert all(digest(ROOT/f)==h for f,h in freeze.items()), 'Go source changed during cohort'
    write('verified.json',dict(source_frozen=True,binary_sha256=sha,runs=len(rows),primary=20,phase_submit=12,observer_controls=2,matched_placement_and_outputs=True))


if __name__=='__main__': main()
