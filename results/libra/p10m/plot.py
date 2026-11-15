#!/usr/bin/env python3
import json
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
ROOT=Path(__file__).resolve().parent
q=json.loads((ROOT/'accepted-summary.json').read_text())['groups']
plt.rcParams.update({'font.size':10,'svg.hashsalt':'LIBRA-P10M','axes.spines.top':False,'axes.spines.right':False})
cases=['r9-visibility','r9-selective','uncacheable-visibility','uncacheable-selective']
labels=['R9\nVisibility','R9\nSelective LIBRA','No remote retention\nVisibility','No remote retention\nSelective LIBRA']
colors=['#718096','#7251a1','#718096','#7251a1']
for field,name,title,ylabel,scale in [
 ('raw_ns','application-time','Complete four-GPU 16-tap FIR analysis bank','Complete simulated time (µs)',1000),
 ('RDMA','physical-remote-services','Actual physical remote demand services','RDMA service requests (thousands)',1000)]:
 fig,ax=plt.subplots(figsize=(8.4,4.8),layout='constrained')
 fig.get_layout_engine().set(rect=(0,.07,1,.93))
 for i,c in enumerate(cases):
  a=[v/scale for v in q[c][field]];mid=sorted(a)[2]
  ax.bar(i,mid,color=colors[i],alpha=.65,width=.62)
  ax.scatter([i+(j-2)*.045 for j in range(5)],a,s=25,color='#18202c',zorder=3)
  ax.text(i,max(a)+max(v/scale for k in cases for v in q[k][field])*.04,f'{mid:,.3f}',ha='center',fontsize=9)
 ax.set_xticks(range(4),labels);ax.set_ylabel(ylabel);ax.set_title(title);ax.set_ylim(0,max(v/scale for c in cases for v in q[c][field])*1.16)
 ax.grid(axis='y',alpha=.18);ax.set_axisbelow(True)
 fig.text(.01,.012,'Dots: five independent processes; bars: medians. Fixed original policy and hardware; only requester data retention differs.',fontsize=8)
 for ext in ['svg','png']:fig.savefig(ROOT/(name+'.'+ext),dpi=160,metadata={'Date':None} if ext=='svg' else None)
 plt.close(fig)
