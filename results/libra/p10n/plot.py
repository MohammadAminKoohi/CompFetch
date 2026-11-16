#!/usr/bin/env python3
"""Two figures from accepted complete runs, with negative results retained."""
import json,statistics
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
OUT=Path(__file__).resolve().parent
r=json.loads((OUT/'evaluation-analysis/measurements.json').read_text())
cases=['r9-visibility','r9-tier1-selective','r9-gpu-selective','uncacheable-visibility','uncacheable-tier1-selective','uncacheable-gpu-selective']
colors=['#718096','#d97745','#397d91'];plt.rcParams.update({'font.size':10,'svg.fonttype':'none'})
fig,ax=plt.subplots(1,2,figsize=(10,4),constrained_layout=True)
for k,profile in enumerate(['r9','uncacheable']):
 for i,c in enumerate([x for x in cases if x.startswith(profile+'-')]):
  v=[x['complete_ns']/1000 for x in r if x['case']==c];assert len(v)==5
  ax[k].bar(i,statistics.median(v),color=colors[i],width=.6)
  ax[k].scatter([i+(j-2)*.035 for j in range(5)],v,s=17,c='black',zorder=3)
  ax[k].text(i,max(v)+3,f'{statistics.median(v):.3f}',ha='center',fontsize=9)
 ax[k].set_xticks(range(3),['Visibility','Tier1 LIBRA','GPU-page LIBRA']);ax[k].set_title('R9 remote retention' if k==0 else 'Remote-data no retention');ax[k].set_ylabel('Complete simulated time (µs)');ax[k].set_ylim(0,max(x['complete_ns']/1000 for x in r if x['case'].startswith(profile+'-'))*1.15);ax[k].spines[['top','right']].set_visible(False)
fig.suptitle('Same executable, useful computation, placement and fixed policy; five runs per case')
fig.savefig(OUT/'complete-times.svg');plt.close(fig)
active=[x for x in cases if 'selective' in x];fig,ax=plt.subplots(1,2,figsize=(10,4),constrained_layout=True)
labels=['R9\nTier1','R9\nGPU-page','No retention\nTier1','No retention\nGPU-page']
for k,metric in enumerate(['data_accuracy','pte_accuracy']):
 for i,c in enumerate(active):
  z=[x for x in r if x['case']==c];n=sum(x[metric]['numerator'] for x in z);d=sum(x[metric]['denominator'] for x in z)
  ax[k].bar(i,n,color='#397d91',label='Subsequently used' if i==0 else None)
  ax[k].bar(i,d-n,bottom=n,color='#d7dde3',label='Unused / no qualifying use' if i==0 else None)
  ax[k].text(i,d+max(1,d*.035),f'{n}/{d}' if d else 'N/A (0/0)',ha='center',fontsize=9)
 ax[k].set_xticks(range(4),labels);ax[k].set_title('Completed speculative data copies' if k==0 else 'Completed genuinely new speculative PTE services');ax[k].set_ylabel('Actions pooled over five runs');ax[k].set_ylim(0,max(2,max(sum(x[metric]['denominator'] for x in r if x['case']==c) for c in active)*1.2));ax[k].spines[['top','right']].set_visible(False)
ax[1].legend(loc='upper right',fontsize=8);fig.suptitle('Different accuracy populations; initiating-demand moves excluded; unused actions retained')
fig.savefig(OUT/'prefetch-outcomes.svg');plt.close(fig)
