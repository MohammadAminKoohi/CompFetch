"""Join genuine native learning receipts to original L2-TLB misses; no policy input."""
import collections,gzip,json,pathlib,sys
P=pathlib.Path(sys.argv[1]);O=pathlib.Path(__file__).resolve().parent
learn={};counts=collections.Counter();strides=collections.Counter();bycu=collections.Counter();untracked=collections.Counter();snapshots=[];bind=collections.Counter();retire=0
with gzip.open(P/'pipeline.jsonl.gz','rt')as f:
 for line in f:
  if '"kind":"learn"' in line:
   a=json.loads(line);d=a['data'];k=a['cause']['event_id'];assert k not in learn;learn[k]=dict(cause=a['cause'],learning=d);counts[d['way']]+=1;strides[d['stride']]+=1
   if not d['tracked'] and not d['allocated']:untracked[d['stride']]+=1
  elif '"kind":"local_counter_bind"' in line:
   a=json.loads(line);d=a['data'];bind[d['way']]+=1
  elif '"kind":"local_counter_retire"'in line:retire+=1
with gzip.open(P/'trace.jsonl.gz','rt')as f:
 for line in f:
  if '"event_type":"tlb_miss"'not in line or '"source_tlb_level":"L2"'not in line or '"access_path":"vector"'not in line:continue
  r=json.loads(line);v=learn[r['event_id']];assert r['request_id'] in v['cause']['id'];v['native']=r;bycu[r['gpu_id'],r['sm_id'],v['learning']['way']]+=1
assert all('native'in x for x in learn.values())
r=json.loads((P/'run.json').read_text());assert len(learn)==r['stream']['l2_by_path']['vector']
result=dict(case=P.name,all_native_L2_learning_receipts_joined=True,learning_events=len(learn),learning_by_way=dict(counts),learning_by_GPU_CU_way=[dict(GPU=k[0],CU=k[1],way=k[2],events=v)for k,v in sorted(bycu.items())],strides=dict(strides),untracked_strides=dict(untracked),monitor_binds_by_way=dict(bind),monitor_retirements=retire,learning_receipts=list(learn.values()))
(O/'learning').mkdir(exist_ok=True);(O/'learning'/(P.name+'.json')).write_text(json.dumps(result,indent=2)+'\n');print(P.name,len(learn),counts,strides,flush=True)
