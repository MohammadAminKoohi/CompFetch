#!/usr/bin/env python3
"""Reconcile Phase 5 connected tests and evidence, without policy replay/cost fitting."""
import argparse
import csv
import hashlib
import json
from pathlib import Path


def load(p):
    return json.loads(p.read_text())


def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def passes(p):
    rows = [json.loads(line) for line in p.read_text().splitlines()]
    assert not any(r['Action'] in ['fail', 'skip'] for r in rows)
    return sorted((r['Package'], r['Test']) for r in rows if r['Action'] == 'pass' and 'Test' in r)


def reconcile(j):
    e, p = j['Estimator'], j['PPC']
    assert e['Observations'] == sum(e[k] for k in ['Admitted', 'UnknownOwner', 'Remote', 'Unmonitored', 'Duplicate', 'Rejected'])
    assert e['RoutedUnits'] == sum(e[k] for k in ['PendingUnits', 'SampledUnits', 'DroppedUnits', 'OverflowUnits'])
    assert e['SampledUnits'] == e['AppliedDelta'] + e['SaturationLost']
    assert e['SampleInputs'] == sum(e[k] for k in ['Samples', 'EarlySamples', 'StaleSamples', 'DuplicateSamples', 'SampleRejected'])
    assert p['Proposals'] == sum(p[k] for k in ['Confirmed', 'Failed', 'TimedOut', 'Cancelled', 'Pending'])
    assert p['Evaluations'] == sum(p[k] for k in ['Proposals', 'NoOps', 'Defers', 'Rejects'])


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--root', default='results/libra/p05')
    ap.add_argument('--cohort', default='validated-complete')
    args = ap.parse_args()
    root = Path(args.root)
    v = root / args.cohort
    commands = load(v / 'commands.json')
    assert len(commands) == 15 and all(c['exit_code'] == 0 for c in commands)
    pure = passes(v / 'focused-pure.log')
    connection_sets = [passes(v / f'connections-{i}.log') for i in range(1, 6)]
    assert all(s == connection_sets[0] for s in connection_sets)
    matrix = [(pkg, name, 'PASS', 1) for pkg, name in pure] + [(pkg, name, 'PASS', 5) for pkg, name in connection_sets[0]]
    with (root / 'test-matrix.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['package', 'test', 'result', 'uncached_repetitions'])
        w.writerows(matrix)
    names = [name for _, name in connection_sets[0]]
    mandatory = {}
    for i in range(1, 11):
        matching = [n for n in names if n.startswith(f'TestConnection{i:02d}') and '/' not in n]
        assert len(matching) == 1
        mandatory[str(i)] = dict(test=matching[0], result='PASS', repetitions=5)
    files = sorted((v / 'connections-1').glob('*.json'))
    for p in files:
        reconcile(load(p))
        for i in range(2, 6):
            other = v / f'connections-{i}' / p.name
            assert other.exists() and sha(p) == sha(other), ('nondeterministic artifact', other)
    fig = load(v / 'connections-1/TestConnection01Figure8Bridge.json')['Extra']
    assert fig['prediction']['initiating']['vpn'] == 0xa2
    assert [c['vpn'] for c in fig['prediction']['candidates']] == [0xa3, 0xa4, 0xa6]
    assert len(fig['ppc']['Entries']) == 4
    live = load(v / 'connections-1/TestConnection02LiveMonitorPath.json')
    assert live['Estimator']['SampledUnits'] == 28 and live['Estimator']['Samples'] == 7
    for entry in [live['Extra']['prediction']['initiating']] + live['Extra']['prediction']['candidates']:
        assert entry['estimated_accesses'] == 28 and entry['estimate_evidence']['token']['monitor_vpn'] == 100
    cross = load(v / 'connections-1/TestConnection04CrossGPUCoordination.json')['Extra']
    move = cross['ppc']['Entries'][0]
    assert move['Action'] == 'migrate' and move['From'] == 1 and move['To'] == 2 and move['Benefit'] == '8880'
    report = dict(phase=5, gate='P5 PASS — standalone estimator, MMP handoff, and PPC decisions validated', commands=commands, pure_named_tests=len(pure), connection_named_tests=len(connection_sets[0]), failed_tests=0, skipped_tests=0, connection_repetitions=5, mandatory_scenarios=mandatory, identical_machine_readable_artifacts=len(files), figure8=fig, live_monitor_handoff=live, cross_gpu=cross, real_unknown={}, real_proxy={}, scientific_classification=['unit/synthetic logical outcomes', 'offline observed demand proxy', 'timed original baseline regressions only'], genuine_far_faults_available=False, active_prefetch_operations=0)
    for workload in ['fir-1-on', 'transpose-on', 'bfs-on']:
        unknown = load(v / f'connections-1/TestConnection03ActualTraceUnknown_{workload}.json')
        assert unknown['PPC']['Proposals'] == 0
        for handoff in unknown['Extra']['Handoffs']:
            pred = handoff['prediction']
            assert all(x['estimated_accesses'] is None for x in [pred['initiating']] + pred['candidates'])
            assert all(d['Action'] == 'defer' and d['Reason'] == 'insufficient_requester_estimate' for d in handoff['ppc']['Entries'])
        report['real_unknown'][workload] = dict(counts=unknown['Extra']['Summary'], ppc=unknown['PPC'])
        proxy = load(v / f'connections-1/TestRealTraceProxyAdmission_{workload}.json')
        assert proxy['PPC']['Proposals'] == 0
        probe=proxy['Extra']['Probe']
        assert probe['prediction']['trigger_source']=='synthetic'
        assert probe['prediction']['initiating']['estimated_accesses'] is not None
        assert probe['prediction']['initiating']['estimate_evidence']['label']=='tier1_observed_demand_proxy'
        report['real_proxy'][workload] = dict(counts=proxy['Extra']['Summary'], estimator=proxy['Estimator'], ppc=proxy['PPC'], synthetic_post_trace_handoff_probe=probe)
    report['disabled_archived_phase4_byte_identical'] = load(v / 'connections-1/TestDisabledTraceMatchesRecordedPhase4.json')['Extra']
    (root / 'analysis.json').write_text(json.dumps(report, indent=2) + '\n')
    with (root / 'connection-summary.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['scenario', 'test', 'result', 'uncached_repetitions'])
        for i, row in mandatory.items():
            w.writerow([i, row['test'], row['result'], row['repetitions']])
    with (root / 'trace-summary.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['trace', 'L2_misses', 'data_learning', 'unknown_handoff_pages', 'unknown_proposals', 'proxy_observations', 'proxy_admitted', 'proxy_unknown_owner', 'proxy_remote', 'proxy_unmonitored', 'proxy_samples', 'proxy_sampled_units'])
        for name, data in report['real_unknown'].items():
            e = report['real_proxy'][name]['estimator']
            w.writerow([name, data['counts']['l2_misses'], data['counts']['learned'], data['ppc']['InputPages'], data['ppc']['Proposals'], e['Observations'], e['Admitted'], e['UnknownOwner'], e['Remote'], e['Unmonitored'], e['Samples'], e['SampledUnits']])
    print(report['gate'])
    print('Pure named tests/subtests:', len(pure), '; connected:', len(connection_sets[0]), 'x 5; all 10 mandatory scenarios PASS')
    print('Byte-identical connection artifacts:', len(files), 'in all five runs')
    print('Live request:', live['Extra']['prediction']['request_id'], '; 7 x 4 = 28 on initiating and all candidates')
    print('Cross-GPU proposal:', move['From'], '->', move['To'], 'benefit', move['Benefit'], 'ns; owner unchanged until explicit offline outcome')


if __name__ == '__main__':
    main()
