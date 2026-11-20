#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
if [[ "${1:-}" == "--docker" ]]; then
  docker run --rm --platform linux/amd64 -v "$PWD:/work" -w /work rocm/dev-ubuntu-20.04:3.8 \
    /opt/rocm/bin/clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 \
    -mllvm -amdgpu-sdwa-peephole=0 -o codecs.hsaco codecs.cl
else
  "${CLANG_OCL:-/opt/rocm/bin/clang-ocl}" -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 \
    -mllvm -amdgpu-sdwa-peephole=0 -o codecs.hsaco codecs.cl
fi
shasum -a 256 codecs.cl optimized.clh gdeflate.clh codecs.hsaco > codecs.sha256
