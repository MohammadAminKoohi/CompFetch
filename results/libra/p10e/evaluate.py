#!/usr/bin/env python3
"""Score captured P10E demands and native receipts without feeding the policy."""
import bisect
import importlib.util
import json
import statistics
import sys
from collections import Counter, defaultdict
from functools import lru_cache

from run import OUT, ROOT, check_seal, load, write
from analyze import ratio, rows

spec = importlib.util.spec_from_file_location('previous_attribution', ROOT / 'scripts/libra-phase9a-analyze.py')
previous = importlib.util.module_from_spec(spec)
spec.loader.exec_module(previous)
logical = previous.v.logical_requests
GPUS = {1, 2, 3, 4}


def ns(event):
    return round(event['sim_time_s'] * 1e9, 6)


def bounds(values):
    values = list(values)
    return dict(min=min(values), median=statistics.median(values), max=max(values)) if values else None


def page_key(request, pid):
    return pid, request['VA'] // 4096


def demand_key(request, pid):
    return (*page_key(request, pid), request['GPU'])


def native_state(path, report, config, initial):
    """Join driver commands and ACKs by real IDs and validate physical lifetimes."""
    epochs, children, legacy = defaultdict(list), [], []
    current = None
    for ordinal, e in enumerate(rows(path / 'causal.jsonl.gz'), 1):
        assert e['record_id'] == ordinal
        kind = e['Scope'], e['Direction'], e['Type'].rsplit('.', 1)[-1]
        if e['Epoch']:
            epochs[e['Epoch']['Epoch']].append(e)
        elif e['Scope'] in ('cp_cu', 'cp_cache'):
            children.append(e)
        elif kind == ('driver_mmu', 'retrieve', 'PageMigrationReqToDriver'):
            assert current is None and len(e['VAddrs']) == 1
            current = {'admission': e}
        elif current is not None:
            if kind == ('driver_gpu', 'send', 'PageMigrationReqToCP'):
                assert 'copy_command' not in current
                current['copy_command'] = e
            elif kind == ('driver_gpu', 'retrieve', 'PageMigrationRspToDriver'):
                current['copy_ack'] = e
            elif kind == ('driver_mmu', 'send', 'PageMigrationRspFromDriver'):
                assert current['admission']['VAddrs'] == e['VAddrs'] and 'copy_ack' in current
                current['response'] = e
                legacy.append(current)
                current = None
    assert current is None and ordinal == report['causal_audit']['records'] and report['causal_audit']['complete']
    state = {k: (v['Page']['DeviceID'], v['Page']['PAddr'], v['Binding']['Version']) for k, v in initial.items()}
    free = {int(k): v for k, v in report['initial_native_available_pages'].items()}
    histories = [h for h in report.get('migration_history') or [] if h['Stage'] == 'complete']
    native = {}
    child_times = [ns(e) for e in children]
    for h in histories:
        token = h['Token']
        key = token['PID'], token['VAddr'] // 4096
        owner, source_pa, version = state[key]
        destination = token['DestinationGPU']
        assert (owner, source_pa, version) == (token['SourceGPU'], token['SourcePA'], token['Mapping'])
        assert token['Allocation'] == initial[key]['Binding']['Allocation'] and initial[key]['Page']['Unified']
        assert h['Bytes'] == token['PageBytes'] == 4096
        assert h['SourceRetired'] and h['SourceReleased'] and not h['SourceRetained']
        assert h['Committed']['DeviceID'] == destination and not h['Committed']['IsPinned']
        state[key] = destination, h['Committed']['PAddr'], version + 1
        free[owner] += 1
        free[destination] -= 1
        t = {k: round(v * 1e9, 6) for k, v in h['Times'].items()}
        order = ['admitted', 'reserved', 'drained', 'invalidated', 'copy_started', 'copy_complete',
                 'source_retired', 'gpu_restarted', 'committed', 'source_released', 'complete']
        assert all(t[a] <= t[b] for a, b in zip(order, order[1:]))
        events = epochs[token['Epoch']]
        assert all(e['Epoch'] == token for e in events)
        groups = {}
        types = [('closure', 'ShootDownCommand', 'ShootDownCompleteRsp', True),
                 ('drain', 'RDMADrainCmdFromDriver', 'RDMADrainRspToDriver', False),
                 ('flush', 'ShootDownCommand', 'ShootDownCompleteRsp', False),
                 ('copy', 'PageMigrationReqToCP', 'PageMigrationRspToDriver', False),
                 ('gpu_restart', 'GPURestartReq', 'GPURestartRsp', False),
                 ('rdma_restart', 'RDMARestartCmdFromDriver', 'RDMARestartRspToDriver', False)]
        for stage, request_type, ack_type, closure in types:
            wanted = {destination} if stage == 'copy' else GPUS
            sent = [e for e in events if e['Scope'] == 'driver_gpu' and e['Direction'] == 'send'
                    and e['Type'].endswith('.' + request_type) and e.get('producer_closure', False) == closure]
            ack = [e for e in events if e['Scope'] == 'driver_gpu' and e['Direction'] == 'retrieve'
                   and e['Type'].endswith('.' + ack_type) and e.get('producer_closure', False) == closure]
            assert len(sent) == len(ack) == len(wanted) and {e['GPU'] for e in sent} == wanted
            by_request = {e['ID']: e for e in sent}
            assert {e['RespondTo'] for e in ack} == set(by_request)
            for e in ack:
                q = by_request[e['RespondTo']]
                assert (q['GPU'], q['Src'], q['Dst']) == (e['GPU'], e['Dst'], e['Src']) and ns(q) <= ns(e)
            groups[stage] = dict(commands=sent, acks=ack, first_send_ns=min(map(ns, sent)), last_ack_ns=max(map(ns, ack)))
        assert groups['closure']['last_ack_ns'] <= groups['drain']['first_send_ns']
        assert groups['drain']['last_ack_ns'] <= groups['flush']['first_send_ns'] <= t['copy_started']
        assert groups['copy']['first_send_ns'] == t['copy_started'] and groups['copy']['last_ack_ns'] == t['copy_complete']
        copy_command = groups['copy']['commands'][0]
        assert (copy_command['ReadPA'], copy_command['WritePA'], copy_command['PageBytes']) == (source_pa, state[key][1], 4096)
        child = children[bisect.bisect_left(child_times, t['reserved']):bisect.bisect_right(child_times, t['complete'])]
        closed = [e for e in child if e['Type'].endswith('.CUPipelineFlushRsp') and ns(e) <= groups['closure']['last_ack_ns']]
        restarted = [e for e in child if e['Type'].endswith('.CUPipelineRestartReq') and ns(e) >= t['copy_complete']]
        assert Counter(e['GPU'] for e in closed) == Counter({g: 64 for g in GPUS})
        assert Counter(e['GPU'] for e in restarted) == Counter({g: 64 for g in GPUS})
        first_restart = min(map(ns, restarted))
        assert max(map(ns, closed)) <= t['copy_started'] <= t['copy_complete'] <= first_restart
        cache = [e for e in child if e['Scope'] == 'cp_cache' and groups['flush']['first_send_ns'] <= ns(e) <= t['invalidated']]
        flush_sends = [ns(e) for e in cache if e['Type'].endswith('.FlushReq') and e['Direction'] == 'send']
        flush_acks = [ns(e) for e in cache if e['Type'].endswith('.FlushRsp') and e['Direction'] == 'retrieve']
        assert flush_sends and len(flush_sends) == len(flush_acks)
        native[h['ActionID']] = dict(token=token, bytes=h['Bytes'], times_ns=t,
            native_protocol_request=h['ProtocolRequestID'], control=groups,
            paused_gpus=sorted(GPUS), cu_flush_acks=256, first_cu_restart_ns=first_restart,
            guaranteed_all_paused_ns=[groups['closure']['last_ack_ns'], first_restart],
            dirty_cache_flush_ns=max(flush_acks) - min(flush_sends), committed=h['Committed'])
    for operation in legacy:
        a, q = operation['admission'], operation['copy_command']
        key = a['PID'], a['VAddrs'][0] // 4096
        owner, pa, version = state[key]
        assert initial[key]['Page']['Unified'] and q['ReadPA'] == pa and q['PageBytes'] == 4096
        state[key] = q['GPU'], q['WritePA'], version + 1
        free[q['GPU']] -= 1  # The stock copy retains its source frame.
    assert not (native and legacy)
    assert not legacy or config['mode'] == 'off'
    assert report['metrics']['CopyBytes'] == 4096 * (len(native) + len(legacy))
    assert report['metrics']['CopyPulls'] == 64 * (len(native) + len(legacy))
    assert report['dram_capacity']['source_frames_reclaimed_count'] == len(native)
    assert free == {int(k): v for k, v in report['dram_capacity']['final_available_pages'].items()}
    finals = report.get('shared_region_final') or report.get('convolution_input_final') or []
    assert len(finals) == sum(v['Page']['Unified'] for v in initial.values())
    for final in finals:
        p = final['Page']
        key = p['PID'], p['VAddr'] // 4096
        owner, pa, version = state[key]
        assert p['Valid'] and p['Unified'] and not p['IsMigrating']
        assert (p['DeviceID'], p['PAddr']) == (owner, pa) and pa // (4 << 30) == owner
        if 'Binding' in final:
            assert final['Binding'] == dict(Allocation=initial[key]['Binding']['Allocation'], Version=version)
    return native, legacy


def trace_evidence(path, report, requests):
    trace = path / 'trace.jsonl.gz'
    if not trace.exists():
        return {}, {}
    roots = {q['OriginalID'] for q in requests}
    demand, faults = {}, {}
    for e in rows(trace):
        if e['event_type'] == 'demand_access' and e['request_id'] in roots:
            assert e['request_id'] not in demand
            demand[e['request_id']] = e
        elif e['event_type'] == 'visibility_fault':
            faults[e['event_id']] = e
    assert set(demand) == roots
    for h in report.get('handoffs') or []:
        p = h['prediction']
        e = faults[p['event_id']]
        assert p['trigger_source'] == 'tier1_demand_visibility_fault'
        for field in ('request_id', 'gpu_id', 'sm_id', 'process_id', 'vpn', 'visibility'):
            assert p[field] == e[field], field
    return demand, faults


def prediction_scores(handoffs, initial, demands, trace):
    unique, instances = {}, []
    for h in handoffs:
        p = h['prediction']
        assert p['trigger_source'] == 'tier1_demand_visibility_fault'
        for c in p['candidates']:
            key = p['process_id'], c['vpn'], p['gpu_id']
            lifetime = (*key, initial.get(key[:2], {}).get('Binding', {}).get('Allocation'))
            future = demands[key]
            if trace:
                hit = any(trace[q['OriginalID']]['event_id'] > p['event_id'] for q in future)
            else:
                when = ns(p)
                times = [round(q['OriginalStartNS'], 6) for q in future]
                hit = any(t > when for t in times)
                if not hit and when in times:
                    hit = None  # The compact ledger cannot order this tie.
            instances.append(hit)
            old = unique.get(lifetime, False)
            unique[lifetime] = True if True in (old, hit) else None if None in (old, hit) else False

    def score(values):
        values = list(values)
        hits, unknown = values.count(True), values.count(None)
        return dict(numerator=hits if not unknown else None, denominator=len(values), unknown_order=unknown,
                    lower=ratio(hits, len(values))['value'], upper=ratio(hits + unknown, len(values))['value'])

    return score(unique.values()), score(instances)


def policy_records(path, handoffs):
    by_event = {h['prediction']['event_id']: h for h in handoffs}
    decisions = [d for h in handoffs for d in h['ppc']['Entries']]
    monitors, binds, estimates, observations = [], {}, {}, defaultdict(list)
    pipeline = path / 'pipeline.jsonl.gz'
    if pipeline.exists():
        for e in rows(pipeline):
            k, data = e['kind'], e['data']
            if k == 'native_resume':
                decisions.extend(data['Decisions'])
            elif k == 'monitor':
                monitors.append(e)
            elif k == 'local_counter_bind':
                binds[data['generation']] = e
            elif k == 'local_owner_estimate' and data.get('Monitor'):
                estimates.setdefault(data['Monitor']['token']['generation'], e)
            elif k == 'observation' and data['Result']['status'] == 'admitted':
                o = data['Input']
                src, page, life = o['Origin'], o['Page'], o['native_lifetime']
                observations[src['gpu_id'], src['sm_id'], src['process_id'], page['VPN'], life['Allocation'], life['Mapping']].append(e)

    @lru_cache(maxsize=None)
    def evidence(generation):
        bind = binds[generation]
        token = bind['data']
        key = tuple(token[k] for k in ('gpu_id', 'sm_id', 'process_id', 'monitor_vpn', 'allocation_generation', 'mapping_version'))
        first = next((e for e in observations[key] if e['cause']['event_id'] >= bind['cause']['event_id']), None)
        learned = [e for e in monitors if e['cause']['event_id'] <= bind['cause']['event_id'] and
                   all(e['data'][k] == token[k] for k in ('gpu_id', 'sm_id', 'process_id', 'way'))]
        assert learned
        known = estimates.get(generation)
        if known:
            assert known['data']['Monitor']['token'] == token
        return dict(learning_monitor=learned[-1], native_monitor_binding=bind,
                    earliest_eligible_local_observation=first, first_known_monitor_report=known)

    def receipt(proof, cause):
        if not proof:
            return None
        token = proof['token']
        observed = evidence(token['generation'])
        assert observed['native_monitor_binding']['data'] == token
        assert observed['earliest_eligible_local_observation']['cause']['event_id'] <= proof['cause']['event_id'] <= cause['event_id']
        return dict(used=proof, **observed)

    def monitor_context(p):
        fields = ('gpu_id', 'sm_id', 'process_id', 'way')
        def precedes_trigger(e):
            return e['cause']['event_id'] <= p['event_id'] and all(e['data'][k] == p[k] for k in fields)
        learning = [e for e in monitors if precedes_trigger(e)]
        bindings = [e for e in binds.values() if precedes_trigger(e)]
        result = dict(latest_learning_monitor=learning[-1] if learning else None)
        if bindings:
            prior = evidence(bindings[-1]['data']['generation'])
            for k, e in prior.items():
                result[k] = e if e and e['cause']['event_id'] <= p['event_id'] else None
        return result

    return by_event, decisions, receipt, monitor_context


def terminal_actions(path, decisions, by_event, active):
    proposals = {d['ID']: d for d in decisions if d['ID']}
    terminal, queued, new = {}, {}, set()
    file = path / 'actions.jsonl.gz'
    if file.exists():
        for a in rows(file):
            d = a.get('Decision')
            n = a.get('Native')
            if n and n.get('NewMappingService'):
                new.add(n['Request']['ID'])
            if not d or not d['ID']:
                continue
            assert proposals[d['ID']] == d
            if a.get('Handoff') is not None:
                assert a['Handoff'] == by_event[d['Request']['Event']['event_id']]
            if a['Stage'] == 'queued':
                queued[d['ID']] = a
            if a['Stage'] in ('confirmed', 'rejected', 'cancelled_before_issue', 'mode_withheld_mapping'):
                assert d['ID'] not in terminal
                terminal[d['ID']] = a
    assert set(terminal) == (set(proposals) if active else set())
    return terminal, queued, new


def vector_pairs(requests, kernels):
    # FIR launches are serialized by the original harness. The same launch
    # ordinal and vector address identify useful work after immutable retries.
    starts = [k['BeginNS'] for k in kernels]
    assert all(a['EndNS'] <= b['BeginNS'] for a, b in zip(kernels, kernels[1:]))
    result = {}
    for q in requests:
        if q['Path'] != 'vector':
            continue
        launch = bisect.bisect_right(starts, q['OriginalStartNS']) - 1
        assert launch >= 0 and kernels[launch]['GPU'] == q['GPU'] and q['EndNS'] <= kernels[launch]['EndNS']
        k = launch, q['GPU'], q['VA'], q['Bytes'], q['Write']
        assert k not in result
        result[k] = q
    return result


def evaluate(path, baseline_path, profile, repetition):
    r, cfg = load(path / 'run.json'), load(path / 'config.json')
    base = load(baseline_path / 'run.json')
    assert load(path / 'verified.json')['signature'] == load(baseline_path / 'verified.json')['signature']
    pid = cfg['pid']
    requests = logical(path)
    assert len(requests) == r['cu_completed_logical_requests']
    base_requests = logical(baseline_path)
    initial = {(x['Page']['PID'], x['Page']['VAddr'] // 4096): x for x in cfg['initial_mappings']}
    eligible = {k for k, x in initial.items() if x['Page']['Unified']}
    base_remote = [q for q in base_requests if q['Path'] != 'instruction' and page_key(q, pid) in eligible
                   and q['GPU'] != q['OwnerAtCompletion']]
    remote_pages = {demand_key(q, pid) for q in base_remote}
    shared = Counter((q['VA'] // 4096, q['GPU'], q['Write']) for q in base_requests
                     if q['Path'] == 'vector' and page_key(q, pid) in eligible)
    demands = defaultdict(list)
    locality = Counter()
    for q in requests:
        if q['Path'] != 'instruction':
            demands[demand_key(q, pid)].append(q)
            locality[q['GPU'], q['GPU'] == q['OwnerAtCompletion']] += 1
    for values in demands.values():
        values.sort(key=lambda q: (q['OriginalStartNS'], int(q['OriginalID'])))
    native, legacy = native_state(path, r, cfg, initial)
    trace, faults = trace_evidence(path, r, requests)
    handoffs = r.get('handoffs') or []
    unique, instances = prediction_scores(handoffs, initial, demands, trace)
    by_event, decisions, evidence, monitor_context = policy_records(path, handoffs)
    ppc = r.get('ppc') or {}
    assert len(decisions) == ppc.get('Evaluations', 0)
    terminal, queued, new = terminal_actions(path, decisions, by_event, cfg['active'])
    uses = {u['decision_id']: u for u in r['operation_uses'] or []}
    confirmed = {k for k, a in terminal.items() if a['Stage'] == 'confirmed'}
    assert set(uses) == confirmed
    assert set(native) == {k for k, u in uses.items() if u['kind'] == 'migrate'}
    assert len(new) == r.get('proactive_services', 0)
    kernels = [(k['BeginNS'], k['EndNS']) for k in r['metrics']['Kernels']]
    ends = sorted(round(q['EndNS'], 6) for q in requests)
    moved = Counter((e['token']['PID'], e['token']['VAddr'] // 4096) for e in native.values())
    admissions = defaultdict(list)
    for e in native.values():
        t = e['token']
        admissions[t['PID'], t['VAddr'] // 4096].append(e['times_ns']['admitted'])

    timeline, outcomes = [], []
    timely = {}
    map_scores = Counter()
    for id, a in terminal.items():
        decision = a['Decision']
        event_id = decision['Request']['Event']['event_id']
        p = by_event[event_id]['prediction']
        request = a.get('Request')
        key = decision['Request']['Page']['PID'], decision['Request']['Page']['VPN']
        assert event_id == p['event_id']
        if request:
            assert (request['PID'], request['VAddr'] // 4096) == key
            assert (request['DecisionID'], request['PredictionRequestID'], request['EventID']) == (id, p['request_id'], event_id)
        outcomes.append(dict(decision_id=id, prediction_event=event_id, native_id=request['ID'] if request else None,
                             stage=a['Stage'], reason=a['Failure'], time_ns=round(a['TimeS'] * 1e9, 6)))
        if id not in confirmed:
            continue
        u = uses[id]
        assert u['native_request_id'] == request['ID'] and u['confirmed_ns'] >= u['native_complete_ns']
        if u['kind'] == 'map':
            is_new = u['native_request_id'] in new
            map_scores['completed'] += 1
            if is_new:
                assert u['speculative'], 'new initiating PTE service needs a separate population'
                completion = u['native_complete_ns']
                stop = min((t for t in admissions[key] if t > completion), default=float('inf'))
                map_scores['new'] += 1
                map_scores['used'] += any(completion < q['EndNS'] < stop for q in demands[(*key, u['requester'])])
                map_scores['timely'] += u['timely_before_first_demand']
            else:
                ready = round(u['native_complete_ns']) == round(u['stages_ns']['native_admitted'])
                map_scores['ready' if ready else 'joined'] += 1
            continue
        operation = native[id]
        t = operation['times_ns']
        token = operation['token']
        destination = token['DestinationGPU']
        assert token['RequestID'] == request['ID'] and destination == u['destination'] == decision['To']
        assert token['SourceGPU'] == decision['From']
        assert u['native_binding'] == dict(Allocation=token['Allocation'], Version=token['Mapping'])
        assert round(u['native_complete_ns'], 6) >= t['complete']
        demand = demands[(*key, destination)]
        first = demand[0] if demand else None
        first_ns = round(first['OriginalStartNS'], 6) if first else None
        stop = min((x for x in admissions[key] if x > t['complete']), default=float('inf'))
        later = [q for q in demand if t['complete'] < round(q['OriginalStartNS'], 6) and q['EndNS'] < stop]
        assert all(q['OwnerAtCompletion'] == destination for q in later)
        role = 'initiating_demand'
        if u['speculative']:
            if first is None:
                role = 'speculative_unused'
            elif t['complete'] < first_ns:
                assert ns(p) < first_ns and later
                role = 'predicted_and_completed_early'
                assert (*key, destination) not in timely
                timely[(*key, destination)] = t['complete'], stop
            elif ns(p) < first_ns:
                role = 'predicted_early_completed_late'
            else:
                role = 'predicted_after_first_demand'
        copy = [(t['copy_started'], t['copy_complete'])]
        completions = bisect.bisect_right(ends, t['copy_complete']) - bisect.bisect_left(ends, t['copy_started'])
        assert completions == 0, 'logical CU work completed inside the asserted copy pause'
        qproof = queued[id].get('RequesterEvidence')
        source = decision.get('used_source_evidence') or {}
        assert qproof and source.get('Monitor')
        cause = decision['Cause']
        benefit = int(decision['Benefit'])
        if destination == u['requester']:
            assert benefit == cfg['remote_cost_ns'] * (decision['UsedRequesterEstimate'] - source['Value'])
        assert benefit > cfg['migration_cost_ns']
        copy_kernels = [i for i, (begin, end) in enumerate(kernels)
                        if begin < t['copy_complete'] and t['copy_started'] < end]
        timeline.append(dict(
            decision=decision, prediction=p, trigger=faults.get(event_id, p['visibility']),
            trigger_trace_joined=event_id in faults, native=operation, role=role, speculative=u['speculative'],
            requester_monitor=evidence(qproof, cause), source_monitor=evidence(source['Monitor'], cause),
            action_issue_ns=u['stages_ns']['issued'], native_receipt_ns=u['native_complete_ns'], confirmation_ns=u['confirmed_ns'],
            first_destination_request_id=first['OriginalID'] if first else None, first_destination_demand_ns=first_ns,
            first_destination_event=trace.get(first['OriginalID']) if first else None,
            prediction_lead_ns=first_ns - ns(p) if first else None,
            completion_lead_ns=first_ns - t['complete'] if first else None,
            later_local_use_ids=[q['OriginalID'] for q in later], copy_completions=completions,
            copy_inside_live_kernel_ns=previous.overlap(copy, kernels), copy_kernel_ordinals=copy_kernels,
        ))

    assert len(timeline) == len(native)
    assert len(outcomes) == ppc.get('Proposals', 0) if cfg['active'] else not outcomes
    assert map_scores['new'] == len(new)
    scored_timely = set(timely) & remote_pages
    paired = []
    access_numerator = 0
    attribution = None
    kernel_comparison = None
    if profile == 'fir':
        active_pairs = vector_pairs(requests, r['metrics']['Kernels'])
        base_pairs = vector_pairs(base_requests, base['metrics']['Kernels'])
        assert active_pairs.keys() == base_pairs.keys()
        assert all(q['Path'] == 'vector' for q in base_remote)
        for k, b in base_pairs.items():
            key = demand_key(b, pid)
            if key not in scored_timely or b['GPU'] == b['OwnerAtCompletion']:
                continue
            a = active_pairs[k]
            start, stop = timely[key]
            access_numerator += start < a['OriginalStartNS'] and a['EndNS'] < stop and a['GPU'] == a['OwnerAtCompletion']
        key_by_id = {q['OriginalID']: k for k, q in active_pairs.items()}
        for e in timeline:
            k = key_by_id[e['first_destination_request_id']]
            a, b = active_pairs[k], base_pairs[k]
            ak, bk = r['metrics']['Kernels'][k[0]], base['metrics']['Kernels'][k[0]]
            paired.append(dict(role=e['role'], decision_id=e['decision']['ID'], launch_ordinal=k[0],
                               gpu=k[1], va=k[2], active_id=a['OriginalID'], visibility_id=b['OriginalID'],
                               active_memory_ns=a['EndNS'] - a['OriginalStartNS'],
                               visibility_memory_ns=b['EndNS'] - b['OriginalStartNS'],
                               active_kernel_ns=ak['EndNS'] - ak['BeginNS'],
                               visibility_kernel_ns=bk['EndNS'] - bk['BeginNS']))
        a_parts, b_parts = previous.runtime(r), previous.runtime(base)
        a_parts['quiescence_after_output_ns'] = r['total_end_to_end_ns'] - r['workload_end_ns']
        b_parts['quiescence_after_output_ns'] = base['total_end_to_end_ns'] - base['workload_end_ns']
        attribution = {k: a_parts[k] - b_parts[k] for k in a_parts}
        assert abs(sum(attribution.values()) - (r['total_end_to_end_ns'] - base['total_end_to_end_ns'])) < .01
        affected = {i for e in timeline for i in e['copy_kernel_ordinals']}
        kernel_comparison = {}
        for label, indices in [('copy_intersection', affected), ('other', set(range(len(kernels))) - affected)]:
            active_ns = sum(kernels[i][1] - kernels[i][0] for i in indices)
            control = base['metrics']['Kernels']
            control_ns = sum(control[i]['EndNS'] - control[i]['BeginNS'] for i in indices)
            kernel_comparison[label] = dict(kernels=len(indices), active_ns=active_ns,
                                            visibility_ns=control_ns, delta_ns=active_ns - control_ns)
        assert abs(sum(g['delta_ns'] for g in kernel_comparison.values()) - attribution['kernel_service_sum_ns']) < .01
    elif scored_timely:
        # Convolution can repeat the same coalesced address in concurrent
        # workgroups. Do not manufacture an exact per-access identity pair.
        access_numerator = None

    sample = []
    sampled = Counter()
    if repetition == 1 and cfg['mode'] in ('count-combined', 'count-migrate'):
        for d in decisions:
            reason = d['Action'], d['Reason']
            if d['Action'] == 'migrate' or sampled[reason] >= 3:
                continue
            sampled[reason] += 1
            p = by_event[d['Request']['Event']['event_id']]['prediction']
            key = d['Request']['Page']['PID'], d['Request']['Page']['VPN'], p['gpu_id']
            first = next(iter(demands[key]), None)
            proof = p['initiating'].get('estimate_evidence')
            sample.append(dict(prediction=p, decision=d, trigger=faults.get(p['event_id'], p['visibility']),
                               requester_monitor_history=monitor_context(p),
                               original_requester_monitor=evidence(proof, d['Cause']),
                               source_monitor=evidence((d.get('used_source_evidence') or {}).get('Monitor'), d['Cause']),
                               first_demand=first, first_demand_event=trace.get(first['OriginalID']) if first else None))

    metrics = r['metrics']
    speculative = [e for e in timeline if e['speculative']]
    roles = Counter(e['role'] for e in timeline)
    service_spans = [(e['times_ns']['admitted'], e['times_ns']['complete']) for e in native.values()]
    copy_spans = [(e['times_ns']['copy_started'], e['times_ns']['copy_complete']) for e in native.values()]
    sync = dict(admission_to_finish_union_ns=previous.duration(service_spans), copy_union_ns=previous.duration(copy_spans),
                all_paused_union_ns=previous.duration([e['guaranteed_all_paused_ns'] for e in native.values()]),
                service_inside_live_kernel_ns=previous.overlap(service_spans, kernels),
                copy_inside_live_kernel_ns=previous.overlap(copy_spans, kernels),
                logical_completions_during_copy=sum(e['copy_completions'] for e in timeline))
    reasons = Counter((d['Action'], d['Reason']) for d in decisions)
    summary = dict(profile=profile, mode=cfg['mode'], repetition=repetition, complete_ns=r['total_end_to_end_ns'],
        verified_work=r['per_gpu_work'], logical_requests=len(requests), attempts_replayed=r['cu_replayed_attempts'],
        unique_accuracy=unique, instance_accuracy=instances, handoffs=len(handoffs), stream=r.get('stream'), ppc=ppc,
        known_initiating_estimates=sum(h['prediction']['initiating']['estimated_accesses'] is not None for h in handoffs),
        known_requester_decisions=sum(d['UsedRequesterEstimate'] is not None for d in decisions),
        observed_source_estimates=sum(bool(d.get('used_source_evidence')) for d in decisions),
        reasons=[dict(action=k[0], reason=k[1], count=n) for k, n in sorted(reasons.items())],
        native_outcomes=dict(Counter(a['stage'] for a in outcomes)), migration_roles=dict(roles),
        source_releases=len(native), legacy_demand_copies=len(legacy), repeated_moves=sum(n - 1 for n in moved.values()),
        data_accuracy=ratio(sum(bool(e['later_local_use_ids']) for e in speculative), len(speculative)),
        pte_accuracy=ratio(map_scores['used'], map_scores['new']), pte=dict(map_scores),
        page_coverage=ratio(len(scored_timely), len(remote_pages)),
        access_coverage=ratio(access_numerator, len(base_remote)) if access_numerator is not None else None,
        copy_bytes=metrics['CopyBytes'], rdma_requests=metrics['RemoteRequests'], rdma_payload_bytes=metrics['RemoteBytes'],
        rdma_wire_bytes=metrics['RDMAWireBytes'], pmc_wire_bytes=metrics['PMCWireBytes'], per_gpu_traffic=metrics['PerGPU'],
        local_remote_by_gpu=[dict(gpu=k[0], local=k[1], requests=n) for k, n in sorted(locality.items())],
        synchronization=sync, full_time_delta_vs_visibility_ns=r['total_end_to_end_ns'] - base['total_end_to_end_ns'],
        disjoint_time_delta_vs_visibility_ns=attribution, paired_kernel_comparison=kernel_comparison,
        eligible_page_accesses=[dict(vpn=k[0], gpu=k[1], write=k[2], requests=n) for k, n in sorted(shared.items())])
    return summary, dict(native_actions=outcomes, legacy=legacy, completed_migration_timelines=timeline,
                         sampled_policy_decisions=sample, first_demand_pairs=paired)


def main():
    phase = sys.argv[1] if len(sys.argv) == 2 else 'evaluation'
    assert phase in ('pilots', 'evaluation')
    binary = check_seal()
    cohort = OUT / phase
    assert load(cohort / 'PASS.json')['binary_sha256'] == binary
    commands = load(cohort / 'commands.json')
    destination = OUT / (phase + '-analysis')
    destination.mkdir(exist_ok=True)
    summaries = []
    for c in commands:
        assert c['binary_sha256'] == binary and c['exit_code'] == 0
        profile, mode, rep = c['profile'], c['mode'], c['repetition']
        s, detail = evaluate(cohort / c['name'], cohort / f'{profile}-{rep}-visibility', profile, rep)
        write(destination / (c['name'] + '.json'), detail)
        summaries.append(s)
        print(c['name'], s['complete_ns'], 'native releases', s['source_releases'], flush=True)
    timings = {}
    for profile in ('fir', 'convolution'):
        cases = [s for s in summaries if s['profile'] == profile]
        modes = {s['mode'] for s in cases}
        timings[profile] = {}
        base = {m: [s['complete_ns'] for s in cases if s['mode'] == m] for m in ('off', 'visibility')}
        for mode in sorted(modes):
            raw = [s['complete_ns'] for s in cases if s['mode'] == mode]
            timings[profile][mode] = dict(raw_ns=raw, **bounds(raw),
                active_minus_stock_ns=[a - b for a, b in zip(raw, base['off'])],
                active_minus_visibility_ns=[a - b for a, b in zip(raw, base['visibility'])])
    write(destination / 'measurements.json', summaries)
    write(destination / 'timings.json', timings)
    print('Verified', len(summaries), 'runs with frozen executable', binary, flush=True)


if __name__ == '__main__':
    main()
