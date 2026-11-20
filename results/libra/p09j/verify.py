#!/usr/bin/env python3
"""Final manifest/checks, including frozen behavior and preserved capabilities."""
import gzip
import hashlib
import json
import subprocess
from pathlib import Path

R = Path(__file__).resolve().parents[3]
O = R / 'results/libra/p09j'


def load(p):
    return json.loads(p.read_text())


def write(p, v):
    p.write_text(json.dumps(v, indent=2, sort_keys=True) + '\n')


def sha(p):
    h = hashlib.sha256()
    with p.open('rb') as f:
        for block in iter(lambda: f.read(1024 * 1024), b''):
            h.update(block)
    return h.hexdigest()


def git(*args):
    return subprocess.check_output(['git', *args], cwd=R, text=True).strip()


def main():
    assert git('branch', '--show-current') == 'LIBRA'
    assert git('rev-parse', 'HEAD') == '588100652f86ab84cc36d77b21f1933e77b638ae'
    assert not git('diff', '--cached', '--name-only'), 'P9J should remain unstaged'
    protected = ['mgpusim/research/libra/mmp', 'mgpusim/research/libra/estimator',
                 'mgpusim/research/libra/ppc', 'akita/go.mod', 'akita/go.sum',
                 'mgpusim/go.mod', 'mgpusim/go.sum']
    assert not git('diff', '--name-only', '--', *protected)
    assert git('status', '--porcelain', '--', 'results/libra/RAW_EVIDENCE.md') == 'D results/libra/RAW_EVIDENCE.md'
    commands = load(O / 'validation/commands.json')
    assert len(commands) == 11 and all(x['exit_code'] == x['expected_exit'] for x in commands)
    for name, count in [('akita-all', 29), ('mgpusim-all', 34)]:
        lines = (O / 'validation' / (name + '.log')).read_text().splitlines()
        assert len([x for x in lines if x.startswith('ok\t') or x.startswith('ok  \t')]) == count
    replay = load(O / 'replay/commands.json')
    assert len(replay) == 5 and all(x['exit_code'] == 0 for x in replay)
    for x in replay:
        report = load(O / 'replay' / x['name'] / 'report.json')
        assert report['pass'] and report['matches_live_configuration'] and all(report['checks'].values())
    assert all(load(O / 'workloads/verification.json').values())
    assert all(v is True or v == 0 for v in load(O / 'analysis/verification.json').values())
    frozen = load(O / 'workloads/freeze.json')
    comment_edits = {
        'akita/mem/vm/migrationepoch.go': (
            '// MigrationEpochs is shared by the existing MMU/driver. It executes no copy,\n'
            "// scheduled event or PPC action. Lifecycle mode authorizes the allocator's\n"
            '// checked source-frame release after native retirement and commit.\n',
            '// MigrationEpochs is default-OFF and shared by the existing MMU/driver. It never\n'
            '// executes a copy, schedules an event, releases frames or executes PPC actions.\n'),
        'mgpusim/driver/internal/migrationreservation.go': (
            '// APIs and mocks retain their interfaces. Lifecycle mode releases a source\n'
            "// frame only through the epoch authority's checked retirement barrier.\n",
            '// APIs and mocks retain their interfaces. Source frames are never reclaimed.\n')}
    post = []
    for name, digest in frozen['sources'].items():
        p = R / name
        if sha(p) == digest:
            continue
        new, old = comment_edits[name]
        text = p.read_text()
        assert text.count(new) == 1
        assert hashlib.sha256(text.replace(new, old).encode()).hexdigest() == digest
        post.append(dict(path=name, reason='comment-only correction after source-frozen runs',
                         frozen_sha256=digest, final_sha256=sha(p), executable_behavior_unchanged=True))
    assert len(post) == 2
    write(O / 'post-capture-edits.json', post)
    # Lossless per-file compression of native diagnostic logs, not a bulk ZIP.
    manifest = load(O / 'compression-manifest.json') if (O / 'compression-manifest.json').exists() else []
    for name in ['native', 'native-final', 'active', 'active-final', 'validation/native', 'validation/active']:
        for p in sorted((O / name).rglob('*')):
            if not p.is_file() or p.suffix not in ['.json', '.jsonl'] or p.stat().st_size < 65536:
                continue
            digest, size, zipped = sha(p), p.stat().st_size, p.with_name(p.name + '.gz')
            with p.open('rb') as src, gzip.open(zipped, 'wb', compresslevel=6) as dst:
                for block in iter(lambda: src.read(1024 * 1024), b''):
                    dst.write(block)
            with gzip.open(zipped, 'rb') as f:
                assert hashlib.sha256(f.read()).hexdigest() == digest
            manifest.append(dict(original=str(p.relative_to(O)), compressed=str(zipped.relative_to(O)),
                                 original_bytes=size, original_sha256=digest, compressed_sha256=sha(zipped)))
            p.unlink()  # Content was verified losslessly above; use gzip -dc to restore.
    write(O / 'compression-manifest.json', manifest)
    tracked = git('diff', '--name-only').splitlines()
    new = git('ls-files', '--others', '--exclude-standard', '--', 'akita', 'mgpusim').splitlines()
    paths = sorted({p for p in tracked + new if p.startswith(('akita/', 'mgpusim/'))} |
                   {'docs/libra/STATUS.md', 'docs/libra/09J-migration-lifecycle.md', 'results/libra/p08v/replay.go'} |
                   {str(p.relative_to(R)) for p in O.glob('*.py')})
    inventory = [dict(path=p, bytes=(R / p).stat().st_size, sha256=sha(R / p),
                      classification='test' if p.endswith('_test.go') else 'documentation' if p.endswith('.md') else
                      'script' if p.endswith('.py') or p.startswith('results/') else 'production') for p in paths]
    write(O / 'source-inventory.json', inventory)
    write(O / 'final-verification.json', dict(
        gate='COMPLETE within supported serial global two/four-GPU lifecycle',
        checkpoint=git('rev-parse', 'HEAD'), branch='LIBRA', phase9j_committed=False,
        ordinary_test_packages=63, validation_commands=11, expected_blocked_or_legacy_failures=4,
        genuine_kernel_runs=5, exact_live_offline_replays=5,
        real_PPC_selected_repeated_moves=0, controlled_native_and_original_PPC_repeats=True,
        protected_algorithms_dependencies_unchanged=True, unrelated_deletion_preserved=True,
        source_files=len(inventory), binary_sha256=frozen['binary_sha256'], post_capture_comments_only=True))
    print('verified: suites, native/real workloads, exact replay, protected scope, source inventory')


if __name__ == '__main__':
    main()
