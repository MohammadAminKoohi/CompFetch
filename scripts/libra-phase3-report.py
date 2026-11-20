#!/usr/bin/env python3
"""Reconcile fresh Phase 3 evidence; no prediction or performance fitting."""
import argparse
import csv
import gzip
import hashlib
import importlib.util
import itertools
import json
from pathlib import Path
import statistics

SPEC=importlib.util.spec_from_file_location('descriptive',Path(__file__).with_name('libra-trace-analyze.py'))
ANALYSIS=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(ANALYSIS)
def load(p):return json.loads(p.read_text())
def records(p):return [json.loads(s) for s in p.open()]
def normalize(rows):
    ids={};pids={};out=[]
    for r in rows:
        r=dict(r)
        for key in ['request_id','root_request_id','related_request_id']:
            v=r[key]
            if v is not None:
                if v not in ids:ids[v]=str(len(ids)+1)
                r[key]=ids[v]
        pid=r['process_id']
        if pid not in pids:pids[pid]=len(pids)+1
        r['process_id']=pids[pid];out.append(r)
    return out

def difference(a,b):
    for i,(x,y) in enumerate(itertools.zip_longest(a,b)):
        if x!=y:return dict(index=i,first=x,other=y)
    return None

def sequences(rows,kind):
    out={}
    for r in rows:
        select=r['event_type']=='demand_access' and r['access_path']!='instruction'
        if kind=='ll':select=r['event_type']=='tlb_miss' and r['source_tlb_level']=='L2' and r['access_path']!='instruction'
        if select:out.setdefault(f"{r['gpu_id']}:{r['sm_id']}",[]).append([r['vpn'],r['access_path'],r['is_write']])
    return out

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--root',default='results/libra/p03');args=ap.parse_args();root=Path(args.root);v=root/'validated-metadata'
    commands=load(v/'commands.json');assert len(commands)==31 and all(c['exit_code']==0 for c in commands)
    report={'gate':'P3 PARTIAL — Trace collection works; far-fault trigger unavailable.','far_fault_subgate':'BLOCKED — Authentic far-fault trigger unavailable','commands':commands,'controlled':{},'benchmarks':{},'repeatability':{}}
    for case in ['local','cached','lower_hit','separate','multiple_pages','shared','remote','migration','invalidation']:
        pairs=[];traces=[]
        for i in range(1,6):
            folder=v/f'controlled-{i}';name='TestP3Controlled_'+case
            off=load(folder/(name+'-off.json'));on=load(folder/(name+'-on.json'))
            assert on['Summary']['complete'] and not on['Summary']['unattributed']
            assert off['Counts']==on['Counts'] and off['DataHash']==on['DataHash'] and off['Completions']==on['Completions']
            assert all(on['Summary']['recorded_counts'].get(k,0)==n for k,n in on['Counts'].items() if not k.startswith('L2_'))
            rows=records(folder/(name+'-on.jsonl'));traces.append(normalize(rows))
            pairs.append(dict(run=i,off_ns=off['EndNS'],on_ns=on['EndNS'],off_events=off['Events'],on_events=on['Events'],counts=on['Counts'],recorded=on['Summary']['recorded'],completions=on['Completions'],data_hash=on['DataHash']))
        report['controlled'][case]=dict(pairs=pairs,first_trace_sha256=hashlib.sha256(json.dumps(traces[0],sort_keys=True).encode()).hexdigest(),normalized_differences_vs_first=[difference(traces[0],x) for x in traces[1:]])
    assert all(x is None for x in report['controlled']['local']['normalized_differences_vs_first'])
    for label in [f'fir-{i}-on' for i in range(1,6)]+['transpose-on','bfs-on']:
        j=load(v/label/'run.json');assert j['correct'] and j['trace']['complete'] and j['trace']['unattributed']==0
        s=ANALYSIS.analyze(v/label/'trace.jsonl');assert s['events']==j['trace']['recorded'] and dict(s['event_counts'])==j['trace']['recorded_counts']
        (v/label/'analysis.json').write_text(json.dumps(s,indent=2)+'\n')
        report['benchmarks'][label]={'run':j,'analysis':s}
    fir=[records(v/f'fir-{i}-on/trace.jsonl') for i in range(1,6)]
    report['repeatability']['fir_normalized_record_differences_vs_first']=[difference(normalize(fir[0]),normalize(r)) for r in fir[1:]]
    for kind in ['data','ll']:
        seq=[sequences(r,kind) for r in fir]
        report['repeatability']['fir_'+kind+'_per_cu_differences']=[difference(sorted(seq[0].items()),sorted(s.items())) for s in seq[1:]]
    event_diffs=[]
    for i in range(2,6):
        with gzip.open(v/'fir-1-on/engine-events.jsonl.gz','rt') as a,gzip.open(v/f'fir-{i}-on/engine-events.jsonl.gz','rt') as b:
            for n,(x,y) in enumerate(itertools.zip_longest(a,b)):
                if x!=y:event_diffs.append(dict(run=i,index=n,first=json.loads(x) if x else None,other=json.loads(y) if y else None));break
    report['repeatability']['engine_differences']=event_diffs
    for mode in ['off','on']:
        runs=[load(v/f'fir-{i}-{mode}/run.json') for i in range(1,6)];values=[r['workload_end_ns'] for r in runs]
        report['repeatability']['fir_'+mode]=dict(raw_ns=values,min_ns=min(values),max_ns=max(values),mean_ns=statistics.mean(values),population_stddev_ns=statistics.pstdev(values),wall_seconds=[r['wall_seconds'] for r in runs],engine_counts=[r['engine_events'] for r in runs])
    bounded=load(root/'bounded-record-limit-final/run.json');assert bounded['trace']['recorded']==1 and bounded['trace']['truncated'] and not bounded['trace']['complete']
    report['bounded_output']=bounded
    (root/'analysis.json').write_text(json.dumps(report,indent=2)+'\n')
    with (root/'benchmark-summary.csv').open('w',newline='') as f:
        w=csv.writer(f)
        w.writerow(['run','trace','input_size','gpus','page_bytes','schema_version','events','cus','last_level_misses','genuine_far_faults','correct','complete','workload_end_ns'])
        for label,b in report['benchmarks'].items():
            r=b['run'];a=b['analysis']
            w.writerow([label,str(v/label/'trace.jsonl'),r['size'],a['gpu_count'],r['page_bytes'],r['schema_version'],a['events'],a['cu_count'],a['last_level_misses'],'unavailable',r['correct'],r['trace']['complete'],r['workload_end_ns']])
    print(report['gate'])
    for name,b in report['benchmarks'].items():
        a=b['analysis'];print(name,a['events'],a['gpu_count'],a['cu_count'],a['last_level_misses'],b['run']['workload_end_ns'])
    for mode in ['off','on']:print('FIR',mode,report['repeatability']['fir_'+mode])
    print('Per-CU LL sequence differences:',report['repeatability']['fir_ll_per_cu_differences'])

if __name__=='__main__':main()
