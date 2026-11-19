"""Read-only P8S joins. No diagnostic value is supplied to online policy."""
import collections,csv,gzip,json,pathlib,statistics,sys
O=pathlib.Path(__file__).resolve().parent;OLD=O.parent/'p10o'
def load(p):return json.loads(p.read_text())
def rows(p):
 with gzip.open(p,'rt') as f:
  for l in f:yield json.loads(l)
def ns(s):return round(s*1e9)
def dist(v):
 if not v:return None
 v=sorted(v);return dict(n=len(v),min=v[0],p50=statistics.median(v),p90=v[min(len(v)-1,int(.9*len(v)))],max=v[-1],sum=sum(v))
stage=sys.argv[1] if len(sys.argv)>1 else None
assert stage in (None,'pilots','evaluation')
if stage: OLD=O
allops=[];cases=[]
for mode in (('serial','pipelined') if stage else ('gpu','tier1')):
 for rep in range(1,2 if stage=='pilots' else 6):
  p=OLD/(stage or 'evaluation')/(f'{rep}-uncacheable-gpu-{mode}' if stage else f'{rep}-uncacheable-{mode}-selective');r=load(p/'run.json');acts=list(rows(p/'actions.jsonl.gz'));issued={};done={};queued={}
  for a in acts:
   d=a.get('Decision')or{};k=d.get('ID')
   if a['Stage']=='queued':queued[k]=a
   if a['Stage']=='issued':issued[k]=a
   if a['Stage']in('confirmed','rejected'):done[k]=a
  spans=sorted((ns(a['TimeS']),ns(done[k]['TimeS']),k,a['Request']['Kind']) for k,a in issued.items())
  if not stage or mode=='serial':assert all(x[1]<=y[0]for x,y in zip(spans,spans[1:]))
  demands={};targets={(u['destination'],u['vpn']) for u in r['operation_uses']if u['kind']=='migrate'}
  selected={q['ID']:q for q in rows(p/'requests.jsonl.gz') if q['Path']!='instruction' and(q['GPU'],q['VA']//4096)in targets}
  for q in selected.values():
   if q['ReplayedAs']:assert q['Completions']==0;continue
   assert q['Completions']==1
   root=q;seen=set()
   while root['Replaces']:
    assert root['ID']not in seen;seen.add(root['ID']);root=selected[root['Replaces']]
   key=q['GPU'],q['VA']//4096;z=demands.setdefault(key,[]);z.append((round(root['StartNS']),round(q['EndNS']),root['ID']))
  del selected
  epochs={h['Token']['RequestID']:h for h in r['migration_history']}
  per=[]
  for u in r['operation_uses']:
   if u['kind']!='migrate':continue
   id=u['decision_id'];a=issued[id];d=a['Decision'];pred=a['Handoff']['prediction'];ts=u['stages_ns'];h=epochs[u['native_request_id']];t={k:ns(v)for k,v in h['Times'].items()};pn=ns(pred['sim_time_s']);first=round(u['destination_first_data_demand_ns']);ds=sorted(demands.get((u['destination'],u['vpn']),[]));assert (ds and ds[0][0]==first) or (not ds and first<0),(u,ds[:1])
   qn=ns(queued[id]['TimeS']);inn=ns(a['TimeS']);end=t['complete'];over=collections.Counter();pre=[];occupied=[]
   for lo,hi,k,kind in spans:
    dt=max(0,min(hi,inn)-max(lo,qn))
    if dt:over[kind]+=dt;pre.append(dict(id=k,kind=kind,overlap_ns=dt));occupied.append((max(lo,qn),min(hi,inn)))
   busy=0;front=qn
   for lo,hi in sorted(occupied):busy+=max(0,hi-max(front,lo));front=max(front,hi)
   cl='E_no_destination_demand'if first<0 else'A_prediction_after_first_demand'if first<=pn else'B_demand_before_queue_admission'if first<=qn else'B_demand_during_executor_queue'if first<=inn else'C_native_service_exhausts_lead'if first<=end else'D_timely_completion'
   rec=dict(case=p.name,mode=mode,rep=rep,role='speculative'if u['speculative']else'initiating',classification=cl,pid=u['pid'],birth=u['native_binding']['Allocation'],version=u['native_binding']['Version'],vpn=u['vpn'],requester=u['requester'],destination=u['destination'],CU=pred['sm_id'],event_id=u['event_id'],prediction_request_id=u['prediction_request_id'],decision_id=id,native_request_id=u['native_request_id'],epoch=h['Token']['Epoch'],prediction_ns=pn,decision_ns=ns(d['Cause']['sim_time_s']),queue_ns=qn,issue_ns=inn,admitted_ns=t['admitted'],isolation_ns=t['isolated'],copy_begin_ns=t['copy_started'],copy_end_ns=t['copy_complete'],finish_ns=end,confirmed_ns=u['confirmed_ns'],first_destination_demand_ns=first,last_destination_demand_ns=ds[-1][0] if ds else None,last_destination_completion_ns=max((x[1]for x in ds),default=None),prediction_lead_ns=first-pn,predicted_after_first_demand=first<pn,predicted_at_first_demand=first==pn,no_destination_root_after_prediction=not any(x[0]>pn for x in ds),destination_new_roots_after_prediction=sum(x[0]>pn for x in ds),destination_new_roots_after_issue=sum(x[0]>inn for x in ds),queue_wait_ns=inn-qn,queue_map_service_ns=over['map'],queue_migration_service_ns=over['migrate'],queue_service_union_ns=busy,queue_service_axes_overlap=bool(stage and mode=='pipelined'),unattributed_queue_gap_ns=inn-qn-busy,precopy_service_ns=t['copy_started']-t['admitted'],copy_service_ns=t['copy_complete']-t['copy_started'],commit_release_service_ns=end-t['copy_complete'],destination_post_complete_uses=u['destination_later_logical_data_demands'],first_demand_id=ds[0][2] if ds else None,last_demand_id=ds[-1][2] if ds else None,selected_requester_estimate=d.get('UsedRequesterEstimate'),owner_proof=d.get('used_source_evidence'),queue_blockers=pre)
   assert rec['unattributed_queue_gap_ns']>=0;allops.append(rec);per.append(rec)
  # Full queue population, including unhelpful speculative mappings, uses original native identities.
  qwait=[ns(a['TimeS'])-ns(queued[k]['TimeS'])for k,a in issued.items()]
  cases.append(dict(case=p.name,time_ns=r['total_end_to_end_ns'],last_kernel_ns=max(k['EndNS']for k in r['metrics']['Kernels']),queue_wait_ns=dist(qwait),mappings_issued=sum(x['Request']['Kind']=='map'for x in issued.values()),migration_wait_ns=dist([x['queue_wait_ns']for x in per]),speculative_classes=dict(collections.Counter(x['classification']for x in per if x['role']=='speculative')),eventually_used=sum(x['destination_post_complete_uses']>0 for x in per if x['role']=='speculative')))
  print(p.name,cases[-1]['speculative_classes'],flush=True)
(O/((stage+'-' if stage else '')+'migration-timelines.json')).write_text(json.dumps(allops,indent=2)+'\n');(O/((stage+'-' if stage else '')+'timing-cases.json')).write_text(json.dumps(cases,indent=2)+'\n')
summary={}
for mode in(('serial','pipelined') if stage else ('gpu','tier1')):
 a=[x for x in allops if x['mode']==mode and x['role']=='speculative'];summary[mode]=dict(count=len(a),classes=dict(collections.Counter(x['classification']for x in a)),eventually_used=sum(x['destination_post_complete_uses']>0 for x in a),secondary_overlapping=dict(no_destination_root_after_prediction=sum(x['no_destination_root_after_prediction'] for x in a),predicted_at_first_demand=sum(x['predicted_at_first_demand'] for x in a),eventual_use_by_primary_class=dict(collections.Counter(x['classification'] for x in a if x['destination_post_complete_uses']>0))),distributions={key:dist([x[key]for x in a])for key in('prediction_lead_ns','queue_wait_ns','queue_map_service_ns','queue_migration_service_ns','precopy_service_ns','copy_service_ns','commit_release_service_ns')})
(O/((stage+'-' if stage else '')+'timing-summary.json')).write_text(json.dumps(summary,indent=2)+'\n');print(json.dumps(summary,indent=2))
