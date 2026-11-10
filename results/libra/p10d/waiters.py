#!/usr/bin/env python3
"""Exhaustive read-only review of the sealed P10C representative waiters."""
import json,collections,hashlib
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p10d';D=R/'results/libra/p10c/larger-evaluation/512-1-count-combined'
r=json.loads((D/'run.json').read_text());cfg=json.loads((D/'config.json').read_text());initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']};actions={x['decision_id']:x for x in r['operation_uses']};rows=[]
for page in r['ppc_page_state']:
 for w in page['Waiting'] or []:
  matches=[(h,d) for h in r['handoffs'] for d in h['ppc']['Entries'] if d['Request']==w]
  assert len(matches)==1
  h,d=matches[0];assert d['Reason']=='pending_action' and not w['Invalidated'] and page['Pending'] is None
  a=actions[d['RelatedPending']];native=initial[(w['Page']['PID'],w['Page']['VPN'])]
  assert a['kind']=='map' and a['native_binding']==native['Binding'] and a['confirmed_ns']<=r['total_end_to_end_ns']
  same=w['Event']['gpu_id']==a['requester'];mapped=str(w['Event']['gpu_id']) in page['Mappings'] and page['Mappings'][str(w['Event']['gpu_id'])]==page['Revision']
  rows.append(dict(request=w,original_prediction_sha256=hashlib.sha256(json.dumps(h['prediction'],sort_keys=True).encode()).hexdigest(),blocked_by=d['RelatedPending'],native_request_id=a['native_request_id'],confirmed_ns=a['confirmed_ns'],original_birth=native['Binding'],same_requester_as_blocker=same,mapping_already_confirmed_at_end=mapped,classification='valid but stranded: native blocker completed; no Resume or explicit retirement'))
assert len(rows)==r['ppc']['Waiting']==106
out=dict(source=str(D.relative_to(R)),total=len(rows),all_blockers_completed=True,stale_or_invalidated=0,native_pending=0,same_requester=sum(x['same_requester_as_blocker'] for x in rows),already_logically_mapped=sum(x['mapping_already_confirmed_at_end'] for x in rows),requests=rows)
(O/'historical-106-waiters.json').write_text(json.dumps(out,indent=2)+'\n');print({k:v for k,v in out.items() if k!='requests'})
