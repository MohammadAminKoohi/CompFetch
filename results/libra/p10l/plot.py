#!/usr/bin/env python3
"""Two descriptive figures from the unchanged sealed P10K cohort."""
import json,collections
from pathlib import Path
import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
matplotlib.rcParams['svg.hashsalt']='libra-p10l'
OUT=Path(__file__).resolve().parent
load=lambda p:json.loads(p.read_text())
s=load(OUT/'summary.json');candidate=collections.Counter();pte=collections.Counter();data=collections.Counter()
for x in s:candidate.update(x['unique_candidate_categories']);pte.update(x['PTE_categories']);data.update(x['data_categories'])
series=[(candidate['future_same_requester'],candidate['same_requester_only_before_predictions'],sum(v for k,v in candidate.items() if k not in ('future_same_requester','same_requester_only_before_predictions'))),(pte['used_in_valid_grant_lifetime'],pte['all_requester_work_finished_before_service'],pte['requester_never_data_demands_page']),(0,data['destination_work_already_finished'],data['no_destination_demand'])]
assert [sum(x) for x in series]==[1747,724,18]
fig,ax=plt.subplots(figsize=(10,4.1),layout='constrained');labels=['Candidates · 1,747','New speculative PTE services · 724','Speculative data copies · 18'];colors=['#357a65','#bf8b3b','#5678a4'];names=['Qualifying use¹','Earlier consumption²','No requester/destination use']
for row,(vs,label) in enumerate(zip(series,labels)):
 left=0
 for n,color in zip(vs,colors):
  width=100*n/sum(vs);ax.barh(row,width,left=left,color=color)
  if n:ax.text(left+width/2,row,str(n),ha='center',va='center',color='white',fontsize=10)
  left+=width
ax.set_yticks(range(3),labels);ax.invert_yaxis();ax.set_xlim(0,100);ax.set_xlabel('Percentage of each distinct population (all unused outcomes retained)');ax.grid(axis='x',alpha=.16);ax.set_axisbelow(True)
ax.legend([plt.Rectangle((0,0),1,1,color=c) for c in colors],names,loc='upper center',bbox_to_anchor=(.5,-.18),ncol=3,fontsize=8)
fig.suptitle('Prediction and action utility · five accepted page-selective runs\n¹ Future demand / valid-grant use / post-copy use; ² population-specific temporal rule',fontsize=11)
fig.savefig(OUT/'utility-populations.svg');fig.savefig(OUT/'utility-populations.png',dpi=160);plt.close(fig)
cost=load(OUT/'PTE-and-native-costs.json');fig,axes=plt.subplots(1,2,figsize=(11,4),layout='constrained');xx=list(range(1,6))
a=[x['disjoint_elapsed_delta_visibility_ns']['kernel_union_ns']/1000 for x in cost];b=[x['disjoint_elapsed_delta_visibility_ns']['final_output_tail_ns']/1000 for x in cost]
axes[0].bar(xx,a,label='Kernel-union increase',color='#5678a4');axes[0].bar(xx,b,bottom=a,label='Final-output-tail increase',color='#bf8b3b');axes[0].set_ylabel('Observed extra elapsed time vs visibility (µs)');axes[0].legend(fontsize=8)
a=[x['native_role_union_ns']['initiating_demand']/1000 for x in s];b=[x['native_role_union_ns']['speculative']/1000 for x in s];c=[x['PTE_maps_all_service_sum_ns']/1000 for x in cost]
axes[1].bar(xx,a,label='Initiating-page epoch',color='#5678a4');axes[1].bar(xx,b,bottom=a,label='Unused speculative epoch',color='#bf8b3b');axes[1].bar(xx,c,bottom=[x+y for x,y in zip(a,b)],label='All PTE services',color='#8c969d');axes[1].set_ylabel('Actual serialized native service occupancy (µs)');axes[1].legend(fontsize=8)
for ax in axes:ax.set_xticks(xx);ax.set_xlabel('Independent accepted repetition');ax.grid(axis='y',alpha=.16);ax.set_axisbelow(True)
fig.suptitle('Remaining application loss and native work are distinct measurements\nLeft: disjoint elapsed partition. Right: overlaps GPU work; NOT application stall time.',fontsize=11)
fig.savefig(OUT/'elapsed-versus-native-occupancy.svg');fig.savefig(OUT/'elapsed-versus-native-occupancy.png',dpi=160);plt.close(fig)
for name in ('utility-populations.svg','elapsed-versus-native-occupancy.svg'):
 p=OUT/name;p.write_text('\n'.join(x.rstrip() for x in p.read_text().splitlines())+'\n')
