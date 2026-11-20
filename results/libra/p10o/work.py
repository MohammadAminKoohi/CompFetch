import collections,gzip,json,pathlib,sys
P=pathlib.Path(sys.argv[1]);cs=collections.defaultdict(set);paths=collections.Counter();local=collections.Counter()
with gzip.open(P/'requests.jsonl.gz','rt')as f:
 for ln in f:
  x=json.loads(ln)
  if x['ReplayedAs']:assert x['Completions']==0;continue
  assert x['Completions']==1
  paths[x['GPU'],x['Path']]+=1
  if x['Path']=='vector':cs[x['GPU']].add(x['CU'])
  if x['Path']!='instruction':local['local'if x['GPU']==x['OwnerAtCompletion']else'remote']+=1
assert {g:len(v)for g,v in cs.items()}=={g:64 for g in range(1,5)}
r=json.loads((P/'run.json').read_text());assert sum(paths.values())==r['cu_completed_logical_requests'];o=pathlib.Path(__file__).resolve().parent/'work';o.mkdir(exist_ok=True);(o/(P.name+'.json')).write_text(json.dumps(dict(CUs_per_GPU={g:len(v)for g,v in cs.items()},logical_by_GPU_path=[dict(GPU=k[0],path=k[1],requests=v)for k,v in sorted(paths.items())],native_completion_locality=dict(local),actual_accepted_run=str(P)),indent=2)+'\n');print(P.name,'64CUs per GPU',sum(paths.values()))
