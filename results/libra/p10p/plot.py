"""At most two scientific figures, accepted actual runs only."""
import csv,gzip,json,pathlib
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
import numpy as np
O=pathlib.Path(__file__).resolve().parent
s=json.loads((O/'accepted-summary.json').read_text());m=s['configurations'];seal=s['binary_sha256']
assert json.loads((O/'experiment-gate-PASS.json').read_text())['binary_sha256']==seal
modes=['uncacheable-visibility','uncacheable-gpu-serial','uncacheable-gpu-pipelined'];labels=['Visibility-only','Serial native actions','Independent native services'];colors=['#737373','#cb6b2a','#2a7f9e']
plt.rcParams.update({'font.size':10,'axes.spines.top':False,'axes.spines.right':False,'svg.fonttype':'none'})
fig,ax=plt.subplots(1,2,figsize=(11,4.2),layout='constrained')
parts=[('initialization_ns','Initialization','#999999'),('kernel_command_union_ns','Kernel command union','#65a89b'),('between_kernel_commands_ns','Inter-kernel gaps','#bcbcbc'),('after_last_kernel_before_output_control_ns','Post-kernel native tail','#d77c67'),('ordinary_output_control_to_end_ns','Output control','#7293be')]
left=np.zeros(3)
for key,label,color in parts:
 v=np.array([m[x]['boundary_partition_mean_ns'][key]/1000 for x in modes]);ax[0].barh(np.arange(3),v,left=left,label=label,color=color);left+=v
ax[0].set(yticks=np.arange(3),yticklabels=labels,xlabel='Mean actual simulated elapsed time (µs)',title='Disjoint driver-boundary intervals');ax[0].invert_yaxis();ax[0].legend(fontsize=8,loc='lower right')
queue=[]
for mode,color,label in zip(modes[1:],colors[1:],labels[1:]):
 v=[]
 for p in sorted((O/'evaluation').glob('*-'+mode)):
  queued={};issued={}
  with gzip.open(p/'actions.jsonl.gz','rt')as f:
   for line in f:
    a=json.loads(line);d=a.get('Decision')or{};id=d.get('ID')
    if a['Stage']=='queued':queued[id]=a['TimeS']
    if a['Stage']=='issued':issued[id]=a
    if a['Stage']=='confirmed'and a['Request']['Kind']=='migrate':
     b=issued[id];wait=round((b['TimeS']-queued[id])*1e9);v.append(wait/1000);queue.append(dict(case=p.name,id=id,event=a['Request']['EventID'],native_request=a['Request']['ID'],speculative=d['Request']['Speculative'],queue_wait_ns=wait))
 v=np.sort(v);ax[1].step(v,np.arange(1,len(v)+1)/len(v),where='post',color=color,label=f'{label} (n={len(v)})')
ax[1].set(xlabel='Actual executor wait before issue (µs)',ylabel='Fraction of completed physical actions',title='Queue waiting, not additive application stall',ylim=(0,1.02));ax[1].legend(fontsize=8)
fig.suptitle('Four-GPU 16-tap FIR · no-retention memory · unchanged PPC',fontsize=12)
fig.savefig(O/'critical-path-and-queue.svg');fig.savefig('/tmp/libra-p10p-critical-preview.png',dpi=140);plt.close(fig)
with(O/'completed-migration-queue.csv').open('w')as f:w=csv.DictWriter(f,fieldnames=list(queue[0]));w.writeheader();w.writerows(queue)
fig,ax=plt.subplots(figsize=(7.5,4.3),layout='constrained')
for i,(mode,color)in enumerate(zip(modes,colors)):
 v=np.array(m[mode]['raw_complete_ns'])/1000;ax.scatter(i+np.linspace(-.07,.07,len(v)),v,color=color,zorder=3,label='Five independent runs'if i==0 else None);median=np.median(v);ax.hlines(median,i-.22,i+.22,color=color,lw=2.5);ax.annotate(f'{median:.1f} µs\n{m[mode]["overhead_vs_matched_visibility_percent"]:+.2f}% vs visibility',(i,float(max(v))),(0,8),textcoords='offset points',ha='center',fontsize=9)
ax.set(xticks=range(3),xticklabels=labels,ylabel='Complete simulated application time (µs)',title='Same executable, useful work and cold placement')
lo=min(min(m[x]['raw_complete_ns'])for x in modes)/1000;hi=max(max(m[x]['raw_complete_ns'])for x in modes)/1000;ax.set_ylim(max(0,lo-(hi-lo)*.15-5),hi+(hi-lo)*.5+10);ax.grid(axis='y',alpha=.2);fig.text(.01,.005,f'Original policy 370/4,648 ns · 4 GPUs ×64 CUs · source/executable seal {seal[:12]}',fontsize=8)
fig.savefig(O/'complete-runtime.svg');fig.savefig('/tmp/libra-p10p-runtime-preview.png',dpi=140);plt.close(fig)
