#!/usr/bin/env python3
"""Recorded stride and completed-counter provenance; no prediction generation."""
import bisect,collections,json,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;K=ROOT/'results/libra/p10k';sys.path.insert(0,str(K));import run as old
load=old.load;write=old.write;rows=old.rows
counts=collections.Counter();examples=[];counter_receipts=[];correct=collections.Counter();local=collections.Counter()
for rep in range(1,6):
 name=f'{rep}-selective';p=K/'evaluation'/name;r=load(p/'run.json');folder=OUT/'runs'/name;ls=load(folder/'learning.json');cs=load(folder/'candidates.json');ctxs={x['prediction']['event_id']:x for x in load(folder/'prediction-contexts.json')};units=collections.defaultdict(list)
 for e in rows(p/'pipeline.jsonl.gz'):
  if e['kind']=='local_counter_lookup_completion':
   d=e['data'];local[d['Status']]+=1
   if d['Status']=='admitted':units[d['Monitor']['generation']].append(e['cause']['event_id'])
 for c in cs:
  if c['classification']=='future_same_requester':
   b=c['instances'][0]['binding'];correct[str((b['unified'],b['owner']==c['lifetime'][3],c['first_requester_demand']['Write']))]+=1
  for i in c['instances']:
   ctx=ctxs[i['event']];p0=ctx['prediction'];prior=[e for e in ls if e['cause']['event_id'] in ctx['learning_events']];assert all(e['way']==0 for e in prior)
   if ctx['last_learning']['learning'].get('skipped'):counts['candidate_instances_after_skipped_latest_learning']+=1
   for s in i['stride_paths']:
    counts['stride_'+str(s['stride'])]+=1
    support=[e for e in prior if e['learning']['tracked'] and e['learning']['stride']==s['stride']];assert support
    before=min(k['EndNS'] for k in r['metrics']['Kernels'] if k['GPU']==p0['gpu_id'])
    if support[-1]['cause']['sim_time_s']*1e9<=before:counts['candidate_stride_paths_last_learned_in_frontend']+=1
   if rep==1 and i['event']==min(ctxs) and len(examples)<4:examples.append(dict(candidate=c['lifetime'],instance=i,context=ctx,recorded_learning=prior))
 for move in load(folder/'speculative-data.json'):
  table=move['PPC_reports_at_decision'];d=move['decision']
  for role,g in [('source',d['From']),('selected_destination',d['To'])]:
   value=table[str(g)];proof=value['monitor'];t=proof['token'];accepted=bisect.bisect_right(units[t['generation']],proof['cause']['event_id']);expected=min(255,(accepted//4)*4)
   assert expected==value['value'],(name,d['ID'],role,accepted,expected,value)
   counter_receipts.append(dict(run=name,decision=d['ID'],role=role,GPU=g,CU=value['CU'],monitored_VPN=t['monitor_vpn'],generation=t['generation'],birth=t['allocation_generation'],mapping=t['mapping_version'],report_event=proof['cause']['event_id'],report_ID=proof['cause']['id'],actual_completed_qualifying_units=accepted,threshold=4,MMAT_count=expected,PPC_count=value['value'],candidate_VPN=d['Request']['Page']['VPN'],report_kind=value['kind']))
write(OUT/'stride-and-counter-provenance.json',dict(candidate_stride_path_counts=dict(counts),future_correct_candidate_types=dict(correct),all_local_completion_dispositions=dict(local),all_36_selected_and_source_counter_receipts=counter_receipts,representative_first_prediction_examples=examples,limits='Recorded learning support is not an alternate predictor. The exact six-bit skip behavior and 512-page way rule are inherited assumptions; no widened stride or count retuning. Zero hardware fault/IRQ events invented.'))
print('All 36 source/destination counts match actual same-CU/generation completed units and threshold four')
