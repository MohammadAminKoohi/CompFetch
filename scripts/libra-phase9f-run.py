#!/usr/bin/env python3
"""Fixed P9F two-pair ISA cohort. No input, policy or hardware search."""
import argparse
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
ENV = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local', GOMAXPROCS='2')


def write(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True)+'\n')


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--out',type=Path,required=True)
    p.add_argument('--profile',choices=['all','larger'],default='all',help='larger reruns only the predeclared size after a demonstrated capture-bound correction')
    p.add_argument('--resume-supported-larger',action='store_true',help='reuse complete frozen runs; exclude the recorded action-bound failure of larger PTE-only')
    a=p.parse_args();out=a.out.resolve();out.mkdir(exist_ok=a.resume_supported_larger)
    binary='/tmp/libra-p09f-cohort'
    build=['go','build','-mod=readonly','-o',binary,'./samples/libra-performance']
    if not a.resume_supported_larger:
        with (out/'build.log').open('w') as f:subprocess.run(build,cwd=ROOT/'mgpusim',env=ENV,stdout=f,stderr=subprocess.STDOUT,check=True)
    sha=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
    sources={str(p.relative_to(ROOT)):sha(p) for module in ['akita','mgpusim'] for p in sorted((ROOT/module).rglob('*.go'))}
    sources['results/libra/p08v/replay.go']=sha(ROOT/'results/libra/p08v/replay.go')
    if a.resume_supported_larger:
        assert a.profile=='larger'
        freeze=json.loads((out/'freeze.json').read_text())
        assert freeze['go']==sources and freeze['binary_sha256']==sha(Path(binary))
        failure=json.loads((out/'larger-count-pte-1-command.json').read_text())
        assert failure['exit_code']!=0 and 'active action bound exhausted' in (out/'larger-count-pte-1.log').read_text()
        write(out/'blocked-modes.json',{'larger-count-pte':{'status':'BLOCKED','exit_code':failure['exit_code'],'reason':'256-action bound exhausted rejecting original migration proposals; no physical mapping policy substitution or limit expansion','original_log':'larger-count-pte-1.log'}})
        for label in ['commands','measurements']:
            backup=out/(label+'-before-resume.json')
            if not backup.exists():backup.write_bytes((out/(label+'.json')).read_bytes())
    else:
        write(out/'freeze.json',dict(head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),go=sources,binary_sha256=sha(Path(binary)),build=build,environment={k:ENV[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']}))
    modes=['off','visibility','count-shadow','count-pte','count-migrate','count-combined']
    commands=[];rows=[];identities={}
    def one(job):
        profile,mode,trial,size,gpus,negative=job
        name=f'{profile}-{mode}-{trial}';dest=out/name
        cmd=[binary,'-num-gpus',str(gpus),'-shared-handoff','-length',str(size),'-unified','-epoch-visibility','-mode',mode,'-counter-lookups='+str(mode.startswith('count-')).lower(),'-restart-overlap='+str(mode!='off').lower(),'-causal-audit='+str(trial==1).lower(),'-out',str(dest)]
        if negative:cmd.append('-owner-continues')
        metadata=out/(name+'-command.json')
        if a.resume_supported_larger and metadata.exists():
            command=json.loads(metadata.read_text())
            assert command['argv']==cmd and command['exit_code']==0 and not (dest/'INCOMPLETE').exists()
        else:
            start=time.monotonic()
            with (out/(name+'.log')).open('w') as f:r=subprocess.run(cmd,cwd=ROOT/'mgpusim',env=ENV,stdout=f,stderr=subprocess.STDOUT,timeout=1800)
            command=dict(profile=profile,mode=mode,trial=trial,directory=name,argv=cmd,cwd=str(ROOT/'mgpusim'),environment={k:ENV[k] for k in ['GOCACHE','GOTOOLCHAIN','GOMAXPROCS']},exit_code=r.returncode,wall_seconds=time.monotonic()-start)
            write(metadata,command) # preserve failure exit before any assertion.
            assert r.returncode==0,command
        r=json.loads((dest/'run.json').read_text());cfg=json.loads((dest/'config.json').read_text())
        assert r['correct'] and r['complete'] and r['synthetic_triggers']==0 and not r['unfinished_cu_requests']
        tiles=size//1024;pairs=gpus//2;kernels=pairs*tiles*(17 if negative else 9)
        assert len(r['metrics']['Kernels'])==kernels and r['verified_shared_floats']==kernels*1024 and r['cu_completed_logical_requests']==kernels*336
        assert r['cu_requests']==r['cu_completed_logical_requests']+r['cu_replayed_attempts']
        assert {k['GPU'] for k in r['metrics']['Kernels']}==set(range(1,gpus+1))
        assert (cfg['remote_cost_ns'],cfg['migration_cost_ns'],cfg['maintenance_period_ns'],cfg['gpu_quota_bytes'],cfg['pcie_link_cycles'],cfg['page_bytes'])==(370,4648,0,0,0,4096)
        n=len(r.get('migration_history') or []);copies=pairs*tiles if mode=='off' else n
        assert r['metrics']['CopyBytes']==4096*copies and r['metrics']['CopyPulls']==64*copies
        assert n==(r.get('executor') or {}).get('Migrations',0)
        for h in r.get('migration_history') or []:
            t=h['Token'];assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetained'] and h['Committed']['IsPinned'] and (t['SourceGPU'],t['DestinationGPU']) in [(1,2),(3,4)]
        if trial==1:assert r['causal_audit']['complete']
        row=dict(directory=name,profile=profile,mode=mode,trial=trial,gpus=gpus,length_per_pair=size,negative_control=negative,total_ns=r['total_end_to_end_ns'],workload_ns=r['workload_end_ns'],initialization_ns=r['initialization_end_ns'],kernel_span_ns=r['kernel_span_ns'],logical_completions=r['cu_completed_logical_requests'],verified_output_values=r['verified_shared_floats'],rdma_transactions=r['metrics']['RemoteRequests'],rdma_payload_bytes=r['metrics']['RemoteBytes'],rdma_wire_bytes=r['metrics']['RDMAWireBytes'],pmc_bytes=r['metrics']['CopyBytes'],pmc_chunks=r['metrics']['CopyPulls'],ppc=r.get('ppc'),executor=r.get('executor'),per_gpu_work=r.get('per_gpu_work'))
        return command,row,(cfg['initial_mappings'],r['output_sha256'])
    primary=[('base',m,i,32768,4,False) for i in range(1,6) for m in modes[(i-1)%6:]+modes[:(i-1)%6]]
    larger=[('larger',m,i,65536,4,False) for i in range(1,6) for m in modes[(i-1)%6:]+modes[:(i-1)%6]]
    if a.resume_supported_larger:larger=[j for j in larger if j[1]!='count-pte']
    old=[('two-regression',m,1,32768,2,False) for m in ['off','count-combined']]+[('two-owner-continues','count-combined',1,32768,2,True)]
    if a.profile=='larger':primary=[];old=[]
    total=len(primary)+len(old)+len(larger)
    write(out/('resume-jobs.json' if a.resume_supported_larger else 'predeclared-jobs.json'),dict(primary=primary,larger=larger,original_two_gpu_regressions=old,workers=3,capture='complete all runs',causal_control_detail='first trial each mode only; epoch/physical ledgers all runs'))
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
        # Complete and verify the fixed smaller workload before the one larger size.
        for group in [primary,old,larger]:
            for command,row,identity in pool.map(one,group):
                key=row['profile']
                if key not in identities:identities[key]=identity
                assert identities[key]==identity,'placement or verified outputs differ across modes'
                assert all(sha(ROOT/p)==h for p,h in sources.items()),'Go source changed during cohort'
                commands.append(command);rows.append(row);write(out/'commands.json',commands);write(out/'measurements.json',rows)
                print(len(rows),total,row['directory'],row['total_ns'],(row['executor'] or {}).get('Migrations',0),flush=True)
    write(out/'verified.json',dict(runs=len(rows),source_frozen=True,matched_placement_and_reference_outputs=True,primary_trials=len(primary),larger_trials=len(larger),original_regressions=len(old),no_policy_or_hardware_tuning=True))


if __name__=='__main__':main()
