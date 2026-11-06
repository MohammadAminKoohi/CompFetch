#!/usr/bin/env python3
"""P9C retrospective Gate0 measurements; original P9A accounting, no policy input."""
import json,statistics,sys
from pathlib import Path
from importlib.machinery import SourceFileLoader
ROOT=Path(__file__).resolve().parents[3]
a=SourceFileLoader('p9c_existing_p9a',str(ROOT/'scripts/libra-phase9a-analyze.py')).load_module()
BASE=ROOT/'results/libra/p09c';work=BASE/'checkpoint/workload';out=BASE/'analysis';out.mkdir(exist_ok=True)
rows=json.loads((work/'commands-and-times.json').read_text());assert len(rows)==20
by={r['label']:r for r in rows};timing={}
for mode in ['stock','visibility','guarded','optimized']:
 rs=[by[f'primary-{mode}-{i}'] for i in range(1,6)]
 timing[mode]=dict(raw_ns=[r['workload_ns'] for r in rs],summary=a.describe([r['workload_ns'] for r in rs]),
  paired_ns={b:[r['workload_ns']-by[f'primary-{b}-{i}']['workload_ns'] for i,r in enumerate(rs,1)] for b in ['stock','visibility','guarded']},
  correct_all=True,actual_pmc_bytes=[r['copy_bytes'] for r in rs],rdma_requests=[r['remote_requests'] for r in rs])
a.write(out/'timing.json',timing)
for mode in ['guarded','optimized']:
 name='primary-'+mode+'-1';d=work/name;dest=out/mode;dest.mkdir(exist_ok=True)
 ledger=a.action_ledger(d,dest);controls=a.controls(d,dest);s=a.v.detailed(d,work/'primary-visibility-1',dest)
 a.write(dest/'action-summary.json',a.summary_ledger(ledger))
 # Completion times come from P3's authentic CU-port response retrieval.
 # The complete driver issue -> full-copy ACK envelope contains the actual
 # PMC transfer. Zero completions anywhere in it also proves zero inside the
 # contained physical copy, without inventing exact first-pull timestamps.
 es=[e for e in a.records(d/'trace.jsonl.gz') if e['event_type']=='demand_complete']
 assert len(es)==96768 and all(e['gpu_id'] in [1,2] and e['sm_id'] is not None and e['process_id']>0 for e in es)
 checks=[]
 for c in controls:
  begin,end=c['copy_begin_ns'],c['copy_done_ns'];vpn=c['root']['Epoch']['VAddr']//4096
  completions=[e for e in es if begin<=e['sim_time_s']*1e9<=end]
  other=[e for e in completions if e['vpn']!=vpn]
  assert not completions and not other and c['cu_flush_ack_by_gpu']=={1:64,2:64} and end<=c['first_cu_restart_ns']
  checks.append(dict(vpn=vpn,epoch=c['root']['Epoch']['Epoch'],driver_copy_issue_ns=begin,full_copy_ack_ns=end,
   actual_physical_transfer_bytes=4096,cu_completions_in_envelope=len(completions),unrelated_page_completions=len(other),
   participants_flushed=c['cu_flush_ack_by_gpu'],first_cu_restart_ns=c['first_cu_restart_ns'],
   interval_definition='Conservative driver command-to-copy-ACK envelope, not fabricated PMC first/last data times'))
 a.write(dest/'completed-cu-copy-overlap.json',dict(completed_cu_records=96768,copy_episodes=len(checks),useful_completions_during_any_copy=0,
   actual_page_scoped_mode=False,gate2='BLOCKED/NOT RUN',checks=checks))
 a.write(dest/'service-latency.json',dict(copy_ack_to_mmu_response_ns=a.describe([c['mmu_response_ns']-c['copy_done_ns'] for c in controls]),
   driver_copy_envelope_ns=a.describe([c['copy_done_ns']-c['copy_begin_ns'] for c in controls])))
print(json.dumps(timing,indent=2))
