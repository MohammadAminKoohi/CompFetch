"""Verify accepted evidence without launching or changing simulator work."""
import hashlib,json,pathlib
from run import OUT,ROOT,load,write,check_seal
seal=check_seal();gate=load(OUT/'experiment-gate-PASS.json');assert gate['binary_sha256']==seal
assert gate['matched_measurements']==15 and gate['exact_replays']==2
v=load(OUT/'validation/commands.json');assert len(v)>=33 and all(x['exit_code']==x['expected_exit']for x in v)
for name in ('akita-all','mgpusim-all','P10P-waiter-lifetime-race','P10P-native-join-race','P10P-mapping-window-race','recovery-blocked','routing-blocked'):
 assert any(x['name']==name for x in v)
for stage,count in [('pilots',3),('evaluation',15)]:
 a=load(OUT/stage/'commands.json');assert len(a)==count and all(x['exit_code']==0 and x['binary_sha256']==seal for x in a)
 ss=[load(OUT/stage/x['name']/'verified.json')['signature']for x in a];assert all(x==ss[0]for x in ss)
 for x in a:
  r=load(OUT/stage/x['name']/'run.json');assert r['complete']and r['correct']and r['verified_shared_floats']==786432 and r['cu_completed_logical_requests']==1916928
  if r.get('ppc'):assert r['ppc']['Pending']==r['ppc']['Waiting']==0
  assert r['dram_capacity']['source_frames_reclaimed_count']==len(r.get('migration_history')or[])
 assert len(load(OUT/(stage+'-analysis')/'measurements.json'))==count
 for x in load(OUT/(stage+'-action-ledger.json')):assert x['all_original_prediction_identities_and_native_class_FIFO']and x['only_one_physical_action_and_no_same_page_overlap']
s=load(OUT/'accepted-summary.json');assert s['binary_sha256']==seal
assert all(load(OUT/'replay'/mode/'report.json')['pass']for mode in('serial','pipelined'))
assert load(OUT/'control/PASS.json')['runs']==4
assert load(OUT/'historical-preservation.json')['hash_mismatches']==[]
assert len(load(OUT/'independent-copy-costs.json')['copies'])==6
assert len(load(OUT/'independent-service-summary.json')['route_distributions'])==32
write(OUT/'acceptance.json',dict(classification='PASS',binary_sha256=seal,checkpoint_P10O='4e616f8fbbba058b1746f42cda27abf9b1b319d1',coherent_production_corrections=2,matched_measurements=15,full_correctness_pilots=3,validation_commands=len(v),both_complete_Go_suites=True,exact_full_state_replays=2,original_controls=4,outputs_per_run=786432,logical_roots_per_run=1916928,original_policy_and_hardware_unchanged=True,source_and_physical_request_safety_preserved=True,Phase3='PARTIAL',blocked=['general post-control recovery','full-aperture routing'],performance_claim='See actual accepted same-executable medians; PASS does not imply net LIBRA speedup.'))
print('P10P evidence acceptance PASS')
