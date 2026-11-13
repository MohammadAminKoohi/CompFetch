#!/usr/bin/env python3
"""Require completed gates, then seal the compact P10J review inventory."""
import hashlib
import json
import subprocess
from pathlib import Path

from run import OUT, ROOT, check_seal, load, write


def main():
    binary = check_seal()
    commands = load(OUT / 'validation-all/commands.json')
    assert len(commands) == 23
    assert all(x['exit_code'] == x['expected_exit'] for x in commands)
    replay = load(OUT / 'validation-replay/PASS.json')
    assert len(replay) == 2 and all(x['pass'] and all(x['checks'].values()) for x in replay.values())
    write(OUT / 'replay-summary.json', {name: dict(pass_=x['pass'], checks=x['checks'],
          audit_sha256=x['audit_sha256'], stream=x['stream'], counter=x['counter'],
          estimator=x['estimator'], ppc=x['ppc'],
          complete_report_sha256=hashlib.sha256((OUT / 'validation-replay' / name / 'report.json').read_bytes()).hexdigest())
          for name, x in replay.items()})
    controls = load(OUT / 'control/commands.json')
    assert len(controls) == 5 and all(x['exit_code'] == 0 and x['binary_sha256'] == binary for x in controls)
    assert load(OUT / 'control/PASS.json')['original_control_unchanged']
    assert load(OUT / 'evaluation/PASS.json')['runs'] == 20
    assert load(OUT / 'pilots/PASS.json')['runs'] == 4
    subprocess.run(['git', 'diff', '--check'], cwd=ROOT, check=True)
    checks = dict(result='PASS', scope='Phase 10J only', binary_sha256=binary,
                  checkpoint='868a2450d3c258bea2ca9b4551359fd4e576b854',
                  audit_evaluations=320, correctness_pilots=4, accepted_repetitions=20,
                  full_suites={'Akita': 29, 'MGPUSim': 34},
                  passing_validation_commands=21, expected_BLOCKED_commands=2,
                  exact_replays=2, original_workload_regressions=5,
                  original_algorithm_changes=False, DMA_certificate_default=False,
                  performance='No LIBRA-attributable speedup; raw negative and variable results retained.')
    write(OUT / 'PASS.json', checks)
    write(OUT / 'progress.json', dict(checks, stopped=True, remaining=[],
          unrelated='Pre-existing RAW_EVIDENCE.md deletion and unrelated untracked files preserved.',
          excluded='pre-virtual-drain-fix and incomplete development captures; never pooled with final cohort.'))

    report = ROOT / 'docs/libra/10J-counter-evidence-and-workload.md'
    text = report.read_text()
    text = text.replace('**Validation in progress.** Final acceptance, cohort measurements and regression results are added only after the final executable passes the recorded gate. Superseded or incomplete runs are excluded.',
                        '**PASS — requester-evidence root cause established, two demonstrated native lifetime defects repaired, and a genuine four-GPU FIR analysis bank evaluated. No LIBRA-attributable speedup is demonstrated.**')
    text = text.replace('The final cohort must be collected again from the new source/executable seal.',
                        'The accepted cohort was collected again from the new source/executable seal.')
    old = 'Final regression/replay/control jobs are recorded under `validation-all/`, `validation-replay/` and `control/`. Acceptance is pending until those commands complete. Failed development/fixture invocations remain preserved; none is counted as a successful safety check. The full source/test inventory and compact review manifest will accompany the completed gate.'
    assert old in text
    text = text.replace(old, '''The final gate passes **21 ordinary commands**, including both complete Go suites (29 Akita and 34 MGPUSim tested packages), focused races, original Figure8/MMAT/estimator/PPC tests, native clean/dirty repeated movement and actual reuse, P10B retry/cache tests, P10C placement, P10D Resume/cancellation, P10F queued-send/dirty-victim, P10G isolation, P10H paired admission and P10I DMA/cascade checks. The full application suite includes original FIR, Transpose and Convolution CPU verification; separate original FIR2/4 checks pass. Exact commands, exits and logs are in `validation-all/commands.json`.

Two separate tagged requirements retain their **expected failing BLOCKED** results: general post-control recovery and full-aperture routing. They are not counted as passing tests. The strict native AT physical-send fence, retirement/reuse and repeated-movement capability requirements pass within the supported protocol. This does not implement fully selective pre-copy quiescence or complete historical Phase3.

Both representative active pilots pass exact live/offline replay, including original records, counters, estimator/MMAT state, complete PPC state and full causal audit. `validation-replay/PASS.json` retains every comparison. The original one-tap four-GPU visibility/global controls retain16384→512 RDMA requests,62 complete/reclaimed copies and28/28 useful timely speculative copies(43.75% coverage). The two-GPU early control retains31 copies and14/14 useful timely prefetches. Two targeted original P10I16-tap runs (default DMA and opt-in certificate) still verify131072 outputs and320 unknown-requester decisions with no action. These five single-run regressions are not a new timing cohort or speedup claim.

`source-changes.json` lists exactly twelve source/test files and their purposes. `artifact-dependencies.json` includes the unchanged original FIR ISA SHA256 and scorer/replay dependencies. `freeze.json` retains the accepted source/executable seal; `review-paths.txt` and `review-inventory.json` identify intended source, reports, scripts and compact evidence for review. P10J remains uncommitted. Bulk compressed captures, executables, superseded cohorts and unrelated user changes are excluded from that inventory.

Failing-first logs remain under `writearound-failing-first.log` and `virtual-drain-failing-first.log`; their repaired focused tests pass repeatedly with the race detector. A preserved whole-package Ginkgo invocation with `-count=5` is a harness error, not a source failure or passing check; the final complete-package race invocation uses `-count=1`. No earlier failing assertion is weakened. The independently retained incomplete application captures are not accepted measurements.

The recommendation is to retain the supported monitoring semantics and use this bank's negative/mixed result. A future safe page-selective pre-copy/cache-preservation implementation is the measured native opportunity; no new P3 mechanism, policy tuning or next phase starts here. **Stop after Phase10J.**''')
    text = text.replace('retain16384', 'retain 16,384').replace('→512', '→512').replace('requests,62', 'requests, 62').replace('and28/28', 'and 28/28').replace('copies(43.75%', 'copies (43.75%').replace('retains31', 'retains 31').replace('and14/14', 'and 14/14').replace('P10I16-tap', 'P10I 16-tap').replace('verify131072', 'verify 131,072').replace('and320', 'and 320').replace('Phase10J', 'Phase 10J')
    report.write_text(text)

    status = ROOT / 'docs/libra/STATUS.md'
    prior = status.read_text()
    assert prior.startswith('# LIBRA status\n\n## Current P10I\n')
    intro = '''# LIBRA status

## Current P10J

**PASS — requester evidence explained and a genuine four-GPU analysis-bank evaluation completed. No LIBRA-attributable speedup.** P10I was reviewed and checkpointed as `868a2450d3c258bea2ca9b4551359fd4e576b854` on `LIBRA`; its original dataset and unrelated user changes remain preserved.

- Every one of P10I's320 decisions precedes that CU's first eligible local vector lookup. All1054 later local completions reconcile, and no available valid report was lost. Three other preserved detailed pilots independently confirm320/320. Earlier scalar traffic is outside the declared Tier-1 vector population. No counter, MMP/MMAT, estimator or PPC change is justified; Phase3 remains PARTIAL.
- Two fixed original-ISA configurations were investigated. The selected16-tap FIR analysis bank performs12 useful kernels,64 issuing CUs/GPU and196608 CPU-checked outputs. Four distinct unified frontend regions each have three actual GPU users. Useful frontend computation naturally supplies local evidence; there is no training-only kernel, synthetic count or future-selected placement.
- Two demonstrated native defects are permanently repaired: writearound discard now resets directory pipeline/buffer children and includes closed ingress before ACK; migration drain distinguishes virtual instruction parents from physical descendants. Mandatory final cache/TLB invalidation, source isolation and actual physical retirement remain. Ordinary DMA retains its stronger natural-reference check; the DMA certificate stays opt-in/default OFF.
- Four correctness pilots and20 fresh matched repetitions use one sealed executable. Across the ten active repetitions:200 migration proposals,99 completed4KiB copies/releases and101 safe pre-control rejections. Useful and unused speculative prefetches are both retained. Nine later unknown decisions have explicit unmonitored/superseding-current-evidence explanations. Final PPC pending/waiting counts are zero. A genuine resumed PPC action selects GPU1 for GPU4's request from sourceGPU3 and grants GPU4 a correct remote mapping.
- Median complete ns: stock384475; visibility85703; global137831; early168241. Global/early are60.824%/96.307% slower than visibility; all active samples exceed paired visibility. Early-minus-global paired differences have mixed signs. Stock's reactive-migration baseline differs from remote visibility; its gap is not prefetch speedup. Active RDMA27430–61472 exceeds visibility8696 as global cuts disrupt substantial16-tap cache reuse. Early mode still demonstrates real vector completions during copying.
- Both complete suites, focused races, native clean/dirty retirement/reuse/repeat, original application/FIR2/4 checks, two exact active replays and five original-workload regressions pass. Original one-tap controls retain62/31 copies and28/14 useful timely prefetches for four/two GPUs. Recovery/full-aperture requirements retain expected failing BLOCKED classifications. No real repeated policy move is observed with maintenance0.
- Recommendation: retain current monitoring for this evidence question; the measured future native opportunity is safe page-selective pre-copy/cache protection, with existing delayed-send/dirty-victim/source-lifetime/reuse proofs. False candidates also limit usefulness; no speedup is promised. No next phase or8-GPU work begins.

[Integrated report and raw timings](10J-counter-evidence-and-workload.md) · [Compact evidence and review inventory](../../results/libra/p10j/)

## Historical P10I
'''
    for old, new in {'P10I\'s320':"P10I's 320", 'All1054':'All 1,054', 'confirm320/320':'confirm 320/320', 'selected16':'selected 16', 'performs12':'performs 12', ',64':', 64', 'and196608':'and 196,608', 'and20':'and 20', ':200':': 200', ',99':', 99', 'completed4KiB':'completed 4 KiB', 'and101':'and 101', 'stock384475':'stock 384,475', 'visibility85703':'visibility 85,703', 'global137831':'global 137,831', 'early168241':'early 168,241', 'are60.824':'are 60.824', 'RDMA27430–61472':'RDMA 27,430–61,472', 'visibility8696':'visibility 8,696', 'substantial16':'substantial 16', 'retain62/31':'retain 62/31', 'and28/14':'and 28/14', 'maintenance0':'maintenance 0', 'or8-GPU':'or 8-GPU', 'sourceGPU3':'source GPU3'}.items():
        intro = intro.replace(old, new)
    status.write_text(intro + prior.split('## Current P10I\n', 1)[1])

    # Explicit review whitelist: no captures, binaries, old cohorts or user files.
    paths = [x['path'] for x in load(OUT / 'source-changes.json')]
    paths += ['docs/libra/10J-counter-evidence-and-workload.md', 'docs/libra/STATUS.md']
    names = ['README.md', 'plan.json', 'freeze.json', 'PASS.json', 'progress.json',
             'source-changes.json', 'artifact-dependencies.json', 'algorithm-preservation.json',
             'audit.py', 'run.py', 'analyze.py', 'evidence.py', 'bank_unknown.py',
             'validate.py', 'control.py', 'finish.py', 'plot.py', 'report_results.py',
             'compact.py', 'finalize.py', 'p10i-decision-ledger.json',
             'p10i-prediction-contexts.json', 'p10i-evidence-summary.json',
             'crosscheck-summary.json', 'global-known-predictions.json',
             'early-known-predictions.json', 'bank-unknown-decisions.json',
             'cohort-migration-ledger.json', 'cohort-decision-dispositions.json', 'rejection-contracts.json',
             'representative-migration-timelines.json', 'workload-evidence.json',
             'application-times.png', 'writearound-failing-first.log',
             'writearound-after.log', 'virtual-drain-failing-first.log',
             'virtual-drain-after.log', 'post-drain-native-gate.log',
             'evaluation/commands.json', 'evaluation/PASS.json',
             'pilots/commands.json', 'pilots/PASS.json',
             'evaluation-analysis/measurements.json', 'evaluation-analysis/timings.json',
             'pilots-analysis/measurements.json', 'pilots-analysis/timings.json',
             'checkpoint/checkpoint.json', 'checkpoint/native-race.log',
             'validation-all/commands.json', 'validation-replay/commands.json',
             'replay-summary.json', 'control/commands.json', 'control/PASS.json']
    for name in names:
        assert (OUT / name).is_file(), name
        paths.append(str((OUT / name).relative_to(ROOT)))
    for pattern in ['validation-all/*.log', 'control/*/verified.json', 'evaluation/*/verified.json',
                    'pilots/*/verified.json']:
        paths += [str(p.relative_to(ROOT)) for p in OUT.glob(pattern)]
    paths = sorted(set(paths))
    write(OUT / 'review-inventory.json', dict(base=checks['checkpoint'],
          excluded=['bulk captures', 'binaries', 'superseded experiments', 'unrelated user files'],
          files=[dict(path=p, bytes=(ROOT / p).stat().st_size,
                 sha256=hashlib.sha256((ROOT / p).read_bytes()).hexdigest()) for p in paths]))
    (OUT / 'review-paths.txt').write_text('\n'.join(paths) + '\nresults/libra/p10j/review-inventory.json\nresults/libra/p10j/review-paths.txt\n')
    print('PASS P10J; review files', len(paths), '; no new phase; no P10J commit')


if __name__ == '__main__':
    main()
