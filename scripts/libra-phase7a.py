#!/usr/bin/env python3
"""P7A design diagnostics only; preserve expected future-feature failures."""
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
    ap.add_argument('--out', required=True, help='New evidence directory')
    args = ap.parse_args()
    out = Path(args.out).resolve()
    if out.exists():
        ap.error('output exists; preserve evidence')
    if subprocess.check_output(['git', 'branch', '--show-current'], cwd=ROOT, text=True).strip() != 'LIBRA':
        ap.error('require LIBRA branch')
    gate = json.loads((ROOT/'results/libra/p07-review/bundle-verification.json').read_text())
    if gate['gate'] != 'P7-Audit PASS':
        ap.error('verified P7 checkpoint and bundle required first')
    out.mkdir(parents=True)
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local')
    commands = []

    def run(label, argv, module='mgpusim', expected=0, future=None, evidence=False):
        local = dict(env)
        if evidence:
            local['LIBRA_P7_OUT'] = str(out/label)
            local['LIBRA_P2_OUT'] = str(out/(label+'-physical'))
        start = time.monotonic()
        log = out/(label+'.log')
        with log.open('wb') as f:
            p = subprocess.run(argv, cwd=ROOT/module, env=local, stdout=f, stderr=subprocess.STDOUT)
        entry = dict(label=label, argv=argv, cwd=str(ROOT/module), environment={k:local[k] for k in ['GOCACHE', 'GOTOOLCHAIN', 'LIBRA_P7_OUT', 'LIBRA_P2_OUT'] if k in local}, exit_code=p.returncode, expected_exit_code=expected, wall_seconds=time.monotonic()-start)
        if future:
            entry['capability'] = 'NOT IMPLEMENTED / BLOCKED; assertion intentionally fails'
            entry['expected_failure_test'] = future
        commands.append(entry)
        (out/'commands.json').write_text(json.dumps(commands, indent=2)+'\n')
        print(label, p.returncode, flush=True)
        if p.returncode != expected:
            raise SystemExit(f'{label}: unexpected exit; see {log}')
        if future:
            text = log.read_text()
            if f'--- FAIL: {future} ' not in text or not any(s in text for s in ['NOT IMPLEMENTED:', 'BLOCKED:']):
                raise SystemExit(f'{label}: did not reproduce specified capability failure')

    run('current-visibility', ['go','test','-mod=readonly','-count=1','-v','-run','^TestArchitecture','./research/libra'], evidence=True)
    run('global-absent', ['go','test','-mod=readonly','-count=1','-v','-run','^TestArchitecture','./mem/vm/mmu'], 'akita')
    run('allocator-process', ['go','test','-mod=readonly','-count=1','-v','-run','^TestArchitecture','./driver/internal'])
    run('repeat-current', ['go','test','-mod=readonly','-count=5','-v','-run','^TestArchitecture','./research/libra'])
    run('repeat-global', ['go','test','-mod=readonly','-count=5','-v','-run','^TestArchitecture','./mem/vm/mmu'], 'akita')
    for name, module, package in [
        ('TestArchitectureFutureGenuineFault','mgpusim','./research/libra'),
        ('TestArchitectureFutureRepeatedMigration','mgpusim','./research/libra'),
        ('TestArchitectureFutureGlobalAbsentResponse','akita','./mem/vm/mmu')]:
        run(name, ['go','test','-tags=libra_arch_experimental','-mod=readonly','-count=1','-v','-run','^'+name+'$',package], module, expected=1, future=name, evidence=True)
    run('repairs', ['go','test','-mod=readonly','-count=1','-v','-run','^TestRepair','./mem/vm/mmu','./mem/vm/tlb'], 'akita')
    run('previous-phases', ['go','test','-mod=readonly','-count=1','-v','./research/libra','./driver/internal','./research/libra/trace','./research/libra/mmp/...','./research/libra/estimator','./research/libra/ppc','./research/libra/pipeline','./research/libra/replay','./cmd/libra-replay'], evidence=True)
    run('race-diagnostics', ['go','test','-race','-mod=readonly','-count=1','-v','-run','^TestArchitecture','./research/libra'])
    run('race-global', ['go','test','-race','-mod=readonly','-count=1','-v','-run','^TestArchitecture','./mem/vm/mmu'], 'akita')
    for module in ['akita','mgpusim']:
        run(module+'-all', ['go','test','-mod=readonly','-count=1','./...'], module)
    for n in [2,4]:
        run('fir-'+str(n), ['go','run','-mod=readonly','../docs/research-guide/examples/research-baseline-v3/main.go','-num-gpus',str(n),'-length','1024','-page-bits','12'])
    protected = json.loads((ROOT/'results/libra/p07a/initial.json').read_text())['protected_files']
    changed = [p for p,h in protected.items() if hashlib.sha256((ROOT/p).read_bytes()).hexdigest()!=h]
    if changed:
        raise SystemExit(f'pre-existing source/tests changed: {changed}')
    summary = {'p7a_gate':'diagnostic execution complete; see design matrix for capability statuses', 'commands':len(commands), 'expected_future_failures':3, 'unexpected_exits':0, 'protected_existing_files_unchanged':len(protected), 'architecture_implemented':False}
    (out/'summary.json').write_text(json.dumps(summary, indent=2)+'\n')
    (out/'artifact-manifest.json').write_text(json.dumps({str(p.relative_to(out)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.rglob('*')) if p.is_file()}, indent=2)+'\n')


if __name__ == '__main__':
    main()
