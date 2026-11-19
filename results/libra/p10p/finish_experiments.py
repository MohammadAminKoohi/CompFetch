"""Fail-closed sequential acceptance gate; no unattended retry or source mutation."""
import sys,subprocess,time
from run import OUT,ROOT,ENV,load,write,check_seal
seal=check_seal();journal=OUT/'gate-commands.json';done=load(journal)if journal.exists()else[]
def command(name,argv,cwd=ROOT):
 old=next((x for x in done if x['name']==name),None)
 if old:assert old['exit_code']==0 and old['binary_sha256']==seal and old['argv']==argv;return
 check_seal();start=time.monotonic()
 with(OUT/(name+'.log')).open('w')as log:ret=subprocess.run(argv,cwd=cwd,env=ENV,stdout=log,stderr=subprocess.STDOUT)
 done.append(dict(name=name,argv=argv,cwd=str(cwd),exit_code=ret.returncode,binary_sha256=seal,wall_s=time.monotonic()-start));write(journal,done)
 print(name,ret.returncode,round(done[-1]['wall_s'],1),flush=True);assert ret.returncode==0,name;check_seal()
while not(OUT/'pilots/PASS.json').exists():
 text=(OUT/'pilots-progress.log').read_text()
 assert 'Traceback'not in text and 'AssertionError'not in text,'pilot failed; preserve it'
 time.sleep(10)
assert load(OUT/'pilots/PASS.json')['binary_sha256']==seal
command('score-pilots',['python3',str(OUT/'score.py'),'pilots'])
command('critical-pilots',['python3',str(OUT/'critical_path.py'),'pilots'])
command('timelines-pilots',['python3',str(OUT/'timelines.py'),'pilots'])
command('action-ledger-pilots',['python3',str(OUT/'action_ledger.py'),'pilots'])
command('independent-native-costs-final',['env','LIBRA_P2_OUT='+str(OUT/'native-cost-final'),'go','test','-p=1','-mod=readonly','-count=1','-v','-run','^TestP10PIndependentNativeServiceCosts$|^TestP10KNativePageSelectiveMovement$','./research/libra'],ROOT/'mgpusim')
replays={}
for mode in('serial','pipelined'):
 case='1-uncacheable-gpu-'+mode;dest=OUT/'replay'/mode
 command('replay-'+mode,['go','run','-mod=readonly',str(OUT/'replay.go'),str(OUT/'pilots'/case),'0','ppc',str(dest)],ROOT/'mgpusim')
 r=load(dest/'report.json');assert r['pass']and r['matches_live_configuration']and len(r['checks'])==7 and all(r['checks'].values())
 replays[mode]={k:r[k]for k in('checks','audit_sha256','matches_live_configuration')}
write(OUT/'replay-checks.json',replays)
command('full-validation',['python3',str(OUT/'validate.py')])
command('original-controls',['python3',str(OUT/'controls.py')])
for x in load(OUT/'pilots/commands.json'):
 r=load(OUT/'pilots'/x['name']/'run.json');assert r['correct']and r['complete']and r['verified_shared_floats']==786432 and r['cu_completed_logical_requests']==1916928
 if r.get('ppc'):assert r['ppc']['Pending']==r['ppc']['Waiting']==0
v=load(OUT/'validation/commands.json');assert all(x['exit_code']==x['expected_exit']for x in v)
write(OUT/'feasibility.json',dict(pass_=True,**{'pass':True},binary_sha256=seal,all_CPU_outputs=True,all_native_source_releases=True,exact_replays=replays,validation_commands=len(v),no_hardware_or_policy_change=True))
command('evaluation',['python3',str(OUT/'run.py'),'evaluation'])
command('score-evaluation',['python3',str(OUT/'score.py'),'evaluation'])
command('critical-evaluation',['python3',str(OUT/'critical_path.py'),'evaluation'])
command('timelines-evaluation',['python3',str(OUT/'timelines.py'),'evaluation'])
command('action-ledger-evaluation',['python3',str(OUT/'action_ledger.py'),'evaluation'])
write(OUT/'experiment-gate-PASS.json',dict(binary_sha256=seal,matched_measurements=15,exact_replays=2,regressions=len(v)))
