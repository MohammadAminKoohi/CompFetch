#!/usr/bin/env python3
"""Run Phase 2 only; preserve raw failures and return nonzero if any test fails.

No dependency updates, branch changes, simulator edits, or Phase 3 actions.
Use a fresh --out directory on every invocation; existing evidence is refused.
"""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", required=True)
    ap.add_argument("--section", choices=["memory", "timing", "regression", "all"], default="all")
    args = ap.parse_args()
    out = Path(args.out).resolve()
    if out.exists():
        ap.error("output directory exists; choose a fresh path to preserve evidence")
    branch = subprocess.check_output(["git", "branch", "--show-current"], cwd=ROOT, text=True).strip()
    if branch != "LIBRA":
        ap.error(f"require LIBRA checkout; found {branch}")
    out.mkdir(parents=True)
    env = dict(os.environ, GOTOOLCHAIN="local", GOCACHE=os.environ.get("GOCACHE", "/tmp/libra-phase0-go-cache"))
    records = []

    def run(label, cmd, module="mgpusim"):
        runout = out / label
        runenv = dict(env, LIBRA_P2_OUT=str(runout))
        start = time.monotonic()
        with (out / (label + ".log")).open("wb") as log:
            p = subprocess.run(cmd, cwd=ROOT / module, env=runenv, stdout=log, stderr=subprocess.STDOUT)
        record = {"label": label, "argv": cmd, "cwd": str(ROOT / module),
                  "environment": {k: runenv[k] for k in ("GOTOOLCHAIN", "GOCACHE", "LIBRA_P2_OUT")},
                  "exit_code": p.returncode, "wall_seconds": time.monotonic() - start,
                  "stdout_stderr": label + ".log"}
        records.append(record)
        (out / "commands.json").write_text(json.dumps(records, indent=2) + "\n")
        print(label, "exit", p.returncode, flush=True)
        return p.returncode

    def test(label, expression, package="./research/libra"):
        return run(label, ["go", "test", "-mod=readonly", "-count=1", "-run", expression, "-v", package])

    if args.section in ("memory", "all"):
        # Mandatory dependency gates; never run migration after a broken
        # local/remote foundation, or dirty migration after a failed clean move.
        for case in ("A", "B", "C", "D"):
            if test("p2" + case.lower(), "^TestP2" + case + "$"):
                sys.exit(1)
        for case in ("E", "F", "G"):
            test("p2" + case.lower(), "^TestP2" + case + "$")
        test("p2h", "^TestP2H$", "./driver/internal")
        test("p2i", "^TestP2I$")
        # Independent contract stress case, beyond ordinary L2 miss merging.
        test("p2e-mmu-contract", "^TestP2E_MMUQueue$")
    if args.section in ("timing", "all"):
        for i in range(1, 6):
            run(f"fir2-{i}", ["go", "run", "-mod=readonly", "../docs/research-guide/examples/research-baseline-v3/main.go", "-num-gpus", "2", "-length", "1024", "-page-bits", "12"])
        for i in range(1, 6):
            # These are independent single-operation foundations, with
            # deterministic admission and no supplemental MMU injections.
            for case in ("A", "B", "C"):
                test(f"p2{case.lower()}-{i}", "^TestP2" + case + "$")
        for i in range(1, 6):
            label = f"fir-observed-{i}"
            run(label, ["go", "run", "-mod=readonly", "./samples/libra-microbench", "-num-gpus", "2", "-length", "1024", "-page-bits", "12", "-observe", str(out / label)])
    if args.section in ("regression", "all"):
        for module in ("akita", "mgpusim"):
            run(module + "-all", ["go", "test", "-mod=readonly", "-count=1", "./..."], module)
        for n in (2, 4):
            run(f"fir{n}-regression", ["go", "run", "-mod=readonly", "../docs/research-guide/examples/research-baseline-v3/main.go", "-num-gpus", str(n), "-length", "1024", "-page-bits", "12"])
    provenance = {"utc": datetime.datetime.now(datetime.timezone.utc).isoformat(), "branch": branch,
                  "commit": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
                  "git_status": subprocess.check_output(["git", "status", "--porcelain=v1"], cwd=ROOT, text=True),
                  "source_sha256": {str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
                    for pattern in ("mgpusim/research/libra/*.go", "mgpusim/samples/libra-microbench/*.go", "mgpusim/driver/*inspection.go", "mgpusim/driver/internal/libra*.go", "scripts/libra-phase2*.py") for p in ROOT.glob(pattern)}}
    (out / "provenance.json").write_text(json.dumps(provenance, indent=2) + "\n")
    sys.exit(int(any(r["exit_code"] != 0 for r in records)))


if __name__ == "__main__":
    main()
