#!/usr/bin/env python3
"""Validate and compare the five four-way GPU stride-prefetch experiments."""
import argparse
import csv
import hashlib
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DEFAULT = Path(__file__).resolve().parent / 'prefetch-results'
GROUPS = {'stride-sparse-16': 'zero', 'stride-memory-16': 'zero',
          'stride-stencil-16': 'bdi', 'stride-sparse-0.025': 'zero', 'stride-oversub': 'zero'}


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def analyze(out):
    cases, seals = {}, None
    for group, codec in GROUPS.items():
        for mode in ['raw', codec]:
            for state in ['off', 'on']:
                name = f'{group}-{mode}-{state}'
                artifact = json.loads((out / (name + '.json')).read_text())
                r, o = artifact['Result'], artifact['Result']['Options']
                assert artifact['Model'] == r['Protocol'] == 'gpu-demand-paging-v2'
                assert r['Verified'] and o['Name'] == name and o['Mode'] == mode
                assert o['StridePrefetch'] == (state == 'on')
                if seals is None:
                    seals = artifact['SourceSHA256']
                    assert seals
                    for path, digest in seals.items():
                        assert sha(ROOT / path) == digest, f'stale source: {path}'
                assert seals == artifact['SourceSHA256'], 'mixed revisions'
                assert r['ProfileSHA256'] == sha(ROOT / 'compression/results' / (r['Profile'] + '.bin'))
                assert r['ConsumerSHA256'] == sha(ROOT / 'benchmarks/phase2/gpu/scenarios.hsaco')
                assert r['CodecSHA256'] == sha(ROOT / 'compression/kernels/persistent.hsaco')
                assert 0 < r['ApplicationUS'] <= r['JointUS'] <= r['DriverUS']
                assert r['ControllerSRAMBytes'] == 66240 and r['PagingStateBytes'] == 80
                assert r['ConsumerInstructions'] > 0 and r['ConsumerCUs'] == 1
                assert (r['HelperInstructions'] > 0) == (mode != 'raw')
                assert r['SourcePages'] == r['DestinationPages'] == len(o['Trace'])
                assert r['Misses'] + r['Hits'] == len(o['Trace'])
                assert r['SourcePages'] == r['Misses'] + r['PrefetchIssued']
                assert r['PrefetchUseful'] + r['PrefetchUnused'] == r['PrefetchIssued']
                assert r['PrefetchLate'] <= r['PrefetchUseful'] and r['PrefetchUnused'] == 0
                expected_prefetch = (18 if group == 'stride-oversub' else 5) if state == 'on' else 0
                assert r['PrefetchIssued'] == r['PrefetchUseful'] == expected_prefetch
                assert r['Evictions'] == len(o['Trace']) - 2
                assert r['ReservedVRAM'] + r['AvailableVRAM'] == 4 * 1024**3
                assert r['DestinationAllocatedVRAM'] + 65536 <= r['AvailableVRAM']
                assert o['Frames'] == 2 and o['Pressure'] == 'none'
                assert r['WorkingSetBytes'] == o['WorkingPages'] * 65536
                if group == 'stride-oversub':
                    assert r['WorkingSetBytes'] > r['AvailableVRAM'] == 1048576
                s, d = r['Source'], r['Destination']
                assert 0 < s['PayloadReadBytes'] == d['PayloadWriteBytes'] <= r['SourcePages'] * 65536
                assert d['LinkBytes'] == r['SourcePages'] * 80
                for stats in [s, d]:
                    assert 0 < stats['MaxMemoryOps'] <= 64 and 0 <= stats['MaxPackets'] <= 64
                if mode == 'raw':
                    assert s['PayloadReadBytes'] == r['SourcePages'] * 65536
                    assert s['LinkBytes'] + d['LinkBytes'] == r['SourcePages'] * 82576 + 16
                cases[name] = r
    comparisons = []
    for group, codec in GROUPS.items():
        r0, rp, c0, cp = [cases[f'{group}-{mode}-{state}'] for mode, state in
                          [('raw', 'off'), ('raw', 'on'), (codec, 'off'), (codec, 'on')]]
        canonical = {k: v for k, v in r0['Options'].items() if k not in ['Name', 'Mode', 'StridePrefetch']}
        for r in [rp, c0, cp]:
            assert canonical == {k: v for k, v in r['Options'].items() if k not in ['Name', 'Mode', 'StridePrefetch']}
            assert r['ProfileSHA256'] == r0['ProfileSHA256']
        for a, b in [(r0, rp), (c0, cp)]:
            assert a['DestinationAllocatedVRAM'] == b['DestinationAllocatedVRAM']
            assert a['SourceAllocatedVRAM'] == b['SourceAllocatedVRAM']
            assert a['Source']['PayloadReadBytes'] == b['Source']['PayloadReadBytes']
        wire = lambda r: r['Source']['LinkBytes'] + r['Destination']['LinkBytes']
        comparisons.append(dict(
            Scenario=group, Codec=codec, LinkGBps=canonical['LinkGBps'], ConsumerRounds=canonical['ConsumerRounds'],
            RawDemandUS=r0['ApplicationUS'], RawPrefetchUS=rp['ApplicationUS'],
            CodecDemandUS=c0['ApplicationUS'], CodecPrefetchUS=cp['ApplicationUS'],
            RawPrefetchSpeedup=r0['ApplicationUS']/rp['ApplicationUS'],
            CodecPrefetchSpeedup=c0['ApplicationUS']/cp['ApplicationUS'],
            CodecPrefetchVsRawPrefetch=rp['ApplicationUS']/cp['ApplicationUS'],
            CodecPrefetchVsRawDemand=r0['ApplicationUS']/cp['ApplicationUS'],
            CodecPrefetchLatencySavedPercent=100*(1-cp['ApplicationUS']/c0['ApplicationUS']),
            RawWireBytes=wire(rp), CodecWireBytes=wire(cp), WireSavedPercent=100*(1-wire(cp)/wire(rp)),
            PrefetchIssued=cp['PrefetchIssued'], PrefetchUseful=cp['PrefetchUseful'],
            RawLatePrefetches=rp['PrefetchLate'], CodecLatePrefetches=cp['PrefetchLate'],
            CodecOnTimePrefetches=cp['PrefetchUseful']-cp['PrefetchLate'],
            TotalTransferredPages=cp['SourcePages'], RawDemandFetches=r0['Misses'], PrefetchDemandFetches=cp['Misses'],
            Evictions=cp['Evictions'], Verified=True))
    with (out / 'comparisons.csv').open('w', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=list(comparisons[0]))
        writer.writeheader()
        writer.writerows(comparisons)
    summary = dict(Model='gpu-demand-paging-v2', Cases=len(cases), SourceFingerprintCount=len(seals),
                   Comparisons=comparisons, CasesByName=cases,
                   Scope='One-page GPU stride predictor; two resident frames; known bounds; no future-address lookup; modeled peer DMA.')
    (out / 'summary.json').write_text(json.dumps(summary, indent=2)+'\n')
    print(f'Validated {len(cases)} cases, {len(seals)} source seals and five matched four-way comparisons.')
    for r in comparisons:
        print(f"{r['Scenario']}: raw {r['RawDemandUS']:.3f} -> {r['RawPrefetchUS']:.3f} us; "
              f"{r['Codec']} {r['CodecDemandUS']:.3f} -> {r['CodecPrefetchUS']:.3f} us "
              f"({r['CodecPrefetchSpeedup']:.3f}x); vs raw-prefetch {r['CodecPrefetchVsRawPrefetch']:.3f}x; "
              f"late {r['CodecLatePrefetches']}/{r['PrefetchUseful']}")


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', type=Path, default=DEFAULT)
    analyze(parser.parse_args().out)
