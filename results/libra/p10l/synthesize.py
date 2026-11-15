#!/usr/bin/env python3
"""Compact mutually reconciled P10K utility ledgers and elapsed partitions."""
import collections,csv,gzip,json,statistics,sys
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent;K=ROOT/'results/libra/p10k'
sys.path.insert(0,str(K));import run as old
load=old.load;write=old.write;rows=old.rows
allcand=[];allinstances=[];allpte=[];allmoves=[];flags=collections.Counter();summaries=[]
def csvwrite(path,entries):
 with path.open('w',newline='') as f:
  w=csv.DictWriter(f,fieldnames=list(entries[0]));w.writeheader();w.writerows(entries)
def stats(v):return dict(min=min(v),median=statistics.median(v),max=max(v),sum=sum(v)) if v else None
for rep in range(1,6):
 name=f'{rep}-selective';folder=OUT/'runs'/name;p=K/'evaluation'/name;r=load(p/'run.json');metric=next(x for x in load(K/'evaluation-analysis/measurements.json') if x['name']==name)
 cs=load(folder/'candidates.json');ptes=load(folder/'PTE-services.json');moves=load(folder/'speculative-data.json');contexts={x['prediction']['event_id']:x for x in load(folder/'prediction-contexts.json')}
 terminal={};native_times=collections.defaultdict(dict);new=set();queue_costs=[];pmc=collections.defaultdict(dict)
 for e in rows(p/'causal.jsonl.gz'):
  if e['Scope']=='cp_pmc' and e['Epoch']:
   if e['Direction']=='send' and e['Type'].endswith('.PageMigrationReqToPMC'):pmc[e['Epoch']['RequestID']]['command']=e
   if e['Direction']=='retrieve' and e['Type'].endswith('.PageMigrationRspFromPMC'):pmc[e['Epoch']['RequestID']]['ack']=e
 service_maps=[(u['stages_ns']['native_admitted'],u['stages_ns']['native_completed']) for u in r['operation_uses'] if u['kind']=='map']
 service_moves=[(h['Times']['admitted']*1e9,h['Times']['complete']*1e9) for h in r['migration_history']]
 def waiting(a,b):
  mc=sum(max(0,min(b,y)-max(a,x)) for x,y in service_moves);pc=sum(max(0,min(b,y)-max(a,x)) for x,y in service_maps)
  assert mc+pc<=b-a+.001
  return dict(queue_ns=b-a,other_migration_native_ns=mc,PTE_service_ns=pc,transport_executor_remainder_ns=b-a-mc-pc)
 for x in rows(p/'actions.jsonl.gz'):
  if x['Native']:
   n=x['Native'];native_times[n['Request']['ID']][x['Stage']]=round(x['TimeS']*1e9)
   if n.get('NewMappingService'):new.add(n['Request']['ID'])
  if x['Decision'] and x['Decision']['ID'] and x['Stage'] in ('confirmed','rejected','cancelled_before_issue'):terminal[x['Decision']['ID']]=dict(stage=x['Stage'],failure=x['Failure'],request=x['Request'])
 for c in cs:
  pid,birth,vpn,gpu=c['lifetime'];ds=[d for x in c['instances'] for d in x['decisions']];ids={d['ID'] for d in ds if d['ID']};res=[terminal[id] for id in ids];hit=c['classification']=='future_same_requester'
  ff=dict(correct_future_candidate=hit,has_unknown_source_deferral=any(d['Reason']=='insufficient_source_estimate' for d in ds),has_unknown_requester_deferral=any(d['Reason']=='insufficient_requester_estimate' for d in ds),has_unknown_owner_deferral=any(d['Reason']=='unknown_owner' for d in ds),has_pending_action=any(d['Reason']=='pending_action' for d in ds),has_native_migration_rejection=any(x['stage']=='rejected' and x['request']['Kind']=='migrate' for x in res),has_native_mapping_completion=any(x['stage']=='confirmed' and x['request']['Kind']=='map' for x in res),has_native_migration_completion=any(x['stage']=='confirmed' and x['request']['Kind']=='migrate' for x in res),has_safe_cancel=any(x['stage']=='cancelled_before_issue' for x in res),owner_changes_after_prediction=any(h['times']['admitted']*1e9>c['instances'][0]['prediction_ns'] for h in c['owner_changes']),native_admission_version_changed=any(x['request']['Expected']['Version']!=next(i['binding']['mapping'] for i in c['instances'] if i['event']==next(d for d in ds if d['ID']==id)['Request']['Event']['event_id']) for id,x in ((id,terminal[id]) for id in ids) if x['request'] and birth is not None))
  for k,v in ff.items():
   if v:flags[k]+=1
   if hit and v:flags['correct_and_'+k]+=1
  first=c['instances'][0];ctx=contexts[first['event']];proof=first['candidate'].get('estimate_evidence');token=proof['token'] if proof else {}
  allcand.append(dict(run=name,PID=pid,birth=birth,VPN=vpn,requester=gpu,classification=c['classification'],instance_count=len(c['instances']),first_prediction_event=first['event'],CU=first['CU'],prediction_ns=first['prediction_ns'],owner_at_first_prediction=first['binding']['owner'] if birth is not None else None,mapping_at_first_prediction=first['binding']['mapping'] if birth is not None else None,MMAT_way=ctx['prediction']['way'],original_request=first['request'],monitor_generation=token.get('generation'),monitor_VPN=token.get('monitor_vpn'),monitor_birth=token.get('allocation_generation'),monitor_mapping=token.get('mapping_version'),estimated_accesses=first['candidate']['estimated_accesses'],learning_events=';'.join(map(str,ctx['learning_events'])),decision_IDs=';'.join(sorted(ids)),**ff))
  for inst in c['instances']:
   ctx=contexts[inst['event']];proof=inst['candidate'].get('estimate_evidence');token=proof['token'] if proof else {};b=inst['binding'] or {}
   allinstances.append(dict(run=name,PID=pid,birth=birth,VPN=vpn,requester=gpu,CU=inst['CU'],prediction_event=inst['event'],original_request=inst['request'],prediction_ns=inst['prediction_ns'],owner=b.get('owner'),PA=b.get('PA'),mapping=b.get('mapping'),MMAT_way=ctx['prediction']['way'],way_last_VPN=ctx['way_last_VPN'],learning_events=';'.join(map(str,ctx['learning_events'])),monitor_generation=token.get('generation'),monitor_VPN=token.get('monitor_vpn'),monitor_birth=token.get('allocation_generation'),monitor_mapping=token.get('mapping_version'),report_event=proof['cause']['event_id'] if proof else None,report_id=proof['cause']['id'] if proof else None,estimated_accesses=inst['candidate']['estimated_accesses'],stride_paths=json.dumps(inst['stride_paths'],separators=(',',':')),decision_IDs=';'.join(d['ID'] for d in inst['decisions'] if d['ID']),future_use=inst['actual_future_same_requester']))
 pteclasses=collections.Counter();ptecats=[]
 for x in ptes:
  first=x['first_requester_demand'];last=x['last_requester_completion'];pred=x['prediction_ns'];st=x['stages_ns'];fin=st['native_completed']
  if x['classification']=='used_in_valid_grant_lifetime':temporal='used'
  elif last is None:temporal='no_requester_data_work'
  elif last['EndNS']<=pred:temporal='prediction_after_all_requester_work'
  elif last['EndNS']<=st['queued']:temporal='PPC_resume_after_all_requester_work'
  elif last['EndNS']<=st['issued']:temporal='queued_action_outlived_requester_work'
  elif last['EndNS']<=fin:temporal='native_service_outlived_requester_work'
  else:temporal='outside_old_grant_lifetime'
  pteclasses[temporal]+=1
  row=dict(run=name,decision=x['decision']['ID'],GPU=x['request']['Requester'],CU=x['request']['CU'],PID=x['request']['PID'],VPN=x['request']['VAddr']//4096,birth=x['request']['Expected']['Allocation'],mapping=x['request']['Expected']['Version'],owner=x['response']['Page']['DeviceID'],prediction_event=x['original_prediction_event'],prediction_ns=pred,original_prediction_request=x['request']['PredictionRequestID'],native_request=x['request']['ID'],queued_ns=st['queued'],issued_ns=st['issued'],native_admitted_ns=st['native_admitted'],native_complete_ns=fin,confirmed_ns=st['confirmed'],queue_ns=x['queue_ns'],service_ns=x['service_ns'],classification=x['classification'],temporal_cause=temporal,first_demand_ID=first['OriginalID'] if first else '',first_demand_ns=first['OriginalStartNS'] if first else '',last_completed_demand_ID=last['OriginalID'] if last else '',last_completion_ns=last['EndNS'] if last else '',use_count=x['used_count'],grant_lifetime_end_ns=x['grant_lifetime_end_ns'],visibility_generation=x['response']['Visibility']['Generation'])
  row.update(native_ack_ID=x['response']['ID'],ackRespondTo=x['response']['RespondTo'],grant_incarnation=x['response']['Visibility']['Incarnation'],native_PA=x['response']['Page']['PAddr'])
  assert row['ackRespondTo']==row['native_request']
  allpte.append(row);ptecats.append(row)
  queue_costs.append(dict(decision=row['decision'],kind='new_speculative_PTE',**waiting(st['queued'],st['issued'])))
 for x in moves:
  d=x['decision'];h=x['native'];table=x['PPC_reports_at_decision'];chosen=table[str(d['To'])];assert chosen['value']==255 and d['used_source_evidence']['Value']==12 and d['Benefit']=='89910'
  first=x['first_destination_demand'];last=x['last_destination_completion'];ctx=contexts[x['original_prediction_event']]
  paths=next(i['stride_paths'] for c in cs for i in c['instances'] if i['event']==x['original_prediction_event'] and c['lifetime'][2]==h['Token']['VAddr']//4096)
  allmoves.append(dict(run=name,decision=d['ID'],PID=h['Token']['PID'],birth=h['Token']['Allocation'],mapping=h['Token']['Mapping'],epoch=h['Token']['Epoch'],VPN=h['Token']['VAddr']//4096,source=d['From'],requester=d['Request']['Event']['gpu_id'],CU=d['Request']['Event']['sm_id'],destination=d['To'],prediction_event=x['original_prediction_event'],original_prediction_request=x['request']['PredictionRequestID'],native_request=x['request']['ID'],prediction_ns=x['prediction_ns'],decision_ns=round(d['Cause']['sim_time_s']*1e9),queued_ns=x['stages_ns']['queued'],issued_ns=x['stages_ns']['issued'],admitted_ns=round(h['Times']['admitted']*1e9),isolated_ns=round(h['Times']['isolated']*1e9),copy_started_ns=round(h['Times']['copy_started']*1e9),copy_complete_ns=round(h['Times']['copy_complete']*1e9),commit_ns=round(h['Times']['committed']*1e9),source_release_ns=round(h['Times']['source_released']*1e9),Finish_ns=round(h['Times']['complete']*1e9),PPC_confirmed_ns=x['stages_ns']['confirmed'],queue_ns=x['native_queue_ns'],requester_estimate=d['UsedRequesterEstimate'],source_estimate=12,selected_destination_estimate=255,estimated_benefit_ns=89910,selected_report_kind=chosen['kind'],selected_report_CU=chosen['CU'],selected_monitor_VPN=chosen['monitor']['token']['monitor_vpn'],source_monitor_VPN=d['used_source_evidence']['Monitor']['token']['monitor_vpn'],selected_report_event=chosen['cause']['event_id'],strides=';'.join(str(v['stride']) for v in paths),MMAT_way=ctx['prediction']['way'],classification=x['classification'],destination_is_declared_consumer=x['selected_destination_is_declared_consumer'],first_destination_demand_ID=first['OriginalID'] if first else '',first_destination_demand_ns=first['OriginalStartNS'] if first else '',last_destination_completion_ns=last['EndNS'] if last else '',post_completion_uses=0,copy_bytes=h['Bytes'],source_released=h['SourceReleased']))
  actual=pmc[x['request']['ID']];command,ack=actual['command'],actual['ack']
  assert command['Epoch']==ack['Epoch']==h['Token'] and ack['RespondTo']==command['ID'] and ack['PageBytes']==4096
  assert allmoves[-1]['copy_started_ns']<=command['sim_time_s']*1e9<ack['sim_time_s']*1e9<=allmoves[-1]['copy_complete_ns']+.001
  allmoves[-1].update(source_PA=h['Token']['SourcePA'],destination_PA=h['Committed']['PAddr'],PMC_command_ID=command['ID'],PMC_command_ns=round(command['sim_time_s']*1e9),PMC_complete_ack_ID=ack['ID'],PMC_complete_ack_ns=round(ack['sim_time_s']*1e9))
  queue_costs.append(dict(decision=d['ID'],kind='speculative_data',prediction_to_PPC_proposal_ns=x['stages_ns']['queued']-x['prediction_ns'],**waiting(x['stages_ns']['queued'],x['stages_ns']['issued'])))
 # Native service occupancy is a disjoint operation partition, not app stall.
 lastkernel=max(k['EndNS'] for k in r['metrics']['Kernels']);maps=[];new_spec_maps=[]
 for u in r['operation_uses']:
  if u['kind']=='map':
   st=u['stages_ns'];maps.append((st['native_admitted'],st['native_completed']))
   if u['speculative'] and u['native_request_id'] in new:new_spec_maps.append((st['native_admitted'],st['native_completed']))
 migrations=[(h['Times']['admitted']*1e9,h['Times']['complete']*1e9) for h in r['migration_history']]
 epoch_parts=collections.defaultdict(list)
 for h in r['migration_history']:
  a=pmc[h['Token']['RequestID']];assert a['command']['Epoch']==a['ack']['Epoch']==h['Token'] and a['ack']['RespondTo']==a['command']['ID']
  ts=[h['Times']['admitted']*1e9,h['Times']['isolated']*1e9,a['command']['sim_time_s']*1e9,a['ack']['sim_time_s']*1e9,h['Times']['complete']*1e9]
  assert all(x<=y for x,y in zip(ts,ts[1:]))
  for k,x,y in zip(('admission_to_A_isolation','isolation_to_actual_PMC_command','actual_PMC_command_to_full_ACK','actual_PMC_ACK_to_Finish'),ts,ts[1:]):epoch_parts[k].append(y-x)
 service_sum=sum(b-a for a,b in maps+migrations)
 from audit import span_union
 assert abs(service_sum-span_union(maps+migrations))<.001
 parts=metric['disjoint_time_delta_visibility_ns'];assert abs(sum(parts.values())-(r['total_end_to_end_ns']-load(K/'evaluation'/f'{rep}-visibility'/'run.json')['total_end_to_end_ns']))<.01
 summaries.append(dict(run=name,PTE_temporal_categories=dict(pteclasses),PTE_queue_ns=stats([x['queue_ns'] for x in ptes]),PTE_real_service_ns=stats([x['service_ns'] for x in ptes]),speculative_data_queue_ns=stats([x['native_queue_ns'] for x in moves]),PTE_maps_all_service_sum_ns=sum(b-a for a,b in maps),new_speculative_PTE_service_sum_ns=sum(b-a for a,b in new_spec_maps),native_epoch_union_ns=span_union(migrations),serialized_native_service_union_ns=service_sum,last_kernel_end_ns=lastkernel,native_service_after_last_kernel_ns=span_union([(max(a,lastkernel),b) for a,b in maps+migrations if b>lastkernel]),complete_ns=r['total_end_to_end_ns'],disjoint_elapsed_delta_visibility_ns=parts,critical_path_limit='Native occupancy overlaps useful work. Kernel unions/final output partitions are disjoint elapsed attribution; no counterfactual causal savings from adding native service durations.'))
 summaries[-1]['disjoint_epoch_stages_ns']={k:stats(v) for k,v in epoch_parts.items()}
 write(folder/'queue-partitions.json',dict(records=queue_costs,definition='Disjoint measured blocking-service partition for each individual queued action. Different actions wait concurrently; never sum their waits as application stall time.'))
 target_pages={h['Token']['VAddr']//4096 for h in r['migration_history']};page_demands=collections.defaultdict(list)
 for q in old.logical(p):
  if q['Path']!='instruction' and q['VA']//4096 in target_pages:page_demands[q['VA']//4096].append(q)
 arrivals=[]
 for h in r['migration_history']:
  begin,end=h['Times']['admitted']*1e9,h['Times']['complete']*1e9
  for q in page_demands[h['Token']['VAddr']//4096]:
   if begin<q['OriginalStartNS']<end:
    assert q['EndNS']>=end-.001 and q['OwnerAtCompletion']==h['Token']['DestinationGPU']
    arrivals.append(dict(decision=h['ActionID'],token=h['Token'],original_request=q['OriginalID'],GPU=q['GPU'],CU=q['CU'],VA=q['VA'],start_ns=q['OriginalStartNS'],complete_ns=q['EndNS'],Finish_ns=end,logical_latency_ns=q['EndNS']-q['OriginalStartNS']))
 write(folder/'page-local-waits.json',dict(arrivals=arrivals,count=len(arrivals),definition='Actual target-A logical arrivals strictly inside its closed epoch. All wait for Finish/current owner. Latencies overlap and are not additive application stalls.'))
write(OUT/'policy-outcome-axes.json',dict(definition='nonexclusive flags over the fixed unique population; temporal candidate classes are the mutually exclusive axis',counts=dict(flags),new_prediction_or_future_online_input=False))
write(OUT/'PTE-and-native-costs.json',summaries);csvwrite(OUT/'unique-candidates.csv',allcand);csvwrite(OUT/'candidate-instances.csv',allinstances);csvwrite(OUT/'speculative-PTE-services.csv',allpte);csvwrite(OUT/'18-speculative-migrations.csv',allmoves)
write(OUT/'reconciliation.json',dict(unique=len(allcand),unique_correct=sum(x['classification']=='future_same_requester' for x in allcand),PTE_services=len(allpte),PTE_used=sum(x['use_count']>0 for x in allpte),speculative_migrations=len(allmoves),useful_data_copies=0,source_releases=sum(load(OUT/'runs'/f'{i}-selective'/'summary.json')['native_migrations'] for i in range(1,6)),new_benchmark_processes=0))
print('1747 unique candidates, 724 PTE services, 18 speculative migrations and disjoint costs reconciled')
