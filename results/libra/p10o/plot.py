"""Two figures from accepted final-source complete measurements only."""
import json,statistics,os
from pathlib import Path
os.environ.setdefault('MPLCONFIGDIR','/tmp/libra-p10o-matplotlib')
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
O=Path(__file__).resolve().parent
s=json.loads((O/'freeze.json').read_text());assert json.loads((O/'evaluation/PASS.json').read_text())['binary_sha256']==s['binary_sha256']
r=json.loads((O/'evaluation-analysis/measurements.json').read_text())
cases=['uncacheable-visibility','uncacheable-tier1-selective','uncacheable-gpu-selective'];labels=['Visibility-only','Tier-1 selective','GPU-page selective'];colors=['#718096','#d97745','#397d91']
plt.rcParams.update({'font.size':10,'svg.fonttype':'none'})
fig,ax=plt.subplots(figsize=(8,4),constrained_layout=True)
for i,c in enumerate(cases):
 v=[x['complete_ns']/1000 for x in r if x['case']==c];assert len(v)==5
 ax.bar(i,statistics.median(v),color=colors[i],width=.57);ax.scatter([i+(j-2)*.035 for j in range(5)],v,s=20,color='black',zorder=3);ax.text(i,max(v)+8,f'{statistics.median(v):,.3f} µs',ha='center',fontsize=9)
ax.set_xticks(range(3),labels);ax.set_ylim(0,max(x['complete_ns']/1000 for x in r)*1.14);ax.set_ylabel('Complete simulated application time (µs)');ax.set_title('Original 16-tap FIR analysis bank: 65,536 values / buffer\nMatched no-retention hardware; five sequential runs / configuration');ax.spines[['top','right']].set_visible(False)
fig.savefig(O/'complete-times.svg');plt.close(fig)
fig,ax=plt.subplots(figsize=(9,4),constrained_layout=True)
metrics=[('unique_accuracy','Candidate prediction'),('pte_accuracy','New speculative PTE'),('data_accuracy','Speculative data'),('page_coverage','Timely data pages')]
for j,c in enumerate(cases[1:]):
 for i,(k,name)in enumerate(metrics):
  v=[x[k]for x in r if x['case']==c];n=sum(z['numerator']for z in v);d=sum(z['denominator']for z in v);pos=i+(j-.5)*.34
  if d:ax.bar(pos,n/d*100,width=.31,color=colors[j+1],label=labels[j+1]if i==0 else None)
  ax.text(pos,(n/d*100 if d else 0)+1,f'{n}/{d}'if d else'N/A (0/0)',ha='center',fontsize=8,rotation=0)
ax.set_xticks(range(4),[x[1]for x in metrics]);ax.set_ylabel('Fraction of the stated population (%)');ax.set_ylim(0,105);ax.set_title('Separate P8S populations, pooled over five complete runs\nUnused completed prefetches retained; coverage is not conventional recall');ax.legend(fontsize=9);ax.spines[['top','right']].set_visible(False);fig.savefig(O/'prediction-and-prefetch-utility.svg');plt.close(fig)
