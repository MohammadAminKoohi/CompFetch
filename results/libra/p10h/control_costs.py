#!/usr/bin/env python3
"""Correlate original driver messages; unions are not summed parallel stalls."""
from collections import Counter,defaultdict
import statistics
from run import OUT,load,write
from causal import rows
import importlib.util
spec=importlib.util.spec_from_file_location('p10h_attribution',OUT/'analyze.py')
a=importlib.util.module_from_spec(spec); spec.loader.exec_module(a)
g,bounds=a.g,a.bounds

def inspect(name):
    path=OUT/'pilots'/name; r=load(path/'run.json'); pending={}; joined=defaultdict(list)
    for e in rows(path/'causal.jsonl.gz'):
      if e['Scope']!='driver_gpu':continue
      typ=e['Type'].rsplit('.',1)[-1]
      if e['Direction']=='send' and typ in ('FlushReq','MemCopyD2HReq','MemCopyH2DReq'):
        assert e['ID'] not in pending; pending[e['ID']]=e
      elif e['Direction']=='retrieve' and e['RespondTo'] in pending:
        q=pending.pop(e['RespondTo']); assert q['Src']==e['Dst'] and q['Dst']==e['Src']
        joined[q['Type'].rsplit('.',1)[-1]].append((q['sim_time_s']*1e9,e['sim_time_s']*1e9,q['GPU'],q['ID'],e['ID']))
    assert not pending
    kernels=[(k['BeginNS'],k['EndNS']) for k in r['metrics']['Kernels']]
    result={}
    for kind,records in joined.items():
      spans=[(a,b) for a,b,*_ in records]
      result[kind]=dict(count=len(records),latency_ns=bounds([b-a for a,b in spans]),
        interval_union_ns=g.old.previous.duration(spans),overlap_kernel_union_ns=g.old.previous.overlap(spans,kernels),
        sample=[dict(begin_ns=a,end_ns=b,gpu=gpu,request_id=q,response_id=s) for a,b,gpu,q,s in records[:8]])
    for value in result.values(): value['latency_ns'].pop('raw',None)
    # Launch matched only within original per-GPU order, independent of the
    # order in which concurrent kernels on OTHER GPUs are admitted.
    if 'round' in name:
      assert all(x['overlap_kernel_union_ns'] < .01 for x in result.values()), 'ordinary flush/DMA overlaps a kernel'
    return result

def main():
    write(OUT/'driver-control-costs.json',{n:inspect(n) for n in ['1-stock','1-global','1-visibility','1-early','1-round-visibility','1-round-early','1-link4-visibility','1-link4-early']})

if __name__=='__main__': main()
