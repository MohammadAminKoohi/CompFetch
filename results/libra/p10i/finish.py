#!/usr/bin/env python3
"""One sequential final gate. Stops on any failed process, seal or assertion."""
import subprocess,sys
from pathlib import Path
from run import OUT
jobs=[['run.py','freeze'],['run.py','small'],['analyze.py','small'],['run.py','pilots'],['analyze.py','pilots'],['causal.py'],['run.py','evaluation'],['analyze.py','evaluation'],['run.py','control'],['control.py'],['validate.py','all'],['validate.py','replay'],['validate.py','control-replay']]
for job in jobs:
 print('BEGIN',job,flush=True)
 subprocess.run([sys.executable,str(OUT/job[0]),*job[1:]],check=True)
 print('PASS',job,flush=True)
