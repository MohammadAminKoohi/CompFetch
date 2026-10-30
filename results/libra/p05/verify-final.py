#!/usr/bin/env python3
"""Read-only source/evidence checks and Phase 5 final provenance inventory."""
import ast
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import subprocess
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parents[3]
OUT = ROOT / 'results/libra/p05'


def digest(p):
    h = hashlib.sha256()
    with p.open('rb') as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b''):
            h.update(chunk)
    return h.hexdigest()


def command(argv):
    p = subprocess.run(argv, cwd=ROOT, text=True, capture_output=True)
    assert p.returncode == 0, (argv, p.stdout, p.stderr)
    return p.stdout


def main():
    initial = json.loads((OUT / 'initial.json').read_text())
    branch = command(['git', 'branch', '--show-current']).strip()
    head = command(['git', 'rev-parse', 'HEAD']).strip()
    assert branch == initial['branch'] == 'LIBRA' and head == initial['commit']
    assert command(['git', 'diff', '--cached']) == initial['staged']
    assert command(['git', 'stash', 'list']) == initial['stash']
    allowed = {
        'docs/libra/STATUS.md',
        'mgpusim/research/libra/mmp/mmat.go',
        'mgpusim/research/libra/mmp/predictor.go',
        'mgpusim/research/libra/mmp/triggered_table.go',
        'mgpusim/research/libra/mmp/traceadapter/adapter.go',
    }
    changed, missing = [], []
    preserved = Counter()
    for name, expected in initial['sha256'].items():
        p = ROOT / name
        if not p.exists():
            missing.append(name)
        elif digest(p) != expected:
            changed.append(name)
        else:
            group = '/'.join(p.relative_to(ROOT).parts[:3]) if name.startswith('results/') else name.split('/')[0]
            preserved[group] += 1
    assert not missing and set(changed) <= allowed, (missing, sorted(set(changed) - allowed))
    diff_names = command(['git', 'diff', '--name-only']).splitlines()
    assert set(diff_names) == set(changed) == allowed
    old_tests = [p for p in initial['sha256'] if p.endswith('_test.go')]
    assert all(digest(ROOT / p) == initial['sha256'][p] for p in old_tests)
    for name in ['akita/go.mod', 'akita/go.sum', 'mgpusim/go.mod', 'mgpusim/go.sum']:
        assert digest(ROOT / name) == initial['sha256'][name]
    assert 'replace github.com/sarchlab/akita/v3 => ../akita' in (ROOT / 'mgpusim/go.mod').read_text()
    # The old matching/stride-learning functions are not replaced by the extension.
    old_mmat = command(['git', 'show', 'HEAD:mgpusim/research/libra/mmp/mmat.go'])
    new_mmat = (ROOT / 'mgpusim/research/libra/mmp/mmat.go').read_text()
    def body(text, marker):
        start = text.index(marker)
        end = text.find('\nfunc ', start + 1)
        return text[start:end if end >= 0 else len(text)]
    for marker in ['func (p *Predictor) closest', 'func (p *Predictor) learn']:
        assert body(old_mmat, marker) == body(new_mmat, marker), marker
    new_names = command(['git', 'ls-files', '--others', '--exclude-standard']).splitlines()
    inventory = sorted(set(diff_names + [n for n in new_names if n.startswith((
        'mgpusim/research/libra/', 'docs/libra/', 'scripts/libra-phase5'))]))
    go_files = [n for n in inventory if n.endswith('.go')]
    assert command(['gofmt', '-l'] + go_files) == ''
    assert command(['git', 'diff', '--check']) == ''
    for name in ['scripts/libra-phase5.py', 'scripts/libra-phase5-report.py']:
        ast.parse((ROOT / name).read_text(), filename=name)
    ast.parse(Path(__file__).read_text(), filename=__file__)
    checked_links = []
    final_paths = [OUT / 'final-validation.json', OUT / 'artifact-manifest.json']
    for name in ['docs/libra/05-component-contract.md', 'docs/libra/05-ppc-spec.md', 'docs/libra/STATUS.md']:
        p = ROOT / name
        for target in re.findall(r'\]\(([^)]+)\)', p.read_text()):
            if '://' in target or target.startswith('#'):
                continue
            target = unquote(target.split('#', 1)[0].strip('<>'))
            dest = (p.parent / target).resolve()
            assert dest.exists() or dest in final_paths, (name, target)
            checked_links.append(dict(document=name, target=target))
    commands = json.loads((OUT / 'validated-complete/commands.json').read_text())
    assert len(commands) == 15 and all(v['exit_code'] == 0 for v in commands)
    analysis = json.loads((OUT / 'analysis.json').read_text())
    assert all('/validated-complete/' in c['environment']['LIBRA_P5_OUT'] for c in analysis['commands'])
    assert analysis['gate'].startswith('P5 PASS') and analysis['failed_tests'] == analysis['skipped_tests'] == 0
    final_json = sorted((OUT / 'validated-complete').rglob('*.json'))
    for p in final_json:
        json.loads(p.read_text())
    summary = dict(
        phase=5, utc=datetime.now(timezone.utc).isoformat(), branch=branch, commit=head,
        full_git_status=command(['git', 'status', '--short', '--untracked-files=all']),
        diff_stat=command(['git', 'diff', '--stat']),
        initial_hashes_checked=len(initial['sha256']), changed_existing=sorted(changed),
        preserved_initial_by_group=dict(preserved), original_test_files_unchanged=len(old_tests),
        dependencies_unchanged=True, staged_diff_and_stashes_unchanged=True,
        original_way_matching_and_stride_learning_functions_unchanged=True,
        shared_simulator_architecture_and_protocol_source_unchanged=True,
        gofmt_and_diff_check='PASS', python_syntax='PASS', local_documentation_links=checked_links,
        final_json_files_validated=len(final_json), final_commands=len(commands),
        gate=analysis['gate'], source_test_script_docs_inventory=inventory,
        scientific_classification=analysis['scientific_classification'], phase6_started=False,
    )
    (OUT / 'final-validation.json').write_text(json.dumps(summary, indent=2) + '\n')
    files = sorted(set([ROOT / name for name in inventory] + [p for p in OUT.rglob('*') if p.is_file() and p.name != 'artifact-manifest.json']))
    manifest = dict(phase=5, branch=branch, commit=head,
                    final_cohort='results/libra/p05/validated-complete',
                    sha256={str(p.relative_to(ROOT)): digest(p) for p in files})
    (OUT / 'artifact-manifest.json').write_text(json.dumps(manifest, indent=2) + '\n')
    print(json.dumps({k: summary[k] for k in ['branch', 'commit', 'initial_hashes_checked', 'original_test_files_unchanged', 'final_commands', 'gate']}))
    print('Inventory files:', len(inventory), '; artifacts hashed:', len(files))


if __name__ == '__main__':
    main()
