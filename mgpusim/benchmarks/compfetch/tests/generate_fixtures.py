#!/usr/bin/env python3
"""Regenerate independent decode fixtures; uses test_interop dependencies."""
import base64
import json
from pathlib import Path
import random
import struct
import lz4.block
import snappy
from test_interop import GDeflate

ref=GDeflate()
rows=[]
def add(codec,label,data,packed):
    rows.append(dict(codec=codec,label=label,
                     input=base64.b64encode(data).decode(),encoded=base64.b64encode(packed).decode()))

cases={"empty":b"", "text":b"abcabcd "*64,
       "ramp":b"".join(struct.pack("<I",i) for i in range(1024)),
       "random":random.Random(54).randbytes(513)}
for label,data in cases.items():
    add("lz4",label,data,lz4.block.compress(data,store_size=False))
    add("snappy",label,data,snappy.compress(data))
    for level in ([0] if not data else [0,6,12]):
        packed=ref.encode(data,level)
        add("gdeflate",f"{label}-level{level}-block{(packed[0]>>1)&3}",data,packed)

# Hand-constructed dynamic page with one literal and an empty distance tree.
# Bits follow the published format; NVIDIA's decoder independently verifies it.
def literal_only_page():
    out=bytearray(128)
    buffers=[0]*32; used=[0]*32; available=[32]*32
    current=list(range(0,128,4)); following=[None]*32
    def put(lane,value,width):
        buffers[lane]|=value<<used[lane];used[lane]+=width;available[lane]-=width
        if used[lane]>=32:
            struct.pack_into("<I",out,current[lane],buffers[lane]&0xffffffff)
            buffers[lane]>>=32;used[lane]-=32;current[lane]=following[lane];following[lane]=None
        if available[lane]<32 and following[lane] is None:
            following[lane]=len(out);out.extend(bytes(4));available[lane]+=32
    put(0,5,3) # final dynamic block
    put(0,14<<10,14) # 257 literal/length codes, 1 distance code, 18 precode lengths
    for i in range(18): put(i,int(i in (3,17)),3) # symbols 0 and 1: one bit each
    for i in range(258): put(i%32,int(i in (65,256)),1)
    put(0,0,1) # literal A
    put(1,1,1) # EOB
    for lane in range(32): struct.pack_into("<I",out,current[lane],buffers[lane]&0xffffffff)
    return bytes(out)
packed=literal_only_page()
assert ref.decode(packed,1)==b"A"
add("gdeflate","literal-only-empty-distance-tree",b"A",packed)

path=Path(__file__).resolve().parents[1]/"testdata/interop.json"
path.parent.mkdir(exist_ok=True)
path.write_text(json.dumps({"provenance": {
    "lz4":"python-lz4 4.4.5, raw block", "snappy":"python-snappy 0.7.3 / cramjam 2.13.0, raw stream",
    "gdeflate":"NVIDIA/libdeflate 8ba9502fb30d2bf728592d121f0d402e40c8cb05, raw page"},
    "cases":rows},indent=2)+"\n")
print(f"Wrote {len(rows)} independent fixtures to {path}")
