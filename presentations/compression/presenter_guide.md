# Compression and decompression: study guide

A concise explanation of the concepts in the 75-slide tutorial. The opening summary connects the ideas; the numbered notes follow the slides and explain the mechanisms behind their examples.

## The whole subject in a few minutes

**Compression replaces a long description with a shorter description that a decoder can reverse.** A page full of zeros does not need every zero stored explicitly. A sequence of nearby integers can share one base. Repeated text can refer to earlier text. The decoder reconstructs the omitted detail from rules, metadata, and the information that remains.

**Entropy describes an average information cost under a probability model.** If a symbol appears half the time, its self-information is one bit; a symbol appearing one eighth of the time carries three bits. Frequent outcomes can receive short descriptions because they are easy to predict. The model matters: a byte histogram misses the order in `ABABABAB`, while a model of neighboring symbols can exploit its repetition. Low byte entropy is one source of compressibility; predictable relationships between values are another.

**A transform and a code solve different parts of the problem.** Subtracting a base turns `1000, 1003, 998` into `0, 3, -2`, but storing those residuals as full 32-bit words saves nothing. Narrow packing produces the saving. Transposing words into bit planes also preserves every bit; it becomes useful when the resulting planes can be represented cheaply. A reversible transform exposes structure rather than deleting information.

**The five codecs look for different structures.** Zero-Mask removes all-bit-zero words and stores their positions in a bitmap. SIMT-BDI stores a shared base and narrow signed deltas. Wavefront-BPC groups matching bit positions into planes and omits zero planes after a reversible XOR transform. Warp-LZ4 replaces repeated byte sequences with backward references. GDeflate combines dictionary references with Huffman coding and arranges bit consumption for parallel decoding. A strong compression ratio for one data pattern says little about another.

**GPU compression needs coordinated parallel work.** A gfx803 wavefront has 64 lanes. A ballot collects one Boolean decision from each lane; a population count tells how many values survive; an exclusive prefix count gives each surviving lane a unique packed position. These operations make sparse packing parallel. Dictionary and entropy codecs are harder because variable-length tokens, shared tables, and history dependencies create more coordination.

**The page geometry keeps work bounded.** A 64-KiB page contains four contiguous 16-KiB sub-chunks. Each owner processes 64 words, or 256 bytes, per iteration, so 64 iterations cover its sub-chunk. Profiling initially reads only one 64-byte line per owner: 256 bytes across the page, about 0.39%. Those samples suggest candidates but cannot guarantee the compressibility of the unexamined data.

**Fewer bytes do not automatically mean less time.** Compression reads input, computes, writes encoded data, transfers it, then decodes and writes the result. Headers, CRC, queues, scratch, and competition for CUs or memory also cost something. Prefetch starts future work early enough to overlap current work; it does not make that work free. The correct performance comparison includes raw transfers with prefetch enabled too.

The useful distinction throughout is between **reconstructing the data correctly**, **storing or moving fewer bytes**, and **finishing the application sooner**. These are three separate results.

## Slide-by-slide explanations

## Slide 01 — Compression and decompression

Compression stores a description of the original data; decompression expands that description back into the original bytes. The central question is which information can be represented implicitly. For zeros, the implicit rule is “write zero here.” For repeated text, it is “copy these earlier bytes.” For clustered values, it is “add this small difference to a shared base.” Every omission requires an unambiguous reconstruction rule. On a GPU, the additional question is whether applying those rules costs less than moving the bytes they eliminate.

## Slide 02 — The learning route

There are three connected layers. Information theory explains why a source may admit shorter descriptions. Algorithms turn specific patterns into a reversible representation. The machine determines how much work, memory, and synchronization that representation requires. A codec can be mathematically sound and compress extremely well while being a poor choice for a particular GPU workload. Understanding all three layers explains why the smallest compressed output is not necessarily the fastest system.

## Slide 03 — Lossless reconstruction

Lossless means `decode(encode(input))` reproduces the same bytes. Numerical equality is weaker: FP32 positive zero and negative zero compare equal but have different sign bits. NaNs can also carry distinct bit patterns. A lossless codec preserves those distinctions, often by treating floating-point values as raw integers. The representation includes the metadata needed to decode it, such as lengths, masks, and byte order. A CRC helps detect accidental corruption; it neither reconstructs missing data nor provides cryptographic authentication.

## Slide 04 — Self-information

The self-information of an outcome with probability `p` is `I = -log2(p)` bits. An outcome with probability `1/2` gives one bit; one with probability `1/8` gives three. The logarithm makes independent information additive: probabilities multiply, so their negative logarithms add. Two independent fair coin outcomes have probability `1/4` and carry two bits together. This is a measure of surprise under a model, not of semantic importance. Actual binary codewords still have whole-number lengths.

## Slide 05 — Entropy is an average

Entropy is the expected self-information: `H = Σ p(x) × [-log2 p(x)]`. Its unit is bits per modeled symbol. A source with one certain outcome has zero entropy because knowing the model already identifies that outcome. A uniform source over 256 byte values has eight bits of zero-order entropy per byte. “Zero-order” means that the model uses individual frequencies and ignores context. An ordered sequence can be highly predictable even if its individual byte frequencies look uniform over the symbols it uses.

## Slide 06 — A complete entropy example

For probabilities `A: 1/2`, `B: 1/4`, `C: 1/8`, and `D: 1/8`, the information costs are 1, 2, 3, and 3 bits. Their weighted average is `0.5×1 + 0.25×2 + 0.125×3 + 0.125×3 = 1.75` bits per symbol. Sixteen observations with counts 8, 4, 2, and 2 therefore correspond to 28 bits under this model. Fixed two-bit symbols would take 32 bits. The four-bit difference concerns payload only; describing a coding table may consume more than that saving on such a small message.

## Slide 07 — The lossless source-coding bound

For a discrete source encoded with a binary prefix code, the average codeword length cannot be below its entropy. Huffman coding achieves `H ≤ L < H + 1` bits per symbol under the usual source model. The possible extra bit comes from rounding codeword lengths to integers. Coding longer blocks can reduce rounding overhead per original symbol. This is an average bound under assumptions about the source and coding scheme. It does not promise that every finite file shrinks, and it does not include all practical framing or model-description costs.

## Slide 08 — Order changes what a model can exploit

`ABABABABABAB` and another six-A/six-B string have the same individual symbol frequencies. A frequency-only model assigns both one bit per symbol. However, after the first symbol of the alternating string, the next symbol is predictable from the previous one. A conditional model can exploit this, as can a dictionary reference to the repeated `AB` pattern. The complete finite description must still identify the starting pattern and its length. The distinction is between symbol entropy and the information remaining after useful context is known.

## Slide 09 — Why every file cannot shrink

There are `2^n` possible strings of exactly `n` bits. Counting all shorter strings, including the empty string, gives only `1 + 2 + ... + 2^(n-1) = 2^n - 1` possibilities. A lossless encoder must assign distinct representations to distinct inputs; otherwise decoding would be ambiguous. There are therefore too few shorter descriptions for all inputs. A compressor must leave some inputs unchanged or expand them. Raw fallback is a practical response to this counting limit, although attempting compression before falling back can still waste execution time.

## Slide 10 — Transforms do not destroy information

A reversible transform preserves the information in the complete input. For example, replacing values with a base and residuals changes their appearance without making reconstruction ambiguous. The residuals may then fit in fewer bits, or produce many zeros that a simple code handles cheaply. The transform itself is not the source of lossless information destruction: nothing is destroyed. It exposes relationships that the next encoding stage can represent more efficiently. The base and any other information needed for inversion must be stored or otherwise available to the decoder.

## Slide 11 — Compression ratio has a denominator

With original size `U` and stored size `C`, the ratio is `R = U/C`; the fraction of bytes saved is `1 - C/U`. A 64-KiB page stored in 16 KiB has ratio 4× and saves 75% of the original size. Headers, tables, and padding belong in `C` when discussing stored size. Network envelopes and request traffic can make actual wire bytes larger still. A compression ratio is not a speedup: even a 4× reduction in bytes can lose time if encoding and decoding dominate.

## Slide 12 — A map of algorithm families

Several mechanisms can contribute to one codec. Run-length encoding describes repeated adjacent symbols. Bitmap omission describes where default values occur. Prediction describes values through residuals. Dictionary coding describes repeated substrings through references. Entropy coding gives short descriptions to common symbols or tokens. These mechanisms can be composed: a dictionary parser creates tokens, and a Huffman coder compresses their distribution. The decoder reverses the composition in the opposite order. Lossy quantization changes the allowed reconstruction and is outside this lossless portfolio.

## Slide 13 — Run-length encoding

Run-length encoding turns an adjacent run into a value and a count. `AAAAAABBBBCC` becomes `(A,6), (B,4), (C,2)`. Decoding writes six As, four Bs, and two Cs. If each symbol and count takes one byte, those three pairs occupy six bytes instead of twelve. Short runs can be unfavorable: twelve different symbols would need twelve pairs, or twenty-four bytes in this simple format. The count representation and maximum run length are therefore part of the format, and real implementations often include a literal mode.

## Slide 14 — Bitmap omission

A bitmap preserves positions while the payload preserves selected values. For `[0,7,0,0,9,0,2,0]`, the nonzero positions are 1, 4, and 6. Setting those bits gives mask `0x52`, with packed values `[7,9,2]`. Reading only the packed values cannot reveal where the zeros belonged. Decoding walks the original positions: a clear bit produces zero; a set bit consumes the next packed value. The compressed size is the bitmap plus selected values, so the technique pays only when enough values can be omitted.

## Slide 15 — Prediction and residuals

A predictor supplies an approximate value, and the residual records the exact difference. Using base 1000, the values `[1000,1003,998,1001]` become `[0,3,-2,1]`. All residuals fit in signed bytes, so a simple format needs four bytes for the base and four for the residuals, instead of sixteen bytes for four full words. Decoding adds each signed residual to the base. This remains exact. If residuals are stored at their original width, however, the transform has not reduced space.

## Slide 16 — The Huffman tree

Huffman coding builds a binary tree whose leaves are symbols. Common symbols tend to have short root-to-leaf paths; rare symbols can have longer paths. Assigning 0 and 1 to the edges turns each path into a codeword. A leaf cannot be the ancestor of another leaf, so no complete codeword is the prefix of another. The decoder knows that reaching a leaf finishes one symbol and restarts at the root. This prefix-free structure makes variable-length codewords decodable without separators between symbols.

## Slide 17 — Huffman coding by hand

Starting with counts 8, 4, 2, and 2, merge the two smallest counts: C and D make a node of weight 4. Merge that node with B to make weight 8, then merge with A. One resulting code is `A=0`, `B=10`, `C=110`, `D=111`. The total payload is `8×1 + 4×2 + 2×3 + 2×3 = 28` bits. The bit string `010110111` decodes as A, B, C, D. Different tie choices can produce different codewords with the same optimal weighted length.

## Slide 18 — Arithmetic coding and ANS

Huffman assigns an integer-length codeword to each symbol. Arithmetic coding instead narrows an interval according to successive symbol probabilities; the completed sequence is represented by a value inside the final interval. ANS, or Asymmetric Numeral Systems, uses a reversible integer state and emitted bits to represent successive symbols. Both can approach fractional average bit costs by coding across a sequence rather than insisting on a separate integer-length word for every symbol. Their practical implementations need probability models, finite-precision state, and renormalization. This project's GDeflate implementation uses Huffman coding, not ANS.

## Slide 19 — LZ77 dictionary references

LZ77 uses already produced output as a dictionary. `ABCABCABCX` can begin with literal `ABC`, followed by a reference with distance 3 and length 6, then literal `X`. A distance of 3 means each copied byte comes from three positions behind the current output position. The match generates `ABCABC`, including bytes generated earlier in that same match. Decoding therefore needs only the encoded tokens and its output history. A match is useful when the reference costs fewer bytes than storing the repeated substring literally.

## Slide 20 — LZ4 sequence format

An LZ4 token has two four-bit fields. The high nibble gives the literal length, and the low nibble gives match length minus four. Thus `0x32` describes three literals followed by a six-byte match. After literal bytes `ABC`, an offset encoded as `03 00` means distance 3 in little-endian order. Length nibbles equal to 15 require extension bytes, and the final sequence can contain only literals. This describes the token structure; complete raw-LZ4 blocks also have termination constraints. The reduced teaching example is not, by itself, a complete interoperable block.

## Slide 21 — DEFLATE combines two mechanisms

DEFLATE first represents data with literal bytes and LZ77 length/distance references. Huffman coding then gives compact bit representations to those tokens. These are different opportunities: a dictionary exploits repeated sequences, while the entropy coder exploits a skewed token distribution. Fixed-Huffman blocks use predefined trees; dynamic blocks describe their own code lengths, paying a header cost for a potentially better fit. Stored blocks carry uncompressed bytes. DEFLATE is the compression format underneath familiar wrappers such as gzip and zlib; those wrappers add their own headers and checksums.

## Slide 22 — Address locality and value locality

Address locality describes where accesses occur. Spatial address locality means nearby locations are used; temporal address locality means a location is reused soon. Spatial value locality means nearby values tend to be equal or related; temporal value locality concerns their similarity across time. A coalesced load can read contiguous addresses containing cryptographically random words: excellent address locality, little useful value redundancy. Conversely, widely separated locations may contain identical values. Coalescing helps transfer addresses efficiently; compression helps describe contents compactly. Neither property guarantees the other, and they affect different parts of memory-system performance.

## Slide 23 — Temporal value similarity

Values can remain similar across time even when their exact bits change. If one snapshot is `[1000,2000,3000]` and the next is `[1001,1999,3000]`, their differences are `[1,-1,0]`. A temporal predictor could encode the new snapshot using these small residuals. The decoder would need the exact earlier snapshot, its identity, and its version. Keeping and synchronizing that reference has a cost. The current five codecs mainly exploit structure within the current block or sub-chunk; reusing page addresses and predicting a stride are not temporal value-delta compression.

## Slide 24 — Value locality depends on layout

In an array of structures, bytes for unrelated fields sit next to each other: an index, a floating-point value, a flag, then the next record. A structure of arrays places comparable indices together, comparable values together, and flags together. A shared-base codec may benefit from the grouped indices; bitmap encoding may benefit from grouped flags. A byte dictionary might instead exploit repeated complete records in the original arrangement. Compressibility therefore depends on layout, block boundaries, and codec. Reorganizing data also changes application accesses and can incur conversion costs.

## Slide 25 — SIMT execution on gfx803

A gfx803 wavefront contains 64 lanes executing a common instruction. Each lane has its own register values, and an execution mask determines which lanes participate. When paths diverge, masked execution handles the paths rather than turning the lanes into unrelated independent processors. A workgroup can contain several wavefronts and share LDS memory and barriers, but the workgroup is placed on one CU. Multiple independent workgroups can occupy different CUs. This distinction matters when interpreting whether four page owners provide parallel work on one CU or across four CUs.

## Slide 26 — The page-to-lane mapping

A 64-KiB page has 65,536 bytes and is divided into four contiguous 16,384-byte regions. Each owning wavefront loads one 32-bit word per lane: `64×4 = 256` bytes. With aligned contiguous addresses, that load spans four 64-byte cache lines. Repeating it 64 times covers `64×256 = 16,384` bytes. The four owners can encode their regions independently, which gives separate lengths and transfer boundaries. The persistent four-CU backend uses four independent wave64 workgroups; a single four-wavefront workgroup would remain on one CU.

## Slide 27 — Ballot and population count

A ballot converts one Boolean result per lane into a bit mask. Testing `word != 0` for the eight-lane example sets bits 1, 4, and 6, producing `0x52`. For a real wave64, the mask has 64 bits. A population count counts its set bits; here the answer is three. The encoder now knows how many words to store, and the mask tells the decoder which original positions need them. These collective operations avoid having one thread serially inspect every lane's value.

## Slide 28 — Prefix rank enables compaction

For lane `i`, exclusive rank counts set mask bits in positions strictly less than `i`: `popcount(mask & ((1<<i)-1))`. The active lanes 1, 4, and 6 obtain ranks 0, 1, and 2, so each writes to a unique packed position. Inactive lanes can have the same rank as an active lane; they simply do not write. On gfx803, the low and high masked-bit-count operations combine to cover all 64 lanes. The decoder applies the same rank to gather a packed value back into its original lane.

## Slide 29 — Registers, LDS and occupancy

VGPRs hold lane-private values, such as each lane's current word or residual. LDS is CU-local memory shared within a workgroup, useful for hash tables and decoder scratch. Both are finite. A workgroup that consumes more registers or LDS can leave room for fewer other workgroups, reducing occupancy and the ability to hide waits. A sleeping persistent helper still holds its allocated resources. Avoiding unnecessary live values is therefore important, but minimizing resource use is not sufficient by itself: the remaining instructions and memory operations must also be efficient.

## Slide 30 — Variable-length output needs coordination

Compressed blocks have different lengths, so their output addresses cannot always be computed from their input indices. If consecutive blocks produce 12, 20, and 8 bytes, their starting offsets are 0, 12, and 32. A prefix sum computes those offsets; a single wave processing blocks sequentially can maintain a running write pointer instead. Within a block, lane ranks assign packed positions. Across independent sub-chunks, a directory records lengths so the decoder can find each region. Without this coordination, parallel writers can overlap or leave undecodable gaps.

## Slide 31 — A 256-byte micro-sample

Each sub-chunk owner samples its first 64-byte cache line, containing sixteen words. Four owners therefore examine 64 words, or 256 bytes: `256/65536 ≈ 0.39%` of a page. `Z` counts all-bit-zero words; `D` counts narrow signed differences between neighbors; `E` counts matching nonzero FP32 exponent prefixes. These are inexpensive clues about which transform might help. The sampled words can be reused for the first codec iteration. In the reference metric, all scores divide by 64; four first words have no predecessor, so D and E cannot exceed `60/64 = 0.9375`.

## Slide 32 — The floating-point sign-bit trap

FP32 stores sign in bit 31, exponent in bits 30–23, and fraction in bits 22–0. Equal-magnitude `+a` and `-a` differ only at bit 31, so their XOR is `0x80000000`. Its leading-zero count is zero even though every exponent bit matches. Shifting the XOR left by one discards sign and moves exponent differences to the top: `(word ^ neighbor) << 1`. At least six leading zeros then means the top six exponent bits agree. The implementation also handles the zero-input sentinel of the leading-bit instruction and excludes all-bit-zero current words from E.

## Slide 33 — A feature score is not a compression guarantee

A small sample can miss a dense tail or a different pattern later in the page. Narrow neighbor differences do not prove that all values are close to a single block base. Matching exponent prefixes do not imply predictable mantissas. The D metric operates on signed integer interpretations of word bits; it is not subtraction of the represented floating-point numbers. A sample should therefore nominate a candidate, followed by actual size checks and a cost decision. Fixed-codec benchmark results do not establish the accuracy or overhead of an adaptive selector.

## Slide 34 — Zero-Mask encoding

Zero-Mask processes sixty-four 32-bit words at a time. It emits an eight-byte mask with a set bit for each nonzero word, then stores those words in lane order. The toy input `[0,7,0,0,9,0,2,0]` gives mask `0x52` and payload `[7,9,2]`. A real block with `k` nonzeros occupies `8 + 4k` bytes. The zero test is bitwise: FP32 negative zero has a sign bit and must be stored, as must a tiny nonzero value. Replacing either with all-bit-zero would violate losslessness.

## Slide 35 — Zero-Mask reconstruction

The decoder reads the bitmap and calculates the same exclusive ranks as the encoder. A clear bit produces word `0x00000000`; a set bit reads the packed word at that lane's rank. In the example, lane 6 has rank 2 and a set bit, so it reads `packed[2] = 2`. Lane 5 also has rank 2, but its bit is clear, so it writes zero and reads no payload word. Rank identifies a possible location; the bitmap decides whether that location should be used.

## Slide 36 — Zero-Mask size economics

The original block is 256 bytes. With sixteen nonzeros, its encoded size is `8 + 16×4 = 72` bytes. An all-zero block needs only its eight-byte mask. An all-nonzero block needs 264 bytes and expands. Strict block shrinkage requires `8 + 4k < 256`, so at most 61 words may be nonzero: at least three zeros are needed. The implementation's fallback decision applies to the complete 16-KiB candidate, so an expanded block can be offset by smaller neighboring blocks. Page framing adds another cost beyond these block sizes.

## Slide 37 — The original Base-Delta-Immediate idea

BDI starts from the observation that values in a cache line often cluster around a common base. Large pointer-like values may differ only slightly, while small integers mixed into the same line are better described relative to an implicit zero base. The original design supports encoding choices for such mixtures, using compact deltas and immediate values. A selector describes which representation applies. Our SIMT-BDI adapts the shared-base idea to GPU blocks but does not reproduce all original candidate encodings or their byte layout.

## Slide 38 — Our SIMT-BDI block format

The persistent GPU variant chooses the first nonzero word as its base. Its aligned header contains a four-byte base, an eight-byte nonzero mask, and a four-byte width field: sixteen bytes altogether. Each set mask bit contributes a signed delta of one, two, or four bytes; the payload is padded to a four-byte boundary. Clear bits reconstruct literal zeros. The separate Go reference has a thirteen-byte header and an additional choice of implicit-value mode. Both can reconstruct the same input without producing interchangeable compressed byte streams.

## Slide 39 — BDI encoding example

For `[0,1000,1003,998,0,1001]`, choose base 1000. Positions 1, 2, 3, and 5 are nonzero, giving toy mask `0x2E`. Their deltas are `[0,+3,-2,+1]`, encoded as signed bytes `00 03 FE 01`. A delta of zero here means “the value equals the base,” not “the original value was zero.” The mask distinguishes those meanings. In the aligned GPU format this reduced example uses a sixteen-byte header and four payload bytes; it illustrates the fields rather than a full sixty-four-word production block.

## Slide 40 — BDI reconstruction and width choice

The decoder uses mask rank to locate a delta, interprets it at the stored signed width, and adds it to the base. The byte `FE` is 254 if unsigned but −2 as an eight-bit two's-complement integer; sign extension is what reconstructs 998 rather than 1254. Every represented delta must fit the chosen block-wide width. One outlier can widen the entire payload. Width selection must use widened subtraction or explicit overflow checks: a wrapped 32-bit difference can otherwise appear misleadingly small.

## Slide 41 — Adjacent deltas versus base deltas

Consider sixty-four values beginning at 1000 and increasing by 100. Every neighbor difference is +100, which fits a signed byte. However, the final value is 7300, whose delta from the first base is 6300. A single-base encoder therefore needs signed sixteen-bit deltas, not eight-bit deltas. This explains why a sampler measuring adjacent differences can indicate smooth data without determining the eventual BDI width. The compressor must inspect the actual residuals from its chosen base, rather than trusting the neighbor-based score.

## Slide 42 — Original BPC and Wavefront-BPC

Original Bit-Plane Compression first forms adjacent-value differences, which can need 33 bits for 32-bit inputs. It then transposes delta bits into planes, applies plane differencing, and codes zero runs and frequent patterns. Our Wavefront-BPC variant instead rotates raw words, transposes 32-bit tiles, XORs selected neighboring planes, and stores masks plus nonzero planes. It omits the original adjacent-value delta stage and original pattern-token set. These designs share the idea of exposing structure across bit positions, but they are different transforms and formats.

## Slide 43 — Bit planes transpose the representation

Normally, one word groups all bits belonging to one value. A bit-plane transpose instead groups one bit position across many values. For four-bit values 8, 9, 10, and 11, the highest plane is `1111`; the next is `0000`; the lower planes are `0011` and `0101`, written in value order. The same sixteen input bits still exist, just reorganized. In a real 32×32 tile, each plane is a 32-bit word. Constant or correlated planes can now receive short representations that were harder to see in the original word layout.

## Slide 44 — Rotate the FP32 sign into bit zero

A one-bit left rotation, `(word << 1) | (word >> 31)`, moves the FP32 sign to bit 0, exponent to bits 31–24, and fraction to bits 23–1. This places the exponent at the high end while isolating alternating signs in one plane. It is an integer permutation of bits, not a floating-point conversion. Unlike the sampler's left shift, the rotation retains the sign bit. The decoder reverses it with a one-bit right rotation, preserving signed zeros, NaN payloads, and all other original bit patterns.

## Slide 45 — Adjacent-plane XOR

Let `P[b]` be the original plane. Store `Q[31] = P[31]`, then `Q[b] = P[b] XOR P[b+1]` for bits 1 through 30; keep the sign plane `Q[0] = P[0]`. Equal adjacent planes become zero. For example, two neighboring `1111` planes produce `0000` for their difference. This remains reversible because the most significant plane is kept as an anchor. Keeping the sign plane separate prevents its pattern from being mixed into this chain. A mask records which transformed planes have nonzero payloads.

## Slide 46 — Reverse the XOR with a suffix scan

Reconstruction begins with `P[31] = Q[31]`, then `P[30] = Q[30] XOR P[31]`, continuing downward. Equivalently, `P[b]` is the XOR of `Q[b]` through `Q[31]` for bits 1–31. A parallel suffix scan computes that result in five doubling stages with strides 1, 2, 4, 8, and 16. Each stage reads the previous stage's values; shuffles stay inside their 32-lane tile. Bit 0 remains independent. Finally, the decoder reverses the transpose and sign rotation to recover words.

## Slide 47 — BPC size and data sensitivity

A 32-word tile contains 128 input bytes. Its encoded representation uses a four-byte plane mask plus four bytes per nonzero transformed plane: `C = 4 + 4q`. With all 32 planes nonzero, that is 132 bytes and expands. Thirty-one nonzero planes break even; thirty or fewer shrink. Shared exponents can remove some high planes, but random mantissas can keep many lower planes nonzero. Alternating signs may cost only one sign plane after rotation, yet that alone does not guarantee a good compression ratio.

## Slide 48 — Cooperative dictionary search

The GPU Warp-LZ4 variant hashes four-byte prefixes and uses a 2-KiB LDS table with 1024 two-byte entries per owner. Hash entries suggest earlier matching positions; they do not prove equality, so candidate bytes must be compared. Lanes can collide on the same hash bucket. The implementation elects unique writers using cooperative sorting and shuffles, avoiding ambiguous updates. Its bounded parser chooses a match within each 256-byte mini-block. This limits search work and dependencies, but may miss matches that a more expensive full-sub-chunk parser would exploit.

## Slide 49 — Our GPU mini-block container

Each 16-KiB sub-chunk contains sixty-four 256-byte mini-blocks. Their encoded lengths are stored as sixty-four two-byte entries: a 128-byte directory. These boundaries make it possible to locate separate pieces and constrain reconstruction dependencies. The mini-block contents use LZ4-like literal/match sequences, but the directory and bounded parser make this a custom GPU container. A generic raw-LZ4 decoder cannot simply treat the whole byte slice as an ordinary block. Original-byte equality after decoding is required; equality with a different valid encoder's compressed output is not.

## Slide 50 — Parallel match copying

A dictionary match can overlap the output it is generating. With existing history `AB`, a distance-2, length-6 match appends `ABABAB`, producing `ABABABAB` in total. A naive parallel copy might read positions before another lane has written them. This periodic example can instead copy each output byte from the already known two-byte period. More general streams still require validated offsets, known history, and dependency-safe ordering. Parallelizing output addresses with a prefix sum does not automatically solve the separate problem of when each source byte becomes available.

## Slide 51 — GDeflate is parallelized DEFLATE

GDeflate retains the main DEFLATE concepts—literal bytes, length/distance matches, and Huffman coding—but reorganizes bit consumption into 32 logical streams with a defined packet schedule. The purpose is to expose decoding work that a conventional single serial bitstream restricts. It does not mean creating 32 unrelated ordinary-DEFLATE files. Packet ordering and match semantics must still agree with the format. The project implements genuine raw GDeflate pages; DirectStorage's outer tile-stream container is a separate layer. GDeflate here uses Huffman coding rather than ANS.

## Slide 52 — Mapping 32 streams onto a wave64

The hardware wavefront has 64 lanes, while the GDeflate format has 32 logical streams. These counts describe different things. In this implementation, all lanes cooperate on source loads, matching, histogram work, and copies; the lower 32 own the logical packet streams. The upper half therefore still performs useful work. The format's parallelism does not remove history dependencies or table accesses. Decoder scratch, bit-state registers, synchronization, and memory traffic remain real execution costs even when the final compressed format is interoperable.

## Slide 53 — Our bounded dynamic Huffman profile

The optimized encoder builds a byte histogram and chooses two frequent literals for two-bit codes. Of the remaining literal/length symbols, 228 receive nine-bit codes and 56 receive ten-bit codes. The lengths form a complete prefix tree because `2/2^2 + 228/2^9 + 56/2^10 = 1`. That equality describes code-space occupancy, not how often symbols occur. Frequent short-coded literals can save substantial space; rare long-coded symbols cost more. Histogram passes, code-length headers, and table setup can outweigh those savings on small or poorly matched data. This bounded tree is not a claim of globally optimal Huffman lengths.

## Slide 54 — Decoder stages and dependencies

A canonical Huffman decoder reconstructs codewords from their lengths using a specified ordering, rather than storing an explicit pointer tree. It decodes symbols from the packet streams, writes literals, and expands length/distance matches from history. Packet consumption and output production must follow compatible orders; a decoded match cannot read history that has not been produced yet. The GPU implementation uses actual scratch storage and status checks. Format interoperability proves that bytes are understood correctly; it does not imply the performance of a separately optimized library such as nvCOMP.

## Slide 55 — Which redundancy fits which codec?

Many exact zero words suggest Zero-Mask. Values clustered tightly around a base suggest SIMT-BDI. Repeated or correlated bit planes suggest Wavefront-BPC. Repeated byte strings or records suggest Warp-LZ4. Repetition combined with skewed token frequencies may justify GDeflate's entropy coding. These are mechanism-based hypotheses, not a universal ranking. A page can mix structures, and a more expensive codec can save additional bytes without saving time. Actual candidate sizes, execution costs, and transfer conditions determine whether the suggested match is useful.

## Slide 56 — Execution tradeoffs on a GPU

Zero-Mask primarily needs comparisons, ballots, ranks, and compact stores. BDI adds base discovery, a broadcast, width selection, and packed signed values. BPC adds transposition and reversible plane scans. LZ4 introduces search and history-copy dependencies. GDeflate adds histogram or table work and variable-length bit decoding. More stages can exploit more structure but can consume additional registers, LDS, and memory operations. Encoding and decoding also have different bottlenecks, so a fast decoder does not imply a fast encoder. The relevant cost is the measured path required by the workload.

## Slide 57 — A 64-byte page header

The header tells the receiver how to interpret the following bytes. Its groups are eight bytes for magic/codec/mask/reserved fields, twelve for original address and total size, eight for four sub-chunk lengths, sixteen for four CRC32 values, and twenty for profile metrics and padding. Together they total 64 bytes. The mask distinguishes raw and compressed sub-chunks; sizes identify their boundaries; checksums cover reconstructed original data. Different container magic values distinguish reference and GPU format contracts. Final sizes are known only after encoding; streaming control can carry sub-chunk information before the finalized whole-page header exists.

## Slide 58 — Fallback bounds space expansion

The encoder creates a bounded candidate for each 16-KiB sub-chunk. If its size is at least 16,384 bytes, the stored form becomes the original 16,384 raw bytes and the page mask bit is cleared. Thus four sub-chunks contribute at most 65,536 payload bytes, plus the 64-byte page header. This is a bound on stored representation, not on network packet overhead, scratch allocation, or work performed. The unsuccessful encoding attempt may already have consumed reads and instructions, and copying the raw fallback can add more work.

## Slide 59 — When does compression save time?

In a simple serial model, raw transfer time is `U/B`, while compression takes `Tc + C/B + Td + To`. Here U is raw bytes, C is encoded bytes, B is effective bandwidth, Tc and Td are encode/decode times, and To is additional overhead. Compression wins only if `Tc + Td + To < (U-C)/B`. The right side is the available time budget purchased by avoiding bytes. Real stages can overlap and contend for resources, so a complete execution measurement must establish the actual critical path.

## Slide 60 — A break-even example

Compressing 64 KiB to 16 KiB avoids 49,152 bytes. At 16 GB/s, that saves only `49152/(16×10^9) = 3.072` microseconds of ideal transfer time. At 250 MB/s it saves 196.608 microseconds; at 25 MB/s it saves 1,966.080 microseconds. A codec path costing 100 microseconds cannot pay at the first rate under this serial model, but could pay at the latter two. These are illustrative byte/bandwidth calculations, not measured simulator latencies, and exclude headers, packets, contention, and overlap.

## Slide 61 — Compression traffic amplification

A software path may read original data, write encoded data, read it for DMA, write it at the receiver, read it for decoding, and write reconstructed output. Tables, scratch, checksums, and queue accesses add further traffic. Saving inter-GPU link bytes therefore does not prove that local HBM traffic falls. Some accesses hit cache, so counting issued loads or L2 requests is not the same as counting DRAM transfers. The recorded DRAM counters describe requests admitted during the measured interval; deferred dirty writebacks can occur afterward.

## Slide 62 — Coherence and cache allocation

Suppose HBM contains an old zero value, while a dirty L2 line contains a newer application write. A compression read that blindly bypasses that L2 line would encode stale data. Coherence requires observing the latest permitted value regardless of whether the access allocates a new cache line. Allocation and replacement determine cache pollution; coherence determines correctness. In the measured persistent path, GLC accesses bypass L1 allocation and use coherent L2 routing. This does not establish a pollution-free L2 policy or a general claim that an SLC flag gives free streaming behavior on stock hardware.

## Slide 63 — Cut-through and prefetch are different

Cut-through starts a later stage of a transfer before the entire page has completed the earlier stage: one finished sub-chunk can begin DMA while other work continues. Prefetch instead starts a future page before the application demands it. Both require safe buffer lifetimes and enough real resources. Ideal stage-overlap formulas assume a particular scheduling and resource arrangement; assigning one sub-chunk per CU does not automatically create evenly staggered completions. Prefetch can hide latency behind independent work, but cannot permanently compensate if the codec pipeline supplies pages more slowly than the application consumes them.

## Slide 64 — The executable stride baseline

For observed page IDs `0,1,2`, the predictor sees two equal differences of +1 and predicts page 3. It uses past observations, not the next entry in the trace. The current page remains protected while the next uses the other frame. If demand reaches a page still arriving, it waits for that request instead of issuing a duplicate. The deck's simple policy allows one speculative page and drains it before the next lookup, even after a wrong prediction. Its 80-byte history/tag/counter state occupies actual VRAM. It is explicit software paging rather than native UVM.

## Slide 65 — The experiment contract

The plotted results belong to the deck's saved October 2026 snapshot: two discrete simulated GPUs, sixteen CUs each, four helper CUs per GPU, and two resident destination frames. The five scenarios compare raw demand, raw-prefetch, codec demand, and codec-prefetch under matched work. Codec execution includes GPU CRC, while raw DMA has no software CRC. The transfer frontend is explicitly modeled additional hardware. These observations support conclusions about that prototype and those inputs; later simulator revisions and larger experiments are separate datasets, not replacements for the bars on these slides.

## Slide 66 — Sparse data: prefetch hides codec delay

The sparse case takes 10.584 ms with compressed demand transfers and 7.669 ms with compressed prefetch. Starting work earlier therefore removes 27.5% of the compressed path's elapsed time. However, raw-prefetch takes 5.834 ms, so adding compression still loses to the relevant alternative. The reported speedup is `5.834/7.669 ≈ 0.761×`, below one. All five useful codec prefetches are late, but late does not mean useless: each began before demand and hid part of its latency. Total page transfers remain eight.

## Slide 67 — Stencil data: BDI still pays execution costs

For the stencil case, BDI demand execution takes 11.156 ms and BDI-prefetch takes 8.241 ms, a 26.1% time reduction within the codec path. Raw-prefetch finishes in 5.834 ms, giving a compression speedup of only `5.834/8.241 ≈ 0.708×`. Narrow integer deltas can reduce stored bytes without overcoming encoding, decoding, control, and memory costs. The example separates two conclusions: prefetch helps this BDI path, while deploying that BDI path still does not beat raw-prefetch under these conditions.

## Slide 68 — A severely throttled peer link

At the imposed 25-MB/s link limit, raw demand takes 41.500 ms and raw-prefetch takes 38.583 ms. Compression reduces those times to 26.145 ms without prefetch and 23.227 ms with it. The combined method is `38.583/23.227 ≈ 1.661×` faster than raw-prefetch. Here the time saved by moving fewer bytes is large enough to pay for codec work. This is a positive result under a severe configured bottleneck, not evidence that 25 MB/s represents normal PCIe bandwidth or that the same improvement applies to fast links.

## Slide 69 — Oversubscription does not gain resident capacity

Compression reduces the oversubscribed codec path from 31.714 ms to 21.215 ms when prefetch is added. Raw-prefetch is still faster at 17.467 ms. The destination stores decompressed full-size pages, so transfer compression does not increase the number of resident pages. All methods still perform 24 page transfers and 22 evictions in this snapshot. Reducing demand-issued requests through prediction is different from reducing total migration work. A genuine local capacity benefit would require retaining data compressed and accounting for the storage, metadata, and decompression needed to access it.

## Slide 70 — Little independent work means little hiding

In the memory-only sparse case, codec demand takes 6.259 ms and codec-prefetch takes 6.046 ms: just a 3.4% reduction. Raw-prefetch takes 1.508 ms. Without the extra arithmetic present in other scenarios, the consumer reaches the next page quickly and has little independent work behind which to hide compression and migration. Predicting a page correctly does not make it arrive soon enough. Increasing lookahead might help some latency, but also requires storage and sufficient sustained service throughput; it cannot erase an overloaded codec stage.

## Slide 71 — A practical codec decision sequence

A useful decision considers both data structure and system cost. Sparsity, base range, plane correlation, and repetition suggest candidate encodings. Actual candidate size and measured stage costs determine whether their byte savings are valuable at the available bandwidth. Sampling, selection, and failed attempts also consume resources. A low-cost raw path remains essential for incompressible or unprofitable inputs. For a prefetching system, the relevant objective is earlier application completion compared with raw-prefetch, including effects on other work sharing the CUs, caches, memory, and link.

## Slide 72 — Correctness is part of the format

A decoder's interpretation is defined by masks, lengths, signed widths, offsets, bit order, and container identity. Checking only a numerical answer can miss representation errors; byte comparisons preserve the stronger lossless contract. A signed residual must be extended correctly, a match offset must refer to valid history, and a truncated stream must not silently produce zeros. Queue wrap and incorrect predictions can expose buffer-lifetime bugs even when individual codecs are correct. CRC is useful additional error detection, but it does not replace structural validation of the encoded stream.

## Slide 73 — Evidence and open questions

Three kinds of evidence answer different questions. Round-trip tests establish reconstruction for their tested inputs. Interoperability tests establish agreement with an independent format implementation. Timed GPU execution measures costs on the modeled machine. None alone establishes general application performance. The deck's stride timing snapshot evaluates Zero-Mask and SIMT-BDI, although all five codecs have functional implementations. Its compiler workaround and modeled DMA extension also matter when interpreting absolute times. Larger workloads, irregular predictions, writable pages, and native UVM require their own implementations and experiments.

## Slide 74 — Exercises for the audience

Packed values `[5,9]` do not uniquely identify a sparse input: a bitmap must specify their original positions. For base 1000 and values `[1000,1001,1002,1000000]`, the last delta is 999,000, so a uniform signed sixteen-bit delta width is insufficient and the block may need four-byte deltas. Matching FP32 exponent bits can still leave random fraction planes that cost substantial space. Finally, compressed-prefetch beating compressed demand establishes a prefetch benefit within that path; it does not establish that compression beats an equally prefetched raw baseline.

## Slide 75 — Primary sources and code

Information theory explains the attainable average description length under a model. Original codec papers explain particular transforms, encoding choices, and architectural assumptions. Format specifications define which bytes a decoder must accept and how to interpret them. Repository code defines the variants actually implemented here, and saved measurements define the tested performance. These sources complement each other. An algorithm name alone does not establish byte compatibility, and a throughput number without its workload, hardware model, and included costs is incomplete.

## Further reading

- [Shannon: A Mathematical Theory of Communication](https://onlinelibrary.wiley.com/doi/10.1002/j.1538-7305.1948.tb01338.x) — the information-theory foundation.
- [MIT 6.441 lecture notes](https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/) — entropy, source coding, and Huffman coding.
- [Original Base-Delta-Immediate paper](https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf) — the richer original design behind the local SIMT variant.
- [Original Bit-Plane Compression paper](https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf) — delta planes, XOR planes, and pattern coding.
- [Official LZ4 block specification](https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md) — sequence layout, length extensions, and block constraints.
- [RFC 1951: DEFLATE](https://www.rfc-editor.org/rfc/rfc1951) — dictionary tokens and Huffman-coded blocks.
- [Microsoft DirectStorage GDeflate reference](https://github.com/microsoft/DirectStorage/tree/main/GDeflate) — parallel bitstream format and reference implementation.

The numerical explanations for slides 65–70 use the presentation's bundled `measurements.json`. They intentionally follow that historical snapshot so the guide and displayed bars describe the same experiment.
