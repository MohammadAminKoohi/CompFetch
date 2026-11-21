#!/usr/bin/env python3
"""
Automated runner for real-world multi-GPU benchmark suite evaluating
LIBRA Proactive Prefetching + CompFetch Inline Compression across
PCIe Gen 3 (16 GB/s) vs Gen 4 (32 GB/s) and diverse data compressibility profiles.
"""

import os
import sys
import json
import time
import subprocess
import shutil

REPO_DIR = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MGPUSIM_DIR = os.path.join(REPO_DIR, "mgpusim")
BIN_PATH = "/tmp/libra-perf"
RESULTS_DIR = "/tmp/benchmark_results"

def build_binary():
    print("[1/3] Building libra-performance binary...")
    cmd = ["go", "build", "-o", BIN_PATH, "./samples/libra-performance"]
    subprocess.run(cmd, cwd=MGPUSIM_DIR, check=True)
    print("  -> Built successfully at", BIN_PATH)

def run_case(name, extra_args):
    out_dir = os.path.join(RESULTS_DIR, name)
    if os.path.exists(out_dir):
        shutil.rmtree(out_dir)

    base_cmd = [
        BIN_PATH,
        "-num-gpus", "4",
        "-capture=false",
        "-out", out_dir
    ]
    full_cmd = base_cmd + extra_args
    print(f"  Running {name}...")
    start_t = time.time()
    res = subprocess.run(full_cmd, cwd=MGPUSIM_DIR, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    elapsed = time.time() - start_t

    if res.returncode != 0:
        print(f"    FAILED ({elapsed:.1f}s): {res.stderr}")
        return None

    run_json_path = os.path.join(out_dir, "run.json")
    if not os.path.exists(run_json_path):
        print(f"    FAILED: missing run.json in {out_dir}")
        return None

    with open(run_json_path, "r") as f:
        data = json.load(f)

    # Extract key metrics
    work_ns = data.get("workload_end_ns", 0.0)
    correct = data.get("correct", False)
    complete = data.get("complete", False)
    pmc_chunks = data.get("pmc_compressed_chunks", 0)
    executor = data.get("executor", {})
    migrations = executor.get("Migrations", 0)
    migration_bytes = executor.get("MigrationBytes", 0)
    cu_reqs = data.get("cu_completed_logical_requests", 0)

    print(f"    DONE ({elapsed:.1f}s): work_ns={work_ns:.0f}, correct={correct}, migrated_pages={migrations}, comp_chunks={pmc_chunks}")
    return {
        "case": name,
        "work_ns": work_ns,
        "correct": correct,
        "complete": complete,
        "migrations": migrations,
        "migration_bytes": migration_bytes,
        "pmc_compressed_chunks": pmc_chunks,
        "cu_completed_requests": cu_reqs,
        "wall_seconds": elapsed
    }

def main():
    os.makedirs(RESULTS_DIR, exist_ok=True)
    build_binary()

    benchmarks = []

    # -------------------------------------------------------------
    # 1. Filterbank 16384 (Streaming Signal Processing Pipeline)
    # -------------------------------------------------------------
    # PCIe Gen 3 (16 GB/s, linkCycles=4)
    fb_g3_base_args = ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "4", "-pcie-version", "3"]
    fb_g3_pref_args = ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "4", "-pcie-version", "3"]
    fb_g3_comp_args = fb_g3_pref_args + ["-compression", "-data-profile", "gradient"]

    # PCIe Gen 4 (32 GB/s, linkCycles=2)
    fb_g4_base_args = ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "2", "-pcie-version", "4"]
    fb_g4_pref_args = ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "2", "-pcie-version", "4"]
    fb_g4_comp_args = fb_g4_pref_args + ["-compression", "-data-profile", "gradient"]

    # Data Profiles on Gen 3
    fb_g3_comp_adv_args = fb_g3_pref_args + ["-compression", "-data-profile", "adversarial"]
    fb_g3_comp_s90_args = fb_g3_pref_args + ["-compression", "-data-profile", "sensitivity", "-compressibility-ratio", "0.90"]
    fb_g3_comp_s50_args = fb_g3_pref_args + ["-compression", "-data-profile", "sensitivity", "-compressibility-ratio", "0.50"]
    fb_g3_comp_s00_args = fb_g3_pref_args + ["-compression", "-data-profile", "sensitivity", "-compressibility-ratio", "0.00"]

    # -------------------------------------------------------------
    # 2. Cascaded FIR 16384 (Two-stage Multi-GPU Pipeline)
    # -------------------------------------------------------------
    casc_g3_base_args = ["-fir-cascade", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "4", "-pcie-version", "3"]
    casc_g3_pref_args = ["-fir-cascade", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "4", "-pcie-version", "3"]
    casc_g3_comp_args = casc_g3_pref_args + ["-compression", "-data-profile", "gradient"]

    casc_g4_base_args = ["-fir-cascade", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "2", "-pcie-version", "4"]
    casc_g4_pref_args = ["-fir-cascade", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "2", "-pcie-version", "4"]
    casc_g4_comp_args = casc_g4_pref_args + ["-compression", "-data-profile", "gradient"]

    # -------------------------------------------------------------
    # 3. 2D Convolution 62 (Deep Learning / Vision Halo Migration)
    # -------------------------------------------------------------
    conv_g3_base_args = ["-convolution-width", "62", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "4", "-pcie-version", "3"]
    conv_g3_pref_args = ["-convolution-width", "62", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "4", "-pcie-version", "3"]
    conv_g3_comp_args = conv_g3_pref_args + ["-compression", "-data-profile", "sparse"]

    conv_g4_base_args = ["-convolution-width", "62", "-unified", "-epoch-visibility", "-mode", "off", "-link-cycles", "2", "-pcie-version", "4"]
    conv_g4_pref_args = ["-convolution-width", "62", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-link-cycles", "2", "-pcie-version", "4"]
    conv_g4_comp_args = conv_g4_pref_args + ["-compression", "-data-profile", "sparse"]

    # -------------------------------------------------------------
    # 4. Matrix Transpose 256 (Linear Algebra Controlled)
    # -------------------------------------------------------------
    mt_g3_base_args = ["-transpose-width", "256", "-mode", "off", "-link-cycles", "4", "-pcie-version", "3"]
    mt_g3_comp_args = ["-transpose-width", "256", "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-compression", "-link-cycles", "4", "-pcie-version", "3"]

    test_matrix = [
        # Filterbank Gen 3
        ("filterbank_g3_base", fb_g3_base_args),
        ("filterbank_g3_pref", fb_g3_pref_args),
        ("filterbank_g3_comp_gradient", fb_g3_comp_args),
        ("filterbank_g3_comp_adversarial", fb_g3_comp_adv_args),
        ("filterbank_g3_comp_s90", fb_g3_comp_s90_args),
        ("filterbank_g3_comp_s50", fb_g3_comp_s50_args),
        ("filterbank_g3_comp_s00", fb_g3_comp_s00_args),

        # Filterbank Gen 4
        ("filterbank_g4_base", fb_g4_base_args),
        ("filterbank_g4_pref", fb_g4_pref_args),
        ("filterbank_g4_comp_gradient", fb_g4_comp_args),

        # Cascaded FIR Gen 3 & Gen 4
        ("cascade_g3_base", casc_g3_base_args),
        ("cascade_g3_pref", casc_g3_pref_args),
        ("cascade_g3_comp", casc_g3_comp_args),
        ("cascade_g4_base", casc_g4_base_args),
        ("cascade_g4_pref", casc_g4_pref_args),
        ("cascade_g4_comp", casc_g4_comp_args),

        # Convolution Gen 3 & Gen 4
        ("conv2d_g3_base", conv_g3_base_args),
        ("conv2d_g3_pref", conv_g3_pref_args),
        ("conv2d_g3_comp", conv_g3_comp_args),
        ("conv2d_g4_base", conv_g4_base_args),
        ("conv2d_g4_pref", conv_g4_pref_args),
        ("conv2d_g4_comp", conv_g4_comp_args),

        # Matrix Transpose
        ("transpose_g3_base", mt_g3_base_args),
        ("transpose_g3_comp", mt_g3_comp_args),
    ]

    print(f"[2/3] Executing {len(test_matrix)} simulation cases...")
    all_results = {}
    for name, args in test_matrix:
        res = run_case(name, args)
        if res:
            all_results[name] = res

    # Save summary json
    summary_path = os.path.join(REPO_DIR, "benchmark_summary.json")
    with open(summary_path, "w") as f:
        json.dump(all_results, f, indent=2)

    print(f"[3/3] Completed! Results saved to {summary_path}")

if __name__ == "__main__":
    main()
