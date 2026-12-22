#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
mkdir -p "$ROOT_DIR/results"

iverilog -Wall -g2001 -o "$ROOT_DIR/results/tb_sdma_filter.vvp" \
    "$ROOT_DIR/rtl/sdma_congestion_gate.v" \
    "$ROOT_DIR/rtl/sdma_fp_shuffle.v" \
    "$ROOT_DIR/rtl/sdma_zero_mask.v" \
    "$ROOT_DIR/rtl/sdma_bdi_enc.v" \
    "$ROOT_DIR/rtl/sdma_flit_gate.v" \
    "$ROOT_DIR/rtl/sdma_filter_top.v" \
    "$ROOT_DIR/rtl/sdma_decoder_top.v" \
    "$ROOT_DIR/tb/tb_sdma_filter.v"

vvp "$ROOT_DIR/results/tb_sdma_filter.vvp" | tee "$ROOT_DIR/results/sim.log"
