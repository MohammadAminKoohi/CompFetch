#!/usr/bin/env python3
"""Check physical execution provenance and compare explicit-buffer peer transfers."""
import csv
import hashlib
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = Path(__file__).resolve().parent / "physical-results"
MODEL = "instruction-executed-persistent-v1"
NAMES = ["A_SparseReLU", "B_AlternatingSignGradients", "C_IntegerStencil",
         "D_RepeatedRecords", "E_SkewedSymbols", "F_CryptoRandom"]
CODECS = ["Raw DMA", "Zero-Mask", "SIMT-BDI", "Wavefront-BPC", "Warp-LZ4", "GDeflate"]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def export(name, rows):
    with (OUT / name).open("w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=list(rows[0]))
        w.writeheader()
        w.writerows(rows)


def main():
    code_sha = digest(ROOT / "compression/kernels/persistent.hsaco")
    source_hashes = None

    def load(name):
        nonlocal source_hashes
        a = json.loads((OUT / name).read_text())
        assert a["Model"] == MODEL and a["CodeSHA256"] == code_sha, name
        assert a["SourceSHA256"], "missing simulator provenance"
        for p, sha in a["SourceSHA256"].items():
            assert digest(ROOT / p) == sha, f"stale simulator source: {p}"
        if source_hashes is None:
            source_hashes = a["SourceSHA256"]
        assert a["SourceSHA256"] == source_hashes, "mixed simulator revisions"
        for r in a["Rows"]:
            assert r["Verified"] and r["Execution"] == MODEL and r["CodeSHA256"] == code_sha
            assert r["ProfileSHA256"] == digest(ROOT / "compression/results" / (r["Profile"] + ".bin"))
            assert r["Pages"] == 1 and r["QueueVRAMBytes"] == 131072
            assert r["QueueLayoutBytes"] == 33792 and r["ControllerSRAMBytes"] == 66112
            assert r["AllocatedVRAMBytes"] == 917504
            assert math.isclose(r["ColdPipelineUS"], r["TransferUS"] + r["KernelStartupUS"], abs_tol=1e-8)
            assert r["SetupUS"] > 0 and r["DriverUS"] >= r["ColdPipelineUS"] >= r["TransferUS"] > 0
            s, d = r["Source"], r["Destination"]
            payload = s["PayloadReadBytes"]
            assert 0 < payload <= 65536 and d["PayloadWriteBytes"] == payload
            assert s["PayloadWriteBytes"] == d["PayloadReadBytes"] == 0
            assert d["LinkBytes"] == 80  # four acknowledgements, including envelope
            envelopes = s["LinkBytes"] - payload - 4 * 144
            assert envelopes % 16 == 0
            beats = envelopes // 16
            assert math.ceil(payload / 64) <= beats <= math.ceil(payload / 64) + 3
            for stats in (s, d):
                assert 0 < stats["MaxMemoryOps"] <= 64 and 0 <= stats["MaxPackets"] <= 64
            assert s["QueueReadBytes"] > 0
            if r["Codec"] == 0:
                assert r["ActualHelperWaves"] == r["Instructions"] == r["SleepInstructions"] == 0
                assert payload == 65536 and s["LinkBytes"] + d["LinkBytes"] == 82576
            else:
                assert d["QueueReadBytes"] > 0
                assert r["ActualHelperWaves"] == 8 and r["Instructions"] > 0 and r["SleepInstructions"] > 0
                assert r["LDSBytes"] == 10752 and r["VGPRs"] == 124 and r["SGPRs"] == 104
                assert s["QueueWriteBytes"] > 0 and d["QueueWriteBytes"] > 0
        return a["Rows"]

    validation = [r for c in range(6) for r in load(f"validate-codec{c}.json")]
    assert len(validation) == 36
    assert {(r["Profile"], r["Codec"], r["LinkGBps"]) for r in validation} == {
        (n, c, 16) for n in NAMES for c in range(6)}
    runs = load("run.json")
    expected = {(n, c, link) for n in (NAMES[0], NAMES[2], NAMES[5])
                for link in (.25, 1, 16) for c in (0, 1)}
    expected |= {(NAMES[2], 2, link) for link in (.25, 1, 16)}
    assert len(runs) == 21 and {(r["Profile"], r["Codec"], r["LinkGBps"]) for r in runs} == expected
    raw = {(r["Profile"], r["LinkGBps"]): r for r in runs if r["Codec"] == 0}
    comparisons = []
    for r in runs:
        if r["Codec"] == 0:
            continue
        b = raw[r["Profile"], r["LinkGBps"]]
        wire = r["Source"]["LinkBytes"] + r["Destination"]["LinkBytes"]
        base_wire = b["Source"]["LinkBytes"] + b["Destination"]["LinkBytes"]
        comparisons.append(dict(Profile=r["Profile"], Codec=CODECS[r["Codec"]], LinkGBps=r["LinkGBps"],
            RawWarmUS=b["TransferUS"], CodecWarmUS=r["TransferUS"],
            WarmSpeedup=b["TransferUS"] / r["TransferUS"],
            ColdSpeedup=b["ColdPipelineUS"] / r["ColdPipelineUS"],
            CompressionRatio=65536 / (64 + r["Source"]["PayloadReadBytes"]),
            WireReductionPercent=100 * (1 - wire / base_wire),
            Instructions=r["Instructions"], SleepInstructions=r["SleepInstructions"],
            DMAQueueReadBytes=r["Source"]["QueueReadBytes"] + r["Destination"]["QueueReadBytes"]))
    export("comparisons.csv", comparisons)
    export("validation.csv", [dict(Profile=r["Profile"], Codec=CODECS[r["Codec"]],
        WarmTransferUS=r["TransferUS"], ColdPipelineUS=r["ColdPipelineUS"],
        CompressionRatio=65536 / (64 + r["Source"]["PayloadReadBytes"]),
        Instructions=r["Instructions"], Verified=r["Verified"]) for r in validation])
    summary = dict(Model=MODEL, CodeSHA256=code_sha, SourceSHA256=source_hashes,
        ValidationCount=len(validation), TimingCaseCount=len(runs), Comparisons=comparisons,
        Scope="Two discrete simulated GPUs; explicit-buffer peer transfers; no prefetch/UVM/application-speedup claim.",
        HardwareExtension="Finite 1-GHz DMA frontend, 33056 SRAM bytes per GPU; not stock AMD SDMA.",
        VRAMAccounting=dict(ExplicitBufferBytes=917504, CodecKernelBackingBytes=393216,
            CodecTotalProvisionedBytes=1310720, RawTotalProvisionedBytes=917504,
            Note="AllocatedVRAMBytes in raw records counts explicit buffers. Codec launch additionally allocates code (29500 B), arguments (88 B) and AQL packet (64 B), each rounded to 64 KiB on each GPU; checked by TestPersistentKernelPhysicalResources and driver allocator rules."),
        CRC="Executed on GPU for codec cases; plain raw-DMA baseline has no software CRC.",
        Traffic="DMA queue counters are requests at the L2 interface, not HBM bytes; network envelopes are included.")
    (OUT / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(f"Validated {len(validation)} byte-exact cases and {len(runs)} timing cases; all fingerprints and finite-resource limits match.")
    for r in comparisons:
        print(f"{r['Profile']} {r['Codec']} {r['LinkGBps']:g} GB/s: {r['RawWarmUS']:.3f} -> {r['CodecWarmUS']:.3f} us, {r['WarmSpeedup']:.4f}x, wire reduction {r['WireReductionPercent']:.2f}%")


if __name__ == "__main__":
    main()
