"""Recover learning identity from original monitor+learning receipts, never policy input.
The only reconstruction is recorded previous-VPN + recorded full signed delta.
It is independently checked against every real L2-TLB vector miss in full pilots.
"""
import bisect,collections,gzip,json,pathlib
O=pathlib.Path(__file__).resolve().parent;old=O.parent/'p10o'
def rows(p):
 with gzip.open(p,'rt')as f:
  for l in f:yield json.loads(l)
def src(t):return t['process_id'],t['gpu_id'],t['sm_id']
def tk(t):return(*src(t),t['way'],t['monitor_vpn'],t['generation'],t.get('allocation_generation',0),t.get('mapping_version',0))
def reconstruct(p):
 mon={};last={};learn={};by=collections.defaultdict(list);bind={}
 for a in rows(p/'pipeline.jsonl.gz'):
  kind=a['kind'];d=a['data'];seq=a['cause']['event_id']
  if kind=='monitor':mon[seq]=d
  elif kind=='local_counter_bind':bind[tk(d)]=a['cause']
  elif kind=='learn':
   if d['duplicate']:continue
   t=mon[seq];key=(*src(t),d['way']);assert d['way']==t['way']
   vpn=t['monitor_vpn']if d['allocated']else last[key]+d['stride'];last[key]=vpn
   assert 0<vpn<2**36
   rec=dict(source=src(t),way=d['way'],actual_learning_VPN_from_recorded_stride=vpn,original_cause=a['cause'],native_request_id=a['cause']['id'].split(':')[2],learning=d,monitor_at_learning=t)
   learn[seq]=rec;by[key].append((seq,rec))
 return learn,by,bind
validated=[]
for mode in('tier1','gpu'):
 p=old/'pilots'/f'1-uncacheable-{mode}-selective';learn,_,_=reconstruct(p);n=0
 for x in rows(p/'trace.jsonl.gz'):
  if x['event_type']!='tlb_miss'or x['source_tlb_level']!='L2'or x['access_path']!='vector':continue
  r=learn[x['event_id']];assert r['source']==src(x)and r['actual_learning_VPN_from_recorded_stride']==x['vpn']and r['native_request_id']==x['request_id'];n+=1
 assert n==len(learn);validated.append(dict(case=p.name,all_real_L2_vector_learning_receipts=n,all_source_VPN_request_matches=True))
ops=json.loads((O/'migration-timelines.json').read_text());out=[]
for case in sorted({x['case']for x in ops}):
 p=old/'evaluation'/case;learn,by,bind=reconstruct(p);issued={a['Decision']['ID']:a for a in rows(p/'actions.jsonl.gz')if a['Stage']=='issued'}
 for op in [x for x in ops if x['case']==case and x['role']=='speculative']:
  a=issued[op['decision_id']];pred=a['Handoff']['prediction'];key=(*src(pred),pred['way']);hist=by[key];idx=bisect.bisect_right([z[0]for z in hist],pred['event_id'])-1;assert idx>=0
  latest=hist[idx][1];rp=a['RequesterEvidence'];source=(a['Decision'].get('used_source_evidence')or{}).get('Monitor')
  assert rp and rp['cause']['sim_time_s']<=pred['sim_time_s']
  out.append(dict(case=case,decision_id=op['decision_id'],native_request_id=op['native_request_id'],original_prediction=pred,latest_same_CU_way_learning=latest,requester_estimate=op['selected_requester_estimate'],requester_report=rp,requester_native_registration=bind.get(tk(rp['token'])),owner_report=source,owner_native_registration=bind.get(tk(source['token']))if source else None,prediction_to_latest_learning_ns=round((pred['sim_time_s']-latest['original_cause']['sim_time_s'])*1e9),first_destination_demand_ns=op['first_destination_demand_ns'],native_issue_ns=op['issue_ns'],native_finish_ns=op['finish_ns']))
assert len(out)==291 and sum('gpu-selective'in x['case']for x in out)==129
(O/'speculative-learning-and-estimate-chain.json').write_text(json.dumps(dict(method='Original source monitor and recorded full signed stride arithmetic; independently exact-matched to native full-pilot L2 misses. No new prediction or estimate generated.',native_validation=validated,actions=out),indent=2)+'\n');print('validated original pilot L2 identities and joined all',len(out),'original speculative actions',flush=True)
