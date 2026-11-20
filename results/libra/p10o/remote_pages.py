"""Physical remote service counts versus logical page demand, offline only."""
import gzip,json,pathlib,collections,sys
p=pathlib.Path(sys.argv[1]);r=json.loads((p/'run.json').read_text());c=json.loads((p/'config.json').read_text());counts=collections.Counter();logical=collections.Counter();out=pathlib.Path(__file__).resolve().parent/'page-traffic';out.mkdir(exist_ok=True)
# Full active captures include genuine RDMA representative physical requests.
if (p/'trace.jsonl.gz').exists():
 with gzip.open(p/'trace.jsonl.gz','rt')as f:
  for line in f:
   if '"event_type":"remote_access"'not in line:continue
   a=json.loads(line);counts[a['gpu_id'],a['vpn'],a['is_write']]+=1
with gzip.open(p/'requests.jsonl.gz','rt')as f:
 for line in f:
  a=json.loads(line)
  if a['ReplayedAs']:continue
  assert a['Completions']==1
  if a['Path']!='instruction':logical[a['GPU'],a['VA']//4096,a['Write'],a['OwnerAtCompletion']==a['GPU']]+=1
if counts:assert sum(counts.values())==r['metrics']['RemoteRequests']
(out/(p.name+'.json')).write_text(json.dumps(dict(actual_RDMA=r['metrics']['RemoteRequests'],per_page_physical_remote=[dict(GPU=k[0],VPN=k[1],write=k[2],transactions=v)for k,v in sorted(counts.items())],per_page_logical_data=[dict(GPU=k[0],VPN=k[1],write=k[2],local_owner_at_completion=k[3],requests=v)for k,v in sorted(logical.items())]),indent=2)+'\n');print('pages',p.name,sum(counts.values()),sum(logical.values()),flush=True)
