#!/usr/bin/env python3
"""Validate sample -dump-dir output, including independent standard decoders."""
import sys
from pathlib import Path
import bitshuffle
import lz4.block
import numpy as np
import snappy
from test_native import Native
from test_interop import GDeflate

native=Native()
files=list(Path(sys.argv[1]).glob("*.input"))
assert files,"no input files in dump directory"
for path in sorted(files):
    name=path.stem.rsplit("-",1)[0]
    source=path.read_bytes();packed=path.with_suffix(".encoded").read_bytes()
    assert native.run(name,packed,True,max(1,len(source)))==(0,source),path
    if name=="lz4": assert lz4.block.decompress(packed,uncompressed_size=len(source))==source
    if name=="snappy": assert snappy.decompress(packed)==source
    if name=="gdeflate": assert GDeflate().decode(packed,len(source))==source
    if name=="bitshuffle_lz4":
        size=len(source)//32*32
        transformed=bitshuffle.bitshuffle(np.frombuffer(source[:size],dtype="<u4"),max(8,size//4)).tobytes()+source[size:] if size else source
        assert lz4.block.decompress(packed,uncompressed_size=len(source))==transformed
print(f"Validated {len(files)} GPU-produced streams; standard codecs also passed independent decoders")
