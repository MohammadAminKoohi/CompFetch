#!/usr/bin/env python3
"""Reconcile offline Phase6 evidence; no prediction, policy fitting or simulation."""
import argparse
import csv
import hashlib
import json
from pathlib import Path

def load(p):return json.loads(p.read_text())
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def tests(p):
    records=[json.loads(x) for x in p.read_text().splitlines()]
    assert not any(r['Action'] in ['fail','skip'] for r in records),p
    return sorted((r['Package'],r['Test']) for r in records if r['Action']=='pass' and 'Test' in r)
def table(path,rows):
    with path.open('w',newline='') as f:
        if not rows:return
        w=csv.DictWriter(f,fieldnames=list(rows[0]));w.writeheader();w.writerows(rows)
def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--root',default='results/libra/p06');ap.add_argument('--cohort',default='validated-authoritative');args=ap.parse_args();root=Path(args.root);v=root/args.cohort
    commands=load(v/'commands.json')
    if len(commands)<64 and (root/'supplemental-budget-commands.json').exists():commands+=load(root/'supplemental-budget-commands.json')
    assert len(commands)==64 and all(c['exit_code']==c['expected_exit'] for c in commands)
    sets=[tests(v/f'focused-{i}.log') for i in range(1,6)];assert all(s==sets[0] for s in sets)
    matrix=[dict(package=p,test=t,result='PASS',uncached_repetitions=5) for p,t in sets[0]];table(root/'test-matrix.csv',matrix)
    required=[]
    for i in range(1,17):
        names=[t for _,t in sets[0] if t.startswith(f'TestP6C{i:02d}') and '/' not in t];assert names,(i,names)
        required.append(dict(scenario=f'P6-C{i:02d}',tests=';'.join(names),result='PASS',repetitions=5))
    table(root/'connection-matrix.csv',required)
    cli_hashes={name:sha(v/'cli-repeat-1'/name) for name in ['metrics.json','audit.jsonl','effective-config.json']}
    for i in range(2,6):
        for name,h in cli_hashes.items():assert sha(v/f'cli-repeat-{i}'/name)==h,(i,name)
    real=[];synthetic=[];policies=[];scores=[]
    results={d.name:load(d/'metrics.json') for d in sorted(v.iterdir()) if d.is_dir() and (d/'metrics.json').exists()}
    for label,r in results.items():
        assert r['complete'] and r['status']!='FAIL'
        e,p=r['estimator'],r['ppc'];assert e['Observations']==sum(e[k] for k in ['Admitted','UnknownOwner','Remote','Unmonitored','Duplicate','Rejected']);assert e['RoutedUnits']==sum(e[k] for k in ['PendingUnits','SampledUnits','DroppedUnits','OverflowUnits']);assert e['SampledUnits']==e['AppliedDelta']+e['SaturationLost'];assert p['Proposals']==sum(p[k] for k in ['Confirmed','Failed','TimedOut','Cancelled','Pending']);assert p['Evaluations']==sum(p[k] for k in ['Proposals','NoOps','Defers','Rejects'])
        for model,s in r['candidate_diagnostics'].items():
            assert s['Offered']==s['UniqueEpisodes']+s['RepeatedOverlaps'];assert s['UniqueEpisodes']==s['Scored']+s['Censored'];assert s['Scored']==s['Hits']+s['NeverUsed']
            scores.append(dict(run=label,evidence_class=r['evidence_class'],mode=r['mode'],model=model,budget=r['config']['candidate_budget'],window=r['config']['future_window_events'],offered=s['Offered'],episodes=s['UniqueEpisodes'],overlap_repeats=s['RepeatedOverlaps'],scored=s['Scored'],hits=s['Hits'],never=s['NeverUsed'],censored=s['Censored'],future_hit_fraction=s['future_hit_fraction'],wilson95=json.dumps(s['wilson95_descriptive'])))
        if label.startswith(('obs-','stock-','sensitivity-','proxy-')) and label!='stock-controlled-migration':
            assert r['trace']['stock_trigger_events']==0
            if label.startswith(('obs-','stock-')):assert not r['handoffs'] and r['status']=='INSUFFICIENT_TRIGGER_EVIDENCE'
            if label.startswith('sensitivity-'):
                assert p['Proposals']==0 and all(h['prediction']['initiating']['estimated_accesses'] is None for h in r['handoffs'])
            known=sum(h['prediction']['initiating'] is not None and h['prediction']['initiating']['estimated_accesses'] is not None for h in r['handoffs'])
            reasons={}
            for h in r['handoffs']:
                for d in h['ppc']['Entries']: reasons[d['Reason']]=reasons.get(d['Reason'],0)+1
            real.append(dict(known_count_requests=known,defer_reasons=json.dumps(reasons,sort_keys=True),run=label,evidence_class=r['evidence_class'],mode=r['mode'],trigger=r['config']['trigger'],evidence=r['config']['estimator_evidence'],records=r['trace']['records'],L2=r['trace']['l2_misses'],data_learning=r['trace']['learned'],stock_triggers=0,requests=r['trace']['prediction_requests'],candidates=r['trace']['candidates'],proposals=p['Proposals'],defers=p['Defers'],admitted=e['Admitted'],remote_excluded=e['Remote'],unknown_owner=e['UnknownOwner'],sampled_units=e['SampledUnits'],status=r['status']))
        if label.startswith('synthetic-'):
            s=r['candidate_diagnostics']['libra'];synthetic.append(dict(run=label,evidence_class='synthetic_unit',mode=r['mode'],learning_contexts=len(r['mmat']),offered_triggers=len(r['handoffs']),requests=sum(not h['prediction']['suppressed'] for h in r['handoffs']),suppressed=sum(h['prediction']['suppressed'] for h in r['handoffs']),candidates=s['Offered'],scored=s['Scored'],hits=s['Hits'],censored=s['Censored'],future_hit_fraction=s['future_hit_fraction'],oracle_cost=r['oracle_minimum_cost']))
        assumptions=[]
        for policy,m in (r['analytical_policies'] or {}).items():
            assert m['Demands']==m['Reads']+m['Writes']==m['Local']+m['Remote']+m['UnknownOwner'];assert m['MigrationBytes']==4096*m['Migrations'];assert m['MappingIntentions']==m['DemandMappingIntentions']+m['PrefetchMappingIntentions'];assert len(m['InitialHash'])==64;assumptions.append(m['InitialHash'])
            cost=r['config']['costs'];expected=m['Remote']*cost['Remote']['Value']+m['Migrations']*cost['Migration']['Value'];assert str(expected)==m['modeled_remote_plus_migration_cost']
            policies.append(dict(run=label,evidence_class='analytical_counterfactual',mode=r['mode'],policy=policy,scenario_hash=m['InitialHash'],demands=m['Demands'],remote=m['Remote'],local=m['Local'],writes=m['Writes'],migrations=m['Migrations'],bytes=m['MigrationBytes'],demand_mapping_intentions=m['DemandMappingIntentions'],PPC_mapping_intentions=m['PrefetchMappingIntentions'],capacity_rejected=m['CapacityRejected'],deferred=m['Deferred'],cost=m['modeled_remote_plus_migration_cost'],unit=m['Unit'],cost_provenance=m['CostEvidence']))
        if assumptions:assert len(set(assumptions))==1
        assert sum(1 for _ in (v/label/'audit.jsonl').open())==r['output_records']
    table(root/'trace-summary.csv',real);table(root/'synthetic-summary.csv',synthetic);table(root/'policy-summary.csv',policies);table(root/'prediction-summary.csv',scores)
    assert results['budget-sensitivity-1']['config']['components']['MMP']['DepthThresholdPercent']==100
    assert results['budget-sensitivity-2']['config']['components']['MMP']['DepthThresholdPercent']==50
    fig=results['figure8']['handoffs'][0];assert [c['vpn'] for c in fig['prediction']['candidates']]==[0xa3,0xa4,0xa6];assert all(d['UsedRequesterEstimate']==28 for d in fig['ppc']['Entries'])
    coordination=results['synthetic-K-connected-coordination'];assert coordination['ppc']['Confirmed']==1 and coordination['analytical_policies']['libra']['modeled_remote_plus_migration_cost']=='4648'
    bad=results['synthetic-J-stale-stride-adversarial']['candidate_diagnostics'];assert bad['libra']['future_hit_fraction']<bad['next_page']['future_hit_fraction']
    for label in ['reject-genuine-trigger','reject-output-limit']:
        marker=load(v/label/'run.json');assert not marker['complete'] and marker['status']=='FAIL' and not (v/label/'metrics.json').exists()
    fir=[]
    for i in range(1,6):
        r=results[f'sensitivity-fir-{i}-on'];sequence={}
        for f in r['causal_forecasts']:
            if f['model']!='libra':continue
            e=f['event'];key=f"{e['gpu_id']}/{e['sm_id']}/{e['process_id']}";sequence.setdefault(key,[]).append(dict(vpn=e['vpn'],candidates=f['candidates']))
        trace=Path(r['config']['trace']);rows=[json.loads(line) for line in trace.open()];manifest=load(Path(r['config']['manifest']))
        fir.append(dict(run=i,per_CU_prediction_sequence=sequence,global_event_time_identity_sha256=hashlib.sha256(json.dumps([(x['event_id'],x['sim_time_s'],x['event_type'],x['gpu_id'],x['sm_id'],x['request_id']) for x in rows]).encode()).hexdigest(),input_workload_metadata_ns=manifest['workload_end_ns']))
    fir_same=all(f['per_CU_prediction_sequence']==fir[0]['per_CU_prediction_sequence'] for f in fir)
    analysis=dict(phase=6,gate='P6 PASS — Offline shadow replay validated',final_cohort=args.cohort,commands=len(commands),expected_rejections=sum(c['expected_exit']!=0 for c in commands),test_results=len(sets[0]),test_repetitions=5,mandatory=required,successful_CLI_runs=len(results),CLI_five_repetitions_byte_identical=cli_hashes,figure8=fig,synthetic=synthetic,trace_results=real,policy_results=policies,FIR_runs=fir,FIR_per_CU_predictions_equal=fir_same,genuine_far_faults_available=False,active_simulator_operations=0,notes=['Scoring horizon is selected L2 observations, not all demand/retired instructions.','Candidate episodes suppress overlapping repeats; tail windows are censored.','Oracle is an exact simplified remote-plus-move cost minimum only within supported capacity conditions.','Native trigger absence is insufficient evidence, not poor LIBRA performance.'])
    (root/'analysis.json').write_text(json.dumps(analysis,indent=2)+'\n')
    print(analysis['gate']);print('Commands:',len(commands),'named tests/subtests:',len(sets[0]),'x5; P6-C01..C16 PASS');print('Successful CLI runs:',len(results),'expected rejection checks:',analysis['expected_rejections']);print('FIR per-CU prediction sequences equal:',fir_same);print('CLI metrics, audit and config byte-identical in all five repeats')
if __name__=='__main__':main()
