#!/usr/bin/env python3
"""Frozen six-mode P9A ablation of the unchanged P8V shared kernel pilot."""
import argparse, concurrent.futures, hashlib, json, os, subprocess, time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--out', type=Path, required=True)
    p.add_argument('--profile', choices=['default','quota32','link-half'], default='default', help='non-default profiles are separate three-trial sensitivities')
    a = p.parse_args(); out = a.out.resolve(); out.mkdir(exist_ok=False)
    env = dict(os.environ, GOCACHE='/tmp/libra-phase0-go-cache', GOTOOLCHAIN='local', GOMAXPROCS='2')
    binary = '/tmp/libra-p09a-' + out.name
    build = ['go', 'build', '-mod=readonly', '-o', binary, './samples/libra-performance']
    with (out/'build.log').open('w') as log:
        subprocess.run(build, cwd=ROOT/'mgpusim', env=env, stdout=log, stderr=subprocess.STDOUT, check=True)
    digest = lambda path: hashlib.sha256(path.read_bytes()).hexdigest()
    sha = digest(Path(binary))
    freeze = {str(p.relative_to(ROOT)): digest(p) for m in ['akita', 'mgpusim'] for p in (ROOT/m).rglob('*.go')}
    (out/'source-freeze.json').write_text(json.dumps(dict(binary_sha256=sha, files=freeze, build=build,
        head=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip(),
        environment={k: env[k] for k in ['GOCACHE', 'GOTOOLCHAIN', 'GOMAXPROCS']}), indent=2)+'\n')
    modes = ['off', 'visibility', 'count-shadow', 'count-pte', 'count-migrate', 'count-combined'] if a.profile=='default' else ['off','visibility','count-combined']
    trials=5 if a.profile=='default' else 3
    jobs = [(mode, trial, True) for trial in range(1, trials+1) for mode in modes[trial-1:]+modes[:trial-1]]
    # Independent observer-disabled controls, same binary and workload.
    if a.profile=='default':jobs += [(mode, 0, False) for mode in ['off', 'count-combined']]
    (out/'predeclared-jobs.json').write_text(json.dumps(jobs, indent=2)+'\n')

    def one(job):
        mode, trial, audit = job; name = f'{mode}-{trial}' if audit else f'{mode}-observer-off'
        dest = out/name; assert digest(Path(binary)) == sha
        cmd = [binary, '-shared-handoff', '-length', '32768', '-unified', '-epoch-visibility',
               '-mode', mode, '-counter-lookups='+str(mode.startswith('count-')).lower(),
               '-capture='+str(trial == 1 or not audit).lower(), '-causal-audit='+str(audit).lower(), '-out', str(dest)]
        quota=32<<20 if a.profile=='quota32' else 0; link=4 if a.profile=='link-half' else 0
        if quota:cmd+=['-gpu-quota-bytes',str(quota)]
        if link:cmd+=['-link-cycles',str(link)]
        begin = time.monotonic()
        with (out/(name+'.log')).open('w') as log:
            result = subprocess.run(cmd, cwd=ROOT/'mgpusim', env=env, stdout=log, stderr=subprocess.STDOUT, timeout=600)
        command = dict(label=name, argv=cmd, cwd=str(ROOT/'mgpusim'), exit_code=result.returncode, wall_seconds=time.monotonic()-begin)
        assert result.returncode == 0, command
        r = json.load(open(dest/'run.json')); c = json.load(open(dest/'config.json'))
        assert r['correct'] and r['complete'] and r['synthetic_triggers'] == 0
        assert len(r['metrics']['Kernels']) == 288 and r['verified_shared_floats'] == 294912 and r['cu_completed_logical_requests'] == 96768
        assert c['remote_cost_ns'] == 370 and c['migration_cost_ns'] == 4648 and c['maintenance_period_ns'] == 0
        assert c['gpu_quota_bytes'] == quota and c['pcie_link_cycles'] == link and c['page_bytes'] == 4096
        if audit: assert r['causal_audit']['complete'] and r['causal_audit']['records'] > 0
        else: assert 'causal_audit' not in r
        e = r.get('executor') or {}; n = len(r.get('migration_history') or [])
        assert n == e.get('Migrations', 0) and r['metrics']['CopyBytes'] == (32 if mode == 'off' else n)*4096
        for h in r.get('migration_history') or []:
            assert h['Stage'] == 'complete' and h['SourceRetained'] and h['Committed']['IsPinned']
        row = dict(directory=name, mode=mode, trial=trial, audit=audit, profile=a.profile, workload_ns=r['workload_end_ns'],
            end_to_end_ns=r['total_end_to_end_ns'], kernel_span_ns=r['kernel_span_ns'], initialization_ns=r['initialization_end_ns'],
            engine_events=r['metrics']['EngineEvents'], rdma_requests=r['metrics']['RemoteRequests'],
            rdma_bytes=r['metrics']['RemoteBytes'], pmc_bytes=r['metrics']['CopyBytes'], migrations=n,
            cu_attempts=r['cu_requests'], cu_replayed=r['cu_replayed_attempts'], cu_logical=r['cu_completed_logical_requests'],
            completed_local=r['completed_local_owner_data_demands'], completed_remote=r['completed_remote_owner_data_demands'],
            executor=e, ppc=r.get('ppc'), output_sha256=r['output_sha256'])
        identity = (c['initial_mappings'], r['output_sha256'])
        return command, row, identity

    commands = []; rows = []; identity = None
    # Independent OS processes; each simulator remains the same serial engine.
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        for i in range(0, len(jobs), 2):
            for command, row, native_identity in list(pool.map(one, jobs[i:i+2])):
                commands.append(command); rows.append(row)
                if identity is None: identity = native_identity
                assert identity == native_identity, 'changed initial placement or useful outputs'
                (out/'commands.json').write_text(json.dumps(commands, indent=2)+'\n')
                (out/'measurements.json').write_text(json.dumps(rows, indent=2)+'\n')
                print(len(rows), len(jobs), row['directory'], row['workload_ns'], flush=True)
    assert all(digest(ROOT/f) == h for f, h in freeze.items()), 'source changed during cohort'
    (out/'verified.json').write_text(json.dumps(dict(runs=len(rows), primary_trials=30 if a.profile=='default' else 0, observer_controls=2 if a.profile=='default' else 0,
        profile=a.profile, source_frozen=True, binary_sha256=sha, matched_placement_and_outputs=True), indent=2)+'\n')


if __name__ == '__main__': main()
