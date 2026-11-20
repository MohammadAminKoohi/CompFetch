#!/usr/bin/env python3
"""Reconcile saved P7B evidence. Descriptive analysis only, never predictor input."""
import argparse
import copy
from collections import Counter
import csv
import hashlib
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[1]
def load(p):return json.loads(p.read_text())
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def digest(v):return hashlib.sha256(json.dumps(v,sort_keys=True,separators=(',',':')).encode()).hexdigest()
def records(p):return [json.loads(l) for l in p.read_text().splitlines()]
def write_csv(p,rows):
    with p.open('w',newline='') as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0]));w.writeheader();w.writerows(rows)

def graph_for_comparison(raw):
    # Analysis-only alpha-renaming of observed request labels. Never reorder or
    # rewrite a captured trace and never feed this representation into MMP/replay.
    rows=copy.deepcopy(raw);labels={}
    def ident(x):
        if x is None or x.startswith('visibility-'):return x
        if x not in labels:labels[x]='request-'+str(len(labels))
        return labels[x]
    for r in rows:
        for k in ['root_request_id','request_id','related_request_id']:r[k]=ident(r[k])
        if r.get('visibility'):r['visibility']['translation_request_id']=ident(r['visibility']['translation_request_id'])
    return rows

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--b0',required=True);ap.add_argument('--b1',required=True);ap.add_argument('--out',required=True);a=ap.parse_args()
    b0,b1,out=Path(a.b0).resolve(),Path(a.b1).resolve(),Path(a.out).resolve()
    if out.exists():ap.error('preserve earlier report; choose a fresh output')
    out.mkdir(parents=True)
    c0,c1=load(b0/'commands.json'),load(b1/'commands.json')
    assert len(c0)==8 and len(c1)==16 and all(c['exit_code']==c['expected_exit_code'] for c in c0+c1)
    assert load(b0/'gate.json')['gate']=='P7B0 PASS'
    tests=[]
    for base in [b0,b1]:
        for p in sorted(base.glob('*.log')):
            for status,name in re.findall(r'^\s*--- (PASS|FAIL|SKIP): (\S+)',p.read_text(),re.M):tests.append(dict(cohort=str(base.relative_to(ROOT)),command=p.stem,test=name,status=status))
    future=[c for c in c1 if c['future_capability']]
    assert len(future)==5
    for c in future:assert c['exit_code']==1 and '--- FAIL: '+c['future_capability']+' ' in (b1/(c['label']+'.log')).read_text()
    write_csv(out/'test-results.csv',tests)
    repeat={};checks=[];handoffs=[];negative=[]
    for run in range(1,6):
        for p in sorted((b1/f'live-repeat-{run}').glob('*/capture.json')):
            d=p.parent;raw=records(d/'trace.jsonl');physical=load(d/'physical.json');state=load(d/'shadow.json');parity=load(d/'parity.json')
            assert parity['equal'] and state['complete'] and physical['Status']=='PASS' and state['state']['PPC']['Confirmed']==0
            assert physical['Final']['Found'] and physical['Final']['Page']==physical['Initial']['Page']
            for op in physical['Operations']:
                assert op['Completions']==1
                if not op['Write']:assert op['Received']==op['Expected']
            counts=Counter(r['event_type'] for r in raw)
            assert counts['visibility_failure']==0 and counts['migration_start']==0
            ev=physical['Events']
            independent={
              'demand_access':sum(e['Action']=='send' and e['Port'].endswith('.ToVectorMem') and e['Type'] in ('*mem.ReadReq','*mem.WriteReq') for e in ev),
              'remote_access':sum(e['Action']=='send' and 'RDMA' in e['Port'] and 'ToOutside' in e['Port'] and e['Type'] in ('*mem.ReadReq','*mem.WriteReq') for e in ev),
              'page_walk':sum(e['Action']=='retrieve' and e['Port']=='MMU.ToTop' and e['Type']=='*vm.TranslationReq' for e in ev),
              'pte_map':sum(e['Action']=='send' and e['Port']=='MMU.ToTop' and e['Type']=='*vm.TranslationRsp' for e in ev)}
            for k,n in independent.items():assert n==counts[k];checks.append(dict(run=run,test=d.name,event=k,physical=n,trace=counts[k],result='PASS'))
            assert not any(e['Type']=='*pagemigrationcontroller.DataPullReq' and e['Action']=='send' for e in ev)
            audit=records(d/'audit.jsonl')
            for h in [x['data'] for x in audit if x['kind']=='handoff']:
                pred=h['prediction']
                if pred['trigger_source']!='tier1_demand_visibility_fault':continue
                fault=raw[pred['event_id']-1];batch=h['ppc']
                assert fault['event_type']=='visibility_fault' and pred['visibility']==fault['visibility']
                for k in ['gpu_id','sm_id','process_id','request_id','vpn','sim_time_s']:assert pred[k]==fault[k]
                assert batch['RequestID']==pred['request_id'] and batch['Sequence']==pred['event_id']
                pages=[pred['initiating']]+pred['candidates'];assert len(batch['Entries'])==len(pages)
                for candidate,decision in zip(pages,batch['Entries']):
                    assert decision['Request']['Page']['VPN']==candidate['vpn'] and decision['Request']['Reported']==candidate['estimated_accesses']
                    if candidate['estimated_accesses'] is not None:assert decision['UsedRequesterEstimate']==candidate['estimated_accesses']
                handoffs.append(dict(run=run,test=d.name,root=fault['root_request_id'],request=pred['request_id'],event=pred['event_id'],proof=pred['visibility'],prediction=pred,ppc=batch))
            row=dict(run=run,end_ns=parity['end_ns'],engine_events=parity['engine_events'],counts=dict(counts),trace_sha256=sha(d/'trace.jsonl'),frames_sha256=sha(d/'frames.jsonl'),audit_sha256=sha(d/'audit.jsonl'),causal_graph_digest=digest(graph_for_comparison(raw)))
            repeat.setdefault(d.name,[]).append(row)
        for p in sorted((b1/f'live-repeat-{run}').glob('*/negative.json')):
            n=load(p);assert n['expected_negative'] and n['complete_capture'] and n['service']['Pending']==n['service']['Waiters']==0
            assert n['physical']['Status']=='EXPECTED_NEGATIVE' and n['physical']['Final']['Found'] and n['physical']['Final']['Page']==n['physical']['Initial']['Page']
            assert n['physical']['Operations'][-1]['Completions']==1 and n['physical']['Operations'][-1]['Received'] is None
            negative.append(dict(run=run,test=p.parent.name,fault=n['fault']['Fault'],root=n['fault']['RespondTo'],complete_trace=True,failed_demand=True,owner=n['physical']['Final']['Page']['DeviceID']))
    stability={}
    for name,rows in repeat.items():
        assert len(rows)==5 and all(x['counts']==rows[0]['counts'] for x in rows)
        assert len({x['end_ns'] for x in rows})==1
        stability[name]=dict(raw_trace_identical=len({x['trace_sha256'] for x in rows})==1,causal_graph_and_time_identical=len({x['causal_graph_digest'] for x in rows})==1,raw_times_ns=[x['end_ns'] for x in rows],raw_engine_events=[x['engine_events'] for x in rows],engine_event_count_equal=len({x['engine_events'] for x in rows})==1)
    assert all(v['causal_graph_and_time_identical'] for v in stability.values()),'investigate actual input sequence difference; never sort it away'
    counted=[h for h in handoffs if h['test']=='TestP7B1CountedOriginalHandoff'];assert len(counted)==5
    assert all(h['prediction']['initiating']['estimated_accesses']==4 and h['prediction']['candidates'] for h in counted)
    write_csv(out/'counter-reconciliation.csv',checks)
    write_csv(out/'negative-demands.csv',negative)
    (out/'repeatability.json').write_text(json.dumps(dict(raw=repeat,comparison=stability,note='Raw IDs preserved. Alpha-renaming is analysis only; no trace/prediction/replay input changed.'),indent=2)+'\n')
    (out/'original-handoffs.json').write_text(json.dumps(handoffs,indent=2)+'\n')
    p7=load(b1/'p7-summary/analysis.json')
    cases=[
      ('01','LocalFirstRemoteSubsequent','owner locally ready'),('02','LocalFirstRemoteSubsequent','one typed timed remote service'),('03','LocalFirstRemoteSubsequent','ready follow-up, no new fault'),('04','FailureAndPermissions','explicit correlated checked GPU failure'),('05','SharedCUsAndIndependentGPUs','authentic two CU roots and real MSHR merge'),('06','SharedCUsAndIndependentGPUs','independent GPU2/3 readiness'),('07','BackpressureAndUnrelatedProgress','bounded full queue; unrelated progress; MMU unit sender pressure'),('08','TestDemandVisibilityTLBStaleToken','matching-ID stale token rejected; current request survives'),('09','PendingLifecycleRejectsWithoutMutation','unsafe lifecycle rejected, not implicitly quiesced'),('10','DirtyOwnerWriteRemoteRead/FailureAndPermissions','dirty bytes and cold/cached permission denial'),('11','StrictTraceEvidence','v1/v2 strict proof, nested mandatory fields'),('12','CountedOriginalHandoff','actual estimate4/provenance/original Prediction into PPC'),('13','all live fixtures','exact per-run full live/offline audit/state'),('14','OnOffDeterministic/EnabledShadowNoninterference','OFF unchanged; ON service cost, shadow no physical action'),('15','TestDemandVisibilityHardResourceLimitsAndEarlySeal','queue/ledger bounds; no failed-service leak; guarded reset'),('16','ActualCrossPIDEqualVA/LifecycleAndColdReset','native PID isolation; cold-only generation advancement'),('17','LocalFirstRemoteSubsequent','Tier1 PASS; paper far fault unavailable'),('18','p7-regression','all prior phases/full modules/FIR and independent counters'),('19','live-repeat1..5/state-repeat/races','five separate runs, same-time admission, races'),('20','separate tagged future commands','expected capability failures retained; not counted as implemented')]
    write_csv(out/'b1-case-matrix.csv',[dict(case='B1-'+n,result='PASS (scoped contract)',test=t,explanation=e,command_metadata=str((b1/'commands.json').relative_to(ROOT))) for n,t,e in cases])
    summary=dict(b0='PASS',b1='PASS — limited stationary Tier-1 demand visibility',b0_commands=len(c0),b1_top_level_commands=len(c1),p7_nested_commands=p7['commands'],future_capability_failures=5,p7_expected_incomplete_cli=1,complete_scoped_captures=sum(map(len,repeat.values())),negative_captures=len(negative),native_original_handoffs=len(handoffs),counted_handoffs=len(counted),scoped_independent_counter_checks=len(checks),p7_parity_captures=p7['parity_runs'],p7_independent_counter_checks=p7['independent_counter_checks'],repeatability=stability,fir_raw_ns=p7['raw_workload_ns'],p3='PARTIAL',phase8='NOT READY / NOT STARTED')
    (out/'analysis.json').write_text(json.dumps(summary,indent=2)+'\n')
    print(json.dumps({k:v for k,v in summary.items() if k!='repeatability'},indent=2))

if __name__=='__main__':main()
