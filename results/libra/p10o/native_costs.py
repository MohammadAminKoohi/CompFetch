"""Bounded read-only timing joins; service durations are not additive stalls."""
import collections,statistics
from run import OUT,load,rows,write,check_seal
def union(intervals):
    end=total=0
    for a,b in sorted(intervals):
        assert a<=b
        total+=max(0,b-max(a,end));end=max(end,b)
    return total
def ns(e):return round(e['sim_time_s']*1e9)
def analyze(p):
    r=load(p/'run.json');ks=r['metrics']['Kernels'];begin=min(k['BeginNS'] for k in ks);end=max(k['EndNS'] for k in ks);u=union((k['BeginNS'],k['EndNS'])for k in ks)
    out=dict(case=p.name,complete_ns=r['total_end_to_end_ns'],disjoint_driver_boundary_partition_ns=dict(initialization=begin,kernel_command_union=u,gaps_between_kernel_commands=end-begin-u,after_last_kernel=r['total_end_to_end_ns']-end),boundary_caveat='Driver launch-send to kernel-response-retrieve intervals include dispatch, memory, control and waiting; not CU busy utilization.')
    assert sum(out['disjoint_driver_boundary_partition_ns'].values())==out['complete_ns']
    m=load(p/'memory-profile.json');services={}
    for category,tag in [('RDMA','.ToOutside'),('DRAM','.DRAM[')]:
        z=[v for k,v in m.items() if tag in k]
        if not z:continue
        count=sum(x['Completed']for x in z);area=sum(x['OutstandingAreaNS']for x in z)
        services[category]=dict(ports=len(z),completed=count,mean_service_ns=sum(x['SumNS']for x in z)/count,max_service_ns=max(x['MaxNS']for x in z),largest_single_port_outstanding=max(x['MaxOutstanding']for x in z),summed_mean_outstanding=area/out['complete_ns'])
    out['timed_memory_service']=services
    output=[]
    for e in rows(p/'causal.jsonl.gz'):
        if e['Scope']=='driver_gpu' and e['Direction']=='send' and e['Epoch']is None and ns(e)>=end and e['Type'].endswith(('.FlushReq','.MemCopyD2HReq')):output.append(e)
    assert output
    first=min(output,key=ns);cut=ns(first)
    tail=dict(last_kernel_response_ns=end,first_output_control=first,after_kernel_before_output_control_ns=cut-end,output_control_to_end_ns=out['complete_ns']-cut,caveat='Disjoint elapsed boundaries. Output-control interval includes required flushes and DMA; native service intervals below are not added to elapsed time.')
    assert tail['after_kernel_before_output_control_ns']+tail['output_control_to_end_ns']==out['disjoint_driver_boundary_partition_ns']['after_last_kernel']
    if (p/'actions.jsonl.gz').exists():
        issued={};terminal={}
        for a in rows(p/'actions.jsonl.gz'):
            d=a.get('Decision')or{};id=d.get('ID')
            if a['Stage']=='issued':issued[id]=a
            elif a['Stage']in ('confirmed','rejected'):terminal[id]=a
        uses={u['decision_id']:u for u in r['operation_uses']};spans=[];parts=collections.Counter()
        for id,a in issued.items():
            b=terminal[id];lo=max(end,round(a['TimeS']*1e9));hi=min(cut,round(b['TimeS']*1e9))
            if hi<=lo:continue
            if b['Stage']=='rejected':kind='native_rejected_attempt'
            else:
                u=uses[id];kind=('speculative_data'if u['speculative']else'initiating_data')if u['kind']=='migrate'else'mapping'
            spans.append(dict(begin_ns=lo,end_ns=hi,role=kind,decision_id=id,native_request_id=a['Request']['ID']));parts[kind]+=hi-lo
        spans.sort(key=lambda x:x['begin_ns']);assert all(a['end_ns']<=b['begin_ns']for a,b in zip(spans,spans[1:]))
        tail.update(serialized_executor_service_by_role_ns=dict(parts),queue_tick_and_other_gap_ns=cut-end-sum(parts.values()),all_native_spans=spans)
        assert tail['queue_tick_and_other_gap_ns']>=0
    out['post_kernel_disjoint_partition']=tail
    hist=r.get('migration_history')or[]
    if not hist:return out
    released={};reused=[]
    for h in hist:
        k=h['Token'];dst=k['DestinationGPU'],h['Committed']['PAddr']
        if dst in released:
            old=released.pop(dst)
            assert old['source_release_s']<=h['Times']['reserved']
            reused.append(dict(GPU=dst[0],PA=dst[1],previous=old,current_token=k,different_logical_birth=old['allocation']!=k['Allocation']))
        assert h['SourceReleased'] and h['SourceRetired']
        src=k['SourceGPU'],k['SourcePA'];assert src not in released
        released[src]=dict(PID=k['PID'],VPN=k['VAddr']//4096,allocation=k['Allocation'],mapping=k['Mapping'],epoch=k['Epoch'],source_release_s=h['Times']['source_released'])
    out['actual_migration_destination_frame_reuse']=dict(count=len(reused),different_logical_births=sum(x['different_logical_birth']for x in reused),events=reused,scope='Actual migration reservations matching an earlier checked source release; controlled allocation-reuse tests remain separate.')
    t=[{k:round(v*1e9)for k,v in h['Times'].items()}for h in hist]
    out['migration_interval_union_ns']=union((x['admitted'],x['complete'])for x in t)
    stages={}
    for name,a,b in [('admission','admitted','reserved'),('close_and_drain','reserved','drained'),('selective_cache_TLB_and_aggregate_delivery','drained','invalidated'),('isolation','invalidated','isolated'),('copy','copy_started','copy_complete'),('commit_retire_release','copy_complete','complete')]:
        v=[x[b]-x[a]for x in t];stages[name]=dict(min=min(v),median=statistics.median(v),max=max(v),sum_service_ns=sum(v))
    out['native_stage_durations_ns']=stages
    k=hist[0]['Token'];sent={};acks={};aggregate=[]
    for e in rows(p/'causal.jsonl.gz'):
        if e['Scope'] in ('cp_cache','cp_tlb'):
            if e['Direction']=='send' and e['Epoch']==k and e['Type'].endswith('.FlushReq'):sent[e['ID']]=e
            elif e['Direction']=='retrieve' and e['RespondTo']in sent:acks[e['RespondTo']]=e
        if e['Epoch']==k and e['Scope']=='driver_gpu' and e['Direction']=='retrieve' and e['Type'].endswith('.ShootDownCompleteRsp')and not e.get('producer_closure',False):aggregate.append(e)
    assert len(sent)==len(acks)==836 and len(aggregate)==4
    by_gpu=[]
    for g in range(1,5):
        z=[a for a in acks.values()if a['GPU']==g];a=next(a for a in aggregate if a['GPU']==g);last=max(z,key=ns)
        by_gpu.append(dict(GPU=g,child_ACKs=len(z),last_child_ACK=last,aggregate_driver_ACK=a,after_last_child_to_driver_ns=ns(a)-ns(last)))
    copy_begin,copy_end=t[0]['copy_started'],t[0]['copy_complete'];data=collections.Counter();examples=[]
    for q in rows(p/'requests.jsonl.gz'):
        if q['ReplayedAs']:continue
        assert q['Completions']==1
        if copy_begin<q['EndNS']<copy_end and q['VA']//4096!=k['VAddr']//4096:
            data[q['GPU'],q['Path']]+=1
            if len(examples)<8:examples.append({a:q[a]for a in ('ID','GPU','CU','VA','Path','StartNS','EndNS')})
    out['first_epoch']=dict(token=k,times_ns=t[0],per_GPU_child_to_driver=by_gpu,unrelated_completions_inside_copy=[dict(GPU=g,path=p,count=n)for(g,p),n in sorted(data.items())],representative_completions=examples,interpretation='Gap is after actual cache/TLB child ACKs. Trace does not resolve CP sender/NIC/network/driver arbitration separately; no claim that it is dirty-cache work or pure application stall.')
    return out
check_seal();dest=OUT/'native-costs';dest.mkdir(exist_ok=True)
for c in load(OUT/'pilots/commands.json'):
    s=analyze(OUT/'pilots'/c['name']);write(dest/(c['name']+'.json'),s);print(c['name'],s['disjoint_driver_boundary_partition_ns'],flush=True)
