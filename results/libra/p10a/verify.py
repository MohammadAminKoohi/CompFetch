#!/usr/bin/env python3
"""Final result/identity manifests; never changes simulator or policy state."""
import hashlib,json,subprocess
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10a'
def load(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def git(*a):return subprocess.check_output(['git',*a],cwd=R,text=True).strip()
def main():
 assert git('branch','--show-current')=='LIBRA'
 assert git('rev-parse','HEAD')=='c84b19f22b75ffbf01245718f9d4d082b75af0ee'
 assert not git('diff','--cached','--name-only')
 protected=['mgpusim/research/libra/mmp','mgpusim/research/libra/estimator','mgpusim/research/libra/ppc','mgpusim/research/libra/pipeline','akita/go.mod','akita/go.sum','mgpusim/go.mod','mgpusim/go.sum']
 assert not git('diff','--name-only','--',*protected)
 assert git('status','--porcelain','--','results/libra/RAW_EVIDENCE.md')=='D results/libra/RAW_EVIDENCE.md'
 assert load(O/'evaluation/PASS.json')['runs']==90
 commands=load(O/'evaluation/commands.json');assert len(commands)==90 and all(x['exit_code']==0 for x in commands)
 regressions=load(O/'regressions/commands.json');assert len(regressions)==16 and all(x['exit_code']==x['expected_exit'] for x in regressions)
 final=load(O/'final-source-checks/commands.json');assert len(final)==3 and all(x['exit_code']==0 for x in final)
 rep=load(O/'representative-validation/PASS.json');assert rep['exact_replays']==6
 for p in (O/'representative-validation').glob('replay-*/report.json'):
  x=load(p);assert x['pass'] and x['matches_live_configuration'] and all(x['checks'].values())
 assert load(O/'unified-pilot/BLOCKED.json')['exit_code']!=0
 measurements=load(O/'analysis/measurements.json');assert len(measurements)==90 and all(x['complete'] and x['correct'] and x['migrations']==0 for x in measurements)
 assert all(load(O/'evaluation'/f"{x['profile']}-{x['rep']}-{x['mode']}"/'verified.json')['exactly_once'] for x in measurements)
 frozen=load(O/'source-freeze.json');differences=[]
 for path,digest in frozen['sources'].items():
  if sha(R/path)==digest:continue
  assert path=='mgpusim/research/libra/active/executor.go'
  text='\n'.join(l for l in (R/path).read_text().splitlines() if 'ObservedThrough' not in l)+'\n'
  assert hashlib.sha256(subprocess.check_output(['gofmt'],input=text.encode())).hexdigest()==digest
  differences.append(path)
 assert len(differences)==1
 pairs=load(O/'shared-regression/original-shared-pairs-1-count-combined/run.json');cfg=load(O/'shared-regression/original-shared-pairs-1-count-combined/config.json')
 hist=[x for x in pairs['migration_history'] if x['Stage']=='complete'];assert len(hist)==62 and pairs['correct'] and pairs['verified_shared_floats']==589824
 free={int(k):v for k,v in pairs['initial_native_available_pages'].items()}
 for s in hist:
  t=s['Token'];assert s['Bytes']==4096 and s['SourceRetired'] and s['SourceReleased'] and not s['SourceRetained'] and not s['Committed']['IsPinned'];free[t['SourceGPU']]+=1;free[t['DestinationGPU']]-=1
 assert free=={int(k):v for k,v in pairs['dram_capacity']['final_available_pages'].items()}
 assert cfg['migration_lifecycle'] and cfg['physical_quiescence'] and not cfg['legacy_migration']
 paths=set(git('diff','--name-only').splitlines())|set(git('ls-files','--others','--exclude-standard','--','akita','mgpusim').splitlines())
 paths={p for p in paths if p.startswith(('akita/','mgpusim/','docs/libra/'))}
 paths|={'results/libra/p08v/replay.go','results/libra/p08v/replay_boundary_test.go','docs/libra/10A-four-gpu-benchmark-suite.md','docs/libra/10A-correctness-and-results.md'}
 paths|={str(p.relative_to(R)) for p in O.glob('*.py')}
 paths|={'results/libra/p10a/experiment-plan.json','results/libra/p10a/plan-amendment.json','results/libra/p10a/README.md'}
 write(O/'source-inventory.json',[dict(path=p,bytes=(R/p).stat().st_size,sha256=sha(R/p)) for p in sorted(paths)])
 write(O/'final-verification.json',dict(gate='PASS supported stationary four-GPU suite; separate unified Transpose BLOCKED',checkpoint=git('rev-parse','HEAD'),branch='LIBRA',phase10a_committed=False,applications=3,modes=6,repetitions=5,complete_evaluation_runs=90,ordinary_test_packages=dict(akita=29,mgpusim=34),race_diagnostics=True,exact_replays=6,real_shared_regression_migrations=62,source_releases=62,new_application_data_migrations=0,unified_variant='BLOCKED: stock kernel queue pending; incomplete result excluded',post_performance_change='native audit event cursor only; new representative captures independently verified',performance_binary_sha256=frozen['binary_sha256'],validation_binary_sha256=load(O/'representative-validation/build.json')['binary_sha256'],protected_algorithms_dependencies_unchanged=True,unrelated_deletion_preserved=True,unsupported_capabilities=['general post-control recovery','asynchronous page-scoped execution/AT fencing','full-aperture routing','paper-equivalent faults/counters/hierarchy'],source_inventory_files=len(paths)))
 print('verified90 runs, six exact replays, native safety regressions and protected scope')
if __name__=='__main__':main()
