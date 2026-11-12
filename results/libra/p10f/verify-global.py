#!/usr/bin/env python3
"""Verify the one global correctness capture using existing P10E checks.

This does not score a new performance cohort or drive the online policy.
"""
import bisect
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
OUT = Path(__file__).resolve().parent
sys.path.insert(0, str(OUT.parent / 'p10e'))
from run import check_run, load, write
from evaluate import logical, native_state

path = OUT / 'global-reference/four-pairs'
signature = check_run(path, 'fir', 'count-combined')
reference = load(OUT.parent / 'p10e/evaluation/fir-1-count-combined/verified.json')
assert signature == reference['signature'], 'useful work, output or placement changed'
r, cfg = load(path / 'run.json'), load(path / 'config.json')
initial = {(x['Page']['PID'], x['Page']['VAddr'] // 4096): x for x in cfg['initial_mappings']}
native, legacy = native_state(path, r, cfg, initial)
assert not legacy and len(native) == 62
requests = logical(path)
ends = sorted(q['EndNS'] for q in requests)
ledger = []
for action, h in native.items():
    a, b = h['times_ns']['copy_started'], h['times_ns']['copy_complete']
    inside = bisect.bisect_left(ends, b) - bisect.bisect_right(ends, a)
    assert inside == 0, 'global reference unexpectedly overlaps logical CU completion'
    ledger.append(dict(action=action, token=h['token'], times_ns=h['times_ns'],
                       bytes=h['bytes'], committed=h['committed'],
                       cu_completions_strictly_inside_copy=inside,
                       paused_gpus=h['paused_gpus']))
speculative = [u for u in r['operation_uses'] if u['kind'] == 'migrate' and u['speculative']]
assert len(speculative) == 28
for u in speculative:
    later = [q for q in requests if q['GPU'] == u['destination'] and q['Path'] != 'instruction'
             and q['VA'] // 4096 == u['vpn'] and q['EndNS'] > u['native_complete_ns']]
    assert later and all(q['OwnerAtCompletion'] == u['destination'] for q in later)
    assert u['native_complete_ns'] < u['destination_first_data_demand_ns']
    h = native[u['decision_id']]
    assert u['native_request_id'] == h['token']['RequestID']
    assert u['confirmed_ns'] >= h['times_ns']['complete']
replay = load(OUT / 'fresh-replay/report.json')
assert replay['pass'] and all(replay['checks'].values())
summary = dict(classification='GLOBAL CORRECTNESS REFERENCE ONLY', correct=r['correct'],
               complete=r['complete'], per_gpu_work=r['per_gpu_work'],
               verified_values=r['verified_shared_floats'], logical_requests=len(requests),
               migration_proposals=r['ppc']['MigrationProposals'],
               migrations=len(native), speculative=len(speculative), initiating=len(native)-len(speculative),
               speculative_data_accuracy=dict(numerator=28, denominator=28),
               pte_accuracy='N/A (0/0)', rdma_requests=r['metrics']['RemoteRequests'],
               copied_bytes=r['metrics']['CopyBytes'], source_releases=len(native),
               total_end_to_end_ns=r['total_end_to_end_ns'],
               cu_completions_strictly_inside_copy=sum(x['cu_completions_strictly_inside_copy'] for x in ledger),
               exact_replay_checks=replay['checks'], matched_p10e_work_signature=signature,
               no_new_performance_comparison=True)
write(OUT / 'native-global-ledger.json', ledger)
write(OUT / 'global-reference-summary.json', summary)
print(json.dumps(summary, indent=2))
