"""Independent native costs with explicit endpoints; never policy calibration."""
import collections,json,pathlib,re,statistics,sys
O=pathlib.Path(__file__).resolve().parent
D=pathlib.Path(sys.argv[1])if len(sys.argv)>1 else O/'native-cost-final'
OUT=pathlib.Path(sys.argv[2])if len(sys.argv)>2 else O

def load(p):return json.loads(p.read_text())
def dist(v):
 a=sorted(v)
 return dict(n=len(a),min=a[0],median=statistics.median(a),mean=statistics.mean(a),p90=a[min(len(a)-1,int(len(a)*.9))],max=a[-1])
rows=[];routes=[]
for p in sorted(D.glob('TestP10PIndependentNativeServiceCosts_*.json')):
 a=load(p);assert a['Status']=='PASS'and not a['Failures'];owner=int(p.stem.rsplit('-',1)[1]);profile=a['Metrics']['remote_uncacheable']
 for q in a['Metrics']['independent_service_samples']:
  r=dict(source_file=p.name,owner=owner,requester=q['GPU'],remote=q['GPU']!=owner,no_retention=profile,mode=q['Mode'],offset=q['Offset'],original_request_id=q['RequestID'],begin_ns=q['BeginNS'],end_ns=q['EndNS'],actual_CU_latency_ns=round(q['EndNS']-q['BeginNS'],6),counted_remote_transactions=q['RemoteTransactions']);rows.append(r)
 for gpu in range(1,5):
  v=[x['actual_CU_latency_ns']for x in rows if x['source_file']==p.name and x['requester']==gpu and x['mode']=='warm-translation-distinct-line'];assert len(v)==8
  routes.append(dict(owner=owner,requester=gpu,no_retention=profile,**dist(v)))
assert len(routes)==32
summary={}
for profile in (False,True):
 name='no-retention'if profile else'R9-caching';summary[name]={}
 for mode in sorted({x['mode']for x in rows}):
  summary[name][mode]={}
  for remote in(False,True):
   v=[x['actual_CU_latency_ns']for x in rows if x['no_retention']==profile and x['mode']==mode and x['remote']==remote]
   if v:summary[name][mode]['remote'if remote else'local']=dist(v)
 for owner in range(1,5):
  v=[x for x in rows if x['no_retention']==profile and x['owner']==owner and x['mode']=='warm-translation-distinct-line']
  assert all(x['counted_remote_transactions']==int(x['remote'])for x in v)
result=dict(route_distributions=routes,profiles=summary,samples=rows,semantics='Admission at real CU client through exact logical memory response; cold translation, cache hits, unloaded distinct lines and loaded requests are separate. Loaded rows coexist and must not be added as serial savings. No application weighting, calibrated policy or target-fitted cost change.')
(OUT/'independent-service-summary.json').write_text(json.dumps(result,indent=2)+'\n')
copies=[]
for p in sorted(D.glob('TestP10KNativePageSelectiveMovement_*.json')):
 a=load(p);assert a['Status']=='PASS'and not a['Failures'];events=a['Events']
 def events_at(ty,action,port):return [e for e in events if e['Type'].endswith('.'+ty)and e['Action']==action and e['Port']==port]
 req=events_at('PageMigrationReqToDriver','send','MMU.MigrationPort');rsp=events_at('PageMigrationRspFromDriver','retrieve','MMU.MigrationPort')
 cmd=events_at('PageMigrationReqToCP','send','Driver.ToGPUs');ack=events_at('PageMigrationRspToDriver','retrieve','Driver.ToGPUs')
 driver_rsp=events_at('PageMigrationRspFromDriver','send','Driver.ToMMU')
 assert len(req)==len(rsp)==len(cmd)==len(ack)==len(driver_rsp)==3
 for i,(q,r,c,e,d)in enumerate(zip(req,rsp,cmd,ack,driver_rsp)):
  assert q['NS']<c['NS']<e['NS']<d['NS']<r['NS']
  copies.append(dict(source_file=p.name,dirty='dirty' in p.stem,move=i,source_gpu=[1,2,3][i],destination_gpu=[2,3,1][i],native_request=q['ID'],copy_command=c['ID'],copy_complete_response=e['ID'],driver_response=d['ID'],MMU_send_ns=q['NS'],copy_command_ns=c['NS'],complete_copy_ack_ns=e['NS'],MMU_return_ns=r['NS'],MMU_control_roundtrip_ns=r['NS']-q['NS'],pre_copy_control_ns=c['NS']-q['NS'],actual_CP_copy_roundtrip_ns=e['NS']-c['NS'],retire_release_and_return_ns=r['NS']-e['NS'],unrelated_CU_completions_strictly_inside_copy=a['Metrics'][f'copy_{i}_unrelated_completions']))
(OUT/'independent-copy-costs.json').write_text(json.dumps(dict(copies=copies,definitions='Control boundary excludes earlier native admission/reservation. CP copy command to real complete-copy ACK includes CP transport plus original PMC read/write/ACK. Do not substitute the copy-only duration for total migration cost.',distributions={k:dist([x[k]for x in copies])for k in('MMU_control_roundtrip_ns','pre_copy_control_ns','actual_CP_copy_roundtrip_ns','retire_release_and_return_ns')}),indent=2)+'\n')
print('independent native samples',len(rows),'directed remote routes',24,'clean/dirty native copies',len(copies))
