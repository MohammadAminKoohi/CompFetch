"""Sequential final-source gates and the predeclared, bounded cohort."""
import subprocess,time
from run import OUT,ROOT,ENV,load,write,check_seal,sha

seal=check_seal()
journal=OUT/'final-gate-commands.json'
done=load(journal) if journal.exists() else []
def command(name,argv,cwd=ROOT):
    old=next((x for x in done if x['name']==name),None)
    if old:
        assert old['binary_sha256']==seal and old['argv']==argv and old['exit_code']==0
        return
    start=time.monotonic()
    with (OUT/(name+'.log')).open('w') as log:
        result=subprocess.run(argv,cwd=cwd,env=ENV,stdout=log,stderr=subprocess.STDOUT)
    row=dict(name=name,argv=argv,cwd=str(cwd),binary_sha256=seal,exit_code=result.returncode,wall_s=time.monotonic()-start)
    done.append(row);write(journal,done)
    print(name,result.returncode,round(row['wall_s'],2),flush=True)
    assert result.returncode==0,name
    check_seal()

assert load(OUT/'pilots-analysis/timings.json')
for kind in ('tier1','gpu'):
    case='1-uncacheable-'+kind+'-selective'
    classified=load(OUT/'candidates'/(case+'.json'))
    scored=load(OUT/'pilots-analysis'/(case+'-summary.json'))
    for a,b in [('unique','unique_accuracy'),('instances','instance_accuracy')]:
        assert all(classified[a][k]==scored[b][k]for k in ('numerator','denominator')),'candidate population mismatch'
command('final-validation',['python3',str(OUT/'validate.py')])
replays={}
for kind in ('tier1','gpu'):
    case='1-uncacheable-'+kind+'-selective'
    dest=OUT/'replay'/kind
    command('final-replay-'+kind,['go','run','-mod=readonly',str(OUT/'replay.go'),str(OUT/'pilots'/case),'0','ppc',str(dest)],ROOT/'mgpusim')
    r=load(dest/'report.json')
    assert r['pass'] and r['matches_live_configuration'] and len(r['checks'])==7 and all(r['checks'].values())
    replays[kind]={k:r[k] for k in ('pass','checks','audit_sha256','matches_live_configuration')}
    replays[kind]['trace_sha256']=sha(OUT/'pilots'/case/'trace.jsonl.gz')
write(OUT/'replay-checks.json',replays)
command('final-original-controls',['python3',str(OUT/'control.py')])
command('final-launch-attribution',['python3',str(OUT/'launch_gaps.py')])
command('final-causal-provenance',['python3',str(OUT/'investigate.py')])
for kind in ('tier1','gpu'):
    case='1-uncacheable-'+kind+'-selective'
    r=load(OUT/'pilots'/case/'run.json');l=load(OUT/'learning'/(case+'.json'));w=load(OUT/'work'/(case+'.json'))
    assert r['correct'] and r['complete'] and r['trace']['complete'] and not r['trace']['truncated'] and r['trace']['unattributed']==0
    assert l['all_native_L2_learning_receipts_joined'] and len(l['learning_by_way'])>=2
    assert w['CUs_per_GPU']=={str(g):64 for g in (1,2,3,4)}
    assert r['ppc']['Pending']==r['ppc']['Waiting']==0
gpu=load(OUT/'investigation/1-uncacheable-gpu-selective.json')
assert gpu['conservation'] and gpu['all_hardware_report_and_owner_proofs_joined']
v=load(OUT/'validation/commands.json');assert len(v)==29 and all(x['exit_code']==x['expected_exit'] for x in v)
write(OUT/'feasibility.json',dict(pass_=True,binary_sha256=seal,configuration='fir-bank2-length65536',outputs=786432,logical_roots=1916928,all64CUs_per_GPU=True,multiple_actual_learning_ways=True,native_identity_and_routing=True,complete_capture=True,exact_replay=replays,regression_commands=len(v)))
f=load(OUT/'feasibility.json');f['pass']=f.pop('pass_');write(OUT/'feasibility.json',f)
command('final-evaluation',['python3',str(OUT/'run.py'),'evaluation'])
command('final-score-evaluation',['python3',str(OUT/'score.py'),'evaluation'])
