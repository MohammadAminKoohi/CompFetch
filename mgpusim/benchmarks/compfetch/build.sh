#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
# ROCm 3.8 clang-ocl emits the legacy HSA code object ABI understood by v3.
# Build in place using a local ROCm installation, or an existing Docker image.
if [[ "${1:-}" == "--docker" ]]; then
    docker run --rm --platform linux/amd64 \
        -v "$PWD:/work" -w /work rocm/dev-ubuntu-20.04:3.8 \
        /opt/rocm/bin/clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops \
        -mno-code-object-v3 -mllvm -amdgpu-sdwa-peephole=0 -Ikernels -o kernels.hsaco kernels/codecs.cl
else
    "${CLANG_OCL:-/opt/rocm/bin/clang-ocl}" -mcpu=gfx803 -O2 -fno-unroll-loops \
        -mno-code-object-v3 -mllvm -amdgpu-sdwa-peephole=0 -Ikernels -o kernels.hsaco kernels/codecs.cl
fi
