# P9G coordination correctness

## Distinct identities through the existing implementation

The original `ppc.Coordinator.decide` selects the largest **known** GPU estimate,
keeps owner preference on ties and applies unchanged Equation 2. The initiating
requester is `Decision.Request.Event.GPU`; the physical target is `Decision.To`.
Unknown counts remain unknown. The predictor and coordinator are not modified.

The existing executor already placed both identities in `vm.PageActionReq`.
MMU admission formerly rejected unequal identities, and `sendEpochMigration`
used the requester as the copy destination. The corrected existing path uses the
admitted action's target for the native epoch and `GPUReqToVAddrMap`, while the
translation's DeviceID remains its true requester. Ordinary demand migration is
unchanged. A requester that is the old owner must also execute the selected move;
it cannot take the local-translation shortcut.

After copy, all native restart acknowledgments and ownership commit, native
Finish reopens the existing visibility service. A distinct requester receives a
current-generation remote grant through that service, with its original timing
and bounded queue. Demand can join that service. No extra page table or mapping
ledger is introduced. The action response carries the exact completed snapshot
matched by action ID and native request ID, not merely the latest history entry.
The executor validates source, selected destination, PID/VA/birth/version/epoch,
4096 bytes, pinning, retained source, committed mapping and requester token before
calling the existing PPC Outcome. RequesterMapped records an actually granted
remote mapping; it does not move data to the requester.

Response or service backpressure retains the same transaction. Native Finish is
never repeated. A failed post-commit binding/grant is fatal/incomplete, with no
PPC success or invented rollback. All existing pre-control rejections and
post-control fail-stop restrictions remain.

## Failing-first evidence and test scope

`results/libra/p09g/selected-destination-failing-first.log` preserves the original
PPC selecting GPU3 for requester2 and the native endpoint rejecting the action.
An earlier fixture (`fixture-initial.log`) trained only remote GPU3 accesses and
legitimately lacked a local estimate; its controlled setup was corrected to use
real local reads of a separate GPU3 page. It was not an estimator repair.

The native connection then exposed a separate trace-validation assumption:
`parser-source-failing-first.log` and `parser-coordination-failing-first.log`
reject a valid policy epoch because physical destination differed from the CU
origin. The existing parser now retains that equality only for stock demand
migration; policy records still require the original observed root GPU/CU/PID/
path, exact token, lifecycle and order. No schema version or format changes.

| Test | Explicit assertions | Evidence class |
|---|---|---|
| `TestP9GOriginalPPCNonRequesterDestination/dirty=false,true` | Original MMP prediction and original PPC decision requester2/target3; native source1→3; previous GPU4 Ready holder; clean/dirty 4096-byte data; retained source; only GPU3 capacity decreases; actual post-Finish/pre-grant pending window; no early PPC success; valid remote requester2 token; fresh requester2 RDMA and destination3 local read; later GPU1/GPU4 data correct; exactly-once completions | Controlled protocol fixture with explicitly labeled demand-proxy count/trigger inputs. **Not real-workload performance evidence.** |
| `TestP9GCoordinatedOwnerRequesterRouting` | Original requester1 is current source owner; selected target3 still dispatches to3; all four participants; response backpressure; incomplete destination cannot produce a grant/success | Isolated MMU boundary using mock ports, not physical-copy evidence |
| `TestP9GCoordinatedEpochSource` | Valid requester2/target3 accepted; changed GPU, CU, PID, root or false stock classification rejected | Strict parser validation |
| `TestP9GSharedCoordinationPlan` | One native unified32-page region, birth1/owner1/no aliases;800 original ISA kernel commands; correct per-GPU work and fixed page-major consumer order | Cold real-caller plan; execution validated separately |

Existing P9F ACK tests retain duplicate, wrong-epoch, wrong-origin, delayed fourth
participant and post-control failure assertions. Existing P9F real native tests
retain pending third-GPU CU requests, stale-grant rejection, clean/dirty copies,
correct data and capacity. P7C/MMU/TLB/allocator and P9B restart-overlap tests are
preserved; P9C boundary diagnostics still reject unsupported asynchronous claims.

The controlled fixture retains its existing370/4759ns diagnostic costs and
uses prior GPU3 way estimate100, requester2 estimate28 and source1 estimate4.
No such values are injected into the real workload. The controlled clean and
dirty copies respectively confirm PPC34ns after native
Finish, including the actual32-cycle requester mapping service and native response
delivery. Native copy intervals are1758ns and1719ns respectively. These are
controlled simulator measurements, not real-benchmark migration costs.

## Validation results

Fresh commands and exit codes are in `results/libra/p09g/regressions/commands.json`
and `supplemental-commands.json`. Both complete Go suites pass separately. Native
coordination and controlled clean/dirty integration run five times with the race
detector. Original Figure8 and duplicate-trigger maintenance run five race
repetitions. Original two-/four-GPU FIR outputs pass. Results of exact authentic
stream replay and unchanged pair controls are recorded with the workload report.

Preserved unmet capabilities execute and remain **FAIL/BLOCKED**, not passing
implementations: physical-frame retirement, repeated movement, post-control
recovery, AT physical-send fencing and full-aperture routing. Their unchanged
sources and fresh logs are retained. All experiments use verified low-address
routing ranges. Historical P3 remains PARTIAL.
