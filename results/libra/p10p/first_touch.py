"""Measure genuine input-page first-touch spread, not allocated footprint alone."""
import bisect,collections,gzip,json,pathlib,statistics
O=pathlib.Path(__file__).resolve().parent;old=O.parent/'p10o/evaluation';out=[]
for rep in range(1,6):
 p=old/f'{rep}-uncacheable-visibility';r=json.loads((p/'run.json').read_text());c=json.loads((p/'config.json').read_text());ks=r['metrics']['Kernels'];bygpu=collections.defaultdict(list)
 for k in ks:bygpu[k['GPU']].append(k)
 for v in bygpu.values():v.sort(key=lambda k:k['BeginNS'])
 inputs={x['Page']['VAddr']//4096:x for x in c['initial_mappings']if x['Page']['Unified']};pages={}
 with gzip.open(p/'requests.jsonl.gz','rt')as f:
  for line in f:
   q=json.loads(line);vpn=q['VA']//4096
   if q['Path']!='vector'or q['Write']or vpn not in inputs or q['GPU']==inputs[vpn]['Page']['DeviceID']:continue
   assert q['Completions']==1 and not q['ReplayedAs']and not q['Replaces']
   k=next(k for k in bygpu[q['GPU']]if k['BeginNS']<=q['StartNS']<=q['EndNS']<=k['EndNS']);key=q['GPU'],k['ID'],vpn
   z=pages.setdefault(key,dict(GPU=q['GPU'],kernel=k,VPN=vpn,birth=inputs[vpn]['Binding']['Allocation'],owner=inputs[vpn]['Page']['DeviceID'],first=q['StartNS'],last=q['StartNS'],roots=0,CUs=set()))
   z['first']=min(z['first'],q['StartNS']);z['last']=max(z['last'],q['StartNS']);z['roots']+=1;z['CUs'].add(q['CU'])
 groups=collections.defaultdict(list)
 for z in pages.values():z['CUs']=sorted(z['CUs']);groups[z['kernel']['ID']].append(z)
 assert len(pages)==512 and len(groups)==8 and sum(x['roots']for x in pages.values())==647048
 summary=[]
 for id,a in groups.items():
  lo=min(x['first']for x in a);hi=max(x['first']for x in a);last=max(x['last']for x in a);k=a[0]['kernel']
  assert len(a)==64
  summary.append(dict(GPU=a[0]['GPU'],kernel=k,pages=len(a),first_input_demand_ns=lo,last_new_page_first_demand_ns=hi,new_page_first_touch_spread_ns=hi-lo,last_input_root_ns=last,first_touch_to_last_reuse_ns=last-lo,first_input_after_kernel_command_ns=lo-k['BeginNS'],all_page_first_touches_after_kernel_command_ns=hi-k['BeginNS'],issuing_CUs=len(set(c for z in a for c in z['CUs']))))
 out.append(dict(case=p.name,kernels=summary,pages=list(pages.values())))
 print(p.name,'first-touch spreads',[round(x['new_page_first_touch_spread_ns'])for x in summary],flush=True)
(O/'original-input-first-touch.json').write_text(json.dumps(out,indent=2)+'\n')
