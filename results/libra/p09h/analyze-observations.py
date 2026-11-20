"""Validate compact native test observations; no policy input or replay engine."""
import json
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3]
OUT=ROOT/'results/libra/p09h'
rows=[]
for p in sorted((OUT/'final-native-fixtures/TestP9HGlobalEpochReferenceDiagnostic').rglob('lifetime.json')):
 r=json.loads(p.read_text());s=r['Copy'];t=s['Token'];finish=s['Times']['complete']*1e9;wb=r['PostCompleteWritebacks']
 assert s['Stage']=='complete' and s['Bytes']==4096 and s['SourceRetained'] and s['Committed']['IsPinned'] and s['Committed']['DeviceID']==2
 assert r['ReferenceSentNS']<=r['QueuedNS']<=r['DrainJoinedNS']<r['CopyStartedNS']<s['Times']['copy_complete']*1e9<r['WriteACKNS']
 assert r['WriteACKs']==r['ReadACKs']==1 and r['WaitingCUCompletionCounts']==[1,1,1,1]
 assert all(x>=finish for x in r['WaitingCUReleaseNS'])
 # ACK's OWN ID is optional in legacy GPURestartRsp. The native correlation
 # keys are actual nonempty child RespondTo + stage + source port, not a
 # fabricated replacement response ID.
 acks=r['ControlACKs'];assert len(acks)==16 and all(a['RspTo'] for a in acks)
 assert len({(a['Action'],a['Src'],a['RspTo']) for a in acks})==16
 for kind in ['drain','shootdown','gpu_restart','rdma_restart']:
  assert len(r['Participants'][kind])==4
  assert {a['Src'] for a in acks if a['Action']==kind}==set(r['Participants'][kind])
 assert len(wb)==1 and wb[0]['NS']>finish and wb[0]['Address']==r['SourcePA']+64 and wb[0]['Bytes']==64
 assert r['FreeAfterFirst']['1']==r['FreeBefore']['1'] and r['FreeAfterFirst']['2']==r['FreeBefore']['2']-1
 assert r['ReusePA']!=r['SourcePA'] and r['ReuseBirth']!=t['Allocation']
 rows.append(dict(evidence=str(p.relative_to(ROOT)),overlap=r['Overlap'],dirty=r['Dirty'],pid=t['PID'],vpn=t['VAddr']//4096,birth=t['Allocation'],mapping=t['Mapping'],epoch=t['Epoch'],source_pa=t['SourcePA'],native_request=t['RequestID'],physical_write_id=r['PhysicalWriteID'],sent_ns=r['ReferenceSentNS'],queued_ns=r['QueuedNS'],drain_join_ns=r['DrainJoinedNS'],copy_start_ns=r['CopyStartedNS'],copy_complete_ns=s['Times']['copy_complete']*1e9,old_write_ack_ns=r['WriteACKNS'],native_finish_ns=finish,write_ack_after_finish_ns=r['WriteACKNS']-finish,old_frame_writeback_ns=wb[0]['NS'],writeback_after_finish_ns=wb[0]['NS']-finish,writeback_id=wb[0]['ID'],waiting_cu_completions=r['WaitingCUCompletionCounts'],source_free_before=r['FreeBefore']['1'],source_free_after_first=r['FreeAfterFirst']['1'],source_free_after_both=r['FreeAfter']['1'],fresh_pa=r['ReusePA'],fresh_birth=r['ReuseBirth'],source_retained=True,acks=[dict(stage=a['Action'],source=a['Src'],child_request=a['RspTo'],own_response_id=a['ID'] or None,time_ns=a['NS']) for a in acks]))
assert len(rows)==4
(OUT/'observations.json').write_text(json.dumps(rows,indent=2)+'\n')
print('Reconciled4 native clean/dirty/global/overlap diagnostics; safe release/reuse remains BLOCKED')
for r in rows:print(r['overlap'],r['dirty'],[round(r[k]) for k in ['sent_ns','drain_join_ns','copy_start_ns','copy_complete_ns','old_write_ack_ns','native_finish_ns','old_frame_writeback_ns']])
