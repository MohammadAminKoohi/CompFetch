# P8U predeclared experiment contract

P8U only. Reviewed P8T checkpoint40713b641fee436f86e77eef7e43b4a156bd992e.
The requested instruction filename is absent; the complete supplied
`LIBRA_Phase_8U_Codex_Instructions_REUPLOAD.md` is the authority. `p08t.zip` is
absent; all1391 original evidence hashes and all intended source hashes match.
Fresh full suites, focused three-race, original FIR2/4 and the three preserved
FAIL/BLOCKED lifecycle cases were reviewed before checkpointing23 compact files.

Before implementation/results: two actual64-CU GPUs, one PID,4096-byte pages.
Use the existing FIR ISA kernel with NumTaps=1/coefficient1 as a deterministic
copy-style producer/consumer mechanism workload, not a paper FIR reproduction.
32 shared unified pages (32768 floats), native initial GPU1 owner/birth/version;
separate immutable GPU1 seed and GPU2 local-training arrays contain the same
fixed `float32(i%127-63)` data. Separate per-GPU scratch/filter/history buffers.
One page per kernel launch, all1024 output floats checked against the independent
CPU identity-copy reference after every launch. GPU1 produces32 shared pages;
GPU2 executes four real local-training sweeps, then four consumer sweeps of the
same shared allocation. Drain each launched kernel and output copy at the real
queue boundary. No overlapping unsynchronized writers. Negative owner-continues
control adds eight GPU1 producer sweeps after training and before consumption.
No hand-crafted requests, trigger injection, seeded MMAT or future count input.

Use the original observation/MMP/estimator/PPC/executor and native epochs;
genuine Tier-1 visibility faults remain distinct from unavailable paper faults.
Counter threshold4, original costs370/4648ns, default maintenance0, all learning
and Equation2 rules unchanged. Costs are frozen assumptions across profiles,
not bandwidth-recalibrated inputs. Profile transfer calibration is measured
separately, before workload comparisons; never used to tune policy for migration.
If no migration is selected, retain the causal trace/reason without parameter search.

First validate the shared kernel on original4GiB/default network. Then a fixed
2×2:4GiB vs32MiB allocatable capacity per GPU, original network vs one explicitly
rate-limited existing PCIe connector. Preferred capacity design retains4GiB
apertures/storage/HBM ranks/L2 TLB reach and restricts allocator frames to8192.
Preserve the existing per-device address offsets, including the initial-page
bias; verify every admitted quota frame routes to its own GPU. CPU quota unchanged.
The predefined reduced link uses existing64-byte flits,1GHz, one pipeline lane,
two cycles/flit on existing connections, targeting half the baseline saturated
wire rate; switch latency140 unchanged. Measure actual RDMA/PMC64B,4KiB and
16-page bursts first. Report achieved payload and wire rates separately. If the
target or safety cannot be validated, mark the reduced profile BLOCKED rather
than assert that a nominal bandwidth change worked or fit benchmark parameters.

Six modes per supported profile, three independent runs: stock OFF, visibility,
shadow, PTE-only, migration-only, combined. Owner-continues negative control uses
the same modes/default profile three times; five repetitions for any tiny claimed
gain. Stock unified demand migrations, if any, are distinct from LIBRA actions.
Initial arrays/native mappings and useful computation must match within each
control. Capture all raw full-ROI/kernel times, checksums, capacities, traffic,
original proposals/native receipts and source/profile hashes. No best-run selection.

Use the P8S full-workload future horizon and `(PID,birth,VPN,requester)` keys:
candidate future-use/all unique candidates; PTE useful/all genuinely new proactive
services; data useful/all completed speculative migrations (including unused).
Timely page/access coverage uses matched visibility-only remote-data demand
lifetimes/completions, including cache hits; never substitute RDMA packets or
remote PTEs for local data. Report zero denominator as N/A. Critical-path savings
require actual timing, never a sum of analytic per-access costs.

One-shot only, source retention, permanent pinning and explicit post-control
fail-stop. On kernel restart, translation, lifetime, data or network correctness
failure stop dependent active experiments and preserve the smallest reproducer.
Independent safe capacity/link/PTE tests may continue. No Phase9 or policy redesign.
Cold finalized-version2 Transpose registration is considered separately only if
its current birth/version/owner/PA can be safely bound without live-remap support.

Later sections report outcomes without rewriting these predeclared choices.

## Pre-benchmark link calibration correction

The initial two-cycle implementation fails the unchanged half-throughput
acceptance test:64KiB steady payload-rate ratio0.99609. `link-second.log`
preserves this failed calibration. The baseline's1023 packet intervals take
4076ns, about4ns per64-byte payload message, each occupying two64-byte flits.
Thus the existing endpoint/switch path already limits effective service to
about2ns/flit. The fixed half-measured-throughput target requires4ns/flit,
not2ns. Before any profile workload comparison, the single reduced configuration
was corrected analytically to four1GHz cycles perflit. No kernel input, policy,
latency, cost or acceptance threshold changed; no benchmark performance selected
this setting. The same test now observes4076/8184=0.49805 payload-rate ratio.
Original and failed calibration values remain above rather than being rewritten.
Isolated64B latency152→165ns and4KiB completion388→669ns show actual serialization;
the nominal `.WithBandwidth` change alone produces exactly unchanged timings.
Actual RDMA and native dirty PMC tests also slow down correctly, with all data/
bytes/completions preserved. End-to-end memory throughput is not asserted to
halve, because DRAM, translation and control are additional bottlenecks.

Before authoritative workload comparisons, reserve five repetitions for the
owner-continues visibility/PTE/combined comparison because any mapping-only gain
may be tiny; its other modes retain three. This makes96 fixed processes total.
Use two independent host workers and GOMAXPROCS=2 as a resource limit, identical
for every mode/profile; the simulation engine remains serial with unchanged
simulated frequencies. Host wall time is never a GPU metric.

## Reviewed implementation and shared-page correctness

The original FIR ISA runs with one tap equal to one. This is an explicitly
controlled producer/consumer mechanism workload, not a published FIR evaluation.
`mgpusim/samples/libra-performance/shared.go:prepareShared` creates only the
fixed allocation/command plan; `main.go` uses the unchanged common observation,
MMP, estimator, PPC and active-executor connection. The GPUs really access the
same32-page unified allocation, initially PID1/VPN33–64 on GPU1. Kernel argument
blocks, immutable seed/training buffers and scratch space remain ordinary native
allocations. All launch commands are prepared before cold registration, so
registration binds the legitimate current native birth/version/PA/owner.

Each page-sized launch has1024 work-items in four256-item workgroups, distributed
by the original dispatcher. The producer writes every shared float. The consumer
reads those same addresses and writes its own scratch; D2H verifies every result
after every kernel against the independently generated CPU identity reference.
Explicit real queue drains separate producers and consumers. There is no
unsynchronized GPU write sharing, synthetic trigger, MMAT initialization, future
count input or injected decision. The common pipeline preserves the original
Prediction and PPC Decision objects and their GPU/CU/PID/request/birth/version
provenance. The native executor is enabled only in the supported active modes.

Stock OFF keeps the original stock unified demand-migration path (epochs and
visibility disabled). The visibility modes use the existing native P7C/P8S
stationary-to-one-shot visibility contract. Consequently stock demand migration
is a baseline mechanism, never credited as proactive LIBRA data prefetching.
This distinction is necessary when interpreting timing and remote traffic.

The workload initially allocates163 GPU1 frames and802 GPU2 frames:667648 and
3284992 bytes respectively. The shared data itself is only131072 bytes. Preparing
all deterministic kernel argument blocks explains most GPU2 allocation; the
32MiB quota has substantial headroom. No eviction, host-memory substitution or
capacity-induced migration is involved. The owner-continues control has more
argument blocks but is still checked against the same quota/profile boundaries.

## Causal negative result from the primary handoff

The first authoritative shadow capture has96768 real logical CU requests and
96768 exactly-once completions, with32 genuine Tier-1 visibility faults and32
original predictions. All32 initiating estimates are known. However the source
GPU's2048 shared-page write requests all complete, with **zero originating L1
vector-TLB-hit roots** for those writes. The existing `pipeline/localcounter.go`
collects a proven L1 hit and joins it to its completed CU demand before updating
the original estimator/MMAT. A first-touch miss or merged translation does not
create such a hit. Thus it produces no GPU1 owner reports in this primary kernel,
while genuine GPU2 local training produces modeled requester evidence. This is
missing evidence, not evidence of zero source use.

For example, original event145134 at1034302ns is a GPU2/CU4 visibility fault on
VPN34. The original MMP predicts VPN50 with estimate124, from GPU2/CU4/way0's
local VPN101 monitor, native allocation101/version1, monitor generation20,
sampled at939435ns. GPU1's last producer access to50 is147600ns; the first GPU2
demand to50 is1145373ns, giving111071ns of retrospective lead time. PPC still
correctly returns `insufficient_source_estimate`; no physical action is queued.
The future times are postprocessed diagnostics and never online inputs. Estimate
124 is a way estimate, not124 proven future accesses to50.

Full original decision/provenance and source write/hit/completion counts are in
`results/libra/p08u/analysis/`. The fixed owner-continues control tests the same
connection when repeated real local hits do provide GPU1 evidence. No input,
maintenance cadence, threshold, cost or counting population was retuned after
observing this primary deferral. See [complete metrics and raw times](08U-accuracy-coverage-performance.md).

## Owner-continues causal control

The first default-profile active PTE run completes35 original PPC/native mapping
requests:17 join an already pending demand service and18 are genuinely new
speculative services.15/18 new services are later used and complete before first
demand;3 unused services remain in the denominator. There are no data migrations.
Unlike the primary producer's2048 first-touch writes, the control's18432 completed
shared writes include16384 real L1-hit roots. GPU1 consequently supplies8653
modeled owner reports through the same existing estimator/MMAT path. Its source
way estimates128 are at least the requester112/124 (equal128 in some later
comparisons); the original Equation2 therefore does not select migration.

Shadow has32 faults/predictions and17/80 unique-candidate future-use accuracy;
active PTE has17 faults/predictions and17/65, because completed proactive mappings
prevent later visibility faults and hence later triggers. These are different
observed trigger populations, not a predictor algorithm change. All18 new
proactive services, including the3 unused ones, are retained in PTE accuracy.
This control establishes genuine real-kernel prediction→PPC→executor→timed
mapping→later-demand connectivity while preserving owner-dominant no-migration
behavior under historical estimates. The extra owner sweeps occur **before**
the consumer, exactly as predeclared: this tests stronger historical owner
evidence, not simultaneous sharing or continued source accesses after a trigger.
It cannot establish that remaining future demand is owner-dominant. It is not
proof of local data-prefetch coverage or stock LIBRA speedup.
