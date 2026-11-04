# P8S metric contract — fixed before experiments

Primary workload: unchanged streaming FIR65536 floats/16 taps/1024-float tiles,
GPU1 thenGPU2, identical alternating initial placement and131072 verified outputs.
Primary ROI: simulation start through final output delivery, including all setup,
copies and kernel launches. Also retain initialization, sum of launch/reply
intervals and first-to-last launch span; none is substituted for the full ROI.
Three independent repetitions/mode, fixed original370/4648ns policy costs,
threshold4, unchanged maintenance cadence (no scheduled maintenance in this pilot).

Lifetime key: `(PID,allocation birth,VPN,destination GPU)`. Prediction candidates
exclude initiating pages. Preserve original event order; no future event drives
policy. Use all later same-GPU/PID data demands through the end of this fixed ROI
as a predeclared descriptive future-hit horizon. At equal timestamps, only
strictly later observed event IDs count as future demand; never sort the trace. Deduplicate candidates within
this lifetime key; report repeated instances separately. Include unused candidates.

Prediction accuracy = unique future candidates subsequently demanded / all unique
future candidates. This is candidate prediction accuracy, not a physical prefetch.
The full-workload horizon is retrospective scoring only; tail candidates without
later use are failures for this declared finite-workload metric, not censored.

PTE accuracy = unique genuinely new completed proactive services used before
token invalidation / unique genuinely new completed proactive services. Timely
fraction uses native completion before first demand. Demand joins and already-Ready
ACKs are separate populations, excluded from this denominator.

Data-prefetch accuracy = unique completed speculative physical migrations later
used by destination / unique completed speculative physical migrations. Initial
demand-only migrations are excluded. A mapped remote PTE is never local data.

Timely local-data page coverage = distinct baseline remote-demand page lifetimes
whose first destination demand finds data already local because of an earlier
speculative migration / distinct eligible remote-demand page lifetimes in the
matched no-migration visibility control. Also report access coverage using the
control's eligible remote-owner data CU accesses, with paired identity/ordering
where a valid pairing exists. These baseline-dependent denominators and any
unmatchable counterfactual events must be explicit; no RDMA transaction count is
silently used as a CU-access count. With zero speculative migrations, numerators
are zero and no counterfactual relocation is inferred. Zero denominators are N/A.

Report original candidates, proposals, queue/issue/admission/completion, native
owner/binding correctness, use/timeliness/waste and duplicates separately. Count
PMC data bytes/chunks independently from RDMA demand packets/bytes. Preserve all
raw simulated times, negative ratios and host wall times. No analytical service
sum or modeled CPU overhead is simulated workload speedup.

Audit actual4GiB/GPU ranges, allocated frames and free capacity before/after work;
record pressure/rejection events. No capacity or address-stride change is planned.
Unmodeled counter/report/CPU coordination delivery and header serialization remain
explicit limitations; remote data caching remains unchanged.
