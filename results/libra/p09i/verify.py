#!/usr/bin/env python3
"""Final read-only scientific/preservation checks plus compact manifests."""
import gzip,hashlib,json,subprocess
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09i'
def load(p):return json.loads(p.read_text() if p.exists() else gzip.decompress(Path(str(p)+'.gz').read_bytes()))
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
hist=load(R/'results/libra/p09h/artifact-manifest.json')
for x in hist:assert sha(R/'results/libra/p09h'/x['path'])==x['sha256'],x['path']
meta=load(O/'final-checks/commands.json');assert len(meta)==5 and all(x['exit_code']==0 for x in meta)
regs=load(O/'regressions/commands.json');assert all(x['exit_code']==x['expected_exit'] for x in regs)
replays=[]
for name in ['two-on','pairs-on','shared-on']:
 q=load(O/('replay-'+name)/'report.json');assert q['pass'] and q['matches_live_configuration'];replays.append(dict(run=name,passed=True,records=q['stream']['records']))
x=load(O/'final-active/TestP9ISourcePMCRetirementStillBlocked/lifetime-diagnostic.json');assert x['source_retained'] and x['old_source_replies']==1 and x['destination_rejections']==1
short=load(O/'final-active/TestP9IIncompleteCopyRemainsFailStop/incomplete.json');assert short['acknowledged_bytes']==4032 and short['pending_copy_writes']==1
samples=[]
for p in sorted((O/'final-native').rglob('lifetime.json')):
 q=load(p);assert q['Quiescence'] and len(q['Participants']['closure'])==4 and q['WriteACKNS']<q['CopyStartedNS'] and not q['PostCompleteWritebacks'] and q['WaitingCUCompletionCounts']==[1]*4 and q['Copy']['SourceRetained'];samples.append(dict(path=str(p.relative_to(R)),old_write_ack_ns=q['WriteACKNS'],copy_start_ns=q['CopyStartedNS'],bytes=q['Copy']['Bytes'],source_retained=q['Copy']['SourceRetained']))
assert len(samples)==6
for x in load(O/'lossless-native-compression.json'):
 raw=gzip.decompress((R/x['compressed']).read_bytes());assert len(raw)==x['bytes'] and hashlib.sha256(raw).hexdigest()==x['sha256']
paths=load(O/'intended-files.json');inventory=[dict(path=x,bytes=(R/x).stat().st_size,sha256=sha(R/x),production=x.endswith('.go') and not x.endswith('_test.go')) for x in paths]
write(O/'source-inventory.json',inventory)
write(O/'final-verification.json',dict(phase='9I',gate='PARTIAL — Corrected migration synchronization',branch=subprocess.check_output(['git','branch','--show-current'],cwd=R,text=True).strip(),head=subprocess.check_output(['git','rev-parse','HEAD'],cwd=R,text=True).strip(),P9I_committed=False,P9H_historical_artifact_hashes_preserved=len(hist),final_complete_suite_commands=meta[-2:],focused_five_command=load(O/'final-focused-command.json'),standard_commands_pass=True,known_capability_commands_fail_as_documented=True,source_snapshot_cases=samples,workloads=load(O/'workloads/verified.json'),replay=replays,source_PMC_stale_pull_still_accepted=True,source_reclamation='BLOCKED',source_releases=0,pinning_preserved=True,repeated_migration='BLOCKED',post_control_recovery='BLOCKED',no_hardware_or_policy_change=True,no_positive_performance_claim=True,production_source_frozen=True))
artifacts=[]
for p in sorted(O.rglob('*')):
 if p.is_file() and p.name!='artifact-manifest.json':artifacts.append(dict(path=str(p.relative_to(R)),bytes=p.stat().st_size,sha256=sha(p)))
write(O/'artifact-manifest.json',artifacts)
print('Verified:',len(hist),'historical artifacts,',len(samples),'native snapshot cases,',len(paths),'intended files,',len(artifacts),'P9I artifacts; final gate PARTIAL')
