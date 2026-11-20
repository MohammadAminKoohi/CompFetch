#!/usr/bin/env python3
"""Independent raw-page interoperability via NVIDIA/libdeflate (test only).

Build upstream commit 8ba9502fb30d2bf728592d121f0d402e40c8cb05 and pass its
shared library with --library or GDEFLATE_LIBRARY. No optional Python packages.
"""
import argparse
import base64
import ctypes as C
import hashlib
import json
import os
from pathlib import Path
import struct


class Page(C.Structure):
    _fields_ = [("data", C.c_void_p), ("nbytes", C.c_size_t)]


class Oracle:
    def __init__(self, path):
        self.lib = C.CDLL(path)
        defs = {
            "alloc_gdeflate_compressor": ([C.c_int], C.c_void_p),
            "alloc_gdeflate_decompressor": ([], C.c_void_p),
            "gdeflate_compress_ex": ([C.c_void_p, C.POINTER(Page), C.POINTER(Page), C.c_size_t], C.c_size_t),
            "gdeflate_decompress": ([C.c_void_p, C.POINTER(Page), C.c_size_t, C.c_void_p, C.c_size_t, C.POINTER(C.c_size_t)], C.c_int),
            "free_gdeflate_compressor": ([C.c_void_p], None),
            "free_gdeflate_decompressor": ([C.c_void_p], None),
        }
        for name, (args, ret) in defs.items():
            fn = getattr(self.lib, "libdeflate_" + name)
            fn.argtypes, fn.restype = args, ret
            setattr(self, name, fn)

    def encode(self, data, level):
        state = self.alloc_gdeflate_compressor(level)
        try:
            src, dst = C.create_string_buffer(data), C.create_string_buffer(135168)
            source = Page(C.cast(src, C.c_void_p), len(data))
            output = Page(C.cast(dst, C.c_void_p), len(dst))
            assert self.gdeflate_compress_ex(state, C.byref(source), C.byref(output), 1) == 1
            return bytes(dst[:output.nbytes])
        finally:
            self.free_gdeflate_compressor(state)

    def decode(self, data, size):
        state = self.alloc_gdeflate_decompressor()
        try:
            src, dst, actual = C.create_string_buffer(data), C.create_string_buffer(max(1, size)), C.c_size_t()
            page = Page(C.cast(src, C.c_void_p), len(data))
            status = self.gdeflate_decompress(state, C.byref(page), 1, dst, size, C.byref(actual))
            assert status == 0 and actual.value == size, (status, actual.value, size)
            return bytes(dst[:size])
        finally:
            self.free_gdeflate_decompressor(state)


class PacketWriter:
    """Small fixture constructor; output is independently validated by Oracle."""
    def __init__(self):
        self.out = bytearray(128)
        self.buf, self.used, self.free = [0]*32, [0]*32, [32]*32
        self.slot, self.next = list(range(0, 128, 4)), [None]*32

    def put(self, lane, value, width):
        self.buf[lane] |= value << self.used[lane]
        self.used[lane] += width
        self.free[lane] -= width
        if self.used[lane] >= 32:
            struct.pack_into("<I", self.out, self.slot[lane], self.buf[lane] & 0xffffffff)
            self.buf[lane] >>= 32
            self.used[lane] -= 32
            self.slot[lane], self.next[lane] = self.next[lane], None
        if self.free[lane] < 32 and self.next[lane] is None:
            self.next[lane] = len(self.out)
            self.out.extend(bytes(4))
            self.free[lane] += 32

    def finish(self):
        for i in range(32):
            struct.pack_into("<I", self.out, self.slot[i], self.buf[i] & 0xffffffff)
        return bytes(self.out)


def empty_distance_page(size):
    w = PacketWriter()
    w.put(0, 5, 3)
    w.put(0, 14 << 10, 14)
    for i in range(18):
        w.put(i, int(i in (3, 17)), 3)
    for i in range(258):
        w.put(i % 32, int(i in (65, 256)), 1)
    for i in range(size):
        w.put(i % 32, 0, 1)
    w.put(size % 32, 1, 1)
    return w.finish()


def multiblock_page(data):
    w = PacketWriter()
    for block in range(2):
        w.put(0, 2 + int(block == 1), 3)
        part = data[block*8192:(block+1)*8192]
        for i, v in enumerate(part):
            code, n = (48+v, 8) if v < 144 else (400+v-144, 9)
            rev = int(f"{code:0{n}b}"[::-1], 2)
            w.put(i % 32, rev, n)
        w.put(len(part) % 32, 0, 7)
    return w.finish()


def generate(ref, inputs, output):
    rows = []

    def add(name, data, encoded, origin):
        assert ref.decode(encoded, len(data)) == data
        rows.append(dict(name=name, source=origin, size=len(data), block_type=(encoded[0] >> 1) & 3,
                         input=base64.b64encode(data).decode(), encoded=base64.b64encode(encoded).decode(),
                         input_sha256=hashlib.sha256(data).hexdigest()))

    for path in sorted(inputs.glob("[A-F]_*.bin")):
        page = path.read_bytes()
        assert len(page) == 65536
        for i in range(4):
            data = page[i*16384:(i+1)*16384]
            add(path.stem+f"/sub{i}/level6", data, ref.encode(data, 6), "NVIDIA/libdeflate level6")
    zero = bytes(16384)
    add("stored-zero", zero, ref.encode(zero, 0), "NVIDIA/libdeflate level0")
    add("long-match-zero", zero, ref.encode(zero, 1), "NVIDIA/libdeflate level1")
    add("dynamic-empty-distance", b"A"*16384, empty_distance_page(16384), "format fixture, NVIDIA decoder verified")
    multi = bytes(range(256))*64
    add("two-fixed-blocks", multi, multiblock_page(multi), "format fixture, NVIDIA decoder verified")
    add("full64K-long-match", bytes(65536), ref.encode(bytes(65536), 6), "NVIDIA/libdeflate level6")
    assert {0, 1, 2}.issubset({r["block_type"] for r in rows})
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(dict(upstream="NVIDIA/libdeflate 8ba9502fb30d2bf728592d121f0d402e40c8cb05",
                                      format="raw GDeflate page", cases=rows), indent=2)+"\n")
    print(f"Generated {len(rows)} independently verified fixtures")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--library", default=os.environ.get("GDEFLATE_LIBRARY"))
    p.add_argument("--generate", type=Path)
    p.add_argument("--inputs", type=Path, default=Path("compression/results"))
    p.add_argument("--check-dir", type=Path)
    a = p.parse_args()
    if not a.library:
        p.error("--library or GDEFLATE_LIBRARY is required")
    ref = Oracle(a.library)
    if a.generate:
        generate(ref, a.inputs, a.generate)
    if a.check_dir:
        pairs = sorted(a.check_dir.glob("*.gdeflate"))
        assert pairs, "no encoded pairs"
        for path in pairs:
            source = path.with_suffix(".bin").read_bytes()
            assert ref.decode(path.read_bytes(), len(source)) == source, path.name
        print(f"NVIDIA decoder verified {len(pairs)} encoder outputs")


if __name__ == "__main__":
    main()
