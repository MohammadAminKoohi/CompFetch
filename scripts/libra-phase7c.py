#!/usr/bin/env python3
"""Revalidate opt-in P7C plus all previous gates; never executes PPC actions.

Run from the repository root. Existing result directories are never overwritten.
Complete trace/physical artifacts are saved once; repetitions retain verbose raw
logs including every actual epoch barrier timestamp. No dependencies downloaded.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def hashes():
    paths = sorted(p for module in ("akita", "mgpusim")
                   for p in (ROOT / module).rglob("*")
                   if p.is_file() and (p.suffix == ".go" or p.name in ("go.mod", "go.sum")))
    return {str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()
    out = (ROOT / args.out).resolve()
    out.mkdir(parents=True, exist_ok=False)
    frozen = hashes()
    (out / "source-hashes.json").write_text(json.dumps(frozen, indent=2) + "\n")
    env = os.environ.copy()
    # Do not let a caller's old artifact destinations overwrite earlier evidence.
    for k in list(env):
        if k.startswith("LIBRA_"):
            del env[k]
    overrides = {"GOCACHE": "/tmp/libra-phase0-go-cache", "GOTOOLCHAIN": "local"}
    env.update(overrides)
    commands = []

    def run(label, module, argv, capture=False):
        task_env = env.copy()
        extra = {}
        if capture:
            extra = {"LIBRA_P7_OUT": str(out / "live"), "LIBRA_P2_OUT": str(out / "physical")}
            task_env.update(extra)
        print(label, flush=True)
        start = time.monotonic()
        with (out / (label + ".log")).open("wb") as log:
            proc = subprocess.run(argv, cwd=ROOT / module, env=task_env, stdout=log,
                                  stderr=subprocess.STDOUT, timeout=1200, check=False)
        row = dict(label=label, cwd=str(ROOT / module), argv=argv,
                   environment={**overrides, **extra}, exit_code=proc.returncode,
                   wall_seconds=time.monotonic() - start)
        commands.append(row)
        (out / "commands.json").write_text(json.dumps(commands, indent=2) + "\n")
        if proc.returncode:
            raise SystemExit(f"STOP: {label} failed; raw log preserved")

    base = ["go", "test", "-mod=readonly", "-count=1", "-v"]
    for i in range(1, 6):
        run(f"epochs-live-{i}", "mgpusim", base + ["-run", "^TestP7C", "./research/libra"], capture=i == 1)
    run("epochs-akita-repeat", "akita", ["go", "test", "-mod=readonly", "-count=5", "-v", "-run", "^TestMigrationEpoch|^TestP7C", "./mem/vm/...", "./mem/cache/writearound", "./mem/cache/writeevict", "./mem/cache/writethrough"])
    run("epochs-driver-repeat", "mgpusim", ["go", "test", "-mod=readonly", "-count=5", "-v", "-run", "^TestP7C", "./driver", "./driver/internal", "./timing/cp", "./research/libra/pipeline", "./research/libra/trace"])
    run("old-mmu-tlb-repairs", "akita", base + ["-run", "^TestRepair|^TestDemandVisibility", "./mem/vm/..."])
    run("allocator-b0-rollback", "mgpusim", base + ["-run", "^TestP7B0|^TestRepairR3|^TestRepairR4|^TestP2H", "./driver", "./driver/internal"])
    run("old-integrated-memory-shadow", "mgpusim", base + ["-run", "^TestP2|^TestP3|^TestP7B1|^TestP7[^C]", "./research/libra"])
    run("existing-policy-replay", "mgpusim", base + ["./research/libra/mmp/...", "./research/libra/estimator", "./research/libra/ppc", "./research/libra/pipeline", "./research/libra/trace", "./research/libra/replay", "./research/libra/shadow", "./cmd/libra-replay"])
    run("race-akita", "akita", ["go", "test", "-race", "-mod=readonly", "-count=1", "-v", "-run", "^TestP7C|^TestMigrationEpoch|^TestRepair", "./mem/vm/...", "./mem/cache/writearound", "./mem/cache/writeevict", "./mem/cache/writethrough"])
    run("race-mgpusim", "mgpusim", ["go", "test", "-race", "-mod=readonly", "-count=1", "-v", "-run", "^TestP7C|^TestP7B0|^TestRepairR3", "./research/libra", "./driver", "./driver/internal", "./timing/cp", "./research/libra/trace", "./research/libra/pipeline"])
    # Each full module suite runs separately, uncached with readonly resolution.
    for module in ("akita", "mgpusim"):
        run(module + "-all", module, ["go", "test", "-mod=readonly", "-count=1", "./..."])
    for n in (2, 4):
        run(f"original-fir-{n}", "mgpusim", ["go", "run", "-mod=readonly", "../docs/research-guide/examples/research-baseline-v3/main.go", "-num-gpus", str(n), "-length", "1024", "-page-bits", "12"])
    final = hashes()
    unchanged = frozen == final
    (out / "gate.json").write_text(json.dumps(dict(commands=len(commands), all_exit_zero=all(r["exit_code"] == 0 for r in commands), tested_sources_unchanged=unchanged, core_tests="PASS" if unchanged else "INVALIDATED", overall="PARTIAL: post-control cancellation, moving visibility and physical lifetime remain blocked"), indent=2) + "\n")
    if not unchanged:
        raise SystemExit("Tested source changed during validation")


if __name__ == "__main__":
    main()
