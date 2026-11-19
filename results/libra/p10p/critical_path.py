"""Disjoint driver-boundary elapsed partitions and separate native service axes."""
import collections,gzip,json,pathlib,sys,statistics
O=pathlib.Path(__file__).resolve().parent
def load(p):return json.loads(p.read_text())
def rows(p):
 with gzip.open(p,'rt')as f:
  for l in f:yield json.loads(l)
def ns(x):return round(x*1e9)
def union(spans):
 end=total=0
 for a,b in sorted(spans):total+=max(0,b-max(a,end));end=max(end,b)
 return total
def dist(v):
 if not v:return None
 a=sorted(v);return dict(n=len(a),min=min(a),median=statistics.median(a),p90=a[min(len(a)-1,int(.9*len(a)))],max=max(a))
def analyze(p):
 r=load(p/'run.json');kernels=r['metrics']['Kernels'];begin=min(k['BeginNS']for k in kernels);last=max(k['EndNS']for k in kernels);ku=union((k['BeginNS'],k['EndNS'])for k in kernels);end=round(r['total_end_to_end_ns']);cut=None
 for a in rows(p/'causal.jsonl.gz'):
  if a['Scope']=='driver_gpu'and a['Direction']=='send'and a['Epoch']is None and ns(a['sim_time_s'])>=last and a['Type'].endswith(('.FlushReq','.MemCopyD2HReq')):cut=ns(a['sim_time_s']);break
 assert cut is not None
 parts=dict(initialization_ns=begin,kernel_command_union_ns=ku,between_kernel_commands_ns=last-begin-ku,after_last_kernel_before_output_control_ns=cut-last,ordinary_output_control_to_end_ns=end-cut);assert sum(parts.values())==end
 actions=[];issued={};queued={};active={};peak=0;waits=collections.defaultdict(list);tail=[]
 if(p/'actions.jsonl.gz').exists():
  for a in rows(p/'actions.jsonl.gz'):
   d=a.get('Decision')or{};key=d.get('ID');stage=a['Stage'];time=ns(a['TimeS'])
   if stage=='queued':queued[key]=a
   if stage=='issued':
    issued[key]=a;active[key]=a;peak=max(peak,len(active));waits[a['Request']['Kind']].append(time-ns(queued[key]['TimeS']))
   if stage in('confirmed','rejected')and key in issued:
    z=issued[key];assert key in active;del active[key]
    role='rejected'if stage=='rejected'else'speculative_data'if d['Request']['Speculative']and z['Request']['Kind']=='migrate'else'initiating_data'if z['Request']['Kind']=='migrate'else'mapping'
    lo=max(last,ns(z['TimeS']));hi=min(cut,time)
    if hi>lo:tail.append((lo,hi,role,key))
  assert not active
 # Split at real boundary timestamps; overlapping map/copy service receives
 # its own label. These are event occupancy, not summed latency or CU stalls.
 edges=sorted({last,cut}|{t for a,b,_,_ in tail for t in(a,b)});occupancy=collections.Counter()
 for a,b in zip(edges,edges[1:]):
  labels=sorted({kind for lo,hi,kind,_ in tail if lo<=a and b<=hi});occupancy['+'.join(labels)if labels else'executor_tick_or_other_gap']+=b-a
 assert sum(occupancy.values())==cut-last
 hist=r.get('migration_history')or[];stages=collections.defaultdict(list)
 for h in hist:
  t={k:ns(v)for k,v in h['Times'].items()}
  for name,a,b in [('admission','admitted','reserved'),('close_and_physical_drain','reserved','drained'),('cache_TLB_and_ACK','drained','invalidated'),('isolation','invalidated','isolated'),('copy','copy_started','copy_complete'),('commit_retire_release','copy_complete','complete')]:stages[name].append(t[b]-t[a])
 memory=load(p/'memory-profile.json');services={}
 for name,tag in [('RDMA','.ToOutside'),('DRAM','.DRAM[')]:
  a=[z for k,z in memory.items()if tag in k]
  if a:
   n=sum(z['Completed']for z in a);services[name]=dict(completed=n,mean_service_ns=sum(z['SumNS']for z in a)/n,max_service_ns=max(z['MaxNS']for z in a),largest_single_port_depth=max(z['MaxOutstanding']for z in a),sum_port_mean_outstanding=sum(z['OutstandingAreaNS']for z in a)/end)
 return dict(case=p.name,path=str(p),complete_ns=end,last_kernel_ns=last,partition=parts,post_kernel_native_service_occupancy_ns=dict(occupancy),queue_wait_ns={k:dist(v)for k,v in waits.items()},max_inflight_actions=peak,native_stage_ns={k:dist(v)for k,v in stages.items()},native_interval_union_ns=union((ns(h['Times']['admitted']),ns(h['Times']['complete']))for h in hist),memory=services,caveat='Kernel command intervals include actual dispatch/execution/control/memory waits. Native service overlaps kernels and is not added as application stall time; page-local critical path within the kernel remains unresolved without warp-dependency evidence.')
if __name__=='__main__':
 stage=sys.argv[1];root=O.parent/'p10o'if stage=='baseline'else O;folder=root/('evaluation'if stage=='baseline'else stage);out=[]
 for x in load(folder/'commands.json'):
  a=analyze(folder/x['name']);out.append(a);print(a['case'],a['partition'],flush=True)
 (O/(stage+'-critical-path.json')).write_text(json.dumps(out,indent=2)+'\n')
