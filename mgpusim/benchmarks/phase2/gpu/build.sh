#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
module_root="$(cd ../../.. && pwd)"
# ROCm 3.8 SI Fold Operands corrupts immediate target flags in this kernel.
# Keep the O2 IR pipeline and stop optional machine optimizations before that pass.
docker run --rm --platform linux/amd64 -v "$module_root:/work" -w /work/benchmarks/phase2/gpu rocm/dev-ubuntu-20.04:3.8 \
 /opt/rocm/bin/clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 \
 -mllvm -amdgpu-sdwa-peephole=0 -mllvm -opt-bisect-limit=1619 -o scenarios.hsaco scenarios.cl > build.log 2>&1
if grep -q 'BISECT: running pass .*SI Fold Operands' build.log || ! grep -q 'BISECT: NOT running pass (1620) SI Fold Operands on function (paged_consumer)' build.log; then
 echo 'Compiler pass numbering changed: revalidate the Fold Operands workaround.' >&2
 exit 1
fi
shasum -a 256 scenarios.cl scenarios.hsaco > scenarios.sha256
