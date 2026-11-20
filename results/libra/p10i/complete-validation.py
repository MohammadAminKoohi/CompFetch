#!/usr/bin/env python3
import subprocess,sys,time
from run import OUT,MODULE,ENV,load,write,check_seal
# All expensive native simulations run after validate.py all has completed.
for stage in ('replay','control-replay'):
 subprocess.run([sys.executable,str(OUT/'validate.py'),stage],check=True)
directory=OUT/'validation-timing';directory.mkdir(exist_ok=True)
argv=['go','test','-mod=readonly','-count=1','-v','-run','^TestP10IOrdinaryDMANativeTiming$',str(OUT/'dma_wait_test.go'),str(OUT/'dma_timing_test.go')]
start=time.monotonic()
with (directory/'native-timing.log').open('w') as log:r=subprocess.run(argv,cwd=MODULE,env=ENV,stdout=log,stderr=subprocess.STDOUT)
write(directory/'command.json',dict(argv=argv,cwd=str(MODULE),exit_code=r.returncode,wall_seconds=time.monotonic()-start));assert r.returncode==0
check_seal()
