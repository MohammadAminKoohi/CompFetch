#!/usr/bin/env python3
"""Validate protocol-v3 source seals and export charged paging cost measurements."""
import argparse
import csv
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def row(result):
    assert result['Verified'] and result['Protocol'] == 'gpu-demand-paging-v3'
    records = result['PageTimings']
    assert len(records) == len(result['Options']['Trace'])
    for r in records:
        assert r['Begin'] <= r['Ready'] <= r['ConsumeBegin'] < r['ConsumeEnd']
    fields = [('AcquireCycles', 'Begin', 'Ready'),
              ('PrefetchPublishCycles', 'Ready', 'ConsumeBegin'),
              ('ConsumeCycles', 'ConsumeBegin', 'ConsumeEnd')]
    for total, begin, end in fields:
        assert result[total] == sum(r[end] - r[begin] for r in records)
    def team_span(name):
        pages = {}
        for r in (result.get(name) or []):
            assert r['Begin'] <= r['TransformEnd'] <= r['CRCEnd']
            pages.setdefault(r['Sequence']//4, []).append(r)
        for group in pages.values():
            assert len(group) == 4
        return (sum(max(r['CRCEnd'] for r in g)-min(r['Begin'] for r in g)
                    for g in pages.values()) / len(pages)/1000) if pages else 0
    return dict(EncodeTeamSpanMeanUS=team_span('SourceHelperTimings'),
                DecodeTeamSpanMeanUS=team_span('DestinationHelperTimings'), Name=result['Options']['Name'], Mode=result['Options']['Mode'],
                DedicatedHelpers=result['Options']['DedicatedHelperCUs'],
                ApplicationUS=result['ApplicationUS'],
                AcquireUS=result['AcquireCycles']/1000,
                PrefetchPolicyPublishUS=result['PrefetchPublishCycles']/1000,
                ConsumeUS=result['ConsumeCycles']/1000,
                WireBytes=result['Source']['LinkBytes']+result['Destination']['LinkBytes'],
                AllocatedDestinationBytes=result['DestinationAllocatedVRAM'])


def analyze(out):
    rows, seals = [], None
    for path in sorted(out.glob('cost-*.json')):
        a = json.loads(path.read_text())
        assert a['Model'] == 'gpu-demand-paging-v3'
        if seals is None:
            seals = a['SourceSHA256']
            assert seals
            for name, value in seals.items():
                assert digest(ROOT/name) == value, f'stale source: {name}'
        assert a['SourceSHA256'] == seals, 'mixed simulator revisions'
        r = a['Result']
        assert r['ConsumerSHA256'] == digest(ROOT/'benchmarks/phase2/gpu/scenarios.hsaco')
        assert r['CodecSHA256'] == digest(ROOT/'compression/kernels/persistent.hsaco')
        assert r['ProfileSHA256'] == digest(ROOT/'compression/results'/f"{r['Profile']}.bin")
        rows.append(row(r))
    assert len(rows) == 6, f'expected six cost cases, found {len(rows)}'
    with (out/'costs.csv').open('w', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)
    print(f'Validated {len(rows)} cases and {len(seals)} source seals; wrote costs.csv')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out', type=Path, default=ROOT/'benchmarks/phase2/cost-scan-results')
    analyze(parser.parse_args().out)
