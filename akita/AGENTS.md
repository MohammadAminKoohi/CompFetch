# `akita/` — Discrete-Event Engine & Memory Rules

Read root [../AGENTS.md](../AGENTS.md) for overall project constraints. This local checkout (`github.com/sarchlab/akita/v3` at `v3.0.0-alpha.31`) is linked directly into `mgpusim/` via `replace github.com/sarchlab/akita/v3 => ../akita` in [../mgpusim/go.mod](../mgpusim/go.mod). Edits here immediately affect MGPUSim on rebuild.

## Core Simulation Invariants

- **Simulated time**: all events use `sim.VTimeInSec` (seconds, `float64`). Convert cycles using each component's own frequency (CU clock vs 500 MHz HBM vs 1 GHz DMA controller).
- **Ticking contract (`sim.TickingComponent`)**: `Tick(now)` must return `true` when it made progress (which reschedules the next tick) and `false` only when genuinely idle. A component stops ticking permanently if it returns `false` while work remains queued without an incoming message/event calling `TickNow`.
- **Port backpressure & retry**: never drop a message when `port.Send(msg)` returns a non-nil `*sim.SendError`; retain it and retry on the next tick. Always consume incoming ports only when internal buffers can accept the item (`Peek` -> process -> `Retrieve`).

## Custom Repo Extensions (Do Not Break)

| Package | Added / Modified Files | Purpose |
| :--- | :--- | :--- |
| `mem/vm/` | `demandvisibility.go`, `demandvisibility_epoch.go`, `migrationepoch.go`, `migrationlifetime.go`, `pageselective.go`, `pageaction.go`, `coldallocation.go`, `earlyrestart.go`, `physicalquiescence.go` | Direct RDMA `DemandVisibility` (`T1` tier), migration epochs & page lifetime tracking |
| `mem/vm/mmu/` | `mmu.go`, `migrationepoch.go`, `pageaction.go` | Epoch-scoped migration coordination & visibility |
| `mem/vm/tlb/` | `tlb.go`, `tlbmshr.go`, `pageflush.go`, `migrationcut.go`, `quiescence.go` | Selective page flush & quiescence |
| `mem/vm/addresstranslator/` | `addresstranslator.go`, `migrationfence.go`, `quiescence.go` | Migration fencing & retry safety |
| `mem/cache/{writeback,writethrough,writearound,writeevict}/` | `isolation.go`, `pageflush.go`, `quiescence.go`, `streaming.go`, `uncacheable.go` | Cache isolation, page-selective flush, and quiescence |
| `mem/dram/` | `memcontroller.go`, `quiescence.go`, `utilization.go` | DRAM utilization tracking & quiescence |
| `noc/networking/pcie/` | `pcie.go`, `bandwidth_test.go`, `rate_test.go` | Rate-limited PCIe link modeling (4–32 GB/s, 64 B flits) |

## Track B Boundary

For **Track B (`CompFetch-SW`)** work, do **not** add compression hooks, special shortcuts, or modified semantics inside `akita/` caches, TLB, MMU, or DRAM. Keep Akita clean and faithful to baseline hardware.

## Verification

```sh
# Always run the full Akita suite after editing anything in akita/
go -C akita test ./...
# Spot-check downstream MGPUSim impact
go -C mgpusim test ./timing/compression/physical ./timing/pagemigrationcontroller
```
