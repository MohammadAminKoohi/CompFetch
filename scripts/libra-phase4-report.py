#!/usr/bin/env python3
"""Validate Phase 4 raw evidence and summarize standalone prediction diagnostics."""
import argparse
import csv
import hashlib
import json
from pathlib import Path


def load(path):
    return json.loads(path.read_text())


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def per_cu(observations):
    groups = {}
    for event in observations:
        key = (event['gpu_id'], event['sm_id'], event['process_id'])
        groups.setdefault(key, []).append(event['vpn'])
    return sorted(groups.items())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', default='results/libra/p04')
    args = parser.parse_args()
    root = Path(args.root)
    v = root / 'validated-final'
    commands = load(v / 'commands.json')
    assert len(commands) == 51 and all(c['exit_code'] == 0 for c in commands)
    tests = []
    for i in range(1, 6):
        entries = [json.loads(line) for line in (v / f'focused-{i}.log').read_text().splitlines()]
        assert not any(e['Action'] in ['fail', 'skip'] for e in entries)
        passed = sorted((e['Package'], e['Test']) for e in entries if e['Action'] == 'pass' and 'Test' in e)
        assert passed
        tests.append(passed)
    assert all(t == tests[0] for t in tests)
    with (root / 'unit-test-matrix.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['package', 'test', 'result', 'repetitions'])
        w.writerows((pkg, name, 'PASS', 5) for pkg, name in tests[0])
    figure = load(v / 'focused-1/figure8.json')
    assert figure['initiating']['vpn'] == 0xa2
    assert [c['vpn'] for c in figure['candidates']] == [0xa3, 0xa4, 0xa6]
    assert [s['depth'] for s in figure['stride_predictions']] == [2, 1, 0, 0]
    assert all(c['estimated_accesses'] == 28 for c in [figure['initiating']] + figure['candidates'])
    assert all(digest(v / f'focused-{i}/figure8.json') == digest(v / 'focused-1/figure8.json') for i in range(2, 6))
    report = dict(phase=4, gate='P4 PASS — Standalone LIBRA MMP validated', qualification='Standalone prediction validated; authentic far-fault integration and timed prefetching remain unavailable.', compatibility_exception='User authorized controlled standalone triggers; historical P3 PARTIAL unchanged', commands=commands, passed_tests_including_subtests=len(tests[0]), failed_tests=0, skipped_tests=0, focused_repetitions=5, figure8=figure, synthetic={}, real_traces={}, selection={}, controlled={}, identical_ordered_input_deterministic=True)
    for directory in sorted((v / 'synthetic-1').iterdir()):
        name = directory.name
        for filename in ['input.json', 'summary.json', 'decisions.jsonl']:
            assert all(digest(v / f'synthetic-{i}' / name / filename) == digest(directory / filename) for i in range(2, 6))
        s = load(directory / 'summary.json')
        for m in s['models'].values():
            assert m['candidate_instances'] == m['scored_candidates'] + m['censored_tail_candidates']
            assert m['correct_future_candidates'] <= m['scored_candidates']
        for line in (directory / 'decisions.jsonl').read_text().splitlines():
            d = json.loads(line)
            p = d['mmp']
            candidates = [c['vpn'] for c in p['candidates']]
            assert candidates == sorted(set(candidates)) and p['vpn'] not in candidates and len(candidates) <= 4
        report['synthetic'][name] = s
    for name in [f'fir-{i}-on' for i in range(1, 6)] + ['transpose-on', 'bfs-on']:
        report['real_traces'][name] = {}
        for mode in ['none', 'stock_migration_trigger_proxy', 'synthetic_first_miss']:
            directory = v / ('trace-' + name + '-' + mode)
            s = load(directory / 'summary.json')
            assert s['prefetch_operations'] == 0 and not s['genuine_far_faults_available']
            if mode != 'synthetic_first_miss':
                assert s['counts']['prediction_requests'] == 0
                assert all(m['full_window_prediction_hit_fraction'] is None for m in s['models'].values())
            report['real_traces'][name][mode] = s
    for mode in ['none', 'stock_migration_trigger_proxy', 'synthetic_first_miss']:
        assert all(report['real_traces'][f'fir-{i}-on'][mode]['counts']['learned'] == 11 for i in range(1, 6))
    first_observations = load(v / 'trace-fir-1-on-synthetic_first_miss/observations.json')
    report['fir_per_cu_learning_sequence_differences'] = []
    for i in range(2, 6):
        rows = load(v / f'trace-fir-{i}-on-synthetic_first_miss/observations.json')
        report['fir_per_cu_learning_sequence_differences'].append(per_cu(rows) != per_cu(first_observations))
    assert not any(report['fir_per_cu_learning_sequence_differences'])
    for selection in ['vector', 'scalar', 'instruction', 'all']:
        report['selection'][selection] = load(v / ('selection-' + selection) / 'summary.json')
    assert [report['selection'][s]['counts']['learned'] for s in ['vector', 'scalar', 'instruction', 'all']] == [5, 6, 2, 13]
    for name in ['migration', 'remote']:
        report['controlled'][name] = load(v / f'controlled-{name}-stock/summary.json')
    assert report['controlled']['migration']['counts']['offered_triggers'] == 1
    assert report['controlled']['remote']['counts']['offered_triggers'] == 0
    for i in range(2, 6):
        for filename in ['observations.json', 'decisions.jsonl', 'summary.json']:
            assert digest(v / f'identical-replay-{i}' / filename) == digest(v / 'trace-fir-1-on-synthetic_first_miss' / filename)
    (root / 'analysis.json').write_text(json.dumps(report, indent=2) + '\n')
    with (root / 'synthetic-summary.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['pattern', 'model', 'learning', 'triggers', 'requests', 'candidates', 'scored', 'correct', 'hit_fraction'])
        for name, s in report['synthetic'].items():
            for model in ['next_page', 'single_stride', 'libra_mmp']:
                m = s['models'][model]
                w.writerow([name, model, m['observed_learning_events'], m['triggers'], m['prediction_requests'], m['candidate_instances'], m['scored_candidates'], m['correct_future_candidates'], m['full_window_prediction_hit_fraction']])
    with (root / 'trace-summary.csv').open('w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['trace', 'mode', 'records', 'l2_misses', 'data_learning', 'stock_trigger_events', 'offered_triggers', 'requests', 'candidates', 'full_window_hit_fraction'])
        for name, modes in report['real_traces'].items():
            for mode, s in modes.items():
                c = s['counts']
                w.writerow([name, mode, c['records'], c['l2_misses'], c['learned'], c['stock_trigger_events'], c['offered_triggers'], c['prediction_requests'], c['candidates'], s['models']['libra_mmp']['full_window_prediction_hit_fraction']])
    print(report['gate'])
    print(report['qualification'])
    print('Passed tests including subtests:', len(tests[0]), 'repeated 5 times; zero failures/skips')
    print('Successful commands:', len(commands), '; all identical-input comparisons pass')
    print('Figure 8:', hex(figure['initiating']['vpn']), [hex(c['vpn']) for c in figure['candidates']])
    for name, modes in report['real_traces'].items():
        c = modes['synthetic_first_miss']['counts']
        print(name, c['l2_misses'], c['learned'], c['offered_triggers'], c['prediction_requests'], c['candidates'])


if __name__ == '__main__':
    main()
