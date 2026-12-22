---
name: debug-mgpusim-hang
description: >-
  Use this skill when diagnosing simulation hangs, deadlocks, timeouts,
  unknown-opcode panics, or bit-exact golden mismatches in MGPUSim, Akita v3,
  or CompFetch-SW.
---

# Debug MGPUSim / Akita Hangs & Mismatches

Follow this ordered triage tree before changing simulator logic. Reference: [WORKFLOWS_AND_PITFALLS.md](../../../docs/agent/WORKFLOWS_AND_PITFALLS.md).

## 1. Check for Pre-Existing Sequential `DrainCommandQueue` Hang

- **Symptom**: Running multiple `RunScenario` or `TestPersistentFastCodecsOnGFX803` tests in one Go binary hangs inside `driver/api.go:360`.
- **Action**: Re-run the failing case alone with `-run '^ExactTestName$' -count=1 -timeout 120s` or via isolated CLI (`cmd/compfetch-sw-eval`). If it passes solo, it is the known driver wakeup issue, not your code.

## 2. Check `OCQ`/`IDQ` Deadlock (Track B Local Decode)

- **Symptom**: Hangs on a `CompressedPool` hit while pool misses succeed.
- **Checks**:
  - Destination `physical.Controller` (`Source: false`) must only write `IDQ` (`dest_root + RingBytes`), never `OCQ` (`dest_root + 0x0000`).
  - GPU2 `OCQ` local HBM decode (`op=2`) must set `FLAG_LOCAL_DECODE (0x10)` so `persistent.cl` skips `while(qload(d+56)!=0)`.
  - Verify `TEMPLATES` (`0x9000`) is copied to both `sourceRoot` and `destRoot`.

## 3. Check ROCm 3.8 Compiler Faults & Opcode 264

- **Symptom**: Immediate panic on VOP3a opcode `264` (`v_mul_u32_u24_e64`), garbled flags, or unexpected private-memory spills.
- **Action**: Follow [build-gfx803-kernels](../build-gfx803-kernels/SKILL.md) to verify `-opt-bisect-limit` excludes `SI Fold Operands on function (paged_consumer)`, and grep `scenarios.cl` for raw `* 24` / `* 2112`.

## 4. Check Akita `TickingComponent` Starvation & Backpressure

- **Symptom**: Simulation stops advancing or stalls silently at a fixed `VTimeInSec`.
- **Checks**:
  - Does `Tick(now)` return `false` while queued work still exists without another event calling `TickNow`?
  - Did a component drop a message when `port.Send(msg)` returned a non-nil `*sim.SendError`?
  - Is a ring buffer full (`Workers=4, Depth=16`, `StreamWindow <= 4`) without freeing/acknowledging descriptors (`status=3 -> 0`)?

## 5. Check Golden / Equal-VRAM Verification Mismatch

- Compare the 128-byte descriptor offsets against [TRACK_B_ABI_AND_KERNELS.md](../../../docs/agent/TRACK_B_ABI_AND_KERNELS.md).
- Confirm header-first split sizes (`512 B` for Zero-Mask; `1,024 B` for BDI/FP-Shuffle) match between `persistent.cl`, `persistent_lib.clh`, and Go reference codecs (`mgpusim/compression/codec.go`).
- Confirm `AvailableVRAM = VRAM_comp + 64 KiB` and `DestinationAllocatedVRAM <= AvailableVRAM`.
