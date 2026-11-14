#!/usr/bin/env python3
"""Read-only physical RDMA page/representative-root audit, never online input."""
import collections
from run import OUT,load,write,rows,logical,check_seal
import score
check_seal();paths={'visibility':OUT/'control/bank-visibility-trace',**{m:OUT/'pilots'/('1-'+m) for m in ('global','early','selective')}}
results={};by_root={};samples={}
for mode,p in paths.items():
 r,c=load(p/'run.json'),load(p/'config.json');assert r['correct'] and r['complete']
 q=logical(p);canon=score.j.pairs(q,score.j.canonical_load(p/'run.json')['metrics']['Kernels']);lookup={}
 for key,x in canon.items():
  lookup[x['ID']]=key;lookup[x['OriginalID']]=key
 # Global replay changes attempt IDs. Join every attempt through the recorded
 # Replaces ancestry rather than losing an accepted earlier physical parent.
 # This is offline attribution only; no historical event is changed.
 parents={x['ID']:x['Replaces'] for x in rows(p/'requests.jsonl.gz')}
 for attempt in parents:
  root=attempt;seen=set()
  while parents[root]:
   assert root not in seen;seen.add(root);root=parents[root]
  if root in lookup:lookup[attempt]=lookup[root]
 per_page=collections.Counter();root_counts=collections.Counter();unknown=collections.Counter();examples=[];physical=collections.Counter();last=0
 for e in rows(p/'trace.jsonl.gz'):
  assert e['event_id']==last+1;last=e['event_id']
  if e['event_type']!='remote_access':continue
  assert e['classification']=='demand_rdma_transaction_representative' and e['physical_address'] is not None
  key=(e['process_id'],e['gpu_id'],e['vpn'],bool(e['is_write']));per_page[key]+=1;physical[(e['gpu_id'],e['physical_address']//4096,bool(e['is_write']))]+=1
  k=lookup.get(e['root_request_id'])
  if k is None:unknown[e['access_path']]+=1;continue
  root_counts[k]+=1
  if len(examples)<16:examples.append(dict(original_logical_key=k,native_event=e))
 assert last==r['trace']['recorded']
 by_root[mode]=root_counts;samples[mode]=examples
 moved={(x['Token']['PID'],x['Token']['VAddr']//4096) for x in r.get('migration_history') or []}
 results[mode]=dict(actual_all_path_RDMA=r['metrics']['RemoteRequests'],recorded_representative_RDMA=sum(per_page.values()),recorded_vector_root_transactions=sum(root_counts.values()),unmatched_representative_roots_by_path=dict(unknown),page_counts=[dict(PID=k[0],GPU=k[1],VPN=k[2],write=k[3],transactions=v,migrated_page=(k[0],k[2]) in moved) for k,v in sorted(per_page.items())],physical_page_counts=[dict(GPU=k[0],physical_page=k[1],write=k[2],transactions=v) for k,v in sorted(physical.items())],representative_identity_examples=examples)
base=by_root['visibility'];deltas={}
for mode in ('global','early','selective'):
 keys=set(base)|set(by_root[mode]);more=[(k,by_root[mode][k]-base[k]) for k in keys if by_root[mode][k]>base[k]];less=[(k,base[k]-by_root[mode][k]) for k in keys if by_root[mode][k]<base[k]]
 deltas[mode]=dict(additional_representative_transactions=sum(v for _,v in more),fewer_representative_transactions=sum(v for _,v in less),additional_root_examples=[dict(original_logical_key=k,delta=v) for k,v in sorted(more)[:20]],classification='matched original useful vector operation and page; representative parent of coalesced physical service, not every merged lane; protocol changes can also change mapping and scheduling')
write(OUT/'RDMA-page-and-root-attribution.json',dict(by_mode=results,matched_vector_root_deltas=deltas,causal_limit='Real aggregate deltas include target-page invalidation, placement, retries, ordinary eviction and policy feedback. The separate identical-action B test proves forced collateral refetch. No claim attributes every additional RDMA transaction solely to whole-cache reset.'))
print('native page/physical-address/original-root attribution completed')
