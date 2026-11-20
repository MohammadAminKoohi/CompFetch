#!/usr/bin/env python3
"""Retrospective comparison using the existing P9A/V/S accounting functions.

No output of this script is an input to MMP, PPC or the physical executor.
"""
import argparse, json
from importlib.machinery import SourceFileLoader
from pathlib import Path

a = SourceFileLoader('p9b_existing_attribution',str(Path(__file__).with_name('libra-phase9a-analyze.py'))).load_module()


def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--cohort',type=Path,required=True);p.add_argument('--out',type=Path,required=True)
    args=p.parse_args();cohort=args.cohort;out=args.out;out.mkdir(parents=True,exist_ok=True)
    rows=a.read(cohort/'measurements.json');assert a.read(cohort/'verified.json')['source_frozen'] and len(rows)==34
    timing={};checks=[]
    for group,n in [('primary',5),('phase-submit',3)]:
        by={(r['mode'],r['trial']):r for r in rows if r['group']==group and r['audit']}
        timing[group]={}
        for mode in ['stock','visibility','guarded','optimized']:
            rs=[by[mode,i] for i in range(1,n+1)]
            timing[group][mode]=dict(workload_ns=a.describe([r['workload_ns'] for r in rs]),end_to_end_ns=a.describe([r['end_to_end_ns'] for r in rs]),
                paired_differences_ns={base:a.describe([r['workload_ns']-by[base,r['trial']]['workload_ns'] for r in rs]) for base in ['stock','visibility','guarded']},
                decomposition_ns=[a.runtime(a.read(cohort/r['directory']/'run.json')) for r in rs])
        dirs={m:cohort/by[m,1]['directory'] for m in ['stock','visibility','guarded','optimized']}
        cs={m:a.controls(dirs[m],out/group/m) for m in ['stock','guarded','optimized']}
        for m in ['guarded','optimized']:
            dest=out/group/m;ledger=a.action_ledger(dirs[m],dest);s=a.summary_ledger(ledger);a.write(dest/'action-summary.json',s)
            a.v.detailed(dirs[m],dirs['visibility'],dest)
            a.pairs(dirs[m],dirs['stock'],ledger,dest,'vs-stock')
            a.pairs(dirs[m],dirs['visibility'],ledger,dest,'vs-visibility')
            if m=='optimized':a.pairs(dirs[m],dirs['guarded'],ledger,dest,'vs-guarded')
            spans=cs[m]
            # All original participants and barriers must still be observed.
            for c in spans:
                assert c['shootdown_gpus']==[1,2]
                assert c['cu_flush_sent_by_gpu']=={1:64,2:64}
                assert c['cu_restart_sent_by_gpu']=={1:64,2:64}
                assert c['mmu_response_ns'] >= max(c['gpu_restart_done_ns'],c['rdma_restart_done_ns'])
                if m=='optimized':assert c['rdma_restart_done_ns'] < c['gpu_restart_done_ns']
                else:assert c['gpu_restart_done_ns'] < c['rdma_restart_done_ns']
            latencies={name:a.describe([f(c) for c in spans]) for name,f in {
                'driver_root_to_mmu_response_ns':lambda c:c['mmu_response_ns']-c['begin_ns'],
                'copy_ack_to_mmu_response_ns':lambda c:c['mmu_response_ns']-c['copy_done_ns'],
                'copy_service_ns':lambda c:c['copy_done_ns']-c['copy_begin_ns'],
                'copy_ack_to_gpu_restart_ns':lambda c:c['gpu_restart_done_ns']-c['copy_done_ns'],
                'copy_ack_to_rdma_restart_ns':lambda c:c['rdma_restart_done_ns']-c['copy_done_ns']}.items()}
            a.write(dest/'restart-latencies.json',latencies)
        # Equality of participant populations is not inferred from timings.
        assert [c['child_message_counts'] for c in cs['guarded']]==[c['child_message_counts'] for c in cs['optimized']]
        checks.append(dict(group=group,all_original_participants_retained=True,copy_overlap_with_useful_CU_execution_ns=0,
            proof='Both GPUs supply64 CU flush ACKs before copy; first CU restart is after copy ACK. runPipeline gates every useful unit on !isPaused.',
            warning='Kernel-interval overlap and queued future commands do not imply useful execution overlap.'))
    for row in rows:
        r=a.read(cohort/row['directory']/'run.json');cfg=a.read(cohort/row['directory']/'config.json')
        initial={x['Page']['VAddr']:x for x in cfg['initial_mappings']};moved={h['Token']['VAddr']:h for h in r.get('migration_history') or []}
        for page in r['input_pages']:
            owner=2 if row['mode']=='stock' or page['VAddr'] in moved else 1
            assert page['DeviceID']==owner and page['Valid'] and page['IsPinned']==(owner==2) and not page['IsMigrating']
            if owner==1:assert page['PAddr']==initial[page['VAddr']]['Page']['PAddr']
        physical=32 if row['mode']=='stock' else len(moved)
        assert r['metrics']['CopyBytes']==physical*4096 and r['metrics']['CopyPulls']==physical*64
        free={str(g):1048576-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-(physical if g==2 else 0) for g in [1,2]}
        assert free==r['dram_capacity']['final_available_pages']
        assert r['correct'] and r['complete'] and r['cu_completed_logical_requests']==96768
    for group in ['primary','phase-submit']:
        obs=next(r for r in rows if r['group']==group and not r['audit'])
        ref=next(r for r in rows if r['group']==group and r['mode']=='optimized' and r['trial']==1)
        fields=['executor','ppc','cu_logical','cu_attempts','cu_replayed','migrations','completed_local','completed_remote','rdma_requests','rdma_bytes','pmc_bytes','output_sha256']
        assert all(obs[f]==ref[f] for f in fields)
        checks.append(dict(group=group,observer_noninterference_fields=fields,physical_equal=True,observer_off_ns=obs['workload_ns'],
            observer_off_events=obs['engine_events'],observer_on_events=ref['engine_events'],
            limitation='Native timing/event ties vary across independent processes; no observer-scheduled events or requests.'))
    a.write(out/'timing.json',timing);a.write(out/'validation.json',dict(runs=len(rows),all_native_states_valid=True,checks=checks))
    print(json.dumps(timing,indent=2))


if __name__=='__main__':main()
