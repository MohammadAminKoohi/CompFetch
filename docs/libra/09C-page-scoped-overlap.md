# P9C — page-scoped overlap feasibility and stop gate

**P9C BLOCKED at Gate 1. No page-scoped executor or early-resume protocol was
implemented or enabled.** The currently validated global protocol is preserved.
Normal regression/diagnostic tests passing does not satisfy the requested new
copy/computation-overlap capability. The explicit unmet AT capability test fails.

## Entry review and checkpoint

Read the complete 43-line `LIBRA_PHASE9C_CORE_COMPLETENESS.md`, the roadmap and
requested prior contracts/reports, including the untracked P9B tests. Current
paper extraction is identical, after whitespace normalization, to the complete
1,050-line P9B paper reading. Revisited its migration/fault/coordination discussion;
the paper relies on UVM migration support and does not supply this checkout's
page-scoped native ACK protocol. This audit uses actual source and new tests,
not only prior PASS reports.

Entry branch LIBRA, HEAD `637c13b138d126bc69eafadbb864ff924f3c1ee5`, with the
14 intended P9B files uncommitted. Reviewed 882 Go hashes, 2,768 P9B artifact hashes,
all 14 intended file hashes, unchanged local module/dependency files and identical
rebuilt P9B executable. Reanalysis reproduced 52 files byte-for-byte. Fresh full
Akita/MGPUSim suites, P9B native/ACK race tests×five, original FIR 2/4×five, all
three lifecycle capability failures and the routing failure were verified.
Twenty fresh original-host trials reproduce the 34/31/2/1 action accounting;
original same-stream replay matches the full audits and component state.

P9B checkpoint created after validation:
**`298e1ac6c102c61770a8263bde29279f1bcf2c30`**, parent `637c13b1…`.
Exactly 15 intended files: 14 P9B implementation/test/script/docs and one small
review manifest. No bulk evidence/archive or unrelated file was committed.
Review: [checkpoint metadata](../../results/libra/p09c/checkpoint/checkpoint-validation.json),
[committed manifest](../../results/libra/p09b/checkpoint-reviewed.json).
The unrelated pre-existing `results/libra/RAW_EVIDENCE.md` deletion and historical
untracked/user files remain unchanged. P9C tests/docs/evidence are uncommitted.

## Required proof — stronger than address classification

For a native target `(PID,VPN,allocation birth,mapping version,epoch,source PA,
pending destination PA)`, all of the following must hold before useful B work
can run concurrently with a copy of A:

1. New A references cannot cross the virtual-to-physical boundary using an old
   validated response, cached fill, MSHR or queued physical request.
2. Every old A write/dirty eviction either completes before the copy's reads or
   is held/retired with a verified exactly-once logical replay contract.
3. Late A reads/responses/grants cannot install an obsolete mapping or consume a
   current request's completion. No source or destination frame is reused.
4. B requests, responses, MSHRs and cache state are retained or correctly retried;
   removing a CU pause cannot leave the global discard protocol dropping B.
5. Real copy and required scoped ACKs join before commit/Finish/PPC confirmation.
   Missing/failed post-control ACKs remain fail-stop, not fabricated recovery.

**PA does distinguish the known retained A/B frame ranges in this bounded
one-PID experiment.** Missing per-packet birth alone is not an impossibility
proof, and full frame reclamation is not a prerequisite for this one-shot task.
What is missing is a lossless, acknowledged per-page admission/retirement cut
across the actual queues and dirty state. Source retention protects reachability;
it does not prove immutability against a late write during copying.

## Actual reference and synchronization audit

| Boundary / existing source | Information and protection present | Missing condition for page-scoped execution |
|---|---|---|
| `mgpusim/timing/cu/computeunit.go`: `runPipeline`, flush/shadow/restart | Authentic GPU/CU port roots; whole-CU pause and tracked shadow replay | Current replay accompanies whole-pipeline discard. There is no per-A suspension preserving arbitrary live B wave/request state. |
| `akita/mem/vm/addresstranslator/addresstranslator.go`: `translate`, `parseTranslation`, `createTranslated*Req`, control handlers | Original virtual req and correlated translation; response includes native mapping; AT has sent-request correlation | No native epoch revalidation at physical send. Global discard clears all translation and in-flight lists; restart drains all ports. A correct delayed old response can issue after epoch admission if that discard is omitted. |
| `akita/mem/vm/tlb/tlb.go`: `lookup`, `parseBottom`, `handleTLBFlush`, `handleTLBRestart`; `tlbmshr.go` | Native birth/epoch/visibility validation at TLB use/fill; exact bottom request ID; A resident invalidation is addressed | Flush also resets **all** MSHRs/responding entry and pauses the TLB. Restart drains all queued top/bottom traffic. A VA list does not make the control lossless for B. |
| `akita/mem/cache/protocol.go`; `writearound`/`writethrough/controlstage.go` | Cache lines/transactions carry physical addresses; native whole-cache discard/reset works with CU replay | Flush has no PID/page/range selector. Even setting DiscardInflight=false still drains queued unrelated top-port requests during hard reset. No acknowledged A-only ingress/dirty-state fence exists. |
| `akita/mem/cache/writeback/{flusher,writebufferstage,writebackcache}.go` | Dirty tags, victims, fetch/eviction addresses and outstanding write ACKs; actual pending/issued writebacks survive writeBuffer.Reset | Existing protection is stronger than merely clearing all counters: flusher waits these real lists. But it scans dirty blocks and resets global directory/MSHR state; it does not certify non-target preservation or transport ingress after an early resume. |
| `mgpusim/timing/rdma/comp.go`: `fullyDrained`, ingress, `cloneReq`, restart | PA/data and paired request IDs for accepted transactions; L1 ingress pause; correlated native drain/restart | Drain checks two transaction arrays, not queued unparsed ToL1 requests. A valid ACK can coexist with an old queued physical A write. Clones drop PID/Info; PA remains, but no native birth/retirement proof is carried. |
| `akita/sim/directconnection.go`, existing network queues | Real queued/delivered message IDs and backpressure | A consumer's empty transaction array does not itself cover accepted-but-undelivered/unparsed traffic. No page-range retirement acknowledgment is exported to the epoch authority. |
| `akita/mem/dram/memcontroller.go`: `parseTop`, `finalize*Trans` | Actual physical transaction/subtransaction and storage completion; original message retained | No epoch/page-range admission fence or scoped quiescence API. Looking up the current PTE is not proof of a delayed packet's original lifetime. |
| `mgpusim/timing/pagemigrationcontroller/{pmc,migrationepoch}.go` | Correct token, source/destination PA,64 pull/write matches,4096 bytes, late-response rejection | Copy correctness does not establish that unrelated cache/AT/RDMA references were fenced. Keep all its checks. |
| `akita/mem/vm/{migrationepoch,demandvisibility_epoch}.go`; `mmu/migrationepoch.go` | Process/birth/version/epoch identity, committed/pending owner separation, mutation guards, closed grants/waiters, safe commit/Finish | Ready/holders are translation-service state, not a physical-reference certificate. MMU isolation of A does not intercept a reference already past translation. |
| `mgpusim/driver/migrationepoch.go`; `timing/cp/{commandprocessor,migrationepoch}.go` | Exact native ACK sets; global CU→AT→cache→TLB chain; full copy then restarts/commit; P9B independent restart join | No target-only quiescence ACK or lossless B-preserving control contract. Merely changing a stage check would bypass protection, not establish it. |
| Existing P3 collector, MMP, estimator, PPC, executor and replay | Authentic observation lineage, original Prediction/Decision/count evidence, physical completion lifecycle | P3 trace ancestry is not a native reference fence. Completed CU requests do not imply dirty cache lines/writebacks are retired. No policy component is replaced. |

Physical cache PID0 is an existing physical-address convention, **not GPU0 or
CPU placement**, and was not blindly changed to the original process PID.
The AT preserves opaque user Info; RDMA/cache-generated clones may not. An
optional native reference descriptor would need separate lifetime semantics and
propagation without changing this convention or overwriting user Info.

## Compact counterexamples and available protection

New tests execute actual existing parser/control/predicate methods over isolated
native messages/state with mocked ports. They are **unit boundary diagnostics**,
not GPU kernels or implemented page-scoped transfers. Fixture logical times are
not reported as measured physical latency.

| Test | Exact observation | Capability classification |
|---|---|---|
| `TestP9CObserveUnfencedDelayedTranslation` | Native response validates before Begin and fails native mapping validation after Begin. The AT nevertheless forwards correctly correlated read/write to old source PA `0x100001040`. Global AT discard deliberately omitted in this isolated candidate-boundary test. | Diagnostic PASS; async A fence unavailable. Not a new failure of the preserved global execution. |
| `TestP9CRequireEpochFenceBeforePhysicalSend` | With explicit experimental tag, asserts old mapping must not cross the physical boundary. Both read/write assertions FAIL. | **FAIL/BLOCKED requirement**, preserved, not counted as PASS. |
| `TestP9CObserveUnrelatedMSHRReset` | Native-authority-enabled TLB flush of A=4096 also removes B=8192 MSHR/responding state and pauses the TLB. | Diagnostic PASS; selective non-target preservation unavailable. |
| `TestP9CObserveNonTargetIngressDiscard` | Whole-cache ACK drops queued B=`0x100002000`; both native DiscardInflight=true and proposed flag-only false variant do so. | Diagnostic PASS; a flag change alone is not lossless scoped control. |
| `TestP9CExistingWritebackAcknowledgmentProtection` | Existing Reset retains pending/issued evictions and fetches; flush cannot complete until these lists empty. | Existing protection PASS. No claim that global flush loses these already-tracked writebacks. |
| `TestP9CObserveQueuedIngressOutsideDrainCertificate` | Correlated drain ACK with both tracked arrays empty while A write remains queued at paused ToL1. Clone preserves address/data but loses PID/Info. | Diagnostic PASS; ACK is not a page-range ingress certificate. |

Commands, environment and raw logs: [commands](../../results/libra/p09c/commands.json).
Five race repetitions of all normal boundary tests PASS. The tagged unmet
capability remains FAIL. Initial `akita-boundaries-five-race.log` includes a new
cache fixture's missing-engine panic; `.WithEngine(sim.NewSerialEngine())` fixes
that setup without altering assertions or production behavior. Final logs retain
correct correlation/Write bits. No incorrect result is silently discarded.

```bash
# akita/
go test -mod=readonly -race -count=5 -v -run '^TestP9C' ./mem/vm/addresstranslator ./mem/vm/tlb ./mem/cache/writeback ./mem/cache/writearound
go test -mod=readonly -count=1 -tags=libra_page_scope_experimental -v -run '^TestP9CRequireEpochFenceBeforePhysicalSend$' ./mem/vm/addresstranslator
# mgpusim/
go test -mod=readonly -race -count=5 -v -run '^TestP9C' ./timing/rdma
```

## Candidate shortcuts considered, not enabled

Removing CU halt alone leaves global cache/TLB/AT discard deleting valid B
requests. Skipping AT flush alone admits delayed old A translations. Restarting
RDMA early opens an ingress queue not covered by its empty-array drain predicate.
A holder list or current-PTE lookup does not repair those semantics.

A full initial global flush followed by early GPU resume and a still-paused RDMA
is a possible *future bounded local-B* approach, not proven impossible. It still
needs a certificate that all old local A references are completed or safely held
across transport/cache ingress, and native epoch facts recording the different
restart/copy order. It also retains global initial pauses and delays remote B
traffic. The isolated tests here do **not** prove that every such alternative
must corrupt data. They establish that the existing interfaces do not supply the
required general proof; we did not enable an unproven early-resume variant.

Meeting the instruction's target-only preservation rule requires coordinated
AT admission/retry, target-aware TLB MSHR handling, cache dirty/ingress fencing
and RDMA queue certification. Adding an unused metadata field cannot establish
that contract. This is beyond a small identity-only patch, and the explicit
Gate 1 stop rule applies. No global reference directory, scheduler, second page
table, new predictor/PPC or migration controller was introduced.

## Required integration matrix after the stop gate

| Requirement | Current guarded support / P9C result |
|---|---|
| Clean/dirty native copies, multiple CUs, pending translations | Fresh P9B native race×five and complete suites PASS. Page-scoped version BLOCKED/NOT RUN. |
| Wrong epoch, duplicate completion, stale visibility/TLB/native mapping | Existing native integration PASS under global protocol. No async scoped validation claimed. |
| Source old-frame read/PMC late reply | Existing delayed-source native probe PASS, source retained. Not a retirement or late-write safety proof. |
| Pending cache/dirty writeback | Native protections and new predicate test observed. No per-page concurrent-copy certificate. |
| RDMA ingress / AT stale response / unrelated MSHRs | New boundary gaps above reproduced. Gate 1 BLOCKED. |
| Same VA across PID and allocation generations | Existing allocator/epoch regressions PASS. New execution mode remains bounded/absent; no inferred physical PID provenance. |
| Failure before synchronization | Existing native reservation/OOM rejection tests PASS. |
| Failure after synchronization / incomplete copy | Existing fail-stop assertions PASS; successful recovery capability still FAIL/BLOCKED. |
| Original MMP/PPC/executor/replay connection | Fresh real-kernel streams and exact original replay PASS. No new standalone implementation. |
| Useful B CU operations during A copy | Existing guarded/restart-overlap real-kernel traces show 0. Requested page-scoped mode BLOCKED/NOT RUN. |
| Active page-scoped performance, accuracy and coverage | No new mode/run; cannot report success or a speedup. Preserved baselines are in the real-kernel report. |

## Minimal next task and stopping boundary

The first justified implementation task is an opt-in native **AT physical-send
fence**: revalidate the original PID/VA/allocation/mapping response at send,
retain the logical request across closure, permit unrelated B requests, and
retranslate/resume exactly once after the valid native epoch completes. Preserve
opaque user Info and physical PID0 behavior; carry a separate immutable page
reference where needed through existing clones. Test delayed valid replies,
backpressure, PID/VA collisions, allocation reuse and B progress with the failing
reproducer above. This uses the existing authority, not a new owner table.

That first task alone would **not** authorize page-scoped migration: cache/TLB/
RDMA target fencing and their ACK proof must then be completed and validated.
No new path should be activated merely because isolated fence tests pass.
Source retention and pinning remain, and no recovery or repeated movement is
added. Historical P3/P7C/full Phase 8 remain PARTIAL. **STOP after P9C.**
