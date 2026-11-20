#!/usr/bin/env python3
"""Bounded representative causal evidence; never feeds online execution."""
from collections import Counter,defaultdict
from run import OUT,load,write
from analyze import rows

def main():
 p=OUT/'pilots/1-ordered-global';r=load(p/'run.json');hs=r['handoffs'];sources=Counter((h['prediction']['gpu_id'],h['prediction']['sm_id']) for h in hs)
 selected=[]
 for gpu in (2,4):
  cus=sorted(cu for (g,cu) in sources if g==gpu)
  for cu in (cus[:2]+cus[-2:]):selected.append((gpu,cu))
 statuses=defaultdict(Counter);monitors=defaultdict(list);estimates=defaultdict(list)
 for e in rows(p/'pipeline.jsonl.gz'):
  k=e['kind'];d=e['data']
  if k=='local_counter_lookup_completion':statuses[d['Lookup']['gpu_id']][d['Status']]+=1
  if k=='monitor' and (d['gpu_id'],d['sm_id']) in selected:monitors[d['gpu_id'],d['sm_id']].append(e)
  if k=='local_owner_estimate' and (d['Source']['gpu_id'],d['Source']['sm_id']) in selected:estimates[d['Source']['gpu_id'],d['Source']['sm_id']].append(e)
 roots={};faults={}
 for e in rows(p/'trace.jsonl.gz'):
  if e['event_type']=='demand_access' and e['access_path']=='vector':roots[e['root_request_id']]=e
  if e['event_type']=='visibility_fault':faults[e['event_id']]=e
 entries=[]
 for h in hs:
  prediction=h['prediction'];key=prediction['gpu_id'],prediction['sm_id']
  if key not in selected:continue
  event=prediction['event_id'];fault=faults[event];original=roots[fault['root_request_id']]
  before=[x for x in estimates[key] if x['cause']['event_id']<event]
  after=[x for x in estimates[key] if x['cause']['event_id']>event]
  entries.append(dict(prediction=prediction,decisions=h['ppc']['Entries'],original_demand=original,
   local_estimates_before=len(before),latest_prior_estimate=before[-1] if before else None,
   first_later_estimate=after[0] if after else None,
   monitor_creation_before=[x for x in monitors[key] if x['cause']['event_id']<=event]))
 write(OUT/'causal-estimates.json',dict(predicting_CUs=[dict(gpu=g,cu=cu,predictions=n) for (g,cu),n in sorted(sources.items())],
  counter_statuses_by_GPU=statuses,representative_requests=entries,
  all_evaluations=sum(len(h['ppc']['Entries']) for h in hs),all_unknown_requester=sum(d['UsedRequesterEstimate'] is None for h in hs for d in h['ppc']['Entries']),
  note='Counts stay per original source CU and MMAT way. Later estimates are retrospective explanations only; none is imported into an online decision.'))
if __name__=='__main__':main()
