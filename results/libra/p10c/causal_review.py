#!/usr/bin/env python3
"""Read-only causal monitoring review; never drives the online experiment."""
import collections,gzip,json
from pathlib import Path
O=Path(__file__).resolve().parent
out=[]
for w,phase in [(256,'evaluation'),(512,'larger-evaluation')]:
 d=O/phase/f'{w}-1-count-combined'
 if not (d/'run.json').exists():continue
 r=json.loads((d/'run.json').read_text());cus={};kindcounts=collections.Counter()
 def cu(g,c,p):
  k=(g,c,p)
  return cus.setdefault(k,dict(gpu=g,cu=c,pid=p,events=collections.Counter(),first={}))
 with gzip.open(d/'pipeline.jsonl.gz','rt') as f:
  for line in f:
   x=json.loads(line);kind=x['kind'];kindcounts[kind]+=1;a=x['data'];cause=x['cause'];source=None;detail=None
   if kind in ['monitor','local_counter_bind']:source=(a['gpu_id'],a['sm_id'],a['process_id']);detail=a
   elif kind=='local_counter_lookup_completion':
    c=a['Completion'];source=(c['gpu_id'],c['sm_id'],c['process_id']);detail=dict(status=a['Status'],request_id=c['request_id'],root_request_id=c['root_request_id'],vpn=c['vpn'],mapping_identity=c['mapping_identity'],lookup_event=a['Lookup']['event_id'],lookup_kind=a['Lookup']['event_type'],monitor=a['Monitor'])
   elif kind=='observation':
    i=a['Input'];s=i['Origin'];source=(s['gpu_id'],s['sm_id'],s['process_id']);assert i['Owner']==source[0],'remote count borrowed';detail=dict(input=i,result=a['Result'])
   elif kind=='local_owner_estimate':
    s=a['Source'];source=(s['gpu_id'],s['sm_id'],s['process_id']);detail=a
   elif kind=='handoff':
    p=a['prediction'];source=(p['gpu_id'],p['sm_id'],p['process_id']);detail=dict(request_id=p['request_id'],vpn=p['vpn'],way=p['way'],initiating=p['initiating'],candidates=p['candidates'],ppc_reasons=collections.Counter(z['Reason'] for z in a['ppc']['Entries']))
   if source is None:continue
   c=cu(*source);c['events'][kind]+=1
   c['first'].setdefault(kind,dict(cause=cause,data=detail))
 predicting=[c for c in cus.values() if c['events']['handoff']]
 known=[c for c in cus.values() if c['events']['local_owner_estimate']]
 out.append(dict(width=w,predicting_CUs=[(c['gpu'],c['cu'],c['pid']) for c in predicting],local_estimate_CUs=[(c['gpu'],c['cu'],c['pid']) for c in known],monitored_CUs=sum(c['events']['monitor']>0 for c in cus.values()),counter=r['modeled_counter'],kind_counts=kindcounts,representatives=[c for c in cus.values() if c['cu'] in [0,1,4]],all_CU_counts=[{k:v for k,v in c.items() if k!='first'} for c in cus.values()],all_defer_reasons=collections.Counter(z['Reason'] for h in r['handoffs'] for z in h['ppc']['Entries'])))
(O/'causal-review.json').write_text(json.dumps(out,indent=2)+'\n')
for x in out:print('width',x['width'],'predicting',x['predicting_CUs'],'count evidence',x['local_estimate_CUs'],'reasons',x['all_defer_reasons'])
