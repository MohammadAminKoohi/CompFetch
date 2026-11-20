import hashlib,json,os,pathlib,subprocess,sys,time
R=pathlib.Path(__file__).resolve().parents[3]; O=pathlib.Path(__file__).resolve().parent
case=sys.argv[1]; dest=O/'development'/case; assert not dest.exists()
gpu=case.endswith('gpu'); active='visibility' not in case
args=[os.environ.get('P10O_BINARY','/tmp/libra-p10o-compact'),'-num-gpus','4','-fir-bank','2','-unified','-epoch-visibility','-length',os.environ.get('P10O_LENGTH','65536'),'-mode','count-combined' if active else 'visibility','-counter-lookups='+str(active).lower(),'-restart-overlap','-page-selective='+str(active).lower(),'-gpu-page-counters='+str(gpu).lower(),'-libra-remote-uncacheable','-capture','-causal-audit','-memory-profile','-out',str(dest)]
env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2',GOMEMLIMIT='8GiB')
log=dest.parent/(case+'.log');log.parent.mkdir(parents=True,exist_ok=True)
record=dict(argv=args,cwd=str(R/'mgpusim'),binary_sha256=hashlib.sha256(pathlib.Path(args[0]).read_bytes()).hexdigest());start=time.monotonic(); peak=0; snapshots=[]; stopped=None
with log.open('w') as f:
 p=subprocess.Popen(args,cwd=R/'mgpusim',env=env,stdout=f,stderr=subprocess.STDOUT)
 while p.poll() is None:
  try:
   st=pathlib.Path('/proc',str(p.pid),'status').read_text(); rss=int(next(x.split()[1] for x in st.splitlines() if x.startswith('VmRSS:'))); peak=max(peak,rss)
   available=int(next(x.split()[1] for x in pathlib.Path('/proc/meminfo').read_text().splitlines() if x.startswith('MemAvailable:')))
   snapshots.append(dict(wall_s=round(time.monotonic()-start,1),rss_kib=rss,available_kib=available))
   (O/'development'/(case+'-progress.json')).write_text(json.dumps(snapshots[-1]))
   if rss>11*1024**2 or available<1536*1024:
    stopped='predeclared host resource stop';p.terminate();break
  except (FileNotFoundError,StopIteration):pass
  time.sleep(10)
 rc=p.wait()
record.update(exit_code=rc,wall_s=time.monotonic()-start,peak_rss_kib=peak,resource_stop=stopped,snapshots=snapshots)
(O/'development'/(case+'-command.json')).write_text(json.dumps(record,indent=2)+'\n'); print(case,rc,record['wall_s'],peak,stopped,flush=True)
sys.exit(0 if rc==0 else 1)
