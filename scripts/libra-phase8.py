#!/usr/bin/env python3
"""Run bounded active-pilot validation; never runs a paper evaluation.

Existing modules/dependencies are used read-only. Each subprocess has its exact
command, environment, exit status and raw log recorded. Tagged future-capability
tests intentionally fail while their corresponding safety mechanism is absent.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser(description=__doc__)
p.add_argument("--out", required=True)
p.add_argument("--final", action="store_true")
p.add_argument("--lifecycle", action="store_true")
args = p.parse_args()
out = Path(args.out).resolve()
out.mkdir(parents=True, exist_ok=True)
env = dict(os.environ, GOCACHE="/tmp/libra-phase0-go-cache", GOTOOLCHAIN="local")
commands = []


def run(label, module, argv, expected=0, capture=False):
    callenv = dict(env)
    if capture:
        callenv["LIBRA_P8_OUT"] = str(out / label)
    start = time.monotonic()
    with (out / (label + ".log")).open("w") as log:
        r = subprocess.run(argv, cwd=ROOT / module, env=callenv,
                           stdout=log, stderr=subprocess.STDOUT)
    row = dict(label=label, cwd=str(ROOT / module), argv=argv,
               environment={k: callenv[k] for k in
                            ["GOCACHE", "GOTOOLCHAIN", "LIBRA_P8_OUT"]
                            if k in callenv},
               exit_code=r.returncode, expected_exit=expected,
               wall_seconds=time.monotonic() - start)
    commands.append(row)
    (out / "commands.json").write_text(json.dumps(commands, indent=2) + "\n")
    print(label, r.returncode, flush=True)
    if r.returncode != expected:
        raise SystemExit("Unexpected result: " + label)


go = ["go", "test", "-mod=readonly", "-count=1"]
run("native-capacity", "mgpusim", go + ["-v", "-run", "^TestP8CapacityInspection$", "./driver/internal"])
run("native-service", "akita", go + ["-v", "-run", "^TestP8BMappingServiceCapacity$", "./mem/vm/mmu"])
run("active-race", "mgpusim", go + ["-race", "-v", "-run", "^TestP8", "./research/libra"], capture=True)
if args.final:
    for i in range(1, 6):
        run(f"active-repeat-{i}", "mgpusim", go + ["-v", "-run", "^TestP8", "./research/libra"], capture=True)
    run("mmu-race", "akita", go + ["-race", "./mem/vm/..." ])
    run("driver-race", "mgpusim", go + ["-race", "./driver", "./driver/internal", "./benchmarks/mccl"])
run("akita-all", "akita", go + ["./..."])
run("mgpusim-all", "mgpusim", go + ["./..."])
for n in [2, 4]:
    for i in range(1, (6 if args.final else 2)):
        run(f"fir-{n}-{i}", "mgpusim", ["go", "run", "-mod=readonly", "../docs/research-guide/examples/research-baseline-v3/main.go", "-num-gpus", str(n), "-length", "1024", "-page-bits", "12"])
if args.lifecycle:
    for name in ["TestP8FRequireRetiredPhysicalReferences", "TestP8FRequireRepeatedMigration", "TestP8FRequirePostControlRecovery"]:
        run(name, "mgpusim", go + ["-tags=libra_active_lifecycle_experimental", "-v", "-run", "^" + name + "$", "./research/libra"], expected=1, capture=True)
(out / "gate.json").write_text(json.dumps({
    "command_expectations_met": True,
    "prototype_gate": "bounded actual mapping and one-shot migration",
    "full_phase8": False,
    "lifecycle_tests": "expected failures are BLOCKED capabilities, not PASS implementations" if args.lifecycle else "not selected",
}, indent=2) + "\n")
