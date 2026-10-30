#!/usr/bin/env python3
"""Phase 7 only: live shadow validation, exact replay and baseline preservation."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--out', required=True, help='New authoritative cohort directory')
    args = ap.parse_args()
    out = Path(args.out).resolve()
    if out.exists():
        ap.error('output exists; preserve prior evidence')
    if subprocess.check_output(['git', 'branch', '--show-current'], cwd=ROOT, text=True).strip() != 'LIBRA':
        ap.error('require LIBRA branch')
    out.mkdir(parents=True)
    source_paths = [p for base in ['mgpusim/research/libra','mgpusim/samples/libra-trace'] for p in (ROOT/base).rglob('*.go')]
    (out/'source-hashes.json').write_text(json.dumps({str(p.relative_to(ROOT)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(source_paths)},indent=2)+'\n')
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local')
    commands = []
    def run(label, argv, module='mgpusim', evidence=False, expected=0):
        local = dict(env)
        if evidence:
            local['LIBRA_P7_OUT'] = str(out / label)
        start = time.monotonic()
        with (out / (label + '.log')).open('wb') as log:
            r = subprocess.run(argv, cwd=ROOT / module, env=local, stdout=log, stderr=subprocess.STDOUT)
        commands.append(dict(label=label, argv=argv, cwd=str(ROOT / module), environment={k:local[k] for k in ['GOCACHE','GOTOOLCHAIN','LIBRA_P7_OUT'] if k in local}, exit_code=r.returncode, expected_exit_code=expected, wall_seconds=time.monotonic()-start))
        (out / 'commands.json').write_text(json.dumps(commands, indent=2)+'\n')
        print(label, r.returncode, flush=True)
        if r.returncode != expected:
            raise SystemExit(f'{label} failed; preserve {out}')
    run('all-shadow', ['go','test','-mod=readonly','-count=1','-v','-run','^TestP7','./research/libra','./research/libra/replay'], evidence=True)
    for i in range(1,6):
        run(f'fixture-repeat-{i}', ['go','test','-mod=readonly','-count=1','-v','-run','^TestP7S01S17Noninterference$','./research/libra'], evidence=True)
    for i in range(1,6):
        run(f'connection-repeat-{i}', ['go','test','-mod=readonly','-count=1','-v','-run','^TestP7(S09|S10|S11|S12Process|PendingOwner|Shadow)','./research/libra','./research/libra/replay'])
    run('focused-race', ['go','test','-race','-mod=readonly','-count=1','-run','^TestP7(S09|S10|S11|S12Process|PendingOwner|Shadow)','./research/libra','./research/libra/replay'])
    graph = out / 'bfs-1024.txt'
    n = 1024
    graph.write_text(''.join(f'{i} {j}\n' for i in range(n) for j in sorted(set([min(i+1,n-1),(i*17+3)%n,(i*i+7)%n]))))
    def workload(label, bench, size, gpus, mode):
        argv = ['go','run','-mod=readonly','./samples/libra-trace','-benchmark',bench,'-size',str(size),'-num-gpus',str(gpus),'-engine-events','-roi-observe','-out',str(out/label)]
        if mode == 'trace':
            argv += ['-trace']
        elif mode in ('native','diagnostic','proxy'):
            argv += ['-libra-shadow','-shadow-mode', 'native_observed' if mode=='native' else 'controlled_diagnostic']
            if mode == 'proxy':
                argv += ['-shadow-proxy']
        if bench == 'bfs':
            argv += ['-graph',str(graph)]
        run(label,argv)
    for i in range(1,6):
        for mode in ['off','trace','native']:
            workload(f'fir-{mode}-{i}','fir',1024,2,mode)
    workload('fir-diagnostic','fir',1024,2,'diagnostic')
    workload('fir-proxy','fir',1024,2,'proxy')
    for bench,size,gpus in [('transpose',128,2),('bfs',1024,1)]:
        for mode in ['off','trace','native','diagnostic','proxy']:
            workload(f'{bench}-{mode}',bench,size,gpus,mode)
    # Expected output-limit failure still verifies the ordinary FIR result.
    run('fir-incomplete',['go','run','-mod=readonly','./samples/libra-trace','-benchmark','fir','-size','1024','-num-gpus','2','-libra-shadow','-max-records','2','-out',str(out/'fir-incomplete')], expected=1)
    for module in ['akita','mgpusim']:
        run(module+'-all',['go','test','-mod=readonly','-count=1','./...'],module)
    run('repairs',['go','test','-mod=readonly','-count=1','-v','-run','^TestRepairR[12]','./mem/vm/mmu','./mem/vm/tlb'],'akita')
    run('previous-phases',['go','test','-mod=readonly','-count=1','-v','./research/libra','./driver/internal','./research/libra/trace','./research/libra/mmp/...','./research/libra/estimator','./research/libra/ppc','./research/libra/pipeline','./research/libra/replay','./cmd/libra-replay'])
    for gpus in [2,4]:
        run(f'original-fir-{gpus}',['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(gpus),'-length','1024','-page-bits','12'])
    for path,expected in json.loads((out/'source-hashes.json').read_text()).items():
        assert hashlib.sha256((ROOT/path).read_bytes()).hexdigest()==expected, ('source changed during cohort',path)
    manifest = {str(p.relative_to(out)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.rglob('*')) if p.is_file()}
    (out/'artifact-manifest.json').write_text(json.dumps(manifest,indent=2)+'\n')


if __name__ == '__main__':
    main()
