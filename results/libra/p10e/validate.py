#!/usr/bin/env python3
"""Execute the existing regression plan and replay the detailed P10E captures."""
import subprocess
import sys
import time

from run import ENV, MODULE, OUT, check_seal, load, write


def execute(directory, jobs):
    directory.mkdir(exist_ok=True)
    journal = directory / 'commands.json'
    completed = load(journal) if journal.exists() else []
    for job in jobs:
        name = job['name']
        existing = next((r for r in completed if r['name'] == name), None)
        if existing:
            assert existing['argv'] == job['argv'] and existing['exit_code'] == job['expected_exit']
            continue
        begin = time.monotonic()
        with (directory / (name + '.log')).open('w') as log:
            p = subprocess.run(job['argv'], cwd=job['cwd'], env=ENV, stdout=log, stderr=subprocess.STDOUT)
        result = dict(job, exit_code=p.returncode, wall_seconds=round(time.monotonic() - begin, 3))
        completed.append(result)
        write(journal, completed)
        print(name, p.returncode, flush=True)
        assert p.returncode == job['expected_exit'], name
    return completed


def main():
    check_seal()
    stage = sys.argv[1]
    if stage == 'replay':
        names = ['fir-1-count-combined', 'fir-1-count-migrate', 'fir-1-count-pte',
                 'fir-1-count-shadow', 'convolution-1-count-combined']
        directory = OUT / 'replay'
        jobs = [dict(name=n, argv=['go', 'run', '-mod=readonly', '../results/libra/p08v/replay.go',
                                  str(OUT / 'evaluation' / n), '0', 'ppc', str(directory / n)],
                     cwd=str(MODULE), expected_exit=0) for n in names]
        execute(directory, jobs)
        checks = {}
        for n in names:
            r = load(directory / n / 'report.json')
            assert r['pass'] and all(r['checks'].values())
            checks[n] = dict(checks=r['checks'], audit_sha256=r['audit_sha256'])
        write(directory / 'PASS.json', checks)
    else:
        assert stage in ('components', 'applications')
        jobs = load(OUT / 'validation-plan.json')
        app = {'mgpusim-all', 'fir-2', 'fir-4'}
        jobs = [j for j in jobs if (j['name'] in app) == (stage == 'applications')]
        execute(OUT / ('validation-' + stage), jobs)
    check_seal()


if __name__ == '__main__':
    main()
