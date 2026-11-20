"""Compact accepted-cohort totals, preserving every completed denominator."""
import collections,statistics,csv,subprocess,hashlib,gzip,json
from run import OUT,ROOT,load,write,check_seal,sha
seal=check_seal();gate=load(OUT/'evaluation/PASS.json')
assert gate['matched'] and gate['runs']==15 and gate['binary_sha256']==seal
measurements=load(OUT/'evaluation-analysis/measurements.json');assert len(measurements)==15
assert all(x['actual_vector_issuing_CUs_per_GPU']=={str(g):64 for g in (1,2,3,4)}for x in measurements)
cases={}
for case in ('uncacheable-visibility','uncacheable-tier1-selective','uncacheable-gpu-selective'):
    z=[x for x in measurements if x['case']==case];assert len(z)==5
    sums={k:sum(x[k] for x in z)for k in ('completed_migrations','source_releases','repeated_moves','predictions','known_initiating','known_requester_decisions')}
    assert sums['completed_migrations']==sums['source_releases']
    fractions={}
    for k in ('unique_accuracy','instance_accuracy','pte_accuracy','data_accuracy','page_coverage','access_coverage'):
        n=sum(x[k]['numerator']for x in z);d=sum(x[k]['denominator']for x in z)
        fractions[k]=dict(numerator=n,denominator=d,fraction=n/d if d else None)
    traffic={k:sum(x['traffic'][k]for x in z)for k in ('RemoteRequests','RemoteBytes','RDMAWireBytes','PMCWireBytes','CopyBytes','CopyPulls')}
    ppc={k:sum(x['ppc'][k]for x in z)for k in (z[0]['ppc']or{})}
    assert ppc.get('Pending',0)==ppc.get('Waiting',0)==0
    reasons=collections.Counter()
    for x in z:
        for d in x['decision_reasons']:reasons[d['action'],d['reason']]+=d['count']
    roles=collections.Counter()
    for x in z:roles.update(x['migration_roles'])
    cases[case]=dict(raw_ns=[x['complete_ns']for x in z],median_ns=statistics.median(x['complete_ns']for x in z),pooled=sums,metrics=fractions,traffic=traffic,ppc=ppc,migration_roles=dict(roles),decision_reasons=[dict(action=a,reason=b,count=v)for(a,b),v in sorted(reasons.items())])
base=cases['uncacheable-visibility']['median_ns']
for c in cases.values():
    c['speedup_vs_matched_visibility']=base/c['median_ns'];c['elapsed_change_percent']=100*(c['median_ns']/base-1)
write(OUT/'accepted-summary.json',dict(pass_=True,binary_sha256=seal,measurements=15,workload='fir-bank2-length65536',hardware='original R9 geometry, opt-in remote no-retention, fixed370/4648ns PPC costs',cases=cases,conventional_recall='undefined: independent horizon/FN population not established',performance_attribution='active versus same-memory visibility; no cross-executable or cross-input pooling'))
# Derived physical/outcome interpretation retains all failures and real reuse;
# it supplies no input to the already completed native executions.
interpretation={}
for case in ('uncacheable-tier1-selective','uncacheable-gpu-selective'):
    failures=collections.Counter();eligibility=collections.Counter();reused=[];pergpu=collections.defaultdict(collections.Counter)
    for row in measurements:
        if row['case']!=case:continue
        p=OUT/'evaluation'/row['name'];r=load(p/'run.json');cfg=load(p/'config.json')
        initial={(x['Page']['PID'],x['Page']['VAddr']):x['Page']for x in cfg['initial_mappings']};released={}
        for h in r['migration_history']:
            k=h['Token'];dst=k['DestinationGPU'],h['Committed']['PAddr']
            if dst in released:
                prev=released.pop(dst);assert prev['release']<=h['Times']['reserved']
                reused.append(dict(run=row['name'],GPU=dst[0],PA=dst[1],previous=prev,current=k))
            released[k['SourceGPU'],k['SourcePA']]=dict(allocation=k['Allocation'],release=h['Times']['source_released'])
        for gpu,c in row['traffic']['PerGPU'].items():pergpu[gpu].update(c)
        with gzip.open(p/'actions.jsonl.gz','rt')as f:
            for line in f:
                a=json.loads(line)
                if a['Stage']!='rejected':continue
                why=a.get('Failure')or(a.get('Response')or{}).get('Failure');failures[why]+=1
                if why=='unsupported_or_conflicting_migration':
                    q=a['Request'];page=initial[q['PID'],q['VAddr']]
                    eligibility['unified_conflict'if page['Unified']else'stationary_non_unified']+=1
    interpretation[case]=dict(rejected_native_actions=dict(failures),eligibility=dict(eligibility),actual_frame_reuse=reused,per_GPU_physical_and_logical_traffic={g:dict(v)for g,v in sorted(pergpu.items())})
write(OUT/'cohort-native-interpretation.json',interpretation)
tests=load(OUT/'validation/commands.json');assert len(tests)==29 and all(x['exit_code']==x['expected_exit']for x in tests)
replay=load(OUT/'replay-checks.json');assert len(replay)==2 and all(all(x['checks'].values())and x['pass']for x in replay.values())
assert load(OUT/'control/PASS.json')['runs']==5
control_accounting=load(OUT/'control/native-accounting.json')
assert control_accounting['binary_sha256']==seal and control_accounting['runs']==5 and all(v for k,v in control_accounting.items()if k not in ('binary_sha256','runs'))
package_counts={}
for module in ('akita','mgpusim'):
    lines=(OUT/'validation'/(module+'-all.log')).read_text().splitlines()
    assert not any(s.startswith('FAIL')for s in lines)
    package_counts[module]=sum(s.startswith('ok ')or s.startswith('ok\t')for s in lines)
write(OUT/'validation/PASS.json',dict(commands=len(tests),all_expected_outcomes=True,full_suites=package_counts,expected_BLOCKED=['general post-control recovery','full-aperture routing']))
write(OUT/'acceptance.json',dict(classification='PASS',binary_sha256=seal,checkpoint_P10N=load(OUT/'freeze.json')['checkpoint'],pilots=3,matched_measurements=15,full_suites=package_counts,validation_commands=29,exact_full_state_replays=2,actual_learning_ways=[0,1],all64CUs_per_GPU=True,outputs_per_run=786432,logical_roots_per_run=1916928,algorithms_and_hardware_constants_unchanged=True,native_transport_progress_corrected=True,global_Tier1_R9_default=True,Phase3='PARTIAL',blocked=['general post-control recovery','full-aperture routing']))
with (OUT/'measurements.csv').open('w',newline='')as f:
    cols=['name','case','repetition','complete_ns','completed_migrations','source_releases','remote_requests','copy_bytes','candidate_correct','candidate_total','data_useful','data_completed','PTE_used','PTE_completed']
    writer=csv.DictWriter(f,fieldnames=cols);writer.writeheader()
    for x in measurements:writer.writerow(dict(name=x['name'],case=x['case'],repetition=x['repetition'],complete_ns=x['complete_ns'],completed_migrations=x['completed_migrations'],source_releases=x['source_releases'],remote_requests=x['traffic']['RemoteRequests'],copy_bytes=x['traffic']['CopyBytes'],candidate_correct=x['unique_accuracy']['numerator'],candidate_total=x['unique_accuracy']['denominator'],data_useful=x['data_accuracy']['numerator'],data_completed=x['data_accuracy']['denominator'],PTE_used=x['pte_accuracy']['numerator'],PTE_completed=x['pte_accuracy']['denominator']))
# Compact joins retain the population matrices; full per-event ledgers remain
# available locally and are content-hashed without adding bulk to Git.
compact={}
for kind in ('tier1','gpu'):
    name='1-uncacheable-'+kind+'-selective'
    learn=load(OUT/'learning'/(name+'.json'));pred=load(OUT/'candidates'/(name+'.json'));policy=load(OUT/'candidates'/(name+'-policy.json'))
    compact[kind]=dict(learning={k:v for k,v in learn.items()if k!='learning_receipts'},candidate_classification={k:v for k,v in pred.items()if k!='candidates'},candidate_decisions={k:v for k,v in policy.items()if k!='all_original_and_resumed_candidate_decisions'})
write(OUT/'pilot-population-summary.json',compact)
raw=[]
for stage in ('pilots','evaluation','control'):
    for p in sorted((OUT/stage).rglob('*')):
        if not p.is_file()or (p.suffix!='.gz'and p.name not in ('run.json','config.json','memory-profile.json','workload.json')):continue
        h=hashlib.sha256()
        with p.open('rb')as f:
            for block in iter(lambda:f.read(1024*1024),b''):h.update(block)
        raw.append(dict(path=str(p.relative_to(ROOT)),bytes=p.stat().st_size,sha256=h.hexdigest()))
write(OUT/'raw-evidence-manifest.json',dict(binary_sha256=seal,files=raw,disposition='Retained local raw data; excluded from Git review paths'))
source=subprocess.check_output(['git','diff','--name-only','--','mgpusim','akita'],cwd=ROOT,text=True).splitlines()
source+=['akita/noc/networking/switching/p10o_admission_test.go','mgpusim/driver/selective_launch_test.go','mgpusim/research/libra/trace/compact_origin_test.go','mgpusim/samples/libra-performance/large_bank_test.go','mgpusim/samples/libra-performance/selective_launch_test.go']
paths=set(source+['docs/libra/10O-large-working-set-evaluation.md','docs/libra/STATUS.md'])
obsolete={'first-epoch-cache-ACKs.json','pilot-memory-service.json','tier1-pilot-critical-path.json','visibility-work.json','old-recording-overlay.json','old-selective-launch-overlay.json','driver-before-selective-launch.go.txt','replay-tier1.log','replay-gpu.log','score-pilots.log'}
for p in OUT.rglob('*'):
    if not p.is_file()or p.suffix in ('.gz','.pyc','.checkpoint')or '__pycache__'in p.parts:continue
    development_metadata={OUT/'development/disposition.json',OUT/'development/test-only-seal-amendment/amendment.json',OUT/'development/test-only-correlated-seal-amendment/amendment.json'}
    if 'development'in p.parts and p not in development_metadata:continue
    if p.name in obsolete or p.name in ('run.json','config.json','memory-profile.json','workload.json','report.json','inventory.json','review-paths.txt'):continue
    if p.stat().st_size>800000:continue
    paths.add(str(p.relative_to(ROOT)))
inv=str((OUT/'inventory.json').relative_to(ROOT));review=str((OUT/'review-paths.txt').relative_to(ROOT))
write(OUT/'inventory.json',dict(files=[dict(path=p,bytes=(ROOT/p).stat().st_size,sha256=sha(ROOT/p))for p in sorted(paths)],exclusions=['bulk traces and diagnostic graphs','binaries','historical datasets','incomplete/development measurements','unrelated RAW_EVIDENCE.md deletion']))
(OUT/'review-paths.txt').write_text('\n'.join(sorted(paths|{inv,review}))+'\n')
print('accepted 15 complete matched measurements',flush=True)
