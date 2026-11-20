#!/usr/bin/env python3
"""Final source-sealed references and explicit capability classifications."""
from run import OUT, load, check_seal, write
from validate import execute
seal=check_seal()
wanted={'fir-2','fir-4','retire-repeat','recovery-blocked','routing-blocked','AT-native-send-fence','replay-boundary'}
jobs=[j for j in load(OUT/'validation-plan.json') if j['name'] in wanted]
execute(OUT/'validation-accepted',jobs)
check_seal()
write(OUT/'validation-accepted'/'PASS.json',dict(binary_sha256=seal,expected_blocked=['general_post_control_recovery','full_aperture_routing']))
