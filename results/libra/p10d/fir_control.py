#!/usr/bin/env python3
"""Score the unchanged genuine-ISA migration control; no online inputs."""
import collections,json
from pathlib import Path
from analyze import logical,rows

O=Path(__file__).resolve().parent
d=O/'fir-verified'
r=json.loads((d/'run.json').read_text())
assert r['complete'] and r['correct'] and r['synthetic_triggers']==0
assert r['ppc']['Pending']==r['ppc']['Waiting']==0
requests=logical(d)
assert len(requests)==r['cu_completed_logical_requests']
decisions={v['ID']:(h,v) for h in r['handoffs'] for v in h['ppc']['Entries'] if v['ID']}
terminal={}
for a in rows(d/'actions.jsonl.gz'):
 if a['Stage'] in ['confirmed','rejected','cancelled_before_issue']:
  id=a['Decision']['ID'];assert id not in terminal
  assert a['Decision']==decisions[id][1]
  terminal[id]=a['Stage']
assert set(terminal)==set(decisions) and len(terminal)==68
hist={x['ActionID']:x for x in r['migration_history'] if x['Stage']=='complete'}
moves=[x for x in r['operation_uses'] if x['kind']=='migrate']
spec=[x for x in moves if x['speculative']]
for u in moves:
 h=hist[u['decision_id']]
 assert h['Bytes']==4096 and h['SourceRetired'] and h['SourceReleased'] and not h['SourceRetained']
 assert not h['Committed']['IsPinned'] and h['Committed']['DeviceID']==u['destination']
 assert h['Token']['RequestID']==u['native_request_id']
 assert u['native_binding']['Allocation']==h['Token']['Allocation']
 assert u['native_complete_ns']<=u['confirmed_ns']
 assert any(x['GPU']==u['destination'] and x['VA']//4096==u['vpn'] and x['Owner']==u['destination'] and x['OriginalStartNS']>u['native_complete_ns'] for x in requests if x['Path']=='vector')
assert len(moves)==len(hist)==r['dram_capacity']['source_frames_reclaimed_count']==62
assert r['metrics']['CopyBytes']==4096*len(moves) and r['metrics']['CopyPulls']==64*len(moves)
free={int(k):v for k,v in r['initial_native_available_pages'].items()}
for h in hist.values():free[h['Token']['SourceGPU']]+=1;free[h['Token']['DestinationGPU']]-=1
assert free=={int(k):v for k,v in r['dram_capacity']['final_available_pages'].items()}
v=dict(correct=True,complete=True,complete_ns=r['total_end_to_end_ns'],logical_requests=len(requests),ppc=r['ppc'],executor=r['executor'],native_migrations=len(moves),initiating_demand_migrations=len(moves)-len(spec),speculative_migrations=len(spec),useful_speculative=sum(u['later_data_demands']>0 for u in spec),timely_speculative=sum(u['timely_before_first_demand'] for u in spec),data_accuracy=dict(numerator=sum(u['later_data_demands']>0 for u in spec),denominator=len(spec)),migration_bytes=r['metrics']['CopyBytes'],source_releases=len(hist),capacity_conservation=True,later_local_data_verified_for_every_move=True,remote_requests=r['metrics']['RemoteRequests'],RDMA_wire_bytes=r['metrics']['RDMAWireBytes'],PMC_wire_bytes=r['metrics']['PMCWireBytes'],outcomes=dict(collections.Counter(terminal.values())),actions=[dict(decision_id=id,original_event=h['prediction'],decision=v,native_outcome=terminal[id]) for id,(h,v) in decisions.items()],coverage_note='This is a correctness control, not a new matched FIR performance cohort. No old-executable runtime is reused as a baseline.')
(O/'fir-control-summary.json').write_text(json.dumps(v,indent=2)+'\n')
print({k:v[k] for k in ['native_migrations','initiating_demand_migrations','speculative_migrations','data_accuracy','timely_speculative','source_releases','outcomes']})
