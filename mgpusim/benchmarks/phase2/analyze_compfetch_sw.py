#!/usr/bin/env python3
"""
Validate and analyze CompFetch-SW evaluation results in `results/compfetch-sw/`.

Checks verification & VRAM/DMA invariants, computes speedups (vs Raw-Prefetch
and Raw-Demand), JointUS co-run speedups, PCIe wire byte reductions, compressed
pool hits, local decodes, and prefetch usefulness, then exports `summary.csv`
and `summary.json` and prints markdown summary tables.
"""

import argparse
import csv
import json
import sys
from pathlib import Path

REPO_DIR = Path(__file__).resolve().parents[3]
DEFAULT_DIR = REPO_DIR / "results" / "compfetch-sw"


def norm_variant(v: str) -> str:
    s = v.strip().lower().replace("_", "-")
    if s in ("raw-demand", "rawdemand", "demand"):
        return "Raw-Demand"
    if s in ("raw-prefetch", "rawprefetch", "prefetch"):
        return "Raw-Prefetch"
    if s in ("compfetch-sw", "compfetchsw", "compfetch"):
        return "CompFetch-SW"
    return v


def extract_budget(artifact: dict, r: dict) -> int:
    for container in (artifact, r):
        for key in ("EqualVRAMBudget", "VRAMBudget", "AvailableVRAM"):
            val = container.get(key)
            if isinstance(val, (int, float)) and val > 0:
                return int(val)
    return 0


def load_and_verify(results_dir: Path) -> dict[str, dict[str, dict]]:
    by_case: dict[str, dict[str, dict]] = {}
    json_files = sorted(
        p for p in results_dir.glob("*.json")
        if p.name != "summary.json" and "__" in p.stem
    )
    if not json_files:
        raise FileNotFoundError(f"No case__variant JSON files found in {results_dir}")

    consumer_shas: set[str] = set()
    codec_shas: set[str] = set()
    for path in json_files:
        artifact = json.loads(path.read_text())
        r = artifact.get("Result", artifact)
        if r.get("ConsumerSHA256"):
            consumer_shas.add(r["ConsumerSHA256"])
        if r.get("CodecSHA256"):
            codec_shas.add(r["CodecSHA256"])
        case_from_file, var_from_file = path.stem.split("__", 1)
        case_name = artifact.get("Case") or artifact.get("case") or case_from_file
        regime = artifact.get("Regime") or artifact.get("regime") or ""
        raw_variant = artifact.get("Variant") or artifact.get("variant") or var_from_file
        variant = norm_variant(raw_variant)

        # Invariant 1: Verified == True
        assert r.get("Verified") is True, f"{path.name}: Result.Verified is not True"

        # Invariant 2: Source.QueueReadBytes > 0 (physical DMA queue exercised)
        src = r.get("Source", {})
        queue_read_bytes = src.get("QueueReadBytes", 0)
        assert queue_read_bytes > 0, f"{path.name}: Source.QueueReadBytes={queue_read_bytes} <= 0"

        # Invariant 3: DestinationAllocatedVRAM <= EqualVRAMBudget
        dst_alloc = r.get("DestinationAllocatedVRAM", 0)
        budget = extract_budget(artifact, r)
        assert budget > 0, f"{path.name}: missing EqualVRAMBudget / AvailableVRAM"
        assert dst_alloc <= budget, (
            f"{path.name}: DestinationAllocatedVRAM ({dst_alloc}) > EqualVRAMBudget ({budget})"
        )
        avail = r.get("AvailableVRAM", 0)
        if avail > 0:
            assert dst_alloc <= avail, (
                f"{path.name}: DestinationAllocatedVRAM ({dst_alloc}) > AvailableVRAM ({avail})"
            )

        entry = {
            "file": path.name,
            "case": case_name,
            "regime": regime,
            "variant": variant,
            "raw_variant": raw_variant,
            "budget": budget,
            "artifact": artifact,
            "result": r,
        }
        by_case.setdefault(case_name, {})[variant] = entry

    assert len(consumer_shas) == 1, f"Mixed ConsumerSHA256 across artifacts: {sorted(consumer_shas)}"
    assert len(codec_shas) == 1, f"Mixed CodecSHA256 across artifacts: {sorted(codec_shas)}"
    return by_case


def build_rows(by_case: dict[str, dict[str, dict]]) -> list[dict]:
    rows = []
    for case_name in sorted(by_case):
        variants = by_case[case_name]
        rd = variants.get("Raw-Demand")
        rp = variants.get("Raw-Prefetch")
        cf = variants.get("CompFetch-SW")
        if not (rd and rp and cf):
            missing = [v for v in ("Raw-Demand", "Raw-Prefetch", "CompFetch-SW") if v not in variants]
            print(f"[warn] {case_name}: missing variants {missing}; skipping comparison row", file=sys.stderr)
            continue

        rdr, rpr, cfr = rd["result"], rp["result"], cf["result"]
        regime = cf["regime"] or rp["regime"] or rd["regime"]

        rd_app = rdr["ApplicationUS"]
        rp_app = rpr["ApplicationUS"]
        cf_app = cfr["ApplicationUS"]

        rd_joint = rdr.get("JointUS", rd_app)
        rp_joint = rpr.get("JointUS", rp_app)
        cf_joint = cfr.get("JointUS", cf_app)
        is_corun = (
            cfr.get("BackgroundUS", 0.0) > 0
            or rpr.get("BackgroundUS", 0.0) > 0
            or "corun" in regime.lower()
            or "co-run" in regime.lower()
            or "pressure" in regime.lower()
        )

        rp_wire = rpr.get("PCIeDeclaredBytes", 0)
        cf_wire = cfr.get("PCIeDeclaredBytes", 0)
        wire_reduction = (1.0 - (cf_wire / rp_wire)) if rp_wire > 0 else 0.0

        row = {
            "Case": case_name,
            "Regime": regime,
            "IsCoRun": is_corun,
            "RawDemandApplicationUS": round(rd_app, 3),
            "RawPrefetchApplicationUS": round(rp_app, 3),
            "CompFetchSWApplicationUS": round(cf_app, 3),
            "SpeedupVsRawPrefetch": round(rp_app / cf_app, 4) if cf_app > 0 else None,
            "SpeedupVsRawDemand": round(rd_app / cf_app, 4) if cf_app > 0 else None,
            "RawDemandJointUS": round(rd_joint, 3),
            "RawPrefetchJointUS": round(rp_joint, 3),
            "CompFetchSWJointUS": round(cf_joint, 3),
            "JointSpeedupVsRawPrefetch": round(rp_joint / cf_joint, 4) if cf_joint > 0 else None,
            "JointSpeedupVsRawDemand": round(rd_joint / cf_joint, 4) if cf_joint > 0 else None,
            "RawPrefetchPCIeDeclaredBytes": int(rp_wire),
            "CompFetchSWPCIeDeclaredBytes": int(cf_wire),
            "PCIeWireReduction": round(wire_reduction, 6),
            "PCIeWireReductionPct": round(100.0 * wire_reduction, 2),
            "CompressedPoolHits": int(cfr.get("CompressedPoolHits", 0)),
            "CompressedPoolMisses": int(cfr.get("CompressedPoolMisses", 0)),
            "CompressedPoolEvictions": int(cfr.get("CompressedPoolEvictions", 0)),
            "LocalDecodes": int(cfr.get("LocalDecodes", 0)),
            "PrefetchIssued": int(cfr.get("PrefetchIssued", 0)),
            "PrefetchUseful": int(cfr.get("PrefetchUseful", 0)),
            "PrefetchLate": int(cfr.get("PrefetchLate", 0)),
            "PrefetchUnused": int(cfr.get("PrefetchUnused", 0)),
            "SourceQueueReadBytes": int(cfr.get("Source", {}).get("QueueReadBytes", 0)),
            "DestinationAllocatedVRAM": int(cfr.get("DestinationAllocatedVRAM", 0)),
            "EqualVRAMBudget": int(cf["budget"]),
            "Verified": True,
        }
        rows.append(row)
    return rows


def print_markdown_tables(rows: list[dict]) -> None:
    print("\n### CompFetch-SW Performance & PCIe Wire Reduction\n")
    print(
        "| Case | Regime | Raw-Demand (us) | Raw-Prefetch (us) | CompFetch-SW (us) | "
        "vs Raw-Prefetch | vs Raw-Demand | Joint vs Raw-Prefetch | PCIe Wire Saved |"
    )
    print("|---|---|---:|---:|---:|---:|---:|---:|---:|")
    for r in rows:
        joint_str = f"{r['JointSpeedupVsRawPrefetch']:.3f}x" if r["IsCoRun"] and r["JointSpeedupVsRawPrefetch"] else "-"
        print(
            f"| {r['Case']} | {r['Regime'] or '-'} | "
            f"{r['RawDemandApplicationUS']:.2f} | {r['RawPrefetchApplicationUS']:.2f} | {r['CompFetchSWApplicationUS']:.2f} | "
            f"{r['SpeedupVsRawPrefetch']:.3f}x | {r['SpeedupVsRawDemand']:.3f}x | "
            f"{joint_str} | {r['PCIeWireReductionPct']:.2f}% |"
        )

    print("\n### CompFetch-SW Pool, Decode, Prefetch & VRAM Invariants\n")
    print(
        "| Case | PoolHits | LocalDecodes | Prefetch Useful/Late/Unused | "
        "SrcQueueReadBytes | DstAllocVRAM | EqualVRAMBudget |"
    )
    print("|---|---:|---:|---:|---:|---:|---:|")
    for r in rows:
        pf = f"{r['PrefetchUseful']}/{r['PrefetchLate']}/{r['PrefetchUnused']}"
        print(
            f"| {r['Case']} | {r['CompressedPoolHits']} | {r['LocalDecodes']} | {pf} | "
            f"{r['SourceQueueReadBytes']} | {r['DestinationAllocatedVRAM']} | {r['EqualVRAMBudget']} |"
        )
    print()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=DEFAULT_DIR, help="Directory with compfetch-sw JSONs")
    args = parser.parse_args()

    by_case = load_and_verify(args.dir)
    rows = build_rows(by_case)

    csv_path = args.dir / "summary.csv"
    if rows:
        with csv_path.open("w", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
            writer.writeheader()
            writer.writerows(rows)

    summary_path = args.dir / "summary.json"
    summary = {
        "Cases": len(rows),
        "TotalArtifacts": sum(len(v) for v in by_case.values()),
        "Comparisons": rows,
        "AllVariantsByCase": {
            c: {
                v: {
                    "ApplicationUS": e["result"].get("ApplicationUS"),
                    "JointUS": e["result"].get("JointUS"),
                    "PCIeDeclaredBytes": e["result"].get("PCIeDeclaredBytes"),
                    "CompressedPoolHits": e["result"].get("CompressedPoolHits", 0),
                    "LocalDecodes": e["result"].get("LocalDecodes", 0),
                    "PrefetchUseful": e["result"].get("PrefetchUseful", 0),
                    "PrefetchLate": e["result"].get("PrefetchLate", 0),
                    "PrefetchUnused": e["result"].get("PrefetchUnused", 0),
                    "SourceQueueReadBytes": e["result"].get("Source", {}).get("QueueReadBytes", 0),
                    "DestinationAllocatedVRAM": e["result"].get("DestinationAllocatedVRAM", 0),
                    "EqualVRAMBudget": e["budget"],
                    "Verified": e["result"].get("Verified"),
                }
                for v, e in vars_map.items()
            }
            for c, vars_map in sorted(by_case.items())
        },
    }
    summary_path.write_text(json.dumps(summary, indent=2) + "\n")

    print(f"Verified {summary['TotalArtifacts']} artifacts across {len(by_case)} cases ({len(rows)} complete comparisons).")
    print(f"Wrote {csv_path} and {summary_path}")
    if rows:
        print_markdown_tables(rows)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
