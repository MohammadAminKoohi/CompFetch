#!/usr/bin/env python3
"""Reuse P8S scorer; preserve per-GPU kernel and repeated-address identities."""
import bisect,importlib.util,inspect,statistics,sys
from collections import Counter,defaultdict
from run import OUT,ROOT,load,write,check_seal,b
spec=importlib.util.spec_from_file_location('p10h_scoring',OUT.parent/'p10h/analyze.py');a=importlib.util.module_from_spec(spec);spec.loader.exec_module(a);g=a.g

def pairs(q,ks):
 ids=defaultdict(list)
 for i,k in enumerate(ks):ids[k['GPU']].append(i)
 starts={gpu:[ks[i]['BeginNS'] for i in v] for gpu,v in ids.items()};count=Counter();out={}
 for x in q:
  if x['Path']!='vector':continue
  i=ids[x['GPU']][bisect.bisect_right(starts[x['GPU']],x['OriginalStartNS'])-1]
  assert ks[i]['BeginNS']<=x['OriginalStartNS']<=x['EndNS']<=ks[i]['EndNS']
  key=i,x['GPU'],x['VA'],x['Bytes'],x['Write'];j=count[key];count[key]+=1;out[(*key,j)]=x
 return out
g.old.vector_pairs=pairs

def canonical_load(path):
 r=load(path)
 if path.name=='run.json':
  # Independent GPUs start their second branch in different wall-clock order.
  # Match useful work by (GPU, per-GPU launch ordinal), keeping every original
  # ID and timestamp. The scorer's launch index addresses this canonical view.
  counts=Counter();ks=[]
  for k in r['metrics']['Kernels']:
   j=counts[k['GPU']];counts[k['GPU']]+=1;ks.append((j,k['GPU'],k))
  r['metrics']['Kernels']=[k for _,_,k in sorted(ks,key=lambda x:x[:2])]
 return r
g.load=canonical_load
# The inherited positive-control scorer assumed every completed move has a
# destination demand. Preserve UNUSED speculative moves in accuracy/native
# accounting; only a nonexistent first-demand latency pair is inapplicable.
source=inspect.getsource(g.score)
old="        first=x['first_destination_demand']\n        k=key_by_id[first['OriginalID']]"
new="        first=x['first_destination_demand']\n        if first is None: continue\n        k=key_by_id[first['OriginalID']]"
assert source.count(old)==1
assert source.count("x['prediction']['initiating']['estimated_accesses'] is not None")==1
service_breakdowns={}
def reconcile_services(path,r,terminal,new):
 # DemandVisibility increments ProactiveServices at exactly two policy-action
 # entry points: standalone map admission and post-copy requester visibility
 # for requester!=selected destination. The latter is part of a migration,
 # not an independent speculative PTE action.
 coordinated=[]
 for id,a in terminal.items():
  q=a['Request']
  if a['Stage']!='confirmed' or q['Kind']!='migrate' or q['Requester']==q['Destination']:continue
  rsp=a['Response'];v=rsp['Visibility'];page=rsp['Page'];epoch=rsp['Epoch']
  assert rsp['Failure']=='' and rsp['RespondTo']==q['ID'] and rsp['DecisionID']==id
  assert page['DeviceID']==q['Destination'] and rsp['Binding']==dict(Allocation=q['Expected']['Allocation'],Version=q['Expected']['Version']+1)
  assert (v['PID'],v['VAddr'],v['Owner'],v['PAddr'],v['Allocation'],v['Mapping'])==(q['PID'],q['VAddr'],q['Destination'],page['PAddr'],q['Expected']['Allocation'],q['Expected']['Version']+1)
  assert epoch['Stage']=='complete' and epoch['Token']['RequestID']==q['ID'] and epoch['Token']['DestinationGPU']==q['Destination']
  coordinated.append(dict(decision_id=id,requester=q['Requester'],destination=q['Destination'],native_request=q['ID'],visibility=v,finish_ns=epoch['Times']['complete']*1e9,response_ns=rsp['SendTime']*1e9))
 residual=r.get('proactive_services',0)-len(new)
 assert 0<=residual<=len(coordinated),(path,residual,coordinated)
 service_breakdowns[str(path)]=dict(total_started=r.get('proactive_services',0),standalone_map_started=len(new),coordinated_requester_service_started=residual,coordinated_migrations=coordinated,identity_limit='post-copy Admit is timed and its committed grant is recorded; per-service ID is not separately emitted for this migration child. Counter callsites establish the exact aggregate partition.')
 return True
g.reconcile_services=reconcile_services

def pte_used_in_grant_lifetime(u,action,demands,ops):
 q=action['Request'];token=action['Response']['Visibility']
 assert token and token['Allocation']==q['Expected']['Allocation'] and token['Mapping']==q['Expected']['Version']
 cuts=[op for op in ops.values() if (op['token']['PID'],op['token']['VAddr'])==(q['PID'],q['VAddr']) and op['token']['Mapping']==token['Mapping']]
 assert len(cuts)<=1
 # No repeated ownership chain is silently scored with owner equality alone.
 # Each old-generation operation accepted before closure must retire before
 # copy, and later successful retries use the new mapping. Preserve both
 # original demand identity and actual observed completion owner.
 stop=cuts[0]['times_ns']['admitted'] if cuts else float('inf')
 finish=cuts[0]['times_ns']['copy_started'] if cuts else float('inf')
 return any(x['EndNS']>u['native_complete_ns'] and x['OriginalStartNS']<stop and x['EndNS']<finish and x['OwnerAtCompletion']==token['Owner'] for x in demands[q['PID'],q['VAddr']//4096,q['Requester']])
g.pte_used_in_grant_lifetime=pte_used_in_grant_lifetime

source=source.replace(old,new).replace("x['prediction']['initiating']['estimated_accesses'] is not None","x['prediction']['initiating'] is not None and x['prediction']['initiating']['estimated_accesses'] is not None")
# A policy action can also resolve its initiating demand after a mapping
# generation changes. Such genuinely new PTE services are reactive, not
# speculative prefetches. Keep them in native totals, outside PTE accuracy.
needle_pte="                pte['new']+=1; assert u['speculative']"
assert source.count(needle_pte)==1
source=source.replace(needle_pte,"                pte['new_total']+=1\n                if not u['speculative']:\n                    pte['new_initiating']+=1\n                    continue\n                pte['new']+=1")
needle_use="any(x['EndNS']>u['native_complete_ns'] for x in demands[(*key,u['requester'])])"
assert source.count(needle_use)==1
source=source.replace(needle_use,"pte_used_in_grant_lifetime(u,a,demands,ops)")
assert source.count("assert len(new)==r.get('proactive_services',0)")==1
source=source.replace("assert len(new)==r.get('proactive_services',0)","assert reconcile_services(path,r,terminal,new)")
exec(compile(source,'<P10J P8S lifetime/service adapter>','exec'),g.__dict__)


def main(stage):
 check_seal();c=OUT/stage;assert load(c/'PASS.json')['matched'];dest=OUT/(stage+'-analysis');dest.mkdir(exist_ok=True);ss=[]
 for cmd in load(c/'commands.json'):
  p=c/cmd['name'];r=canonical_load(p/'run.json');s,d=g.score(p,c/f"{cmd['repetition']}-visibility")
  s.update(proactive_service_breakdown=service_breakdowns[str(p)],name=cmd['name'],repetition=cmd['repetition'],case=cmd['case'],profile=a.profile(p,r),stages=a.stage_stats(d))
  ss.append(s)
  if stage=='pilots' or cmd['repetition']==1:write(dest/(cmd['name']+'.json'),d)
  print(cmd['name'],s['complete_ns'],s['predictions'],s['known_requester_decisions'],s['completed_migrations'],s['data_accuracy'],flush=True)
 write(dest/'measurements.json',ss)
 times={}
 for case in ('stock','visibility','global','early'):
  raw=[s['complete_ns'] for s in ss if s['case']==case];times[case]=dict(raw_ns=raw,min=min(raw),median=statistics.median(raw),max=max(raw))
 for case in times:
  for base in ('stock','visibility','global'):times[case]['minus_'+base+'_ns']=[x-y for x,y in zip(times[case]['raw_ns'],times[base]['raw_ns'])]
 write(dest/'timings.json',times)
if __name__=='__main__':main(sys.argv[1])
