---
name: build-gfx803-kernels
description: >-
  Use this skill when editing OpenCL kernels (.cl or .clh) or rebuilding
  persistent.hsaco and scenarios.hsaco for gfx803 GCN3 in MultiGpu-Simulator,
  including recovering from ROCm 3.8 SI Fold Operands pass-numbering shifts.
---

# Build `gfx803` OpenCL Kernels

Rebuilds Track B (`CompFetch-SW`) compiled GCN3 code objects using the pinned Docker toolchain (`rocm/dev-ubuntu-20.04:3.8`). Reference: [TRACK_B_ABI_AND_KERNELS.md](../../../docs/agent/TRACK_B_ABI_AND_KERNELS.md).

## Prerequisites

1. Ensure Docker Desktop is running:
   ```sh
   docker info >/dev/null 2>&1 || open -a Docker
   ```
2. Before modifying `scenarios.cl`, check the compiler constraints:
   - Keep `0` private-memory spills.
   - Avoid multiplying runtime integers by `24` or `2112` (emits unsupported VOP3a opcode `264`, `v_mul_u32_u24_e64`). Use `mul24_u32` and `mul_stride` bitshift helpers.

## Build Steps

1. **Rebuild codec worker (`persistent.hsaco` + `persistent.sha256`)** after editing `mgpusim/compression/kernels/*.{cl,clh}`:
   ```sh
   bash mgpusim/compression/kernels/build_persistent.sh
   ```
   This runs [build_persistent.py](../../../mgpusim/compression/kernels/build_persistent.py), compiles via `clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 -mllvm -amdgpu-sdwa-peephole=0`, and updates `persistent.sha256`.

2. **Rebuild paging/retention consumer (`scenarios.hsaco` + `scenarios.sha256`)** after editing `mgpusim/benchmarks/phase2/gpu/scenarios.cl`:
   ```sh
   bash mgpusim/benchmarks/phase2/gpu/build.sh
   ```
   [build.sh](../../../mgpusim/benchmarks/phase2/gpu/build.sh) pins `-mllvm -opt-bisect-limit=1619` right before pass `1620` (`SI Fold Operands on function (paged_consumer)`).

## Recovering from `Compiler pass numbering changed`

If `build.sh` fails because edits to `scenarios.cl` shifted pass `1620`:

1. Run inside `rocm/dev-ubuntu-20.04:3.8` with `-opt-bisect-limit=-1` to print pass indices:
   ```sh
   docker run --rm --platform linux/amd64 \
     -v "$PWD/mgpusim:/work" -w /work/benchmarks/phase2/gpu \
     rocm/dev-ubuntu-20.04:3.8 \
     /opt/rocm/bin/clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 \
     -mllvm -amdgpu-sdwa-peephole=0 -mllvm -opt-bisect-limit=-1 \
     -o /tmp/scenarios_probe.hsaco scenarios.cl 2>&1 | grep 'SI Fold Operands on function (paged_consumer)'
   ```
2. Note the new pass number `N`, update `build.sh` to `-opt-bisect-limit=$((N-1))` and `pass (N) SI Fold Operands on function (paged_consumer)`, then re-run `bash mgpusim/benchmarks/phase2/gpu/build.sh`.

## Post-Build Verification

1. Confirm updated SHA-256 manifests (`persistent.sha256` / `scenarios.sha256`).
2. Run fast Go verification:
   ```sh
   go -C mgpusim test ./compression -run TestPersistentFastCodecsOnGFX803 -count=1
   go -C mgpusim test ./benchmarks/phase2 -run 'TestScenarioKernelsAndFIFOOracle|TestScenarioLargeAddressTableBounds' -count=1
   ```
