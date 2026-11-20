import json,pathlib
O=pathlib.Path(__file__).resolve().parent;out=[]
for revision,base in [('before-selective-launch',O/'development/before-selective-launch'),('after-selective-launch-before-endpoint',O/'development/before-endpoint-admission'),('final',O)]:
 for case in('uncacheable-tier1-selective','uncacheable-gpu-selective'):
  p=base/'pilots'/('1-'+case);r=json.loads((p/'run.json').read_text());by={};gaps=[]
  for k in r['metrics']['Kernels']:by.setdefault(k['GPU'],[]).append(k)
  for g,ks in by.items():
   ks.sort(key=lambda k:k['BeginNS'])
   for ordinal,(a,b)in enumerate(zip(ks,ks[1:]),1):
    active=[dict(epoch=h['Token']['Epoch'],token=h['Token'],begin_ns=h['Times']['admitted']*1e9,end_ns=h['Times']['complete']*1e9)for h in r['migration_history']if h['Times']['admitted']*1e9<=a['EndNS']<=h['Times']['complete']*1e9]
    gaps.append(dict(GPU=g,ordinal=ordinal,previous_kernel=a['ID'],next_kernel=b['ID'],previous_driver_completion_ns=a['EndNS'],next_driver_launch_ns=b['BeginNS'],gap_ns=b['BeginNS']-a['EndNS'],active_migrations_at_previous_completion=active))
  seal=json.loads((base/'freeze.json').read_text())['binary_sha256']
  out.append(dict(revision=revision,binary_sha256=seal,case=case,complete_ns=r['total_end_to_end_ns'],gaps=gaps,definition='driver launch-send to completion-receive boundaries; NOT CU busy utilization; separate single diagnostic pilots, not matched before/after performance cohorts'))
(O/'launch-admission-comparison.json').write_text(json.dumps(out,indent=2)+'\n')
for x in out:print(x['revision'],x['case'],[(z['GPU'],z['gap_ns'])for z in x['gaps']if z['active_migrations_at_previous_completion']])
