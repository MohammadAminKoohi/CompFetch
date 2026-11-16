#!/bin/bash
set -euo pipefail
python3 results/libra/p10n/score.py pilots > results/libra/p10n/pilot-scoring.log 2>&1
python3 results/libra/p10n/investigate.py > results/libra/p10n/investigation.log 2>&1
python3 results/libra/p10n/run.py evaluation > results/libra/p10n/evaluation-progress.log 2>&1
python3 results/libra/p10n/control.py > results/libra/p10n/control-progress.log 2>&1
python3 results/libra/p10n/validate.py > results/libra/p10n/validation-progress.log 2>&1
python3 results/libra/p10n/score.py evaluation > results/libra/p10n/evaluation-scoring.log 2>&1
