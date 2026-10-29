#!/usr/bin/env python3
"""Phase 4 only: pure predictor validation, small offline diagnostics, regressions."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', required=True)
    args = parser.parse_args()
    out = Path(args.out).resolve()
    if out.exists():
        parser.error('fresh output required; previous evidence must be preserved')
    if subprocess.check_output(['git', 'branch', '--show-current'], cwd=ROOT, text=True).strip() != 'LIBRA':
        parser.error('require LIBRA branch')
    out.mkdir(parents=True)
    records = []
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local')

    def run(label, argv, module='mgpusim'):
        local = dict(env, LIBRA_P4_OUT=str(out / label), LIBRA_P2_OUT=str(out / (label + '-memory')), LIBRA_P3_OUT=str(out / (label + '-trace')))
        started = time.monotonic()
        with (out / (label + '.log')).open('wb') as log:
            result = subprocess.run(argv, cwd=ROOT / module, env=local, stdout=log, stderr=subprocess.STDOUT)
        records.append(dict(label=label, argv=argv, cwd=str(ROOT / module), environment={key: local[key] for key in ['GOCACHE', 'GOTOOLCHAIN', 'LIBRA_P4_OUT', 'LIBRA_P2_OUT', 'LIBRA_P3_OUT']}, exit_code=result.returncode, wall_seconds=time.monotonic() - started))
        (out / 'commands.json').write_text(json.dumps(records, indent=2) + '\n')
        print(label, result.returncode, flush=True)
        if result.returncode:
            raise SystemExit(result.returncode)

    for i in range(1, 6):
        run(f'focused-{i}', ['go', 'test', '-mod=readonly', '-count=1', '-json', './research/libra/mmp/...'])
    run('coverage', ['go', 'test', '-mod=readonly', '-count=1', '-covermode=atomic', '-coverprofile=' + str(out / 'coverage.out'), './research/libra/mmp/...'])
    run('coverage-functions', ['go', 'tool', 'cover', '-func=' + str(out / 'coverage.out')])
    run('race', ['go', 'test', '-mod=readonly', '-count=1', '-race', './research/libra/mmp/...'])
    run('core-dependencies', ['go', 'list', '-mod=readonly', '-deps', './research/libra/mmp'])
    for i in range(1, 6):
        run(f'synthetic-{i}', ['go', 'run', '-mod=readonly', './cmd/libra-mmp', '-mode', 'synthetic', '-window', '8', '-out', str(out / f'synthetic-{i}')])

    p3 = ROOT / 'results/libra/p03/validated-metadata'

    def trace(label, directory, mode, selection='data', controlled=False):
        file = directory if controlled else directory / 'trace.jsonl'
        manifest = directory.with_suffix('.json') if controlled else directory / 'run.json'
        run(label, ['go', 'run', '-mod=readonly', './cmd/libra-mmp', '-mode', 'trace', '-trace', str(file), '-manifest', str(manifest), '-manifest-format', 'controlled' if controlled else 'benchmark', '-selection', selection, '-trigger', mode, '-window', '8', '-out', str(out / label)])

    for name in [f'fir-{i}-on' for i in range(1, 6)] + ['transpose-on', 'bfs-on']:
        for mode in ['none', 'stock_migration_trigger_proxy', 'synthetic_first_miss']:
            trace('trace-' + name + '-' + mode, p3 / name, mode)
    for selection in ['vector', 'scalar', 'instruction', 'all']:
        trace('selection-' + selection, p3 / 'fir-1-on', 'none', selection)
    for name in ['migration', 'remote']:
        trace('controlled-' + name + '-stock', p3 / 'controlled-1' / ('TestP3Controlled_' + name + '-on.jsonl'), 'stock_migration_trigger_proxy', controlled=True)
    for i in range(2, 6):
        trace(f'identical-replay-{i}', p3 / 'fir-1-on', 'synthetic_first_miss')

    run('prior-memory-tracing', ['go', 'test', '-mod=readonly', '-count=1', '-run', '^Test(P2.*|RepairR.*|P3.*|Parser.*|Collector.*)$', '-v', './research/libra', './driver/internal', './research/libra/trace'])
    run('prior-mmu-tlb', ['go', 'test', '-mod=readonly', '-count=1', '-run', '^TestRepairR[12]', '-v', './mem/vm/mmu', './mem/vm/tlb'], 'akita')
    for module in ['akita', 'mgpusim']:
        run(module + '-all', ['go', 'test', '-mod=readonly', '-count=1', './...'], module)
    for count in [2, 4]:
        run(f'original-fir-{count}', ['go', 'run', '-mod=readonly', '../docs/research-guide/examples/research-baseline-v3/main.go', '-num-gpus', str(count), '-length', '1024', '-page-bits', '12'])


if __name__ == '__main__':
    main()
