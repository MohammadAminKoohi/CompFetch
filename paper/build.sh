#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

PY="python3"
if ! "$PY" -c "import matplotlib" >/dev/null 2>&1; then
  for cand in /opt/homebrew/bin/python3.14 /opt/homebrew/bin/python3.13 /opt/homebrew/bin/python3.12 /opt/homebrew/bin/python3; do
    if [ -x "$cand" ] && "$cand" -c "import matplotlib" >/dev/null 2>&1; then
      PY="$cand"
      break
    fi
  done
fi

"$PY" generate_figures.py
tectonic main.tex
