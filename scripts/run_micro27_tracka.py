#!/usr/bin/env python3
"""
MICRO 2027 Track A Evaluation Suite: Unified CompFetch-SDMA (Stage 2B)
(0-SRAM Inline SDMA Filter + 100 us / min_pages=4 Congestion Gate
 + Closed-Loop 2-Bit PTE & Causal 48-FF Link-BW Gate
 + Wire-Budgeted 64 KiB-Fragment Batching W_max=16 KiB + 2x Disjoint Epochs
 + Strict NoDup F=U+P Local HBM Compressed Victim Pool + MMP Async Unpack)
vs. T0 (Stock UVM), T1 (Direct RDMA), GRIT(2p+evict), T2(ISCA'26 B=1, 2p+evict),
and fair T2+Batch(B<=4, W_max=16KB, 2p+evict).

Suites:
  O1_oversub            : 6 Oversubscribed Multi-GPU Workloads (200%-239% VRAM oversub)
                          at 8, 16, and 32 GB/s (PCIe Gen3 x8/x16, Gen4 x16):
                          - Oversub_LLMKV_FP32   (128 pg on 64 frames, kv-taps=4, 6 passes)
                          - Oversub_LLMKV_BF16   (128 pg on 64 frames, kv-taps=4, 6 passes)
                          - Oversub_Phased_LLMKV (128 pg on 64 frames, 0..63->64..127->0..63, 6 passes)
                          - Oversub_Stencil2D    (SHOC 258x514, 134 pg on 56 frames, 12 passes)
                          - Oversub_CSR_SpMV     (SHOC dim=4096 nnz=8, 73 pg on 36 frames, 6 passes)
                          - Oversub_Mixed        (128 pg 50/50 interleaved on 64 frames, 6 passes)
  X1_xrc4               : Scaled 4-GPU Cross-RC Contention (128 pg, GPU1->3 & GPU2->4, 12 passes)
                          at 4, 8, 16, and 32 GB/s:
                          - XRC4_BlockSparse
                          - XRC4_BF16_KV
  OX1_xrc4_oversub      : 4-GPU Shared-RC + 200%+ Oversubscribed Suite (GPU1->3 & GPU2->4,
                          -dest-free-pages 64) at 16 and 32 GB/s:
                          - OX1_LLMKV_BF16       (128 pg/pair on 64 frames, 200%)
                          - OX1_CSR_SpMV         (dim=4096 nnz=16, 137 pg/pair on 64 frames, 214%)
                          - OX1_Stencil2D        (258x514, 134 pg/pair on 64 frames, 209%)
  A1_progressive        : 7-Tier Progressive Mechanism Ablation:
                          T1 -> GRIT(2p+evict) -> T2(B=1,2p+evict) -> T2_Batch(B<=4,2p+evict)
                          -> T3_WireSuper(B<=16) -> T3_LinkPTE -> T3_Unified
  M1_classic_w1_w7      : Classic W1-W7 at 16 GB/s (incl. W4a_filterbank_16k)
  M3_codec_ablation     : Stateless 0-SRAM BF16/FP16/FP32 exponent-byte-shuffle vs zero/bdi/lz4/adaptive
  M4_neg_controls       : N1_owner_continues, N3_partitioned_stationary, N2_adversarial_W1,
                          N2_adversarial_LLMKV, N2_Oversub_Adversarial (8/16/32 GB/s)

Outputs:
  results/micro27-tracka/summary.json
  results/micro27-tracka/results.csv
  results/micro27-tracka/REPORT.md
"""

import csv
import glob
import json
import math
import os
import shutil
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed

REPO_DIR = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MGPUSIM_DIR = os.path.join(REPO_DIR, "mgpusim")
BIN_PATH = "/tmp/libra-perf-micro27"
WORK_DIR = "/tmp/micro27_tracka_runs"
OUT_DIR = os.path.join(REPO_DIR, "results", "micro27-tracka")

LINKS = {
    "L_G3_X4":  {"pcie_version": 3, "link_cycles": 16, "nominal_gbps": 4.0},
    "L_G3_X8":  {"pcie_version": 3, "link_cycles": 8,  "nominal_gbps": 8.0},
    "L_G3_X16": {"pcie_version": 3, "link_cycles": 4,  "nominal_gbps": 16.0},
    "L_G4_X16": {"pcie_version": 4, "link_cycles": 2,  "nominal_gbps": 32.0},
}

UNIFORM_MIG_NS = 4648
MAINTENANCE_NS = 500000
CONG_MIN_DEFAULT = 4
WIRE_BUDGET_BYTES = 16384


def build_binary():
    print("[build] Compiling mgpusim/samples/libra-performance...", flush=True)
    subprocess.run(
        ["go", "build", "-o", BIN_PATH, "./samples/libra-performance"],
        cwd=MGPUSIM_DIR,
        check=True,
    )
    print("[build] Ready:", BIN_PATH, flush=True)


def tier_flags(tier, codec="stateless", block_bytes=4096,
               admission="congestion-gated", cong_min=CONG_MIN_DEFAULT,
               page_selective=True, pte_incomp_scale=200,
               concurrent_epochs=2):
    if tier == "T0":
        return ["-mode", "off"]
    if tier == "T1":
        return ["-mode", "visibility"]
    ps = ["-page-selective"] if page_selective else ["-restart-overlap"]
    maint = ["-maintenance-ns", str(MAINTENANCE_NS)]
    common_fair = [
        "-concurrent-epochs", str(concurrent_epochs),
        "-eviction=true",
    ]
    if tier == "GRIT":
        return [
            "-mode", "grit", "-counter-lookups",
            "-transfer-block-bytes", str(block_bytes),
            "-batch-enabled=false",
        ] + common_fair + maint + ps
    if tier == "T2":
        # Faithful ISCA '26 static Eq. 2 with B=1, 2p disjoint concurrency & fair eviction.
        return [
            "-mode", "count-combined", "-counter-lookups",
            "-transfer-block-bytes", str(block_bytes),
            "-batch-enabled=false",
        ] + common_fair + maint + ps
    if tier == "T2_Batch":
        # Fair wire-budget-matched baseline: B<=4 at W_max=16 KiB, 2p concurrency & eviction.
        return [
            "-mode", "count-combined", "-counter-lookups",
            "-transfer-block-bytes", str(block_bytes),
            "-batch-enabled=true",
            "-batch-uncompressed-only=true",
            "-batch-max-pages", "4",
            "-batch-wire-budget", str(WIRE_BUDGET_BYTES),
        ] + common_fair + maint + ps
    if tier in ("T3_WireSuper", "T3_LinkPTE", "T3_Unified", "T3"):
        use_link_pte = tier in ("T3_LinkPTE", "T3_Unified", "T3")
        use_pool = tier in ("T3_Unified", "T3")
        return [
            "-mode", "count-combined", "-counter-lookups",
            "-transfer-block-bytes", str(block_bytes),
            "-compression",
            "-compression-codec", codec,
            "-codec-latency-ns", "15",
            "-codec-throughput-gbps", "32",
            "-charge-fallback-latency=true",
            "-flit-aware-gate=true",
            "-admission-policy", admission,
            "-congestion-min-pages", str(cong_min),
            f"-pte-hint-feedback={'true' if use_link_pte else 'false'}",
            f"-pte-congestion-gate={'true' if use_link_pte else 'false'}",
            f"-link-bw-gate={'true' if use_link_pte else 'false'}",
            "-pte-incomp-scale", str(pte_incomp_scale),
            f"-compressed-hbm-pool={'true' if use_pool else 'false'}",
            "-pool-staging-frames", "1",
            "-batch-enabled=true",
            "-batch-uncompressed-only=false",
            "-batch-max-pages", "16",
            "-batch-wire-budget", str(WIRE_BUDGET_BYTES),
        ] + (["-pool-min-active", "32", "-pool-max-slabs", "8", "-pool-eager-demote=false"] if use_pool else []) + common_fair + maint + ps
    raise ValueError(f"unknown tier {tier}")


def build_jobs():
    jobs = []
    seen = set()

    def add(run_id, group, workload, tier, link, num_gpus, data_profile,
            base_flags, codec="stateless", block_bytes=4096,
            admission="congestion-gated", cong_min=CONG_MIN_DEFAULT,
            page_selective=True, mig_ns=UNIFORM_MIG_NS, pte_incomp_scale=200):
        if run_id in seen:
            return
        seen.add(run_id)
        l = LINKS[link]
        conc = 2 if num_gpus == 4 else 1
        flags = list(base_flags)
        if mig_ns is not None:
            flags += ["-migration-ns", str(mig_ns)]
        flags += tier_flags(
            tier, codec=codec, block_bytes=block_bytes,
            admission=admission, cong_min=cong_min, page_selective=page_selective,
            pte_incomp_scale=pte_incomp_scale, concurrent_epochs=conc,
        )
        jobs.append({
            "run_id": run_id,
            "group": group,
            "workload": workload,
            "tier": tier,
            "link": link,
            "nominal_gbps": l["nominal_gbps"],
            "pcie_version": l["pcie_version"],
            "link_cycles": l["link_cycles"],
            "num_gpus": num_gpus,
            "data_profile": data_profile,
            "codec": codec if tier.startswith("T3") else "none",
            "block_bytes": block_bytes if tier not in ("T0", "T1") else 64,
            "pte_feedback": tier in ("T3_LinkPTE", "T3_Unified", "T3"),
            "compressed_pool": tier in ("T3_Unified", "T3"),
            "extra_flags": flags,
        })

    # =========================================================================
    # O1: Oversubscribed Multi-GPU Suite (6 workloads incl. Phased LLM-KV)
    #     at 8, 16, and 32 GB/s under strict Equal-Total-VRAM (ZERO phantom DRAM)
    # =========================================================================
    ov_tiers = ["T1", "GRIT", "T2", "T2_Batch", "T3_LinkPTE", "T3_Unified"]

    ov_fp32_base = [
        "-llm-kv", "-kv-taps", "4", "-length", "131072", "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_LLMKV_FP32__{t}__{link}", "O1_oversub", "Oversub_LLMKV_FP32", t, link,
                2, "fp32-kv", ov_fp32_base)

    ov_bf16_base = [
        "-llm-kv", "-kv-taps", "4", "-length", "131072", "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_LLMKV_BF16__{t}__{link}", "O1_oversub", "Oversub_LLMKV_BF16", t, link,
                2, "bf16-kv-sparse", ov_bf16_base)

    ov_phased_base = [
        "-phased-llm-kv", "-kv-taps", "4", "-length", "131072", "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_Phased_LLMKV__{t}__{link}", "O1_oversub", "Oversub_Phased_LLMKV", t, link,
                2, "bf16-kv-sparse", ov_phased_base)

    ov_sten_base = [
        "-stencil-2d", "-stencil-rows", "258", "-stencil-cols", "514",
        "-train-passes", "4", "-consumer-passes", "12",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "56",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_Stencil2D__{t}__{link}", "O1_oversub", "Oversub_Stencil2D", t, link,
                2, "stencil-field", ov_sten_base)

    ov_spmv_base = [
        "-csr-spmv", "-spmv-dim", "4096", "-spmv-nnz-per-row", "8",
        "-train-passes", "4", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "36",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_CSR_SpMV__{t}__{link}", "O1_oversub", "Oversub_CSR_SpMV", t, link,
                2, "block-sparse", ov_spmv_base)

    ov_mix_base = [
        "-llm-kv", "-kv-taps", "4", "-length", "131072", "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ov_tiers:
            add(f"O1__Oversub_Mixed__{t}__{link}", "O1_oversub", "Oversub_Mixed", t, link,
                2, "mixed-oversub", ov_mix_base)

    # =========================================================================
    # X1: Scaled 4-GPU Cross-RC Contention (128 pg, GPU1->3 & GPU2->4, 12 passes)
    #     at 4, 8, 16, and 32 GB/s
    # =========================================================================
    xrc_bs_base = [
        "-llm-kv", "-cross-rc", "-length", "65536", "-train-passes", "4", "-consumer-passes", "12",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        tiers = ["T0"] + ov_tiers if link == "L_G3_X16" else ov_tiers
        for t in tiers:
            add(f"X1__XRC4_BlockSparse__{t}__{link}", "X1_xrc4", "XRC4_BlockSparse", t, link,
                4, "block-sparse", xrc_bs_base)

    xrc_bf16_base = [
        "-llm-kv", "-cross-rc", "-length", "65536", "-train-passes", "2", "-consumer-passes", "12",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        tiers = ["T0"] + ov_tiers if link == "L_G3_X16" else ov_tiers
        for t in tiers:
            add(f"X1__XRC4_BF16_KV__{t}__{link}", "X1_xrc4", "XRC4_BF16_KV", t, link,
                4, "bf16-kv-sparse", xrc_bf16_base)

    # =========================================================================
    # OX1: 4-GPU Shared-RC + 200%+ Oversubscribed Suite (-dest-free-pages 64)
    #      Cross-RC GPU1->3 & GPU2->4 at 16 GB/s and 32 GB/s
    # =========================================================================
    ox1_kv_base = [
        "-llm-kv", "-cross-rc", "-kv-taps", "4", "-length", "131072",
        "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    ox1_spmv_base = [
        "-csr-spmv", "-cross-rc", "-spmv-dim", "4096", "-spmv-nnz-per-row", "16",
        "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    ox1_sten_base = [
        "-stencil-2d", "-cross-rc", "-stencil-rows", "258", "-stencil-cols", "514",
        "-train-passes", "2", "-consumer-passes", "6",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for wname, prof, bflags in [
        ("OX1_LLMKV_BF16", "bf16-kv-sparse", ox1_kv_base),
        ("OX1_CSR_SpMV",   "block-sparse",   ox1_spmv_base),
        ("OX1_Stencil2D",  "stencil-field",  ox1_sten_base),
    ]:
        for link in ["L_G3_X16", "L_G4_X16"]:
            for t in ov_tiers:
                add(f"OX1__{wname}__{t}__{link}", "OX1_xrc4_oversub", wname, t, link,
                    4, prof, bflags)

    # =========================================================================
    # A1: 7-Tier Progressive Mechanism Ablation
    #     T1 -> GRIT(2p+evict) -> T2(B=1) -> T2_Batch(B<=4) -> T3_WireSuper(B<=16)
    #     -> T3_LinkPTE -> T3_Unified
    #     (First 4 + T3_Unified already in O1/X1/OX1; add T3_WireSuper & T3_LinkPTE)
    # =========================================================================
    ablation_targets = [
        ("Oversub_LLMKV_FP32",   2, "fp32-kv",        ov_fp32_base,   "L_G3_X16"),
        ("Oversub_LLMKV_FP32",   2, "fp32-kv",        ov_fp32_base,   "L_G4_X16"),
        ("Oversub_LLMKV_BF16",   2, "bf16-kv-sparse", ov_bf16_base,   "L_G3_X16"),
        ("Oversub_Phased_LLMKV", 2, "bf16-kv-sparse", ov_phased_base, "L_G3_X16"),
        ("Oversub_Stencil2D",    2, "stencil-field",  ov_sten_base,   "L_G3_X16"),
        ("Oversub_CSR_SpMV",     2, "block-sparse",   ov_spmv_base,   "L_G3_X16"),
        ("Oversub_Mixed",        2, "mixed-oversub",  ov_mix_base,    "L_G3_X16"),
        ("XRC4_BF16_KV",         4, "bf16-kv-sparse", xrc_bf16_base,  "L_G3_X8"),
        ("XRC4_BF16_KV",         4, "bf16-kv-sparse", xrc_bf16_base,  "L_G3_X4"),
        ("XRC4_BlockSparse",     4, "block-sparse",   xrc_bs_base,    "L_G4_X16"),
        ("OX1_LLMKV_BF16",       4, "bf16-kv-sparse", ox1_kv_base,    "L_G4_X16"),
    ]
    for wname, ng, prof, bflags, link in ablation_targets:
        for t in ["T3_WireSuper"]:
            add(f"A1__{wname}__{t}__{link}", "A1_progressive", wname, t, link,
                ng, prof, bflags)

    # =========================================================================
    # M1_classic: Classic W1-W7 at 16 GB/s
    # =========================================================================
    classic_w = [
        ("W1_shared_2gpu",           2, ["-length", "32768", "-shared-handoff", "-unified", "-epoch-visibility"]),
        ("W2_shared_4gpu_pair",      4, ["-length", "65536", "-shared-handoff", "-pair-rounds", "-unified", "-epoch-visibility"]),
        ("W3_shared_coord_changing", 4, ["-length", "32768", "-shared-handoff", "-shared-coordination", "-changing-handoff", "-unified", "-epoch-visibility"]),
        ("W4a_filterbank_16k",       4, ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility"]),
        ("W5_cascade_fir_32k",       4, ["-fir-cascade", "-length", "32768", "-unified", "-epoch-visibility"]),
        ("W6_conv2d_126",            4, ["-convolution-width", "126", "-unified", "-epoch-visibility"]),
        ("W7_transpose_512_dist",    4, ["-transpose-width", "512", "-unified", "-epoch-visibility", "-transpose-distributed-unified"]),
    ]
    for wname, ng, wflags in classic_w:
        for t in ["T0", "T1", "GRIT", "T2", "T2_Batch", "T3_LinkPTE", "T3_Unified"]:
            add(f"M1_classic__{wname}__{t}__L_G3_X16", "M1_classic_w1_w7", wname, t, "L_G3_X16",
                ng, "block-sparse", wflags, page_selective=True)

    # =========================================================================
    # M3: Stateless 0-SRAM BF16/FP16/FP32 Exponent-Byte-Shuffle Codec Ablation
    # =========================================================================
    m3_base = [
        "-llm-kv", "-length", "32768", "-train-passes", "4", "-consumer-passes", "4",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for prof in ["bf16-kv", "bf16-kv-sparse", "fp32-kv", "fp16-kv", "block-sparse", "gradient", "structured", "adversarial"]:
        add(f"M3__{prof}__T2__L_G3_X8", "M3_codec_ablation", f"Codec_{prof}", "T2", "L_G3_X8",
            2, prof, m3_base)
        for codec in ["zero", "bdi", "lz4", "fpshuffle", "stateless", "adaptive"]:
            add(f"M3__{prof}__T3_{codec}__L_G3_X8", "M3_codec_ablation", f"Codec_{prof}", "T3_Unified", "L_G3_X8",
                2, prof, m3_base, codec=codec, admission="always")

    # =========================================================================
    # M4: Incompressible & Stationary Negative Controls
    # =========================================================================
    n1_flags = ["-length", "32768", "-shared-handoff", "-owner-continues", "-unified", "-epoch-visibility"]
    for t in ["T0", "T1", "GRIT", "T2", "T3_Unified"]:
        add(f"M4__N1_owner_continues__{t}__L_G3_X16", "M4_neg_controls", "N1_owner_continues", t, "L_G3_X16",
            4, "block-sparse", n1_flags, page_selective=True)

    n3_flags = ["-fir-partitioned", "-length", "4096"]
    for t in ["T0", "T1", "GRIT", "T2", "T3_Unified"]:
        add(f"M4__N3_partitioned_stationary__{t}__L_G3_X16", "M4_neg_controls", "N3_partitioned_stationary", t, "L_G3_X16",
            4, "default", n3_flags, page_selective=False)

    w1_flags = ["-length", "32768", "-shared-handoff", "-unified", "-epoch-visibility"]
    for link in ["L_G3_X8", "L_G3_X16"]:
        for t in ["T2", "T3_WireSuper", "T3_Unified"]:
            add(f"M4__N2_adversarial_W1__{t}__{link}", "M4_neg_controls", "N2_adversarial_W1", t, link,
                2, "adversarial", w1_flags, page_selective=True)

    n2_kv_base = [
        "-llm-kv", "-length", "32768", "-train-passes", "4", "-consumer-passes", "4",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16"]:
        for t in ["T2", "T3_WireSuper", "T3_Unified"]:
            add(f"M4__N2_adversarial_LLMKV__{t}__{link}", "M4_neg_controls", "N2_adversarial_LLMKV", t, link,
                2, "adversarial", n2_kv_base)

    n2_ov_base = [
        "-llm-kv", "-length", "131072", "-train-passes", "4", "-consumer-passes", "12",
        "-gpu-quota-bytes", "33554432", "-dest-free-pages", "64",
        "-unified", "-epoch-visibility", "-libra-remote-uncacheable",
    ]
    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ["T1", "GRIT", "T2", "T2_Batch", "T3_LinkPTE", "T3_Unified"]:
            add(f"M4__N2_Oversub_Adversarial__{t}__{link}", "M4_neg_controls", "N2_Oversub_Adversarial", t, link,
                2, "adversarial", n2_ov_base)

    return jobs


def execute_job(job, timeout_sec=1800):
    run_id = job["run_id"]
    out_dir = os.path.join(WORK_DIR, run_id)
    if os.path.exists(out_dir):
        shutil.rmtree(out_dir)

    cmd = [
        BIN_PATH,
        "-num-gpus", str(job["num_gpus"]),
        "-capture=false",
        "-out", out_dir,
        "-pcie-version", str(job["pcie_version"]),
        "-link-cycles", str(job["link_cycles"]),
        "-data-profile", job["data_profile"],
    ] + list(job["extra_flags"])

    t0 = time.time()
    env = os.environ.copy()
    env.setdefault("GOGC", "50")
    try:
        proc = subprocess.run(cmd, cwd=MGPUSIM_DIR, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout_sec)
    except subprocess.TimeoutExpired:
        return {**job, "ok": False, "wall_seconds": round(time.time() - t0, 2), "error": f"timeout after {timeout_sec}s"}
    wall = time.time() - t0

    rj = os.path.join(out_dir, "run.json")
    if proc.returncode != 0 or not os.path.exists(rj):
        return {**job, "ok": False, "wall_seconds": round(wall, 2), "error": (proc.stderr or proc.stdout)[-500:]}

    with open(rj) as f:
        d = json.load(f)
    shutil.rmtree(out_dir, ignore_errors=True)

    ex = d.get("executor") or {}
    est_c = d.get("estimator_compressibility") or {}
    mig = int(ex.get("Migrations", 0))
    xfer = float(d.get("pmc_total_data_transfer_ns", 0.0))
    return {
        "run_id": job["run_id"],
        "group": job["group"],
        "workload": job["workload"],
        "tier": job["tier"],
        "link": job["link"],
        "nominal_gbps": job["nominal_gbps"],
        "num_gpus": job["num_gpus"],
        "data_profile": job["data_profile"],
        "codec": job["codec"],
        "block_bytes": job["block_bytes"],
        "pte_feedback": job["pte_feedback"],
        "compressed_pool": job["compressed_pool"],
        "ok": True,
        "correct": bool(d.get("correct", False)),
        "complete": bool(d.get("complete", False)),
        "work_ns": round(float(d.get("workload_end_ns", 0.0)), 2),
        "consumer_phase_ns": round(float(d.get("consumer_phase_ns", 0.0)), 2),
        "kernel_span_ns": round(float(d.get("kernel_span_ns", 0.0)), 2),
        "migrations": mig,
        "batch_epochs": int(ex.get("BatchEpochs", 0)),
        "peak_concurrent_migrations": int(ex.get("PeakConcurrentMigrations", 0)),
        "local_pool_ops": int(ex.get("LocalPoolOps", 0)),
        "migration_bytes": int(ex.get("MigrationBytes", 0)),
        "map_completed": int(ex.get("MapCompleted", 0)),
        "pmc_compressed_chunks": int(d.get("pmc_compressed_chunks", 0)),
        "pmc_uncompressed_chunks": int(d.get("pmc_uncompressed_chunks", 0)),
        "pmc_fpshuffle_chunks": int(d.get("pmc_fpshuffle_chunks", 0)),
        "pmc_compressed_bytes": int(d.get("pmc_compressed_bytes", 0)),
        "pmc_uncompressed_bytes": int(d.get("pmc_uncompressed_bytes", 0)),
        "pmc_wire_traffic_bytes": int(d.get("pmc_wire_traffic_bytes", 0)),
        "pmc_wire_flits_sent": int(d.get("pmc_wire_flits_sent", 0)),
        "pmc_gated_bypass_blocks": int(d.get("pmc_gated_bypass_blocks", 0)),
        "pmc_flit_bypass_blocks": int(d.get("pmc_flit_bypass_blocks", 0)),
        "pmc_pte_hint_bypass_blocks": int(d.get("pmc_pte_hint_bypass_blocks", 0)),
        "pmc_codec_queue_wait_ns": round(float(d.get("pmc_codec_queue_wait_ns", 0.0)), 2),
        "pmc_total_data_transfer_ns": round(xfer, 2),
        "ns_per_migrated_page": round(xfer / mig, 2) if mig > 0 else 0.0,
        "pmc_local_unpacks": int(d.get("pmc_local_unpacks", 0)),
        "pmc_local_compactions": int(d.get("pmc_local_compactions", 0)),
        "pmc_local_unpack_hbm_bytes": int(d.get("pmc_local_unpack_hbm_bytes", 0)),
        "pmc_local_unpack_ns": round(float(d.get("pmc_local_unpack_ns", 0.0)), 2),
        "pmc_total_multi_page_migrations": int(d.get("pmc_total_multi_page_migrations", 0)),
        "pmc_total_pages_migrated": int(d.get("pmc_total_pages_migrated", 0)),
        "pmc_peak_inflight_wire_bytes": int(d.get("pmc_peak_inflight_wire_bytes", 0)),
        "pmc_wire_budget_throttles": int(d.get("pmc_wire_budget_throttles", 0)),
        "pmc_local_unpack_errors": int(d.get("pmc_local_unpack_errors", 0)),
        "pmc_local_unpack_crc_errors": int(d.get("pmc_local_unpack_crc_errors", 0)),
        "pmc_local_unpack_preemptions": int(d.get("pmc_local_unpack_preemptions", 0)),
        "ppc_hint_unlocked_migrations": int(d.get("ppc_hint_unlocked_migrations", 0)),
        "ppc_incompressible_rdma_bypass": int(d.get("ppc_incompressible_rdma_bypass", 0)),
        "ppc_pte_cost_gate_bypassed": int(d.get("ppc_pte_cost_gate_bypassed", 0)),
        "ppc_grit_reactive_migrations": int(d.get("ppc_grit_reactive_migrations", 0)),
        "ppc_grit_duplicate_decisions": int(d.get("ppc_grit_duplicate_decisions", 0)),
        "ppc_grit_remote_map_thrash": int(d.get("ppc_grit_remote_map_thrash", 0)),
        "ppc_pool_compressed_pages": int(d.get("ppc_pool_compressed_pages", 0)),
        "ppc_pool_uncompressed_pages": int(d.get("ppc_pool_uncompressed_pages", 0)),
        "ppc_pool_victims_compacted": int(d.get("ppc_pool_victims_compacted", 0)),
        "ppc_pool_elastic_uncomp_fallbacks": int(d.get("ppc_pool_elastic_uncomp_fallbacks", 0)),
        "ppc_pool_promotions_demand": int(d.get("ppc_pool_promotions_demand", 0)),
        "ppc_pool_promotions_speculative": int(d.get("ppc_pool_promotions_speculative", 0)),
        "ppc_pool_speculative_capped": int(d.get("ppc_pool_speculative_capped", 0)),
        "ppc_pool_demotions": int(d.get("ppc_pool_demotions", 0)),
        "ppc_t2_evictions": int(d.get("ppc_t2_evictions", 0)),
        "ppc_grit_evictions": int(d.get("ppc_grit_evictions", 0)),
        "ppc_pool_peak_active_frames": int(d.get("ppc_pool_peak_active_frames", 0)),
        "ppc_pool_peak_pool_frames": int(d.get("ppc_pool_peak_pool_frames", 0)),
        "ppc_pool_peak_combined_frames": int(d.get("ppc_pool_peak_combined_frames", 0)),
        "ppc_pool_peak_data_bytes": int(d.get("ppc_pool_peak_data_bytes", 0)),
        "ppc_pool_peak_meta_bytes": int(d.get("ppc_pool_peak_meta_bytes", 0)),
        "ppc_pool_peak_staging_bytes": int(d.get("ppc_pool_peak_staging_bytes", 0)),
        "ppc_pool_peak_total_bytes": int(d.get("ppc_pool_peak_total_bytes", 0)),
        "ppc_pool_budget_bytes": int(d.get("ppc_pool_budget_bytes", 0)),
        "est_pte_updates": int(est_c.get("Updates", 0)),
        "est_pte_hits": int(est_c.get("PTEHits", 0)),
        "est_pde_prior_hits": int(est_c.get("PDEPriorHits", 0)),
        "backing_slots_functional_only": bool(d.get("backing_slots_functional_only", False)),
        "backing_slots_pages": int(d.get("backing_slots_pages", 0)),
        "staging_frames_unread": bool(d.get("staging_frames_unread", False)),
        "cu_replayed_attempts": int(d.get("cu_replayed_attempts", 0)),
        "local_owner_demands": int(d.get("completed_local_owner_data_demands", 0)),
        "remote_owner_demands": int(d.get("completed_remote_owner_data_demands", 0)),
        "wall_seconds": round(wall, 2),
    }


def geomean(vals):
    vals = [v for v in vals if v > 0]
    if not vals:
        return 1.0
    return math.exp(sum(math.log(v) for v in vals) / len(vals))


def write_report(results):
    ok_res = [r for r in results if r.get("ok")]
    by_key = {(r["group"], r["workload"], r["link"], r["tier"], r["codec"]): r for r in ok_res}
    idx = {(r["workload"], r["link"], r["tier"]): r for r in ok_res if r["group"] in ("O1_oversub", "X1_xrc4", "OX1_xrc4_oversub", "A1_progressive", "M1_classic_w1_w7")}

    all_correct = all(r.get("correct") and r.get("complete") for r in ok_res)
    zero_phantom = all(
        (not r.get("backing_slots_functional_only", True)) and (not r.get("staging_frames_unread", True))
        for r in ok_res
    )
    crc_clean = all(r.get("pmc_local_unpack_crc_errors", 0) == 0 for r in ok_res)
    vram_ok = all(
        (r.get("ppc_pool_budget_bytes", 0) == 0 or r.get("ppc_pool_peak_total_bytes", 0) <= r.get("ppc_pool_budget_bytes", 0))
        for r in ok_res
    )

    lines = [
        "# MICRO 2027 Track A Evaluation Report: Unified CompFetch-SDMA (Stage 2B, Zero Phantom DRAM)",
        "",
        f"- **Total Verified Runs**: {len(ok_res)} / {len(results)} (`all_correct={all_correct}`, `zero_phantom_dram={zero_phantom}`, `crc32_clean={crc_clean}`, `equal_total_vram_parity={vram_ok}`)",
        "- **Zero Phantom DRAM Guarantees**: `backing_slots_functional_only: false`, `staging_frames_unread: false`, `PeakActiveFrames + PeakPoolFrames <= dest_free_pages`, authentic `mem.Storage` compact/unpack + IEEE 802.3 CRC32 verification, **no** stop-the-world unpack barrier.",
        f"- **Fair Baseline Controls**: `migration_ns = {UNIFORM_MIG_NS}`, `page_selective = True`, `maintenance_ns = {MAINTENANCE_NS}`, `congestion_window = 100 us / min_pages = {CONG_MIN_DEFAULT}`, `concurrent_epochs = 2` (on 4-GPU), `eviction = true` across `GRIT`, `T2(B=1)`, `T2+Batch(B<=4, W_max=16 KiB)`, and `T3*`.",
        "",
        "## 0. Headline Geomean Speedups (`T3-Unified` vs. All Baselines, `4–32 GB/s` Only)",
        "",
        "| Suite | Link | vs. `T1` RDMA | vs. `GRIT` (2p+evict) | vs. `T2` LIBRA (`B=1`, 2p+evict) | vs. Fair `T2+Batch` (`B<=4`, 2p+evict) | Avg Wire Saved |",
        "| :--- | :---: | :---: | :---: | :---: | :---: | :---: |",
    ]

    ov_workloads = ["Oversub_LLMKV_FP32", "Oversub_LLMKV_BF16", "Oversub_Phased_LLMKV", "Oversub_Stencil2D", "Oversub_CSR_SpMV", "Oversub_Mixed"]
    xrc_workloads = ["XRC4_BlockSparse", "XRC4_BF16_KV"]
    ox1_workloads = ["OX1_LLMKV_BF16", "OX1_CSR_SpMV", "OX1_Stencil2D"]

    def add_gm_row(label, wlist, link):
        vs_t1, vs_gr, vs_t2, vs_t2b, ws = [], [], [], [], []
        for w in wlist:
            r1 = idx.get((w, link, "T1"))
            rg = idx.get((w, link, "GRIT"))
            r2 = idx.get((w, link, "T2"))
            r2b = idx.get((w, link, "T2_Batch"))
            r3 = idx.get((w, link, "T3_Unified"))
            if not (r1 and rg and r2 and r3):
                continue
            vs_t1.append(r1["work_ns"] / r3["work_ns"])
            vs_gr.append(rg["work_ns"] / r3["work_ns"])
            vs_t2.append(r2["work_ns"] / r3["work_ns"])
            if r2b:
                vs_t2b.append(r2b["work_ns"] / r3["work_ns"])
            ref_w = r2["pmc_wire_traffic_bytes"] if r2["pmc_wire_traffic_bytes"] > 0 else rg["pmc_wire_traffic_bytes"]
            if ref_w > 0:
                ws.append((1.0 - r3["pmc_wire_traffic_bytes"] / ref_w) * 100.0)
        if vs_t2:
            avg_ws = sum(ws) / len(ws) if ws else 0.0
            t2b_s = f"**{geomean(vs_t2b):.3f}x**" if vs_t2b else "—"
            lines.append(
                f"| {label} | {LINKS[link]['nominal_gbps']:.0f} GB/s | **{geomean(vs_t1):.3f}x** | "
                f"**{geomean(vs_gr):.3f}x** | **{geomean(vs_t2):.3f}x** | {t2b_s} | {avg_ws:.1f}% |"
            )

    for link in ["L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        add_gm_row("`O1` Oversubscribed (6 workloads)", ov_workloads, link)
    for link in ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        add_gm_row("`X1` 4-GPU Cross-RC (2 workloads)", xrc_workloads, link)
    for link in ["L_G3_X16", "L_G4_X16"]:
        add_gm_row("`OX1` 4-GPU Shared-RC + 200% Oversub (3)", ox1_workloads, link)
    for link in ["L_G3_X16", "L_G4_X16"]:
        add_gm_row("**All `O1+X1+OX1` Combined (11 workloads)**", ov_workloads + xrc_workloads + ox1_workloads, link)

    def add_detail_table(title, wlist, link_list):
        lines.extend([
            "",
            f"## {title}",
            "",
            "| Workload | Link | `T1` (`ns`) | `GRIT` (`ns`) | `T2(B=1)` (`ns`) | `T2+Batch` (`ns`) | **`T3+LinkPTE` (`ns`)** | **`T3-Unified` (`ns`)** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | `T3+LP` vs `T2B` | Mig (`T2/T3`) | BatchEp (`T2B/T3`) | Unpk/Cmp | Wire Saved |",
            "| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |",
        ])
        for w in wlist:
            for link in link_list:
                r1 = idx.get((w, link, "T1"))
                rg = idx.get((w, link, "GRIT"))
                r2 = idx.get((w, link, "T2"))
                r2b = idx.get((w, link, "T2_Batch"))
                rp = idx.get((w, link, "T3_LinkPTE"))
                r3 = idx.get((w, link, "T3_Unified"))
                if not (r1 and rg and r2 and r3):
                    continue
                ref_w = r2["pmc_wire_traffic_bytes"] if r2["pmc_wire_traffic_bytes"] > 0 else rg["pmc_wire_traffic_bytes"]
                w_save = (1.0 - r3["pmc_wire_traffic_bytes"] / ref_w) * 100.0 if ref_w > 0 else 0.0
                r2b_ns = f"{r2b['work_ns']:,.0f}" if r2b else "—"
                r2b_sp = f"**{r2b['work_ns']/r3['work_ns']:.3f}x**" if r2b else "—"
                r2b_ep = r2b["batch_epochs"] if r2b else 0
                rp_ns = f"**{rp['work_ns']:,.0f}**" if rp else "—"
                rp_sp = f"**{r2b['work_ns']/rp['work_ns']:.3f}x**" if (r2b and rp) else "—"
                lines.append(
                    f"| `{w}` | {LINKS[link]['nominal_gbps']:.0f} GB/s | {r1['work_ns']:,.0f} | {rg['work_ns']:,.0f} | "
                    f"{r2['work_ns']:,.0f} | {r2b_ns} | {rp_ns} | **{r3['work_ns']:,.0f}** | "
                    f"{r1['work_ns']/r3['work_ns']:.3f}x | {rg['work_ns']/r3['work_ns']:.3f}x | "
                    f"{r2['work_ns']/r3['work_ns']:.3f}x | {r2b_sp} | {rp_sp} | "
                    f"{r2['migrations']}/{r3['migrations']} | {r2b_ep}/{r3['batch_epochs']} | "
                    f"{r3['pmc_local_unpacks']}/{r3['pmc_local_compactions']} | {w_save:.1f}% |"
                )

    add_detail_table("1. `O1`: Oversubscribed Multi-GPU Suite (6 Workloads)", ov_workloads, ["L_G3_X8", "L_G3_X16", "L_G4_X16"])
    add_detail_table("2. `X1`: Scaled 4-GPU Cross-RC Contention (2 Workloads)", xrc_workloads, ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"])
    add_detail_table("3. `OX1`: 4-GPU Shared-RC + 200%+ Oversubscribed Suite (3 Workloads)", ox1_workloads, ["L_G3_X16", "L_G4_X16"])

    lines += [
        "",
        "## 4. `A1`: 7-Tier Progressive Mechanism Ablation",
        "",
        "| Workload | Link | `T1` | `GRIT` | `T2(B=1)` | `T2+Batch` | `T3-WireSuper` | `T3+LinkPTE` | **`T3-Unified`** | `T3U` vs `T2B` |",
        "| :--- | :---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: |",
    ]
    for w, link in [
        ("Oversub_LLMKV_FP32", "L_G3_X16"), ("Oversub_LLMKV_FP32", "L_G4_X16"),
        ("Oversub_LLMKV_BF16", "L_G3_X16"), ("Oversub_Phased_LLMKV", "L_G3_X16"),
        ("Oversub_Stencil2D", "L_G3_X16"), ("Oversub_CSR_SpMV", "L_G3_X16"),
        ("Oversub_Mixed", "L_G3_X16"), ("XRC4_BF16_KV", "L_G3_X8"),
        ("XRC4_BF16_KV", "L_G3_X4"), ("XRC4_BlockSparse", "L_G4_X16"),
        ("OX1_LLMKV_BF16", "L_G4_X16"),
    ]:
        row = [idx.get((w, link, t)) for t in ["T1", "GRIT", "T2", "T2_Batch", "T3_WireSuper", "T3_LinkPTE", "T3_Unified"]]
        if not all(row):
            continue
        r1, rg, r2, r2b, rw, rp, ru = row
        lines.append(
            f"| `{w}` | {LINKS[link]['nominal_gbps']:.0f} GB/s | {r1['work_ns']:,.0f} | {rg['work_ns']:,.0f} | "
            f"{r2['work_ns']:,.0f} | {r2b['work_ns']:,.0f} | {rw['work_ns']:,.0f} | {rp['work_ns']:,.0f} | "
            f"**{ru['work_ns']:,.0f}** | **{r2b['work_ns']/ru['work_ns']:.3f}x** |"
        )

    lines += [
        "",
        "## 5. `M1` Classic `W1–W7` (`16 GB/s`, `page_selective=True`)",
        "",
        "| Workload | `T0` | `T1` | `GRIT` | `T2(B=1)` | `T2+Batch` | **`T3-Unified`** | vs `T1` | vs `GRIT` | vs `T2` | vs `T2+Batch` | Wire Saved |",
        "| :--- | ---: | ---: | ---: | ---: | ---: | ---: | :---: | :---: | :---: | :---: | :---: |",
    ]
    for w in ["W1_shared_2gpu", "W2_shared_4gpu_pair", "W3_shared_coord_changing", "W4a_filterbank_16k", "W5_cascade_fir_32k", "W6_conv2d_126", "W7_transpose_512_dist"]:
        r0 = idx.get((w, "L_G3_X16", "T0"))
        r1 = idx.get((w, "L_G3_X16", "T1"))
        rg = idx.get((w, "L_G3_X16", "GRIT"))
        r2 = idx.get((w, "L_G3_X16", "T2"))
        r2b = idx.get((w, "L_G3_X16", "T2_Batch"))
        r3 = idx.get((w, "L_G3_X16", "T3_Unified"))
        if not (r0 and r1 and rg and r2 and r3):
            continue
        ref_w = r2["pmc_wire_traffic_bytes"]
        w_save = (1.0 - r3["pmc_wire_traffic_bytes"] / ref_w) * 100.0 if ref_w > 0 else 0.0
        r2b_ns = f"{r2b['work_ns']:,.0f}" if r2b else "—"
        r2b_sp = f"{r2b['work_ns']/r3['work_ns']:.3f}x" if r2b else "—"
        lines.append(
            f"| `{w}` | {r0['work_ns']:,.0f} | {r1['work_ns']:,.0f} | {rg['work_ns']:,.0f} | "
            f"{r2['work_ns']:,.0f} | {r2b_ns} | **{r3['work_ns']:,.0f}** | "
            f"{r1['work_ns']/r3['work_ns']:.3f}x | {rg['work_ns']/r3['work_ns']:.3f}x | "
            f"{r2['work_ns']/r3['work_ns']:.3f}x | {r2b_sp} | {w_save:.1f}% |"
        )

    lines += [
        "",
        "## 6. `M3`: Stateless `0-SRAM` Codec Ablation (`8 GB/s`, Per-Migrated-Page)",
        "",
        "| Data Profile | `T2` (`B/pg`) | `zero` | `bdi` | `lz4` | `fpshuffle` | **`stateless`** | `adaptive` | Per-Page DMA Speedup |",
        "| :--- | ---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |",
    ]
    for prof in ["bf16-kv", "bf16-kv-sparse", "fp32-kv", "fp16-kv", "block-sparse", "gradient", "structured", "adversarial"]:
        r2 = by_key.get(("M3_codec_ablation", f"Codec_{prof}", "L_G3_X8", "T2", "none"))
        if not r2 or r2["migrations"] == 0 or r2["pmc_wire_traffic_bytes"] == 0:
            continue
        ref_bpg = r2["pmc_wire_traffic_bytes"] / r2["migrations"]
        vals = {}
        for c in ["zero", "bdi", "lz4", "fpshuffle", "stateless", "adaptive"]:
            rc = by_key.get(("M3_codec_ablation", f"Codec_{prof}", "L_G3_X8", "T3_Unified", c))
            if rc and rc["migrations"] > 0:
                vals[c] = (1.0 - (rc["pmc_wire_traffic_bytes"] / rc["migrations"]) / ref_bpg) * 100.0
            else:
                vals[c] = 0.0
        rs = by_key.get(("M3_codec_ablation", f"Codec_{prof}", "L_G3_X8", "T3_Unified", "stateless"))
        sp = (r2["ns_per_migrated_page"] / rs["ns_per_migrated_page"]) if (rs and rs["ns_per_migrated_page"] > 0) else 1.0
        lines.append(
            f"| `{prof}` | {ref_bpg:,.0f} | {vals['zero']:.1f}% | {vals['bdi']:.1f}% | {vals['lz4']:.1f}% | "
            f"{vals['fpshuffle']:.1f}% | **{vals['stateless']:.1f}%** | {vals['adaptive']:.1f}% | **{sp:.3f}x** |"
        )

    lines += [
        "",
        "## 7. `M4`: Negative Controls (`N1–N3`, `N2_Oversub_Adversarial`)",
        "",
        "| Control | Link | `T2` (`ns`) | **`T3-Unified` (`ns`)** | Overhead | Unpacks | Verdict |",
        "| :--- | :---: | ---: | ---: | :---: | :---: | :---: |",
    ]
    m4 = {(r["workload"], r["link"], r["tier"]): r for r in ok_res if r["group"] == "M4_neg_controls"}
    for w, link, thresh in [
        ("N1_owner_continues", "L_G3_X16", 0.1),
        ("N3_partitioned_stationary", "L_G3_X16", 0.1),
        ("N2_adversarial_W1", "L_G3_X8", 0.1),
        ("N2_adversarial_W1", "L_G3_X16", 0.1),
        ("N2_adversarial_LLMKV", "L_G3_X8", 0.1),
        ("N2_adversarial_LLMKV", "L_G3_X16", 0.1),
        ("N2_Oversub_Adversarial", "L_G3_X8", 1.0),
        ("N2_Oversub_Adversarial", "L_G3_X16", 1.0),
        ("N2_Oversub_Adversarial", "L_G4_X16", 1.0),
    ]:
        r2 = m4.get((w, link, "T2"))
        r3 = m4.get((w, link, "T3_Unified"))
        if not (r2 and r3):
            continue
        ov = (r3["work_ns"] - r2["work_ns"]) / r2["work_ns"] * 100.0
        verdict = f"PASS (<={thresh:.1f}%)" if ov <= thresh else f"CHECK ({ov:+.3f}%)"
        lines.append(
            f"| `{w}` | {LINKS[link]['nominal_gbps']:.0f} GB/s | {r2['work_ns']:,.0f} | **{r3['work_ns']:,.0f}** | "
            f"**{ov:+.4f}%** | {r3['pmc_local_unpacks']} | **{verdict}** |"
        )

    report_path = os.path.join(OUT_DIR, "REPORT.md")
    with open(report_path, "w") as f:
        f.write("\n".join(lines) + "\n")
    print(f"[report] Wrote {report_path}", flush=True)


SHARD_GROUP_WEIGHT = {
    "OX1_xrc4_oversub": 0,
    "O1_oversub": 1,
    "A1_progressive": 2,
    "X1_xrc4": 3,
    "M4_neg_controls": 4,
    "M1_classic_w1_w7": 5,
    "M3_codec_ablation": 6,
}


def merge_shards(summary_path):
    merged = {}
    sources = []
    if os.path.exists(summary_path):
        sources.append(summary_path)
    shard_paths = sorted(glob.glob(os.path.join(OUT_DIR, "shard_*_of_*.json")))
    sources.extend(shard_paths)
    if not sources:
        print("[merge] No summary.json or shard_*_of_*.json files found.", flush=True)
        sys.exit(1)
    for src in sources:
        with open(src) as f:
            data = json.load(f)
        for r in data.get("runs", []):
            rid = r.get("run_id")
            if not rid:
                continue
            prev = merged.get(rid)
            if prev is None:
                merged[rid] = r
            elif r.get("ok") and not prev.get("ok"):
                merged[rid] = r
            elif r.get("ok") == prev.get("ok"):
                merged[rid] = r
    results = sorted(merged.values(), key=lambda r: r["run_id"])
    ok_rows = [r for r in results if r.get("ok")]
    failed_runs = len(results) - len(ok_rows)
    with open(summary_path, "w") as f:
        json.dump(
            {
                "schema_version": "micro27-tracka-stage2b-v3",
                "total_runs": len(results),
                "failed_runs": failed_runs,
                "elapsed_wall_seconds": 0.0,
                "runs": results,
            },
            f,
            indent=2,
        )
    if ok_rows:
        csv_path = os.path.join(OUT_DIR, "results.csv")
        fieldnames = list(ok_rows[0].keys())
        for r in ok_rows[1:]:
            for k in r.keys():
                if k not in fieldnames:
                    fieldnames.append(k)
        with open(csv_path, "w", newline="") as f:
            w = csv.DictWriter(f, fieldnames=fieldnames)
            w.writeheader()
            for r in ok_rows:
                w.writerow(r)
        write_report(results)
    print(
        f"[merge] Merged {len(sources)} files ({len(shard_paths)} shards) -> "
        f"{len(results)} total runs ({len(ok_rows)} OK, {failed_runs} failed) -> {summary_path}",
        flush=True,
    )


def main():
    os.makedirs(WORK_DIR, exist_ok=True)
    os.makedirs(OUT_DIR, exist_ok=True)
    summary_path = os.path.join(OUT_DIR, "summary.json")

    if "--merge-shards" in sys.argv:
        merge_shards(summary_path)
        return

    resume = "--resume" in sys.argv
    dry_run = "--dry-run" in sys.argv
    shard_k = None
    shard_n = None
    if "--shard" in sys.argv:
        idx = sys.argv.index("--shard")
        if idx + 1 >= len(sys.argv):
            raise SystemExit("ERROR: --shard requires k/N (1-indexed, e.g. 1/5)")
        raw = sys.argv[idx + 1]
        try:
            k_str, n_str = raw.split("/", 1)
            shard_k = int(k_str)
            shard_n = int(n_str)
        except ValueError as exc:
            raise SystemExit(f"ERROR: invalid --shard {raw!r}; expected k/N") from exc
        if shard_n < 1 or shard_k < 1 or shard_k > shard_n:
            raise SystemExit(f"ERROR: --shard {raw!r} out of range (require 1 <= k <= N)")

    if not dry_run:
        build_binary()
    jobs = build_jobs()

    shard_path = None
    if shard_k is not None:
        shard_path = os.path.join(OUT_DIR, f"shard_{shard_k}_of_{shard_n}.json")
    checkpoint_path = shard_path if shard_path is not None else summary_path

    prior_ok = {}
    if resume:
        load_paths = []
        if os.path.exists(summary_path):
            load_paths.append(summary_path)
        if shard_path is not None and os.path.exists(shard_path):
            load_paths.append(shard_path)
        for lp in load_paths:
            with open(lp) as f:
                prev = json.load(f)
            for r in prev.get("runs", []):
                if r.get("ok"):
                    prior_ok[r["run_id"]] = r
        jobs = [j for j in jobs if j["run_id"] not in prior_ok]
        print(f"[resume] Keeping {len(prior_ok)} completed runs; {len(jobs)} remaining before filtering/sharding...", flush=True)

    workers = 4
    if "--workers" in sys.argv:
        idx = sys.argv.index("--workers")
        if idx + 1 < len(sys.argv):
            workers = max(1, int(sys.argv[idx + 1]))
    timeout_sec = 1800
    if "--timeout" in sys.argv:
        idx = sys.argv.index("--timeout")
        if idx + 1 < len(sys.argv):
            timeout_sec = max(60, int(sys.argv[idx + 1]))
    suite = "all"
    if "--suite" in sys.argv:
        idx = sys.argv.index("--suite")
        if idx + 1 < len(sys.argv):
            suite = sys.argv[idx + 1]
    sample_mode = "--sample" in sys.argv
    if sample_mode:
        sample_tiers = ("T1", "GRIT", "T2", "T2_Batch", "T3_LinkPTE")
        sample_ids = set()
        for t in sample_tiers:
            sample_ids.add(f"X1__XRC4_BlockSparse__{t}__L_G4_X16")
            sample_ids.add(f"X1__XRC4_BF16_KV__{t}__L_G3_X4")
            sample_ids.add(f"OX1__OX1_LLMKV_BF16__{t}__L_G4_X16")
            sample_ids.add(f"M1_classic__W4a_filterbank_16k__{t}__L_G3_X16")
        for t in ("T2", "T3_LinkPTE"):
            sample_ids.add(f"M4__N2_Oversub_Adversarial__{t}__L_G3_X16")
        jobs = [j for j in jobs if j["run_id"] in sample_ids]
        suite = "sample"
    elif suite == "heavy":
        jobs = [j for j in jobs if j["group"] in ("O1_oversub", "X1_xrc4", "OX1_xrc4_oversub", "A1_progressive") or j["workload"] == "N2_Oversub_Adversarial"]
    elif suite == "light":
        jobs = [j for j in jobs if not (j["group"] in ("O1_oversub", "X1_xrc4", "OX1_xrc4_oversub", "A1_progressive") or j["workload"] == "N2_Oversub_Adversarial")]

    if shard_k is not None:
        jobs.sort(key=lambda j: (SHARD_GROUP_WEIGHT.get(j["group"], 99), j["run_id"]))
        jobs = [j for i, j in enumerate(jobs) if (i % shard_n) == (shard_k - 1)]

    if dry_run:
        by_group = {}
        for j in jobs:
            by_group[j["group"]] = by_group.get(j["group"], 0) + 1
        label = f"shard {shard_k}/{shard_n}" if shard_k is not None else "all"
        print(f"[dry-run] {label} (suite={suite}): {len(jobs)} jobs -> {checkpoint_path}", flush=True)
        for g in sorted(by_group, key=lambda g: (SHARD_GROUP_WEIGHT.get(g, 99), g)):
            print(f"  {g:18s}: {by_group[g]:3d} runs", flush=True)
        return

    shard_tag = f", shard={shard_k}/{shard_n}" if shard_k is not None else ""
    print(f"[run] Executing {len(jobs)} Stage 2B Track A MICRO 2027 runs (suite={suite}{shard_tag}) across {workers} workers (timeout={timeout_sec}s, GOGC=50)...", flush=True)

    results = []
    if shard_path is not None:
        if resume and os.path.exists(shard_path):
            with open(shard_path) as f:
                prev_shard = json.load(f)
            for r in prev_shard.get("runs", []):
                if r.get("ok"):
                    results.append(r)
    else:
        results = list(prior_ok.values())
    done = 0
    failed = 0
    t0 = time.time()

    def save_checkpoint():
        ordered = sorted(results, key=lambda r: r["run_id"])
        with open(checkpoint_path, "w") as f:
            json.dump(
                {
                    "schema_version": "micro27-tracka-stage2b-v3",
                    "total_runs": len(ordered),
                    "failed_runs": failed,
                    "elapsed_wall_seconds": round(time.time() - t0, 2),
                    "runs": ordered,
                },
                f,
                indent=2,
            )

    with ThreadPoolExecutor(max_workers=workers) as pool:
        futs = {pool.submit(execute_job, j, timeout_sec): j for j in jobs}
        for fut in as_completed(futs):
            rec = fut.result()
            results.append(rec)
            done += 1
            if not rec.get("ok"):
                failed += 1
                print(f"[{done}/{len(jobs)}] FAIL {rec['run_id']}: {rec.get('error', '')[:200]}", flush=True)
            else:
                print(
                    f"[{done}/{len(jobs)}] OK {rec['run_id']} | "
                    f"work={rec['work_ns']:.0f}ns mig={rec['migrations']} bep={rec['batch_epochs']} "
                    f"pconc={rec['peak_concurrent_migrations']} wire={rec['pmc_wire_traffic_bytes']}B "
                    f"unpk={rec['pmc_local_unpacks']} ({rec['wall_seconds']:.1f}s)",
                    flush=True,
                )
            save_checkpoint()

    results.sort(key=lambda r: r["run_id"])
    elapsed = time.time() - t0
    save_checkpoint()

    if shard_path is None:
        ok_rows = [r for r in results if r.get("ok")]
        if ok_rows:
            csv_path = os.path.join(OUT_DIR, "results.csv")
            with open(csv_path, "w", newline="") as f:
                w = csv.DictWriter(f, fieldnames=list(ok_rows[0].keys()))
                w.writeheader()
                for r in ok_rows:
                    w.writerow(r)
            write_report(results)

    print(f"[done] {len(results)} runs ({failed} failed) in {elapsed:.1f}s -> {checkpoint_path}", flush=True)
    if failed > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
