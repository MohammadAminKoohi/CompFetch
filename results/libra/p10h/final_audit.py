#!/usr/bin/env python3
"""Verify the actual seal/exits and whitelist compact review files only."""
import hashlib
from pathlib import Path
from run import ROOT,OUT,load,write,check_seal

binary=check_seal();seal=load(OUT/'freeze.json')
for stage,n in [('pilots',8),('evaluation',26)]:
    p=load(OUT/stage/'PASS.json')
    assert p['binary_sha256']==binary and p['matched'] and p['runs']==n
for stage in ['validation-components','validation-applications','replay']:
    assert all(x['exit_code']==x['expected_exit'] for x in load(OUT/stage/'commands.json'))
assert all(all(x['checks'].values()) for x in load(OUT/'replay/PASS.json').values())
assert all(r['correct'] and r['complete'] and r['exit_code']==0 for r in load(OUT/'run-index.json'))
scope=load(OUT/'source-scope.json')
files=scope['changed']+scope['added']+['docs/libra/STATUS.md','docs/libra/10H-performance-and-fidelity-investigation.md']
names=['run.py','analyze.py','causal.py','control_costs.py','pipeline_costs.py','plot.py','validate.py','final_audit.py',
 'plan.json','validation-plan.json','freeze.json','inputs.json','source-scope.json','development-commands.json','run-index.json',
 'candidate-and-control-audit.json','driver-control-costs.json','pipeline-costs.json','admission-action-difference.json',
 'plot-requirements.txt','admission-times.svg','link-sensitivity-times.svg','checkpoint/review.json','checkpoint/AT-race.log',
 'checkpoint/native.log','calibration/native-transfers.json','calibration/native.log','pilots/commands.json','pilots/PASS.json',
 'pilots-analysis/measurements.json','evaluation/commands.json','evaluation/PASS.json','evaluation-analysis/measurements.json',
 'evaluation-analysis/timings.json','validation-components/commands.json','validation-applications/commands.json',
 'replay/commands.json','replay/PASS.json','pair-before.log','pair-upload-before-warm.log','pair-upload-after.log']
for folder in ['validation-components','validation-applications','replay']:
    names += [str(p.relative_to(OUT)) for p in sorted((OUT/folder).glob('*.log'))]
files+= [str((OUT/p).relative_to(ROOT)) for p in names]
inventory=[]
for f in sorted(set(files)):
    p=ROOT/f
    assert p.is_file() and p.stat().st_size<1024*1024,(f,p.stat().st_size)
    inventory.append(dict(path=f,bytes=p.stat().st_size,sha256=hashlib.sha256(p.read_bytes()).hexdigest()))
write(OUT/'review.json',dict(classification='PASS: causal audit, fixed-policy native-link sensitivity and safe opt-in independent admission; no net LIBRA prefetch speedup',
 checkpoint='30e1e7b8df078b9eb7ca1a46612793d8b1d20cef',binary_sha256=binary,source_files_verified=len(seal['sources']),
 intended_files=inventory,total_bytes=sum(r['bytes'] for r in inventory),ordinary_suites=dict(akita=29,mgpusim=34),
 expected_blocked=['general_post_control_recovery','full_aperture_routing'],
 replay=['1-global','1-early','1-round-early','1-link4-early'],accepted_pilots=8,accepted_measurements=26,
 excluded=['bulk captures','binaries','PNG previews (SVG retained)','plot environment/cache','superseded development cohorts',
 'pre-existing results/libra/RAW_EVIDENCE.md deletion','unrelated/historical untracked files'],
 P10H_commit='not requested; intended review inventory for the next checkpoint'))
print('PASS: seal, all exits, replay, 34 correct runs;',len(inventory),'compact intended files')
