#!/usr/bin/env python3
"""Require complete accepted evidence, preserve P10K, inventory compact P10L."""
import collections,csv,hashlib,json,subprocess,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;K=ROOT/'results/libra/p10k'
sys.path.insert(0,str(K));import run as old
load=old.load;write=old.write
sha=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
seal=old.check_seal();head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip();assert head=='8efa3dfb3f6f75fd1b961fd0c41a6796fa21ac2d'
assert subprocess.run(['git','diff','--quiet','--','akita','mgpusim'],cwd=ROOT).returncode==0
assert not subprocess.check_output(['git','diff','--cached','--name-only'],cwd=ROOT,text=True).strip()
assert subprocess.check_output(['git','diff','--name-status','--','results/libra/RAW_EVIDENCE.md'],cwd=ROOT,text=True).startswith('D\t')
# Historical content remains unchanged; STATUS now contains this new phase.
for x in load(K/'review-inventory.json'):
 if x['path']=='docs/libra/STATUS.md':
  blob=subprocess.check_output(['git','show',head+':'+x['path']],cwd=ROOT);assert hashlib.sha256(blob).hexdigest()==x['sha256']
 else:assert sha(ROOT/x['path'])==x['sha256'],x['path']
commands=load(OUT/'analysis-commands.json');assert len(commands)==5 and all(x['exit_code']==0 and sha(OUT/(x['name']+'.py'))==x['script_sha256'] for x in commands)
validation=load(OUT/'validation/commands.json');assert len(validation)==19 and all(x['exit_code']==x['expected_exit'] for x in validation)
assert {x['name'] for x in validation if x['exit_code']==1}=={'recovery-blocked','routing-blocked'}
checkpoint=load(OUT/'checkpoint/commands.json');assert len(checkpoint)==2 and all(x['exit_code']==0 for x in checkpoint)
assert (OUT/'validation/PASS.json').exists()
replays={m:load(OUT/'replay'/m/'report.json') for m in ('global','early','selective')};assert all(v['pass'] and len(v['checks'])==7 and all(v['checks'].values()) for v in replays.values())
reconcile=load(OUT/'reconciliation.json');assert reconcile==dict(unique=1747,unique_correct=190,PTE_services=724,PTE_used=21,speculative_migrations=18,useful_data_copies=0,source_releases=46,new_benchmark_processes=0)
summary=load(OUT/'summary.json');categories=collections.Counter();ptes=collections.Counter();moves=collections.Counter()
for row in summary:categories.update(row['unique_candidate_categories']);ptes.update(row['PTE_categories']);moves.update(row['data_categories'])
assert dict(categories)=={'allocated_never_GPU_data_demanded':68,'future_same_requester':190,'only_other_GPU':944,'same_requester_only_before_predictions':535,'unallocated_never_GPU_data_demanded':10}
assert ptes=={'all_requester_work_finished_before_service':26,'requester_never_data_demands_page':677,'used_in_valid_grant_lifetime':21}
assert moves=={'destination_work_already_finished':2,'no_destination_demand':16}
assert sum(x['instance_total'] for x in summary)==2046 and sum(x['instance_TP'] for x in summary)==230
with (OUT/'18-speculative-migrations.csv').open() as f:data=list(csv.DictReader(f))
assert len(data)==18 and sum(x['requester']!=x['destination'] for x in data)==4 and sum(x['destination_is_declared_consumer']=='True' for x in data)==2
assert all(int(x['copy_bytes'])==4096 and x['source_released']=='True' and int(x['post_completion_uses'])==0 for x in data)
assert all(float(x['copy_started_ns'])<=float(x['PMC_command_ns'])<float(x['PMC_complete_ack_ns'])<=float(x['copy_complete_ns'])<=float(x['Finish_ns']) for x in data)
assert all(not x['last_destination_completion_ns'] or float(x['last_destination_completion_ns'])<float(x['admitted_ns']) for x in data)
with (OUT/'speculative-PTE-services.csv').open() as f:services=list(csv.DictReader(f))
assert len(services)==724 and sum(int(x['use_count'])>0 for x in services)==21 and all(x['native_request']==x['ackRespondTo'] for x in services)
assert all(not int(x['use_count']) or float(x['native_complete_ns'])<float(x['first_demand_ns']) for x in services)
provenance=load(OUT/'stride-and-counter-provenance.json');units=provenance['all_36_selected_and_source_counter_receipts'];assert len(units)==36
assert all(x['PPC_count']==x['MMAT_count']==min(255,x['actual_completed_qualifying_units']//4*4) for x in units)
assert load(OUT/'learning-full-trace-crosscheck.json')['matched_events']==400
page=load(OUT/'page-demand-versus-RDMA.json');assert (len(page['page_rows']),page['logical_remote_reads'],page['actual_RDMA_reads'],page['unique_CU_remote_lines'])==(128,161672,8696,8696)
costs=load(OUT/'PTE-and-native-costs.json');stage={k:sum(x['disjoint_epoch_stages_ns'][k]['sum'] for x in costs) for k in costs[0]['disjoint_epoch_stages_ns']}
assert abs(sum(stage.values())-sum(x['native_epoch_union_ns'] for x in costs))<.001
assert sum(load(OUT/'runs'/f'{i}-selective'/'page-local-waits.json')['count'] for i in range(1,6))==1765
for x in load(K/'control/commands.json'):assert x['exit_code']==0 and x['binary_sha256']==seal
full={m:sum(line.startswith('ok ') or line.startswith('ok\t') for line in (OUT/'validation'/(m+'-all.log')).read_text().splitlines()) for m in ('akita','mgpusim')}
assert full==dict(akita=29,mgpusim=34)
# Hash only the actual inputs to this investigation, not historical campaigns.
inputs=[]
for rep in range(1,6):
 p=K/'evaluation'/f'{rep}-selective'
 for name in ('run.json','config.json','verified.json','pipeline.jsonl.gz','actions.jsonl.gz','requests.jsonl.gz','causal.jsonl.gz'):
  f=p/name;inputs.append(dict(path=str(f.relative_to(ROOT)),bytes=f.stat().st_size,sha256=sha(f)))
write(OUT/'input-manifest.json',dict(sealed_binary_sha256=seal,p10k_checkpoint=head,inputs=inputs,paper=dict(path='LIBRA.pdf',sha256=sha(ROOT/'LIBRA.pdf'))))
write(OUT/'replay-summary.json',{m:dict(pass_=v['pass'],checks=v['checks'],report_sha256=sha(OUT/'replay'/m/'report.json')) for m,v in replays.items()})
write(OUT/'PASS.json',dict(classification='PASS — complete utility investigation; no production defect demonstrated',phase='10L',checkpoint=head,binary_sha256=seal,production_changes=[],policy_or_hardware_changes=False,new_performance_or_workload_pilots=0,unique_candidates=dict(categories),PTE_services=dict(ptes),speculative_data=dict(moves),source_releases=46,full_suites=full,validation_commands=19,fresh_checkpoint_races=2,exact_replays=3,blocked=['general post-control recovery','full-aperture routing'],Phase3='PARTIAL',default='global; early/page-selective explicit opt-in',stop='Phase10L only'))
subprocess.run(['git','diff','--check','--','docs/libra/STATUS.md','docs/libra/10L-prediction-utility-investigation.md'],cwd=ROOT,check=True)
paths=['docs/libra/STATUS.md','docs/libra/10L-prediction-utility-investigation.md']
for pattern in ('*.py','*.json','*.csv','*.svg','*.log','README.md'):paths += [str(f.relative_to(ROOT)) for f in OUT.glob(pattern) if f.is_file()]
for directory in ('checkpoint','validation'):
 for pattern in ('*.py','*.json','*.log'):paths += [str(f.relative_to(ROOT)) for f in (OUT/directory).glob(pattern) if f.is_file()]
for mode in replays:paths.append(str((OUT/'replay'/mode/'report.json').relative_to(ROOT)))
# Normalized CSVs + small provenance are the review set. Larger duplicate
# per-run contexts/candidates/PTE dumps and original raw captures stay local.
for rep in range(1,6):
 for name in ('summary.json','learning.json','monitor-evidence.json','speculative-data.json','queue-partitions.json','page-local-waits.json'):
  paths.append(str((OUT/'runs'/f'{rep}-selective'/name).relative_to(ROOT)))
paths=sorted(set(paths)-{str((OUT/'review-inventory.json').relative_to(ROOT))})
write(OUT/'review-inventory.json',[dict(path=p,bytes=(ROOT/p).stat().st_size,sha256=sha(ROOT/p)) for p in paths])
(OUT/'review-paths.txt').write_text('\n'.join(paths+[str((OUT/'review-inventory.json').relative_to(ROOT)),str((OUT/'review-paths.txt').relative_to(ROOT))])+'\n')
print('PASS — all populations, current native identities, complete suites/races/replay and preserved source/evidence verified; stop after10L')
