#!/usr/bin/env python3
"""Final consistency/identity gate, with explicit preserved negative evidence."""
import hashlib,json,subprocess
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10b'
def load(p):return json.loads(p.read_text())
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def git(*args):return subprocess.check_output(['git',*args],cwd=R,text=True).strip()
assert git('branch','--show-current')=='LIBRA'
assert git('rev-parse','HEAD')=='1b39f45aad710a4f77cb8080f44cc492a89c2381'
assert not git('diff','--cached','--name-only')
assert not git('diff','--name-only','--','akita/go.mod','akita/go.sum','mgpusim/go.mod','mgpusim/go.sum','mgpusim/research/libra/mmp','mgpusim/research/libra/estimator','mgpusim/research/libra/ppc','mgpusim/research/libra/pipeline')
assert git('status','--porcelain','--','results/libra/RAW_EVIDENCE.md')=='D results/libra/RAW_EVIDENCE.md'
for p,h in load(O/'checkpoint/dataset-seal.json').items():assert sha(R/p)==h
f=load(O/'source-freeze.json');assert sha(Path('/tmp/libra-p10b-final'))==f['binary_sha256']
for p,h in f['sources'].items():assert sha(R/p)==h
for asset in load(O/'runtime-assets.json'):
 assert sha(R/asset['path'])==asset['sha256'] and asset['matches_reviewed_checkpoint']
for phase in ['pilots','larger-pilot','evaluation','larger-evaluation']:
 expected=30 if 'evaluation' in phase else 6
 assert load(O/phase/'PASS.json')['runs']==expected
 assert load(O/phase/'build.json')['binary_sha256']==f['binary_sha256']
 assert load(O/phase/'build.json')['source_freeze_sha256']==sha(O/'source-freeze.json')
 assert len(load(O/phase/'commands.json'))==expected and all(x['exit_code']==0 for x in load(O/phase/'commands.json'))
 assert all(load(p)['exactly_once'] for p in (O/phase).glob('*/verified.json'))
reg=load(O/'regressions/commands.json');assert len(reg)==19 and all(x['exit_code']==x['expected_exit'] for x in reg)
final=load(O/'final-capacity-checks/commands.json');assert len(final)==4 and all(x['exit_code']==0 for x in final)
wl=load(O/'workloads/PASS.json');assert wl['genuine_regressions']==6 and wl['exact_replays']==8
for p in (O/'workloads').glob('replay-*/report.json'):
 x=load(p);assert x['pass'] and x['matches_live_configuration'] and all(x['checks'].values())
measured=load(O/'measurements.json');assert len(measured)==60 and all(x['correct'] and x['complete'] for x in measured)
assert all(x['data_migrations']==x['mapping_completions']==x['proactive_services']==x['known_requester_evaluations']==0 for x in measured)
assert load(O/'stationary-pte-timelines.json')['summary']['services']==135
ledger=load(O/'stock-native-ledger.json');assert len(ledger['operations'])==560 and all(x['capacity_accounting_matches'] for x in ledger['summary'])
for p in (O/'workloads').glob('*/run.json'):
 r=load(p);assert r['complete'] and r['correct']
 for s in r.get('migration_history',[]) or []:
  if s['Stage']=='complete':assert s['SourceRetired'] and s['SourceReleased'] and s['Bytes']==4096 and not s['Committed']['IsPinned']
paths=[
 'akita/mem/cache/writethrough/controlstage.go','akita/mem/cache/writethrough/controlstage_test.go','akita/mem/cache/writethrough/directory.go','akita/mem/cache/writethrough/discard_pipeline_test.go','akita/mem/mem/protocol.go','akita/mem/mem/retry.go','akita/sim/quiescence.go',
 'mgpusim/timing/cu/computeunit.go','mgpusim/timing/cu/retry_identity_test.go','mgpusim/research/libra/memory_test.go','mgpusim/research/libra/trace/collector.go','mgpusim/research/libra/trace/completion.go','mgpusim/samples/libra-performance/main.go','mgpusim/samples/libra-performance/replay_receipt_test.go','mgpusim/samples/libra-performance/unified_diagnostic_test.go','mgpusim/samples/libra-performance/unified_application_test.go',
 'docs/libra/10B-unified-application-correctness.md','docs/libra/STATUS.md']
paths += [str(p.relative_to(R)) for p in O.glob('*.py')]
paths += ['results/libra/p10b/README.md','results/libra/p10b/experiment-plan.json']
inventory=[dict(path=p,sha256=sha(R/p),bytes=(R/p).stat().st_size) for p in sorted(paths)]
(O/'source-inventory.json').write_text(json.dumps(inventory,indent=2)+'\n')
summary=dict(result='PASS genuine migration-eligible unified application; no policy-selected LIBRA physical action',branch='LIBRA',checkpoint=git('rev-parse','HEAD'),phase10b_uncommitted=True,final_binary_sha256=f['binary_sha256'],correctness_pilots=12,evaluation_runs=60,exact_replays=8,all_outputs_correct=True,original90_unchanged=True,protected_algorithms_and_hardware_unchanged=True,source_identity_preserved=True,known_blocked=['post-control recovery','asynchronous page-scoped AT fencing','full-aperture routing'],LIBRA_speedup_demonstrated=False)
(O/'final-verification.json').write_text(json.dumps(summary,indent=2)+'\n');print(summary)
