"""Exhaustive P8S requester lifetime classification; future use is offline only."""
import bisect,collections,gzip,json,pathlib,sys
P=pathlib.Path(sys.argv[1]);O=pathlib.Path(__file__).resolve().parent
r=json.loads((P/'run.json').read_text());c=json.loads((P/'config.json').read_text());initial={(x['Page']['PID'],x['Page']['VAddr']//4096):x for x in c['initial_mappings']};pred=collections.defaultdict(list);instances=[]
for h in r['handoffs']:
 p=h['prediction']
 for x in p.get('candidates')or[]:
  if x['vpn']==p['vpn']:continue
  a=initial.get((p['process_id'],x['vpn']));key=(p['process_id'],a['Binding']['Allocation']if a else None,x['vpn'],p['gpu_id'])
  z=dict(event=p['event_id'],request=p['request_id'],GPU=p['gpu_id'],CU=p['sm_id'],PID=p['process_id'],VPN=x['vpn'],birth=key[1],ns=p['sim_time_s']*1e9,estimate=x['estimated_accesses'],evidence=x.get('estimate_evidence'));pred[key].append(z);instances.append(z)
# Compact sorted times retain all actual native demand starts, rather than full
# duplicated request dictionaries. Current bank selective path has no CU replay.
assert r['cu_replayed_attempts']==0
starts=collections.defaultdict(list);anygpu=collections.defaultdict(set)
with gzip.open(P/'requests.jsonl.gz','rt')as f:
 for ln in f:
  x=json.loads(ln);assert x['Completions']==1 and not x['ReplayedAs']
  if x['Path']=='instruction':continue
  starts[x['GPU'],x['VA']//4096].append(x['StartNS']);anygpu[x['VA']//4096].add(x['GPU'])
for v in starts.values():v.sort()
events=collections.defaultdict(list);event_times={};wanted={(gpu,vpn)for pid,birth,vpn,gpu in pred}
with gzip.open(P/'trace.jsonl.gz','rt')as f:
 for line in f:
  if '"event_type":"demand_access"'not in line or '"access_path":"instruction"'in line:continue
  x=json.loads(line);k=x['gpu_id'],x['vpn']
  if k not in wanted:continue
  events[k].append(x['event_id']);event_times[x['event_id']]=x['sim_time_s']*1e9
for pid,birth,vpn,gpu in pred:
 assert len(events[gpu,vpn])==len(starts[gpu,vpn]),'native demand/event population mismatch'
classes=collections.Counter();rows=[];correct=0
for key,ps in sorted(pred.items(),key=lambda x:(x[0][0],x[0][2],x[0][3])):
 pid,birth,vpn,gpu=key;times=starts[gpu,vpn];es=events[gpu,vpn];earliest=min(z['event']for z in ps);later=bisect.bisect_right(es,earliest)
 if later<len(es):kind='later_requester_demand';correct+=1
 elif times:kind='requester_demand_only_before_prediction'
 elif anygpu[vpn]:kind='demanded_only_by_other_GPUs'
 elif birth is not None:kind='allocated_never_data_demanded'
 else:kind='unallocated_never_data_demanded'
 classes[kind]+=1;rows.append(dict(PID=pid,birth=birth,VPN=vpn,requester=gpu,classification=kind,first_requester_event=es[0]if es else None,first_requester_ns=times[0]if times else None,last_requester_ns=times[-1]if times else None,first_later_requester_event=es[later]if later<len(es)else None,first_later_requester_ns=event_times[es[later]]if later<len(es)else None,actual_data_requesters=sorted(anygpu[vpn]),predictions=ps))
ci=sum(bisect.bisect_right(events[z['GPU'],z['VPN']],z['event'])<len(events[z['GPU'],z['VPN']])for z in instances)
summary=dict(case=P.name,unique=dict(numerator=correct,denominator=len(pred)),instances=dict(numerator=ci,denominator=len(instances)),classification=dict(classes),scoring='Original P8S full-trace demand event after prediction event; finite application ROI; distinct birth/requester populations; future data offline only',candidates=rows)
(O/'candidates').mkdir(exist_ok=True);(O/'candidates'/(P.name+'.json')).write_text(json.dumps(summary,indent=2)+'\n');print(P.name,summary['unique'],summary['instances'],dict(classes),flush=True)
