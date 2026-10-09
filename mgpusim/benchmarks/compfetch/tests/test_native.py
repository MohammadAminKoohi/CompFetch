#!/usr/bin/env python3
"""Exercise the actual OpenCL C algorithm source as native C, including canaries.

This is not GPU validation; see the Go integration tests and sample for that.
"""
import ctypes as C
import os
from pathlib import Path
import random
import struct
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
NAMES = ["raw", "bdi", "bpc", "fpc", "cpackz", "rle", "delta", "cascaded", "lz4", "snappy", "gdeflate", "bitshuffle_lz4"]
SCRATCH = 65536 + 8*65536

class Native:
    def __init__(self):
        self.tmp = tempfile.TemporaryDirectory(prefix="compfetch-native-")
        path = Path(self.tmp.name)/"codecs.dylib"
        subprocess.run([os.environ.get("CC", "clang"), "-std=c11", "-O2", "-shared", "-fPIC",
                        str(ROOT/"tests/native.c"), "-o", str(path)], check=True)
        self.lib = C.CDLL(str(path))
        self.scratch = (C.c_uint32*(SCRATCH//4))()

    def run(self, name, source, decode=False, capacity=None):
        capacity = (max(1, capacity if capacity is not None else 2*len(source)+1024)+3)&~3
        src_stride = (max(1,len(source))+3)&~3
        src = (C.c_ubyte*src_stride)(*source)
        out = (C.c_ubyte*(capacity+64))(*([0xA5]*(capacity+64)))
        out_ptr = C.cast(C.byref(out,32), C.POINTER(C.c_ubyte))
        ins, outs, status = C.c_uint32(len(source)), C.c_uint32(), C.c_uint32()
        fn = getattr(self.lib,name+("_decompress" if decode else "_compress"))
        fn(src,out_ptr,C.byref(ins),C.byref(outs),C.byref(status),self.scratch,
           C.c_uint32(src_stride),C.c_uint32(capacity),C.c_uint32(SCRATCH),C.c_uint32(1))
        assert bytes(out[:32])==b"\xa5"*32, "underwrite"
        assert bytes(out[capacity+32:])==b"\xa5"*32, "overwrite"
        assert outs.value<=capacity, "invalid output size"
        return status.value,bytes(out[32:32+outs.value])

class Codecs(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.native=Native()

    def test_roundtrips(self):
        rng=random.Random(314159)
        for size in [0,1,2,3,4,7,8,15,16,31,32,63,64,65,127,128,129,255,256,511,1024,4096,65535,65536]:
            cases=[bytes(size),b"\xff"*size,rng.randbytes(size),
                   (b"CompFetch lossless GPU compression. "*((size+34)//35))[:size],
                   b"".join(struct.pack("<I",(i*3)&0xffffffff) for i in range((size+3)//4))[:size],
                   b"".join(struct.pack("<I",[0,0xffffffff,0x80000000,0x7fffffff][i%4]) for i in range((size+3)//4))[:size]]
            for name in NAMES:
                for data in cases:
                    with self.subTest(codec=name,size=size,head=data[:8]):
                        status,packed=self.native.run(name,data);self.assertEqual(status,0)
                        status,decoded=self.native.run(name,packed,True,max(1,size))
                        self.assertEqual(status,0);self.assertEqual(decoded,data)

    def test_capacity(self):
        data=random.Random(42).randbytes(256)
        for name in NAMES:
            with self.subTest(codec=name):
                status,_=self.native.run(name,data,capacity=1);self.assertNotEqual(status,0)
                status,packed=self.native.run(name,data);self.assertEqual(status,0)
                status,_=self.native.run(name,packed,True,1);self.assertNotEqual(status,0)

    def test_malformed_and_truncated(self):
        rng=random.Random(17)
        for name in NAMES:
            if name=="raw": continue
            status,packed=self.native.run(name,bytes(128)); self.assertEqual(status,0)
            for end in range(len(packed)):
                status,partial=self.native.run(name,packed[:end],True,128)
                # Raw LZ4 has no original-size field: a literal-only prefix
                # can itself be a valid shorter block. The caller checks length.
                if name in ("lz4","bitshuffle_lz4") and status==0:
                    self.assertNotEqual(len(partial),128)
                else: self.assertNotEqual(status,0,(name,end))
            # Corruption need not be detectable without a checksum, but must be bounded.
            for _ in range(50): self.native.run(name,rng.randbytes(rng.randrange(1,300)),True,256)

    def test_rle_known_stream(self):
        self.assertEqual(self.native.run("rle",b"AAAAABBC"),(0,b"\x08\0\0\0\x05A\x02B\x01C"))

if __name__=="__main__": unittest.main(verbosity=2)
