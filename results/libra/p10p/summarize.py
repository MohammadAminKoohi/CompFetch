"""Aggregate only accepted final-executable runs; retain exact denominators."""
import collections,csv,json,pathlib,statistics
O=pathlib.Path(__file__).resolve().parent
def load(p):return json.loads(p.read_text())
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
seal=load(O/'freeze.json')['binary_sha256'];assert load(O/'experiment-gate-PASS.json')['binary_sha256']==seal
measure=load(O/'evaluation-analysis/measurements.json');crit={x['case']:x for x in load(O/'evaluation-critical-path.json')};led={x['case']:x for x in load(O/'evaluation-action-ledger.json')};commands=load(O/'evaluation/commands.json');assert len(measure)==len(commands)==15 and all(x['binary_sha256']==seal and x['exit_code']==0 for x in commands)
metrics=('unique_accuracy','instance_accuracy','data_accuracy','pte_accuracy','page_coverage','access_coverage');modes=('uncacheable-visibility','uncacheable-gpu-serial','uncacheable-gpu-pipelined');summary={};flat=[]
for mode in modes:
 a=[x for x in measure if x['case']==mode];assert len(a)==5
 raw=[x['complete_ns']for x in a];m=dict(raw_complete_ns=raw,median_ns=statistics.median(raw),min_ns=min(raw),max_ns=max(raw),pooled={})
 for key in metrics:
  num=sum(x[key]['numerator']for x in a);den=sum(x[key]['denominator']for x in a);m['pooled'][key]=dict(numerator=num,denominator=den,value=num/den if den else None)
 m['PTE_service_populations']={k:sum(x.get('pte',{}).get(k,0)for x in a)for k in('completed','new','new_initiating','new_total','timely','used')}
 m['native_migrations']=sum(x['completed_migrations']for x in a);m['source_releases']=sum(x['source_releases']for x in a);assert m['native_migrations']==m['source_releases']
 m['initiating_migrations']=sum(x['migration_roles'].get('initiating_demand',0)for x in a);assert m['initiating_migrations']+m['pooled']['data_accuracy']['denominator']==m['native_migrations']
 m['traffic']={k:sum(x['traffic'][k]for x in a)for k in('RemoteRequests','RemoteBytes','RDMAWireBytes','CopyPulls','CopyBytes','PMCWireBytes')};assert m['traffic']['CopyBytes']==4096*m['native_migrations']and m['traffic']['CopyPulls']==64*m['native_migrations']
 for key in('known_initiating','known_requester_decisions','predictions','repeated_moves'):m[key]=sum(x[key]for x in a)
 m['trigger_populations_by_run']=[x['triggers']for x in a]
 m['PPC']={k:sum((x.get('ppc')or{}).get(k,0)for x in a)for k in('Evaluations','MigrationProposals','MappingProposals','Defers','Confirmed','Failed','Cancelled','Resumed','Pending','Waiting','StaleOutcomes','DuplicateOutcomes','TimedOut')}
 assert m['PPC']['Pending']==m['PPC']['Waiting']==m['PPC']['StaleOutcomes']==m['PPC']['DuplicateOutcomes']==m['PPC']['TimedOut']==0
 reasons=collections.Counter()
 for x in a:
  for z in x['decision_reasons']:reasons[z['action'],z['reason']]+=z['count']
 m['decision_reasons']=[dict(action=k[0],reason=k[1],count=v)for k,v in sorted(reasons.items())]
 m['synchronization']={k:sum(x['synchronization'][k]for x in a)for k in('all_paused_union_ns','copy_union_ns','native_interval_union_ns','overlap_copies','useful_CU_completions_inside_copy')}
 m['boundary_partition_mean_ns']={k:statistics.mean(crit[x['name']]['partition'][k]for x in a)for k in crit[a[0]['name']]['partition']};assert abs(sum(m['boundary_partition_mean_ns'].values())-statistics.mean(raw))<1e-5
 m['representative_actual_median_run']=next(x['name']for x in a if x['complete_ns']==m['median_ns'])
 if mode!='uncacheable-visibility':
  m['max_inflight']=max(led[x['name']]['peak_inflight']for x in a);m['maps_issued_during_pending_migration']=sum(led[x['name']]['maps_issued_during_pending_migration']for x in a)
  rej=collections.Counter()
  for x in a:rej.update(led[x['name']]['rejection_reasons'])
  m['actual_rejection_reasons']=dict(rej)
 for x in a:
  flat.append(dict(name=x['name'],mode=mode,repetition=x['repetition'],complete_ns=x['complete_ns'],migrations=x['completed_migrations'],source_releases=x['source_releases'],speculative_copies=x['data_accuracy']['denominator'],useful_speculative_copies=x['data_accuracy']['numerator'],timely_pages=x['page_coverage']['numerator'],RDMA=x['traffic']['RemoteRequests'],copy_bytes=x['traffic']['CopyBytes'],new_speculative_PTE=x['pte_accuracy']['denominator'],used_speculative_PTE=x['pte_accuracy']['numerator'],**crit[x['name']]['partition']))
 summary[mode]=m
for mode,m in summary.items():m['speedup_vs_matched_visibility']=summary[modes[0]]['median_ns']/m['median_ns'];m['overhead_vs_matched_visibility_percent']=100*(m['median_ns']/summary[modes[0]]['median_ns']-1)
summary['incremental_mapping_execution']=dict(speedup_serial_over_pipelined=summary[modes[1]]['median_ns']/summary[modes[2]]['median_ns'],difference_ns=summary[modes[2]]['median_ns']-summary[modes[1]]['median_ns'],caveat='Actual independent repetitions on the same executable; policy-feedback differences retained. Not a controlled identical-action speedup claim or a paper-equivalent hardware result.')
write(O/'accepted-summary.json',dict(binary_sha256=seal,configurations=summary,all_modes_same_useful_work_and_cold_placement=True,measurements=15,conventional_recall='undefined: no separately established prediction horizon/FN population'))
with(O/'raw-measurements.csv').open('w')as f:w=csv.DictWriter(f,fieldnames=list(flat[0]));w.writeheader();w.writerows(flat)
print(json.dumps(summary,indent=2))
