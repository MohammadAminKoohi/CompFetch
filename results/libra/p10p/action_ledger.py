"""Exhaustive original-ID/FIFO/in-flight safety audit of actual action envelopes."""
import collections,gzip,json,pathlib,sys
O=pathlib.Path(__file__).resolve().parent
def load(p):return json.loads(p.read_text())
def analyze(p):
 r=load(p/'run.json');cfg=load(p/'config.json');qorder={};queued={};active={};issued=[];last_class={};terminal=[];peak=0;migration_overlap_maps=0;map_before_earlier_complete=0;new_services=0;stages=collections.Counter();reject=collections.Counter();map_during_migration=[]
 with gzip.open(p/'actions.jsonl.gz','rt')as f:
  for line in f:
   a=json.loads(line);stage=a['Stage'];stages[stage]+=1;d=a.get('Decision')or{};q=a.get('Request');id=d.get('ID')
   if stage=='native_admitted'and(a.get('Native')or{}).get('NewMappingService'):new_services+=1
   if stage=='queued':
    assert id not in qorder;qorder[id]=len(qorder);queued[id]=a
   if stage=='issued':
    assert id in qorder and id not in issued
    h=a['Handoff']['prediction'];assert q['EventID']==h['event_id']and q['PredictionRequestID']==h['request_id']and q['Requester']==h['gpu_id']and q['CU']==h['sm_id']and q['DecisionID']==id and q['Destination']==d['To']
    assert d['Cause']['sim_time_s']<=a['TimeS']and h['sim_time_s']<=a['TimeS']
    for proof in(a.get('RequesterEvidence'),(d.get('used_source_evidence')or{}).get('Monitor')):
     if proof:assert proof['cause']['sim_time_s']<=d['Cause']['sim_time_s']and proof['cause']['event_id']<=a['ObservedThrough']
    assert id in queued
    older=[x for k,x in queued.items()if qorder[k]<qorder[id]]
    if older:
     assert not cfg['serial_actions']and q['Kind']=='map'and any(x['Request']['Kind']=='migrate'for x in active.values()),'bypassed native-ready earlier operation'
     assert all(x['Request']['Kind']=='migrate'for x in older),'mapping FIFO violated'
    if cfg['serial_actions']:assert not active
    kind=q['Kind'];assert qorder[id]>last_class.get(kind,-1),'native operation-class FIFO violated';last_class[kind]=qorder[id]
    assert all((x['Request']['PID'],x['Request']['VAddr'])!=(q['PID'],q['VAddr'])for x in active.values()),'same-page native overlap'
    if q['Kind']=='migrate':assert not any(x['Request']['Kind']=='migrate'for x in active.values()),'second physical migration before original outcome'
    del queued[id]
    if q['Kind']=='map'and active:
     map_before_earlier_complete+=1
     if any(x['Request']['Kind']=='migrate'for x in active.values()):
      migration_overlap_maps+=1
      if len(map_during_migration)<12:map_during_migration.append(dict(time_ns=a['TimeS']*1e9,map_id=id,request=q['ID'],original_event=q['EventID'],pending_physical=[x['Decision']['ID']for x in active.values()if x['Request']['Kind']=='migrate']))
    active[id]=a;issued.append(id);peak=max(peak,len(active));assert len(active)<= (1 if cfg['serial_actions'] else 16)
   if stage in('cancelled_before_issue','rejected')and id not in active:queued.pop(id,None)
   if stage in('confirmed','rejected'):
    if stage=='rejected':reject[a['Failure']]+=1
    if id not in active:assert stage=='rejected';continue
    z=active.pop(id);terminal.append(id)
    if stage=='confirmed':
     rsp=a['Response'];assert rsp['RespondTo']==z['Request']['ID']and rsp['DecisionID']==id
     assert rsp['Binding']['Allocation']==z['Request']['Expected']['Allocation']
 assert not active and not queued and set(terminal)==set(issued)and len(terminal)==len(issued)==r['executor']['Issued']
 assert r['executor']['Completed']==stages['confirmed']and r['executor']['RejectedResponses']==0 and r['executor']['Duplicate']==0
 return dict(case=p.name,issued=len(issued),exact_terminal_native_responses=len(terminal),peak_inflight=peak,all_original_prediction_identities_and_native_class_FIFO=True,all_counter_evidence_before_decision=True,only_one_physical_action_and_no_same_page_overlap=True,maps_issued_before_earlier_response=map_before_earlier_complete,maps_issued_during_pending_migration=migration_overlap_maps,representatives=map_during_migration,new_mapping_services=new_services,rejection_reasons=dict(reject),all_stages=dict(stages))
if __name__=='__main__':
 stage=sys.argv[1];root=O/stage;out=[]
 for x in load(root/'commands.json'):
  if x['case']=='uncacheable-visibility':continue
  a=analyze(root/x['name']);out.append(a);print(a['case'],a['peak_inflight'],a['maps_issued_during_pending_migration'],flush=True)
 (O/(stage+'-action-ledger.json')).write_text(json.dumps(out,indent=2)+'\n')
