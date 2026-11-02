#!/usr/bin/env python3
"""P8Q checkpoint-only revalidation; no policy or simulator changes."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[4]
OUT = Path(__file__).resolve().parent
ENV = dict(os.environ, GOCACHE="/tmp/libra-phase0-go-cache", GOTOOLCHAIN="local")
rows = []

def run(label, cwd, argv):
    start = time.monotonic()
    with (OUT / (label + ".log")).open("w") as f:
        p = subprocess.run(argv, cwd=ROOT / cwd, env=ENV, stdout=f, stderr=subprocess.STDOUT)
    rows.append(dict(label=label, cwd=str(ROOT/cwd), argv=argv, exit_code=p.returncode,
                     wall_seconds=time.monotonic()-start,
                     environment={k: ENV[k] for k in ["GOCACHE", "GOTOOLCHAIN"]}))
    (OUT/"extra-commands.json").write_text(json.dumps(rows, indent=2)+"\n")
    print(label, p.returncode, flush=True)
    assert p.returncode == 0, label

run("counter-figure8-race-five", "mgpusim", ["go", "test", "-mod=readonly", "-count=5", "-race", "-v", "-run", "^TestP8Q|TestFigure8|TestDuplicateTriggerAfterMaintenance", "./research/libra/pipeline", "./research/libra/mmp", "./research/libra/ppc", "./research/libra/trace"])
run("source-build", "mgpusim", ["go", "build", "-mod=readonly", "-o", "/tmp/libra-p08r-reviewed", "./samples/libra-performance"])
h = hashlib.sha256(Path("/tmp/libra-p08r-reviewed").read_bytes()).hexdigest()
assert h == json.loads((ROOT/"results/libra/p08q/source-freeze.json").read_text())["binary_sha256"]
(OUT/"source-binary-parity.json").write_text(json.dumps(dict(sha256=h, matches_frozen_p8q=True), indent=2)+"\n")
run("same-stream-shadow-replay", "mgpusim", ["go", "run", "-mod=readonly", "../results/libra/p08q/replay-shadow.go", "../results/libra/p08q/validated/stream-count-shadow-1"])
