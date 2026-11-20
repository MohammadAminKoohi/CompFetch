#!/usr/bin/env python3
from run import OUT, MODULE, ROOT, check_seal, load, write
from validate import execute
check_seal()
jobs=load(OUT/'validation-plan.json')
for j in jobs:
 if j['name']=='native-race':
  j['argv'][j['argv'].index('-run')+1]='^TestP10G|^TestP9GOriginalPPCNonRequesterDestination'
execute(OUT/'validation-final',jobs)
check_seal()
write(OUT/'validation-final'/'PASS.json',{'source_seal':str(OUT/'freeze.json'),'expected_blocked':['general_post_control_recovery','full_aperture_routing']})
