#!/usr/bin/env python3
"""Run the 24 larger paging cases in isolated simulator processes."""
import argparse
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
GROUPS = {
    'large32-memory-fast': ('zero', True),
    'large32-overlap-fast': ('zero', True),
    'large32-memory-limited': ('zero', True),
    'large32-bdi-limited': ('bdi', True),
    'large64-oversub-limited': ('zero', True),
    'large256-demand-limited': ('zero', False),
    'large32-random-limited': ('zero', False),
}


def names():
    return [f'{group}-{mode}-{state}' for group, (codec, prefetch) in GROUPS.items()
            for mode in ['raw', codec] for state in (['off', 'on'] if prefetch else ['off'])]


def run(out, workers):
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='mgpusim-large-') as directory:
        binary = Path(directory)/'scenario'
        subprocess.run(['go', 'build', '-o', str(binary), './cmd/scenario-experiment'], cwd=ROOT, check=True)
        def one(name):
            with (out/f'{name}.log').open('w') as log:
                r = subprocess.run([str(binary), '-group', 'large', '-case', name, '-out', str(out)],
                                   cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, timeout=1800)
            return name, r.returncode
        errors = []
        with ThreadPoolExecutor(max_workers=workers) as pool:
            futures = [pool.submit(one, name) for name in names()]
            for future in as_completed(futures):
                name, code = future.result()
                print(f'{name}: {"passed" if code == 0 else "FAILED"}', flush=True)
                if code:
                    errors.append(name)
        if errors:
            raise SystemExit('Failed cases (see logs): '+', '.join(errors))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', type=Path, default=ROOT/'benchmarks/phase2/large-results')
    parser.add_argument('--workers', type=int, choices=range(1,5), default=2)
    args = parser.parse_args()
    assert len(names()) == len(set(names())) == 24
    run(args.out.resolve(), args.workers)
