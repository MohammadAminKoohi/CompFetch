#!/usr/bin/env python3
"""Two descriptive figures from accepted measurements; no counterfactuals."""
import re,statistics
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
from run import OUT,load,write,check_seal
check_seal();assert load(OUT/'evaluation/PASS.json')['runs']==25
measure=load(OUT/'evaluation-analysis/measurements.json');cases=['stock','visibility','global','early','selective'];labels=['Stock','Visibility','Global LIBRA','Early restart','Page selective'];colors=['#777777','#3b6f96','#b55d45','#b29238','#347c68']
fig,axes=plt.subplots(1,2,figsize=(11,4),layout='constrained')
for ax,key,factor,label in [(axes[0],'complete_ns',1000,'Complete simulated time (µs)'),(axes[1],'RDMA',1,'Actual remote RDMA requests')]:
 values=[[x['complete_ns'] if key=='complete_ns' else x['traffic']['RemoteRequests'] for x in measure if x['case']==c] for c in cases];assert all(len(v)==5 for v in values)
 med=[statistics.median(v)/factor for v in values];lo=[m-min(v)/factor for m,v in zip(med,values)];hi=[max(v)/factor-m for m,v in zip(med,values)]
 ax.bar(range(5),med,color=colors,yerr=[lo,hi],capsize=4);ax.set_xticks(range(5),labels,rotation=18,ha='right');ax.set_ylabel(label);ax.grid(axis='y',alpha=.2);ax.set_axisbelow(True)
fig.suptitle('Original four-GPU 16-tap FIR bank · median and observed range, five processes/mode\nIdentical work, input and placement; native timing may change original PPC actions',fontsize=11)
fig.savefig(OUT/'application-time-and-traffic.svg');fig.savefig(OUT/'application-time-and-traffic.png',dpi=160);plt.close(fig)
text=(OUT/'validation/selective-native-race.log').read_text();pattern=r'controlled mode=(\w+) step=(\d+) native_epoch_ns=([\d.]+) pre_copy_ns=([\d.]+) copy_ns=([\d.]+) B_original_request=(\S+) B_DRAM_refetches=(\d+)'
rows=[dict(mode=m,step=int(s),epoch_ns=float(t),pre_copy_ns=float(p),copy_ns=float(c),B_request=id,B_DRAM_refetches=int(n)) for m,s,t,p,c,id,n in re.findall(pattern,text)]
assert len(rows)==9 and all(x['B_DRAM_refetches']==(0 if x['mode']=='selective' else 1) for x in rows)
write(OUT/'matched-native-actions.json',rows)
fig,axes=plt.subplots(1,2,figsize=(10,3.8),layout='constrained');modes=['global','early','selective'];xx=range(3)
pre=[statistics.mean(x['pre_copy_ns'] for x in rows if x['mode']==m)/1000 for m in modes];copy=[statistics.mean(x['copy_ns'] for x in rows if x['mode']==m)/1000 for m in modes];other=[statistics.mean(x['epoch_ns']-x['pre_copy_ns']-x['copy_ns'] for x in rows if x['mode']==m)/1000 for m in modes]
assert min(other)>=0
axes[0].bar(xx,pre,label='Reserved → copy command',color='#6e8eaf');axes[0].bar(xx,copy,bottom=pre,label='Actual command → full-copy ACK',color='#cb9b49');axes[0].bar(xx,other,bottom=[a+b for a,b in zip(pre,copy)],label='Admission and post-copy tail',color='#8eaaa0');axes[0].set_ylabel('Mean native epoch time (µs)');axes[0].legend(fontsize=8)
axes[1].bar(xx,[sum(x['B_DRAM_refetches'] for x in rows if x['mode']==m) for m in modes],color=[colors[2],colors[3],colors[4]]);axes[1].set_ylabel('Forced B-line DRAM refetches (three checks)');axes[1].set_yticks(range(4))
for ax in axes:ax.set_xticks(xx,['Global','Early restart','Page selective']);ax.grid(axis='y',alpha=.2);ax.set_axisbelow(True)
fig.suptitle('Controlled matched native actions: same A moves 1→2→3→1 and B reads\nMechanism evidence, not policy-generated prefetch or application speedup',fontsize=11)
fig.savefig(OUT/'matched-native-overhead.svg');fig.savefig(OUT/'matched-native-overhead.png',dpi=160);plt.close(fig)
