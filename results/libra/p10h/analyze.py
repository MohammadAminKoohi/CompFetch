#!/usr/bin/env python3
"""Read-only P8S scoring and accepted-boundary performance attribution."""
import bisect
import importlib.util
import statistics
import sys
from collections import Counter,defaultdict
from pathlib import Path
from run import OUT,ROOT,load,write,check_seal

spec=importlib.util.spec_from_file_location('p10g_score',OUT.parent/'p10g/evaluate.py')
g=importlib.util.module_from_spec(spec); spec.loader.exec_module(g)

def runtime(r):
    ks=r['metrics']['Kernels']; begin=min(x['BeginNS'] for x in ks); end=max(x['EndNS'] for x in ks)
    union=g.old.previous.duration([(k['BeginNS'],k['EndNS']) for k in ks])
    return dict(before_first_kernel_ns=begin,kernel_union_ns=union,
      gaps_between_kernels_ns=end-begin-union,final_output_tail_ns=r['workload_end_ns']-end)

def vector_pairs(q,ks):
    indices=defaultdict(list)
    for i,k in enumerate(ks): indices[k['GPU']].append(i)
    starts={gpu:[ks[i]['BeginNS'] for i in ids] for gpu,ids in indices.items()}
    for ids in indices.values(): assert all(ks[a]['EndNS']<=ks[b]['BeginNS'] for a,b in zip(ids,ids[1:]))
    result={}
    for x in q:
      if x['Path']!='vector': continue
      local=bisect.bisect_right(starts[x['GPU']],x['OriginalStartNS'])-1
      assert local>=0
      i=indices[x['GPU']][local]
      assert x['EndNS']<=ks[i]['EndNS'] and x['OriginalStartNS']>=ks[i]['BeginNS']
      key=i,x['GPU'],x['VA'],x['Bytes'],x['Write']; assert key not in result
      result[key]=x
    return result

# Existing scorer assumptions are explicit: concurrent kernels are joined by
# their original GPU, never by whichever unrelated launch started most recently.
g.old.vector_pairs=vector_pairs
g.old.previous.runtime=runtime

def bounds(v):
    return dict(min=min(v),median=statistics.median(v),max=max(v),raw=v) if v else None

def profile(path,r):
    q=g.logical(path); ks=r['metrics']['Kernels']
    per_gpu=defaultdict(set); latency=defaultdict(list)
    for x in q:
      if x['Path']=='vector': per_gpu[x['GPU']].add(x.get('CU','unrecorded'))
      latency[x['Path']+'_'+('local' if x['GPU']==x['OwnerAtCompletion'] else 'remote')].append(x['EndNS']-x['OriginalStartNS'])
    events=[]
    for k in ks: events.extend([(k['BeginNS'],1),(k['EndNS'],-1)])
    active=maximum=0; concurrency=Counter(); last=0
    for t,delta in sorted(events):
      concurrency[active]+=t-last; active+=delta; maximum=max(maximum,active); last=t
    concurrency[0]+=r['total_end_to_end_ns']-last
    mem=load(path/'memory-profile.json'); categories={}
    for kind in ('DRAM','RDMA'):
      values=[s for port,s in mem.items() if ('.RDMA.' in port)==(kind=='RDMA')]
      hist=Counter()
      for s in values: hist.update({int(k):v for k,v in s['LatencyHistogram'].items()})
      n=sum(hist.values()); cum=0; p95=None
      for k,v in sorted(hist.items()):
        cum+=v
        if cum>=n*.95: p95=k; break
      categories[kind]=dict(completed=n,read_bytes=sum(s['ReadBytes'] for s in values),write_bytes=sum(s['WriteBytes'] for s in values),
        mean_ns=sum(s['SumNS'] for s in values)/n if n else None,p95_floor_ns=p95,max_ns=max(s['MaxNS'] for s in values),
        max_per_port_outstanding=max(s['MaxOutstanding'] for s in values),
        mean_sum_outstanding=sum(s['OutstandingAreaNS'] for s in values)/r['total_end_to_end_ns'])
    return dict(runtime=runtime(r),kernel_service_sum_ns=sum(k['EndNS']-k['BeginNS'] for k in ks),
      max_concurrent_kernels=maximum,time_at_concurrency_ns=dict(concurrency),
      vector_active_CUs={gpu:sorted(v) for gpu,v in per_gpu.items()},
      CU_memory_latency={key:dict(count=len(v),min=min(v),median=statistics.median(v),max=max(v),mean=statistics.mean(v),p95=sorted(v)[int(.95*(len(v)-1))]) for key,v in latency.items()},accepted_boundary_service=categories)

def stage_stats(detail):
    samples=defaultdict(list)
    for row in detail['completed_migrations']:
      n=row['native']; t=n['times_ns']
      for k,grp in n['control'].items(): samples[k].append(grp['last_ack_ns']-grp['first_send_ns'])
      for key,a,b in [('admission_to_reserve','admitted','reserved'),('reserve_to_copy','reserved','copy_started'),
                      ('copy_to_complete','copy_complete','complete'),('commit_to_release','committed','source_released'),
                      ('epoch','admitted','complete')]: samples[key].append(t[b]-t[a])
      samples['dirty_cache_flush'].append(n['dirty_cache_flush_ns'])
      if row['prediction_lead_ns'] is not None: samples[row['role']+'_prediction_lead'].append(row['prediction_lead_ns'])
      if row['completion_lead_ns'] is not None: samples[row['role']+'_completion_lead'].append(row['completion_lead_ns'])
    return {k:bounds(v) for k,v in samples.items()}

def main(stage):
    check_seal(); cohort=OUT/stage; assert load(cohort/'PASS.json')['matched']
    dest=OUT/(stage+'-analysis'); dest.mkdir(exist_ok=True); summaries=[]
    for cmd in load(cohort/'commands.json'):
      name,c=cmd['name'],cmd['case']; rep=cmd['repetition']
      base='round-visibility' if c['rounds'] else 'link4-visibility' if c['link'] else 'visibility'
      visibility=cohort/f'{rep}-{base}'
      s,d=g.score(cohort/name,visibility)
      r=load(cohort/name/'run.json'); s.update(name=name,case=c['name'],repetition=rep,profile=profile(cohort/name,r),stages=stage_stats(d))
      summaries.append(s)
      if stage=='pilots' or rep==1: write(dest/(name+'.json'),d)
      print(name,s['complete_ns'],s['completed_migrations'],s['data_accuracy'],flush=True)
    write(dest/'measurements.json',summaries)
    grouped={case:bounds([s['complete_ns'] for s in summaries if s['case']==case]) for case in sorted({s['case'] for s in summaries})}
    paired={}
    for a,b in [('early','visibility'),('round-early','round-visibility'),('round-early','early'),('round-visibility','visibility'),('link4-early','early'),('link4-visibility','visibility')]:
      ra={s['repetition']:s['complete_ns'] for s in summaries if s['case']==a}; rb={s['repetition']:s['complete_ns'] for s in summaries if s['case']==b}
      both=sorted(ra.keys()&rb.keys())
      if both: paired[a+' minus '+b]=bounds([ra[i]-rb[i] for i in both])
    write(dest/'timings.json',dict(by_case=grouped,paired=paired))

if __name__=='__main__': main(sys.argv[1])
