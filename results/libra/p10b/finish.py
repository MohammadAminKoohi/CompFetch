#!/usr/bin/env python3
"""Sequential accepted cohort; stop immediately on incomplete evidence."""
import json,subprocess,time
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10b'
reg=json.loads((O/'regressions/commands.json').read_text());assert len(reg)==19 and all(x['exit_code']==x['expected_exit'] for x in reg)
steps=[('capacity-regressions',['python3',str(O/'capacity-regressions.py')]),('pilots',['python3',str(O/'run.py'),'pilots']),('evaluation',['python3',str(O/'run.py'),'evaluation']),('larger-pilot',['python3',str(O/'run.py'),'larger-pilot']),('larger-evaluation',['python3',str(O/'run.py'),'larger-evaluation']),('analysis',['python3',str(O/'analyze.py')]),('workloads',['python3',str(O/'workloads.py')])]
records=[]
for name,cmd in steps:
 start=time.monotonic()
 with (O/(name+'-progress.log')).open('w') as f:p=subprocess.run(cmd,cwd=R,stdout=f,stderr=subprocess.STDOUT)
 records.append(dict(name=name,argv=cmd,cwd=str(R),exit_code=p.returncode,wall_seconds=time.monotonic()-start));(O/'final-stages.json').write_text(json.dumps(records,indent=2)+'\n')
 print(name,p.returncode,flush=True)
 if p.returncode:raise SystemExit(name+' incomplete; do not count as result')
