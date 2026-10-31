# P7B component contract (before B1 code)

B0 passes first: process-aware allocator and actual driver FreeMemory path, atomic
range release, regular/buddy conservation and original rollback. Separate P7A
checkpoint b95c85614566151996de6136083ba84902503db6; no P7B commit authorized yet.

## B1 supported lifetime

Default-OFF optional demand visibility service on the existing shared MMU. Explicit
setup registers allocated, initialized, stationary GPU-resident non-unified pages.
Owner has a ready local mapping; other GPUs have absent entries. This is actual
translation admission/service state, not a P3 observation flag. Registration is
bounded, verified against the global PTE, and bound to native PID, aligned VA,
process incarnation, registration/mapping generation and owner/frame/page size.
Only RW or explicitly read-only registered permission is supported, not a new UVM
permission/coherence hierarchy. Unsupported pages receive correlated failure.

The service owns bounded pending services/waiters, explicit positive cycle service
latency in the actual MMU ticking path, requester readiness and granted holders.
Existing request/response ports carry actual control traffic. Queue-full retains
walking transactions for retry, response-full retains completed service state.
No direct physical memory copy, timestamp edit, synthetic memory request or PMC use.
Owner/physical frame never changes. Original L2 learning precedes the admitted
visibility fault. Coalesced root/CU identities remain in existing P3 ancestry;
only the real representative service triggers prediction.

Registered pages cannot be freed/remapped/removed/updated while this stationary
contract is active. Guard validation runs before allocator reservations/release.
Reset and registration are allowed only during cold setup, before **any actual CU
send or MMU admission globally**, including requests still upstream of the MMU.
Otherwise explicitly reject until a future invalidation/quiescence implementation. Reset advances process
generation; re-registration never reuses a mapping token. No concurrent incarnation
under one PID. Feature activation requires cold translation state. No reclamation,
unpinning, repeated migration or proactive mapping endpoint is added.

## Protocol and policy edges

MMU emits typed read-only admitted visibility fault and service terminal snapshots,
after releasing service locks. Existing P3 collector resolves authentic GPU/CU/root/
downstream identity and writes schema-v2 evidence for these events. V1 records and
historical captures remain byte-compatible; genuine paper far_fault remains absent.
Negative translation response is correlated and propagated without a ready PTE or
data transaction. An invalid GPU demand must terminate explicitly rather than
fabricate bytes or remain pending; full UVM/ISA fault recovery is not supplied.

The existing traceadapter accepts a new explicitly named Tier-1 visibility trigger
mode. It invokes the original MMP, preserves the typed proof on the original
Prediction, then existing pipeline.Handoff feeds that original object to PPC.
The estimator retains the same MMAT pointer. Unknown counts/owners/cost/capacity
remain unknown; optional existing local-send proxy is labeled as such. No authentic
hardware counters or paper-equivalent far fault is invented. Shadow cannot confirm
success or execute proposals. Callback observation does not call mutation APIs.

One complete captured P3 event stream and causal frames must reproduce exact full
audit and component state through the original Phase6/7 replay. Same-time record
order retained. No future reads, reconstructed candidate lists or duplicate policies.

## Required validation

B1-01..20 in root instructions: local/first remote/subsequent/missing global,
multi-CU merge/two remote GPUs/backpressure/stale replies/lifecycle/dirty permissions,
v2 trace proof/original counted handoff/exact replay/OFF preservation/resources/
process generations/paper-fault distinction/all prior tests/five repeats/races and
separate expected future failures. Scope gaps or failing cases must remain reported
PARTIAL/BLOCKED rather than weakening a test or widening migration architecture.

## Validated final contract

The actual token additionally binds the native page-table allocation birth and
mapping version; prior-remapped pages cannot register. These host correctness
metadata are not a complete physical-frame epoch mechanism. Direct PTE update/remove
and allocator free/remap/replacement preflight the same stationary guard. Permission
is checked at each top request, including MSHR merges and cached translations.

Negative responses terminate at the original CU as failed terminals. Because the
stock serial engine ignores handler errors, the implementation uses the bound driver
checker / `Platform.RunChecked`; no scheduler change or successful fault recovery
is claimed. Raw Engine.Run alone cannot establish enabled-workload success.

The final [B1 report](07B1-demand-visibility.md) records scoped PASS and the exact
[command manifest](../../results/libra/p07b1/validated-reviewed/commands.json).
Live/offline replay compares unmodified complete captures exactly. Analysis-only
alpha-renaming of numeric request labels measures repeat stability; it never alters
replay inputs. Internal timing variability and current cold-lifetime restrictions
remain explicit. [Phase8 entry](08-entry-gate.md) is NO.
