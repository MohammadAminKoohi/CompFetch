#!/usr/bin/env python3
"""Supervisor figures from accepted raw measurements; no counterfactual speedup."""
import json,statistics
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
OUT=Path(__file__).resolve().parent
r=json.loads((OUT/'evaluation-analysis/measurements.json').read_text())
plt.rcParams.update({'font.size':10,'svg.hashsalt':'LIBRA-P10I','axes.spines.top':False,'axes.spines.right':False})
modes=['stock','visibility','global','early'];labels=['Stock','Visibility','LIBRA global','LIBRA early']
colors=['#607d8b','#1976d2'];versions=['legacy','ordered'];jitter=[-.045,-.022,0,.022,.045]
fig,axs=plt.subplots(2,1,figsize=(9,7.2),gridspec_kw={'height_ratios':[1.35,1]},constrained_layout=True)
for v,(version,color) in enumerate(zip(versions,colors)):
 for i,mode in enumerate(modes):
  values=[s['complete_ns']/1000 for s in r if s['case']==version+'-'+mode];x=i+(-.13 if v==0 else .13)
  axs[0].scatter([x+t for t in jitter],values,color=color,s=20,label=['Original DMA','DMA completion certificate'][v] if i==0 else None)
  axs[0].plot([x-.10,x+.10],[statistics.median(values)]*2,color=color,lw=2)
axs[0].set(xticks=range(4),xticklabels=labels,ylabel='Complete simulated time (µs)',ylim=(0,375),title='Four-GPU 16-tap FIR cascade: five independent runs per configuration')
axs[0].legend(frameon=False,loc='upper right');axs[0].grid(axis='y',alpha=.2)
for i,mode in enumerate(modes):
 a={s['repetition']:s['complete_ns'] for s in r if s['case']=='ordered-'+mode};b={s['repetition']:s['complete_ns'] for s in r if s['case']=='legacy-'+mode}
 values=[a[k]-b[k] for k in sorted(a)]
 axs[1].scatter([i+t for t in jitter],values,color=colors[1],s=24);axs[1].plot([i-.1,i+.1],[statistics.median(values)]*2,color=colors[1],lw=2)
axs[1].axhline(0,color='#666',lw=1);axs[1].set(xticks=range(4),xticklabels=labels,ylabel='New − original time (ns)',title='Paired driver effect; positive values are slower');axs[1].grid(axis='y',alpha=.2)
fig.supxlabel('Identical ISA, input, cold placement and policy. Zero PPC-selected copies in this application.\nStock performs reactive migration; its different demand policy explains the large baseline gap.',fontsize=9)
fig.savefig(OUT/'application-times.svg',metadata={'Date':None});fig.savefig(OUT/'application-times.png',dpi=140);plt.close(fig)
fig,axs=plt.subplots(1,2,figsize=(9,4.8),constrained_layout=True)
for v,(version,color) in enumerate(zip(versions,colors)):
 xs=[s for s in r if s['case']==version+'-visibility'];counts=[s['driver']['FlushReq']['count'] for s in xs];times=[s['driver']['FlushReq']['union_ns']/1000 for s in xs]
 for ax,values in zip(axs,[counts,times]):
  ax.bar(v,statistics.median(values),color=color,width=.55,alpha=.8);ax.scatter([v+t for t in jitter],values,color='#222',s=14)
axs[0].set(ylabel='Native ordinary FlushReq count',ylim=(0,45),title='Acknowledged flush operations')
axs[1].set(ylabel='Flush interval union (µs)',ylim=(0,7),title='Observed intervals; overlaps retained')
for ax in axs:ax.set_xticks([0,1],['Original DMA','DMA certificate']);ax.grid(axis='y',alpha=.2)
fig.suptitle('Runtime overhead reduction measured separately from application speed')
fig.supxlabel('Visibility-only; five accepted runs. Native H2D/D2H work and dirty-output bytes are unchanged.\nFlush intervals overlap DMA. Their reduction is not elapsed-time savings; runtime increases about 0.4 µs.',fontsize=9)
fig.savefig(OUT/'ordinary-flushes.svg',metadata={'Date':None});fig.savefig(OUT/'ordinary-flushes.png',dpi=140)
