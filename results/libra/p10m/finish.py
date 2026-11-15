#!/usr/bin/env python3
"""Seal the bounded P10M result; preserve unsupported and incomplete cases."""
import collections,gzip,hashlib,json,subprocess
from pathlib import Path
from run import OUT,ROOT,load,write,check_seal
seal=check_seal();assert load(OUT/'validation/PASS.json')['commands']==23
journal=load(OUT/'validation/commands.json');assert all(x['exit_code']==x['expected_exit'] for x in journal)
assert 'BLOCKED: no post-control recovery' in (OUT/'validation/recovery-blocked.log').read_text()
assert 'expected GPU1' in (OUT/'validation/routing-blocked.log').read_text()
for mode in ['r9-selective','uncacheable-selective']:
 q=load(OUT/'replay'/mode/'report.json');assert q['pass'] and len(q['checks'])==7 and all(q['checks'].values())
for stage,n in [('pilots',4),('evaluation',20)]:
 a=load(OUT/stage/'commands.json');assert len(a)==n and all(x['exit_code']==0 and x['binary_sha256']==seal for x in a)
 assert load(OUT/stage/'PASS.json')['matched']
for x in load(OUT/'workflow.json'):assert x['exit_code']==0
ns=load(OUT/'native-safety-summary.json');assert ns['complete_moves']==ns['source_releases']==18 and ns['frame_reuse_cases']==6
assert load(OUT/'control/PASS.json')['correct']
for label in ['four-global','four-selective','four-uncacheable-selective']:
 a=load(OUT/'control'/label/'verified.json');assert a['native_migrations']==a['source_releases']==62 and a['useful_speculative']==a['timely_speculative']==a['speculative']==28
 a0=load(OUT/'control/four-global/verified.json');assert a['signature']==a0['signature']
assert load(OUT/'control/bank-uncacheable-stock/verified.json')['signature']==load(OUT/'pilots/1-uncacheable-visibility/verified.json')['signature']
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
# Checkpoint P10L data remain byte-identical; STATUS has its archived revision.
old=load(ROOT/'results/libra/p10l/review-inventory.json')
for row in old:
 if row['path']=='docs/libra/STATUS.md':
  b=subprocess.check_output(['git','show','1aece6a2c2babc8caa24da406345527e0a05b0a2:'+row['path']],cwd=ROOT)
  assert hashlib.sha256(b).hexdigest()==row['sha256']
 else:assert sha(ROOT/row['path'])==row['sha256'],row['path']
for path,h in load(OUT/'counter-population-diagnostic.json')['inputs'].items():assert sha(ROOT/path)==h
# Exact changed Go paths, including new source/test files; no unrelated user paths.
base=load(ROOT/'results/libra/p10k/freeze.json')['sources'];now=load(OUT/'freeze.json')['sources']
changes=[dict(path=p,kind='test' if p.endswith('_test.go') else 'production',before_sha256=base.get(p),after_sha256=h) for p,h in sorted(now.items()) if base.get(p)!=h]
assert len(changes)==20 and not any('/mmp/' in x['path'] or '/ppc/' in x['path'] or '/estimator/' in x['path'] for x in changes)
write(OUT/'source-changes.json',changes)
# All native rejections still target stationary allocations before any epoch.
rejections=[]
for p in sorted((OUT/'evaluation').glob('*-selective')):
 c=load(p/'config.json');initial={x['Page']['VAddr']:x for x in c['initial_mappings']};hist={x['ActionID'] for x in load(p/'run.json')['migration_history']}
 with gzip.open(p/'actions.jsonl.gz','rt') as f:
  for line in f:
   x=json.loads(line)
   if x['Stage']!='rejected':continue
   q=x['Request'];assert not initial[q['VAddr']]['Page']['Unified'] and x['Failure']=='unsupported_or_conflicting_migration' and q['DecisionID'] not in hist
   rejections.append(dict(run=p.name,request=q,failure=x['Failure'],initial=initial[q['VAddr']]))
assert len(rejections)==96;write(OUT/'native-rejections.json',rejections)
counts={}
for mod in ['akita','mgpusim']:
 text=(OUT/'validation'/(mod+'-all.log')).read_text();assert 'FAIL' not in text
 counts[mod]=sum(s.startswith('ok ') or s.startswith('ok\t') for s in text.splitlines())
summary=load(OUT/'accepted-summary.json')
write(OUT/'PASS.json',dict(phase='10M only',classification='PASS — bounded opt-in remote data fidelity and counter/owner audit; no net LIBRA speedup',checkpoint_P10L='1aece6a2c2babc8caa24da406345527e0a05b0a2',binary_sha256=seal,source_changes=len(changes),production_files=sum(x['kind']=='production' for x in changes),test_files=sum(x['kind']=='test' for x in changes),pilots=4,measurements=20,original_controls=7,full_suites=counts,validation_commands=len(journal),exact_replays=2,complete_native_test_moves=18,native_test_reuse_cases=6,counter_diagnostic_receipts=36,original_algorithms_unchanged=True,R9_default=True,global_migration_default=True,Phase3='PARTIAL',blocked=['general post-control recovery','full-aperture routing'],historical_P10L_content_hashes_preserved=len(old),historical_counter_inputs_preserved=True,excluded_pre_origin_budget=True,cohort_medians_ns={k:v['median_ns'] for k,v in summary['groups'].items()},cohort_source_releases={k:v['source_releases'] for k,v in summary['groups'].items()},stop='Stop after Phase10M'))
# Fresh raw data fingerprints; bulky traces/binaries are deliberately excluded
# from the review whitelist, but retained locally for reproduction.
inputs=[]
for folder in ['pilots','evaluation','control','native-raw']:
 for p in sorted((OUT/folder).rglob('*')):
  if p.is_file() and (p.suffix in ['.json','.gz']):inputs.append(dict(path=str(p.relative_to(ROOT)),bytes=p.stat().st_size,sha256=sha(p)))
write(OUT/'raw-evidence-manifest.json',inputs)
# Review small evidence only. The original run/config/trace files remain outside.
paths=[ROOT/'docs/libra/10M-remote-cache-and-counter-fidelity.md',ROOT/'docs/libra/STATUS.md']+[ROOT/x['path'] for x in changes]
for p in sorted(OUT.glob('*')):
 if p.is_file() and p.name not in ['review-inventory.json','review-paths.txt'] and not p.name.startswith('finish-') and p.suffix in ['.json','.md','.py','.log','.csv','.svg','.png']:paths.append(p)
for folder in ['checkpoint','validation','pilots-analysis','evaluation-analysis']:
 for p in sorted((OUT/folder).glob('*')):
  if p.is_file() and p.suffix in ['.json','.log'] and (not folder.endswith('-analysis') or p.name in ['measurements.json','timings.json']):paths.append(p)
for folder in ['pilots','evaluation','control']:
 for p in sorted((OUT/folder).rglob('verified.json')):paths.append(p)
 for name in ['commands.json','PASS.json']:
  p=OUT/folder/name
  if p.exists():paths.append(p)
for mode in ['r9-selective','uncacheable-selective']:paths.append(OUT/'replay'/mode/'report.json')
paths=sorted(set(paths));assert not any('pre-origin-budget' in str(p) or 'native-raw' in str(p) or p.name.endswith('.gz') for p in paths)
manifest=[dict(path=str(p.relative_to(ROOT)),bytes=p.stat().st_size,sha256=sha(p)) for p in paths]
write(OUT/'review-inventory.json',manifest)
(OUT/'review-paths.txt').write_text('\n'.join([x['path'] for x in manifest]+['results/libra/p10m/review-inventory.json','results/libra/p10m/review-paths.txt'])+'\n')
print(json.dumps(load(OUT/'PASS.json'),indent=2));print('compact files',len(paths),'bytes',sum(x['bytes'] for x in manifest))
