#!/usr/bin/env python3
"""Read-only lifetime/action verification. No retrospective input drives policy."""
import gzip
import json
from collections import Counter, defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
OUT = ROOT / 'results/libra/p09j'
WORK = OUT / 'workloads'


def load(p):
    return json.loads(p.read_text())


def rows(p):
    with gzip.open(p, 'rt') as f:
        for line in f:
            yield json.loads(line)


def write(p, value):
    p.write_text(json.dumps(value, indent=2, sort_keys=True) + '\n')


def main():
    dest = OUT / 'analysis'
    dest.mkdir(exist_ok=True)
    reports, ledger, signatures, coverage = [], [], {}, {}
    for entry in load(WORK / 'summary.json'):
        name = entry['name']
        d = WORK / name
        r, cfg = load(d / 'run.json'), load(d / 'config.json')
        q = {x['ID']: x for x in rows(d / 'requests.jsonl.gz')}
        done = []
        for x in q.values():
            assert x['Completions'] in [0, 1]
            if x.get('ReplayedAs'):
                assert x['Completions'] == 0 and q[x['ReplayedAs']]['Replaces'] == x['ID']
                continue
            assert x['Completions'] == 1
            root, seen = x, set()
            while root.get('Replaces'):
                assert root['ID'] not in seen
                seen.add(root['ID'])
                root = q[root['Replaces']]
            assert all(x[k] == root[k] for k in ['GPU', 'VA', 'Bytes', 'Path'])
            done.append(dict(x, OriginalStartNS=root['StartNS']))
        assert len(done) == r['cu_completed_logical_requests']
        data = [x for x in done if x['Path'] != 'instruction']
        signatures[name] = Counter((x['GPU'], x['Path'], x['VA'], x['Bytes']) for x in data)
        hist = [s for s in (r['migration_history'] or []) if s['Stage'] == 'complete']
        controls = defaultdict(lambda: defaultdict(list))
        for c in rows(d / 'causal.jsonl.gz'):
            e = c.get('Epoch')
            if not e or c['Scope'] != 'driver_gpu' or c['Direction'] != 'retrieve':
                continue
            stage = {'*protocol.RDMADrainRspToDriver': 'drain',
                     '*protocol.ShootDownCompleteRsp': 'closure' if c.get('producer_closure') else 'shootdown',
                     '*protocol.GPURestartRsp': 'gpu_restart',
                     '*protocol.RDMARestartRspToDriver': 'rdma_restart',
                     '*protocol.PageMigrationRspToDriver': 'copy'}.get(c['Type'])
            if stage:
                controls[e['Epoch']][stage].append(c)
        complete = {s['ActionID']: s for s in hist}
        operations = r['operation_uses'] or []  # Shadow has no physical actions.
        native_moves = [o for o in operations if o['kind'] == 'migrate']
        assert len(native_moves) == len(hist)
        page_moves = Counter((s['Token']['PID'], s['Token']['VAddr'], s['Token']['Allocation']) for s in hist)
        # No real repeat occurred in this fixed cohort: the P8S first-demand
        # scoring fields therefore still refer to the same allocation/owner interval.
        assert all(n == 1 for n in page_moves.values())
        speculative, useful, timely, timely_keys = 0, 0, 0, set()
        for op in native_moves:
            s = complete[op['decision_id']]
            t, times = s['Token'], s['Times']
            acks = controls[t['Epoch']]
            for stage in ['closure', 'drain', 'shootdown', 'gpu_restart', 'rdma_restart']:
                aa = acks[stage]
                assert len(aa) == len(cfg['gpu_ids'])
                assert {a['GPU'] for a in aa} == set(cfg['gpu_ids'])
                assert len({a['RespondTo'] for a in aa}) == len(aa)
            assert len(acks['copy']) == 1
            assert max(a['sim_time_s'] for a in acks['closure']) <= min(a['sim_time_s'] for a in acks['drain'])
            assert op['confirmed_ns'] + .001 >= times['complete'] * 1e9
            assert s['Bytes'] == 4096 and s['SourceRetired'] and s['SourceReleased']
            later = [x for x in data if x['GPU'] == t['DestinationGPU'] and
                     x['VA'] // 4096 == t['VAddr'] // 4096 and x['OriginalStartNS'] > op['native_complete_ns']]
            assert all(x['OwnerAtCompletion'] == t['DestinationGPU'] for x in later)
            if op['speculative']:
                speculative += 1
                useful += bool(later)
                timely += op['destination_timely_before_first_demand']
                if op['destination_timely_before_first_demand']:
                    timely_keys.add((t['DestinationGPU'], t['VAddr'] // 4096))
            ledger.append(dict(run=name, decision_id=op['decision_id'],
                               prediction_request_id=op['prediction_request_id'], event_id=op['event_id'],
                               token=t, bytes=s['Bytes'], source_retired=s['SourceRetired'],
                               source_released=s['SourceReleased'], times_ns={k: round(v * 1e9) for k, v in times.items()},
                               PPC_confirmed_ns=op['confirmed_ns'],
                               classification='speculative' if op['speculative'] else 'initiating-demand',
                               actual_later_local_demands=len(later),
                               all_participant_ack_ids={stage: [dict(gpu=a['GPU'], id=a['RespondTo'], source=a['Src'])
                                   for a in acks[stage]] for stage in ['closure', 'drain', 'shootdown', 'gpu_restart', 'rdma_restart']}))
        decisions = [d for h in r['handoffs'] for d in h['ppc']['Entries']]
        reasons = Counter((d['Action'], d['Reason']) for d in decisions)
        after = []
        finished = {s['Token']['VAddr'] // 4096: s['Times']['complete'] for s in hist}
        for d in decisions:
            vpn = d['Request']['Page']['VPN']
            if vpn in finished and d['Cause']['sim_time_s'] > finished[vpn]:
                after.append(d)
        if name == 'changing':
            write(dest / 'changing-after-first-move.json', after)
            assert len(after) == 62 and all(d['Reason'] == 'recent_migration' for d in after)
            # Inspect the actual equation as well as its recency reason: four
            # owner estimates are56 rather than60, still below profitability.
            assert all(d['UsedRequesterEstimate'] == 60 and int(d['Benefit']) < cfg['migration_cost_ns'] for d in after)
            assert sum(s['RecentMigration'] for s in r['ppc_page_state'] if s['Page']['VPN'] in finished) == 31
        # New profile's matched no-physical-action shadow supplies P8S remote
        # demand denominators. Use logical CU data demands, never RDMA packet counts.
        if name == 'changing-shadow':
            shared = {x['Page']['VAddr'] // 4096 for x in r['shared_region_final']}
            eligible = [x for x in data if x['VA'] // 4096 in shared and x['Owner'] != x['GPU']]
            coverage['baseline_page_lifetimes'] = sorted({(x['GPU'], x['VA'] // 4096) for x in eligible})
            coverage['baseline_remote_logical_accesses'] = len(eligible)
            coverage['covered_baseline_accesses'] = sum((x['GPU'], x['VA'] // 4096) in coverage['timely_page_lifetimes'] for x in eligible)
        if name == 'changing':
            coverage['timely_page_lifetimes'] = sorted(timely_keys)
        reports.append(dict(name=name, total_ns=r['total_end_to_end_ns'],
                            logical_completions=len(done), exactly_once=True,
                            migrations=len(hist), bytes=r['metrics']['CopyBytes'],
                            mappings=sum(o['kind'] == 'map' for o in operations),
                            source_releases=len(hist), repeated_policy_moves=0,
                            speculative=speculative, speculative_used=useful, speculative_timely=timely,
                            initiating_demand=len(hist)-speculative,
                            remote_rdma=r['metrics']['RemoteRequests'], remote_rdma_bytes=r['metrics']['RemoteBytes'],
                            reason_counts=[dict(action=k[0], reason=k[1], count=v) for k, v in sorted(reasons.items())],
                            after_first_move_evaluations=len(after)))
    assert signatures['changing'] == signatures['changing-shadow'], 'logical useful work differs'
    assert set(map(tuple, coverage['timely_page_lifetimes'])) <= set(map(tuple, coverage['baseline_page_lifetimes']))
    coverage['page_numerator'] = len(coverage['timely_page_lifetimes'])
    coverage['page_denominator'] = len(coverage['baseline_page_lifetimes'])
    coverage['access_numerator'] = coverage['covered_baseline_accesses']
    coverage['access_denominator'] = coverage['baseline_remote_logical_accesses']
    coverage['evidence'] = 'matched identical data-request multisets; same allocation lifetimes and fixed single-move destination intervals; retrospective scoring only'
    write(dest / 'workloads.json', reports)
    write(dest / 'native-ledger.json', ledger)
    write(dest / 'changing-coverage.json', coverage)
    write(dest / 'verification.json', dict(all_four_participant_joins=True, native_success_after_complete=True,
                                           logical_exactly_once=True, source_lifetimes_checked=True,
                                           changing_shadow_data_signatures_equal=True, real_repeated_PPC_moves=0))
    for x in reports:
        print(x['name'], x['migrations'], x['speculative'], x['speculative_used'], x['speculative_timely'])


if __name__ == '__main__':
    main()
