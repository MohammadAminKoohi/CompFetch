#!/usr/bin/env python3
"""Restore six exact legacy test inputs; generated captures stay out of Git."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import tempfile

SOURCE = Path(__file__).resolve().parents[1]

def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1048576), b''):
            h.update(block)
    return h.hexdigest()

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=SOURCE,
                        help='Destination workspace (default: this repository).')
    root = parser.parse_args().root.resolve()
    manifest = json.loads((SOURCE / 'testdata/libra/legacy-fixtures/manifest.json').read_text())
    restored = 0
    for row in manifest['files']:
        target = root / row['path']
        assert target.resolve().is_relative_to(root)
        packed = SOURCE / row['packed']
        assert sha(packed) == row['packed_sha256'], f'Changed packed fixture: {packed}'
        if target.exists():
            assert sha(target) == row['sha256'], f'Preserve changed existing input: {target}'
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        temporary = None
        try:
            with tempfile.NamedTemporaryFile(dir=target.parent, delete=False) as out:
                temporary = Path(out.name)
                with gzip.open(packed, 'rb') as inp:
                    for block in iter(lambda: inp.read(1048576), b''):
                        out.write(block)
            assert temporary.stat().st_size == row['bytes'] and sha(temporary) == row['sha256']
            try:
                os.link(temporary, target)  # Never overwrite another process/user's file.
                restored += 1
            except FileExistsError:
                assert sha(target) == row['sha256'], f'Preserve changed existing input: {target}'
        finally:
            if temporary is not None:
                temporary.unlink(missing_ok=True)
    print(f'Verified {len(manifest["files"])} exact legacy fixtures; restored {restored}.')

if __name__ == '__main__':
    main()
