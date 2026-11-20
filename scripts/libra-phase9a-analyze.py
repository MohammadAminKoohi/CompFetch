#!/usr/bin/env python3
"""Retrospective P9A attribution only. Nothing here controls the online policy."""
import argparse, bisect, csv, json, statistics
from collections import Counter, defaultdict
from importlib.machinery import SourceFileLoader
from pathlib import Path

v = SourceFileLoader('p9a_existing_v', str(Path(__file__).with_name('libra-phase8v-analyze.py'))).load_module()
records = v.records


def read(path): return json.loads(path.read_text())


def write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=2, sort_keys=True)+'\n')


def intervals(spans):
    result = []
    for a, b in sorted(spans):
        assert b >= a
        if result and a <= result[-1][1]: result[-1] = (result[-1][0], max(b, result[-1][1]))
        else: result.append((a, b))
    return result


def duration(spans): return sum(b-a for a, b in intervals(spans))


def overlap(xs, ys):
    return sum(max(0, min(b, d)-max(a, c)) for a, b in intervals(xs) for c, d in intervals(ys))


def classify(speculative, completed_ns, first_demand_ns):
    # Role and timeliness are independent. Do not infer one from the other.
    return dict(role='speculative' if speculative else 'initiating_demand',
                complete_before_first_demand=None if first_demand_ns is None else completed_ns < first_demand_ns)


def describe(values):
    return dict(raw=values, min=min(values), max=max(values), median=statistics.median(values),
                mean=statistics.mean(values), population_stddev=statistics.pstdev(values)) if values else None


def runtime(r):
    ks = r['metrics']['Kernels']; assert all(a['EndNS'] <= b['BeginNS'] for a, b in zip(ks, ks[1:]))
    result = dict(before_first_kernel_ns=ks[0]['BeginNS'], kernel_service_sum_ns=sum(k['EndNS']-k['BeginNS'] for k in ks),
        inter_kernel_gaps_ns=sum(b['BeginNS']-a['EndNS'] for a, b in zip(ks, ks[1:])),
        final_output_tail_ns=r['workload_end_ns']-ks[-1]['EndNS'])
    assert abs(sum(result.values())-r['workload_end_ns']) < .01
    return result


def logical(d):
    r = read(d/'run.json'); qs = v.logical_requests(d)
    assert len(qs) == r['cu_completed_logical_requests']
    ks = r['metrics']['Kernels']; starts = [k['BeginNS'] for k in ks]
    out = {}
    for q in qs:
        # Scalar kernarg loads repeat on multiple CUs, whose identity is not in
        # this legacy ledger. Pair only the uniquely identified vector roots;
        # retain all logical roots for the action/use accounting below.
        if q['Path'] != 'vector': continue
        i = bisect.bisect_right(starts, q['OriginalStartNS'])-1
        assert i >= 0 and q['OriginalStartNS'] <= ks[i]['EndNS'] and q['EndNS'] <= ks[i]['EndNS']
        key = (i, q['GPU'], q['Path'], q['VA'], q['Bytes'])
        assert key not in out, 'ambiguous demand pairing'
        out[key] = q
    return qs, out


def action_ledger(d, out):
    r = read(d/'run.json'); cfg = read(d/'config.json'); qs, _ = logical(d)
    initial = {(x['Page']['PID'], x['Page']['VAddr']//4096): x for x in cfg['initial_mappings']}
    roots = {q['OriginalID']: q for q in qs}; demands = defaultdict(list); causal = {}; by_id = defaultdict(list)
    for h in r['handoffs']:
        p = h['prediction']; causal[p['event_id']] = p
    demand_events = {}; triggers = {}
    for e in records(d/'trace.jsonl.gz'):
        if e['event_id'] in causal:
            p=causal[e['event_id']]
            assert e['event_type']=='visibility_fault'
            assert (e['gpu_id'],e['sm_id'],e['process_id'],e['vpn'],e['request_id']) == (p['gpu_id'],p['sm_id'],p['process_id'],p['vpn'],p['request_id'])
            triggers[e['event_id']]=e
        if e['event_type'] == 'demand_access' and e['root_request_id'] in roots:
            demand_events[e['root_request_id']] = e
    assert len(triggers)==len(causal)
    owner_reports={}; proof_reports={}; retirements=[]
    for e in records(d/'pipeline.jsonl.gz'):
        if e['kind']=='local_owner_estimate':
            owner_reports[e['cause']['id']]=e
            key=json.dumps(e['data']['Monitor'],sort_keys=True)
            proof_reports.setdefault((key,e['data']['Count']),e)
        if e['kind']=='local_counter_retire':retirements.append(e)
    for q in qs:
        if q['Path'] != 'instruction':
            e = demand_events[q['OriginalID']]
            demands[(e['process_id'], q['VA']//4096, q['GPU'])].append((e, q))
    for e in records(d/'actions.jsonl.gz'):
        dec = e.get('Decision')
        if dec and dec['ID']: by_id[dec['ID']].append(e)
    uses = {u['decision_id']: u for u in r.get('operation_uses') or []}
    history = {h['ActionID']: h for h in r.get('migration_history') or []}
    kernels = [(k['BeginNS'], k['EndNS']) for k in r['metrics']['Kernels']]
    ledger = []
    for h in r['handoffs']:
        p = h['prediction']
        for dec in h['ppc']['Entries']:
            if dec['Action'] != 'migrate': continue
            events = by_id[dec['ID']]; page = dec['Request']['Page']; pid, vpn = page['PID'], page['VPN']
            candidate = next(c for c in ([p['initiating']] if not dec['Request']['Speculative'] else p['candidates']) if c['vpn'] == vpn)
            assert candidate['estimated_accesses'] == dec['UsedRequesterEstimate'] == dec['Request']['Reported']
            owner = dec['used_source_evidence']; evidence = candidate['estimate_evidence']
            for ev in [evidence, owner['Monitor']]:
                assert ev['label'] == 'tier1_modeled_local_l1_lookup_counter_v1'
                assert ev['cause']['event_id'] <= p['event_id'] and ev['cause']['sim_time_s'] <= p['sim_time_s']
                assert ev['token']['process_id'] == pid and ev['token']['generation'] > 0
            assert evidence['token']['gpu_id'] == p['gpu_id'] and owner['Monitor']['token']['gpu_id'] == dec['From']
            assert owner['Cause']['event_id'] <= p['event_id']
            report=owner_reports[owner['Cause']['id']]
            assert report['data']['Count']==owner['Value'] and report['data']['Page']==page
            assert report['data']['Monitor']==owner['Monitor'] and report['data']['Binding']==initial[(pid,vpn)]['Binding']
            requesting_report=proof_reports[(json.dumps(evidence,sort_keys=True),candidate['estimated_accesses'])]
            assert requesting_report['cause']['event_id']<=p['event_id']
            assert int(dec['Benefit']) == cfg['remote_cost_ns']*(candidate['estimated_accesses']-owner['Value']) > cfg['migration_cost_ns']
            matching = demands[(pid, vpn, p['gpu_id'])]
            future = [(e, q) for e, q in matching if e['event_id'] > p['event_id']]
            source_future = [q for e, q in demands[(pid, vpn, dec['From'])] if e['event_id'] > p['event_id']]
            first = min((q['OriginalStartNS'] for e, q in matching), default=None)
            end = events[-1]['Stage']; native = history.get(dec['ID']); use = uses.get(dec['ID'])
            assert end in ['confirmed', 'rejected', 'cancelled_before_issue']
            for e in events:
                assert e['Decision']==dec
                if e.get('Handoff') is not None:assert e['Handoff']==h, 'prediction object reconstructed or mutated'
                if e.get('Request') is not None:
                    q=e['Request']
                    assert (q['DecisionID'],q['PredictionRequestID'],q['EventID'],q['PID'],q['VAddr'],q['Requester'],q['CU'],q['Expected']) == (dec['ID'],p['request_id'],p['event_id'],pid,vpn*4096,p['gpu_id'],p['sm_id'],initial[(pid,vpn)]['Binding'])
            phases = [dict(stage=e['Stage'], time_ns=e['TimeS']*1e9, failure=e.get('Failure'),
                native_request=(e.get('Request') or {}).get('ID'), epoch=e.get('Epoch')) for e in events]
            row = dict(decision_id=dec['ID'], prediction=p, decision=dec, page=initial[(pid, vpn)],
                original_prediction_request_id=p['request_id'], gpu=p['gpu_id'], cu=p['sm_id'], pid=pid, vpn=vpn,
                original_event_id=p['event_id'], proposed_ns=p['sim_time_s']*1e9, stages=phases,
                outcome=end, speculative=dec['Request']['Speculative'], first_logical_demand_ns=first,
                retrospective_requester_demands_after_decision=len(future), retrospective_source_demands_after_decision=len(source_future),
                predicted_benefit_ns=int(dec['Benefit']), assumed_cost_ns=cfg['migration_cost_ns'],
                source_estimate_is_representative_way_count_not_future_vpn_count=True)
            row.update(authentic_trigger=triggers[p['event_id']],source_report=report,requester_proof_report=requesting_report)
            if end=='cancelled_before_issue':
                retired=[e for e in retirements if e['data']==owner['Monitor']['token'] and p['sim_time_s']<=e['cause']['sim_time_s']<=events[-1]['TimeS']]
                assert retired, 'safe cancellation needs demonstrated retired source monitor'
                row['causal_source_monitor_retirement']=retired
            if native:
                assert end == 'confirmed' and use and native['Stage'] == 'complete'
                issued=next(e['Request'] for e in events if e['Stage']=='issued')
                assert native['Token']['RequestID']==issued['ID']==use['native_request_id']
                assert native['ActionID']==dec['ID']==use['decision_id'] and use['prediction_request_id']==p['request_id'] and use['event_id']==p['event_id']
                assert native['Source']['DeviceID']==dec['From'] and native['Committed']['DeviceID']==dec['To']
                assert native['Token']['SourcePA']==row['page']['Page']['PAddr'] and native['Token']['Epoch']>0
                assert native['Committed']['IsPinned'] and not native['Committed']['IsMigrating']
                t = {k: x*1e9 for k, x in native['Times'].items()}
                order = ['admitted', 'reserved', 'drained', 'invalidated', 'copy_started', 'copy_complete', 'gpu_restarted', 'rdma_restarted', 'committed', 'complete']
                assert all(t[a] <= t[b] for a, b in zip(order, order[1:]))
                assert use['confirmed_ns'] >= t['complete'] and native['Bytes'] == 4096 and native['SourceRetained']
                assert native['Token']['Allocation'] == row['page']['Binding']['Allocation'] and native['Token']['Mapping'] == row['page']['Binding']['Version']
                assert native['Token']['PID'] == pid and native['Token']['VAddr'] == vpn*4096
                later = [q for e, q in matching if q['OriginalStartNS'] > t['complete']]
                assert all(q['OwnerAtCompletion'] == p['gpu_id'] for q in later)
                span = [(t['admitted'], t['complete'])]; copy = [(t['copy_started'], t['copy_complete'])]
                row.update(native=native, use=use, times_ns=t, classification=classify(row['speculative'], t['complete'], first),
                    later_local_demands=len(later), useful_for_later_demands=bool(later), lead_ns=None if first is None else first-t['complete'],
                    native_latency_ns=t['complete']-t['admitted'], queue_wait_ns=use['stages_ns']['issued']-use['stages_ns']['queued'],
                    service_overlap_with_kernel_lifetime_ns=overlap(span, kernels),
                    service_outside_kernel_lifetime_ns=duration(span)-overlap(span, kernels),
                    copy_overlap_with_kernel_lifetime_ns=overlap(copy, kernels),
                    copy_outside_kernel_lifetime_ns=duration(copy)-overlap(copy, kernels),
                    phases_ns={b+'-minus-'+a: t[b]-t[a] for a, b in zip(order, order[1:])},
                    queued_to_confirmation_ns=use['confirmed_ns']-row['proposed_ns'])
                row['native_service_with_target_demands_outstanding_ns'] = overlap(span, [(q['OriginalStartNS'],q['EndNS']) for e,q in matching])
                row['containing_kernel_ordinals'] = {phase: next((i for i,(a,b) in enumerate(kernels) if a<=instant<b),None) for phase,instant in dict(queued=row['proposed_ns'],issued=use['stages_ns']['issued'],copy_start=t['copy_started'],copy_complete=t['copy_complete'],commit=t['committed']).items()}
                row['phase_to_first_demand_ns'] = {phase: None if first is None else first-instant for phase,instant in dict(prediction=row['proposed_ns'],physical_issue=use['stages_ns']['issued'],commit=t['committed'],ppc_confirmation=use['confirmed_ns']).items()}
            else: assert not use
            ledger.append(row)
    assert len(ledger) == len({x['decision_id'] for x in ledger}) == r['ppc']['MigrationProposals']
    assert sum(x['outcome']=='confirmed' for x in ledger) == len(history)
    write(out/'action-ledger.json', ledger)
    columns = ['decision_id','pid','vpn','gpu','cu','original_event_id','original_prediction_request_id','speculative','outcome','proposed_ns','first_logical_demand_ns','lead_ns','later_local_demands','retrospective_requester_demands_after_decision','retrospective_source_demands_after_decision','native_latency_ns','queue_wait_ns','service_overlap_with_kernel_lifetime_ns','service_outside_kernel_lifetime_ns','copy_overlap_with_kernel_lifetime_ns','copy_outside_kernel_lifetime_ns']
    with (out/'action-ledger.csv').open('w') as f:
        w = csv.DictWriter(f, fieldnames=columns, extrasaction='ignore'); w.writeheader(); w.writerows(ledger)
    return ledger


def controls(d, out):
    r = read(d/'run.json'); rows = []; current = None; seen = set(); last = 0
    for e in records(d/'causal.jsonl.gz'):
        assert e['record_id'] == last+1; last += 1
        if e['Scope'] == 'driver_mmu' and e['Direction'] == 'retrieve' and e['Type'] == '*vm.PageMigrationReqToDriver':
            assert current is None, 'overlapping native control episodes need explicit correlation'
            current = [e]; seen = set(); continue
        if current is not None:
            current.append(e)
            if e['Scope'] == 'driver_gpu' and e['Direction'] == 'retrieve' and e['Type'] == '*protocol.RDMARestartRspToDriver':
                assert e['GPU'] not in seen; seen.add(e['GPU'])
            if len(seen) == 2 and any(x['Scope']=='driver_mmu' and x['Direction']=='send' and x['Type']=='*vm.PageMigrationRspFromDriver' for x in current):
                    root = current[0]
                    def select(scope, direction, typ):
                        return [x for x in current if (x['Scope'],x['Direction'],x['Type']) == (scope,direction,typ)]
                    def point(scope, direction, typ, last=False):
                        es = select(scope,direction,typ); assert es, (scope,direction,typ)
                        return (es[-1] if last else es[0])['sim_time_s']*1e9
                    shoot = select('driver_gpu','send','*protocol.ShootDownCommand')
                    cp_flush = select('cp_cu','send','*protocol.CUPipelineFlushReq')
                    cp_done = select('cp_cu','retrieve','*protocol.CUPipelineFlushRsp')
                    cp_restart = select('cp_cu','send','*protocol.CUPipelineRestartReq')
                    copy0 = point('driver_gpu','send','*protocol.PageMigrationReqToCP')
                    copy1 = point('driver_gpu','retrieve','*protocol.PageMigrationRspToDriver')
                    last_pause = max(x['sim_time_s'] for x in cp_done)*1e9
                    first_restart = min(x['sim_time_s'] for x in cp_restart)*1e9
                    assert last_pause <= copy0 <= copy1 <= first_restart
                    row = dict(ordinal=len(rows), root=root, begin_ns=root['sim_time_s']*1e9,
                        drain_done_ns=point('driver_gpu','retrieve','*protocol.RDMADrainRspToDriver',True),
                        invalidate_done_ns=point('driver_gpu','retrieve','*protocol.ShootDownCompleteRsp',True),
                        copy_begin_ns=copy0, copy_done_ns=copy1, first_cu_restart_ns=first_restart,
                        gpu_restart_done_ns=point('driver_gpu','retrieve','*protocol.GPURestartRsp',True),
                        rdma_restart_done_ns=point('driver_gpu','retrieve','*protocol.RDMARestartRspToDriver',True),
                        mmu_response_ns=point('driver_mmu','send','*vm.PageMigrationRspFromDriver'),
                        shootdown_gpus=[x['GPU'] for x in shoot],
                        cu_flush_sent_by_gpu=dict(Counter(x['GPU'] for x in cp_flush)),
                        cu_flush_ack_by_gpu=dict(Counter(x['GPU'] for x in cp_done)),
                        cu_restart_sent_by_gpu=dict(Counter(x['GPU'] for x in cp_restart)),
                        translation_invalidate_by_gpu=dict(Counter(x['GPU'] for x in select('cp_tlb','send','*tlb.FlushReq'))),
                        full_selected_gpu_cu_pause_ns=first_restart-last_pause,
                        copy_during_selected_gpu_pause=True,
                        child_message_counts=dict(Counter(x['Scope']+':'+x['Direction']+':'+x['Type'] for x in current)))
                    child_phases={}
                    for name,scope,req,rsp in [
                        ('cu_flush','cp_cu','*protocol.CUPipelineFlushReq','*protocol.CUPipelineFlushRsp'),
                        ('cache_flush','cp_cache','*cache.FlushReq','*cache.FlushRsp'),
                        ('tlb_flush','cp_tlb','*tlb.FlushReq','*tlb.FlushRsp'),
                        ('cache_restart','cp_cache','*cache.RestartReq','*cache.RestartRsp'),
                        ('tlb_restart','cp_tlb','*tlb.RestartReq','*tlb.RestartRsp'),
                        ('cu_restart','cp_cu','*protocol.CUPipelineRestartReq','*protocol.CUPipelineRestartRsp')]:
                        sent=select(scope,'send',req);received=select(scope,'retrieve',rsp)
                        assert len(sent)==len(received)>0
                        first=min(x['sim_time_s'] for x in sent)*1e9;last_ack=max(x['sim_time_s'] for x in received)*1e9
                        child_phases[name]=dict(first_send_ns=first,last_ack_ns=last_ack,elapsed_ns=last_ack-first,requests=len(sent))
                    row['child_phase_spans_ns']=child_phases
                    assert sorted(row['shootdown_gpus']) == sorted(row['cu_flush_sent_by_gpu'])
                    assert all(n == 64 for n in row['cu_flush_sent_by_gpu'].values())
                    assert row['cu_flush_sent_by_gpu'] == row['cu_flush_ack_by_gpu'] == row['cu_restart_sent_by_gpu']
                    rows.append(row); current = None
    assert current is None and r['causal_audit']['records'] == last and r['causal_audit']['complete']
    assert len(rows)*4096 == r['metrics']['CopyBytes']
    write(out/'control-episodes.json', rows); return rows


def pairs(active, control, ledger, out, label):
    r = read(active/'run.json'); base = read(control/'run.json')
    _, aq = logical(active); _, bq = logical(control); assert aq.keys() == bq.keys()
    page_roles = {x['vpn']: ('timely_speculative' if x['speculative'] else 'initiating_demand') for x in ledger if x['outcome']=='confirmed'}
    groups = defaultdict(lambda: dict(kernel_delta_ns=0,gap_delta_ns=0,kernels=0,request_delta_ns=[]))
    rows = []
    for i, (a,b) in enumerate(zip(r['metrics']['Kernels'],base['metrics']['Kernels'])):
        role = 'producer_or_training' if i < 160 else (page_roles.get(33+i-160,'unmigrated_first') if i < 192 else 'later_consumer_passes')
        ka = a['EndNS']-a['BeginNS']; kb = b['EndNS']-b['BeginNS']
        ga = r['metrics']['Kernels'][i+1]['BeginNS']-a['EndNS'] if i<287 else r['workload_end_ns']-a['EndNS']
        gb = base['metrics']['Kernels'][i+1]['BeginNS']-b['EndNS'] if i<287 else base['workload_end_ns']-b['EndNS']
        g = groups[role];g['kernel_delta_ns']+=ka-kb;g['gap_delta_ns']+=ga-gb;g['kernels']+=1
        for key,q in aq.items():
            if key[0] != i: continue
            z = bq[key];g['request_delta_ns'].append((q['EndNS']-q['OriginalStartNS'])-(z['EndNS']-z['OriginalStartNS']))
            if 160<=i<192 and key[3]//4096 == 33+i-160:
                g.setdefault('first_use_input_active_latency_ns',[]).append(q['EndNS']-q['OriginalStartNS'])
                g.setdefault('first_use_input_control_latency_ns',[]).append(z['EndNS']-z['OriginalStartNS'])
        rows.append(dict(ordinal=i,group=role,active_begin_ns=a['BeginNS'],active_end_ns=a['EndNS'],control_begin_ns=b['BeginNS'],control_end_ns=b['EndNS'],active_kernel_ns=ka,control_kernel_ns=kb,kernel_delta_ns=ka-kb,active_gap_ns=ga,control_gap_ns=gb,gap_delta_ns=ga-gb))
    for g in groups.values():
        ds=g.pop('request_delta_ns');g['per_logical_data_latency_delta_diagnostic_ns']=describe(ds)
        if ds: g['per_logical_data_latency_delta_diagnostic_ns'].pop('raw')
        for name in ['first_use_input_active_latency_ns','first_use_input_control_latency_ns']:
            if name in g:
                g[name]=describe(g[name]);g[name].pop('raw')
    decomp_a=runtime(r);decomp_b=runtime(base)
    result=dict(control=control.name,active=active.name,whole_workload_delta_ns=r['workload_end_ns']-base['workload_end_ns'],
        disjoint_deltas_ns={k:decomp_a[k]-decomp_b[k] for k in decomp_a},groups=dict(groups),
        pairing='vector only: same kernel ordinal, GPU, access path, VA, size; original pre-replay start; scalar CU identity unavailable in legacy request ledger; no future control input',paired_data_requests=len(aq),
        limitations='Matched kernel differences include cache, queue, and native control state; they are not an isolated causal no-prefetch counterfactual.')
    assert abs(sum(result['disjoint_deltas_ns'].values())-result['whole_workload_delta_ns'])<.01
    write(out/(label+'-paired-attribution.json'),result)
    with (out/(label+'-paired-kernels.csv')).open('w') as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0]));w.writeheader();w.writerows(rows)
    return result


def summary_ledger(ledger):
    completed=[x for x in ledger if x['outcome']=='confirmed']; groups={}
    for role in ['speculative','initiating_demand']:
        xs=[x for x in completed if x['classification']['role']==role]
        groups[role]=dict(count=len(xs),vpns=[x['vpn'] for x in xs],timely=sum(x['classification']['complete_before_first_demand'] is True for x in xs),
            useful=sum(x['useful_for_later_demands'] for x in xs),later_local_demands=sum(x['later_local_demands'] for x in xs),
            service_occupancy_ns=sum(x['native_latency_ns'] for x in xs),service_during_kernel_lifetime_ns=sum(x['service_overlap_with_kernel_lifetime_ns'] for x in xs),
            service_outside_kernel_lifetime_ns=sum(x['service_outside_kernel_lifetime_ns'] for x in xs),
            copy_during_kernel_lifetime_ns=sum(x['copy_overlap_with_kernel_lifetime_ns'] for x in xs),copy_outside_kernel_lifetime_ns=sum(x['copy_outside_kernel_lifetime_ns'] for x in xs),
            latency_ns=describe([x['native_latency_ns'] for x in xs]),lead_ns=describe([x['lead_ns'] for x in xs]),
            phase_occupancy_ns={k:sum(x['phases_ns'][k] for x in xs) for k in xs[0]['phases_ns']} if xs else {})
    spans=[(x['times_ns']['admitted'],x['times_ns']['complete']) for x in completed]
    assert abs(duration(spans)-sum(b-a for a,b in spans))<.01,'native migrations overlap; do not sum service time'
    return dict(proposals=len(ledger),outcomes=Counter(x['outcome'] for x in ledger),completed=groups,
        serialized_native_service_occupancy_ns=duration(spans),not_a_workload_slowdown_sum=True,
        exact_counterfactual_demand_stall_saving_ns=None,
        reason='Existing six modes do not isolate only speculative actions from identical reactive epoch execution; matched per-kernel comparisons and service intervals are reported instead.')


def analyze_cohort(cohort,out):
    rows=read(cohort/'measurements.json');assert read(cohort/'verified.json')['source_frozen']
    primary=[r for r in rows if r['audit']];assert len(primary)==30
    by={(r['mode'],r['trial']):r for r in primary};timing={};checks=[];native_checks=[]
    for row in rows:
        d=cohort/row['directory'];r=read(d/'run.json');cfg=read(d/'config.json')
        original={x['Page']['VAddr']:x for x in cfg['initial_mappings']}
        moved={h['Token']['VAddr']:h for h in r.get('migration_history') or []}
        assert len(moved)==len(r.get('migration_history') or [])
        physical=32 if row['mode']=='off' else len(moved)
        for page in r['input_pages']:
            dst=row['mode']=='off' or page['VAddr'] in moved
            assert page['Valid'] and not page['IsMigrating'] and page['Unified'] and page['PageSize']==4096
            assert page['DeviceID']==(2 if dst else 1) and page['IsPinned']==dst and page['PAddr']//(4<<30)==page['DeviceID']
            if not dst:assert page['PAddr']==original[page['VAddr']]['Page']['PAddr']
            if page['VAddr'] in moved:
                h=moved[page['VAddr']];assert h['Committed']==page and h['Token']['Allocation']==original[page['VAddr']]['Binding']['Allocation'] and h['SourceRetained']
        free={str(g):1048576-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-(physical if g==2 else 0) for g in [1,2]}
        assert free==r['dram_capacity']['final_available_pages']
        assert r['metrics']['CopyBytes']==physical*4096 and r['metrics']['CopyPulls']==physical*64
        assert r['cu_requests']==r['cu_completed_logical_requests']+r['cu_replayed_attempts'] and r['cu_completed_logical_requests']==96768
        native_checks.append(dict(directory=row['directory'],physical_migrations=physical,libra_migrations=len(moved),retained_source_capacity=True,free_pages=free,logical_completions=96768,output_correct=r['correct']))
    write(out/'native-state-checks.json',native_checks)
    for mode in sorted({r['mode'] for r in primary}):
        rs=[by[(mode,i)] for i in range(1,6)]
        timing[mode]=dict(workload_ns=describe([r['workload_ns'] for r in rs]),end_to_end_ns=describe([r['end_to_end_ns'] for r in rs]),
            paired_delta_vs_off_ns=describe([r['workload_ns']-by[('off',r['trial'])]['workload_ns'] for r in rs]),
            paired_delta_vs_visibility_ns=describe([r['workload_ns']-by[('visibility',r['trial'])]['workload_ns'] for r in rs]),
            disjoint_runtime_ns=[runtime(read(cohort/r['directory']/'run.json')) for r in rs],
            actual_operations=[dict(migrations=r['migrations'],pmc_bytes=r['pmc_bytes'],rdma_requests=r['rdma_requests'],rdma_bytes=r['rdma_bytes'],executor=r['executor'],ppc=r['ppc']) for r in rs])
    for mode in ['off','count-combined']:
        baseline=next(r for r in rows if not r['audit'] and r['mode']==mode);ref=by[(mode,1)]
        keys=['output_sha256','cu_logical','cu_attempts','cu_replayed','completed_local','completed_remote','rdma_requests','rdma_bytes','pmc_bytes','migrations','executor','ppc']
        assert all(baseline[k]==ref[k] for k in keys)
        checks.append(dict(mode=mode,checks=keys,equal=True,observer_off_ns=baseline['workload_ns'],observer_on_raw_ns=timing[mode]['workload_ns']['raw'],
            observer_off_engine_events=baseline['engine_events'],observer_on_engine_events=[by[(mode,i)]['engine_events'] for i in range(1,6)],
            limitation='Independent nondeterministic native runs; host observation schedules no events or requests. Timing/event-count equality is not inferred from two independent executions.'))
    write(out/'timings.json',timing);write(out/'observer-noninterference.json',checks)
    # Reuse the established P8S/V metric contract and implementation, including
    # its strict trace/counter checks and logical retry deduplication.
    for mode in ['count-shadow','count-pte','count-migrate','count-combined']:
        v.detailed(cohort/(mode+'-1'),cohort/'visibility-1',out/'existing-metrics')
    for mode in ['off','count-combined','count-migrate']:
        d=cohort/(mode+'-1');controls(d,out/mode)
    active=cohort/'count-combined-1';ledger=action_ledger(active,out/'count-combined')
    write(out/'action-summary.json',summary_ledger(ledger))
    for label,control in [('vs-stock',cohort/'off-1'),('vs-visibility',cohort/'visibility-1')]: pairs(active,control,ledger,out,label)


def sensitivity(cohort,out):
    verified=read(cohort/'verified.json');assert verified['source_frozen'] and verified['profile']!='default'
    rows=read(cohort/'measurements.json');assert len(rows)==9
    result={}
    for mode in ['off','visibility','count-combined']:
        selected=sorted((r for r in rows if r['mode']==mode),key=lambda r:r['trial']);assert len(selected)==3
        for row in selected:
            d=cohort/row['directory'];r=read(d/'run.json');c=read(d/'config.json')
            frames=(c['gpu_quota_bytes'] or (4<<30))//4096
            moves=32 if mode=='off' else len(r.get('migration_history') or [])
            free={str(g):frames-r['dram_capacity']['initial_allocated_bytes_by_gpu'][str(g)]//4096-(moves if g==2 else 0) for g in [1,2]}
            assert free==r['dram_capacity']['final_available_pages']
            assert c['remote_cost_ns']==370 and c['migration_cost_ns']==4648 and r['correct'] and r['complete'] and r['synthetic_triggers']==0
        result[mode]=dict(workload_ns=describe([r['workload_ns'] for r in selected]),native_outcomes=selected)
    for mode,x in result.items():
        for control in ['off','visibility']:
            x['paired_delta_vs_'+control+'_ns']=describe([t-b for t,b in zip(x['workload_ns']['raw'],result[control]['workload_ns']['raw'])])
    write(out/'timings.json',result)
    ledger=action_ledger(cohort/'count-combined-1',out/'count-combined');write(out/'action-summary.json',summary_ledger(ledger))
    for mode in ['off','count-combined']:controls(cohort/(mode+'-1'),out/mode)
    v.detailed(cohort/'count-combined-1',cohort/'visibility-1',out/'existing-metrics')
    pairs(cohort/'count-combined-1',cohort/'off-1',ledger,out,'vs-stock')
    pairs(cohort/'count-combined-1',cohort/'visibility-1',ledger,out,'vs-visibility')


def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--cohort',type=Path);p.add_argument('--active',type=Path);p.add_argument('--stock',type=Path);p.add_argument('--visibility',type=Path);p.add_argument('--out',type=Path,required=True);a=p.parse_args();a.out.mkdir(parents=True,exist_ok=True)
    if a.cohort:
        if read(a.cohort/'verified.json').get('profile','default')=='default':analyze_cohort(a.cohort,a.out)
        else:sensitivity(a.cohort,a.out)
    else:
        ledger=action_ledger(a.active,a.out);write(a.out/'action-summary.json',summary_ledger(ledger))
        if (a.active/'causal.jsonl.gz').exists():controls(a.active,a.out/'native')
        if a.stock:
            if (a.stock/'causal.jsonl.gz').exists():controls(a.stock,a.out/'stock')
            pairs(a.active,a.stock,ledger,a.out,'vs-stock')
        if a.visibility:pairs(a.active,a.visibility,ledger,a.out,'vs-visibility')
    print('P9A original decision ledger, native control barriers and disjoint workload accounting validated')


if __name__=='__main__':main()
