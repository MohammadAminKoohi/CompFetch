"""Resume only complete, sealed jobs; never accept an interrupted capture."""
import pathlib,subprocess,sys
p=pathlib.Path(__file__).resolve().parent
for argv in ([sys.executable,str(p/'run.py'),'pilots'],):
    subprocess.run(argv,check=True)
for kind in ('visibility','tier1-selective','gpu-selective'):
    run=p/'pilots'/('1-uncacheable-'+kind)
    subprocess.run([sys.executable,str(p/'work.py'),str(run)],check=True)
    if kind=='visibility':continue
    for name in ('learning.py','learning_roles.py','candidates.py','candidate_opportunities.py','remote_pages.py'):
        subprocess.run([sys.executable,str(p/name),str(run)],check=True)
for name in ('candidate_policy.py','native_costs.py'):
    subprocess.run([sys.executable,str(p/name)],check=True)
subprocess.run([sys.executable,str(p/'score.py'),'pilots'],check=True)
import json
for kind in ('tier1','gpu'):
    case='1-uncacheable-'+kind+'-selective'
    classified=json.loads((p/'candidates'/(case+'.json')).read_text())
    scored=json.loads((p/'pilots-analysis'/(case+'-summary.json')).read_text())
    for a,b in [('unique','unique_accuracy'),('instances','instance_accuracy')]:
        assert all(classified[a][k]==scored[b][k]for k in ('numerator','denominator')),'candidate population mismatch'
subprocess.run([sys.executable,str(p/'final_gate.py')],check=True)
