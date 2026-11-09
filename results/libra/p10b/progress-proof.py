#!/usr/bin/env python3
"""Compare preserved real quiescence snapshots without changing simulator state."""
import json
from pathlib import Path
O=Path(__file__).resolve().parent
before=O/'before';after=O/'completion-diagnostic';rows=[]
for n,u in [(1,True),(2,True),(4,True),(4,False)]:
 key=f'gpu{n}-unified{str(u).lower()}'
 b=json.loads((before/key/'quiescence.json').read_text());a=json.loads((after/key/'quiescence.json').read_text());v=json.loads((after/key/'verified.json').read_text())
 assert v['correct'] and v['cpu_values']==65536 and all(q['pending']==0 for q in a['queues'])
 assert not a['unresolved_requests'] and a['mmu']['walkingTranslations_length']==a['mmu']['migrationQueue_length']==0 and not a['mmu']['isDoingMigration']
 assert not a['driver']['isCurrentlyHandlingMigrationReq'] and all(a['driver'][x]==0 for x in ['numPagesMigratingACK','numRDMADrainACK','numRDMARestartACK','numRestartACK','numShootDownACK'])
 assert all(x['EndNS']>x['BeginNS'] for x in a['kernels'])
 assert sum(q['pending'] for q in b['queues'])==(1 if u and n>1 else 0)
 rows.append(dict(gpus=n,unified=u,before_pending=sum(q['pending'] for q in b['queues']),after_pending=0,output_values_verified=65536,all_kernels_finished=True,native_idle=True,unresolved=0,after_quiescence_ns=round(a['time_s']*1e9)))
(O/'progress-proof.json').write_text(json.dumps(rows,indent=2)+'\n');print(rows)
