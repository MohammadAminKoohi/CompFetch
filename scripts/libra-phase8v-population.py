#!/usr/bin/env python3
"""Offline lookup-population audit only; never supplies online count evidence."""
import argparse,gzip,json
from collections import Counter,defaultdict
from pathlib import Path

def audit(directory):
 cfg=json.load(open(directory/'config.json'));run=json.load(open(directory/'run.json'))
 assert run['correct'] and not run.get('migration_history'), 'stationary causal population audit only'
 initial={(p['Page']['PID'],p['Page']['VAddr']//4096):p for p in cfg['initial_mappings']}
 lookups=defaultdict(list);complete={}
 with gzip.open(directory/'trace.jsonl.gz','rt') as f:
  for line in f:
   r=json.loads(line)
   if r['access_path']!='vector':continue
   if r['source_tlb_level']=='L1' and r['event_type'] in ['tlb_hit','tlb_miss','tlb_merge']:lookups[r['root_request_id']].append(r)
   if r['event_type']=='demand_complete':assert r['root_request_id'] not in complete;complete[r['root_request_id']]=r
 eligible=Counter();bygpu=defaultdict(Counter);shared=Counter();unproven=Counter()
 for root,rs in lookups.items():
  assert len(rs)==1, 'one accepted L1 lookup classification per original root required'
  r=rs[0];c=complete.get(root);p=initial.get((r['process_id'],r['vpn']))
  if c is None:unproven['no_completion']+=1;continue
  assert all(r[k]==c[k] for k in ['gpu_id','sm_id','process_id','vpn','root_request_id','access_path','is_write']) and r['event_id']<c['event_id']
  if not p or r.get('mapping_identity')!=c.get('mapping_identity') or r.get('mapping_identity')!=p['Binding']:unproven['lifetime']+=1;continue
  if p['Page']['DeviceID']!=r['gpu_id']:unproven['remote']+=1;continue
  if c.get('translation_failure') is not None:unproven['failed']+=1;continue
  eligible[r['event_type']]+=1;bygpu[r['gpu_id']][r['event_type']]+=1
  if r['gpu_id']==1 and r['is_write'] and p['Page']['Unified']:shared[r['event_type']]+=1
 populations=lambda x:dict(hits=x['tlb_hit'],hits_and_misses=x['tlb_hit']+x['tlb_miss'],hits_misses_and_merges=sum(x.values()))
 return dict(classification='offline analytical populations; no estimator update',directory=str(directory),unit='distinct coalesced CU demand root with one accepted L1 lookup and successful stationary local completion',eligible_by_class=eligible,populations=populations(eligible),by_gpu={g:dict(classes=x,populations=populations(x)) for g,x in bygpu.items()},excluded=unproven,shared_producer_classes=shared,shared_producer_eligible=sum(shared.values()),completed_vector_roots=len(complete))
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('directory',type=Path);p.add_argument('--out',type=Path,required=True);a=p.parse_args();r=audit(a.directory);a.out.parent.mkdir(parents=True,exist_ok=True);a.out.write_text(json.dumps(r,indent=2,sort_keys=True)+'\n');print(json.dumps(r,sort_keys=True))
