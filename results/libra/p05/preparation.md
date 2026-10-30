# Phase 5 compatibility audit (before code)

Branch LIBRA, HEAD a7a0f860456d52b082a8dec9c9cf44015512eb30. Worktree initially
only untracked LIBRA_PHASE5_CODEX_INSTRUCTIONS.md and lll.zip. Prior work was
committed before this task; historical reports retain their historical HEAD.
initial.json records full status, stashes, 3835 file hashes and successful
verification of all 919 P4 manifest entries. No source/dependency/evidence reset.
Go 1.22.2, MGPUSim v3, sibling Akita v3.0.0-alpha.31 and local ../akita replace
remain. Baseline Figure 8, duplicate-trigger-after-maintenance and P3 adapter
smoke test passes: baseline-mmp-adapter.log.

Producer audit: mmp.Event embeds Source{GPU int, CU int, PID uint64}, sequence,
TimeS seconds, RequestID and VPN. mmp.Way owns AccessCount uint64, AccessKnown
bool, MonitoringVPN *uint64, LastVPN, four stride slots, Total and validity.
mmp.Candidate has VPN and EstimatedAccesses *uint64; mmp.Prediction embeds Event,
Kind, Initiating *Candidate, Candidates, selected Way and stride probabilities.
Snapshot deep-copies; Restore rejects use after first ordered event. Trigger
returns null estimates on all actual P4 real-trace output without monitoring.

P3 trace.Record carries authentic GPU/CU/PID/requests, data/instruction path,
virtual page, timestamp and optional owner snapshots. collector.Attach observes
actual CU source-port successful sends; its demand_access owner fields are null.
pte_map sends observe real Page.DeviceID; migration_complete exposes final owner;
migration_start is not completed ownership. Native RDMA is a distinct demand
transaction, not an access-counter threshold notification or PMC copy.

Capability search: no per-page local counter interrupt/ring-buffer protocol was
found in mgpusim/driver/, mgpusim/timing/ or akita/mem/vm/. Verified generation
in timing/cu/defaultcoalescer.go, vectormemoryunit.go:sendRequest, scalarunit.go,
and research/libra/trace/collector.go:Attach. vm/protocol.go defines translation
messages, not a counter interrupt. Existing MMAT counter fields are standalone
software state, not evidence of GPU counter hardware. New instrumentation is
not authorized or needed. Paper IV-B/Fig.11 extends NVIDIA runtime threshold
buffer events; those APIs are absent here.

Paper IV-B/IV-C, Figs.8–13, Eq.2 and IV-F were reviewed. Monitor increments use
threshold units, not miss counts. Eq.2 uses raw remote latency, strict greater
than, and future demand at destination minus source. Paper maintenance shifts
counts and resets recent-use/migration flags. Threshold, cadence, selection,
overflow and lifecycle details need explicit assumptions. IV-B uses 8-bit access
counts; IV-F mentions 10-bit total access count. Functional defaults/bounds and
unknown states will be explicit rather than a bit/area reproduction claim.

No real far fault, CPU first-touch service, proactive mapping/prefetch, safe
source-frame reclamation, repeated migration or paper L3/per-GPU GMMUs exists.
P3 remains PARTIAL. Real traces have zero stock triggers; synthetic triggers are
only a controlled compatibility interface. Owner observations are causal snapshots;
missing count/owner evidence must stay unknown. Only standalone logical outcomes
are authorized. See docs/libra/05-component-contract.md for the before-code contract.
