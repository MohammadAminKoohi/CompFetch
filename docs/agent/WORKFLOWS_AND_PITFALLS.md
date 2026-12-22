# Workflows, Verification Tiers & Known Pitfalls

Concrete execution recipes and troubleshooting guides for **MultiGpu-Simulator**. Pair with the workspace skills in `.agents/skills/`.

## Verification Tiers

Run the lowest tier that covers your change before scaling up:

### Tier 1 — Fast Unit Tests & Targeted Vet (`< 30 s`)
```sh
go -C akita test ./...
go -C mgpusim test ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/scenario-experiment
go -C mgpusim test ./benchmarks/phase2 -run 'TestWorkload|TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1
go -C mgpusim vet ./compression ./timing/compression/physical ./timing/cu ./emu ./insts ./cmd/compfetch-sw-eval ./cmd/scenario-experiment ./benchmarks/phase2
```

### Tier 2 — Kernel Rebuild + Single Isolated Check
Required after editing `.cl` or `.clh` files (needs Docker Desktop + `rocm/dev-ubuntu-20.04:3.8`). See [build-gfx803-kernels](../../.agents/skills/build-gfx803-kernels/SKILL.md).
```sh
bash mgpusim/compression/kernels/build_persistent.sh
bash mgpusim/benchmarks/phase2/gpu/build.sh
go -C mgpusim test ./compression -run TestPersistentFastCodecsOnGFX803 -count=1
```

### Tier 3 — Full Benchmark Suites
See [run-compfetch-eval](../../.agents/skills/run-compfetch-eval/SKILL.md).
```sh
# Track B: 56 isolated runs + analyzer
python3 scripts/run_compfetch_sw_eval.py --workers 4 --timeout 360
python3 mgpusim/benchmarks/phase2/analyze_compfetch_sw.py

# Track A: restore legacy fixtures if needed, then run sweeps
python3 scripts/libra-test-fixtures.py
python3 scripts/run_validated_benchmarks.py
python3 scripts/run_config_optimization.py
```

### Tier 4 — Paper & Diagrams
See [update-micro-paper](../../.agents/skills/update-micro-paper/SKILL.md).
```sh
python3 scripts/generate_compfetch_sw_diagram.py   # Excalidraw v2 + PNG (requires rsvg-convert)
bash paper/build.sh                                # Generates fig1..fig6 + paper/main.pdf via tectonic
```

---

## Known Pitfalls & Exact Fixes

### 1. ROCm 3.8 `SI Fold Operands` Pass Limit (`scenarios.cl`)
- **Symptom**: [mgpusim/benchmarks/phase2/gpu/build.sh](../../mgpusim/benchmarks/phase2/gpu/build.sh) fails with `Compiler pass numbering changed: revalidate the Fold Operands workaround.`
- **Cause**: ROCm 3.8's `SI Fold Operands` corrupts immediate target flags in `paged_consumer`. `build.sh` pins `-mllvm -opt-bisect-limit=1619` right before pass `1620`.
- **Fix**: Run `clang-ocl` inside `rocm/dev-ubuntu-20.04:3.8` once with `-mllvm -opt-bisect-limit=-1` to find the new pass index `N` of `SI Fold Operands on function (paged_consumer)`, then set `-opt-bisect-limit=$((N-1))` and update the `grep` assertion in `build.sh`.

### 2. Unsupported `v_mul_u32_u24_e64` (VOP3a Opcode 264)
- **Symptom**: MGPUSim panics or rejects an unknown VOP3a instruction opcode `264` while executing `scenarios.hsaco` or `persistent.hsaco`.
- **Fix**: Do not multiply runtime integers by `24` or `2112` directly in `scenarios.cl`; keep the `mul24_u32` and `mul_stride` bitshift helpers.

### 3. Sequential `DrainCommandQueue` Hang (`driver/api.go:360`)
- **Symptom**: Running multiple `RunScenario` or `TestPersistentFastCodecsOnGFX803` subtests sequentially inside a single `go test` process hangs indefinitely waiting on a driver wakeup.
- **Fix**: Always run multi-case sweeps via isolated CLI invocations (e.g., [run_compfetch_sw_eval.py](../../scripts/run_compfetch_sw_eval.py) invoking `cmd/compfetch-sw-eval`), which passed 56/56 with zero hangs.

### 4. Pre-Existing `go vet ./...` Error in `mgpusim`
- **Symptom**: `go -C mgpusim vet ./...` fails on `samples/libra-performance/dma_lifecycle_test.go:37` (`prepareSharedFour` arg count).
- **Fix**: Do not touch upstream `dma_lifecycle_test.go` unless tasked with it. Use the targeted `go vet` package list in Tier 1 above.

### 5. `OCQ`/`IDQ` Deadlock on GPU2 Local Decode
- **Symptom**: `CompFetch-SW` hangs specifically on a `CompressedPool` hit.
- **Fix**: Verify `FLAG_LOCAL_DECODE (0x10)` is set on GPU2 `OCQ` `op=2` jobs (skips the `while(qload(d+56)!=0)` spin in `persistent.cl`) and that destination `physical.Controller` (`Source: false`) only writes `IDQ`.

### 6. Architecture Board Generator (`rsvg-convert`)
- **Symptom**: [generate_compfetch_sw_diagram.py](../../scripts/generate_compfetch_sw_diagram.py) fails on missing `rsvg-convert` or geometry assertions.
- **Fix**: Ensure `/opt/homebrew/bin/rsvg-convert` is installed (`librsvg`), and fix coordinates until all 4 checks pass (`0` icon overlaps, `0` arrow-through-icon collisions, `0` `ccw` arrow crossings, `0` label collisions).
