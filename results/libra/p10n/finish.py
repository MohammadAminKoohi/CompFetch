#!/usr/bin/env python3
"""Acceptance and compact review inventory; never edits prior phase evidence."""
import collections,csv,hashlib,json,statistics,subprocess
from pathlib import Path
from run import OUT,ROOT,load,write,check_seal,sha

def pooled(rows,key):
 n=sum(x[key]['numerator'] for x in rows);d=sum(x[key]['denominator'] for x in rows)
 return dict(numerator=n,denominator=d,value=n/d if d else None)
def ratio(x):return f"{x['numerator']}/{x['denominator']}"+(f" ({100*x['value']:.2f}%)" if x['value'] is not None else ' N/A')
def main():
 seal=check_seal();assert load(OUT/'pilots/PASS.json')['runs']==6 and load(OUT/'evaluation/PASS.json')['runs']==30
 tests=load(OUT/'validation/commands.json');assert load(OUT/'validation/PASS.json')['commands']==len(tests) and all(x['exit_code']==x['expected_exit'] for x in tests)
 assert load(OUT/'control/PASS.json')['correct']
 raw=load(OUT/'evaluation-analysis/measurements.json');assert len(raw)==30
 times=load(OUT/'evaluation-analysis/timings.json');summary={}
 for case in times:
  z=[x for x in raw if x['case']==case];assert len(z)==5
  summary[case]=dict(times=times[case],metrics={k:pooled(z,k) for k in ['unique_accuracy','instance_accuracy','data_accuracy','pte_accuracy','page_coverage','access_coverage']},copies=sum(x['completed_migrations'] for x in z),releases=sum(x['source_releases'] for x in z),roles=dict(sum((collections.Counter(x['migration_roles']) for x in z),collections.Counter())),RDMA=[x['traffic']['RemoteRequests'] for x in z],RDMA_wire_bytes=[x['traffic']['RDMAWireBytes'] for x in z],PMC_wire_bytes=[x['traffic']['PMCWireBytes'] for x in z],copy_bytes=sum(x['traffic']['CopyBytes'] for x in z),PPC_totals=dict(sum((collections.Counter(x['ppc'] or {}) for x in z),collections.Counter())),disjoint_time_deltas_ns=[x['disjoint_time_delta_visibility_ns'] for x in z],native_interval_union_ns=[x['synchronization']['native_interval_union_ns'] for x in z],copy_union_ns=[x['synchronization']['copy_union_ns'] for x in z],native_stages=[x['stages'] for x in z])
 write(OUT/'accepted-summary.json',summary)
 replay={}
 for mode in ('r9-tier1-selective','r9-gpu-selective','uncacheable-tier1-selective','uncacheable-gpu-selective'):
  p=OUT/'replay'/mode/'report.json';r=load(p);assert r['pass'] and all(r['checks'].values())
  replay[mode]=dict(pass_=r['pass'],checks=r['checks'],audit_sha256=r['audit_sha256'],full_report_sha256=sha(p),counter_stats=(r['counter'].get('gpu_page_registers') or {}).get('Stats'))
 write(OUT/'replay-checks.json',replay)
 package_counts={}
 for mod in ('akita','mgpusim'):
  lines=(OUT/'validation'/(mod+'-all.log')).read_text().splitlines();assert not any(x.startswith('FAIL') for x in lines)
  package_counts[mod]=dict(passed=sum(x.startswith('ok ') or x.startswith('ok\t') for x in lines),no_test=sum(x.startswith('?') for x in lines))
 accept=dict(classification='PASS — opt-in native GPU-page evidence correction; no paper-equivalence or automatic speedup claim',binary_sha256=seal,checkpoint_P10M=load(OUT/'freeze.json')['checkpoint'],source_files=len(load(OUT/'freeze.json')['sources']),correctness_pilots=6,matched_repetitions=30,validation_commands=len(tests),full_suites=package_counts,exact_replays=len(replay),original_algorithms_unchanged=True,default_Tier1_R9_global=True,Phase3='PARTIAL',blocked=['general post-control recovery','full-aperture routing'],summary={k:dict(median_ns=v['times']['median'],speedup_visibility=v['times']['speedup_vs_same_hardware_visibility'],copies=v['copies'],source_releases=v['releases']) for k,v in summary.items()})
 write(OUT/'acceptance.json',accept)
 with (OUT/'measurements.csv').open('w',newline='') as f:
  cols=['name','case','repetition','complete_ns','completed_migrations','source_releases','RDMA_requests','copy_bytes','candidate_correct','candidate_total','data_used','data_completed','PTE_used','PTE_completed']
  w=csv.DictWriter(f,fieldnames=cols);w.writeheader()
  for x in raw:w.writerow(dict(name=x['name'],case=x['case'],repetition=x['repetition'],complete_ns=x['complete_ns'],completed_migrations=x['completed_migrations'],source_releases=x['source_releases'],RDMA_requests=x['traffic']['RemoteRequests'],copy_bytes=x['traffic']['CopyBytes'],candidate_correct=x['unique_accuracy']['numerator'],candidate_total=x['unique_accuracy']['denominator'],data_used=x['data_accuracy']['numerator'],data_completed=x['data_accuracy']['denominator'],PTE_used=x['pte_accuracy']['numerator'],PTE_completed=x['pte_accuracy']['denominator']))
 # Review source/test files and compact evidence only. No bulk capture/binary.
 source=list(subprocess.check_output(['git','diff','--name-only','--','mgpusim','akita'],cwd=ROOT,text=True).splitlines())
 source += [str(p.relative_to(ROOT)) for root in ['mgpusim/research/libra/estimator','mgpusim/research/libra/pipeline','mgpusim/research/libra'] for p in (ROOT/root).glob('gpupage*.go')]
 paths=set(source+['docs/libra/10N-fidelity-and-performance-corrections.md','docs/libra/STATUS.md'])
 for p in OUT.rglob('*'):
  if not p.is_file() or p.suffix in ('.gz','.pyc') or '__pycache__' in p.parts:continue
  if 'before-owner-fanout' in p.parts:
   rel=str(p.relative_to(OUT/'before-owner-fanout'))
   keep={'freeze.json','plan.json','disposition.json','measurement-summary.md','evaluation/commands.json','pilots/commands.json','control/commands.json','evaluation-analysis/timings.json','evaluation-analysis/measurements.json','source-before/mgpusim/research/libra/pipeline/gpupagecounter.go'}
   if rel not in keep and not (rel.startswith('control/') and p.name=='verified.json'):continue
  if any(x in p.parts for x in ('development-gpu-r9','development-gpu-r9-v2','development-replay','native-raw','excluded-interrupted-workflow')):continue
  if p.name in ('finish.log','final-progress.log','run.json','memory-profile.json','config.json','workload.json','admission.json','maintenance.json','report.json'):continue
  if 'pilots-analysis' in p.parts and p.name!='measurements.json' and p.name!='timings.json':continue
  if p.stat().st_size>800000:continue
  paths.add(str(p.relative_to(ROOT)))
 paths.discard('results/libra/RAW_EVIDENCE.md')
 # Inventory itself is outside its hash set to avoid a self-reference.
 inv='results/libra/p10n/inventory.json';rev='results/libra/p10n/review-paths.txt';paths.discard(inv);paths.discard(rev)
 write(OUT/'inventory.json',dict(files=[dict(path=p,bytes=(ROOT/p).stat().st_size,sha256=sha(ROOT/p)) for p in sorted(paths)],exclusions=['raw compressed traces','binary','large derived native JSON','historical datasets','unrelated RAW_EVIDENCE.md deletion','incomplete and development runs']))
 (OUT/'review-paths.txt').write_text('\n'.join(sorted(paths|{inv,rev}))+'\n')
 print(json.dumps(accept,indent=2))
if __name__=='__main__':main()
