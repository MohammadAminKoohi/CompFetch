#!/usr/bin/env python3
"""One figure from the accepted20-run cohort; no counterfactuals."""
import json
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
p=Path(__file__).resolve().parent
assert json.loads((p/'evaluation/PASS.json').read_text())['runs']==20
r=json.loads((p/'evaluation-analysis/timings.json').read_text());names=['stock','visibility','global','early'];labels=['Stock\nreactive migration','Visibility\nremote service','LIBRA\nglobal','LIBRA\nearly restart']
fig,ax=plt.subplots(figsize=(8,4.2))
for i,n in enumerate(names):
 x=r[n];median=x['median']/1000
 ax.bar(i,median,color=['#8d99ae','#2a9d8f','#e9c46a','#e76f51'][i],width=.58,zorder=2)
 ax.errorbar(i,median,yerr=[[median-x['min']/1000],[x['max']/1000-median]],fmt='none',color='black',capsize=5,zorder=3)
 ax.scatter([i-.16+.08*j for j in range(5)],[v/1000 for v in x['raw_ns']],s=22,color='black',zorder=4)
 ax.text(i,x['max']/1000+12,f'{median:.1f}',ha='center',fontsize=10)
ax.set_xticks(range(4),labels);ax.set_ylabel('Complete simulated time (µs), lower is faster');ax.set_ylim(0,440);ax.set_title('Four-GPU 16-tap FIR analysis bank — five complete runs/mode')
ax.grid(axis='y',alpha=.2,zorder=0);ax.spines[['top','right']].set_visible(False)
fig.text(.5,.015,'Bars: medians; whiskers: min–max; dots: all raw runs. Stock uses a different demand policy.',ha='center',fontsize=9)
fig.tight_layout(rect=(0,.04,1,1));fig.savefig(p/'application-times.png',dpi=180);plt.close(fig)
