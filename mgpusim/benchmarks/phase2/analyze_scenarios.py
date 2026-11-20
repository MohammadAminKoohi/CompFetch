#!/usr/bin/env python3
"""Validate current GPU-demand scenario evidence and compare matched raw controls."""
import argparse
import csv
import hashlib
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = Path(__file__).resolve().parent / 'scenario-results'
MODEL = 'gpu-demand-paging-v2'


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def expected_names():
    names = {f'oversub-{p}-{m}' for p, modes in [
        ('A_SparseReLU', ['raw', 'zero']), ('C_IntegerStencil', ['raw', 'bdi'])] for m in modes}
    names |= {f'link-{rate}-{m}' for rate in ['0.025', '0.25', '16'] for m in ['raw', 'zero']}
    names |= {f'hbm-{banks}-{m}' for banks in [1, 16] for m in ['raw', 'raw-reserved', 'zero']}
    names |= {f'compute-{m}' for m in ['raw', 'raw-reserved', 'zero']}
    names |= {f'random-{m}' for m in ['raw', 'zero']}
    return names


def main():
    rows, hashes = [], None
    for name in sorted(expected_names()):
        a = json.loads((OUT / (name + '.json')).read_text())
        r, o = a['Result'], a['Result']['Options']
        assert a['Model'] == r['Protocol'] == MODEL and r['Verified'] and o['Name'] == name
        if hashes is None:
            hashes = a['SourceSHA256']
            assert hashes
            for source, sha in hashes.items():
                assert digest(ROOT / source) == sha, f'stale source: {source}'
        assert a['SourceSHA256'] == hashes, 'mixed simulator source revisions'
        assert r['ProfileSHA256'] == digest(ROOT / 'compression/results' / (r['Profile'] + '.bin'))
        assert r['ConsumerSHA256'] == digest(ROOT / 'benchmarks/phase2/gpu/scenarios.hsaco')
        assert r['CodecSHA256'] == digest(ROOT / 'compression/kernels/persistent.hsaco')
        assert 0 < r['ApplicationUS'] <= r['JointUS'] <= r['DriverUS'] and r['SetupUS'] > 0
        assert r['ControllerSRAMBytes'] == 66240 and r['ConsumerCUs'] == 1
        assert r['ConsumerInstructions'] > 0
        assert (r['HelperInstructions'] > 0) == (o['Mode'] in ['zero', 'bdi'])
        assert r['SourcePages'] == r['DestinationPages'] == r['Misses']
        assert not o['StridePrefetch'], 'use analyze_prefetch.py for stride comparisons'
        assert r['Hits'] + r['Misses'] == len(o['Trace'])
        tags, misses, hits, evictions = [None] * o['Frames'], 0, 0, 0
        for page in o['Trace']:
            if page in tags:
                hits += 1
            else:
                slot = misses % len(tags)
                evictions += tags[slot] is not None
                tags[slot] = page
                misses += 1
        assert (misses, hits, evictions) == (r['Misses'], r['Hits'], r['Evictions'])
        assert r['DestinationAllocatedVRAM'] + 65536 <= r['AvailableVRAM']
        assert r['ReservedVRAM'] + r['AvailableVRAM'] == 4 * 1024**3
        assert r['WorkingSetBytes'] == o['WorkingPages'] * 65536
        if name.startswith('oversub-'):
            assert r['WorkingSetBytes'] > r['AvailableVRAM'] == 1024**2
            assert (misses, hits, evictions) == (24, 0, 22)
        s, d = r['Source'], r['Destination']
        assert s['PayloadReadBytes'] == d['PayloadWriteBytes'] <= misses * 65536
        assert s['PayloadWriteBytes'] == d['PayloadReadBytes'] == 0
        assert d['LinkBytes'] == misses * 80
        if o['Mode'].startswith('raw'):
            assert s['PayloadReadBytes'] == misses * 65536
            assert s['LinkBytes'] + d['LinkBytes'] == misses * 82576 + 16
        if o['Pressure'] != 'none':
            assert r['BackgroundInstructions'] > 0 and r['BackgroundUS'] > 0
            assert r['BackgroundCUs'] <= (16 if o['Mode'] == 'raw' else 12)
        for st in [s, d]:
            assert 0 < st['MaxMemoryOps'] <= 64 and 0 <= st['MaxPackets'] <= 64
        assert 0 <= r['MaxDestinationHBMQueueOccupancy'] <= 1
        rows.append(r)
    by_name = {r['Options']['Name']: r for r in rows}
    comparisons = []
    for r in rows:
        o = r['Options']
        if o['Mode'] == 'raw':
            continue
        b = by_name[o['Name'][:-len(o['Mode'])] + 'raw']
        bo = {k: v for k, v in b['Options'].items() if k not in ['Mode', 'Name']}
        assert bo == {k: v for k, v in o.items() if k not in ['Mode', 'Name']}
        assert b['ProfileSHA256'] == r['ProfileSHA256']
        wire = lambda x: x['Source']['LinkBytes'] + x['Destination']['LinkBytes']
        hbm = lambda x: x['HBM']['ReadBytes'] + x['HBM']['WriteBytes']
        reserved = by_name.get(o['Name'][:-len(o['Mode'])] + 'raw-reserved') if o['Mode'] in ['zero', 'bdi'] else None
        comparisons.append(dict(
            Scenario=o['Name'], Profile=r['Profile'], Mode=o['Mode'], LinkGBps=o['LinkGBps'],
            HBMBanks=o['HBMBanks'], BaselineApplicationUS=b['ApplicationUS'], ApplicationUS=r['ApplicationUS'],
            ApplicationSpeedup=b['ApplicationUS']/r['ApplicationUS'],
            BaselineJointUS=b['JointUS'], JointUS=r['JointUS'], JointSpeedup=b['JointUS']/r['JointUS'],
            BaselineBackgroundUS=b['BackgroundUS'], BackgroundUS=r['BackgroundUS'],
            ReservedControlJointUS=reserved['JointUS'] if reserved else None,
            JointSpeedupVsReserved=reserved['JointUS']/r['JointUS'] if reserved else None,
            BackgroundSpeedupVsReserved=reserved['BackgroundUS']/r['BackgroundUS'] if reserved else None,
            BackgroundSpeedup=b['BackgroundUS']/r['BackgroundUS'] if r['BackgroundUS'] else None,
            WireBytes=wire(r), BaselineWireBytes=wire(b), WireSavedPercent=100*(1-wire(r)/wire(b)),
            PCIeDeclaredBytes=r['PCIeDeclaredBytes'], BaselinePCIeDeclaredBytes=b['PCIeDeclaredBytes'],
            DRAMAdmittedBytes=hbm(r), BaselineDRAMAdmittedBytes=hbm(b),
            MaxDestinationQueueOccupancy=r['MaxDestinationHBMQueueOccupancy'],
            KernelResidentOverlapUS=r['KernelResidentOverlapUS'],
            Faults=r['Misses'], Evictions=r['Evictions'], Verified=r['Verified']))
    with (OUT / 'comparisons.csv').open('w', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=list(comparisons[0]))
        writer.writeheader()
        writer.writerows(comparisons)
    summary = dict(Model=MODEL, Cases=len(rows), SourceFingerprintCount=len(hashes), Comparisons=comparisons,
                   CodecWins=sum(r['ApplicationSpeedup'] > 1 for r in comparisons if r['Mode'] in ['zero', 'bdi']),
                   CodecComparisons=sum(r['Mode'] in ['zero', 'bdi'] for r in comparisons),
                   Scope='GPU software-managed read-only demand cache; two discrete simulated GPUs; no prefetch/native UVM/silicon claim.',
                   CasesByName=by_name)
    (OUT / 'summary.json').write_text(json.dumps(summary, indent=2) + '\n')
    print(f'Verified {len(rows)} cases, {len(hashes)} source seals, {len(comparisons)} matched comparisons.')
    for c in comparisons:
        print(f"{c['Scenario']}: app {c['BaselineApplicationUS']:.3f} -> {c['ApplicationUS']:.3f} us, "
              f"{c['ApplicationSpeedup']:.3f}x; joint {c['JointSpeedup']:.3f}x; DMA wire saved {c['WireSavedPercent']:.2f}%")


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', type=Path, default=OUT, help='scenario result directory')
    OUT = parser.parse_args().out
    main()
