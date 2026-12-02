#!/usr/bin/env python3
"""
Validated parallel benchmark runner for CompFetch + LIBRA (Spec v2.0).
Executes E1 (Core 4-Tier Ablation), E2 (PCIe Bandwidth Crossover),
E3 (Compressibility Break-Even Sweep), E4 (Codec & Hardware Sensitivity),
and E5 (Negative Controls & Repeatability) with full telemetry extraction.
"""

import csv
import json
import os
import shutil
import statistics
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed

REPO_DIR = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
MGPUSIM_DIR = os.path.join(REPO_DIR, "mgpusim")
BIN_PATH = "/tmp/libra-perf-validated"
WORK_DIR = "/tmp/validated_bench_runs"
OUT_DIR = os.path.join(REPO_DIR, "results", "validated-benchmarks")

LINKS = {
    "L_G3_X4":  {"pcie_version": 3, "link_cycles": 16, "nominal_gbps": 4.0},
    "L_G3_X8":  {"pcie_version": 3, "link_cycles": 8,  "nominal_gbps": 8.0},
    "L_G3_X16": {"pcie_version": 3, "link_cycles": 4,  "nominal_gbps": 16.0},
    "L_G4_X16": {"pcie_version": 4, "link_cycles": 2,  "nominal_gbps": 32.0},
}

TIERS = {
    "T0": ["-mode", "off"],
    "T1": ["-mode", "visibility"],
    "T2": ["-mode", "count-combined", "-counter-lookups", "-restart-overlap"],
    "T3": ["-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-compression"],
}

WORKLOADS = {
    "W1_shared_2gpu": {
        "num_gpus": 2,
        "flags": ["-length", "32768", "-shared-handoff", "-unified", "-epoch-visibility"],
        "unified_pages": 32,
    },
    "W2_shared_4gpu_pair": {
        "num_gpus": 4,
        "flags": ["-length", "65536", "-shared-handoff", "-pair-rounds", "-unified", "-epoch-visibility"],
        "unified_pages": 128,
    },
    "W3_shared_coord_changing": {
        "num_gpus": 4,
        "flags": ["-length", "32768", "-shared-handoff", "-shared-coordination", "-changing-handoff", "-unified", "-epoch-visibility"],
        "unified_pages": 32,
    },
    "W4a_filterbank_16k": {
        "num_gpus": 4,
        "flags": ["-fir-bank", "1", "-length", "16384", "-unified", "-epoch-visibility"],
        "unified_pages": 64,
    },
    "W4b_filterbank_large_64k": {
        "num_gpus": 4,
        "flags": ["-fir-bank", "2", "-length", "65536", "-unified", "-epoch-visibility"],
        "unified_pages": 256,
    },
    "W5_cascade_fir_32k": {
        "num_gpus": 4,
        "flags": ["-fir-cascade", "-length", "32768", "-unified", "-epoch-visibility"],
        "unified_pages": 64,
    },
    "W6_conv2d_126": {
        "num_gpus": 4,
        "flags": ["-convolution-width", "126", "-unified", "-epoch-visibility"],
        "unified_pages": 16,
    },
    "W7_transpose_512_dist": {
        "num_gpus": 4,
        "flags": ["-transpose-width", "512", "-unified", "-epoch-visibility", "-transpose-distributed-unified"],
        "unified_pages": 256,
    },
    "N1_owner_continues": {
        "num_gpus": 4,
        "flags": ["-length", "32768", "-shared-handoff", "-owner-continues", "-unified", "-epoch-visibility"],
        "unified_pages": 32,
    },
    "N3_partitioned_stationary": {
        "num_gpus": 4,
        "flags": ["-fir-partitioned", "-length", "4096"],
        "unified_pages": 0,
    },
}


def build_binary():
    print("[build] Compiling libra-performance...", flush=True)
    subprocess.run(
        ["go", "build", "-o", BIN_PATH, "./samples/libra-performance"],
        cwd=MGPUSIM_DIR,
        check=True,
    )
    print("[build] Ready:", BIN_PATH, flush=True)


def make_job(
    group,
    workload,
    tier,
    link,
    data_profile,
    codec="adaptive",
    codec_lat_ns=15.0,
    codec_tp_gbps=32.0,
    comp_ratio=None,
    charge_fallback=True,
    repeat=1,
):
    ratio_tag = f"_r{int(round(comp_ratio * 100)):03d}" if comp_ratio is not None else ""
    codec_tag = f"_{codec}_l{int(codec_lat_ns)}_t{int(codec_tp_gbps)}" if tier == "T3" else ""
    run_id = f"{group}__{workload}__{tier}__{link}__{data_profile}{ratio_tag}{codec_tag}__rep{repeat}"
    return {
        "run_id": run_id,
        "group": group,
        "workload": workload,
        "tier": tier,
        "link": link,
        "data_profile": data_profile,
        "comp_ratio": comp_ratio,
        "codec": codec if tier == "T3" else "none",
        "codec_lat_ns": codec_lat_ns if tier == "T3" else 0.0,
        "codec_tp_gbps": codec_tp_gbps if tier == "T3" else 0.0,
        "charge_fallback": charge_fallback if tier == "T3" else False,
        "repeat": repeat,
    }


def build_jobs():
    jobs = []
    seen = set()

    def add(**kwargs):
        j = make_job(**kwargs)
        if j["run_id"] not in seen:
            seen.add(j["run_id"])
            jobs.append(j)

    # ------------------------------------------------------------------
    # E1: Core 4-Tier Ablation Ladder (T0, T1, T2, T3) at L_G3_X16
    # ------------------------------------------------------------------
    for w in [
        "W1_shared_2gpu",
        "W2_shared_4gpu_pair",
        "W3_shared_coord_changing",
        "W4a_filterbank_16k",
        "W5_cascade_fir_32k",
        "W6_conv2d_126",
        "W7_transpose_512_dist",
    ]:
        for t in ["T0", "T1", "T2", "T3"]:
            add(group="E1", workload=w, tier=t, link="L_G3_X16", data_profile="block-sparse")

    # ------------------------------------------------------------------
    # E2: PCIe Bandwidth Crossover (4, 8, 16, 32 GB/s) on W1 and W2
    # ------------------------------------------------------------------
    for link in ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        for t in ["T1", "T2", "T3"]:
            add(group="E2", workload="W1_shared_2gpu", tier=t, link=link, data_profile="block-sparse")
            add(group="E2", workload="W1_shared_2gpu", tier=t, link=link, data_profile="gradient")
        for t in ["T2", "T3"]:
            add(group="E2", workload="W2_shared_4gpu_pair", tier=t, link=link, data_profile="block-sparse")

    # ------------------------------------------------------------------
    # E3: Compressibility Break-Even Sweep (0.00 -> 1.00) on W1
    # ------------------------------------------------------------------
    for link in ["L_G3_X4", "L_G3_X8", "L_G3_X16", "L_G4_X16"]:
        add(group="E3", workload="W1_shared_2gpu", tier="T2", link=link, data_profile="sensitivity", comp_ratio=0.50)
        for r in [0.00, 0.25, 0.50, 0.75, 0.90, 1.00]:
            add(group="E3", workload="W1_shared_2gpu", tier="T3", link=link, data_profile="sensitivity", comp_ratio=r)

    # ------------------------------------------------------------------
    # E4: Codec Algorithm & Hardware Latency/Throughput Sensitivity
    # ------------------------------------------------------------------
    for prof in ["block-sparse", "gradient", "structured"]:
        add(group="E4_algo", workload="W1_shared_2gpu", tier="T2", link="L_G3_X16", data_profile=prof)
        for codec in ["zero", "bdi", "lz4", "adaptive"]:
            add(group="E4_algo", workload="W1_shared_2gpu", tier="T3", link="L_G3_X16", data_profile=prof, codec=codec)

    for link in ["L_G3_X8", "L_G3_X16"]:
        for lat, tp in [(0.0, 0.0), (8.0, 64.0), (15.0, 32.0), (30.0, 16.0), (50.0, 8.0)]:
            add(
                group="E4_hw",
                workload="W1_shared_2gpu",
                tier="T3",
                link=link,
                data_profile="block-sparse",
                codec="adaptive",
                codec_lat_ns=lat,
                codec_tp_gbps=tp,
            )

    # ------------------------------------------------------------------
    # E5: Negative Controls & Repeatability (N=3)
    # ------------------------------------------------------------------
    for t in ["T0", "T1", "T2", "T3"]:
        add(group="E5_neg", workload="N1_owner_continues", tier=t, link="L_G3_X16", data_profile="block-sparse")
        add(group="E5_neg", workload="N3_partitioned_stationary", tier=t, link="L_G3_X16", data_profile="default")

    for link in ["L_G3_X8", "L_G3_X16"]:
        for t in ["T2", "T3"]:
            add(group="E5_neg", workload="W1_shared_2gpu", tier=t, link=link, data_profile="adversarial")
    for t in ["T2", "T3"]:
        add(group="E5_neg", workload="W2_shared_4gpu_pair", tier=t, link="L_G3_X16", data_profile="adversarial")

    # Repeatability verification (rep 2 and rep 3 alongside E1 rep 1)
    for rep in [2, 3]:
        for t in ["T2", "T3"]:
            add(group="E5_rep", workload="W1_shared_2gpu", tier=t, link="L_G3_X16", data_profile="block-sparse", repeat=rep)
            add(group="E5_rep", workload="W4a_filterbank_16k", tier=t, link="L_G3_X16", data_profile="block-sparse", repeat=rep)

    return jobs


def execute_job(job):
    run_id = job["run_id"]
    out_dir = os.path.join(WORK_DIR, run_id)
    if os.path.exists(out_dir):
        shutil.rmtree(out_dir)

    w = WORKLOADS[job["workload"]]
    l = LINKS[job["link"]]

    cmd = [
        BIN_PATH,
        "-num-gpus", str(w["num_gpus"]),
        "-capture=false",
        "-out", out_dir,
        "-pcie-version", str(l["pcie_version"]),
        "-link-cycles", str(l["link_cycles"]),
        "-data-profile", job["data_profile"],
    ] + list(w["flags"]) + list(TIERS[job["tier"]])

    if job["comp_ratio"] is not None:
        cmd += ["-compressibility-ratio", f"{job['comp_ratio']:.2f}"]
    if job["tier"] == "T3":
        cmd += [
            "-compression-codec", job["codec"],
            "-codec-latency-ns", f"{job['codec_lat_ns']:.2f}",
            "-codec-throughput-gbps", f"{job['codec_tp_gbps']:.2f}",
            f"-charge-fallback-latency={'true' if job['charge_fallback'] else 'false'}",
        ]

    t0 = time.time()
    proc = subprocess.run(cmd, cwd=MGPUSIM_DIR, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    wall = time.time() - t0

    run_json = os.path.join(out_dir, "run.json")
    if proc.returncode != 0 or not os.path.exists(run_json):
        return {
            **job,
            "ok": False,
            "wall_seconds": round(wall, 3),
            "error": (proc.stderr or proc.stdout)[-500:],
        }

    with open(run_json, "r") as f:
        d = json.load(f)

    ex = d.get("executor") or {}
    comp_b = d.get("pmc_compressed_bytes", 0)
    uncomp_b = d.get("pmc_uncompressed_bytes", 0)
    comp_chunks = d.get("pmc_compressed_chunks", 0)
    uncomp_chunks = d.get("pmc_uncompressed_chunks", 0)
    wire_b = d.get("pmc_wire_traffic_bytes", 0)
    migrations = ex.get("Migrations", 0)
    mig_bytes = ex.get("MigrationBytes", 0)
    xfer_ns = d.get("pmc_total_data_transfer_ns", 0.0)

    # Effective payload CR (including raw fallback bytes when chunks don't compress)
    fallback_b = uncomp_chunks * 64
    effective_payload_out = comp_b + fallback_b
    payload_cr = (uncomp_b / effective_payload_out) if (uncomp_b > 0 and effective_payload_out > 0) else 1.0
    # Wire CR compared to 80B/chunk raw framing (16B rsp hdr + 64B payload)
    raw_wire_equiv = (comp_chunks + uncomp_chunks) * 80
    wire_cr = (raw_wire_equiv / wire_b) if (raw_wire_equiv > 0 and wire_b > 0) else 1.0

    rec = {
        **job,
        "ok": True,
        "num_gpus": w["num_gpus"],
        "unified_pages": w["unified_pages"],
        "nominal_gbps": l["nominal_gbps"],
        "correct": bool(d.get("correct", False)),
        "complete": bool(d.get("complete", False)),
        "work_ns": float(d.get("workload_end_ns", 0.0)),
        "kernel_span_ns": float(d.get("kernel_span_ns", 0.0)),
        "total_end_to_end_ns": float(d.get("total_end_to_end_ns", 0.0)),
        "migrations": int(migrations),
        "migration_bytes": int(mig_bytes),
        "offered": int(ex.get("Offered", 0)),
        "deferred": int(ex.get("Deferred", 0)),
        "map_completed": int(ex.get("MapCompleted", 0)),
        "pmc_compressed_chunks": int(comp_chunks),
        "pmc_uncompressed_chunks": int(uncomp_chunks),
        "pmc_compressed_bytes": int(comp_b),
        "pmc_uncompressed_bytes": int(uncomp_b),
        "pmc_wire_traffic_bytes": int(wire_b),
        "payload_cr": round(payload_cr, 4),
        "wire_cr": round(wire_cr, 4),
        "pmc_codec_queue_wait_ns": round(float(d.get("pmc_codec_queue_wait_ns", 0.0)), 2),
        "pmc_codec_service_ns": round(float(d.get("pmc_codec_service_ns", 0.0)), 2),
        "pmc_total_data_transfer_ns": round(float(xfer_ns), 2),
        "ns_per_migrated_page": round(float(xfer_ns) / migrations, 2) if migrations > 0 else 0.0,
        "cu_completed_requests": int(d.get("cu_completed_logical_requests", 0)),
        "cu_replayed_attempts": int(d.get("cu_replayed_attempts", 0)),
        "local_owner_demands": int(d.get("completed_local_owner_data_demands", 0)),
        "remote_owner_demands": int(d.get("completed_remote_owner_data_demands", 0)),
        "wall_seconds": round(wall, 3),
    }

    # Cleanup per-run scratch dir to avoid filling /tmp
    shutil.rmtree(out_dir, ignore_errors=True)
    return rec


def main():
    retry_failed = "--retry-failed" in sys.argv
    os.makedirs(WORK_DIR, exist_ok=True)
    os.makedirs(OUT_DIR, exist_ok=True)
    build_binary()
    jobs = build_jobs()

    summary_path = os.path.join(OUT_DIR, "summary.json")
    prior_ok = {}
    if retry_failed and os.path.exists(summary_path):
        with open(summary_path, "r") as f:
            prev = json.load(f)
        for r in prev.get("runs", []):
            if r.get("ok"):
                prior_ok[r["run_id"]] = r
        jobs = [j for j in jobs if j["run_id"] not in prior_ok]
        print(f"[retry] Preserving {len(prior_ok)} passed runs; executing {len(jobs)} remaining runs...", flush=True)

    workers = min(8, max(4, (os.cpu_count() or 8) - 2))
    print(f"[run] Executing {len(jobs)} validated benchmark runs across {workers} parallel workers...", flush=True)

    results = list(prior_ok.values())
    t_start = time.time()
    done = 0
    failed = 0

    with ThreadPoolExecutor(max_workers=workers) as pool:
        futs = {pool.submit(execute_job, j): j for j in jobs}
        for fut in as_completed(futs):
            rec = fut.result()
            results.append(rec)
            done += 1
            if not rec.get("ok"):
                failed += 1
                print(f"[{done}/{len(jobs)}] FAIL {rec['run_id']}: {rec.get('error', '')[:160]}", flush=True)
            else:
                print(
                    f"[{done}/{len(jobs)}] OK {rec['run_id']} | "
                    f"work_ns={rec['work_ns']:.0f} mig={rec['migrations']} "
                    f"comp={rec['pmc_compressed_chunks']} wire_B={rec['pmc_wire_traffic_bytes']} "
                    f"xfer_ns={rec['pmc_total_data_transfer_ns']:.0f} ({rec['wall_seconds']:.1f}s)",
                    flush=True,
                )

    results.sort(key=lambda r: r["run_id"])
    elapsed = time.time() - t_start

    with open(summary_path, "w") as f:
        json.dump(
            {
                "schema_version": "2.0",
                "total_runs": len(results),
                "failed_runs": failed,
                "elapsed_wall_seconds": round(elapsed, 2),
                "runs": results,
            },
            f,
            indent=2,
        )

    csv_path = os.path.join(OUT_DIR, "results.csv")
    if results:
        ok_rows = [r for r in results if r.get("ok")]
        if ok_rows:
            fieldnames = list(ok_rows[0].keys())
            with open(csv_path, "w", newline="") as f:
                w = csv.DictWriter(f, fieldnames=fieldnames)
                w.writeheader()
                for r in ok_rows:
                    w.writerow(r)

    print(f"[done] {len(results)} runs finished ({failed} failed) in {elapsed:.1f}s -> {summary_path}", flush=True)
    if failed > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
