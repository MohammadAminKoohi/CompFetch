#!/usr/bin/env python3
"""Phase 5 connection validation only. No policy replay CLI or active prefetching."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--out', required=True)
    args = ap.parse_args()
    out = Path(args.out).resolve()
    if out.exists():
        ap.error('fresh results directory required; preserve prior evidence')
    if subprocess.check_output(['git', 'branch', '--show-current'], cwd=ROOT, text=True).strip() != 'LIBRA':
        ap.error('require LIBRA branch')
    out.mkdir(parents=True)
    commands = []
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local')

    def run(label, argv, module='mgpusim'):
        local = dict(env, LIBRA_P5_OUT=str(out / label), LIBRA_P4_OUT=str(out / (label + '-mmp')), LIBRA_P3_OUT=str(out / (label + '-trace')), LIBRA_P2_OUT=str(out / (label + '-memory')))
        start = time.monotonic()
        with (out / (label + '.log')).open('wb') as f:
            r = subprocess.run(argv, cwd=ROOT / module, env=local, stdout=f, stderr=subprocess.STDOUT)
        commands.append(dict(label=label, argv=argv, cwd=str(ROOT / module), environment={k: local[k] for k in ['GOCACHE', 'GOTOOLCHAIN', 'LIBRA_P5_OUT', 'LIBRA_P4_OUT', 'LIBRA_P3_OUT', 'LIBRA_P2_OUT']}, exit_code=r.returncode, wall_seconds=time.monotonic() - start))
        (out / 'commands.json').write_text(json.dumps(commands, indent=2) + '\n')
        print(label, r.returncode, flush=True)
        if r.returncode:
            raise SystemExit(r.returncode)

    pure = ['./research/libra/mmp/...', './research/libra/estimator', './research/libra/ppc']
    run('focused-pure', ['go', 'test', '-mod=readonly', '-count=1', '-json'] + pure)
    for i in range(1, 6):
        run(f'connections-{i}', ['go', 'test', '-mod=readonly', '-count=1', '-json', './research/libra/pipeline'])
    run('race', ['go', 'test', '-mod=readonly', '-count=1', '-race'] + pure + ['./research/libra/pipeline'])
    run('coverage', ['go', 'test', '-mod=readonly', '-count=1', '-covermode=atomic', '-coverprofile=' + str(out / 'coverage.out')] + pure + ['./research/libra/pipeline'])
    run('coverage-functions', ['go', 'tool', 'cover', '-func=' + str(out / 'coverage.out')])
    run('prior-memory-tracing', ['go', 'test', '-mod=readonly', '-count=1', '-run', '^Test(P2.*|RepairR.*|P3.*|Parser.*|Collector.*)$', '-v', './research/libra', './driver/internal', './research/libra/trace'])
    run('prior-mmu-tlb', ['go', 'test', '-mod=readonly', '-count=1', '-run', '^TestRepairR[12]', '-v', './mem/vm/mmu', './mem/vm/tlb'], 'akita')
    for module in ['akita', 'mgpusim']:
        run(module + '-all', ['go', 'test', '-mod=readonly', '-count=1', './...'], module)
    for gpus in [2, 4]:
        run(f'original-fir-{gpus}', ['go', 'run', '-mod=readonly', '../docs/research-guide/examples/research-baseline-v3/main.go', '-num-gpus', str(gpus), '-length', '1024', '-page-bits', '12'])


if __name__ == '__main__':
    main()
