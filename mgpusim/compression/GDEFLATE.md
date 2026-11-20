# Genuine GDeflate implementation

`gdeflate.go` replaces the earlier 4-KiB DEFLATE-tile surrogate with genuine
raw GDeflate pages. `kernels/gdeflate.clh` executes cooperative gfx803
compression and decompression. No host encoder supplies device output.

Each wave64 owns a contiguous 16-KiB sub-chunk. All 64 lanes perform source
loads, cooperative match finding, histogram work and match copying; the lower
32 lanes own GDeflate's 32 interleaved bit streams. A four-wavefront workgroup
still owns the whole 64-KiB page. Every complete 256-byte source load and final
output store produces four 64-byte coalescer transactions with GLC/SLC set.

The format implements decoder-ordered 32-bit packet reservation, canonical
Huffman codes, deferred distance turns, overlapping copies, and GDeflate's
extended length code 285. Encoders produce interoperable raw pages. The Go and
GPU decoders accept stored, fixed-Huffman and dynamic-Huffman blocks, including
multiple blocks and literal-only dynamic trees with no distance codes. This is
the raw page format, rather than DirectStorage's separate tile-stream wrapper.
The 64-byte CMP1/SMP1 page containers continue to provide sub-chunk lengths,
original-data CRC32s and the expansion guard.

## Encoder profiles

- `SIMTReference` / `gdeflate_compress` emits one final fixed-Huffman block.
- `SIMTOptimized` / `gdeflate_dynamic_compress` builds a full byte histogram and
  emits a complete, frequency-selected two-tier dynamic Huffman tree. The two
  most frequent literals use two-bit codes; the remaining 284 literal/length
  symbols use 228 nine-bit and 56 ten-bit codes. Distance codes use five bits.
  Code-length headers use a complete four-bit precode. This bounded profile
  exploits symbol skew without claiming an optimal Huffman tree.

Both GPU profiles use a cooperative bounded match finder: a 2-KiB LDS hash
table per owner, unique-writer elections, word-parallel match extension, and
one selected match per 256-byte mini-block. These mini-blocks are parsing
boundaries inside ONE GDeflate stream; there is no custom mini-block container.
The Go reference uses greedy matching over the whole raw page. Different
parsers can produce different valid compressed bytes and ratios.

The adaptive encoder retains iteration zero across its histogram pass. It
therefore reads 32,512 source bytes per 16-KiB owner: 126 full vector reads,
one sampler line and three continuation lines. This extra work is measured.
Histogram aggregation uses sorting and unique per-bin writers, not free
analytical atomics. Profiling itself still samples only 256 bytes per macro page.

The GPU decoder uses explicit global history scratch, 16,640 bytes per owner
including status space, so all four owners and their Huffman tables fit on the
CU. Deferred matches are replayed in dependency order; all 64 lanes copy each
match in parallel. A final vector pass writes 64 contiguous 256-byte blocks.
Scratch reads/writes, packet traffic, table work and waits remain in the
measured cycles and traffic. Nonzero device status rejects malformed streams,
including cases where unwritten zero output could otherwise appear correct.

These are portable simulator baselines. They do not reproduce nvCOMP's full
match parser, tree optimizer, or hardware-specific performance. The earlier
0.8/3.5 GB/s numbers remain specification targets; use measured lookup rows.

## Decoder bug and regression

The generated canonical-code calculation used:

```
v_subb_u32_e64 v4, s[4:5], v4, v5, s[4:5]
```

The instruction table incorrectly declared `SRC2Width=0`. Decoding dropped the
64-bit borrow-in operand entirely, so the scratchpad's cleared zero replaced
the real mask. This shifted canonical codes by one and produced premature end
markers. `SRC2Width=64` fixes both functional and timing execution without
altering cycle weights or rewriting the kernel arithmetic.

`TestGDeflateBorrowOperand` first reproduced `Src2=nil` from the actual eight
machine-code bytes. It now verifies the two-register aliased input/output pair.
`TestGDeflateBorrowAllLanes` checks borrow bits 0, 31, 32 and 63, both subtraction
directions, and inactive destinations. Emulation of emitted `v_lshrrev_b16`,
`s_bfe_u32` and `s_andn2_b32` also has focused width/mask/SCC tests.

## Independent validation and reproduction

The checked-in fixtures come from NVIDIA/libdeflate commit
`8ba9502fb30d2bf728592d121f0d402e40c8cb05`. They cover all six frozen workloads,
all three block types, long matches, empty distance trees, two-block pages,
and a 64-KiB raw page for the Go decoder. Hand-constructed corner fixtures
were independently accepted by NVIDIA's decoder. No external library is
required for the normal Go tests.

For independent checking in both directions, build that pinned upstream shared
library and set `GDEFLATE_LIBRARY` to its absolute path. The Python verifier uses
only the standard library and ctypes. No external codec source is vendored into
the simulator runtime.

```sh
# From mgpusim/; rebuild only when kernel source changes.
bash compression/kernels/build.sh --docker
go test ./emu ./insts ./timing/cu
GDEFLATE_LIBRARY=/absolute/path/libdeflate.dylib \
  go test -v ./compression/... -count=1 -timeout=30m

# Regenerate fixtures deliberately using the pinned library.
python3 compression/tools/gdeflate_oracle.py \
  --library /absolute/path/libdeflate.dylib \
  --inputs compression/results \
  --generate compression/testdata/gdeflate/fixtures.json

go run ./compression/cmd/simt-characterize -mode all -out compression/results
go run ./compression/cmd/simt-characterize -mode codecs -local 64 \
  -inputs compression/results -out compression/results/fourcu
```

The full validation run passed in both directions: the GPU decoded 28 external
16-KiB fixture cases (four owners each), and NVIDIA's decoder verified 48 actual
GPU-produced streams covering fixed/adaptive profiles and all six workloads.
It also verified 29 Go-encoder outputs. The full compression suite, ISA/CU
tests, high-occupancy regression, and broader driver/timing tests passed.

Current calibration artifacts contain both genuine GDeflate profiles and match
the rebuilt code-object hash. Pre-GDeflate CSVs and their code object are
preserved as `testdata/baseline_pre_gdeflate_*`. The selector can consider
GDeflate only when its measured complete path wins and all geometry, protocol,
format, deadline, expansion and foreground constraints are satisfied.

Format references:
[NVIDIA's GDeflate description](https://docs.nvidia.com/cuda/nvcomp/gdeflate.html),
[GDeflate draft](https://datatracker.ietf.org/doc/html/draft-uralsky-gdeflate-00),
[pinned independent implementation](https://github.com/NVIDIA/libdeflate/tree/8ba9502fb30d2bf728592d121f0d402e40c8cb05).
