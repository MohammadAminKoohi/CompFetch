#!/usr/bin/env python3
"""P8R retrospective opportunities and hypothetical overhead, never online policy.

Reads the existing complete P8Q observations. It issues no predictions/actions,
does not reorder the original stream, and cannot change simulator state.
"""
import argparse
import bisect
from collections import Counter, defaultdict
import gzip
import hashlib
import json
from pathlib import Path
import statistics


def records(path):
    with gzip.open(path, "rt") as f:
        for line in f:
            yield json.loads(line)


def write(out, name, obj):
    (out / name).write_text(json.dumps(obj, indent=2, sort_keys=True) + "\n")


def distribution(xs):
    return dict(n=len(xs), minimum=min(xs), median=statistics.median(xs),
                maximum=max(xs)) if xs else None


def remaining(times, t):
    return len(times) - bisect.bisect_left(times, t)


def equation2(remote, migration, owner, requester):
    # The paper's strict inequality; this does not select an online operation.
    return remote * (requester - owner) > migration


def service_queue(jobs, service, batch=1):
    """Hypothetical single CPU server; original arrivals, no GPU rescheduling.

    Batch consecutive notifications already queued when the server is available.
    No look-ahead waiting to assemble a full batch. Returns per-job finish times.
    """
    end, i, done = 0, 0, []
    while i < len(jobs):
        start = max(end, jobs[i])
        j = i + 1
        while j < len(jobs) and j - i < batch and jobs[j] <= start:
            j += 1
        end = start + service
        done.extend([end] * (j - i))
        i = j
    return done


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--cohort", type=Path, default=Path("results/libra/p08q/validated"))
    p.add_argument("--out", type=Path, required=True)
    a = p.parse_args()
    a.out.mkdir(parents=True, exist_ok=True)
    active_dir = a.cohort / "stream-count-pte-1"
    shadow_dir = a.cohort / "stream-count-shadow-1"
    active = json.loads((active_dir / "run.json").read_text())
    cfg = json.loads((shadow_dir / "config.json").read_text())
    shadow = json.loads((shadow_dir / "run.json").read_text())
    assert active['complete'] and shadow['complete'] and active['synthetic_triggers'] == shadow['synthetic_triggers'] == 0
    remote, migration = cfg['remote_cost_ns'], cfg['migration_cost_ns']
    assert (remote, migration) == (370, 4648)  # Existing frozen experiment, not tuning.
    initial = {(x['Page']['PID'], x['Page']['VAddr']//4096): x for x in cfg['initial_mappings']}
    demands, completed, rdma, faults, candidates = (defaultdict(list) for _ in range(5))
    counts = Counter()
    last_id = 0
    for r in records(shadow_dir / "trace.jsonl.gz"):
        assert r['event_id'] > last_id
        last_id = r['event_id']
        counts[r['event_type']] += 1
        assert r['vpn'] == r['virtual_address']//r['page_bytes'] and r['page_bytes'] == 4096
        key = (r['process_id'], r['vpn'], r['gpu_id'])
        if r['event_type'] == 'demand_access' and r['access_path'] != 'instruction':
            demands[key].append(round(r['sim_time_s']*1e9, 6))
        if r['event_type'] == 'demand_complete' and r['access_path'] != 'instruction':
            completed[key].append(round(r['sim_time_s']*1e9, 6))
        if r['event_type'] == 'remote_access':
            assert initial[key[:2]]['Page']['DeviceID'] != key[2]
            rdma[key].append(round(r['sim_time_s']*1e9, 6))
        if r['event_type'] == 'visibility_fault':
            assert r['visibility']['requester_was_absent']
            faults[key].append(round(r['sim_time_s']*1e9, 6))
    for h in shadow['handoffs']:
        pred = h['prediction']
        for c in pred['candidates']:
            candidates[(pred['process_id'], c['vpn'], pred['gpu_id'])].append(pred['sim_time_s']*1e9)
    assert counts['remote_access'] == shadow['metrics']['RemoteRequests'] == 4352
    assert counts['visibility_fault'] == 65
    rows = []
    # Population: every actually remote-demanded logical page, once. A/B/C is
    # economic under a counterfactual safe one-shot lifecycle; eligibility is
    # separately recorded because all current stationary pages reject migration.
    for pid, vpn in sorted({k[:2] for k in rdma}):
        owner = initial[(pid, vpn)]['Page']['DeviceID']
        dest = 3 - owner
        key = (pid, vpn, dest)
        ts, os = demands[key], demands[(pid, vpn, owner)]
        assert ts and rdma[key]
        trigger = min(faults[key]) if faults[key] else None
        pred = min(candidates[key]) if candidates[key] else None
        admission = trigger if pred is None else min(trigger, pred) if trigger is not None else pred
        assert admission is not None
        ready = admission + migration
        # Future used only here, after capture, to score an optimistic oracle.
        req_after, own_after = remaining(ts, ready), remaining(os, ready)
        remote_after = remaining(rdma[key], ready)
        # Future owner CU requests are a conservative proxy for newly imposed
        # remote traffic. They are NOT measured counterfactual RDMA transactions.
        eq_benefit = remote * (req_after-own_after)
        traffic_net = remote_after-own_after
        window_category = 'B' if equation2(remote, migration, own_after, req_after) and traffic_net*302 > migration else 'C' if remote_after*302 > migration and own_after else 'A'
        # A perfect retrospective handoff may start after the source's last
        # use, even when MMP did not predict this page. Keep this population
        # distinct from opportunities reachable at recorded candidate times.
        last_owner_complete = completed[(pid,vpn,owner)][-1] if completed[(pid,vpn,owner)] else None
        oracle_start = last_owner_complete+1 if last_owner_complete is not None and last_owner_complete < ts[0] else 0
        oracle_ready = oracle_start+migration
        oracle_req = remaining(ts,oracle_ready)
        oracle_owner = remaining(os,oracle_ready)
        oracle_remote = remaining(rdma[key],oracle_ready)
        category = 'B' if equation2(remote,migration,oracle_owner,oracle_req) and (oracle_remote-oracle_owner)*302>migration else 'C' if len(rdma[key])*302>2*migration and os and os[-1]>ts[-1] else 'A'
        rows.append(dict(pid=pid, vpn=vpn, owner=owner, requester=dest,
            page_bytes=4096, allocation=initial[(pid,vpn)]['Binding']['Allocation'],
            mapping_version=initial[(pid,vpn)]['Binding']['Version'],
            physical_address=initial[(pid,vpn)]['Page']['PAddr'],
            data_demands_by_gpu={str(g):len(demands[(pid,vpn,g)]) for g in [1,2]},
            remote_transactions=len(rdma[key]), first_trigger_ns=trigger,
            earliest_original_candidate_ns=pred, assumed_admission_ns=admission,
            assumed_complete_ns=ready, first_requester_demand_ns=ts[0],
            last_requester_demand_ns=ts[-1], last_owner_demand_ns=os[-1] if os else None,
            last_owner_completion_ns=last_owner_complete,
            candidate_lead_to_first_demand_ns=ts[0]-pred if pred is not None else None,
            first_demand_waiting_bound_ns=max(0,ready-ts[0]),
            future_requester_demands=req_after, future_owner_demands=own_after,
            future_remote_transactions=remote_after, equation2_benefit_ns=eq_benefit,
            equation2_profitable=eq_benefit>migration,
            transaction_surplus_ns=traffic_net*302-migration,
            economic_category=category,recorded_candidate_window_category=window_category,
            oracle_handoff_ns=oracle_start,oracle_ready_ns=oracle_ready,
            oracle_removable_transactions=oracle_remote if category=='B' else 0,
            oracle_transaction_surplus_ns=(oracle_remote-oracle_owner)*302-migration if category=='B' else 0,
            executable_now=False,
            blocker='stationary_visibility_registration_cannot_migrate',
            first_rdma_ns=rdma[key][0],last_rdma_ns=rdma[key][-1]))
    write(a.out,'per-page-opportunities.json',rows)
    categories=Counter(x['economic_category'] for x in rows)
    eligible=[x for x in rows if x['economic_category']=='B']
    write(a.out,'opportunity-summary.json',dict(
        evidence_class='retrospective_fixed_trace_analytical_upper_bound_not_execution_time',
        source=str(shadow_dir), source_trace_sha256=hashlib.sha256((shadow_dir/'trace.jsonl.gz').read_bytes()).hexdigest(),
        page_bytes=4096, observed_counts=counts, remote_pages=len(rows), categories={k:categories[k] for k in 'ABC'},
        all_allocated_page_categories=dict(A=len(initial)-len(rows)+categories['A'],B=categories['B'],C=categories['C']),
        allocated_pages=len(initial),
        category_definitions=dict(A='no beneficial handoff established under the stated retrospective bounds',B='a perfect one-shot handoff after source last use passes both Equation2 and transaction bounds',C='isolated remote phase could benefit but future owner reuse defeats one-shot net bound; round-trip movement might help'),
        recorded_trigger_candidate_window_categories=dict(Counter(x['recorded_candidate_window_category'] for x in rows)),
        currently_executable_migration_pages=0,
        costs_ns=dict(local_serial_probe=68,remote_serial_probe=remote,incremental_remote=302,migration_policy=migration),
        limitations=['302/370ns are prior serialized probes, not every CU access latency', 'CU requests, RDMA transactions, and local-cache hits are distinct populations', 'new source remote transactions are unobserved; source CU count is a conservative proxy', 'oracle ignores inter-page interference and shared global drain; additive service savings are not critical-path speedup'],
        no_migration=dict(remote_transactions=counts['remote_access'],pmc_bytes=0),
        independent_page_oracle=dict(pages=len(eligible),removable_remote_transactions=sum(x['oracle_removable_transactions'] for x in eligible),copy_bytes=len(eligible)*4096,
            summed_incremental_service_surplus_ns=sum(x['oracle_transaction_surplus_ns'] for x in eligible),
            predicted_candidates_with_positive_lead=sum(x['candidate_lead_to_first_demand_ns'] is not None and x['candidate_lead_to_first_demand_ns']>=migration for x in eligible))))
    # Owner reporting: full proof changes matter even when counts saturate.
    prior, reports, coalesced, report_times, coalesced_times = {},0,0,[],[]
    for r in records(active_dir/'pipeline.jsonl.gz'):
        if r['kind']=='local_owner_estimate':
            d=r['data'];k=(d['Page']['PID'],d['Page']['VPN'],d['Source']['gpu_id'])
            sig=json.dumps({k:d[k] for k in ['Source','Count','Monitor','Binding']},sort_keys=True)
            reports+=1;report_times.append(r['cause']['sim_time_s']*1e9)
            if prior.get(k)!=sig:
                coalesced+=1
                coalesced_times.append(r['cause']['sim_time_s']*1e9)
            prior[k]=sig
        # Original pipeline sample audits are consumed, not reconstructed.
    assert reports==active['modeled_counter']['LocalReports']==22029
    # Derived MMAT sample proofs in original Predictions / reports identify the
    # exact threshold delivery times, including samples without predictions.
    sample_by_id={}
    for r in records(active_dir/'pipeline.jsonl.gz'):
        if r['kind']=='samples':
            for i,receipt in enumerate(r['data']):
                assert receipt['status']=='applied'
                sample_by_id[r['cause']['id']+':'+str(i)]=r['cause']['sim_time_s']*1e9
    assert len(sample_by_id)==active['estimator']['Samples']==1455
    decisions=[d for h in active['handoffs'] for d in h['ppc']['Entries']]
    known=[]
    for d in decisions:
        source=d.get('used_source_evidence')
        if source is not None and d['UsedRequesterEstimate'] is not None:
            own,req=source['Value'],d['UsedRequesterEstimate']
            known.append(dict(vpn=d['Request']['Page']['VPN'],owner_estimate=own,requester_estimate=req,
                benefit_ns=remote*(max(own,req)-own),migration_profitable=equation2(remote,migration,own,max(own,req)),action=d['Action'],reason=d['Reason']))
    write(a.out,'actual-ppc-costs.json',dict(evaluations=len(decisions),known_comparisons=known,decision_reasons=Counter(d['Reason'] for d in decisions),migrate_proposals=sum(d['Action']=='migrate' for d in decisions),limitation='Actual causal estimates are historical MMAT values; oracle remaining counts never replace them'))
    write(a.out,'owner-report-audit.json',dict(reports=reports,distinct_full_proof_per_page=coalesced,identical_consecutive_per_page=reports-coalesced,existing_counter_samples=active['estimator']['Samples'],sample_audit_records=len(sample_by_id),classification='untimed callbacks, not measured CPU interrupts',coalescing='proposal only; preserve page/GPU/CU/token/native lifetime/value/full proof; no simulator or policy change'))
    uses=active['operation_uses']; new=[u for u in uses if u['speculative'] and (u['first_data_demand_ns']<0 or u['stages_ns']['native_admitted']<u['first_data_demand_ns'])]
    useful=[u for u in new if u['later_data_demands']>0]
    assert len(new)==16 and len(useful)==15
    redundant=[u for u in uses if u['speculative'] and u['stages_ns']['native_completed']==u['stages_ns']['native_admitted']]
    assert len(redundant)==1 and redundant[0]['vpn']==65
    ready_evidence=[]
    for r in records(active_dir/'trace.jsonl.gz'):
        u=redundant[0]
        if r['event_type']=='visibility_grant' and (r['process_id'],r['vpn'],r['gpu_id'])==(u['pid'],u['vpn'],u['requester']) and r['sim_time_s']*1e9<u['stages_ns']['queued']:
            ready_evidence.append(r)
    assert ready_evidence, 'redundant request lacks earlier demand Ready proof'
    write(a.out,'mapping-observations.json',dict(redundant_ready=redundant,real_uses=uses,
        preceding_demand_ready_evidence=ready_evidence,
        useful_prefetch_slack_ns=distribution([u['first_data_demand_ns']-u['native_complete_ns'] for u in useful]),
        queue_wait_ns=distribution([u['stages_ns']['issued']-u['stages_ns']['queued'] for u in uses]),
        queue_to_confirm_ns=distribution([u['confirmed_ns']-u['stages_ns']['queued'] for u in uses])))
    # Fixed-arrival sensitivity, not new timed GPU experiments. Predefine a grid
    # rather than search costs until a benefit appears. Only late native maps
    # could consume demand-path slack; no CPU call count is blindly serialized.
    sensitivity=[]
    for delivery in [0,100,1000,10000,100000,200000]:
        for cpu_per_prediction in [0,100,1000,10000]:
            end=0;by_id={}
            for h in active['handoffs']:
                pred=h['prediction'];end=max(end,pred['sim_time_s']*1e9+delivery)+cpu_per_prediction
                by_id[pred['request_id']]=end-pred['sim_time_s']*1e9
            delayed=[];finish=0
            for u in uses:
                s=u['stages_ns'];start=max(finish,s['issued']+by_id[u['prediction_request_id']])
                finish=start+(s['native_completed']-s['issued'])+2
                if u in useful:delayed.append(dict(vpn=u['vpn'],late=finish>u['first_data_demand_ns'],slack=u['first_data_demand_ns']-finish))
            sensitivity.append(dict(hypothetical_delivery_ns=delivery,hypothetical_cpu_service_ns_per_prediction=cpu_per_prediction,
                timely_of_15=sum(not u['late'] for u in delayed),min_slack_ns=min(u['slack'] for u in delayed),
                interpretation='fixed recorded arrivals only; demand joins/changed faults require a timed rerun; not workload time'))
    transport=[]
    for header in [32,64,128]:
        for bandwidth in [16,32,64]:
            # Hypothetical GB/s = bytes/ns. Fifty-two actual req/ACK packets.
            total=52*header/bandwidth
            transport.append(dict(header_bytes=header,bandwidth_GB_s=bandwidth,aggregate_serialization_ns=total,
                remaining_480ns_budget_if_entirely_exposed=480-total))
    write(a.out,'overhead-sensitivity.json',dict(evidence_class='hypothetical_analytical_sensitivity_not_measured_hardware_or_GPU_time',
        measured_visibility_saving_ns=480,measured_stock_saving_ns=-1618,
        allowable_net_exposed_extra_critical_path_ns=480,
        extra_exposed_work_bounds=[dict(extra_ns=n,visibility_saving_ns=480-n,stock_saving_ns=-1618-n) for n in [0,100,250,480,500,1000,5000]],
        exposed_fraction_budget=dict(threshold_samples_ns_per_item=480/1455,owner_report_callbacks_ns_per_item=480/22029,coalesced_owner_reports_ns_per_item=480/coalesced,predictions_ns_per_item=480/50,ppc_page_evaluations_ns_per_item=480/178,physical_commands_ns_per_item=480/26),
        warning='Per-item budgets apply ONLY to wholly nonoverlapping critical-path work. They are not per-callback interrupt latencies.',
        queued_threshold_notifications=[dict(service_ns=n,batch=b,last_finish_ns=service_queue(sorted(sample_by_id.values()),n,b)[-1],tail_ns_only_if_all_notifications_must_drain_before_workload_end=max(0,service_queue(sorted(sample_by_id.values()),n,b)[-1]-active['workload_end_ns'])) for n in [100,1000,10000] for b in [1,16]],
        queued_owner_reports=[dict(population=label,messages=len(arrivals),service_ns=n,batch=b,last_finish_ns=service_queue(arrivals,n,b)[-1],tail_ns_only_if_all_reports_must_drain_before_workload_end=max(0,service_queue(arrivals,n,b)[-1]-active['workload_end_ns'])) for label,arrivals in [('all_callbacks_as_messages_upper_bound',report_times),('unchanged_proofs_coalesced',coalesced_times)] for n in [100,1000] for b in [1,16]],
        fixed_arrival_overlap_grid=sensitivity,control_serialization=transport,
        physical_map_latency_scenarios=[dict(extra_service_ns=n,total_new_service_ns=32+n,serial_service_work_ns=16*(32+n),warning='aggregate service work is not critical-path runtime') for n in [0,32,100,1000]],
        modeled_counter_threshold_delivery_latency='absent',owner_transport_latency='absent',cpu_ppc_timing='absent'))
    timing={}
    for mode in ['off','visibility','count-shadow','count-pte']:
        rr=[json.loads(p.read_text()) for p in sorted(a.cohort.glob('stream-'+mode+'-*/run.json'))]
        timing[mode]={k:dict(raw=[r[k] for r in rr],median=statistics.median(r[k] for r in rr)) for k in ['initialization_end_ns','kernel_span_ns','workload_end_ns','total_end_to_end_ns']}
    write(a.out,'timing-populations.json',timing)
    latencies=defaultdict(list)
    for q in records(shadow_dir/'requests.jsonl.gz'):
        if q['Path']=='instruction':continue
        assert q['Completions']==1 and q['EndNS']>=q['StartNS']
        scope='owner_local' if q['GPU']==q['Owner'] else 'remote_owner'
        latencies[scope].append(q['EndNS']-q['StartNS'])
    write(a.out,'cu-latency-populations.json',{k:dict(distribution(v),at_most_68ns=sum(t<=68 for t in v),warning='whole CU-request latency includes cache hits/coalescing/overlap; not each RDMA transaction latency') for k,v in latencies.items()})
    print('PASS P8R descriptive analysis:',len(rows),'remote pages;',dict(categories),'; reports',reports,'->',coalesced,'distinct proofs')


if __name__ == '__main__':
    main()
