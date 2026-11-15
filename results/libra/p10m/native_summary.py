#!/usr/bin/env python3
"""Compact real native port/byte proofs; source raw fixtures remain excluded."""
import hashlib,json
from pathlib import Path
from run import OUT,load,write
root=OUT/'native-raw';out=[]
for p in sorted(root.glob('TestP10MNativeLifetime/*/*/native.json')):
 r=load(p);ev=r['events'];complete=[];failed=[]
 for op in r['operations']:
  assert op['Completions']==1
  if not op['Write']:assert op['Received']==op['Expected']
 for h in r['history']:
  if h['Stage']!='complete':
   assert not h.get('SourceReleased',False) and not h.get('SourceRetired',False)
   assert h['Stage']=='failed' and h['Bytes']==0 and h['Pending'] is None and h['SourceRetained'] and h['Committed']['PAddr']==h['Token']['SourcePA']
   failed.append(h);continue
  t=h['Token'];assert h['Bytes']==4096 and h['SourceRetired'] and h['SourceReleased'] and not h['SourceRetained'] and not h['Committed']['IsPinned']
  begin=h['Times']['copy_started']*1e9;end=h['Times']['copy_complete']*1e9
  def accepted(kind,gpu,pa):
   return {e['ID']:e for e in ev if e['Action']=='retrieve' and e['Type']==kind and e['Src']==f'GPU[{gpu}].PMCLocalMemPort' and pa<=e['Address']<pa+4096 and begin-1e-4<=e['NS']<=end+1e-4}
  reads=accepted('*mem.ReadReq',t['SourceGPU'],t['SourcePA']);writes=accepted('*mem.WriteReq',t['DestinationGPU'],h['Committed']['PAddr'])
  assert len(reads)==len(writes)==64 and sum(x['Bytes'] for x in reads.values())==sum(x['Bytes'] for x in writes.values())==4096
  assert {x['Address']-t['SourcePA'] for x in reads.values()}==set(range(0,4096,64))
  acks={e['RspTo']:e for e in ev if e['Action']=='send' and e['Type']=='*mem.WriteDoneRsp' and e['RspTo'] in writes}
  assert len(acks)==64 and max(x['NS'] for x in acks.values())<=end+1e-4
  complete.append(dict(snapshot=h,source_reads=[dict(ID=x['ID'],address=x['Address'],NS=x['NS']) for x in reads.values()],destination_write_IDs=list(writes),acknowledged_bytes=sum(writes[k]['Bytes'] for k in acks)))
 assert len(complete)==3 and [x['snapshot']['Token']['DestinationGPU'] for x in complete]==[2,3,1]
 assert len({x['snapshot']['Token']['Allocation'] for x in complete})==1
 out.append(dict(test=str(p.parent.relative_to(root)),raw_sha256=hashlib.sha256(p.read_bytes()).hexdigest(),complete=complete,failed_without_release=failed,logical_operations=len(r['operations']),all_logical_requests_once=True,read_bytes_match_reference=True,actual_reuse_assertions='native test exhausts allocation quota, reuses exact source PA under new birth, rejects stale PMC pull before physical read, verifies both allocations after later dirty flushes'))
assert len(out)==6
basic={}
for p in sorted(root.glob('TestP10MRemote*.json')):
 r=load(p);assert r['Status']=='PASS' and not r['Failures'];events=r['Events'];rr=[]
 for gpu in (1,2,3,4):
  port=f'GPU[{gpu}].RDMA.ToOutside'
  q={e['ID']:e for e in events if e['Action']=='send' and e['Port']==port and e['Type']=='*mem.ReadReq'}
  for e in events:
   if e['Action']=='retrieve' and e['Port']==port and e['Type']=='*mem.DataReadyRsp' and e['RspTo'] in q:
    a=q.pop(e['RspTo']);rr.append(dict(GPU=gpu,physical_request=a['ID'],actual_response=e['ID'],PA=a['Address'],admission_ns=a['NS'],complete_ns=e['NS'],latency_ns=e['NS']-a['NS']))
  assert not q
 for o in r['Operations']:
  assert o['Completions']==1
  if not o['Write']:assert o['Expected']==o['Received']
 basic[p.stem]=dict(raw_sha256=hashlib.sha256(p.read_bytes()).hexdigest(),operations=len(r['Operations']),checks=len(r['Checks']),initial=r['Initial'],final=r['Final'],real_remote_services=rr)
write(OUT/'native-safety-summary.json',dict(meaning='controlled native components, not policy-generated kernel prefetches',cases=out,basic=basic,complete_moves=sum(len(x['complete']) for x in out),source_releases=sum(len(x['complete']) for x in out),frame_reuse_cases=len(out)))
print('six lifetime fixtures;18 complete source-read/destination-write ACK proofs;18 releases;real reused frames under six independent native lifetimes')
