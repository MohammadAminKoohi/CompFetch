# `mgpusim/` — Simulator & CompFetch Rules

Read root [../AGENTS.md](../AGENTS.md) for overall project constraints. This module (`github.com/sarchlab/mgpusim/v3`) links the local Akita checkout via `replace github.com/sarchlab/akita/v3 => ../akita` in [go.mod](go.mod); any change in `../akita` takes effect immediately on rebuild.

## Key Packages

| Package | Role |
| :--- | :--- |
| [compression/](compression/) | CPU golden codecs (`CodecID 0..6`), `fpshuffle.go`, `persistent.go`, and `kernels/` (`persistent.cl`, `persistent_lib.clh`, `persistent.hsaco`) |
| [timing/compression/physical/](timing/compression/physical/) | Minimal indirect-length SDMA frontend (`33,120 B` SRAM streaming, `StreamWindow=1..4`, `HighPrio`, `0xe008` congestion reg) |
| [timing/pagemigrationcontroller/](timing/pagemigrationcontroller/) | Track A inline PMC compression model (`pmc.go`), migration epochs, source lifetime tracking |
| [benchmarks/phase2/](benchmarks/phase2/) | Track B harnesses (`scenarios.go`, `workloads.go`, `physical.go`), `gpu/scenarios.cl` (`paged_consumer`), and `analyze_*.py` |
| [research/libra/](research/libra/) | LIBRA active migration (`active/`), estimator (`estimator/`), shadow (`shadow/`), tracing (`trace/`) |
| [samples/runner/](samples/runner/) | Platform builders (`r9nanobuilder.go`, `timingplatform.go`, `platform.go`) |
| [samples/libra-performance/](samples/libra-performance/) | Track A multi-GPU workloads (`W1–W7`, `N1–N3`, Cross-RC) |
| [cmd/](cmd/) | CLI binaries: `compfetch-sw-eval`, `helper-sweep`, `physical-experiment`, `scenario-experiment`, `libra-mmp`, `libra-replay`, `libra-trace-check` |

## Track B (`CompFetch-SW`) Implementation Rules

- **Zero mocked delays**: never introduce `Codec.Estimate`, host callbacks, or synthetic sleep/latency inside the measured Track B path.
- **Keep binary ABI locked**: any change to the 128-byte descriptor or 64 KiB root page layout must be updated across `persistent.cl`, `scenarios.cl`, `compression/persistent.go`, `timing/compression/physical/`, `benchmarks/phase2/scenarios.go`, and [../docs/agent/TRACK_B_ABI_AND_KERNELS.md](../docs/agent/TRACK_B_ABI_AND_KERNELS.md).
- **Race-free `OCQ`/`IDQ` ownership**: destination `physical.Controller` (`Source: false`) touches only `IDQ`; GPU2 `paged_consumer` exclusively owns `OCQ`. Local HBM decodes must set `FLAG_LOCAL_DECODE (0x10)`.
- **Equal-Total-VRAM**: always preserve `EqualBudgetRawFrames` accounting and bit-exact golden verification.

## OpenCL (`gfx803`) Rules

- After editing `.cl` or `.clh` files, rebuild `.hsaco` and `.sha256` with Docker ROCm 3.8 (`compression/kernels/build_persistent.sh` or `benchmarks/phase2/gpu/build.sh`). See [../.agents/skills/build-gfx803-kernels/SKILL.md](../.agents/skills/build-gfx803-kernels/SKILL.md).
- Keep `0` private-memory spills and avoid `* 24` / `* 2112` (triggers unsupported VOP3a opcode 264 `v_mul_u32_u24_e64`); use `mul24_u32` / `mul_stride` bitshift helpers.
- Do not change `-mllvm -opt-bisect-limit=1619` without re-verifying that `SI Fold Operands on function (paged_consumer)` is NOT run.

## Testing & Vet

```sh
# Fast targeted tests
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1

# Targeted vet (excludes pre-existing samples/libra-performance/dma_lifecycle_test.go:37 failure)
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2
```

- Avoid running multiple `RunScenario` or `TestPersistentFastCodecsOnGFX803` cases sequentially in one Go process (`driver/api.go:360` `DrainCommandQueue` hang). Use isolated CLI runs (`go -C mgpusim run ./cmd/compfetch-sw-eval ...`).
