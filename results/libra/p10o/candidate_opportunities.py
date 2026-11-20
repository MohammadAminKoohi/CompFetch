import bisect,collections,gzip,json,pathlib,sys
O=pathlib.Path(__file__).resolve().parent;P=pathlib.Path(sys.argv[1]);c=json.loads((P/'config.json').read_text());r=json.loads((P/'run.json').read_text());a=json.loads((O/'candidates'/(P.name+'.json')).read_text());initial={x['Page']['VAddr']//4096:x for x in c['initial_mappings']};n=collections.Counter();records=[]
for x in a['candidates']:
 m=initial.get(x['VPN']);cl=x['classification'];tag='unallocated'if m is None else'local_owned'if m['Page']['DeviceID']==x['requester']else'unified_remote'if m['Page']['Unified']else'stationary_remote'
 n[tag,cl]+=1
records=[dict(kind=k[0],classification=k[1],unique=v)for k,v in sorted(n.items())]
pred_by_event={h['prediction']['event_id']:h['prediction']for h in r['handoffs']}
ops=[]
for u in r['operation_uses']:
 if u['kind']!='migrate':continue
 hist=next(x for x in r['migration_history']if x['Token']['RequestID']==u['native_request_id']);t={k:v*1e9 for k,v in hist['Times'].items()};first=u['destination_first_data_demand_ns'];issued=u['stages_ns']['issued'];q=u['stages_ns']['queued'];prediction=pred_by_event[u['event_id']];prediction_ns=prediction['sim_time_s']*1e9;role='speculative'if u['speculative']else'initiating'
 cl='no_destination_demand'if first<0 else'first_destination_demand_before_prediction'if first<prediction_ns else'first_demand_before_PPC_queue_admission'if first<q else'first_demand_before_native_issue'if first<issued else'first_demand_before_copy_finish'if first<t['complete']else'timely'
 ops.append(dict(role=role,classification=cl,original_prediction=prediction,original_prediction_ns=prediction_ns,requester_differs_from_selected_destination=u['requester']!=u['destination'],operation=u,epoch=hist,queue_wait_ns=issued-q,admission_to_finish_ns=t['complete']-t['admitted'],pre_copy_ns=t['copy_started']-t['reserved'],copy_ns=t['copy_complete']-t['copy_started']))
correct_timing=collections.Counter('before_first_demand'if x['first_requester_ns']>min(p['ns']for p in x['predictions'])else'already_first_demand_before_prediction'for x in a['candidates']if x['classification']=='later_requester_demand')
summary=dict(case=P.name,correct_candidate_first_demand_timing=dict(correct_timing),candidate_opportunity_classes=records,migration_timelines=ops,migration_role_classes=[dict(role=k[0],classification=k[1],count=v)for k,v in sorted(collections.Counter((x['role'],x['classification'])for x in ops).items())]);(O/'candidates'/(P.name+'-opportunities.json')).write_text(json.dumps(summary,indent=2)+'\n');print(P.name,records,summary['migration_role_classes'],flush=True)
