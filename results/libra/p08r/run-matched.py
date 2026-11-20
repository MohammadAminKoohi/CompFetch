#!/usr/bin/env python3
"""Three fresh matched repetitions of the unchanged P8Q workload, no tuning."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

root = Path(__file__).resolve().parents[3]
out = root / 'results/libra/p08r/matched'
out.mkdir(exist_ok=False)
binary = '/tmp/libra-p08r-reviewed'
digest = hashlib.sha256(Path(binary).read_bytes()).hexdigest()
assert digest == json.loads((root/'results/libra/p08q/source-freeze.json').read_text())['binary_sha256']
env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local')
commands, rows = [], []
base = None
for trial in range(1, 4):
    modes = ['off', 'visibility', 'count-shadow', 'count-pte']
    modes = modes[trial-1:] + modes[:trial-1]
    for mode in modes:
        label = f'{mode}-{trial}'
        assert hashlib.sha256(Path(binary).read_bytes()).hexdigest() == digest
        argv = [binary, '-mode', mode, '-length', '65536', '-stream', '-capture=false', '-out', str(out/label)]
        start = time.monotonic()
        with (out/(label+'.log')).open('w') as f:
            p = subprocess.run(argv, cwd=root/'mgpusim', env=env, stdout=f, stderr=subprocess.STDOUT)
        commands.append(dict(label=label, argv=argv, cwd=str(root/'mgpusim'), exit_code=p.returncode, wall_seconds=time.monotonic()-start, binary_sha256=digest))
        (out/'commands.json').write_text(json.dumps(commands,indent=2)+'\n')
        assert p.returncode == 0, label
        r = json.loads((out/label/'run.json').read_text())
        cfg = json.loads((out/label/'config.json').read_text())
        assert r['complete'] and r['correct'] and r['synthetic_triggers'] == 0
        assert r['cu_requests'] == r['cu_completed_logical_requests'] == 319488
        assert r['metrics']['CopyBytes'] == r['metrics']['CopyPulls'] == 0
        state = (r['output_sha256'], cfg['initial_mappings'])
        if base is None: base = state
        assert base == state
        rows.append(dict(trial=trial, mode=mode, time_ns=r['workload_end_ns'], kernel_span_ns=r['kernel_span_ns'], initialization_ns=r['initialization_end_ns'], remote_requests=r['metrics']['RemoteRequests'], remote_bytes=r['metrics']['RemoteBytes'], map_completions=r.get('executor',{}).get('MapCompleted',0), migration_bytes=r['metrics']['CopyBytes'], useful_timely_maps=sum(u['speculative'] and u['timely_before_first_demand'] for u in (r['operation_uses'] or []))))
        (out/'measurements.json').write_text(json.dumps(rows,indent=2)+'\n')
        print(label, rows[-1], flush=True)
(out/'identity.json').write_text(json.dumps(dict(binary_sha256=digest,checkpoint=subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip(),identical_initial_states_and_outputs=True,prior_source_frozen=True),indent=2)+'\n')
