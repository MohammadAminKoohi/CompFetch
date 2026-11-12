#!/usr/bin/env python3
"""Run the declared P10G cases sequentially with one sealed executable."""
import hashlib
import json
import os
import subprocess
import sys
import time
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
OUT = Path(__file__).resolve().parent
MODULE = ROOT / 'mgpusim'
BINARY = Path('/tmp/libra-p10g')
ENV = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local', GOMAXPROCS='2')
sys.path.insert(0, str(OUT.parent / 'p10d'))
from analyze import logical, load, write


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def freeze():
    command = ['go', 'build', '-mod=readonly', '-o', str(BINARY), './samples/libra-performance']
    subprocess.run(command, cwd=MODULE, env=ENV, check=True)
    sources = {}
    for module in ('akita', 'mgpusim'):
        files = list((ROOT / module).rglob('*.go')) + [ROOT / module / n for n in ('go.mod', 'go.sum')]
        for path in files:
            sources[str(path.relative_to(ROOT))] = sha(path)
    write(OUT / 'freeze.json', dict(
        checkpoint=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip(),
        binary_sha256=sha(BINARY), sources=sources, plan_sha256=sha(OUT / 'plan.json'),
        build=dict(argv=command, cwd=str(MODULE), exit_code=0),
        environment={k: ENV[k] for k in ('GOCACHE', 'GOTOOLCHAIN', 'GOMAXPROCS')},
    ))


def check_seal():
    seal = load(OUT / 'freeze.json')
    assert sha(BINARY) == seal['binary_sha256']
    assert sha(OUT / 'plan.json') == seal['plan_sha256']
    assert all(sha(ROOT / p) == h for p, h in seal['sources'].items()), 'frozen source changed'
    return seal['binary_sha256']


def check_run(path, profile, mode):
    r, cfg = load(path / 'run.json'), load(path / 'config.json')
    assert r['correct'] and r['complete'] and not r['unfinished_cu_requests']
    assert r['synthetic_triggers'] == 0 and not cfg['proxy_counts']
    assert cfg['gpu_ids'] == [1, 2, 3, 4] and cfg['page_bytes'] == 4096
    assert cfg['gpu_quota_bytes'] == cfg['pcie_link_cycles'] == cfg['maintenance_period_ns'] == 0
    assert (cfg['remote_cost_ns'], cfg['migration_cost_ns']) == (370, 4648)
    assert not cfg['legacy_migration'] and cfg['unified_input']
    if mode in ('count-combined', 'count-migrate'):
        assert cfg['physical_quiescence'] and cfg['migration_lifecycle']
    if mode in ('count-combined', 'count-pte'):
        assert r['ppc']['Pending'] == r['ppc']['Waiting'] == 0
    requests = logical(path)
    assert len(requests) == r['cu_completed_logical_requests']
    vectors = Counter((q['GPU'], q['VA'], q['Bytes'], q['Write']) for q in requests if q['Path'] == 'vector')
    assert {k[0] for k in vectors} == {1, 2, 3, 4}
    initial = cfg['initial_mappings']
    assert len({x['Page']['PAddr'] for x in initial}) == len(initial)
    unified = [x for x in initial if x['Page']['Unified']]
    assert all(x['Page']['Valid'] and x['Binding']['Allocation'] > 0 and x['Binding']['Version'] == 1
               for x in unified)
    if profile == 'fir':
        assert r['verified_shared_floats'] == 589824 and len(r['metrics']['Kernels']) == 576
        assert Counter(x['Page']['DeviceID'] for x in unified) == {1: 32, 3: 32}
    else:
        assert r['verified_convolution_values'] == 126 ** 2
        assert [x['Page']['DeviceID'] for x in unified] == [g for g in range(1, 5) for _ in range(4)]
        assert len(r['convolution_input_final']) == 16
    signature = dict(
        vectors=hashlib.sha256(json.dumps(sorted(vectors.items())).encode()).hexdigest(),
        initial=hashlib.sha256(json.dumps(initial, sort_keys=True).encode()).hexdigest(),
        output=r['output_sha256'], work=r['per_gpu_work'],
    )
    write(path / 'verified.json', dict(signature=signature, logical_requests=len(requests),
                                       complete_ns=r['total_end_to_end_ns']))
    return signature


def run_cases(phase):
    binary = check_seal()
    plan = load(OUT / 'plan.json')
    directory = OUT / phase
    directory.mkdir(exist_ok=True)
    journal = directory / 'commands.json'
    commands = load(journal) if journal.exists() else []
    repetitions = 1 if phase == 'pilots' else plan['repetitions']
    if phase == 'evaluation':
        assert load(OUT / 'pilots' / 'PASS.json')['binary_sha256'] == binary
    baseline = None
    for rep in range(1, repetitions + 1):
        for label, mode, early in [('stock','off',False), ('visibility','visibility',False),
                                    ('global','count-combined',False), ('early','count-combined',True)]:
            name = f'fir-{rep}-{label}'
            target = directory / name
            detailed = phase == 'evaluation' and rep == 1 and label in ('global','early')
            command = [str(BINARY), '-num-gpus', '4', '-shared-handoff', '-length', '32768', '-unified',
                       '-epoch-visibility', '-mode', mode,
                       '-counter-lookups=' + str(mode.startswith('count-')).lower(),
                       '-restart-overlap=' + str(mode != 'off').lower(),
                       '-early-restart=' + str(early).lower(),
                       '-capture=' + str(detailed).lower(), '-causal-audit=true', '-out', str(target)]
            existing = next((x for x in commands if x['name'] == name), None)
            if existing:
                assert existing['argv'] == command and existing['binary_sha256'] == binary and existing['exit_code'] == 0
            else:
                assert not target.exists(), f'preserve incomplete output before retrying {target}'
                start = time.monotonic()
                with (directory / f'{name}.log').open('w') as log:
                    process = subprocess.run(command, cwd=MODULE, env=ENV, stdout=log, stderr=subprocess.STDOUT)
                entry = dict(name=name, mode=mode, early_restart=early, repetition=rep, argv=command,
                             cwd=str(MODULE), binary_sha256=binary, exit_code=process.returncode,
                             wall_seconds=round(time.monotonic() - start, 3))
                commands.append(entry)
                write(journal, commands)
                print(name, entry['exit_code'], entry['wall_seconds'], flush=True)
                assert process.returncode == 0, name
            signature = check_run(target, 'fir', mode)
            assert load(target / 'config.json')['early_restart'] == early
            if baseline is None:
                baseline = signature
            assert signature == baseline, f'{name} changed output, placement or useful demand'
            assert check_seal() == binary
    write(directory / 'PASS.json', dict(binary_sha256=binary, runs=len(commands), matched=True))


if __name__ == '__main__':
    stage = sys.argv[1]
    if stage == 'freeze':
        freeze()
    else:
        assert stage in ('pilots', 'evaluation')
        run_cases(stage)
