#!/usr/bin/env python3
"""Two bounded plots of accepted raw complete simulated times only."""
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
from run import OUT,load

data=load(OUT/'evaluation-analysis/measurements.json')

def draw(filename,cases,labels,title,note):
    fig,ax=plt.subplots(figsize=(8,5))
    fig.subplots_adjust(bottom=.24,top=.91,left=.1,right=.98)
    for i,case in enumerate(cases):
      times=[x['complete_ns']/1e6 for x in data if x['case']==case]
      assert times
      offsets=[(j-(len(times)-1)/2)*.055 for j in range(len(times))]
      ax.scatter([i+x for x in offsets],times,s=35,color='#275d87',zorder=3)
      import statistics
      median=statistics.median(times)
      ax.plot([i-.24,i+.24],[median,median],color='#222222',linewidth=1.5)
    ax.set_xticks(range(len(cases)),labels)
    ax.set_ylabel('Complete simulated time (ms)')
    ax.set_ylim(0,max(x['complete_ns']/1e6 for x in data if x['case'] in cases)*1.09)
    ax.set_title(title,loc='left',fontsize=12)
    ax.grid(axis='y',alpha=.2)
    fig.text(.01,.02,note,fontsize=8)
    for extension in ('svg','png'): fig.savefig(OUT/(filename+'.'+extension),dpi=170,bbox_inches='tight')
    plt.close(fig)

draw('admission-times',['visibility','early','round-visibility','round-early'],
 ['Serial\nvisibility','Serial\nearly LIBRA','Paired rounds\nvisibility','Paired rounds\nearly LIBRA'],
 'Independent admission reduces runtime; LIBRA still has incremental cost',
 'Five fresh sequential repetitions per case; points are raw runs, lines are medians. Same useful work and cold placement.')
draw('link-sensitivity-times',['visibility','early','link4-visibility','link4-early'],
 ['Default\nvisibility','Default\nearly LIBRA','4-cycle links\nvisibility','4-cycle links\nearly LIBRA'],
 'Fixed-policy native link-service sensitivity',
 'Default: five repetitions. Finite-link cases: three exploratory repetitions. PPC costs remain 370 / 4,648 ns; no half-bandwidth claim.')
