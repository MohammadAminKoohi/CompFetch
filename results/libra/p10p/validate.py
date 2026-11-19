import json,os,pathlib,subprocess,time,sys
O=pathlib.Path(__file__).resolve().parent; R=O.parents[2]
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2',GOMEMLIMIT='8GiB')
jobs=json.loads((R/'results/libra/p10n/validation/commands.json').read_text())
jobs += [dict(name='P10O-native-launch-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=3','-timeout=10m','-v','-run','^TestP10ONativePreparedKernelDuringMigration$','./samples/libra-performance'],expected_exit=0),dict(name='P10O-driver-launch-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=5','-run','^TestP10O','./driver'],expected_exit=0)]
jobs += [dict(name='NoC-admission-race',cwd=str(R/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=20','-run','^TestP10OEndpoint','./noc/networking/switching'],expected_exit=0),dict(name='NoC-full-race',cwd=str(R/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=1','./noc/...'],expected_exit=0)]
jobs += [dict(name='P10P-mapping-window-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=5','-timeout=10m','-run','^TestP10P','./research/libra/active'],expected_exit=0),dict(name='P10P-independent-cost-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=3','-timeout=10m','-run','^TestP10PIndependentNativeServiceCosts$','./research/libra'],expected_exit=0)]
jobs += [dict(name='P10P-waiter-lifetime-race',cwd=str(R/'akita'),argv=['go','test','-p=1','-mod=readonly','-race','-count=10','-run','^TestP10P|^TestP8SPendingDemandMapAndStaleGrant$','./mem/vm','./mem/vm/mmu','./mem/vm/tlb'],expected_exit=0),dict(name='P10P-native-join-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=5','-timeout=10m','-run','^TestP10P.*(Join|Grant)','./research/libra'],expected_exit=0)]
jobs += [dict(name='P10P-mutated-wire-guard-race',cwd=str(R/'mgpusim'),argv=['go','test','-p=1','-mod=readonly','-race','-count=10','-timeout=10m','-run','^TestP8BNativeIdentityAndDuplicateGuards/moving_page$','./research/libra'],expected_exit=0)]
safe={'akita-all','algorithms-race','cold-allocation-race','vm-cache-repair-race','CU-retry-race','replay-boundary','AT-native-send-fence','early-VM-cache-race','remote-cache-race-final','memory-components-race','DRAM-race','GPU-page-register-race','selective-cache-parent-race'}
safe|={'NoC-admission-race','NoC-full-race'}
# No complete-GPU fixture is admitted alongside a large application process.
jobs=[x for x in jobs if not x['name'].startswith('replay-') or x['name']=='replay-boundary']
if len(sys.argv)>1 and sys.argv[1]=='components':jobs=[x for x in jobs if x['name'] in safe]
f=O/'validation';f.mkdir(exist_ok=True);j=f/'commands.json';done=json.loads(j.read_text()) if j.exists() else []
def check_expected_failure(x):
 if x['expected_exit']!=1:return
 text=(f/(x['name']+'.log')).read_text()
 assert 'build failed'not in text and 'panic:'not in text
 expected={'recovery-blocked':['BLOCKED: no post-control recovery/cancellation'], 'routing-blocked':['routes bank2, expected GPU1','routes bank3, expected GPU2']}
 assert all(s in text for s in expected[x['name']]),'unsupported classification changed: '+x['name']
for x in jobs:
 old=next((y for y in done if y['name']==x['name']),None)
 if old:
  assert old['exit_code']==old['expected_exit'], 'preserve and resolve failed validation before resuming: '+x['name']
  check_expected_failure(x)
  continue
 t=time.monotonic()
 with (f/(x['name']+'.log')).open('w') as log:p=subprocess.run(x['argv'],cwd=x['cwd'],env=env,stdout=log,stderr=subprocess.STDOUT)
 done.append({k:x[k] for k in ('name','cwd','argv','expected_exit')}|dict(exit_code=p.returncode,wall_s=time.monotonic()-t));j.write_text(json.dumps(done,indent=2)+'\n');print(x['name'],p.returncode,flush=True)
 assert p.returncode==x['expected_exit']
 check_expected_failure(x)
