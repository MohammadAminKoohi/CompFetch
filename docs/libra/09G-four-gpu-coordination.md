# P9G — four-GPU shared-page coordination

## Scope and checkpoint

Branch LIBRA. Independently reviewed P9F checkpoint:
`888f64a5fa1e725e0191e10bc2d042c6174c1944`, parent
`540034b2435601ba7bec444746f1a7bad35f4681`. Exactly 24 reviewed files were
committed, including the compact inventory; no bulk results or unrelated files.
All 23 intended hashes and 907 raw evidence hashes matched. Fresh separate full
Go suites, native/visibility races repeated five times, standalone races, original
FIR 2/4 and exact four-GPU replay pass. Commands: `results/libra/p09g/checkpoint/`.

## Pre-implementation contract

The paper's IV-C/Figure 12 selects the GPU with highest estimated demand, then
maps the requesting GPU. These are distinct identities. Existing PPC already
computes `To` and `NeedsRequesterMapping` correctly; no policy change is needed.
The active request already carries Requester, Destination, original prediction
and decision IDs, PID/VA and expected allocation/mapping identity. The native
migration token and driver/CP/PMC already use a separate DestinationGPU.

The demonstrated gap is in MMU admission/epoch dispatch: admission requires
Destination=Requester, and dispatch uses the translation's requester as its
physical target. The bounded extension will preserve the translation origin,
use the original action's selected target for epoch/copy dispatch, and use the
existing requester-local visibility service after native Finish when the
requester differs from that target. No new page table/controller/coordinator.

Required sequence:

1. Validate original source/target/requester, native binding and eligibility.
   A non-requester migration additionally needs an existing unified visibility
   registration; stationary/non-unified pages remain ineligible.
2. The existing global epoch closes old grants, reserves the selected GPU's
   frame and drains/flushes/invalidates all four participants.
3. The existing PMC copies 4096 bytes; all native copy/restart ACKs and actual
   commit remain required. Source frames stay retained and the new page pinned.
4. Native Finish reopens current-generation visibility. Admit the *original
   requester* into the existing timed mapping service; merge real waiting demand
   or retry bounded service backpressure without losing the action.
5. Match the exact completed native action/epoch, including when another native
   operation appears in history. Return the selected owner's PA with a valid
   requester grant, never a false local mapping.
6. The existing executor verifies both physical completion and requester grant,
   then reports the original PPC outcome with RequesterMapped=true. Post-control
   or post-commit mapping failure is fatal/incomplete, never a pre-control failure
   receipt or a claimed rollback.

Equal requester/destination operations retain their existing timing and receipt
path. Ordinary demand migration retains requester-directed behavior. No ACK,
latency constant, count threshold, maintenance rule or algorithm is changed.

## Fixed real profile, declared before implementation

One 32-page (32768-float) unified shared region initially on GPU1. Original
one-tap FIR ISA: GPU1 produces it; GPUs2,3,4 each execute four passes of useful
local training on their own input, then four passes reading the **same** shared
region. Consumer shared reads use round-robin GPU2,3,4 per page in each pass.
All input buffers are allocated before kernel command packets, as in the existing
profile. No layout/input/pass-count search is permitted. Each original kernel's
output is checked against the independent CPU identity-filter reference.

Expected work: GPU1 32 kernels; each consumer 256 kernels; total800 kernels,
819200 verified output floats and268800 exactly-once logical CU completions.
This is serial host admission with original RunChecked/D2H dependencies, not
asynchronous migration, simultaneous kernel execution or a published benchmark.
The independent-pair profile remains unchanged and separately labeled.

Four GPUs, 64CUs/GPU, default4GiB/GPU/network,4096-byte pages, costs370/4648ns,
lookup threshold4, no scheduled maintenance and P9B restart overlap. One-shot
pinning/source retention/fail-stop stay enabled. No synthetic trigger, count,
prediction or decision is allowed in the real profile. Controlled PPC/native
fixtures are a separate evidence class.

Once correctness passes: three sequential independent trials each of stock,
visibility-only and combined. Store complete read-only captures for trial1,
compact native/action/counter/outcome ledgers and every raw time for all trials.
No new no-coordination policy: report the ablation unavailable unless the existing
code exposes a defined original mode. No eight-GPU experiment is authorized.

## Metric adaptation required by the connection

Keep initiating requester distinct from selected data destination throughout
original Prediction/Decision/native receipt. Candidate accuracy follows the
original predicting/requesting GPU. Physical speculative data accuracy and local
coverage follow the *selected destination* and actual copy/visibility completion,
not a remotely mapped requester. Initiating-page moves remain demand-classified.
Mapping completion, full data completion and PPC confirmation are separate times.
Retrospective future-use scoring never drives online policy.

## Completed connection and gate

**PASS — Genuine bounded four-GPU coordination.** All four GPUs access the same
32 pages with correct CPU-reference outputs and exactly-once logical completions.
The original pipeline selects35 migration proposals and156 mappings, with31
successful data moves,3 safe eligibility rejections and1 cancellation. All32 shared
pages retain all four demand entries;30 retain four known estimates. The policy
keeps destination2 after the first move when the consumer estimates tie.
No non-requester data destination is forced into the real workload.

The original-PPC clean/dirty controlled fixture does select destination3 for
requester2. It executes a real4KiB native copy and then the original requester's
timed remote grant before PPC confirmation. These inputs are controlled diagnostic
evidence, separate from real-kernel prediction/count/performance evidence.

## Exact implementation inventory

Production:

- `akita/mem/vm/mmu/pageaction.go`: remove requester=target restriction only
  behind current unified-registration/epoch eligibility; match exact completed
  action history and require real remote requester grant after native Finish.
- `akita/mem/vm/mmu/migrationepoch.go`: target the original admitted destination;
  preserve origin; retain completed transactions under existing backpressure.
- `akita/mem/vm/mmu/mmu.go`: connect existing action response to timed visibility;
  fail-stop on a post-commit grant failure.
- `mgpusim/research/libra/active/executor.go`: verify source/target/PID/VA and
  distinct-requester token; confirm the existing RequesterMapped outcome.
- `mgpusim/research/libra/trace/migration.go`: allow policy destination distinct
  from original CU root; preserve original root and stock source checks.
- `mgpusim/samples/libra-performance/shared.go`: fixed opt-in same-region profile
  using original ISA/caller; old pair ordering/arguments remain unchanged.
- `mgpusim/samples/libra-performance/main.go`: explicit fixed-profile flag;
  selected-destination data-use fields separate from legacy requester fields;
  verify final owner against the configured actual participants.

Tests: existing `research/libra/active_test.go` helper retains its old two-GPU
wrapper; new `mmu/coordination_test.go`, `research/libra/coordination_test.go`,
`research/libra/trace/coordination_test.go`, and
`samples/libra-performance/coordination_test.go` exercise the actual callers.
Two small `scripts/libra-phase9g-{run,analyze}.py` scripts freeze source/binary,
run the declared cohort and reuse existing logical-request/ACK scorers. No new
replay engine, simulator controller, estimator, predictor or coordinator.

The four new P9G reports and STATUS document the results. Exact file hashes,
commands, exit codes and preserved capability-source hashes are in the compact
P9G manifest. P9F is checkpointed; P9G changes remain uncommitted for review.
Unrelated files and the pre-existing RAW_EVIDENCE.md deletion remain untouched.

See [correctness](09G-coordination-correctness.md),
[accuracy/performance](09G-accuracy-coverage-performance.md) and
[remaining lifecycle](09G-remaining-lifecycle.md). No next phase was started.
