"""Original candidate-instance PPC choices, classified only offline."""
import bisect,collections
from run import OUT,load,rows,write
for kind in ('tier1','gpu'):
    name='1-uncacheable-'+kind+'-selective';p=OUT/'pilots'/name;r=load(p/'run.json')
    candidates=load(OUT/'candidates'/(name+'.json'))['candidates']
    byevent={}
    for x in candidates:
        for q in x['predictions']:byevent[q['event'],x['VPN'],x['requester']]=(x,q)
    decisions=[d for h in r['handoffs']for d in h['ppc']['Entries']if d['Request']['Speculative']]
    resumed=[]
    for a in rows(p/'pipeline.jsonl.gz'):
        if a['kind']=='native_resume':resumed.extend(d for d in a['data']['Decisions']if d['Request']['Speculative'])
    assert len(decisions)==len(byevent)
    matrix=collections.Counter();joined=[]
    for stage,ds in [('original',decisions),('resumed',resumed)]:
        for d in ds:
            req=d['Request'];ev=req['Event'];x,q=byevent[ev['event_id'],req['Page']['VPN'],ev['gpu_id']]
            assert q['request']==ev['request_id'] and q['CU']==ev['sm_id']
            population=x['classification']
            if population=='later_requester_demand':population='correct_before_first_demand'if x['first_requester_ns']>q['ns']else'first_demand_already_occurred'
            # The unique candidate may be correct because an earlier instance
            # precedes demand. Keep later instances after final use distinct.
            if x['last_requester_ns']is not None and x['last_requester_ns']<=q['ns']:population='requester_demand_only_before_this_instance'
            matrix[stage,population,d['Action'],d['Reason']]+=1
            joined.append(dict(stage=stage,offline_population=population,birth=x['birth'],prediction=q,decision=d))
    write(OUT/'candidates'/(name+'-policy.json'),dict(case=name,original_candidate_instances=len(decisions),resumed_candidate_evaluations=len(resumed),population_contract='Original instance and requester identity; future-use labels are offline only. Resume is not a new prediction.',matrix=[dict(stage=s,population=p,action=a,reason=b,count=n)for(s,p,a,b),n in sorted(matrix.items())],all_original_and_resumed_candidate_decisions=joined))
    print(name,len(decisions),len(resumed),flush=True)
