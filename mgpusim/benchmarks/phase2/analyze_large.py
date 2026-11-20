#!/usr/bin/env python3
"""Validate larger paging records and compare matched raw/codec execution."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
from run_large import GROUPS, names
from analyze_costs import row as cost_row

ROOT = Path(__file__).resolve().parents[2]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def compare(raw, codec):
    a, b = raw['Options'].copy(), codec['Options'].copy()
    for options in [a,b]:
        options.pop('Name'); options.pop('Mode')
    budgeted = bool(a['AvailableVRAM'])
    if budgeted:
        assert raw['DestinationAllocatedVRAM'] == codec['DestinationAllocatedVRAM']
        assert a['Frames'] == 10 and b['Frames'] == 2
        a.pop('Frames'); b.pop('Frames')
    assert a == b, 'unmatched comparison'
    return dict(Scenario=raw['Options']['Name'].rsplit('-raw-',1)[0],
                Prefetch=raw['Options']['StridePrefetch'], Codec=codec['Options']['Mode'],
                WorkingSetMiB=raw['WorkingSetBytes']/1024**2,
                Demands=len(a['Trace']), LinkGBps=a['LinkGBps'], ConsumerRounds=a['ConsumerRounds'],
                BudgetMatched=budgeted, RawFrames=raw['Options']['Frames'], CodecFrames=codec['Options']['Frames'],
                RawMS=raw['ApplicationUS']/1000, CodecMS=codec['ApplicationUS']/1000,
                Speedup=raw['ApplicationUS']/codec['ApplicationUS'],
                RawPages=raw['SourcePages'], CodecPages=codec['SourcePages'],
                RawEvictions=raw['Evictions'], CodecEvictions=codec['Evictions'],
                DMAWireSavedPercent=100*(1-(codec['Source']['LinkBytes']+codec['Destination']['LinkBytes'])/
                                         (raw['Source']['LinkBytes']+raw['Destination']['LinkBytes'])),
                TotalPCIeSavedPercent=100*(1-codec['PCIeDeclaredBytes']/raw['PCIeDeclaredBytes']),
                RawHBMBytes=raw['HBM']['ReadBytes']+raw['HBM']['WriteBytes'],
                CodecHBMBytes=codec['HBM']['ReadBytes']+codec['HBM']['WriteBytes'],
                CodecPrefetchIssued=codec['PrefetchIssued'], CodecPrefetchLate=codec['PrefetchLate'])


def analyze(out):
    cases, seals = {}, None
    costs = []
    for name in names():
        artifact = json.loads((out/f'{name}.json').read_text())
        r = artifact['Result']; o=r['Options']
        assert artifact['Model'] == r['Protocol'] == 'gpu-demand-paging-v3'
        assert r['Verified'] and o['Name'] == name
        if seals is None:
            seals=artifact['SourceSHA256']; assert seals
            for path,value in seals.items():
                assert sha(ROOT/path)==value, f'stale source: {path}'
        assert artifact['SourceSHA256']==seals, 'mixed source revisions'
        assert r['ProfileSHA256']==sha(ROOT/'compression/results'/f"{r['Profile']}.bin")
        assert r['ConsumerSHA256']==sha(ROOT/'benchmarks/phase2/gpu/scenarios.hsaco')
        assert r['CodecSHA256']==sha(ROOT/'compression/kernels/persistent.hsaco')
        assert 0<r['ApplicationUS']<=r['JointUS']<=r['DriverUS']
        assert r['SourcePages']==r['DestinationPages']==r['Misses']+r['PrefetchIssued']
        assert r['Misses']+r['Hits']==len(o['Trace'])
        assert r['PrefetchUseful']+r['PrefetchUnused']==r['PrefetchIssued']
        assert r['PrefetchLate']<=r['PrefetchUseful']
        assert r['WorkingSetBytes']==o['WorkingPages']*65536
        assert r['DestinationAllocatedVRAM']+65536<=r['AvailableVRAM']
        if o['AvailableVRAM']:
            assert r['AvailableVRAM']==17*65536<r['WorkingSetBytes']
        if o['Mode']=='raw': assert r['HelperInstructions']==0
        else:
            assert r['HelperInstructions']>0
            for records in [r['SourceHelperTimings'],r['DestinationHelperTimings']]:
                assert len(records)==min(r['SourcePages'],16)*4
                pages={v['Sequence']//4 for v in records}
                assert pages==set(range(max(0,r['SourcePages']-16),r['SourcePages']))
        for stats in [r['Source'],r['Destination']]:
            assert 0<stats['MaxMemoryOps']<=64 and stats['MaxPackets']<=64
        costs.append(cost_row(r)); cases[name]=r
    comparisons=[]
    summaries=[]
    for group,(codec,prefetch) in GROUPS.items():
        states=['off','on'] if prefetch else ['off']
        for state in states:
            comparisons.append(compare(cases[f'{group}-raw-{state}'],cases[f'{group}-{codec}-{state}']))
        raw=cases[f'{group}-raw-off']; comp=cases[f'{group}-{codec}-off']
        raw_pref=cases[f'{group}-raw-on'] if prefetch else None
        comp_pref=cases[f'{group}-{codec}-on'] if prefetch else None
        summaries.append(dict(Scenario=group, Codec=codec, RawDemandMS=raw['ApplicationUS']/1000,
            CodecDemandMS=comp['ApplicationUS']/1000,
            RawPrefetchMS=raw_pref['ApplicationUS']/1000 if prefetch else None,
            CodecPrefetchMS=comp_pref['ApplicationUS']/1000 if prefetch else None,
            CodecPrefetchVsRawPrefetch=raw_pref['ApplicationUS']/comp_pref['ApplicationUS'] if prefetch else None,
            CodecPrefetchSpeedup=comp['ApplicationUS']/comp_pref['ApplicationUS'] if prefetch else None))
    for filename, rows in [('comparisons.csv',comparisons),('costs.csv',costs)]:
        with (out/filename).open('w',newline='') as f:
            writer=csv.DictWriter(f,fieldnames=rows[0].keys()); writer.writeheader();writer.writerows(rows)
    summary=dict(Protocol='gpu-demand-paging-v3',SourceSealsChecked=len(seals),Cases=cases,
                 Comparisons=comparisons,Scenarios=summaries)
    (out/'summary.json').write_text(json.dumps(summary,indent=2)+'\n')
    print(f'Validated {len(cases)} configurations and {len(seals)} source seals; {len(comparisons)} comparisons')
    return summary


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--out',type=Path,default=ROOT/'benchmarks/phase2/large-results')
    analyze(parser.parse_args().out)
