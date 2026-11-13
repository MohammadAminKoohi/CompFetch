#!/usr/bin/env python3
"""Native-action stages joined to original predictions, never policy input."""
from collections import defaultdict
import importlib.util
from run import OUT,load,write
from causal import rows
spec=importlib.util.spec_from_file_location('p10h_stats',OUT/'analyze.py')
a=importlib.util.module_from_spec(spec); spec.loader.exec_module(a)

def inspect(name):
    path=OUT/'pilots'/name; r=load(path/'run.json')
    actions=defaultdict(dict)
    for e in rows(path/'actions.jsonl.gz'):
      d=e.get('Decision')
      if d and d['ID']: actions[d['ID']][e['Stage']]=e
    hist={h['ActionID']:h for h in r['migration_history']}; result=[]; stages=defaultdict(list)
    for id,h in hist.items():
      events=actions[id]; final=events['confirmed']; pred=final['Handoff']['prediction']
      times={k:v*1e9 for k,v in h['Times'].items()}
      sample=dict(action=id,prediction_event=pred['event_id'],prediction_request=pred['request_id'],
        native_request=h['Token']['RequestID'],epoch=h['Token']['Epoch'],token=h['Token'],
        prediction_ns=pred['sim_time_s']*1e9,
        queued_ns=events['queued']['TimeS']*1e9,issued_ns=events['issued']['TimeS']*1e9,
        admission_ns=times['admitted'],native_complete_ns=times['complete'],PPC_confirmation_ns=final['TimeS']*1e9)
      assert sample['prediction_ns']==sample['queued_ns']<=sample['issued_ns']<=sample['admission_ns']<=sample['native_complete_ns']<=sample['PPC_confirmation_ns']
      for label,left,right in [('prediction_to_queue','prediction_ns','queued_ns'),('queue_to_issue','queued_ns','issued_ns'),
        ('issue_to_admission','issued_ns','admission_ns'),('native_complete_to_PPC','native_complete_ns','PPC_confirmation_ns')]:
        stages[label].append(sample[right]-sample[left])
      result.append(sample)
    return dict(stages={k:a.bounds(v) for k,v in stages.items()},actions=result)

if __name__=='__main__':
    write(OUT/'pipeline-costs.json',{n:inspect(n) for n in ['1-global','1-early','1-round-early','1-link4-early']})
