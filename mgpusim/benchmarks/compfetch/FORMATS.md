# Codec profiles and stream formats

This document specifies **CompFetch profile 1**. The profile number is external
metadata; the raw payloads contain no universal magic/version header. Preserve
this document and the implementation commit with experiment artifacts. All
algorithms are lossless for arbitrary bytes, including floating-point bit
patterns, NaNs, infinities, signed zeros, and partial words.

BDI, BPC, FPC, C-Pack+Z, RLE, Delta, and Cascaded use a **CompFetch-defined wire
format**. They implement the named transforms/pattern families; their payloads
are not interchangeable with cache-line hardware layouts or nvCOMP containers.
LZ4 and Snappy use their documented raw formats. GDeflate uses raw GDeflate pages.
Bitshuffle+LZ4 uses the standard transform ordering with a specified element/block
size and a raw LZ4 payload; it does not use the bitshuffle/HDF5 block container.

## Shared conventions

`u32` and fixed-size words are little endian. `bits(v,k)` appends the low `k` bits
of `v`, least-significant bit first. The first bit occupies bit 0 of the first
byte; subsequent fields continue without implicit alignment. The final byte's
unused high bits are zero when written. Padding bits are not integrity checks.

`uleb(v)` uses seven payload bits per byte, bit 7 indicating another byte.
Decoders bound it to five bytes for a `u32`. Word codecs load little-endian `u32`
or `u64`; their last incomplete word is zero-padded for transformation and
truncated back to the original byte count on decoding. Word subtraction/addition
is modular at the stated width. Zigzag32 maps a modular signed delta `d` to
`(d << 1) XOR (0 - (d >> 31))`; inverse is `(z >> 1) XOR (0 - (z & 1))`.

Most custom streams begin with `u32 original_bytes`. The decoder rejects sizes
above 65536 or the caller's capacity. Fields and streams are bounded, and custom
decoders check that the parsed byte count matches the supplied encoded length.
They do not require unused bits to be canonical or provide checksum protection.

## RAW — `raw`

Copy the input bytes unchanged; empty input produces an empty payload. No header
is added. Compression and decompression use the same function. This is a real
GPU copy-kernel baseline, so it still incurs launch, instruction, and memory
traffic costs. It is not a zero-cost bypass in an application runtime.

## BDI — `bdi`

Process each 64-byte block independently. Stream: `u32 original_bytes`, followed
by one mode byte and its payload for each block. The last block can be shorter.

Modes are:

- `0`: raw block bytes, with no block-length field.
- `1`: all-zero block, no payload.
- `2`: repeated eight-byte value, followed by that value as `u64`.
- `3`, `4`, `5`: eight-byte base/words and respectively one-, two-, or four-byte deltas.
- `6`, `7`: four-byte base/words and respectively one- or two-byte deltas.
- `8`: two-byte base/words with one-byte deltas.

A delta mode stores the base, a byte-rounded immediate bitmap, then one signed
delta per word. Bitmap bit 1 means reconstruct from an implicit zero base;
bit 0 means add the explicit base. The base is the first word that does not fit
the signed immediate width, or zero if every word fits. Delta arithmetic wraps
at the word width. The encoder considers every mode and chooses the smallest
actual byte size, including mode, base, and bitmap; ties retain the earlier mode.
Raw fallback is per block, so a whole stream can still expand by its metadata.

The mechanism follows base-delta-immediate compression; the mode-byte and bitmap
serialization are specific to this project. The base search is deterministic,
not an exhaustive search over all possible bases.

## BPC — `bpc`

Each 128-byte block represents 32 `u32` words, padded with zeros at the end of the
chunk. Encode the first word as a base, then 31 adjacent differences represented
with 33 bits. Transpose those differences into 33 planes of 31 bits. XOR each
plane with the next higher plane (the top plane is unchanged), then encode from
plane 32 down to plane 0 using the frequent-pattern scheme in Kim et al.

Stream: `u32 original_bytes`, then base and planes for each block. Base prefixes
below are written in chronological bit order, **not numeric LSB notation**:

- `000`: zero base.
- `001`, `010`, `011`: signed four-, eight-, or sixteen-bit base payload.
- `1`: full 32-bit base payload.

Plane prefixes, also in chronological bit order:

- `01` + five-bit `(run - 2)`: run of 2–33 zero XOR planes.
- `001`: one zero XOR plane.
- `00000`: all 31 bits of the XOR plane are one.
- `00001`: original delta plane is zero; reconstruct XOR from the preceding plane.
- `00010` + five-bit position: two adjacent one bits.
- `00011` + five-bit position: a single one bit.
- `1` + 31 bits: uncompressed XOR plane.

Numeric payloads use the shared LSB-first convention. The inverse XOR/transpose
recovers deltas; the low 32 bits are sufficient for modular word reconstruction.
This is a software implementation of the paper's pattern scheme with explicit
chunk framing and tail handling, not a reproduction of its hardware pipeline.

## FPC — `fpc`

Stream: `u32 original_bytes`, then three-bit numeric tags and payloads over
`ceil(original_bytes/4)` words. Pattern priority is the list below:

- Tag `0`: zero-word run; three-bit `(count-1)`, for 1–8 words.
- Tag `1`: four-bit signed value sign-extended to 32 bits.
- Tag `2`: eight-bit signed value sign-extended to 32 bits.
- Tag `3`: sixteen-bit signed value sign-extended to 32 bits.
- Tag `4`: sixteen-bit upper halfword, with the low halfword zero.
- Tag `5`: two eight-bit values, each sign-extended within its own halfword.
- Tag `6`: one byte repeated four times.
- Tag `7`: full 32-bit literal.

Tags describe the frequent-pattern compression family. Header packing and tails
are this implementation's profile. There is no block-level raw fallback.

## C-Pack+Z — `cpackz`

Process groups of 16 words (64 bytes). Reset a 16-entry dictionary at each group.
Only literal misses insert dictionary entries, in encounter order; full and
partial matches do not change entries. At most 16 insertions fit in a group,
so replacement is unnecessary. Zero runs stop at a group boundary.

After `u32 original_bytes`, numeric fields are:

- Two-bit tag `0`: one zero word.
- Two-bit tag `1`, four-bit index: full dictionary match.
- Two-bit tag `2`, 32-bit word: literal and dictionary insertion.
- Two-bit tag `3`, two-bit subtag `0`, four-bit index, sixteen low bits:
  upper-halfword dictionary match.
- Tag `3`, subtag `1`, four-bit index, eight low bits: upper-24-bit match.
- Tag `3`, subtag `2`, eight bits: zero-extended byte.
- Tag `3`, subtag `3`, four-bit `(count-2)`: 2–16 zero words.

Selection priority: zero run, full match, zero-extended byte, upper-24 match,
upper-16 match, literal. Full matches use the first matching entry; partial
matches use the last matching entry encountered. **The +Z zero-run extension
and this exact dictionary policy are explicitly chosen variants**, not a claim
that every publication or library called C-Pack+Z has this wire format.

## RLE — `rle`

Byte-oriented run-length encoding: `u32 original_bytes`, followed by
`uleb(run_length), repeated_byte` pairs. Runs are maximal within the chunk and
must be nonzero. This choice works for arbitrary bytes; it differs from the
word-level RLE stage inside Cascaded. Worst-case data approaches two payload bytes
per original byte, plus the header.

Example: `AAAAABBC` encodes as hex `08 00 00 00 05 41 02 42 01 43`.

## Delta + Bitpacking — `delta`

After `u32 original_bytes`, split the words into groups of up to 32. Compute
adjacent modular `u32` deltas, starting from previous value zero for the first
word and carrying the previous word across group boundaries. Zigzag each delta.
For each group write a six-bit width (0–32), then every transformed value in that
many bits. The width is the maximum required by any value in the group. Width
zero emits no value bits. The decoder uses the original size to know group sizes.

## Cascaded — `cascaded`

This is one explicit lossless composition: **one `u32` RLE pass, one delta pass
over run values, and bitpacking of both values and run lengths**. It is not a
byte-compatible nvCOMP stream and does not search over numbers of cascade stages.

Stream: `u32 original_bytes`, `u32 run_count`, then groups of up to 32 runs.
Each group starts with six-bit value width and six-bit length width. For each
run emit zigzag32 of its value delta and `(run_length-1)` using those respective
widths, interleaved run by run. The previous run value begins at zero and carries
across groups. All run lengths must sum to `ceil(original_bytes/4)`.

Scratch contains transformed run values and run lengths. Since a chunk has at
most 16384 words, the arrays cannot exceed their allocated bounds. Repeated
values can reduce the amount of delta/bitpacking work substantially; random words
can make this profile larger than RAW.

## LZ4 — `lz4`

Standard **raw LZ4 block**: token, literal-length extension, literals, 16-bit
backward offset, match-length extension, repeating as needed. Final sequence is
literal-only. The encoder enforces the standard final-five-literals and
last-match-start constraints. Empty input is the one-byte token `00`.

The match finder uses a 4096-entry multiplicative hash of four bytes, stores one
recent position per bucket, and greedily extends matches. Minimum match length
is four, backward distance at most 65535. It has no lazy parsing or hash chains.
The decoder supports overlapping matches and extended lengths, checks bounds,
and limits output to 64 KiB. There is no LZ4 frame, size prefix, checksum, or
dictionary shared between chunks. Always supply expected decoded size externally.

## Snappy — `snappy`

Standard **raw Snappy stream**: unsigned LEB128 original size followed by literal
or copy tags. The encoder uses the same 4096-entry single-candidate greedy match
finder and emits literals plus `COPY_2` records, splitting matches into at most
64-byte copies. The decoder accepts `COPY_1`, `COPY_2`, and `COPY_4`, including
overlapping copies. This is not Snappy's framed stream format. Chunks remain
independent and no history is carried between them.

## GDeflate — `gdeflate`

Actual **raw GDeflate page** format with 32 logical substreams, interleaved
little-endian 32-bit packets, and the decoder's refill order. It is not ordinary
Deflate relabeled as GDeflate. The minimum stream occupies the 32 initial packets
plus any reserved refill packets; an empty fixed-Huffman page here is 132 bytes.

The encoder emits one final fixed-Huffman block and uses greedy four-byte hash
matches. It supports GDeflate's extended length code 285 (base 3, sixteen extra
bits) and distance codes through 31. A match length reserves output space in one
logical lane; its distance is processed on that lane's next turn. Pending
distances are drained after end-of-block. The writer reserves packets in the
same order a conforming decoder refills them.

The decoder supports stored, fixed-Huffman, and dynamic-Huffman blocks, including
multiple blocks in one page, canonical code-length tables and repetition tags,
extended lengths/distances, deferred copies, and bounded output. It accepts raw
pages only. DirectStorage container headers, tile directories, multi-page batch
framing, checksums, and nvCOMP's API are not included. Use independent chunks to
represent pages and retain original size externally.

**Performance profile:** logical lanes are serialized inside one work-item;
large state resides in global scratch. The encoder does not build dynamic
Huffman trees or choose stored blocks for incompressible data. Its ratio and
throughput can differ substantially from NVIDIA's encoder even though streams
interoperate. It is a valid initial fixed-Huffman implementation, not a claim of
competitive GDeflate compression efficiency.

## Bitshuffle + LZ4 — `bitshuffle_lz4`

Treat data as little-endian four-byte elements. For every complete group of eight
elements, transpose the eight bits at each byte/bit position into one output
byte. Within the chunk's complete groups, destination position is
`(byte_index*8 + bit_index)*groups + group_index`; bit `k` comes from element `k`
of that group. Copy the remaining fewer-than-32 tail bytes unchanged.

Apply raw LZ4 to the transformed bytes. Decode LZ4 into scratch and invert the
transform. There is one transform block for the whole chunk; this can differ
from a library's default internal block size. Independent checks use the same
element size and whole-chunk block size. No HDF5 filter header or per-block
compressed-length prefix is emitted. Arbitrary byte tails are an explicit
extension beyond an array-only interface.

## Primary design references

- [BDI, PACT 2012](https://users.ece.cmu.edu/~omutlu/pub/bdi-compression_pact12.pdf).
- [Bit-Plane Compression, ISCA 2016](https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf).
- [gem5 FPC implementation and paper citation](https://github.com/gem5/gem5/blob/stable/src/mem/cache/compressors/fpc.hh).
- [gem5 C-Pack implementation and paper citation](https://github.com/gem5/gem5/blob/stable/src/mem/cache/compressors/cpack.hh).
- [LZ4 raw block specification](https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md).
- [Snappy raw format](https://github.com/google/snappy/blob/main/format_description.txt).
- [GDeflate format draft](https://datatracker.ietf.org/doc/html/draft-uralsky-gdeflate-00)
  and [NVIDIA's reference implementation](https://github.com/NVIDIA/libdeflate).
- [Microsoft DirectStorage GDeflate material](https://github.com/microsoft/DirectStorage/tree/main/GDeflate).
- [Bitshuffle implementation](https://github.com/kiyo-masui/bitshuffle).

These references define algorithms or external formats; the explicit choices
above define this implementation's profiles. Reproducing a published hardware
design or production GPU implementation requires additional work beyond these
functional codec kernels.
