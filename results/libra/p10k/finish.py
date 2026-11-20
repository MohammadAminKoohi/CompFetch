#!/usr/bin/env python3
"""Require the actual completed gates and create compact review evidence."""
import collections,gzip,hashlib,json,statistics,subprocess
from pathlib import Path
from run import OUT,ROOT,load,write,check_seal
seal=check_seal()
assert load(OUT/'pilots/PASS.json')['runs']==5 and load(OUT/'evaluation/PASS.json')['runs']==25
jobs=load(OUT/'validation/commands.json');assert len(jobs)==16 and all(x['exit_code']==x['expected_exit'] for x in jobs)
assert {x['name'] for x in jobs if x['exit_code']==1}=={'recovery-blocked','routing-blocked'}
full=load(OUT/'full-suite-commands.json');assert len(full)==2 and all(x['exit_code']==0 for x in full)
replay=load(OUT/'replay/PASS.json');assert len(replay)==3 and all(x['pass'] and all(x['checks'].values()) for x in replay.values())
assert load(OUT/'control/PASS.json')['matched_four_GPU_work']
measure=load(OUT/'evaluation-analysis/measurements.json');assert len(measure)==25 and collections.Counter(x['case'] for x in measure)=={x:5 for x in ('stock','visibility','global','early','selective')}
for phase in ('pilots','evaluation'):
 cmds=load(OUT/phase/'commands.json');assert all(x['exit_code']==0 and x['binary_sha256']==seal for x in cmds)
 for x in cmds:
  p=OUT/phase/x['name'];r,c=load(p/'run.json'),load(p/'config.json');assert r['correct'] and r['complete'] and not r['unfinished_cu_requests']
  assert c['gpu_quota_bytes']==c['pcie_link_cycles']==c['maintenance_period_ns']==0 and not c['dma_ordering']
  assert (c['remote_cost_ns'],c['migration_cost_ns'],c['page_bytes'])==(370,4648,4096)
  if c['active']:assert all(h['Bytes']==4096 and h['SourceRetired'] and h['SourceReleased'] and not h['Committed']['IsPinned'] for h in r['migration_history'])
pilot=next(x for x in load(OUT/'pilots-analysis/measurements.json') if x['case']=='selective');o=pilot['actual_PMC_overlap']
assert o['unrelated_CU_completions']>0 and o['unrelated_completions_after_close_before_isolation']>0
# Preserve every completed native action and every pre-control rejection in a
# compact ledger, joined to the actual original action identity.
ledger=[];rejections=[];pooled={}
for row in measure:
 if row['case'] not in ('global','early','selective'):continue
 p=OUT/'evaluation'/row['name'];r,c=load(p/'run.json'),load(p/'config.json')
 initial={x['Binding']['Allocation']:x['Page'] for x in c['initial_mappings']}
 native={}
 with gzip.open(p/'actions.jsonl.gz','rt') as f:
  for line in f:
   x=json.loads(line)
   if x['Native'] is not None:native[x['Native']['Request']['ID']]=x['Native']['Request']
   if x['Stage']=='rejected':
    q=x['Request'];page=initial[q['Expected']['Allocation']]
    assert q['Kind']=='migrate' and not page['Unified']
    rejections.append(dict(run=row['name'],original_request=q,reason=x['Failure'],initial_page=page,disposition='stationary allocation remains ineligible; no native copy or release'))
 for h in r.get('migration_history') or []:
  q=native[h['Token']['RequestID']];assert q['DecisionID']==h['ActionID']
  assert h['Stage']=='complete' and h['Bytes']==4096 and h['SourceRetired'] and h['SourceReleased']
  ledger.append(dict(run=row['name'],original_request=q,native=h))
for mode in ('stock','visibility','global','early','selective'):
 z=[x for x in measure if x['case']==mode];d=dict(raw_complete_ns=[round(x['complete_ns']) for x in z],median_complete_ns=statistics.median(x['complete_ns'] for x in z),raw_RDMA_requests=[x['traffic']['RemoteRequests'] for x in z],native_copies=[x['completed_migrations'] for x in z],stock_reactive_copies=[x['legacy_copies'] for x in z])
 for k in ('unique_accuracy','instance_accuracy','data_accuracy','pte_accuracy','page_coverage','access_coverage'):
  n=sum(x[k]['numerator'] for x in z);den=sum(x[k]['denominator'] for x in z);d[k]=dict(numerator=n,denominator=den,value=n/den if den else None,definition='pooled repeated run populations; per-run denominators in measurements.json')
 for k in ('ppc','migration_roles','native_outcomes'):
  counts=collections.Counter()
  for x in z:counts.update(x[k] or {})
  d[k]=dict(counts)
 pooled[mode]=d
write(OUT/'native-action-ledger.json',ledger)
write(OUT/'native-rejections.json',rejections)
write(OUT/'accepted-results-summary.json',pooled)
summary=dict(classification='PASS — safe opt-in page-selective migration and real GPU progress during isolation/copy',scope='Phase10K only',checkpoint='e65df79d7837a6966d070ae4dedacc53e29ef39f',binary_sha256=seal,correctness_pilots=5,matched_measurements=25,full_suites=full,focused_regression_commands=len(jobs),expected_BLOCKED=['general post-control recovery','full-aperture routing'],exact_replays=3,selective_pilot_overlap=o,default_protocol='global',page_selective='explicit opt-in',original_algorithm_changes=False,hardware_changes=False,excluded='pre-certificate-final-cohort and incomplete/failing development records; no previous-executable timings pooled',unrelated='pre-existing RAW_EVIDENCE.md deletion and unrelated user files preserved',stop='Stop after Phase10K; no 8-GPU or next phase started')
write(OUT/'PASS.json',summary)
write(OUT/'replay-summary.json',{k:dict(pass_=v['pass'],checks=v['checks'],report_sha256=hashlib.sha256((OUT/'replay'/k/'report.json').read_bytes()).hexdigest()) for k,v in replay.items()})
write(OUT/'progress.json',dict(summary,stopped=True,remaining=[]))
subprocess.run(['python3',str(OUT/'inventory.py')],cwd=ROOT,check=True)
subprocess.run(['git','diff','--check','--','akita','mgpusim','docs/libra/STATUS.md','docs/libra/10K-page-selective-migration.md'],cwd=ROOT,check=True)
# Compact review paths only. Captures, executables, pending snapshots, archives,
# per-run requests/actions and old phase datasets never enter this inventory.
paths=[x['path'] for x in load(OUT/'source-changes.json')]
paths += ['docs/libra/10K-page-selective-migration.md','docs/libra/STATUS.md']
for glob in ('*.py','*.json','*.svg','*.log','*.md'):
 paths += [str(p.relative_to(ROOT)) for p in OUT.glob(glob) if p.is_file() and p.name not in ('pre-certificate-diagnostic-freeze.json',)]
paths += [str(p.relative_to(ROOT)) for directory in ('validation','replay') for p in (OUT/directory).glob('*.log')]
paths += [str(p.relative_to(ROOT)) for directory in ('validation','replay') for p in (OUT/directory).glob('*.json')]
paths += [str(p.relative_to(ROOT)) for glob in ('*.json','*.log') for p in (OUT/'checkpoint').glob(glob)]
paths += [str((OUT/'control/rejected-convolution-invocation.json').relative_to(ROOT)),str((OUT/'control/convolution-invalid-width128.log').relative_to(ROOT))]
paths += [str(p.relative_to(ROOT)) for directory in ('pilots','evaluation','control') for name in ('commands.json','PASS.json') if (p:=OUT/directory/name).exists()]
paths += [str(p.relative_to(ROOT)) for directory in ('pilots-analysis','evaluation-analysis') for name in ('measurements.json','timings.json') if (p:=OUT/directory/name).exists()]
paths=sorted(set(paths)-{str((OUT/'review-inventory.json').relative_to(ROOT))})
write(OUT/'review-inventory.json',[dict(path=p,bytes=(ROOT/p).stat().st_size,sha256=hashlib.sha256((ROOT/p).read_bytes()).hexdigest()) for p in paths])
(OUT/'review-paths.txt').write_text('\n'.join(paths+[str((OUT/'review-inventory.json').relative_to(ROOT)),str((OUT/'review-paths.txt').relative_to(ROOT))])+'\n')
print('PASS: final gates, datasets and compact inventory verified; stopped after10K')
