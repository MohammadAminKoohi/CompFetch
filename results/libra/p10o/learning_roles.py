import collections,json,pathlib,sys
O=pathlib.Path(__file__).resolve().parent;P=pathlib.Path(sys.argv[1]);a=json.loads((O/'learning'/(P.name+'.json')).read_text());c=json.loads((P/'config.json').read_text());r=json.loads((P/'run.json').read_text());roles=collections.Counter();bycu=collections.Counter();way1=[];ks=collections.defaultdict(list)
for k in r['metrics']['Kernels']:ks[k['GPU']].append(k)
for v in ks.values():v.sort(key=lambda x:x['BeginNS'])
for x in a['learning_receipts']:
 n=x['native'];t=n['sim_time_s']*1e9;g=n['gpu_id'];pairs=[(j,k)for j,k in enumerate(ks[g])if k['BeginNS']<=t<=k['EndNS']];assert len(pairs)==1
 stage=pairs[0][0];va=n['virtual_address'];shared=next((z for z in c['shared_regions']if z['Address']<=va<z['Address']+z['Bytes']),None)
 role=('frontend'if stage==0 else'peer_A'if stage==1 else'peer_B')+('_output_write'if n['is_write']else'_shared_input_read'if shared else'_private_input_or_history_read')
 way=x['learning']['way'];roles[way,role]+=1;bycu[g,n['sm_id'],way]+=1;x['application_role']=role;x['kernel_id']=pairs[0][1]['ID'];x['kernel_ordinal']=stage
 if way>0:way1.append(x)
cuways=collections.defaultdict(set)
for g,cu,w in bycu:cuways[g,cu].add(w)
summary=dict(case=P.name,learning_by_way=a['learning_by_way'],learning_by_way_and_role=[dict(way=k[0],role=k[1],events=v)for k,v in sorted(roles.items())],CUs_with_multiple_learning_ways={str(g):sum(gg==g and len(ws)>1 for (gg,cu),ws in cuways.items())for g in (1,2,3,4)},all_way1plus_receipts=way1)
(O/'learning'/(P.name+'-roles.json')).write_text(json.dumps(summary,indent=2)+'\n');print(json.dumps({k:v for k,v in summary.items()if k!='all_way1plus_receipts'},indent=2))
