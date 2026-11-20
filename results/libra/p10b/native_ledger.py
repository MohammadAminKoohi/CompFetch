#!/usr/bin/env python3
"""Observed stock demand-copy timeline; not a replacement native epoch proof."""
import gzip,json,statistics
from pathlib import Path
O=Path(__file__).resolve().parent
ledger=[];summaries=[]
for phase,w in [('evaluation',256),('larger-evaluation',512)]:
 d=O/phase/f'{w}-1-off'
 if not (d/'run.json').exists():continue
 r=json.loads((d/'run.json').read_text());c=json.loads((d/'config.json').read_text())
 initial={(x['Page']['PID'],x['Page']['VAddr']):x for x in c['initial_mappings']}
 final={x['VAddr']:x for x in r['input_pages']};current=None;local=[]
 with gzip.open(d/'causal.jsonl.gz','rt') as f:
  for l in f:
   x=json.loads(l);typ=x['Type'];direction=x['Direction'];ns=round(x['sim_time_s']*1e9)
   if typ=='*vm.PageMigrationReqToDriver' and direction=='retrieve':
    assert current is None and len(x['VAddrs'])==1 and x['Epoch'] is None
    va=x['VAddrs'][0];birth=initial[(x['PID'],va)]['Binding']
    current=dict(width=w,pid=x['PID'],vpn=va//4096,initial_binding=birth,native_epoch=None,native_request_id=x['ID'],admission_record=x['record_id'],admitted_ns=ns,required_accessing_GPUs=x['AccessingGPUs'],classification='stock demand migration; legacy serialized observation; no LIBRA prefetch or retirement claim')
   elif typ=='*protocol.PageMigrationReqToCP' and direction=='send':
    assert current is not None and 'copy_request_id' not in current and x['PageBytes']==4096
    current.update(copy_request_id=x['ID'],source_pa=x['ReadPA'],destination_pa=x['WritePA'],destination_gpu=x['GPU'],copy_submitted_ns=ns,bytes=x['PageBytes'])
   elif typ=='*protocol.PageMigrationRspToDriver' and direction=='retrieve':
    assert current is not None and 'copy_ack_ns' not in current
    current['copy_ack_ns']=ns;current['copy_ack_record']=x['record_id']
   elif typ=='*vm.PageMigrationRspFromDriver' and direction=='send':
    assert current is not None and x['VAddrs']==[current['vpn']*4096] and 'copy_ack_ns' in current
    current['mmu_response_ns']=ns;current['copy_protocol_ns']=ns-current['admitted_ns'];current['copy_phase_ns']=current['copy_ack_ns']-current['copy_submitted_ns'];current['pre_copy_control_ns']=current['copy_submitted_ns']-current['admitted_ns'];current['post_copy_control_ns']=ns-current['copy_ack_ns']
    current['source_frame_reclaimed']=False
    p=final.get(current['vpn']*4096)
    current['final_input_mapping_matches_destination']=None if p is None else p['DeviceID']==current['destination_gpu'] and p['PAddr']==current['destination_pa']
    assert current['final_input_mapping_matches_destination'] is not False
    local.append(current);current=None
 assert current is None and len(local)*4096==r['metrics']['CopyBytes'] and len(local)*64==r['metrics']['CopyPulls']
 free={int(k):v for k,v in r['initial_native_available_pages'].items()}
 for a in local:free[a['destination_gpu']]-=1
 assert free=={int(k):v for k,v in r['dram_capacity']['final_available_pages'].items()}
 ledger+=local
 stats={}
 for field in ['pre_copy_control_ns','copy_phase_ns','post_copy_control_ns','copy_protocol_ns']:
  v=[x[field] for x in local];stats[field]=dict(min=min(v),median=statistics.median(v),max=max(v))
 summaries.append(dict(width=w,stock_demand_copies=len(local),copy_bytes=len(local)*4096,retained_sources=len(local),capacity_accounting_matches=True,times=stats,warning='overlapping operation latencies are not summed as critical-path slowdown'))
(O/'stock-native-ledger.json').write_text(json.dumps(dict(summary=summaries,operations=ledger),indent=2)+'\n')
print(summaries)
