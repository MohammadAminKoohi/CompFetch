#!/usr/bin/env python3
"""Offline lower-bound diagnostic ONLY, using sealed P10K/P10L evidence.
No counters, reports or decisions are generated or supplied to a simulator.
"""
import collections,gzip,hashlib,json
from pathlib import Path
OUT=Path(__file__).resolve().parent;ROOT=OUT.parents[2]
def load(p):return json.loads(p.read_text())
def rows(p):
 with gzip.open(p,'rt') as f:
  for s in f:yield json.loads(s)
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
receipts=load(ROOT/'results/libra/p10l/stride-and-counter-provenance.json')['all_36_selected_and_source_counter_receipts']
answer=[];inputs={}
for run in sorted({x['run'] for x in receipts}):
 base=ROOT/'results/libra/p10k/evaluation'/run;detail=ROOT/'results/libra/p10l/runs'/run/'monitor-evidence.json'
 paths=[base/'requests.jsonl.gz',base/'config.json',base/'run.json',detail]
 for p in paths:inputs[str(p.relative_to(ROOT))]=sha(p)
 cfg,r=load(paths[1]),load(paths[2]);evidence=load(detail)
 req={x['ID']:x for x in rows(paths[0])};logical=[]
 for x in req.values():
  if x['ReplayedAs']:continue
  assert x['Completions']==1
  root=x
  while root['Replaces']:root=req[root['Replaces']]
  logical.append(dict(x,original_start_ns=root['StartNS'],OriginalID=root['ID']))
 initial={x['Page']['VAddr']//4096:x for x in cfg['initial_mappings']}
 for receipt in [x for x in receipts if x['run']==run]:
  hit=[x for x in evidence if x['used']['cause']['id']==receipt['report_ID'] and x['used']['token']['generation']==receipt['generation']]
  assert len(hit)==1
  h=hit[0];begin=h['binding_cause']['sim_time_s']*1e9;end=h['used']['cause']['sim_time_s']*1e9
  vpn,g=receipt['monitored_VPN'],receipt['GPU'];native=initial[vpn]
  assert native['Binding']['Allocation']==receipt['birth'] and native['Binding']['Version']==receipt['mapping'] and native['Page']['DeviceID']==g
  # Reject rather than invent a lifetime if the selected monitor page changed.
  assert not [x for x in r['migration_history'] if x['Token']['VAddr']//4096==vpn and x['Times']['admitted']*1e9<end]
  q=[x for x in logical if x['Path']=='vector' and x['GPU']==g and x['Owner']==g and x['OwnerAtCompletion']==g and x['VA']//4096==vpn and x['original_start_ns']>begin+1e-5 and x['EndNS']<end-1e-5]
  bycu=collections.Counter(x['CU'] for x in q);name=f"GPU[{g}].SA[{receipt['CU']//4}].CU[{receipt['CU']%4}]"
  other=[x for x in q if x['CU']!=name]
  answer.append(dict(receipt,registration_ns=begin,report_ns=end,current_CU_native_lower_bound=bycu[name],other_CU_native_lower_bound=len(other),GPU_page_native_lower_bound=len(q),GPU_lower_bound_saturated_8bit=min(255,len(q)//4*4),by_CU=dict(bycu),representative_other_CU_original_roots=[dict(ID=x['OriginalID'],CU=x['CU'],start_ns=x['original_start_ns'],complete_ns=x['EndNS']) for x in other[:4]]))
summary=collections.Counter((x['role'],x['PPC_count'],x['GPU_lower_bound_saturated_8bit']) for x in answer)
result=dict(classification='offline lower-bound population diagnostic, not a hardware report or online PPC estimate',unit='successful native local coalesced vector roots wholly inside the current monitor registration/report interval, stable native birth/mapping/owner; excludes boundary ties and pre-registration arrivals',limitation='paper lookup granularity, GPU register subscription/fanout and IRQ batching are not implemented; do not insert these diagnostic totals into MMAT or PPC',receipts=answer,groups=[dict(role=k[0],supported_PPC_estimate=k[1],diagnostic_GPU_lower_bound_saturated_8bit=k[2],receipts=v) for k,v in sorted(summary.items())],inputs=inputs)
(OUT/'counter-population-diagnostic.json').write_text(json.dumps(result,indent=2,sort_keys=True)+'\n')
print(json.dumps(result['groups'],indent=2))
