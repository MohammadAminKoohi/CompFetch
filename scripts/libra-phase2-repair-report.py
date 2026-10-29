#!/usr/bin/env python3
"""Derive Phase 2R results from fresh evidence; never alter Phase 2 evidence."""
import argparse
import gzip
import itertools
import json
from pathlib import Path
import re
import statistics


def load(p):
    return json.loads(p.read_text())


def stats(values):
    return dict(raw_ns=values, min_ns=min(values), max_ns=max(values),
                mean_ns=statistics.mean(values), population_stddev_ns=statistics.pstdev(values))


def delta(op):
    return round(op['CompleteNS'] - op['AdmitNS'], 6)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--root', default='results/libra/p02-repair')
    args = ap.parse_args()
    root = Path(args.root)
    runs = root / 'revalidation'
    commands = load(runs / 'commands.json')
    assert all(r['exit_code'] == 0 for r in commands), 'fresh revalidation failed; no successful calibration claim'
    repeated = load(root / 'repeat-commands.json')
    assert len(repeated) == 15 and all(r['exit_code'] == 0 for r in repeated)
    summary = {'gate': 'P2R CORE PASS — Tier-1 limitations remain', 'page_bytes': 4096,
               'repairs': {'R1': 'PASS', 'R2': 'PASS', 'R3': 'PASS', 'R4': 'BLOCKED safe reclamation', 'R5': 'BLOCKED repeated migration; pinning preserved'},
               'experiments': {}, 'commands': commands, 'repeat_commands': repeated}
    for case in 'ABCDEFGHI':
        label = 'p2' + case.lower()
        files = sorted((runs / label).glob('*.json'))
        assert files
        if case == 'H':
            raw = load(files[0])
            assert raw['go_test_failed'] is False
            assert raw['partial_allocation']['unreturned_mapping_found'] is False
            summary['experiments'][case] = {'status': 'PASS rollback and explicit OOM; BLOCKED fallback/reclamation', 'raw': str(files[0]), 'timing': 'functional allocator fixture; not simulated time', 'details': raw}
            continue
        cases = []
        for f in files:
            j = load(f)
            assert not j['Failures']
            assert j['PageBytes'] == 4096
            assert j['Status'] == ('BLOCKED' if case == 'G' else 'PASS')
            assert all(o['Completions'] == 1 for o in j['Operations'])
            migrations = sum(e['Type'] == '*vm.PageMigrationReqToDriver' and e['Action'] == 'send' for e in j['Events'])
            cases.append({'name': j['Test'], 'raw': str(f), 'status': j['Status'],
                          'initial': j['Initial'], 'final': j['Final'], 'metrics': j['Metrics'],
                          'migration_count': migrations, 'completion_count': sum(o['Completions'] for o in j['Operations'])})
        summary['experiments'][case] = cases
    supplemental = load(runs / 'p2e-mmu-contract/TestP2E_MMUQueue.json')
    assert supplemental['Status'] == 'PASS' and not supplemental['Failures']
    done = next(e['NS'] for e in supplemental['Events'] if e['Action'] == 'send' and e['Type'] == '*pagemigrationcontroller.PageMigrationRspFromPMC')
    summary['supplemental'] = {'status': 'PASS', 'demand_complete_ns': supplemental['Operations'][0]['CompleteNS'], 'pmc_complete_ns': done,
                               'mmu_responses': [e for e in supplemental['Events'] if e['Port'] == 'MMU.ToTop' and e['Action'] == 'send' and e['Type'] == '*vm.TranslationRsp']}
    timing = {}
    fir = []
    for i in range(1, 6):
        text = (runs / f'fir2-{i}.log').read_text()
        assert 'Passed!' in text
        fir.append({k: round(float(v)*1e9, 6) for k, v in re.findall(r'(\w+_seconds)=([0-9.]+)', text)})
    timing['fir_individual'] = fir
    timing['fir_workload'] = stats([j['workload_end_seconds'] for j in fir])
    for c in 'ABC':
        data = [load(runs / f'p2{c.lower()}-{i}/TestP2{c}.json') for i in range(1, 6)]
        assert all(j['Status'] == 'PASS' and not j['Failures'] for j in data)
        timing[c] = {'final': stats([j['Metrics']['final_simulated_ns'] for j in data]),
                     'first_access': stats([delta(j['Operations'][0]) for j in data]),
                     'admissions_ns': [[round(o['AdmitNS'],6) for o in j['Operations']] for j in data],
                     'latencies_ns': [[delta(o) for o in j['Operations']] for j in data]}
    a = load(runs / 'p2a-1/TestP2A.json')
    b = load(runs / 'p2b-1/TestP2B.json')
    increments = [round(delta(y)-delta(x),6) for x,y in zip(a['Operations'][:64], b['Operations'])]
    assert len(set(increments[1:])) == 1 and increments[1] > 0
    moves = [load(runs / f'p2c-{i}/TestP2C.json') for i in range(1,6)]
    costs = [round(j['Metrics']['migration_full_control_ns'],6) for j in moves]
    summary['calibration'] = {'scope': 'serialized GPU-resident 4096-byte page; 64-byte cold-line reads; no authoritative LIBRA/PPC calibration',
       'local_first_ns': delta(a['Operations'][0]), 'local_steady_ns': sorted(set(delta(o) for o in a['Operations'][1:64])),
       'remote_first_ns': delta(b['Operations'][0]), 'remote_steady_ns': sorted(set(delta(o) for o in b['Operations'][1:])),
       'incremental_remote_ns': increments, 'full_control_ns': stats(costs),
       'pmc_timer_ns': [round(j['Metrics']['pmc_timer_ns'],6) for j in moves],
       'triggering_access_ns': [round(j['Metrics']['migration_trigger_access_ns'],6) for j in moves],
       'break_even_accesses': [c/increments[1] for c in costs], 'actual_migration_payload_bytes': [j['Metrics']['migration_copy_bytes'] for j in moves],
       'numerator': 'MMU migration send through final driver RDMA restart ACK', 'denominator': 'remote-local CU response latency for matched distinct cold cache lines with warm translation'}
    observed = []
    for i in range(1,6):
        j = load(runs / f'fir-observed-{i}/fir.json')
        observed.append({'run': i, 'workload_ns': j['workload_end_ns'], 'verification_ns': round(j['verification_ns'],6),
            'commands': sorted([{'type': t['what'], 'start_ns': round(t['start_time']*1e9,6), 'end_ns': round(t['end_time']*1e9,6)} for t in j['tasks'] if t['kind']=='Driver Command'],key=lambda t:t['start_ns']),
            'launch_sends': [e for e in j['ports'] if e['Port']=='Driver.ToGPUs' and e['Action']=='send' and e['Type']=='*protocol.LaunchKernelReq'], 'event_count': j['event_count']})
    timing['fir_observed'] = observed
    differences = []
    for i in range(2,6):
        with gzip.open(runs / 'fir-observed-1/events.jsonl.gz','rt') as x, gzip.open(runs / f'fir-observed-{i}/events.jsonl.gz','rt') as y:
            for k,(a_line,b_line) in enumerate(itertools.zip_longest(x,y)):
                if a_line!=b_line:
                    differences.append({'run':i,'index':k,'first':json.loads(a_line) if a_line else None,'other':json.loads(b_line) if b_line else None});break
    timing['event_differences'] = differences
    summary['timing'] = timing
    (root / 'analysis.json').write_text(json.dumps(summary,indent=2)+'\n')
    print(summary['gate'])
    print('FIR workload ns:', timing['fir_workload'])
    print('Migration control ns:', summary['calibration']['full_control_ns'])
    print('Break-even diagnostics:', summary['calibration']['break_even_accesses'])


if __name__ == '__main__':
    main()
