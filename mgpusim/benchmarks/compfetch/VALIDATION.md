# Validation and implementation record

Recorded on **9 October 2026** on macOS/ARM64 with Go 1.24.2. The project branch
is `feature/opencl-compression-codecs`. This extends the linked MGPUSim v3.0.0 /
Akita v3.0.0-alpha.31 baseline without changing either Go module version or Akita
source. Tests run the actual local replacement in `mgpusim/go.mod`.

## What was implemented

Twenty-four OpenCL entry points implement twelve compression/decompression pairs,
with bounded fixed-slot chunk buffers, per-chunk status and output length,
caller-owned global scratch, arbitrary byte tails, and deterministic encoding.
The host API exposes code objects and arguments for later queue integration. The
sample allocates device buffers, runs both kernels, copies outputs, and verifies
losslessness byte for byte. It reports actual encoded sizes and simulated launch
intervals. No algorithm uses a CPU encoder to supply simulated output.

The [format specification](FORMATS.md) identifies custom profiles and externally
compatible raw formats. GDeflate emits fixed-Huffman pages and accepts stored,
fixed, and dynamic-Huffman pages. Cascaded uses one RLE stage and one delta stage.
C-Pack+Z uses a documented zero-run extension. All kernels process one chunk per
work-item; no within-chunk cooperative optimization is claimed.

## Simulator changes required by generated code

These changes are shared functional/timing correctness support, not compression
hardware or a codec performance model:

- Added missing SOP2 `s_or_b32` and `s_orn2_b64`; SOPK signed equality, unsigned
  greater/less comparisons, and signed-immediate addition; SOPC unsigned
  greater-or-equal comparison.
- Added `v_ffbh_u32`, 16-bit reverse left shift, unsigned 16-bit comparisons,
  64-bit equality/inequality comparisons, e64 32-bit reverse left shift, signed
  and unsigned bitfield extraction, 64-bit logical right shift, and bit alignment.
- Corrected masking of 64-bit shift counts in existing left/arithmetic-right
  operations. Bits outside the low six must not turn a valid shift into zero.
- Added e64 `v_readlane_b32` / `v_writelane_b32`, including scalar destination
  decoding, two-source metadata, and register commits that ignore EXEC as required.
  The compiler uses these for SGPR spills into VGPR lanes in GDeflate decoding;
  they do not require unsupported private-memory scratch.
- Added functional byte stores and three-dword loads. Timing byte stores now
  update only the low byte and its dirty-mask position. Timing unsigned-halfword
  loads now return both bytes with zero extension.
- Fixed timing `s_nop` execution to advance PC after its encoded cycle delay.
  Compiler-inserted hazard NOPs otherwise repeated indefinitely.
- Released the fetch arbiter's read lock when skipping a wavefront. The old
  early-continue path accumulated reader locks during long runs.

Focused tests cover signed/unsigned boundaries, masked lanes, shift masks,
register commit behavior, decoder operand types, byte write masks, halfword
loads, NOP progress/delay, and skipped-wavefront lock release. Existing component
tests and the complete MGPUSim Go suite pass with these changes.

The kernel source also places a global-memory fence between loading an LZ hash
candidate and overwriting that hash entry. This prevents the store from overtaking
its preceding load in the current timing memory hierarchy. It is an executed
OpenCL fence, so its cost remains in measured kernel time. It does not make
MGPUSim's entire memory model equivalent to physical GPU hardware.

## Checks performed

1. **All-package Go tests:** `go test ./...` from `mgpusim/` passes. The ordinary
   codec test checks all 24 code-object symbols and rejects private scratch.
   Functional and timing integration are opt-in to keep routine tests short.
2. **Native kernel-source tests:** all twelve codecs round-trip six data patterns
   at 24 sizes from zero through 65536 bytes (1728 combinations). The suite also
   checks tight capacities, truncated streams, random malformed streams, output
   canaries, and a known RLE byte stream. These compile the actual OpenCL scalar
   source as C; they are not a substitute for GPU instruction simulation.
3. **ASan/UBSan:** 4680 source-level round trips and 11000 malformed decode attempts
   complete without sanitizer findings. Tested lengths include every value from
   0 through 128 and the maximum 65536, with zeros, random bytes, and runs.
4. **Independent interoperability:** LZ4 and Snappy encode/decode in both directions
   against external libraries; bitshuffle ordering matches the external transform
   with four-byte elements and the same block size. GDeflate interoperates in both
   directions with NVIDIA/libdeflate, including stored, fixed, and dynamic blocks,
   long matches, empty pages, and 64 KiB data. See the precise matrix in
   [test_interop.py](tests/test_interop.py).
5. **MGPUSim functional execution:** seven unequal chunks per codec include empty
   input, one-/three-byte tails, zeros, random bytes, repeated text, and a random
   4 KiB page in one launch. All twelve pairs verify. Nineteen checked-in external
   streams test LZ4, Snappy, and GDeflate decoding. The last fixture is a
   hand-constructed literal-only dynamic GDeflate page with an empty distance
   tree, independently checked by NVIDIA's decoder.
6. **MGPUSim timing execution:** all twelve pairs verify on simulated GPU 2 of a
   two-GPU platform, with three mixed chunks (129 random bytes, 128 repeated bytes,
   and 128 zero bytes). A separate GPU-1 sample also verifies two 128-byte ramp
   chunks for every codec and reports positive compression/decompression times.
7. **Actual GPU-produced streams:** the sample's 24 dumped encoded chunks (all
   codecs, two 1024-byte text chunks each) decode using the native kernel source;
   standard raw formats additionally pass independent external decoders/transform
   checks. See [check_dump.py](tests/check_dump.py).
8. **Unrelated baseline regression:** the existing standalone two-GPU FIR timing
   example verifies at length 1024, using local Akita. Workload end is
   `0.000012559000 s`; verification-copy interval is `0.000000872000 s`; final time
   is `0.000013431000 s`, matching the earlier linked-v3 baseline.

These are correctness and smoke checks, not a hardware calibration, a corpus
study, an exhaustive fuzzer, or an application speedup result. Decoder corruption
checks do not replace checksums or an original-length check.

## Reproduce

From `mgpusim/` (use a writable Go cache in restricted environments):

```bash
export GOCACHE=/tmp/compfetch-go-cache
go test ./...
COMPFETCH_GPU_TEST=1 COMPFETCH_TIMING_TEST=1 \
  go test ./benchmarks/compfetch -v -count=1 -timeout 3m
python3 benchmarks/compfetch/tests/test_native.py
clang -O1 -g -fsanitize=address,undefined \
  benchmarks/compfetch/tests/sanitize.c -o /tmp/cf-sanitize
/tmp/cf-sanitize
go run ./samples/compfetch -codec all -mode timing -chunk-size 128 -chunks 2
go run ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024
```

Independent checks require optional host libraries; simulator users do not need
these dependencies. Tested versions: `lz4==4.4.5`, `python-snappy==0.7.3`,
`cramjam==2.13.0`, `bitshuffle==0.5.2`, and `numpy==2.5.3`. NVIDIA/libdeflate was
built at commit `8ba9502fb30d2bf728592d121f0d402e40c8cb05`. The Python harness uses
its raw-page `_compress_ex` interface, using level 0 for inputs shorter than four
bytes because the upstream match-finder entry point bypasses the small-input
guard. Larger inputs exercise levels 0, 1, 6, and 12.

Example optional setup (adjust the shared-library suffix for your host):

```bash
python3 -m pip install --target /tmp/compfetch-oracles \
  lz4==4.4.5 python-snappy==0.7.3 cramjam==2.13.0 bitshuffle==0.5.2 numpy==2.5.3
git clone https://github.com/NVIDIA/libdeflate.git /tmp/compfetch-libdeflate
git -C /tmp/compfetch-libdeflate checkout 8ba9502fb30d2bf728592d121f0d402e40c8cb05
# In that checkout, build libdeflate.dylib on macOS or libdeflate.so on Linux.
make -C /tmp/compfetch-libdeflate -j4 libdeflate.dylib
export PYTHONPATH=/tmp/compfetch-oracles
export GDEFLATE_LIBRARY=/tmp/compfetch-libdeflate/libdeflate.dylib
python3 benchmarks/compfetch/tests/test_interop.py
python3 benchmarks/compfetch/tests/generate_fixtures.py
go run ./samples/compfetch -codec all -pattern text -chunk-size 1024 -chunks 2 \
  -dump-dir /tmp/compfetch-final-dump
python3 benchmarks/compfetch/tests/check_dump.py /tmp/compfetch-final-dump
```

No external codec source is vendored into the simulator runtime. The fixture file
records its source libraries and can be used by the Go test without installing
them. Regenerate it only deliberately, with the stated versions.

## Build artifact

Compiler: ROCm 3.8 `clang-ocl` / LLVM 11, `gfx803`, legacy HSA v2. Docker image
`rocm/dev-ubuntu-20.04:3.8` used locally has digest
`sha256:788b88873e18d83b3abe80a324ec106b598c7c1a949ff7fec35e295b6e6e9748`.
The image runs as `linux/amd64` on this ARM64 host. See [build.sh](build.sh) for the
complete flags. No physical GPU is used in validation.

The checked code object's SHA-256 is
`e2fbd6e898e85eaa2947a32d513bbc9af6dc1c641841912522af50aeb548493d`.
Rebuilding after source/flag changes requires rerunning the ABI and execution
checks. All currently embedded kernels have zero private-segment bytes.

## What this does not establish

The work implements codecs only. It does not establish compression/decompression
overlap, useful prefetch slack, adaptive selection quality, compressed link
traffic, foreground interference, multi-GPU application speedup, or an optimal
codec implementation. GPU-2 validation checks placement/execution on the second
device, not a source-to-destination compressed migration. MGPUSim's timing model
has approximations; these tested fixes do not make its complete ISA/memory model
hardware-accurate. Treat these kernels as an explicit reference implementation
and report their profile and mapping when using their measurements.
