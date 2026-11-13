#!/usr/bin/env python3
"""Explain the few later unknowns; preserve original versus current PPC input."""
import gzip,json
from run import OUT,load,write
out=[]
for name in ('3-early','5-early'):
 p=OUT/'evaluation'/name;r=load(p/'run.json');hs=r['handoffs'];ds=[d for h in hs for d in h['ppc']['Entries']];mons=[];local=[]
 with gzip.open(p/'pipeline.jsonl.gz','rt') as f:
  for line in f:
   e=json.loads(line)
   if e['kind']=='native_resume':ds+=e['data']['Decisions']
   if e['kind']=='monitor':mons.append(e)
   if e['kind']=='local_counter_lookup_completion':local.append(e)
 for d in ds:
  if d['UsedRequesterEstimate'] is not None:continue
  ev=d['Request']['Event'];page=d['Request']['Page'];t=d['Cause']['event_id'];src=(ev['gpu_id'],ev['sm_id'],ev['process_id'])
  candidates=[x for h in hs for x in h['ppc']['Entries'] if x['Request']['Event']['gpu_id']==ev['gpu_id'] and x['Request']['Page']==page and x['Cause']['event_id']<=t]
  latest=max(candidates,key=lambda x:x['Cause']['event_id'])
  v=latest['Request']['Event'];s=(v['gpu_id'],v['sm_id'],v['process_id']);et=v['event_id']
  past=[x for x in local if (x['data']['Lookup']['gpu_id'],x['data']['Lookup']['sm_id'],x['data']['Lookup']['process_id'])==s and x['cause']['event_id']<et]
  before=[x for x in mons if (x['data']['gpu_id'],x['data']['sm_id'],x['data']['process_id'])==s and x['cause']['event_id']<et]
  print(name,src,s,'latest',latest['Request']['Reported'],'prior',len(past),'statuses',dict(__import__('collections').Counter(x['data']['Status'] for x in past)),flush=True)
  assert latest['Request']['Reported'] is None and past and all(x['data']['Status']=='no_monitor_at_lookup' for x in past)
  out.append(dict(run=name,decision=d,latest_original_GPU_page_request=latest,earlier_local_dispositions=len(past),first_local_disposition=past[0],latest_monitor=before[-1] if before else None,classification='new representative CU lacked a monitor during real local frontend work; unknown MMP request replaced latest per-GPU PPC count; Resume uses current table, not stale Request.Reported'))
assert len(out)==9
write(OUT/'bank-unknown-decisions.json',out)
print('PASS9: completed local frontend requests had explicit unmonitored dispositions; no retroactive monitor or stale count restoration')
