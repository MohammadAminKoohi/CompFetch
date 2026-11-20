#!/usr/bin/env python3
"""Read-only causal reconciliation of the accepted native pipeline, never online input."""
import collections,csv,gzip,json,statistics
from run import OUT,ROOT,load,write,rows,check_seal

def source(s):return s['process_id'],s['gpu_id'],s['sm_id']
def token(t):return (*source(t),t['way'],t['monitor_vpn'],t['generation'],t.get('allocation_generation',0),t.get('mapping_version',0))
def analyze(p):
 r=load(p/'run.json');c=load(p/'config.json');gpu=c['gpu_page_counters'];est=r.get('estimator') or {};counter=r.get('modeled_counter') or {}
 decisions=[z for h in r.get('handoffs',[]) for z in h['ppc']['Entries']]
 for a in rows(p/'actions.jsonl.gz') if (p/'actions.jsonl.gz').exists() else []:
  if a.get('Stage')=='resumed':decisions.extend(a.get('Resumed',[]))
 # Executor's audit uses a distinct envelope; use original pipeline Resume rows for pilots.
 if (p/'pipeline.jsonl.gz').exists() and r['full_trace_saved']:
  decisions=[z for h in r.get('handoffs',[]) for z in h['ppc']['Entries']]
  for a in rows(p/'pipeline.jsonl.gz'):
   if a['kind']=='native_resume':decisions.extend(a['data']['Decisions'])
 if c['active']:assert len(decisions)==r['ppc']['Evaluations'],(p,len(decisions),r['ppc'])
 pair=collections.Counter();report_examples=[];proposals=[]
 for d in decisions:
  proof=d.get('used_source_evidence') or {};a=d.get('UsedRequesterEstimate');b=proof.get('Value')
  pair[(str(a),str(b),d['Action'],d['Reason'])]+=1
  if d['Action']=='migrate':proposals.append(dict(id=d['ID'],request=d['Request'],cause=d['Cause'],source=d['From'],destination=d['To'],requester_estimate=a,source_estimate=b,source_proof=proof,benefit=d['Benefit']))
 summary=dict(case=p.name,complete_ns=r['total_end_to_end_ns'],gpu_page_counters=gpu,remote_uncacheable=c['remote_uncacheable'],ppc=r.get('ppc'),executor=r.get('executor'),counter=counter,estimator=est,estimate_action_populations=[dict(requester=a,owner=b,action=act,reason=why,count=n) for (a,b,act,why),n in sorted(pair.items())],migration_proposals=proposals)
 if gpu:
  g=counter['gpu_page_registers'];pending=sum(x['Total']-x['Reported'] for x in g['Registers'])
  if not r.get('migration_history') and r['cu_replayed_attempts']==0:
   assert g['Stats']['Counted']+g['Stats']['Unregistered']==r['completed_local_owner_data_demands']
   summary['native_local_data_root_population']=dict(completed_local=r['completed_local_owner_data_demands'],registered=g['Stats']['Counted'],before_registration_or_unsubscribed=g['Stats']['Unregistered'],each_native_root_once=True)
  assert g['Stats']['Counted']==4*g['Stats']['Reports']+g['Stats']['DroppedUnits']+pending
  assert est['InputUnits']==g['Stats']['Counted'] and est['RoutedUnits']==est['PendingUnits']+est['SampledUnits']+est['DroppedUnits']+est['OverflowUnits']
  assert est['SampledUnits']==est['AppliedDelta']+est['SaturationLost']
  regs=[]
  for x in g['Registers']:
   pp=x['Page'];life=x['Lifetime'];initial=next(z for z in c['initial_mappings'] if z['Page']['PID']==pp['PID'] and z['Page']['VAddr']//4096==pp['VPN'])
   current_owner,current_version=initial['Page']['DeviceID'],initial['Binding']['Version']
   for move in r.get('migration_history') or []:
    k=move['Token']
    if k['PID']==pp['PID'] and k['VAddr']//4096==pp['VPN']:
     assert move['Stage']=='complete' and k['Mapping']==current_version and k['SourceGPU']==current_owner
     current_owner,current_version=k['DestinationGPU'],k['Mapping']+1
   assert initial['Binding']['Allocation']==life['Allocation'] and current_version==life['Mapping'] and current_owner==pp['GPU']
   regs.append(dict(page=pp,lifetime=life,generation=x['Generation'],counted=x['Total'],reported=x['Reported'],subscriber_CUs=[t['Token']['sm_id'] for t in x['Subscribers']]))
  summary['registers']=regs;summary['conservation']=True
  if r['full_trace_saved']:
   hw={};fanout=0;observations=collections.Counter();bycu=collections.Counter();learn=collections.Counter();binding={};reports={}
   for a in rows(p/'pipeline.jsonl.gz'):
    k,d=a['kind'],a['data']
    if k=='local_counter_bind':binding[token(d)]=a['cause']
    if k=='learn':learn[d['way']]+=1
    if k=='observation':
     observations[d['Result']['status']]+=1
     if d['Result']['status']=='admitted':bycu[source(d['Input']['Origin'])]+=1
    if k=='samples':
     for z in d:
      x=z.get('gpu_page_report')
      if not x:continue
      assert x['End']-x['Begin']==4 and x['InputThrough']['event_id']<=x['Delivery']['event_id']
      key=x['Generation'],x['Begin'],x['End'];hw[key]=x
      if z['status']=='applied':
       t=z['subscriber'];assert x['Page']==dict(PID=t['process_id'],GPU=t['gpu_id'],VPN=t['monitor_vpn'])
       assert x['Lifetime']==dict(Allocation=t['allocation_generation'],Mapping=t['mapping_version'])
       assert binding[token(t)]['event_id']<=x['InputThrough']['event_id']
       reports[a['cause']['id']+':gpu:'+str(x['Generation'])+':window:'+str(x['End'])+':subscriber:'+str(t['generation'])]=dict(report=x,subscriber=t,update=z['mmp_update'])
       fanout+=1
       if len(report_examples)<12:report_examples.append(dict(enclosing=a['cause'],report=x,subscriber=t,update=z['mmp_update']))
   assert len(hw)==g['Stats']['Reports'] and fanout==est['Samples'] and observations['admitted']==g['Stats']['Counted']
   for d in decisions:
    proof=(d.get('used_source_evidence') or {}).get('Monitor')
    if proof and proof['label']=='native_gpu_page_local_lookup_counter_v1':
     z=reports[proof['cause']['id']];assert z['subscriber']==proof['token'] and proof['cause']['event_id']<=d['Cause']['event_id'] and proof['cause']['sim_time_s']<=d['Cause']['sim_time_s']
   summary.update(learning_by_way=dict(learn),actual_native_lookup_units_by_observer_CU=[dict(PID=k[0],GPU=k[1],CU=k[2],units=v) for k,v in sorted(bycu.items())],native_observation_outcomes=dict(observations),report_examples=report_examples,all_hardware_report_and_owner_proofs_joined=True)
 return summary

def controls():
 from run import logical
 cov={};runs={}
 for case in ('four-selective','four-gpu-counter-selective'):
  p=OUT/'control'/case;r=load(p/'run.json');c=load(p/'config.json');runs[case]=r;initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in c['initial_mappings']};eligible=collections.Counter()
  for x in logical(p):
   if x['Path']!='vector' or x['Write'] or not any(z['Address']<=x['VA']<z['Address']+z['Bytes'] for z in c['shared_regions']):continue
   init=initial[c['pid'],x['VA']//4096]
   if x['GPU']!=init['Page']['DeviceID']:eligible[c['pid'],x['VA']//4096,x['GPU'],init['Binding']['Allocation']]+=1
  timely={(u['pid'],u['vpn'],u['destination'],u['native_binding']['Allocation']) for u in r['operation_uses'] if u['kind']=='migrate' and u['speculative'] and u['destination_timely_before_first_demand']}
  assert timely<=eligible.keys();cov[case]=dict(denominator_contract='cold initial owner and shared-input logical read roots; same useful work and placement',eligible_page_lifetimes=len(eligible),eligible_data_roots=sum(eligible.values()),timely_pages=len(timely),timely_accesses=sum(eligible[k]for k in timely))
 write(OUT/'one-tap-counter-coverage.json',cov)
 old,new=runs.values()
 def k(u):return u['pid'],u['vpn'],u['destination'],u['native_binding']['Allocation']
 a={k(u):u for u in old['operation_uses'] if u['kind']=='migrate'};b={k(u):u for u in new['operation_uses'] if u['kind']=='migrate'};extra=[]
 for key in sorted(b.keys()-a.keys()):
  u=b[key];nd=[z for h in new['handoffs'] for z in h['ppc']['Entries'] if z['ID']==u['decision_id']];od=[dict(decision=z,prediction=h['prediction']) for h in old['handoffs'] for z in h['ppc']['Entries'] if z['Request']['Page']==dict(PID=key[0],VPN=key[1])]
  extra.append(dict(key=key,actual_move=u,new_decision=nd,old_matching_decisions=od))
 terminals=[]
 for z in rows(OUT/'control/four-selective/actions.jsonl.gz'):
  d=z.get('Decision')or{}
  if (d.get('Request')or{}).get('Page',{}).get('VPN')in {x['key'][1]for x in extra}and z.get('Stage')=='cancelled_before_issue':
   proof=d['used_source_evidence']['Monitor']['token'];moves=[m for m in old['migration_history'] if m['Token']['PID']==proof['process_id'] and m['Token']['VAddr']//4096==proof['monitor_vpn'] and m['Token']['Mapping']==proof['mapping_version']]
   assert len(moves)==1 and moves[0]['Times']['committed']<=z['TimeS']
   terminals.append(dict(cancelled=z,source_monitor_actual_transition=moves[0]))
 write(OUT/'one-tap-counter-action-difference.json',dict(disposition='single correctness controls, not five-run performance evidence',old_moves=len(a),new_moves=len(b),extra=extra,missing=list(a.keys()-b.keys()),old_terminal_outcomes=terminals))

def main():
 check_seal();dest=OUT/'investigation';dest.mkdir(exist_ok=True);summaries=[]
 for x in load(OUT/'pilots/commands.json'):
  if 'gpu-selective' not in x['case'] and 'tier1-selective' not in x['case']:continue
  s=analyze(OUT/'pilots'/x['name']);write(dest/(x['name']+'.json'),s);summaries.append({k:s[k] for k in ['case','complete_ns','gpu_page_counters','remote_uncacheable','ppc','estimate_action_populations','migration_proposals']})
 write(dest/'causal-summary.json',summaries)
 if (OUT/'control/PASS.json').exists():controls()
 print('all accepted GPU register units, report fanout and source estimate proofs reconciled')
if __name__=='__main__':main()
