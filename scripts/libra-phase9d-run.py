#!/usr/bin/env python3
"""Fixed P9D Transpose cohort; original components, no policy/input search."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
ap = argparse.ArgumentParser(description=__doc__)
ap.add_argument("--out", type=Path, required=True)
args = ap.parse_args()
out = args.out.resolve()
out.mkdir(parents=True, exist_ok=False)
env = dict(os.environ, GOCACHE="/tmp/libra-phase0-go-cache", GOTOOLCHAIN="local", GOMAXPROCS="2")
binary = out / "pilot"
subprocess.run(["go", "build", "-mod=readonly", "-o", str(binary), "./samples/libra-performance"], cwd=ROOT/"mgpusim", env=env, check=True)

def hashes():
    return {str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
            for module in ["akita", "mgpusim"] for p in sorted((ROOT/module).rglob("*.go"))}

freeze = hashes()
(out/"freeze.json").write_text(json.dumps(dict(head=subprocess.check_output(["git","rev-parse","HEAD"], cwd=ROOT, text=True).strip(), go=freeze, binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest()),indent=2)+"\n")
modes = ["off", "visibility", "count-shadow", "count-pte", "count-migrate", "count-combined"]
jobs = [(trial, mode) for trial in range(1,6) for mode in modes[(trial-1)%6:]+modes[:(trial-1)%6]]
(out/"predeclared-jobs.json").write_text(json.dumps(dict(width=256, trials=5, modes=modes, jobs=jobs, counter_threshold=4, maintenance_ns=0, capacities="original4GiB", network="original ideal", costs_ns=[370,4648]),indent=2)+"\n")
rows=[]
initial=output=None
for trial,mode in jobs:
    name=f"{mode}-{trial}"
    argv=[str(binary),"-transpose-width","256","-mode",mode,"-counter-lookups="+str(mode.startswith("count-")).lower(),"-restart-overlap="+str(mode!="off").lower(),"-out",str(out/name)]
    start=time.monotonic()
    with (out/(name+".log")).open("w") as log:
        r=subprocess.run(argv,cwd=ROOT/"mgpusim",env=env,stdout=log,stderr=subprocess.STDOUT)
    row=dict(directory=name,mode=mode,trial=trial,argv=argv,cwd=str(ROOT/"mgpusim"),environment={k:env[k] for k in ["GOCACHE","GOTOOLCHAIN","GOMAXPROCS"]},exit_code=r.returncode,wall_seconds=time.monotonic()-start)
    rows.append(row)
    (out/"commands.json").write_text(json.dumps(rows,indent=2)+"\n")
    assert r.returncode==0,name
    run=json.loads((out/name/"run.json").read_text());cfg=json.loads((out/name/"config.json").read_text())
    assert run["correct"] and run["complete"] and run["synthetic_triggers"]==0
    assert run["verified_transpose_values"]==65536 and run["cu_completed_logical_requests"]==9216
    assert run["cu_replayed_attempts"]==0 and not run["unfinished_cu_requests"]
    assert run["metrics"]["CopyBytes"]==run["metrics"]["CopyPulls"]==0
    if initial is None: initial,output=cfg["initial_mappings"],run["output_sha256"]
    assert initial==cfg["initial_mappings"] and output==run["output_sha256"],"unmatched placement/output"
    assert len(run["metrics"]["Kernels"])==2 and {k["GPU"] for k in run["metrics"]["Kernels"]}=={1,2}
    assert all(k["EndNS"]>k["BeginNS"] for k in run["metrics"]["Kernels"])
    row.update(total_ns=run["total_end_to_end_ns"],kernel_end_ns=run["workload_end_ns"],remote=run["metrics"]["RemoteRequests"],copy_bytes=run["metrics"]["CopyBytes"])
    (out/"commands.json").write_text(json.dumps(rows,indent=2)+"\n")
    assert freeze==hashes(),"Go sources changed during cohort"
    print(name,row["total_ns"],flush=True)
(out/"verified.json").write_text(json.dumps(dict(runs=30,source_frozen=True,matched_placement=True,matched_reference_output=True,real_kernels_per_run=2,logical_completions_per_run=9216,stock_unified=False,physical_migration_eligibility="BLOCKED for original non-unified pages; guard preserved"),indent=2)+"\n")
