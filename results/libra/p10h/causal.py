#!/usr/bin/env python3
"""Exhaustive offline candidate populations and real observation timestamps."""
import bisect
import json
from collections import Counter,defaultdict
from run import OUT,load,write,base

def main():
    path=OUT/'pilots/1-early'; r=load(path/'run.json'); cfg=load(path/'config.json')
    initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in cfg['initial_mappings']}
    demands=defaultdict(list); roots={}; l2={}; faults={}; counts=Counter()
    for e in rows(path/'trace.jsonl.gz'):
      typ=e['event_type']; counts[typ]+=1
      if typ=='demand_access' and e['access_path']!='instruction':
        key=e['process_id'],e['vpn'],e['gpu_id']; demands[key].append(e)
        roots[e['root_request_id']]=e
      if typ=='tlb_miss' and e['source_tlb_level']=='L2': l2[e['root_request_id']]=e
      if typ=='visibility_fault': faults[e['event_id']]=e
    unique={}; candidates=[]; trigger_examples=[]
    for h in r['handoffs']:
      p=h['prediction']; trigger=faults[p['event_id']]; root=roots[trigger['root_request_id']]
      miss=l2.get(trigger['root_request_id']); ds=h['ppc']['Entries']
      trigger_examples.append(dict(event_id=p['event_id'],request_id=p['request_id'],root_id=trigger['root_request_id'],gpu=p['gpu_id'],cu=p['sm_id'],vpn=p['vpn'],
        demand_ns=root['sim_time_s']*1e9,L2_learning_miss_ns=miss['sim_time_s']*1e9 if miss else None,
        trigger_ns=p['sim_time_s']*1e9,decision_times_ns=[d['Cause']['sim_time_s']*1e9 for d in ds],
        estimate_cause=p['initiating'].get('estimate_evidence'),stride_predictions=p['stride_predictions']))
      for c in p['candidates']:
        key=p['process_id'],c['vpn'],p['gpu_id']; allocation=initial.get(key[:2]); full=(*key,allocation['Binding']['Allocation'] if allocation else None)
        xs=demands[key]; later=[x for x in xs if x['event_id']>p['event_id']]
        if later: reason='later_same_requester_use'
        elif allocation is None: reason='outside_registered_allocation'
        elif not xs:
          others=[g for g in range(1,5) if demands[(*key[:2],g)]]
          reason='used_only_by_other_GPU' if others else 'allocated_but_never_GPU_data_demanded'
        else: reason='requester_use_only_before_prediction'
        row=dict(pid=key[0],vpn=key[1],requester=key[2],birth=full[-1],prediction_event=p['event_id'],prediction_request=p['request_id'],
          cu=p['sm_id'],way=p['way'],time_ns=p['sim_time_s']*1e9,estimated_accesses=c['estimated_accesses'],
          reason=reason,later_data_demands=len(later),first_later_event=later[0]['event_id'] if later else None,
          before_first_requester_demand=bool(later) and xs[0]['event_id']>p['event_id'],
          initial_owner=allocation['Page']['DeviceID'] if allocation else None,strides=p['stride_predictions'])
        candidates.append(row)
        if full not in unique or reason=='later_same_requester_use': unique[full]=row
    pipeline=Counter(); zero_delivery=Counter(); examples=[]
    for e in rows(path/'pipeline.jsonl.gz'):
      pipeline[e['kind']]+=1
      if e['kind']=='handoff':
        p=e['data']['prediction']; assert p['sim_time_s']==e['cause']['sim_time_s']
        for d in e['data']['ppc']['Entries']:
          assert d['Cause']['sim_time_s']==p['sim_time_s']; zero_delivery['synchronous_prediction_to_PPC']+=1
      if e['kind']=='samples':
        # Every report is a callback on its causal completion timestamp. The
        # hardware interrupt/ring-buffer/CPU-processing delay is not modeled.
        for s in e['data'] or []:
          examples.append(e)
          if len(examples)>3: examples.pop()
    # Per-kernel actual issuing CUs, not an invented compute-utilization counter.
    qs=base.logical(path); ks=r['metrics']['Kernels']; starts=[k['BeginNS'] for k in ks]
    units=defaultdict(set)
    for q in qs:
      if q['Path']=='vector':
        i=bisect.bisect_right(starts,q['OriginalStartNS'])-1
        assert ks[i]['GPU']==q['GPU']
        units[i].add(q['CU'])
    result=dict(candidate_instances=len(candidates),unique_candidates=len(unique),
      instance_categories=dict(Counter(x['reason'] for x in candidates)),unique_categories=dict(Counter(x['reason'] for x in unique.values())),
      true_unique_before_first_demand=sum(x['before_first_requester_demand'] for x in unique.values()),
      conventional_recall='undefined: no paper candidate horizon and eligible non-predicted universe; coverage is separately measured against visibility remote lifetimes',
      candidate_ledger=candidates,trigger_ledger=trigger_examples,trace_counts=dict(counts),pipeline_counts=dict(pipeline),
      synchronous_delivery=dict(zero_delivery),sample_examples=examples,per_kernel_vector_issuing_CU_counts=dict(Counter(map(len,units.values()))))
    write(OUT/'candidate-and-control-audit.json',result)

def rows(path):
    import gzip
    with gzip.open(path,'rt') as f:
      for line in f: yield json.loads(line)

if __name__=='__main__': main()
