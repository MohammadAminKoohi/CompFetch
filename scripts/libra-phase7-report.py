#!/usr/bin/env python3
"""Assert Phase 7 capture/counter integrity and report raw evidence, without predictions."""
import argparse
from collections import Counter, defaultdict
import csv
import gzip
import hashlib
import json
from pathlib import Path
import re
import statistics

ROOT=Path(__file__).resolve().parents[1]

def load(p): return json.loads(p.read_text())
def records(p):
    with p.open() as f:
        for line in f: yield json.loads(line)
def digest(v): return hashlib.sha256(json.dumps(v,sort_keys=True,separators=(',',':')).encode()).hexdigest()
def write_csv(p,rows):
    if not rows:return
    with p.open('w',newline='') as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0]));w.writeheader();w.writerows(rows)
def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--cohort',required=True);ap.add_argument('--out',required=True);a=ap.parse_args()
    cohort=Path(a.cohort).resolve();out=Path(a.out).resolve();out.mkdir(parents=True,exist_ok=True)
    commands=load(cohort/'commands.json');assert all(c['exit_code']==c['expected_exit_code'] for c in commands)
    tests=[]
    for p in sorted(cohort.glob('*.log')):
        for status,name in re.findall(r'^\s*--- (PASS|FAIL|SKIP): (\S+)',p.read_text(),re.M):tests.append(dict(command=p.stem,test=name,status=status))
    assert tests and not any(x['status']!='PASS' for x in tests)
    write_csv(out/'test-matrix.csv',tests)
    reconciliation=[];parity=[]
    for p in sorted((cohort/'all-shadow').glob('*/physical.json')):
        d=load(p);shadow=load(p.parent/'shadow.json');name=p.parent.name
        assert not d['Failures'] and d['PageBytes']==4096
        for op in d['Operations']:
            assert op['Completions']==1
            if not op['Write']:assert op['Received']==op['Expected']
        assert d['Final']['Found'] and d['Final']['Page']['Valid'] and not d['Final']['Page']['IsMigrating']
        if not shadow['complete']:
            assert 'S16' in name
            continue
        if not shadow['enabled']: continue
        actual=Counter(x['event_type'] for x in records(p.parent/'trace.jsonl'))
        ev=d['Events'];ind={
            'demand_access':sum(e['Action']=='send' and e['Port'].endswith('.ToVectorMem') and e['Type'] in ('*mem.ReadReq','*mem.WriteReq') for e in ev),
            'remote_access':sum(e['Action']=='send' and 'RDMA' in e['Port'] and 'ToOutside' in e['Port'] and e['Type'] in ('*mem.ReadReq','*mem.WriteReq') for e in ev),
            'page_walk':sum(e['Action']=='retrieve' and e['Port']=='MMU.ToTop' and e['Type']=='*vm.TranslationReq' for e in ev),
            'pte_map':sum(e['Action']=='send' and e['Port']=='MMU.ToTop' and e['Type']=='*vm.TranslationRsp' for e in ev),
            'migration_start':sum(e['Action']=='send' and e['Type']=='*vm.PageMigrationReqToDriver' for e in ev)}
        for k,v in ind.items():
            assert v==actual[k],(name,k,v,actual[k])
            reconciliation.append(dict(test=name,event=k,independent=v,trace=actual[k],result='PASS'))
        assert actual['tlb_miss']>=shadow['state']['Trace']['l2_misses']
        assert shadow['state']['Trace']['learned']==shadow['state']['Trace']['l2_by_path'].get('vector',0)
        assert shadow['state']['PPC']['Confirmed']==0
        if 'S13Dirty' in name:
            dirty=[e for e in ev if e['Action']=='retrieve' and e['Type']=='*mem.WriteReq' and 'DRAM' in e['Port'] and 'L2' in e['Src']]
            assert len(dirty)==64
            assert d['Metrics']['migration_copy_bytes']==4096
        parity.append(dict(run=name,records=shadow['frames'],audit=shadow['state']['AuditRecords'],audit_sha256=shadow['state']['AuditSHA256'],equal=True))
    write_csv(out/'counter-reconciliation.csv',reconciliation)
    # Five independent fresh Go invocations: preserve exact native IDs and order.
    fixture=[]
    for mode in ['off','trace','native','diagnostic']:
        values=[]
        for i in range(1,6):
            p=cohort/f'fixture-repeat-{i}'/f'TestP7S01S17Noninterference_{mode}'
            r=load(p/'parity.json');phy=load(p/'physical.json')
            v=dict(end_ns=r['end_ns'],events=r['engine_events'],metrics=phy['Metrics'],page=phy['Final']['Page'],ops=[(o['Completions'],o['Received']) for o in phy['Operations']])
            values.append(v)
            fixture.append(dict(mode=mode,run=i,end_ns=r['end_ns'],engine_events=r['engine_events'],trace_sha256=hashlib.sha256((p/'trace.jsonl').read_bytes()).hexdigest(),frames_sha256=hashlib.sha256((p/'frames.jsonl').read_bytes()).hexdigest(),audit_sha256=hashlib.sha256((p/'audit.jsonl').read_bytes()).hexdigest(),physical_digest=digest(v)))
        assert all(v==values[0] for v in values),(mode,'physical nonrepeatability')
        rows=[r for r in fixture if r['mode']==mode]
        for key in ['trace_sha256','frames_sha256','audit_sha256']:assert len({r[key] for r in rows})==1,(mode,key,'nondeterministic controlled trace')
    write_csv(out/'fixture-repeatability.csv',fixture)
    workloads=[];cu_sequences={};order={};times=defaultdict(list);host=defaultdict(list)
    for p in sorted(cohort.glob('*/run.json')):
        d=load(p);name=p.parent.name
        assert d['correct'] and d['page_bytes']==4096
        if name=='fir-incomplete':
            assert not d['shadow']['complete'] and (p.parent/'INCOMPLETE').exists() and not (p.parent/'COMPLETE').exists();continue
        assert d['trace']['complete']
        assert d['kernel_roi_complete'] and d['kernel_boundaries']
        for k in d['kernel_boundaries']:
            assert k['gpu_id'] in d['gpu_ids'] and k['process_id']>0
            assert k['driver_send_ns'] < k['gpu_completion_send_ns'] <= k['driver_completion_retrieve_ns'] <= d['workload_end_ns']
        counts=Counter();cu=set();l2cu=set();vpns=set();seq=defaultdict(list);native_order=[]
        if d['trace_enabled']:
            for r in records(p.parent/'trace.jsonl'):
                assert r['gpu_id'] in d['gpu_ids'] and 0<=r['sm_id']<64
                assert r['vpn']==r['virtual_address']//4096
                counts[r['event_type']]+=1;cu.add((r['gpu_id'],r['sm_id']));vpns.add(r['vpn'])
                if r['event_type']=='tlb_miss' and r['source_tlb_level']=='L2':
                    l2cu.add((r['gpu_id'],r['sm_id']));native_order.append((r['gpu_id'],r['sm_id'],r['process_id'],r['vpn'],r['access_path']))
                    if r['access_path']!='instruction':seq[(r['gpu_id'],r['sm_id'],r['process_id'])].append(r['vpn'])
            assert sum(counts.values())==d['trace']['recorded']
            cu_sequences[name]=dict((str(k),v) for k,v in seq.items());order[name]=native_order
        s=d.get('shadow');st=s['state'] if s else None
        if s:
            assert s['complete'] and d['live_offline_exact_parity'] and (p.parent/'COMPLETE').exists()
            assert hashlib.sha256((p.parent/'audit.jsonl').read_bytes()).digest()==hashlib.sha256((p.parent/'replay-audit.jsonl').read_bytes()).digest()
            assert st['PPC']['Confirmed']==0
            parity.append(dict(run=name,records=s['frames'],audit=st['AuditRecords'],audit_sha256=st['AuditSHA256'],equal=True))
        mode='off' if not d['trace_enabled'] else 'trace' if not s else s['state']['Trace'] and d['shadow_config']['Mode']
        if name.startswith('fir-') and name.rsplit('-',1)[-1].isdigit():times[mode].append(d['workload_end_ns']);host[mode].append(d['wall_seconds'])
        row=dict(run=name,benchmark=d['benchmark'],mode=mode,gpus=len(d['gpu_ids']),input=d['size'],page_bytes=4096,records=d['trace']['recorded'],demand_cus=len(cu),l2_cus=len(l2cu),unique_vpns=len(vpns),l2_misses=st['Trace']['l2_misses'] if st else len(native_order),data_learning=st['Trace']['learned'] if st else sum(map(len,seq.values())),stock_triggers=counts['migration_trigger'],genuine_far_faults='UNAVAILABLE',prediction_requests=st['Trace']['prediction_requests'] if st else 0,candidates=st['Trace']['candidates'] if st else 0,applied_proxy_units=st['Estimator']['AppliedDelta'] if st else 0,ppc_proposals=st['PPC']['Proposals'] if st else 0,ppc_defers=st['PPC']['Defers'] if st else 0,trigger_status='INSUFFICIENT_TRIGGER_EVIDENCE' if s and d['shadow_config']['Mode']=='native_observed' and counts['migration_trigger']==0 else 'CONTROL' if not s else 'SYNTHETIC_DIAGNOSTIC',sim_start_ns=d['sim_start_ns'],kernel_launches=len(d['kernel_boundaries']),first_kernel_send_ns=min(k['driver_send_ns'] for k in d['kernel_boundaries']),last_kernel_gpu_complete_ns=max(k['gpu_completion_send_ns'] for k in d['kernel_boundaries']),last_kernel_driver_receipt_ns=max(k['driver_completion_retrieve_ns'] for k in d['kernel_boundaries']),workload_end_ns=d['workload_end_ns'],verification_ns=d['verification_ns'],final_ns=d['final_ns'],quiescent_ns=d['quiescent_ns'],host_simulation_wall_s=d['wall_seconds'],engine_events=d.get('engine_events'),correct=True,complete=True)
        workloads.append(row)
    write_csv(out/'workload-summary.csv',workloads);write_csv(out/'parity-summary.csv',parity)
    repeat={}
    for mode in ['trace','native']:
        names=[f'fir-{mode}-{i}' for i in range(1,6)]
        repeat[mode]=dict(per_cu_data_sequences_equal=all(cu_sequences[n]==cu_sequences[names[0]] for n in names),global_l2_orders=[digest(order[n]) for n in names])
        # Do not assert global FIR order equality: observed variation is evidence.
    def first_divergence(a,b):
        with gzip.open(a,'rt') as fa,gzip.open(b,'rt') as fb:
            for i,(x,y) in enumerate(zip(fa,fb),1):
                if x!=y:return dict(index=i,left=json.loads(x),right=json.loads(y))
        return None
    engine_diff={mode:first_divergence(cohort/'fir-off-1'/'engine-events.jsonl.gz',cohort/f'fir-{mode}-1'/'engine-events.jsonl.gz') for mode in ['trace','native']}
    summary=dict(authoritative_cohort=str(cohort.relative_to(ROOT)),commands=len(commands),test_outcomes=dict(Counter(t['status'] for t in tests)),parity_runs=len(parity),independent_counter_checks=len(reconciliation),fixture_exact_repeats=True,fir_repeatability=repeat,first_engine_divergences=engine_diff,raw_workload_ns=dict(times),timing_statistics={k:dict(min=min(v),max=max(v),mean=statistics.mean(v),population_stddev=statistics.pstdev(v)) for k,v in times.items()},raw_host_simulation_s=dict(host),limits=['P3 PARTIAL; no authentic far fault or hardware counters','Shadow proposals never executed; no speedup/coverage claim','Host writer overhead differs from simulated GPU service','FIR equal-time ordering/timing uncertainty remains'])
    (out/'analysis.json').write_text(json.dumps(summary,indent=2)+'\n')
    (out/'fir-per-cu-sequences.json').write_text(json.dumps(cu_sequences,indent=2)+'\n')
    print(json.dumps(summary,indent=2))
if __name__=='__main__':main()
