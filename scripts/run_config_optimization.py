#!/usr/bin/env python3
"""
Configuration Optimization & Heavy-vs-Light Multi-GPU Benchmark Sweep.
Runs:
  S1: Real gfx803 persistent helper kernel scaling (workers, CUs, waves/CU, pages/batch, poll_cycles)
  S2: Compression transfer block granularity sweep (64, 128, 256, 512, 1024, 4096 B) at 16 & 32 GB/s
  S3: Flit-aware bypass gate ablation on structured/gradient/block-sparse data
  S4: Congestion-aware gate + Heavy High-Reuse & 4-GPU Cross-RC Contention vs Light Workloads
      at real PCIe Gen 3 x16 (16 GB/s) and PCIe Gen 4 x16 (32 GB/s).
"""

import csv
import json
import os
import shutil
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed

REPO_DIR = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MGPUSIM_DIR = os.path.join(REPO_DIR, "mgpusim")
LIBRA_BIN = "/tmp/libra-perf-opt"
HELPER_BIN = "/tmp/helper-sweep"
WORK_DIR = "/tmp/config_opt_runs"
OUT_DIR = os.path.join(REPO_DIR, "results", "config-optimization")


def build_binaries():
    print("[build] Compiling libra-performance and helper-sweep...", flush=True)
    subprocess.run(["go", "build", "-o", LIBRA_BIN, "./samples/libra-performance"], cwd=MGPUSIM_DIR, check=True)
    subprocess.run(["go", "build", "-o", HELPER_BIN, "./cmd/helper-sweep"], cwd=MGPUSIM_DIR, check=True)
    print("[build] Ready.", flush=True)


def run_helper_job(job):
    run_id = job["run_id"]
    out_file = os.path.join(WORK_DIR, f"{run_id}.json")
    cmd = [
        HELPER_BIN,
        "-profile", job["profile"],
        "-codec", str(job["codec"]),
        "-link-gbps", str(job["link_gbps"]),
        "-pages", str(job["pages"]),
        "-workers", str(job["workers"]),
        "-helper-cus", str(job["helper_cus"]),
        "-total-cus", str(job["total_cus"]),
        "-poll-cycles", str(job["poll_cycles"]),
        "-out", out_file,
    ]
    last_err = ""
    for attempt in range(2):
        if os.path.exists(out_file):
            os.remove(out_file)
        t0 = time.time()
        try:
            proc = subprocess.run(cmd, cwd=MGPUSIM_DIR, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=90)
            wall = time.time() - t0
            if proc.returncode == 0 and os.path.exists(out_file):
                with open(out_file) as f:
                    d = json.load(f)
                os.remove(out_file)
                return {
                    **job,
                    "kind": "helper",
                    "ok": True,
                    "wall_seconds": round(wall, 2),
                    "transfer_us": round(d["transfer_us"], 3),
                    "cold_pipeline_us": round(d["cold_pipeline_us"], 3),
                    "kernel_startup_us": round(d["kernel_startup_us"], 3),
                    "us_per_64k_page": round(d["us_per_64k_page"], 3),
                    "effective_gbps": round(d["effective_gbps"], 4),
                    "wire_bytes": d["wire_bytes"],
                    "queue_read_bytes": d["queue_read_bytes"],
                    "instructions": d["instructions"],
                    "sleep_instructions": d["sleep_instructions"],
                    "actual_waves": d["actual_waves"],
                    "verified": d["verified"],
                }
            last_err = (proc.stderr or proc.stdout)[-400:]
        except subprocess.TimeoutExpired:
            wall = time.time() - t0
            last_err = f"timeout after 90s (attempt {attempt+1})"
    return {**job, "kind": "helper", "ok": False, "wall_seconds": round(wall, 2), "error": last_err}


def run_libra_job(job):
    run_id = job["run_id"]
    out_dir = os.path.join(WORK_DIR, run_id)
    if os.path.exists(out_dir):
        shutil.rmtree(out_dir)

    cmd = [
        LIBRA_BIN,
        "-num-gpus", str(job["num_gpus"]),
        "-capture=false",
        "-out", out_dir,
        "-pcie-version", str(job["pcie_version"]),
        "-link-cycles", str(job["link_cycles"]),
        "-data-profile", job["data_profile"],
        "-transfer-block-bytes", str(job["block_bytes"]),
        "-consumer-passes", str(job.get("consumer_passes", 4)),
    ] + list(job["extra_flags"])

    if job["tier"] == "T0":
        cmd += ["-mode", "off"]
    elif job["tier"] == "T1":
        cmd += ["-mode", "visibility"]
    elif job["tier"] == "T2":
        cmd += ["-mode", "count-combined", "-counter-lookups", "-restart-overlap"]
    elif job["tier"] == "T3":
        cmd += [
            "-mode", "count-combined", "-counter-lookups", "-restart-overlap",
            "-compression",
            "-compression-codec", job.get("codec", "adaptive"),
            "-codec-latency-ns", str(job.get("codec_lat_ns", 15)),
            "-codec-throughput-gbps", str(job.get("codec_tp_gbps", 32)),
            "-charge-fallback-latency=true",
            f"-flit-aware-gate={'true' if job.get('flit_gate', True) else 'false'}",
            "-admission-policy", job.get("admission_policy", "always"),
            "-congestion-min-pages", str(job.get("congestion_min_pages", 4)),
        ]

    t0 = time.time()
    try:
        proc = subprocess.run(cmd, cwd=MGPUSIM_DIR, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=600)
    except subprocess.TimeoutExpired:
        return {**job, "kind": "libra", "ok": False, "wall_seconds": round(time.time() - t0, 2), "error": "timeout after 600s"}
    wall = time.time() - t0
    rj = os.path.join(out_dir, "run.json")
    if proc.returncode != 0 or not os.path.exists(rj):
        return {**job, "kind": "libra", "ok": False, "wall_seconds": round(wall, 2), "error": (proc.stderr or proc.stdout)[-400:]}

    with open(rj) as f:
        d = json.load(f)
    shutil.rmtree(out_dir, ignore_errors=True)
    ex = d.get("executor") or {}
    mig = int(ex.get("Migrations", 0))
    xfer = float(d.get("pmc_total_data_transfer_ns", 0.0))
    return {
        **job,
        "kind": "libra",
        "ok": True,
        "wall_seconds": round(wall, 2),
        "correct": bool(d.get("correct", False)),
        "complete": bool(d.get("complete", False)),
        "work_ns": float(d.get("workload_end_ns", 0.0)),
        "kernel_span_ns": float(d.get("kernel_span_ns", 0.0)),
        "migrations": mig,
        "migration_bytes": int(ex.get("MigrationBytes", 0)),
        "pmc_compressed_chunks": int(d.get("pmc_compressed_chunks", 0)),
        "pmc_uncompressed_chunks": int(d.get("pmc_uncompressed_chunks", 0)),
        "pmc_compressed_bytes": int(d.get("pmc_compressed_bytes", 0)),
        "pmc_uncompressed_bytes": int(d.get("pmc_uncompressed_bytes", 0)),
        "pmc_wire_traffic_bytes": int(d.get("pmc_wire_traffic_bytes", 0)),
        "pmc_wire_flits_sent": int(d.get("pmc_wire_flits_sent", 0)),
        "pmc_gated_bypass_blocks": int(d.get("pmc_gated_bypass_blocks", 0)),
        "pmc_flit_bypass_blocks": int(d.get("pmc_flit_bypass_blocks", 0)),
        "pmc_remote_port_stalls": int(d.get("pmc_remote_port_stalls", 0)),
        "pmc_codec_queue_wait_ns": round(float(d.get("pmc_codec_queue_wait_ns", 0.0)), 2),
        "pmc_codec_service_ns": round(float(d.get("pmc_codec_service_ns", 0.0)), 2),
        "pmc_total_data_transfer_ns": round(xfer, 2),
        "ns_per_migrated_page": round(xfer / mig, 2) if mig > 0 else 0.0,
        "cu_replayed_attempts": int(d.get("cu_replayed_attempts", 0)),
        "local_owner_demands": int(d.get("completed_local_owner_data_demands", 0)),
        "remote_owner_demands": int(d.get("completed_remote_owner_data_demands", 0)),
    }


def build_jobs():
    helper_jobs = []
    libra_jobs = []

    # ------------------------------------------------------------------
    # S1: Real gfx803 Persistent Helper Kernel Scaling (cmd/helper-sweep)
    # ------------------------------------------------------------------
    # 1a. Wave / CU / waves-per-CU scaling on 8 pages (512 KiB) at 16 GB/s & 4 GB/s
    for link in [16.0, 4.0]:
        # Raw DMA baseline for 8 pages (512 KiB)
        helper_jobs.append({
            "run_id": f"S1_raw_p8_l{int(link)}",
            "group": "S1_helper",
            "profile": "A_SparseReLU", "codec": 0, "link_gbps": link,
            "pages": 8, "workers": 4, "helper_cus": 4, "total_cus": 16, "poll_cycles": 16,
        })
        # Scale persistent waves & CU sharing (Zero-Mask)
        for workers, hcus, tcus in [(4, 4, 16), (8, 8, 16), (16, 4, 16), (16, 8, 16), (16, 16, 16)]:
            helper_jobs.append({
                "run_id": f"S1_zero_p8_w{workers}_hcu{hcus}_l{int(link)}",
                "group": "S1_helper",
                "profile": "A_SparseReLU", "codec": 1, "link_gbps": link,
                "pages": 8, "workers": workers, "helper_cus": hcus, "total_cus": tcus, "poll_cycles": 16,
            })

    # 1b. Batch / logical transfer size sweep (pages = 1, 2, 4, 8, 16 = 64 KiB..1024 KiB) at 16 GB/s
    for pages, workers in [(1, 4), (2, 8), (4, 16), (16, 16)]:
        helper_jobs.append({
            "run_id": f"S1_batch_zero_p{pages}_w{workers}_l16",
            "group": "S1_batch",
            "profile": "A_SparseReLU", "codec": 1, "link_gbps": 16.0,
            "pages": pages, "workers": workers, "helper_cus": workers, "total_cus": 16, "poll_cycles": 16,
        })
        helper_jobs.append({
            "run_id": f"S1_batch_raw_p{pages}_l16",
            "group": "S1_batch",
            "profile": "A_SparseReLU", "codec": 0, "link_gbps": 16.0,
            "pages": pages, "workers": 4, "helper_cus": 4, "total_cus": 16, "poll_cycles": 16,
        })

    # 1c. Poll interval sweep (4, 16, 64) + SIMT-BDI on C_IntegerStencil at 16 waves
    for poll in [4, 64]:
        helper_jobs.append({
            "run_id": f"S1_poll_zero_p8_w16_poll{poll}_l16",
            "group": "S1_poll",
            "profile": "A_SparseReLU", "codec": 1, "link_gbps": 16.0,
            "pages": 8, "workers": 16, "helper_cus": 16, "total_cus": 16, "poll_cycles": poll,
        })
    helper_jobs.append({
        "run_id": "S1_bdi_stencil_p8_w16_l16",
        "group": "S1_codec",
        "profile": "C_IntegerStencil", "codec": 2, "link_gbps": 16.0,
        "pages": 8, "workers": 16, "helper_cus": 16, "total_cus": 16, "poll_cycles": 16,
    })

    # ------------------------------------------------------------------
    # S2: Compression Transfer Block Granularity Sweep (64..4096 B)
    # ------------------------------------------------------------------
    w1_flags = ["-length", "32768", "-shared-handoff", "-unified", "-epoch-visibility"]
    for link_name, pv, lc in [("L_G3_X16", 3, 4), ("L_G4_X16", 4, 2)]:
        for blk in [64, 128, 256, 512, 1024, 4096]:
            for prof in ["block-sparse", "gradient"]:
                for tier in ["T2", "T3"]:
                    libra_jobs.append({
                        "run_id": f"S2_blk{blk}_{prof}_{link_name}_{tier}",
                        "group": "S2_block_size",
                        "num_gpus": 2, "pcie_version": pv, "link_cycles": lc,
                        "data_profile": prof, "block_bytes": blk, "tier": tier,
                        "extra_flags": w1_flags, "flit_gate": True, "admission_policy": "always",
                    })

    # ------------------------------------------------------------------
    # S3: Flit-Aware Gate Verification (Structured + Zero-Mask Cliff)
    # ------------------------------------------------------------------
    for blk in [64, 4096]:
        libra_jobs.append({
            "run_id": f"S3_struct_T2_blk{blk}",
            "group": "S3_flit_gate",
            "num_gpus": 2, "pcie_version": 3, "link_cycles": 4,
            "data_profile": "structured", "block_bytes": blk, "tier": "T2",
            "extra_flags": w1_flags,
        })
        for fg in [False, True]:
            for codec in ["zero", "adaptive"]:
                libra_jobs.append({
                    "run_id": f"S3_struct_{codec}_fg{int(fg)}_blk{blk}",
                    "group": "S3_flit_gate",
                    "num_gpus": 2, "pcie_version": 3, "link_cycles": 4,
                    "data_profile": "structured", "block_bytes": blk, "tier": "T3",
                    "codec": codec, "flit_gate": fg, "admission_policy": "always",
                    "extra_flags": w1_flags,
                })

    # ------------------------------------------------------------------
    # S4: Heavy High-Reuse & 4-GPU Cross-RC Contention vs Light Workloads
    #     on REAL PCIe Gen 3 x16 (16 GB/s) & Gen 4 x16 (32 GB/s)
    # ------------------------------------------------------------------
    # 4a. Reuse Scaling on W1 (consumer_passes = 1 [light], 4, 16, 32 [heavy]) at 16 GB/s
    for passes in [1, 16, 32]:
        for tier in ["T1", "T2", "T3"]:
            libra_jobs.append({
                "run_id": f"S4_reuse_W1_p{passes}_{tier}_blk4096_G3x16",
                "group": "S4_reuse",
                "num_gpus": 2, "pcie_version": 3, "link_cycles": 4,
                "data_profile": "block-sparse", "block_bytes": 4096, "tier": tier,
                "consumer_passes": passes, "flit_gate": True, "admission_policy": "congestion-gated",
                "congestion_min_pages": 4,
                "extra_flags": w1_flags,
            })

    # 4b. Heavy 4-GPU Cross-Root-Complex Contention (GPU1->GPU3, GPU2->GPU4)
    #     at REAL PCIe Gen 3 x16 (16 GB/s) & PCIe Gen 4 x16 (32 GB/s)
    xrc_flags = ["-length", "32768", "-shared-handoff", "-pair-rounds", "-cross-rc", "-unified", "-epoch-visibility"]
    for link_name, pv, lc in [("L_G3_X16", 3, 4), ("L_G4_X16", 4, 2)]:
        for tier in ["T0", "T1", "T2", "T3"]:
            libra_jobs.append({
                "run_id": f"S4_heavy_XRC4_p16_{tier}_blk4096_{link_name}",
                "group": "S4_heavy_xrc",
                "num_gpus": 4, "pcie_version": pv, "link_cycles": lc,
                "data_profile": "block-sparse", "block_bytes": 4096, "tier": tier,
                "consumer_passes": 16, "flit_gate": True, "admission_policy": "congestion-gated",
                "congestion_min_pages": 4,
                "extra_flags": xrc_flags,
            })
        # Also compare 64B stock T2 vs 4096B optimal T3 on heavy Cross-RC
        libra_jobs.append({
            "run_id": f"S4_heavy_XRC4_p16_T2_blk64_{link_name}",
            "group": "S4_heavy_xrc",
            "num_gpus": 4, "pcie_version": pv, "link_cycles": lc,
            "data_profile": "block-sparse", "block_bytes": 64, "tier": "T2",
            "consumer_passes": 16, "extra_flags": xrc_flags,
        })

    # 4c. Congestion-Gate Light-Workload Protection (Filterbank 16K ~4 migrations & Adversarial)
    fb_flags = ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility"]
    for pol in ["always", "congestion-gated"]:
        libra_jobs.append({
            "run_id": f"S4_light_FB16k_{pol}_blk4096",
            "group": "S4_light_gate",
            "num_gpus": 4, "pcie_version": 3, "link_cycles": 4,
            "data_profile": "adversarial", "block_bytes": 4096, "tier": "T3",
            "flit_gate": True, "admission_policy": pol, "congestion_min_pages": 8,
            "extra_flags": fb_flags,
        })
    libra_jobs.append({
        "run_id": "S4_light_FB16k_T2_blk4096",
        "group": "S4_light_gate",
        "num_gpus": 4, "pcie_version": 3, "link_cycles": 4,
        "data_profile": "adversarial", "block_bytes": 4096, "tier": "T2",
        "extra_flags": fb_flags,
    })

    # 4d. Software-Kernel-Calibrated vs ASIC Codec Throughput Sweep on Optimal 4096B Block (16 GB/s)
    #     Maps measured real gfx803 helper rates (2 GB/s [16w w/CRC], 8 GB/s [opt SW], 16 GB/s [opt SW 32w], 32 GB/s [ASIC])
    for name, lat, tp in [("sw_16w_crc_2GBs", 16000.0, 2.0), ("sw_opt_8GBs", 5000.0, 8.0), ("sw_opt_16GBs", 2000.0, 16.0), ("asic_15ns_32GBs", 15.0, 32.0)]:
        libra_jobs.append({
            "run_id": f"S4_model_{name}_blk4096_G3x16",
            "group": "S4_codec_model",
            "num_gpus": 2, "pcie_version": 3, "link_cycles": 4,
            "data_profile": "block-sparse", "block_bytes": 4096, "tier": "T3",
            "codec": "adaptive", "codec_lat_ns": lat, "codec_tp_gbps": tp,
            "flit_gate": True, "admission_policy": "always",
            "extra_flags": w1_flags,
        })

    return helper_jobs, libra_jobs


def main():
    os.makedirs(WORK_DIR, exist_ok=True)
    os.makedirs(OUT_DIR, exist_ok=True)
    build_binaries()
    helper_jobs, libra_jobs = build_jobs()
    total = len(helper_jobs) + len(libra_jobs)
    workers = min(8, max(4, (os.cpu_count() or 8) - 2))
    print(f"[run] Executing {len(helper_jobs)} physical helper runs + {len(libra_jobs)} LIBRA runs = {total} total across {workers} workers...", flush=True)

    results = []
    done = 0
    failed = 0
    t0 = time.time()

    with ThreadPoolExecutor(max_workers=workers) as pool:
        futs = {}
        for j in helper_jobs:
            futs[pool.submit(run_helper_job, j)] = j["run_id"]
        for j in libra_jobs:
            futs[pool.submit(run_libra_job, j)] = j["run_id"]

        for fut in as_completed(futs):
            rec = fut.result()
            results.append(rec)
            done += 1
            if not rec.get("ok"):
                failed += 1
                print(f"[{done}/{total}] FAIL {rec['run_id']}: {rec.get('error', '')[:160]}", flush=True)
            elif rec["kind"] == "helper":
                print(
                    f"[{done}/{total}] OK {rec['run_id']} | "
                    f"xfer={rec['transfer_us']:.1f}us ({rec['us_per_64k_page']:.1f}us/pg, {rec['effective_gbps']:.3f}GB/s) "
                    f"wire={rec['wire_bytes']}B ({rec['wall_seconds']:.1f}s)",
                    flush=True,
                )
            else:
                print(
                    f"[{done}/{total}] OK {rec['run_id']} | "
                    f"work={rec['work_ns']:.0f}ns mig={rec['migrations']} comp={rec['pmc_compressed_chunks']} "
                    f"wire={rec['pmc_wire_traffic_bytes']}B flits={rec['pmc_wire_flits_sent']} "
                    f"xfer={rec['pmc_total_data_transfer_ns']:.0f}ns bypass={rec['pmc_gated_bypass_blocks']}/{rec['pmc_flit_bypass_blocks']} ({rec['wall_seconds']:.1f}s)",
                    flush=True,
                )

    results.sort(key=lambda r: r["run_id"])
    elapsed = time.time() - t0
    summary_path = os.path.join(OUT_DIR, "summary.json")
    with open(summary_path, "w") as f:
        json.dump(
            {
                "total_runs": len(results),
                "failed_runs": failed,
                "elapsed_wall_seconds": round(elapsed, 2),
                "runs": results,
            },
            f,
            indent=2,
        )
    print(f"[done] {len(results)} runs ({failed} failed) in {elapsed:.1f}s -> {summary_path}", flush=True)
    if failed > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
