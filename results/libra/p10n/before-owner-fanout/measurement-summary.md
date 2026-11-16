# Pre-owner-publication-correction measurements


The final binary is `ac09b0cbe02da05a6f7eea028b467e1f1354a8a9597ecfffb597d6a1121c943e`. `freeze.json` seals all1,027 Go/module files; `runtime-assets.json` independently verifies the original FIR, Transpose and Convolution ISA assets against the reviewed checkpoint. Six correctness pilots precede30 fresh sequential measurements, five/case. Original16-tap FIR bank computation,12kernels,all64 CUs/GPU,196,608 CPU outputs,479,232 logical roots,161,672 eligible remote data accesses and128 eligible destination-page lifetimes remain matched. Initial316 pages, native births/PA/version1, vector work and output signatures agree across every case. No historical timing enters this cohort.

A workflow termination by SIGTERM/exit143 left its first visibility repetition unverified. It is preserved in `excluded-interrupted-workflow/`, with no accepted measurement. The complete repetition stage restarted in a fresh directory under the same seal. The exact external cause was not established; no incomplete output is counted.

| Same-memory-profile configuration | Five complete times ns (display rounded) | Median ns | Speedup vs matching visibility |
|---|---|---:|---:|
|r9-visibility|85643; 85749; 85771; 85719; 85643|85,719|1.000000×|
|r9-tier1-selective|115721; 96459; 111053; 102997; 101851|102,997|0.832248×|
|r9-gpu-selective|85841; 85791; 85761; 85747; 85791|85,791|0.999161×|
|uncacheable-visibility|249315; 249381; 249451; 249373; 249331|249,373|1.000000×|
|uncacheable-tier1-selective|299361; 277473; 289849; 273399; 275031|277,473|0.898729×|
|uncacheable-gpu-selective|249413; 249413; 249563; 249433; 249479|249,433|0.999759×|

Tier1 overhead is20.16% under R9 and11.27% under no retention. GPU-page overhead is0.084% and0.024%, respectively. The new counter architecture reduces complete time relative to Tier1 by16.71%/10.11%, but does **not** establish net prefetch speedup. This is a coherent hardware-evidence/owner-input comparison, including real policy feedback, rather than an isolated timing-only native optimization. The small positive/negative per-run differences near visibility are preserved; no statistical significance is claimed. Report delivery still lacks CPU/IRQ timing.

| P8S population pooled over five runs | R9 Tier1 | R9 GPU-page | No-retention Tier1 | No-retention GPU-page |
|---|---:|---:|---:|---:|
|Unique candidates|190/1752 (10.84%)|190/1540 (12.34%)|190/1752 (10.84%)|190/1540 (12.34%)|
|Candidate instances|230/2041 (11.27%)|230/1660 (13.86%)|230/2030 (11.33%)|230/1660 (13.86%)|
|Completed speculative data|3/15 (20.00%)|0/0 N/A|1/14 (7.14%)|0/0 N/A|
|Completed genuinely new speculative PTE|23/718 (3.20%)|150/772 (19.43%)|32/727 (4.40%)|150/774 (19.38%)|
|Timely local-data pages|2/640 (0.31%)|0/640 (0.00%)|1/640 (0.16%)|0/640 (0.00%)|
|Timely local-data accesses|2528/808360 (0.31%)|0/808360 (0.00%)|1264/808360 (0.16%)|0/808360 (0.00%)|

Unused completed actions remain in every denominator; initiating moves remain separate. Remote PTEs do not establish local data coverage. Conventional recall remains undefined: candidate lifetimes/private pages and eligible remote-demand populations do not define a common prediction horizon/FN set. Neither candidate accuracy nor timely coverage is relabeled recall.

| Physical accounting, five runs | R9 Tier1 | R9 GPU-page | No-retention Tier1 | No-retention GPU-page |
|---|---:|---:|---:|---:|
|Complete copies / checked source releases|44/44|0/0|36/36|0/0|
|Initiating-demand / speculative copies|29/15|0/0|22/14|0/0|
|Copied and acknowledged bytes|180224|0|147456|0|
|Actual RDMA requests per run|8680; 8760; 8844; 8964; 8760|8696; 8696; 8696; 8696; 8696|161672; 160408; 160472; 161672; 160472|161672; 161672; 161672; 161672; 161672|

Visibility has8,696 RDMA transactions/run under R9 and161,672 under no retention. GPU-page LIBRA retains exactly those populations with the same logical work. The changed hardware profile changes real remote service; it is never compared against the other profile's baseline. Every accepted copy in Tier1 has a complete native epoch,4,096 destination bytes,64 source pulls, matched real ACKs, owner/version transition and checked release. Capacity reconciliation is asserted by the inherited selective-native scorer. No policy-generated repeated movement occurs with maintenance0; real repeated movement and actual frame reuse remain controlled native evidence.

`investigation/` joins every GPU hardware report and source estimate used in both full pilots. The R9 pilot counts79,257 registered local roots and excludes75,487 unregistered roots; together they equal all154,744 completed native local data roots. It emits19,764 hardware threshold windows and30,324 matching-subscriber updates. No-retention counts78,267+76,477=154,744, with19,529 hardware windows and25,289 subscriber updates. The differing input/fanout totals are expected, not duplicate hardware counting. All counted observations, subscriber generations and owner proofs precede the decisions using them. Native retry attempts are retained in the trace but count once per logical root.

Both GPU-counter pilots have377 evaluated decisions with requester=owner=255. Most become mapping-only or already-local decisions under unchanged Equation2; its benefit is zero for the tie. Each still proposes five migrations where owner60 is below requester255; those are stationary pages and the unchanged native guard rejects all five. There are also47 legitimate unknown-source deferrals and one unknown-owner decision, plus real pending-action waits/resumptions. Final PPC pending/waiting populations are zero. These are actual decisions, not offline estimates inserted into PPC.

### Exposed time and remaining costs

The disjoint elapsed partitions reconcile exactly to each active-versus-visibility time difference. Under R9 Tier1, added kernel-union time is4,953–14,332ns and the output tail adds3,229–19,208ns. Under no-retention Tier1, the kernel union adds23,619–26,336ns while output-tail differences range−1,083..23,895ns. Both contain genuine native service and policy/queue feedback. The native epoch unions are29,083–49,011ns under R9 and170,489–232,575ns under no retention. They overlap useful GPU work and are **not** summed with kernel/tail intervals or called application stall. Native stage/copy distributions are retained per run in the compact measurements.

GPU-page runs have no admitted physical epochs, so their migration/copy unions and page-migration stalls are zero. They still perform real timed PTE services and actual remote memory work. Their kernel-union deltas are−10..199ns (R9) and32..147ns (no retention); the verification-tail changes are only rounding-scale or±1ns. Removing misleading estimated migration benefits avoids native work but does not solve the wrong-candidate forecast. No additional redundant native serialization is demonstrated.
