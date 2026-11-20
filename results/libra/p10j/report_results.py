#!/usr/bin/env python3
"""Render raw accepted cohort facts into the single integrated report."""
import json
from pathlib import Path
p=Path(__file__).resolve().parent;root=p.parents[2]
load=lambda n:json.loads((p/n).read_text())
ss=load('evaluation-analysis/measurements.json');ts=load('evaluation-analysis/timings.json');freeze=load('freeze.json')
assert len(ss)==20 and load('evaluation/PASS.json')['runs']==20
fmt=lambda x:str(round(x))
frac=lambda x:f"{x['numerator']}/{x['denominator']}" if x['denominator'] else 'N/A(0/0)'
text=['## Final matched measurements',f"Final executable SHA256: `{freeze['binary_sha256']}`. `freeze.json` seals the Go/module sources and the fixed plan. Four correctness pilots and **20 fresh independent repetitions** all pass matched cold mappings, useful-vector-request multisets, output hashes, exactly-once request accounting and native lifetime checks. Large simulator processes are sequential; DMA deduplication is OFF. No superseded sample is pooled with this cohort.",
'All values below are simulated **ns**, from initialization through final verified output delivery/quiescence. CPU reference arithmetic and host callbacks have no separately modeled cycles.',
'| Mode | All five raw complete times (ns) | Median | Min–max | Stock/median | Visibility/median |','|---|---|---:|---|---:|---:|']
for n in ('stock','visibility','global','early'):
 t=ts[n];text.append(f"|{n}|{', '.join(fmt(x) for x in t['raw_ns'])}|{fmt(t['median'])}|{fmt(t['min'])}–{fmt(t['max'])}|{ts['stock']['median']/t['median']:.4f}×|{ts['visibility']['median']/t['median']:.4f}×|")
text += [f"Global LIBRA's median is {100*(ts['global']['median']/ts['visibility']['median']-1):.3f}% above visibility; early restart is {100*(ts['early']['median']/ts['visibility']['median']-1):.3f}% above it. Every active run is slower than its paired visibility run, with disjoint sample ranges. **No LIBRA-attributable speedup is demonstrated.** Stock instead performs64 reactive copies, retains its sources and still services second-consumer demand remotely. Visibility removes that reactive migration policy; its large stock-relative benefit cannot be attributed to prediction.",
'Early-minus-global paired differences (ns): '+', '.join(fmt(x) for x in ts['early']['minus_global_ns'])+'. Three are negative and two positive. Native action populations differ with actual event ordering, so this is not a fixed-action isolation experiment. There is no reliable early-versus-global application advantage in this cohort.',
'![All accepted raw runtime samples](../../results/libra/p10j/application-times.png)',
'## Prediction, evidence, accuracy and coverage',
'The primary P10I conclusion survives: local evidence must precede a decision. Here the useful frontend kernels genuinely provide it. All non-suppressed pilot predictions have earlier same-CU native monitor evidence (`global-known-predictions.json`, `early-known-predictions.json`). In the repetitions, most decisions remain known; the few later unknowns are preserved.',
'| Run | Emitted MMP requests; known initiating | Known requester / all PPC evaluations | Unique candidates correct / total | Candidate instances correct / total | Data-prefetch useful / complete | Timely destination-pages /128 | Timely data accesses /161672 |',
'|---|---|---|---|---|---|---|---|']
for s in ss:
 if s['case'] not in ('global','early'):continue
 text.append(f"|{s['name']}|{s['triggers']['prediction_requests']}; {s['known_initiating']}|{s['known_requester_decisions']}/{s['ppc']['Evaluations']}|{frac(s['unique_accuracy'])}|{frac(s['instance_accuracy'])}|{frac(s['data_accuracy'])}|{frac(s['page_coverage'])}|{frac(s['access_coverage'])}|")
text += ['Candidate counts exclude initiating pages and include unused finite-ROI candidates; repeated instances are separate. Exact candidate timing has no unresolved ties here. Conventional recall is not supplied: the established future-candidate horizon/coverage contract does not define a conventional FN opportunity set. Timely page coverage is not relabeled recall.',
'The visibility control has64 shared physical pages, each genuinely used by three GPUs, giving **128 destination-page lifetimes**. Its161672 eligible remote-owner logical data reads cause only8696 RDMA reads: the unique per-CU remote cache-line set independently reconciles exactly. Genuine16-tap reuse is largely cache-line reuse, not one independent remote transaction per logical lookup. Each GPU allocates323584 bytes initially, far below4GiB. No capacity pressure is manufactured.',
'Nine later unknown evaluations occur in two early runs. New representatives GPU4/CU62, GPU4/CU19, GPU2/CU55 and GPU3/CU9 each have348 earlier local completions explicitly marked `no_monitor_at_lookup`. The shared L2 learned through other representatives during that frontend work. Their newly learned remote stream cannot retroactively count it. Four initial decisions are already pending; five resumed decisions defer for the current unknown estimate. Two resumed original requests retain `Reported=255`, but the existing PPC per-GPU table has since received the newer unknown request. `Resume` intentionally reevaluates that current table; it does not restore stale `Request.Reported`. `bank-unknown-decisions.json` preserves all nine originals and their superseding requests. No valid report was lost.',
'| Run | Migration proposals / completed | Initiating / timely speculative / late useful / unused speculative | Copied bytes; released frames | Completed maps | New speculative PTE services used in valid lifetime / complete | New initiating PTE services | RDMA requests |',
'|---|---|---|---|---|---|---|---|']
for s in ss:
 if s['case'] not in ('global','early'):continue
 r=s['migration_roles'];text.append(f"|{s['name']}|{s['ppc']['MigrationProposals']}/{s['completed_migrations']}|{r.get('initiating_demand',0)} /{r.get('early_complete',0)} /{r.get('late_complete',0)+r.get('late_prediction',0)} /{r.get('unused',0)}|{s['traffic']['CopyBytes']}; {s['source_releases']}|{s['pte'].get('completed',0)}|{frac(s['pte_accuracy'])}|{s['pte'].get('new_initiating',0)}|{s['traffic']['RemoteRequests']}|")
text += ['Across the ten active repetitions there are 200 migration proposals: 99 complete and release their exact source frames; 101 are safely rejected before control as `unsupported_or_conflicting_migration`. All 101 rejected pages are genuinely stationary native allocations, with matching original births (`rejection-contracts.json`); their migration eligibility is not bypassed. Cancellations are zero. Every final PPC pending/waiting population is zero. All native mapping/migration decisions and rejection reasons remain in `cohort-migration-ledger.json` and `cohort-decision-dispositions.json`.',
'Every completed physical copy transfers4096 bytes in64 source chunks and has a checked source release. Initiating-demand moves are excluded from speculative accuracy. Unused completed speculative moves remain in its denominator; zero-action modes have N/A(0/0), not zero-percent accuracy. No natural repeated move is selected in this cohort: maintenance remains zero and the original recent-migration state protects already-moved pages; later decisions explicitly select mapping/no-op with `recent_migration`. Controlled P9J tests separately prove repeated movement and actual different-birth frame reuse; a source release in this application is not automatically claimed as observed reuse.',
'**Scoring adaptations preserve populations.** Concurrent launches are matched by GPU and per-GPU ordinal, keeping original IDs/timestamps and per-address request occurrence order. An unused move has no first-demand latency pair but remains a failed speculative prefetch. Triggered-table suppression is distinct from an unknown estimate. PTE accuracy excludes already-Ready ACKs, joins to existing services and initiating services, and checks use in the granted mapping lifetime. The raw `ProactiveServices` counter also includes native post-copy requester mapping; that is separately reconciled from its exclusive source callsites, not counted as a second speculative PTE/data operation. No historical scorer or dataset is overwritten.',
'## Genuine coordinated destination and timing evidence',
'Run3-early contains a real original-PPC non-requester destination: `ppc-179`, PID1/VPN91/birth91, original GPU4/CU40 event465252/request6352554. It selects GPU1 while source ownership is GPU3. Native request18838804, epoch16, copies PA12885012480→4295348224; committed mapping version2 names ownerGPU1. The actual requesterGPU4 receives the matching remote visibility token, not a false local mapping. Copy starts145337ns, completes151122ns; source retirement/release and commit are151122ns, Finish151273ns, native response151306ns. This additional timed requester-PTE service accounts for the one-service difference in the raw proactive counter. All outputs and request identities pass. Controlled tests are not substituted for this real policy event.',
'The bank now distinguishes evidence availability from prediction quality. Some known estimates correctly yield useful timely copies; others select pages the chosen destination never accesses. For example, sourceGPU2/VPN59→GPU3 is a real unused speculative move: GPU3 is not one of that channel\'s two consumers. The original MMP extrapolates a historical way, and PPC correctly applies its supplied forecast; it is not a native destination error. Representative255-versus12 estimates yield370×(255−12)=89910ns, above4648ns. Those are causal historical estimates, not measured future misses. No retrospective knowledge changes the online choice.',
'The small contiguous allocations, per-CU representative learning and mixed frontend/analysis streams yield low candidate accuracy. Known local lookup counts do not guarantee correct future page/GPU candidates, independent RDMA misses, or sufficient lead time. The unchanged16-tap application reuses cache lines extensively. Global cuts invalidate unrelated cache/TLB state and create refetch/retry traffic: active RDMA ranges are much higher than visibility\'s8696, despite some useful data prefetches. This is separate from the original one-tap positive control\'s traffic reduction.',
'## Measured migration cost and useful overlap',
'| Run1 case | Native admission→Finish interval union (ns) | Copy interval union (ns) | Guaranteed all-GPU pause lower-bound union (ns) | Copies with useful CU completions strictly inside | CU completions inside copying |',
'|---|---:|---:|---:|---|---:|']
for s in ss:
 if s['repetition']==1 and s['case'] in ('global','early'):
  z=s['synchronization'];text.append(f"|{s['case']}|{fmt(z['native_interval_union_ns'])}|{fmt(z['copy_union_ns'])}|{fmt(z['all_paused_union_ns'])}|{z['overlap_copies']}/{s['completed_migrations']}|{z['useful_CU_completions_inside_copy']}|")
text += ['Run1-early includes 35,566 vector completions inside those copies. For the first copy, native 30,572–34,605 ns, GPU1/CU63 completes original request 6200444 through retry 6839667 at 32,356 ns on VA 265216 (VPN 64), distinct from migrating VPN 59. Original ancestry and owner 2 are retained. This is useful original-ISA memory work, not a lifetime-overlap estimate.',
'These are measured interval unions and strict CU completion events, not a sum presented as application stall. Native stages and proof identities are in the compact ledgers and full receipts. Initial global closure, physical drain, dirty flush, TLB invalidation and receiver readiness remain. Early restart overlaps real B work with copying A, but changes feedback/event ordering and action counts. It does not preserve unrelated cache contents through the pre-copy global flush.',
'| Run1 disjoint time difference versus visibility (ns) | Before first kernel | Kernel interval union | Inter-kernel gaps | Final output/native tail | Quiescence after output | Complete difference |',
'|---|---:|---:|---:|---:|---:|---:|']
for s in ss:
 if s['repetition']==1 and s['case'] in ('global','early'):
  z=s['disjoint_time_delta_visibility_ns'];text.append('|'+s['case']+'|'+ '|'.join(fmt(z[k]) for k in ('before_first_kernel_ns','kernel_union_ns','gaps_between_kernels_ns','final_output_tail_ns','quiescence_after_output_ns'))+f"|{fmt(s['complete_ns']-next(v['complete_ns'] for v in ss if v['name']=='1-visibility'))}|")
text += ['Only these disjoint partitions add to the complete difference. Native stage service times overlap kernel/control work and are not added again. The output tail includes real DMA/flush service and any native work after the final kernel; it is not labeled entirely as CPU computation. No analytical cost is reported as measured speedup.',
'## Lead-time examples from accepted repetitions',
'All fourteen run-1 copy timelines, including unused operations, are retained in `representative-migration-timelines.json`. Examples below use native Finish, not just copy ACK, as completion. Missing destination demand remains N/A and the operation remains in the unused-prefetch denominator.',
'| Run/action | Population | Prediction ns | Copy command / ACK ns | Native Finish ns | First destination demand ns | Later local uses |',
'|---|---|---:|---|---:|---:|---:|',
'|1-global /ppc-56|timely speculative|24504|51918 /53632|54850|95305|1264|',
'|1-early /ppc-45|timely speculative|24499|45199 /47450|47601|76861|1264|',
'|1-early /ppc-64|initiating demand|24508|68872 /70935|71086|23997|184|',
'|1-early /ppc-13|unused speculative|24401|30572 /34605|34756|N/A|0|',
'## Recommendation and remaining limits',
'**Retain the current Tier-1 monitoring model for the requester-evidence question.** Do not add a GMMU/interrupt system or broaden counts merely to make P10I migrate. Its320 unknowns are explained, while useful original-ISA frontend computation naturally supplies requester evidence in this bank. A future P3 fidelity extension must first define the actual scalar/constant/vector lookup domain, register-before-monitor behavior and timed report/fault contract; these cannot be inferred by counting all completions.',
'For performance, the measured architectural candidate remains safe page-selective pre-copy synchronization/cache protection, with P10F/P10G queued-send, dirty-victim, delayed-response, source-PMC and reuse proofs as acceptance requirements. It could reduce unrelated refetch and global pause, but cannot correct false page predictions; no speedup is promised and no such implementation starts here. Preserve this bank as a legitimate negative/mixed prefetch result and the original one-tap workload as a separate positive native control.',
'Recovery after partial control, full-aperture routing, fully selective pre-copy execution, concurrent migrations and paper-equivalent GMMU/L3/fault/counter timing remain unsupported. Reclamation/reuse and repeated native movement remain supported within their existing tested contract. Maintenance stays zero in every experiment; no costs, thresholds, page size, capacity, network or ISA is retuned. No8-GPU or next phase is started.',
'## Regression and reproducibility gate',
'Final regression/replay/control jobs are recorded under `validation-all/`, `validation-replay/` and `control/`. Acceptance is pending until those commands complete. Failed development/fixture invocations remain preserved; none is counted as a successful safety check. The full source/test inventory and compact review manifest will accompany the completed gate.']
path=root/'docs/libra/10J-counter-evidence-and-workload.md';before=path.read_text().split('## Final matched measurements')[0].split('## Final measurements and acceptance')[0]
# Keep each Markdown table contiguous; paragraphs remain separated.
parts=[]
for item in text:
 if parts and item.startswith('|') and parts[-1].startswith('|'):
  parts[-1]+='\n'+item
 else:parts.append(item)
rendered=before+'\n\n'+'\n\n'.join(parts)+'\n'
for old,new in {
 'has64':'has 64','Its161672':'Its 161,672','its161672':'its 161,672',
 'only8696':'only 8,696','Genuine16':'Genuine 16','allocates323584':'allocates 323,584',
 'below4GiB':'below 4 GiB','have348':'have 348','transfers4096':'transfers 4,096',
 'in64':'in 64','performs64':'performs 64','Run3-early':'Run 3-early',
 'selects GPU1':'selects GPU 1','ownerGPU1':'owner GPU 1','requesterGPU4':'requester GPU 4',
 'version2':'version 2','copy starts145337ns':'copy starts 145,337 ns',
 'Copy starts145337ns':'Copy starts 145,337 ns','completes151122ns':'completes 151,122 ns',
 'are151122ns':'are 151,122 ns','Finish151273ns':'Finish 151,273 ns',
 'response151306ns':'response 151,306 ns','Representative255-versus12':'Representative 255-versus-12',
 'yield370':'yield 370','89910ns':'89,910 ns','above4648ns':'above 4,648 ns',
 'unchanged16-tap':'unchanged 16-tap',"visibility's8696":"visibility's 8,696",
 'Its320':'Its 320','No8-GPU':'No 8-GPU',
}.items():rendered=rendered.replace(old,new)
path.write_text(rendered)

