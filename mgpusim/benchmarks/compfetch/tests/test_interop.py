#!/usr/bin/env python3
"""Independent interoperability checks. Optional dependencies are explicit.

PYTHONPATH=/tmp/compfetch-oracles GDEFLATE_LIBRARY=/path/to/libdeflate.dylib \
    python3 tests/test_interop.py
"""
import ctypes as C
import os
from pathlib import Path
import random
import unittest

import bitshuffle
import lz4.block
import numpy as np
import snappy
from test_native import Native

class Page(C.Structure):
    _fields_=[("data",C.c_void_p),("nbytes",C.c_size_t)]

class GDeflate:
    def __init__(self):
        self.lib=C.CDLL(os.environ["GDEFLATE_LIBRARY"])
        defs={
          "alloc_gdeflate_compressor":([C.c_int],C.c_void_p),
          "alloc_gdeflate_decompressor":([],C.c_void_p),
          "gdeflate_compress_ex":([C.c_void_p,C.POINTER(Page),C.POINTER(Page),C.c_size_t],C.c_size_t),
          "gdeflate_decompress":([C.c_void_p,C.POINTER(Page),C.c_size_t,C.c_void_p,C.c_size_t,C.POINTER(C.c_size_t)],C.c_int),
          "free_gdeflate_compressor":([C.c_void_p],None),
          "free_gdeflate_decompressor":([C.c_void_p],None),
        }
        for name,(args,ret) in defs.items():
            fn=getattr(self.lib,"libdeflate_"+name);fn.argtypes=args;fn.restype=ret;setattr(self,name,fn)
    def encode(self,data,level=6):
        comp=self.alloc_gdeflate_compressor(level)
        try:
            src=C.create_string_buffer(data);source=Page(C.cast(src,C.c_void_p),len(data))
            dst=C.create_string_buffer(2*65536+4096);page=Page(C.cast(dst,C.c_void_p),len(dst))
            count=self.gdeflate_compress_ex(comp,C.byref(source),C.byref(page),1)
            assert count==1 and page.nbytes
            return bytes(dst[:page.nbytes])
        finally: self.free_gdeflate_compressor(comp)
    def decode(self,data,size):
        dec=self.alloc_gdeflate_decompressor()
        try:
            src=C.create_string_buffer(data);dst=C.create_string_buffer(max(1,size));actual=C.c_size_t()
            page=Page(C.cast(src,C.c_void_p),len(data))
            status=self.gdeflate_decompress(dec,C.byref(page),1,dst,size,C.byref(actual))
            assert status==0,(status,len(data),size)
            assert actual.value==size
            return bytes(dst[:actual.value])
        finally: self.free_gdeflate_decompressor(dec)

class Interop(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.native=Native()
    def cases(self):
        rng=random.Random(135)
        for n in [0,1,3,31,32,127,128,129,4096,65536]:
            for data in [bytes(n),rng.randbytes(n),(b"abracadabra "*((n+11)//12))[:n],
                         np.arange((n+3)//4,dtype="<u4").tobytes()[:n]]: yield data
    def test_lz4_snappy_both_directions(self):
        for data in self.cases():
            for name,encode,decode in [
                ("lz4",lambda d:lz4.block.compress(d,store_size=False),lambda d:lz4.block.decompress(d,uncompressed_size=len(data))),
                ("snappy",snappy.compress,snappy.decompress)]:
                with self.subTest(codec=name,n=len(data),head=data[:8]):
                    status,ours=self.native.run(name,data);self.assertEqual(status,0)
                    self.assertEqual(decode(ours),data)
                    status,decoded=self.native.run(name,encode(data),True,max(1,len(data)))
                    self.assertEqual((status,decoded),(0,data))
    def test_bitshuffle_transform(self):
        for data in self.cases():
            n=len(data)//32*32
            ref=bitshuffle.bitshuffle(np.frombuffer(data[:n],dtype="<u4"),max(8,n//4)).tobytes()+data[n:] if n else data
            status,ours=self.native.run("bitshuffle_lz4",data);self.assertEqual(status,0)
            self.assertEqual(lz4.block.decompress(ours,uncompressed_size=len(data)),ref)
            packed=lz4.block.compress(ref,store_size=False)
            self.assertEqual(self.native.run("bitshuffle_lz4",packed,True,max(1,len(data))),(0,data))
    def test_gdeflate_both_directions(self):
        ref=GDeflate()
        for data in self.cases():
            with self.subTest(n=len(data),head=data[:8]):
                status,ours=self.native.run("gdeflate",data);self.assertEqual(status,0)
                self.assertEqual(ref.decode(ours,len(data)),data)
                # Upstream's _ex entry point bypasses its small-input guard;
                # match-finder modes can crash for fewer than four input bytes.
                for level in ([0] if len(data)<4 else [0,1,6,12]):
                    packed=ref.encode(data,level)
                    self.assertEqual(self.native.run("gdeflate",packed,True,max(1,len(data))),(0,data),(level,packed[:8]))

if __name__=="__main__": unittest.main(verbosity=2)
