#!/usr/bin/env python3
"""Read-only P9I causal/native checks; no future data returns to online policy."""
import gzip,json,statistics
from collections import Counter,defaultdict
from pathlib import Path
R=Path(__file__).resolve().parents[3];O=R/'results/libra/p09i';W=O/'workloads'
def load(p):return json.loads(p.read_text())
def rows(p):
 with gzip.open(p,'rt') as f:
  for line in f:yield json.loads(line)
def write(p,x):p.write_text(json.dumps(x,indent=2,sort_keys=True)+'\n')
def describe(xs):return dict(minimum=min(xs),median=statistics.median(xs),maximum=max(xs),raw=xs)
def main():
 output=[];ledger=[];data={}
 for entry in load(W/'summary.json'):
  name=entry['name'];d=W/name;r=load(d/'run.json');cfg=load(d/'config.json');q={x['ID']:x for x in rows(d/'requests.jsonl.gz')};done=[]
  for id,x in q.items():
   assert x['Completions'] in [0,1]
   if x.get('ReplayedAs'):assert x['Completions']==0 and q[x['ReplayedAs']]['Replaces']==id
   else:assert x['Completions']==1
   if x['Completions']==1:
    root=x;seen=set()
    while root.get('Replaces'):
     assert root['ID'] not in seen;seen.add(root['ID']);root=q[root['Replaces']]
    assert all(x[k]==root[k] for k in ['GPU','VA','Bytes','Path'])
    done.append(dict(x,OriginalStartNS=root['StartNS']))
  assert len(done)==r['cu_completed_logical_requests']
  signature=Counter((x['GPU'],x['Path'],x['VA'],x['Bytes']) for x in done if x['Path']!='instruction')
  profile=name.split('-')[0];data.setdefault(profile,signature);assert data[profile]==signature
  hist=r['migration_history'] or [];assert len(hist)==r['executor']['Migrations'] and len({h['Token']['VAddr'] for h in hist})==len(hist)
  assert r['metrics']['CopyBytes']==4096*len(hist) and r['metrics']['CopyPulls']==64*len(hist)
  controls=list(rows(d/'causal.jsonl.gz'));phases=defaultdict(lambda:defaultdict(list))
  for c in controls:
   e=c.get('Epoch')
   if not e or c['Scope']!='driver_gpu' or c['Direction']!='retrieve':continue
   typ=c['Type'];stage={'*protocol.RDMADrainRspToDriver':'drain','*protocol.ShootDownCompleteRsp':'closure' if c.get('producer_closure') else 'shootdown','*protocol.GPURestartRsp':'gpu_restart','*protocol.RDMARestartRspToDriver':'rdma_restart','*protocol.PageMigrationRspToDriver':'copy'}.get(typ)
   if stage:phases[e['Epoch']][stage].append(c)
  byid={h['ActionID']:h for h in hist};moves=[x for x in r['operation_uses'] if x['kind']=='migrate'];assert len(moves)==len(hist)
  lat=[];spec=[];demand=[]
  for op in moves:
   h=byid[op['decision_id']];t=h['Token'];times={k:v*1e9 for k,v in h['Times'].items()};ack=phases[t['Epoch']]
   assert h['Bytes']==4096 and h['Stage']=='complete' and h['SourceRetained'] and h['Committed']['IsPinned'] and h['Committed']['DeviceID']==t['DestinationGPU']
   seq=['admitted','reserved','drained','invalidated','copy_started','copy_complete','gpu_restarted','rdma_restarted','committed','complete'];assert all(times[a]<=times[b] for a,b in zip(seq,seq[1:]))
   ng=len(cfg['gpu_ids']);kinds=['drain','shootdown','gpu_restart','rdma_restart']
   if cfg['physical_quiescence']:kinds+=['closure']
   for k in kinds:assert len(ack[k])==ng and len({a['GPU'] for a in ack[k]})==ng and len({a['RespondTo'] for a in ack[k]})==ng
   if cfg['physical_quiescence']:
    closure=max(a['sim_time_s']*1e9 for a in ack['closure']);drain=min(a['sim_time_s']*1e9 for a in ack['drain']);assert closure<=drain<=times['drained']
   else:closure=None
   assert len(ack['copy'])==1
   assert op['confirmed_ns']>=times['complete']>=times['committed']>=times['copy_complete']
   later=[x for x in done if x['Path']!='instruction' and x['GPU']==t['DestinationGPU'] and x['VA']//4096==t['VAddr']//4096 and x['OriginalStartNS']>op['native_complete_ns']]
   assert all(x['OwnerAtCompletion']==t['DestinationGPU'] for x in later)
   classification='speculative' if op['speculative'] else 'initiating-demand'
   (spec if op['speculative'] else demand).append(op)
   delta=dict(admission_to_closure_ns=None if closure is None else closure-times['admitted'],physical_drain_ns=None if closure is None else times['drained']-closure,final_flush_ns=times['invalidated']-times['drained'],copy_ns=times['copy_complete']-times['copy_started'],post_copy_commit_ns=times['committed']-times['copy_complete'],total_native_ns=times['complete']-times['admitted'])
   ledger.append(dict(run=name,decision_id=op['decision_id'],prediction_request_id=op['prediction_request_id'],event_id=op['event_id'],token=t,classification=classification,bytes=4096,closure_join_ns=closure,times_ns=times,actual_later_local_demands=len(later),PPC_confirmed_ns=op['confirmed_ns'],latencies=delta,control_child_acks={k:[dict(gpu=a['GPU'],respond_to=a['RespondTo'],src=a['Src'],time_ns=a['sim_time_s']*1e9) for a in ack[k]] for k in kinds}))
   lat.append(delta)
  # P8S completed speculative actions remain the accuracy denominator. We do
  # not equate mapping to local data, or initiating-demand moves to prefetches.
  useful=sum(x['destination_later_logical_data_demands']>0 for x in spec)
  timely=sum(x['destination_timely_before_first_demand'] for x in spec)
  output.append(dict(name=name,total_ns=r['total_end_to_end_ns'],logical=len(done),paths=dict(Counter(x['Path'] for x in done)),discarded_old_receipts=r['metrics']['DiscardedCUResponses'],trace_superseded=r['trace']['superseded_receipts'],completed_migrations=len(hist),migration_bytes=r['metrics']['CopyBytes'],RDMA_transactions=r['metrics']['RemoteRequests'],RDMA_bytes=r['metrics']['RemoteBytes'],speculative=len(spec),initiating_demand=len(demand),speculative_useful=useful,speculative_timely=timely,source_releases=0,latencies={k:describe([d[k] for d in lat if d[k] is not None]) for k in lat[0] if any(d[k] is not None for d in lat)}))
 write(O/'analysis/workloads.json',output);write(O/'analysis/native-ledger.json',ledger)
 write(O/'analysis/verification.json',dict(runs=len(output),full_data_signatures_match=True,exactly_once_logical=True,native_ack_sets_matched=True,all_copies_4096=True,source_retained=True))
if __name__=='__main__':main()
