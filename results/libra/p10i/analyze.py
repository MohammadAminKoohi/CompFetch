#!/usr/bin/env python3
"""P8S populations, real native events, matched DMA/runtime overhead."""
import bisect,gzip,hashlib,importlib.util,json,statistics,sys
from collections import Counter,defaultdict
from run import OUT,ROOT,load,write,check_seal,b
spec=importlib.util.spec_from_file_location('prior_analysis',OUT.parent/'p10h/analyze.py')
a=importlib.util.module_from_spec(spec);spec.loader.exec_module(a)
g=a.g

def rows(p):
 with gzip.open(p,'rt') as f:
  for line in f:yield json.loads(line)

def pairs(q,ks):
 # Reuse the original per-GPU kernel join. Reused inputs generate multiple
 # genuine same-address requests in a16-tap kernel: preserve occurrence order.
 ids=defaultdict(list)
 for i,k in enumerate(ks):ids[k['GPU']].append(i)
 starts={gpu:[ks[i]['BeginNS'] for i in v] for gpu,v in ids.items()};count=Counter();out={}
 for x in q:
  if x['Path']!='vector':continue
  i=ids[x['GPU']][bisect.bisect_right(starts[x['GPU']],x['OriginalStartNS'])-1]
  assert ks[i]['BeginNS']<=x['OriginalStartNS']<=x['EndNS']<=ks[i]['EndNS']
  key=i,x['GPU'],x['VA'],x['Bytes'],x['Write'];j=count[key];count[key]+=1
  out[(*key,j)]=x
 return out
g.old.vector_pairs=pairs

def controls(p,r):
 pending={};spans=defaultdict(list);samples=defaultdict(list);k=[(x['BeginNS'],x['EndNS']) for x in r['metrics']['Kernels']]
 for e in rows(p/'causal.jsonl.gz'):
  if e['Scope']!='driver_gpu':continue
  kind=e['Type'].rsplit('.',1)[-1]
  if e['Direction']=='send' and kind in ('FlushReq','MemCopyD2HReq','MemCopyH2DReq'):pending[e['ID']]=e
  elif e['Direction']=='retrieve' and e['RespondTo'] in pending:
   q=pending.pop(e['RespondTo']);assert (q['Src'],q['Dst'])==(e['Dst'],e['Src'])
   label=q['Type'].rsplit('.',1)[-1];spans[label].append((q['sim_time_s']*1e9,e['sim_time_s']*1e9))
   if len(samples[label])<3:samples[label].append(dict(request=q['ID'],response=e['ID'],source=q['Src'],destination=q['Dst']))
 assert not pending
 return {label:dict(count=len(v),union_ns=g.old.previous.duration(v),kernel_overlap_ns=g.old.previous.overlap(v,k),latency=a.bounds([y-x for x,y in v]),identity_examples=samples[label]) for label,v in spans.items()}

def memory(p,r):
 q=b.logical(p);cu=defaultdict(set);data=defaultdict(Counter);rw=Counter();pages=defaultdict(Counter)
 for x in q:
  if x['Path']=='vector':cu[x['GPU']].add(x['CU'])
  if x['Path']!='instruction':
   owner=x['OwnerAtCompletion'];data[x['GPU']]['local' if owner==x['GPU'] else 'remote']+=1
   rw['write' if x['Write'] else 'read']+=1;pages[x['VA']//4096][x['GPU']]+=1
 return dict(issuing_CUs={gpu:sorted(c) for gpu,c in cu.items()},CU_count={gpu:len(c) for gpu,c in cu.items()},read_write=dict(rw),per_GPU=data,shared_page_requests=[dict(vpn=v,GPUs=dict(c)) for v,c in pages.items() if len(c)>1])

def main(stage):
 check_seal();cohort=OUT/stage;cmds=load(cohort/'commands.json');dest=OUT/(stage+'-analysis');dest.mkdir(exist_ok=True);ss=[]
 for c in cmds:
  p=cohort/c['name'];case=c['case'];r=load(p/'run.json')
  baseline=cohort/f"{c['repetition']}-{'ordered' if case['ordered'] else 'legacy'}-visibility"
  s,d=g.score(p,baseline)
  s.update(name=c['name'],case=case['name'],repetition=c['repetition'],dma=r['dma_ordering_stats'],runtime=a.runtime(r),driver=controls(p,r),workload=memory(p,r),stages=a.stage_stats(d))
  for v in s['driver'].values():v['latency'].pop('raw',None)
  ss.append(s)
  if stage!='evaluation' or c['repetition']==1:write(dest/(c['name']+'.json'),d)
  print(c['name'],s['complete_ns'],s['completed_migrations'],s['data_accuracy'],flush=True)
 write(dest/'measurements.json',ss)
 groups={case:a.bounds([s['complete_ns'] for s in ss if s['case']==case]) for case in sorted({s['case'] for s in ss})};paired={}
 for mode in ('stock','visibility','global','early'):
  for x,y in [(f'ordered-{mode}',f'legacy-{mode}')]:
   ra={s['repetition']:s['complete_ns'] for s in ss if s['case']==x};rb={s['repetition']:s['complete_ns'] for s in ss if s['case']==y}
   if ra.keys()==rb.keys() and ra:paired[x+' minus '+y]=a.bounds([ra[i]-rb[i] for i in sorted(ra)])
 for prefix in ('legacy','ordered'):
  for x,y in [(f'{prefix}-global',f'{prefix}-visibility'),(f'{prefix}-early',f'{prefix}-visibility'),(f'{prefix}-early',f'{prefix}-global')]:
   ra={s['repetition']:s['complete_ns'] for s in ss if s['case']==x};rb={s['repetition']:s['complete_ns'] for s in ss if s['case']==y}
   if ra.keys()==rb.keys() and ra:paired[x+' minus '+y]=a.bounds([ra[i]-rb[i] for i in sorted(ra)])
 write(dest/'timings.json',dict(by_case=groups,paired=paired))
if __name__=='__main__':main(sys.argv[1])
