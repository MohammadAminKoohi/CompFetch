# CompFetch: lossless OpenCL codec kernels

This package implements compression **and decompression** for all twelve requested
algorithms: RAW, BDI, BPC, FPC, C-Pack+Z, RLE, Delta + Bitpacking, Cascaded, LZ4,
Snappy, GDeflate, and Bitshuffle + LZ4. The source compiles into real AMD GCN
instructions that MGPUSim executes against the sibling Akita module.

The implementation is the codec layer for **Adaptive Compression-Aware Prefetching
for Multi-GPU Systems**. Profiling, adaptive selection, background scheduling,
prefetch prediction, compressed inter-GPU transport, and application integration
remain future work. No controller-side compression latency or fabricated
compression ratio replaces kernel execution.

**Research qualification:** these are deterministic reference kernels, with one
work-item processing an entire chunk sequentially and independent chunks running
in parallel. They are useful for correctness, integration, and initial simulator
experiments. They are not implementations of nvCOMP's optimized cooperative GPU
algorithms. In particular, GDeflate's 32 logical streams are processed by one
work-item, and its encoder uses fixed Huffman codes. Timing results describe these
particular kernels and this simulator, not the best attainable GPU codec speed.

Read [FORMATS.md](FORMATS.md) for exact codec profiles and byte layouts, and
[VALIDATION.md](VALIDATION.md) for checks, simulator fixes, and reproducibility.

## Run the kernels

From the `mgpusim` module directory:

```bash
go run ./samples/compfetch -codec all -mode emu -pattern ramp -chunk-size 256
go run ./samples/compfetch -codec all -mode timing -pattern ramp -chunk-size 128 -chunks 2
go run ./samples/compfetch -codec gdeflate -mode timing -device 2 -pattern text
go run ./samples/compfetch -codec lz4 -dump-dir /tmp/compfetch-output
```

Codec names are `raw`, `bdi`, `bpc`, `fpc`, `cpackz`, `rle`, `delta`, `cascaded`,
`lz4`, `snappy`, `gdeflate`, and `bitshuffle_lz4`. `-codec all` runs each in order.
Patterns are `zeros`, `random`, `ramp`, `runs`, and `text`. Input generation is
deterministic. `-chunks` accepts 1–256, `-chunk-size` accepts 0–65536 bytes, and
`-device` selects a simulated GPU by its 1-based ID. The harness creates enough
GPUs for that ID; selecting GPU 2 does not itself migrate data from GPU 1.

Every successful line includes `verified=true`, original byte count, and the
actual device-produced encoded byte count. Timing mode also reports seconds
around each blocking kernel launch. These intervals include launch/dispatch and
completion overhead but exclude the initial host upload and final verification
downloads. They are not isolated ALU execution times. Emulation mode deliberately
does not report its synthetic times as codec latency.

The optional dump contains `<codec>-<chunk>.input` and `.encoded` files. Encoded
length includes the codec's headers; it excludes unused fixed-slot capacity,
scratch memory, and the external size/status arrays. Compression ratio can be
computed as original bytes / encoded bytes for nonempty input. A codec may
expand the data. The harness does not silently choose RAW when that happens.

## Source map

- [kernels/common.clh](kernels/common.clh): bounded bit I/O, little-endian word
  access, zigzag/LEB128 helpers, status values, and shared kernel entry-point ABI.
- [kernels/basic.clh](kernels/basic.clh): RAW, byte RLE, word Delta + Bitpacking,
  and the specified Cascaded pipeline.
- [kernels/patterns.clh](kernels/patterns.clh): BDI mode selection, FPC patterns,
  C-Pack dictionary and zero runs, and BPC delta/plane transforms.
- [kernels/lz.clh](kernels/lz.clh): greedy match finding, raw LZ4 and Snappy
  streams, and the four-byte-element bitshuffle transform.
- [kernels/gdeflate.clh](kernels/gdeflate.clh): GDeflate packet interleaving,
  fixed-Huffman encoder, canonical Huffman tables, and deferred-match decoder.
- [kernels/codecs.cl](kernels/codecs.cl): expands 24 named OpenCL entry points.
- [build.sh](build.sh): pinned-toolchain build command; [kernels.hsaco](kernels.hsaco)
  is the embedded executable code object.
- [codec.go](codec.go): `Kernel`, `Args`, ABI constants, and `RoundTrip` harness.
- [../../samples/compfetch/main.go](../../samples/compfetch/main.go): executable
  sample, deterministic inputs, GPU choice, output reporting, and optional dumps.
- [codec_test.go](codec_test.go): ABI checks, functional execution, independent
  decode fixtures, and opt-in timing execution on GPU 2.
- [tests/test_native.py](tests/test_native.py): compiles the same kernel source
  as C and checks boundaries, tails, capacity failures, corruption, and canaries.
- [tests/test_interop.py](tests/test_interop.py): independent codec libraries
  validate both encoding and decoding; includes bitshuffle transform comparison.
- [tests/sanitize.c](tests/sanitize.c): AddressSanitizer/UBSan stress harness.
- [tests/generate_fixtures.py](tests/generate_fixtures.py) and
  [testdata/interop.json](testdata/interop.json): reproducible external streams
  and their provenance; Go integration tests require no external codec library.

## Device interface

Each codec exports `<name>_compress` and `<name>_decompress` with the same arguments:

```c
__kernel void codec_compress(
    const __global uchar *input, __global uchar *output,
    const __global uint *input_sizes, __global uint *output_sizes,
    __global uint *status, __global uint *workspace,
    uint src_stride, uint dst_stride, uint scratch_stride, uint chunks);
```

Work-item `i` reads `input + i*src_stride` for `input_sizes[i]` bytes. It writes
its encoded or decoded bytes at `output + i*dst_stride`, reports the length in
`output_sizes[i]`, and uses only its own scratch slot. There are no inter-chunk
references. `input_sizes` always contains the actual length, not the stride.

Callers must allocate all pointers and complete arrays for `chunks` entries;
the kernels cannot verify device allocation sizes. Input, output, metadata, and
workspace allocations must not overlap. Use aligned allocations, a 1D launch,
and zero hidden global offsets. The supplied harness uses local size 64 and
rounds global size up to a multiple of 64; excess work-items return immediately.

ABI limits and allocation rules:

- `chunks`: 1–256 for the host harness; the kernel rejects values above 256.
- Original chunk: at most 65536 bytes, including arbitrary non-word-aligned tails.
- `src_stride` and `dst_stride`: multiples of four, at most 132096 bytes;
  destination stride must be nonzero. Input length must fit its source slot.
- `scratch_stride`: exactly `ScratchBytes = 589824` bytes per chunk. This
  deliberately conservative common reservation covers every codec. Most codecs
  use much less; unused reserved memory does not generate traffic, but allocation
  footprint matters. The source does not use large private arrays or GPU scratch
  spills. The host checks the code object's private-segment requirement.
- A safe encoder allocation is `dst_stride = 2*align4(max(1,max_input))+1024`.
  Decode into `align4(max(1,max_original))` per chunk. This is the harness policy,
  not a requirement to transfer the entire padded slot across GPUs.
- Success is status `0`; `1` is insufficient capacity, `2` is a corrupt/truncated
  stream, and `3` is an invalid ABI/input argument. Some decode bounds failures
  use the corrupt-stream status. Every failure publishes output length zero.
  Partial destination writes may already have occurred; discard them on failure.

Carry the original length, codec ID/profile version, and encoded length alongside
each future migration. RAW, LZ4, Bitshuffle+LZ4, and GDeflate do not contain this
complete metadata in their raw payload. Always compare decoded length with the
expected original length. None of these profiles adds a checksum: corrupted data
can be syntactically valid and decode to different bytes.

## Integrate into a later runtime

`Kernel(name, decode)` returns the loaded `*insts.HsaCo`; `Args` matches the explicit
arguments followed by the three legacy hidden global offsets. For an existing
context and buffers:

```go
k, err := compfetch.Kernel("bdi", false)
if err != nil { return err }
args := compfetch.Args{
    Input: source, Output: packed, InputSizes: inputLengths,
    OutputSizes: encodedLengths, Status: encodeStatus, Workspace: scratch,
    SrcStride: inputStride, DstStride: encodedStride,
    ScratchStride: compfetch.ScratchBytes, Chunks: chunks,
}
driver.EnqueueLaunchKernel(queue, k,
    [3]uint32{(chunks+63)/64*64, 1, 1}, [3]uint16{64, 1, 1}, &args)
```

Here `driver` is your existing `*driver.Driver`; the buffer names are application
allocations, not supplied globals. Drain/synchronize before consuming encoded
lengths or data. For decompression select the matching decoder and reverse the
source/destination roles. Preserve buffer lifetimes and scratch ownership across
queued work. [RoundTrip](codec.go) is a complete working allocation/launch example.

To implement the paper's next stages, schedule compression on the source GPU,
transfer the real encoded prefix and metadata, launch decompression on the
destination, and establish completion before consumption. The present harness
performs sequential round trips on one selected device. It does not establish
overlap, contend with a foreground workload, or measure compressed fabric traffic.

## Build and test

The workspace baseline is MGPUSim **v3.0.0** plus local Akita
**v3.0.0-alpha.31**, selected by `replace ... => ../akita` in MGPUSim's `go.mod`.
The simulator compatibility changes described in [VALIDATION.md](VALIDATION.md)
are also required; copying only the HSACO into an unmodified v3 release is not
sufficient. Akita's source and the module versions were not changed by this work.

The checked-in code object runs without a GPU, OpenCL runtime, or installed ROCm.
Rebuilding requires ROCm 3.8 `clang-ocl` and targets `gfx803`, HSA code object v2:

```bash
# From workspace root; Docker must be running and the image installed.
bash mgpusim/benchmarks/compfetch/build.sh --docker
# Or use a local compatible installation:
CLANG_OCL=/opt/rocm/bin/clang-ocl bash mgpusim/benchmarks/compfetch/build.sh
```

The build uses `-O2 -fno-unroll-loops -mno-code-object-v3` and disables the SDWA
peephole pass. Unrolling caused private spills in GDeflate, which this simulator
does not support; SDWA signed operand forms also exceed its decoder coverage.
Changing compiler version or flags requires rerunning ABI, functional, and
timing checks. The LZ hash insertion includes a global-memory fence to keep a
candidate load ahead of the following store in the simulator's memory hierarchy.

From `mgpusim/`:

```bash
go test ./...
COMPFETCH_GPU_TEST=1 COMPFETCH_TIMING_TEST=1 \
  go test ./benchmarks/compfetch -v -count=1 -timeout 3m
python3 benchmarks/compfetch/tests/test_native.py
clang -O1 -g -fsanitize=address,undefined \
  benchmarks/compfetch/tests/sanitize.c -o /tmp/cf-sanitize
/tmp/cf-sanitize
```

Set a writable `GOCACHE` if necessary. Independent library setup and exact checked
versions are in [VALIDATION.md](VALIDATION.md). Performance and scientific claims
must state chunk size, profile, work-item mapping, scratch allocation, compiler
flags, simulator changes, foreground interference, and what the timed interval
contains. Compression ratio alone does not establish an end-to-end benefit.
