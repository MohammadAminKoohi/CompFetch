#!/usr/bin/env python3
"""Descriptive statistics only; validate first with libra-trace-check."""
import argparse
import collections
import json
from pathlib import Path


def analyze(path):
    counts=collections.Counter();paths=collections.Counter();cu={};gpus=set();ll_total=0
    for line in Path(path).open():
        r=json.loads(line);counts[r['event_type']]+=1;paths[r['access_path']]+=1;gpus.add(r['gpu_id'])
        key=f"{r['gpu_id']}:{r['sm_id']}"
        x=cu.setdefault(key,dict(cu_name=r['cu_name'],vpns=set(),data_vpns=set(),regions=set(),last_level_misses=0,data_last_level_misses=0,demand_accesses=0,repeated_vpn_accesses=0,access_strides=collections.Counter(),miss_strides=collections.Counter(),last_access=None,last_miss=None,per_path={}))
        x['vpns'].add(r['vpn']);x['regions'].add(r['vpn']//512)
        if r['event_type']=='demand_access':
            x['demand_accesses']+=1
            z=x['per_path'].setdefault(r['access_path'],dict(accesses=0,vpns=set(),strides=collections.Counter(),last=None))
            z['accesses']+=1;z['vpns'].add(r['vpn'])
            if z['last'] is not None:z['strides'][r['vpn']-z['last']]+=1
            z['last']=r['vpn']

            if r['access_path']!='instruction':
                x['data_vpns'].add(r['vpn'])
                if x['last_access'] is not None:
                    stride=r['vpn']-x['last_access'];x['access_strides'][stride]+=1
                    if stride==0:x['repeated_vpn_accesses']+=1
                x['last_access']=r['vpn']
        if r['event_type']=='tlb_miss' and r['source_tlb_level']=='L2':
            ll_total+=1;x['last_level_misses']+=1
            if r['access_path']!='instruction':
                x['data_last_level_misses']+=1
                if x['last_miss'] is not None:x['miss_strides'][r['vpn']-x['last_miss']]+=1
                x['last_miss']=r['vpn']
    for x in cu.values():
        x['unique_vpns']=len(x.pop('vpns'));x['unique_data_vpns']=len(x.pop('data_vpns'));x['regions']=sorted(x['regions']);x['genuine_far_faults']=None
        x.pop('last_access');x.pop('last_miss')
        for z in x['per_path'].values():z['unique_vpns']=len(z.pop('vpns'));z.pop('last')
    return dict(events=sum(counts.values()),event_counts=counts,access_path_counts=paths,gpu_count=len(gpus),cu_count=len(cu),last_level_misses=ll_total,genuine_far_faults=None,far_fault_support='unavailable',per_cu=cu,region_definition='512 physical-translation VPNs = 2 MiB descriptive grouping',prediction_implemented=False)


def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('trace');ap.add_argument('--out');a=ap.parse_args();text=json.dumps(analyze(a.trace),indent=2)+'\n'
    if a.out:Path(a.out).write_text(text)
    else:print(text,end='')

if __name__=='__main__':main()
