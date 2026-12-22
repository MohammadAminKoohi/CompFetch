#!/usr/bin/env python3
"""
Parallel experiment runner for CompFetch-SW evaluation (`cmd/compfetch-sw-eval`).

Pre-builds the Go binary once, queries `-list` for all (case, variant) pairs,
runs them in parallel with retry on transient driver startup races, and
checkpoints verified JSON artifacts to `results/compfetch-sw/<case>__<variant>.json`.
"""

import argparse
import json
import os
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

REPO_DIR = Path(__file__).resolve().parents[1]
MGPUSIM_DIR = REPO_DIR / "mgpusim"
BIN_PATH = Path("/tmp/compfetch-sw-eval")
DEFAULT_OUT_DIR = REPO_DIR / "results" / "compfetch-sw"


def build_binary() -> None:
    print(f"[build] Building {BIN_PATH} from ./cmd/compfetch-sw-eval ...", flush=True)
    subprocess.run(
        ["go", "-C", str(MGPUSIM_DIR), "build", "-o", str(BIN_PATH), "./cmd/compfetch-sw-eval"],
        check=True,
    )
    print(f"[build] Ready: {BIN_PATH}", flush=True)


def query_cases() -> list[dict]:
    proc = subprocess.run(
        [str(BIN_PATH), "-list"],
        cwd=str(MGPUSIM_DIR),
        capture_output=True,
        text=True,
        check=True,
    )
    text = proc.stdout.strip()
    if text.startswith("["):
        cases = json.loads(text)
        if not isinstance(cases, list):
            raise ValueError(f"Expected JSON list from -list, got {type(cases).__name__}")
        return cases
    cases_raw: list[tuple[str, str]] = []
    variants: list[str] = []
    section = ""
    for line in text.splitlines():
        s = line.strip()
        if not s:
            continue
        if s == "Cases:":
            section = "cases"
            continue
        if s == "Variants:":
            section = "variants"
            continue
        if section == "cases" and "[" in s and "]" in s:
            name = s.split()[0]
            regime = s.split("[", 1)[1].split("]", 1)[0]
            cases_raw.append((name, regime))
        elif section == "variants":
            variants.append(s)
    return [{"case": name, "regime": regime, "variants": list(variants)} for name, regime in cases_raw]


def is_verified_json(path: Path) -> bool:
    if not path.exists():
        return False
    try:
        data = json.loads(path.read_text())
    except Exception:
        return False
    if isinstance(data, dict):
        if isinstance(data.get("Result"), dict):
            return data["Result"].get("Verified") is True
        return data.get("Verified") is True
    return False


def run_one(case_name: str, regime: str, variant: str, out_path: Path, timeout: int) -> dict:
    cmd = [
        str(BIN_PATH),
        "-case",
        case_name,
        "-variant",
        variant,
        "-out",
        str(out_path),
    ]
    last_err = ""
    t0 = time.monotonic()
    for attempt in range(1, 3):  # 1 initial run + 1 automatic retry
        try:
            proc = subprocess.run(
                cmd,
                cwd=str(MGPUSIM_DIR),
                capture_output=True,
                text=True,
                timeout=timeout,
            )
            if proc.returncode == 0 and is_verified_json(out_path):
                elapsed = time.monotonic() - t0
                return {
                    "case": case_name,
                    "regime": regime,
                    "variant": variant,
                    "status": "ok",
                    "attempts": attempt,
                    "elapsed_s": round(elapsed, 2),
                    "out": str(out_path),
                }
            last_err = (
                f"rc={proc.returncode}; "
                f"stdout={proc.stdout.strip()[-300:]!r}; "
                f"stderr={proc.stderr.strip()[-300:]!r}"
            )
        except subprocess.TimeoutExpired:
            last_err = f"timeout after {timeout}s"
        if attempt == 1:
            print(
                f"[retry] {case_name}__{variant} failed attempt 1 ({last_err}); retrying...",
                flush=True,
            )
    elapsed = time.monotonic() - t0
    return {
        "case": case_name,
        "regime": regime,
        "variant": variant,
        "status": "failed",
        "attempts": 2,
        "elapsed_s": round(elapsed, 2),
        "error": last_err,
        "out": str(out_path),
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--workers", type=int, default=3, help="Parallel worker count (default: 3)")
    parser.add_argument("--timeout", type=int, default=900, help="Per-run timeout in seconds (default: 900)")
    parser.add_argument("--force", action="store_true", help="Re-run even if verified JSON exists")
    parser.add_argument("--out-dir", type=Path, default=DEFAULT_OUT_DIR, help="Output directory for JSONs")
    parser.add_argument("--case", type=str, default=None, help="Optional filter for a single case name")
    parser.add_argument("--variant", type=str, default=None, help="Optional filter for a single variant")
    args = parser.parse_args()

    cmd_main = MGPUSIM_DIR / "cmd" / "compfetch-sw-eval" / "main.go"
    if not cmd_main.exists():
        print(f"ERROR: {cmd_main} does not exist yet.", file=sys.stderr)
        return 2

    args.out_dir.mkdir(parents=True, exist_ok=True)
    build_binary()
    cases = query_cases()

    jobs = []
    skipped = 0
    for entry in cases:
        case_name = entry["case"]
        regime = entry.get("regime", "")
        if args.case and case_name != args.case:
            continue
        for variant in entry["variants"]:
            if args.variant and variant != args.variant:
                continue
            out_path = args.out_dir / f"{case_name}__{variant}.json"
            if not args.force and is_verified_json(out_path):
                skipped += 1
                continue
            jobs.append((case_name, regime, variant, out_path))

    total = len(jobs)
    print(f"[plan] {total} jobs to run ({skipped} already verified & skipped), workers={args.workers}", flush=True)
    if total == 0:
        return 0

    failures = []
    done = 0
    with ThreadPoolExecutor(max_workers=args.workers) as pool:
        future_map = {
            pool.submit(run_one, c, r, v, p, args.timeout): (c, v)
            for c, r, v, p in jobs
        }
        for fut in as_completed(future_map):
            res = fut.result()
            done += 1
            tag = f"{res['case']}__{res['variant']}"
            if res["status"] == "ok":
                print(
                    f"[{done}/{total}] OK   {tag} ({res['elapsed_s']}s, attempts={res['attempts']})",
                    flush=True,
                )
            else:
                print(
                    f"[{done}/{total}] FAIL {tag} ({res['elapsed_s']}s): {res.get('error')}",
                    file=sys.stderr,
                    flush=True,
                )
                failures.append(res)

    print(f"[summary] completed={done - len(failures)}/{total}, skipped={skipped}, failed={len(failures)}", flush=True)
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
