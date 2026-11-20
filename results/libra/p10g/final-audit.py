#!/usr/bin/env python3
"""Final evidence consistency checks; never invokes or changes online policy."""
import hashlib,json,subprocess,gzip
from pathlib import Path
from run import OUT, ROOT, check_seal, load, write
binary=check_seal()
assert subprocess.check_output(['git','branch','--show-current'],cwd=ROOT,text=True).strip()=='LIBRA'
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()=='292e057e8e24026463977ecbbdc769212f15f6e3'
assert load(OUT/'evaluation/PASS.json')==dict(binary_sha256=binary,matched=True,runs=20)
assert load(OUT/'pilots/PASS.json')==dict(binary_sha256=binary,matched=True,runs=4)
records=load(OUT/'evaluation-analysis/measurements.json');assert len(records)==20
for s in records:
 if s['mode']=='count-combined':
  assert s['completed_migrations']==s['source_releases']==62
  assert s['data_accuracy']==dict(numerator=28,denominator=28,value=1.0)
  assert s['pte_accuracy']==dict(numerator=0,denominator=0,value=None)
  assert s['page_coverage']['numerator']==28 and s['page_coverage']['denominator']==64
  assert s['access_coverage']['numerator']==7168 and s['access_coverage']['denominator']==16384
  assert s['migration_roles']==dict(initiating_demand=34,early_complete=28)
  assert s['native_outcomes']==dict(confirmed=62,rejected=4,cancelled_before_issue=2)
  assert s['traffic']['RemoteRequests']==512 and s['traffic']['CopyBytes']==253952
  assert s['ppc']['Pending']==s['ppc']['Waiting']==0 and s['repeated_moves']==0
  assert s['synchronization']['useful_CU_completions_inside_copy']==(4032 if s['early_restart'] else 0)
  assert s['unique_accuracy']['numerator']==34 and s['unique_accuracy']['denominator']==129
 else:
  assert s['source_releases']==s['completed_migrations']==0
for k,r in load(OUT/'replay/PASS.json').items():assert all(r['checks'].values())
assert set(load(OUT/'replay/PASS.json'))=={'fir-1-global','fir-1-early'}
assert load(OUT/'validation-accepted/PASS.json')['binary_sha256']==binary
for f,h in load(OUT/'changed-source-inventory.json').items():assert hashlib.sha256((ROOT/f).read_bytes()).hexdigest()==h
for f,h in load(OUT/'isa-assets.json').items():assert hashlib.sha256((ROOT/f).read_bytes()).hexdigest()==h
for f,h in load(OUT/'analysis-dependencies.json').items():assert hashlib.sha256((ROOT/f).read_bytes()).hexdigest()==h
assert not subprocess.check_output(['git','diff','--name-only','--','mgpusim/research/libra/mmp','mgpusim/research/libra/estimator','mgpusim/research/libra/ppc','mgpusim/research/libra/pipeline'],cwd=ROOT,text=True)
subprocess.run(['git','diff','--check'],cwd=ROOT,check=True)
write(OUT/'FINAL.json',dict(classification='PASS — safe early restart and genuine native copy/computation overlap',
 binary_sha256=binary,checkpoint='292e057e8e24026463977ecbbdc769212f15f6e3',pilots=4,measured_runs=20,
 all_outputs_and_native_ledgers_verified=True,source_seal_intact=True,new_mode_default=False,
 net_stock_speedup=False,net_visibility_speedup=False,algorithm_changes=False,
 known_blocked=['general_post_control_recovery','full_aperture_routing'],
 not_implemented=['fully_selective_pre_copy_quiescence','concurrent_migrations','eight_GPU_execution','paper_equivalent_fault_counter_hardware']))
print('P10G final evidence audit PASS',binary)
