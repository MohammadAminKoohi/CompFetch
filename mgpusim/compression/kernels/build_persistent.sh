#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
python3 build_persistent.py
docker run --rm --platform linux/amd64 -v "$PWD:/work" -w /work rocm/dev-ubuntu-20.04:3.8 \
 /opt/rocm/bin/clang-ocl -mcpu=gfx803 -O2 -fno-unroll-loops -mno-code-object-v3 \
 -mllvm -amdgpu-sdwa-peephole=0 -o persistent.hsaco persistent.cl
shasum -a 256 persistent.cl persistent_crc.clh persistent_lib.clh persistent_crc.bin persistent.hsaco codecs.cl optimized.clh gdeflate.clh > persistent.sha256
