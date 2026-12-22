#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
mkdir -p "$ROOT_DIR/results"

if ! command -v yosys >/dev/null 2>&1; then
    echo "INFO: yosys is not installed on this machine; skipping gate-level synthesis."
    echo "      Run on a host with yosys (or openroad/dc) to replace structural estimates in REPORT.md."
    exit 0
fi

(cd "$ROOT_DIR" && yosys -s synth/synth.ys | tee results/yosys_synth.log)
