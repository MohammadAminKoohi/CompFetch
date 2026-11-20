# Presenter guide: compression and decompression

75 slides. Deck date: 1 November 2026. Suggested audience: graduate students, GPU software engineers and architects. Assumed knowledge: bits, integer arithmetic and basic memory hierarchy.

## Delivery routes

- Full workshop: all slides over two sessions (roughly 90–120 minutes plus discussion).
- Theory session: orientation, theory and families; then address/value locality.
- GPU implementation session: GPU foundations through GDeflate, plus formats and correctness.
- Architecture briefing: mapping, sampler, comparison, systems and measured evidence.

Use toy examples as whiteboard exercises. Toy sizes exclude unspecified framing; production sizes are labeled. Measured bars are simulator microbenchmarks, not hardware throughput.

## Slide 01 — Compression and decompression

**Purpose:** Fewer bytes are useful only when the system finishes sooner.

**Key messages:** Information theory, algorithms and GPU execution; Worked examples from the MGPUSim codec portfolio.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** Audience: engineers comfortable with binary arithmetic, new to compression. This is a two-session tutorial or a modular workshop. All toy examples are illustrative; benchmark slides are explicitly labeled simulation results.

**Audience checkpoint:** Fewer bytes are useful only when the system finishes sooner — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 02 — The learning route

**Purpose:** Keep representation, execution and deployment separate.

**Key messages:** Explain where compressibility comes from; Trace encoders and decoders by hand; Choose a codec using data and system costs.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Plan 90–120 minutes including exercises, or split after the GPU foundations. First half teaches concepts; second half traces actual formats and evaluates deployment. No universal throughput hierarchy is assumed.

**Audience checkpoint:** Keep representation, execution and deployment separate — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 03 — Lossless reconstruction

**Purpose:** Equal numerical values are not always equal bit patterns.

**Key messages:** The decoder must reproduce every input bit; A format includes metadata as well as payload; Encoder and decoder must agree on byte order.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** Explain negative zero and NaN payloads: a numeric equality check is weaker than a byte comparison. Our page paths are lossless. Compression is not encryption, and CRC detects accidental corruption rather than providing authentication.

**Audience checkpoint:** Equal numerical values are not always equal bit patterns — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 04 — Self-information

**Purpose:** Probability supplies a useful code-length target.

**Key messages:** A rare symbol is more surprising; Independent event probabilities multiply; Information adds when events are independent.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** Use a fair coin, then an event with probability one eighth. These are expected modeling quantities; an actual prefix code uses integral code lengths. Do not interpret surprise as semantic importance.

**Audience checkpoint:** Probability supplies a useful code-length target — ask a participant to justify this using the example.

**Sources / provenance:** Shannon (1948), A Mathematical Theory of Communication: https://onlinelibrary.wiley.com/doi/10.1002/j.1538-7305.1948.tb01338.x

## Slide 05 — Entropy is an average

**Purpose:** Always state the source model and symbol alphabet.

**Key messages:** Average surprise under a source model; Units: bits per modeled symbol; The symbol may be a bit, byte, word or token.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** Entropy is not a property of a file independent of modeling assumptions. Zero-order byte entropy ignores ordering; a correlated process may have a much lower entropy rate. Probability-zero terms contribute zero.

**Audience checkpoint:** Always state the source model and symbol alphabet — ask a participant to justify this using the example.

**Sources / provenance:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

## Slide 06 — A complete entropy example

**Purpose:** Entropy = 1.75 bits/symbol; 16 symbols suggest 28 bits.

**Key messages:** Sixteen symbols: A occurs eight times; B occurs four times; C and D twice each; Fixed two-bit symbols need 32 payload bits.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Compute 0.5×1 + 0.25×2 + 0.125×3 + 0.125×3 = 1.75. Counts and probabilities are an authored example, not measurements from our tensors. Later Huffman coding attains 28 payload bits; headers still cost space.

**Audience checkpoint:** Entropy = 1.75 bits/symbol; 16 symbols suggest 28 bits — ask a participant to justify this using the example.

**Sources / provenance:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

## Slide 07 — The lossless source-coding bound

**Purpose:** This bound describes an average, not every individual file.

**Key messages:** For binary prefix codes, average length is at least entropy; Huffman satisfies H <= L < H + 1 per symbol; Long blocks reduce per-symbol rounding overhead.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** State the finite discrete memoryless-source assumptions for this familiar Huffman bound. A single-symbol source needs explicit conventions for empty codewords and lengths. Practical finite blocks also pay tables and framing. Entropy rate generalizes to correlated processes.

**Audience checkpoint:** This bound describes an average, not every individual file — ask a participant to justify this using the example.

**Sources / provenance:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

## Slide 08 — Order changes what a model can exploit

**Purpose:** A histogram alone cannot describe all compressibility.

**Key messages:** Both strings have equal zero-order symbol frequencies; One reveals a simple repeated pattern; A conditional model uses preceding symbols.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Neither short string proves algorithmic randomness. The point is that equal marginal histograms need not imply equal compressibility under a sequence model. Conditional entropy and entropy rate capture dependencies that a byte histogram misses.

**Audience checkpoint:** A histogram alone cannot describe all compressibility — ask a participant to justify this using the example.

**Sources / provenance:** Shannon (1948), A Mathematical Theory of Communication: https://onlinelibrary.wiley.com/doi/10.1002/j.1538-7305.1948.tb01338.x

## Slide 09 — Why every file cannot shrink

**Purpose:** Some inputs must remain raw or expand.

**Key messages:** There are 2^n distinct n-bit strings; There are only 2^n - 1 shorter binary strings; An injective lossless mapping cannot fit them all.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** This counting argument is independent of any probability model. Even a clever compressor cannot shorten every input. A bypass marker and framing can still cause bounded overhead; avoid claiming zero expansion including metadata.

**Audience checkpoint:** Some inputs must remain raw or expand — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 10 — Transforms do not destroy information

**Purpose:** Delta coding and transposition expose redundancy; they do not create it.

**Key messages:** A reversible transform preserves joint information; It may expose zeros or small residuals; An inexpensive coder can then exploit that structure.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** For a bijection on a fixed-length random vector, joint entropy is unchanged. Marginal distributions can change dramatically, making a restricted coder more effective. This distinction resolves the apparent claim that a transform reduces entropy.

**Audience checkpoint:** Delta coding and transposition expose redundancy; they do not create it — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 11 — Compression ratio has a denominator

**Purpose:** Ratio, space saved and speedup are three different quantities.

**Key messages:** Original size U; stored size C; Include headers, tables, alignment and fallback tags; Wire bytes can exceed stored payload bytes.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** A ratio of 4 means 75 percent fewer stored bytes, not a fourfold application speedup. Explain decimal GB/s versus binary KiB. Packet overhead and queue accesses may further reduce network savings.

**Audience checkpoint:** Ratio, space saved and speedup are three different quantities — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 12 — A map of algorithm families

**Purpose:** A family names a mechanism, not a guaranteed ranking.

**Key messages:** Several stages can be combined in one codec; The decoder must invert each stage; Lossy quantization is a separate design choice.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Distinguish transforms, parsers and entropy coders. DEFLATE is a combination of LZ77 and Huffman; LZ4 generally avoids an entropy-coding stage. Our five choices overlap these families.

**Audience checkpoint:** A family names a mechanism, not a guaranteed ranking — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 13 — Run-length encoding

**Purpose:** With 8-bit symbols and counts: 12 bytes become 6 bytes.

**Key messages:** Input: AAAAAABBBBCC; Emit a symbol and its repetition count; Decode by writing each symbol count times.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** This toy assumes one-byte counts and no external header. Alternating symbols can double the representation size. Count limits require split runs. RLE is useful for long zero-plane runs but is not the only plane encoding.

**Audience checkpoint:** With 8-bit symbols and counts: 12 bytes become 6 bytes — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 14 — Bitmap omission

**Purpose:** The mask preserves the positions that compaction removes.

**Key messages:** Use one flag per possible position; Store values only for flagged positions; Decode by scattering values back into their slots.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Read positions left to right but define mask bit i as position i. The compact payload is [7,9,2]. Without the mask, the decoder cannot tell which zeros were omitted. This is a reduced eight-position example.

**Audience checkpoint:** The mask preserves the positions that compaction removes — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 15 — Prediction and residuals

**Purpose:** A wide absolute value may need only a narrow residual.

**Key messages:** Choose a base of 1000; Represent nearby values as signed differences; Reconstruct by adding the base.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** A predictor can use a shared base or the previous value. Shared-base residuals decode independently; adjacent differences require a prefix sum to reconstruct many values in parallel. Check overflow before choosing a narrow representation.

**Audience checkpoint:** A wide absolute value may need only a narrow residual — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 16 — The Huffman tree

**Purpose:** A codeword ends at a leaf, so the decoder knows when to restart.

**Key messages:** The root represents sixteen observations; Short paths go to frequent symbols; Edge labels form a prefix-free code.

**Visual walkthrough:** Follow each 0/1 edge from the root to a leaf; restart at the root after each symbol.

**Explain:** Trace A along edge 0; B along 10; C along 110; D along 111. The counts are the same authored 8/4/2/2 example used on the following code-table slide. A different tie-break can produce another equally good code.

**Audience checkpoint:** A codeword ends at a leaf, so the decoder knows when to restart — ask a participant to justify this using the example.

**Sources / provenance:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

## Slide 17 — Huffman coding by hand

**Purpose:** Total = 28 payload bits; a codebook still has a cost.

**Key messages:** Merge the two least frequent symbols repeatedly; Assign 0/1 to tree edges; Decode by walking from root to leaf.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Merge C and D (2+2), merge their node with B (4+4), then merge with A (8+8). Codes are prefix-free: no complete code is another code prefix. Show decoding 010110111 as A B C D.

**Audience checkpoint:** Total = 28 payload bits; a codebook still has a cost — ask a participant to justify this using the example.

**Sources / provenance:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

## Slide 18 — Arithmetic coding and ANS

**Purpose:** These are entropy-coding mechanisms, not dictionary match finders.

**Key messages:** Arithmetic coding refines a probability interval; ANS evolves an integer coding state; Both can approach fractional average bit costs.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** For an illustrative arithmetic step with P(A)=0.75, P(B)=0.25: A selects [0,.75), then B selects [.5625,.75). Finite precision and termination are necessary. ANS often decodes in stack order; practical parallel designs use multiple states. No ANS implementation is used in our GDeflate path.

**Audience checkpoint:** These are entropy-coding mechanisms, not dictionary match finders — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 19 — LZ77 dictionary references

**Purpose:** Repeated byte sequences become references to earlier output.

**Key messages:** Previously decoded output acts as a dictionary; A token specifies distance and match length; The decoder copies from its own history.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** This is a conceptual LZ77 parse, not an exact LZ4 byte stream. Match copies can overlap: distance three and length six generate two repeated copies. A parallel decoder must preserve those dependencies.

**Audience checkpoint:** Repeated byte sequences become references to earlier output — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 20 — LZ4 sequence format

**Purpose:** A sequence description is not automatically a valid complete block.

**Key messages:** Token: literal-length nibble and match-length nibble; Literal bytes precede a 16-bit little-endian distance; Match length stores length minus four.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Nibble value 15 introduces extension bytes. The LZ4 end-of-block constraints require a final literal sequence and restrictions on the last match; do not ship this short toy as a standard-valid block. Our GPU container also adds its own mini-block directory.

**Audience checkpoint:** A sequence description is not automatically a valid complete block — ask a participant to justify this using the example.

**Sources / provenance:** Official LZ4 block specification: https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md

## Slide 21 — DEFLATE combines two mechanisms

**Purpose:** A better token histogram can help even when long matches are scarce.

**Key messages:** LZ77 creates literal and match tokens; Huffman coding encodes those tokens; Blocks may be stored, fixed-tree or dynamic-tree.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** Explain that dynamic blocks describe code lengths; decoding therefore needs table setup. More complex entropy coding can save bytes while increasing GPU instruction, scratch and synchronization costs. DEFLATE is not identical to gzip or zlib wrappers.

**Audience checkpoint:** A better token histogram can help even when long matches are scarce — ask a participant to justify this using the example.

**Sources / provenance:** RFC 1951, DEFLATE: https://www.rfc-editor.org/rfc/rfc1951

## Slide 22 — Address locality and value locality

**Purpose:** A cache hit and a compressible value are different observations.

**Key messages:** Address locality: where accesses occur; Value locality: how the accessed bits relate; Coalesced addresses can still contain random values.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Temporal value locality here means recurrence or predictability of data values over time, not merely reusing an address. A buffer overwritten with unrelated random values can have high temporal address locality but little temporal value similarity.

**Audience checkpoint:** A cache hit and a compressible value are different observations — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 23 — Temporal value similarity

**Purpose:** Our five page codecs do not maintain a cross-snapshot temporal reference.

**Key messages:** Values at the same positions can change only slightly; A previous snapshot could predict the next snapshot; The decoder must possess exactly the same reference.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** This is a potential temporal prediction design, not an implemented feature. Keeping a reference costs storage, coherence and version tracking. Our current portfolio mainly exploits structure within a block or sub-chunk; page reuse and stride prefetching concern addresses, not temporal delta coding.

**Audience checkpoint:** Our five page codecs do not maintain a cross-snapshot temporal reference — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 24 — Value locality depends on layout

**Purpose:** The same application can expose different redundancy under a different layout.

**Key messages:** Structure-of-arrays groups comparable fields; Array-of-structures interleaves unrelated fields; Choose the block boundary before measuring locality.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Do not assume reordering is free. Layout changes require all consumers to agree and can alter coalescing and cache behavior. Our codecs preserve byte order and do not silently reorder application structures.

**Audience checkpoint:** The same application can expose different redundancy under a different layout — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 25 — SIMT execution on gfx803

**Purpose:** Four wavefronts in one workgroup do not occupy four CUs.

**Key messages:** One wavefront contains 64 lanes; Lanes execute a common instruction with an active mask; A workgroup resides on one CU.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** The standalone portfolio can use one four-wave workgroup. The persistent measured backend uses four independent one-wave workgroups on four actual CUs. Be precise about that distinction when presenting per-CU scaling or team geometry.

**Audience checkpoint:** Four wavefronts in one workgroup do not occupy four CUs — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 26 — The page-to-lane mapping

**Purpose:** A full vector iteration spans four 64-byte cache lines.

**Key messages:** A 64-KiB page contains four 16-KiB sub-chunks; A wave loads 64 words = 256 bytes per iteration; 64 iterations cover one 16-KiB sub-chunk.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The Tier-2 sampler is smaller: only 16 lanes / 64 bytes per owner, or 256 bytes total. Never confuse the sample with a full 64-lane iteration. Use KiB for powers of 1024.

**Audience checkpoint:** A full vector iteration spans four 64-byte cache lines — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 27 — Ballot and population count

**Purpose:** For the toy mask 0x52, population count is three.

**Key messages:** Ballot produces one bit per participating lane; Population count gives the packed length; The mask travels with the compressed data.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The real ballot is 64 bits. Inactive lanes must not contribute stale predicate bits. The simulator emulates scalar population counts and vector prefix operations; actual wave issue time is not simply one scalar operation per byte.

**Audience checkpoint:** For the toy mask 0x52, population count is three — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 28 — Prefix rank enables compaction

**Purpose:** Exclusive rank avoids a serial output-pointer update per value.

**Key messages:** Count set bits strictly before each lane; Active lanes obtain consecutive output indices; The decoder uses the same ranks to gather.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** GCN uses the low/high masked-bit-count operations as a chained prefix computation. The high-half operation includes the low-half count through its input accumulator. Count inactive positions carefully; only selected lanes write.

**Audience checkpoint:** Exclusive rank avoids a serial output-pointer update per value — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 29 — Registers, LDS and occupancy

**Purpose:** Saving bytes is not free when the working state consumes GPU resources.

**Key messages:** VGPRs hold lane-private intermediate values; LDS holds tables and cooperative scratch; Higher resource use can reduce resident waves.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** An algorithm name does not determine occupancy. Compiler output, workgroup size and register allocation matter. Our measured code rejects private-memory spills instead of modeling them as free registers. Resource usage must be read from the actual code object.

**Audience checkpoint:** Saving bytes is not free when the working state consumes GPU resources — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 30 — Variable-length output needs coordination

**Purpose:** Output allocation is part of the codec cost.

**Key messages:** Each block produces a different byte count; Prefixes or running wave pointers locate output; Independent sub-chunks need lengths for decoding.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** A single wave can maintain a uniform pointer across iterations. Many workgroups may need a size pass and scan, reserved slots, or explicit allocation. Our finite buffers and metadata are real allocations; no unbounded host vector serves GPU output.

**Audience checkpoint:** Output allocation is part of the codec cost — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 31 — A 256-byte micro-sample

**Purpose:** The sample is 0.390625% of a 64-KiB page.

**Key messages:** Each owner loads the first 64-byte line only; 16 words per owner; 64 words per page; Keep the sampled first values for the codec loop.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Adjacent comparisons reset at each sub-chunk sample. A word-zero metric has 64 observations; pair metrics exclude the first word of each line. The current persistent kernel computes these features even when a benchmark fixes the codec offline.

**Audience checkpoint:** The sample is 0.390625% of a 64-KiB page — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 32 — The floating-point sign-bit trap

**Purpose:** Discard the sign bit before interpreting the exponent prefix.

**Key messages:** Adjacent small floats can alternate signs; Raw XOR then has its top bit set; Shift XOR left once before counting matching prefix bits.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** IEEE-754 FP32 uses sign bit 31, exponent bits 30..23 and fraction bits 22..0. The shift moves exponent bits to the top. Normalize the hardware zero-input sentinel before using a leading-bit count. Exclude zero words; same exponent alone does not imply low mantissa entropy. This feature assumes FP32: packed FP16 values need different exponent extraction.

**Audience checkpoint:** Discard the sign bit before interpreting the exponent prefix — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 33 — A feature score is not a compression guarantee

**Purpose:** Use the sample to propose a codec; validate the actual output size.

**Key messages:** Sparse samples can miss a dense page tail; Adjacent-delta similarity differs from base-delta width; Similar exponents can coexist with random mantissas.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** An E threshold of six matching exponent-prefix bits is a heuristic. D may suggest BDI but a drifting ramp can exceed the block base range. The current experiments use fixed codec choices and therefore do not establish adaptive selector accuracy.

**Audience checkpoint:** Use the sample to propose a codec; validate the actual output size — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 34 — Zero-Mask encoding

**Purpose:** The format exploits exact word sparsity, not small magnitudes.

**Key messages:** For each 256-byte block, emit a 64-bit nonzero bitmap; Append selected words in increasing lane order; No numerical approximation is performed.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** An FP32 negative-zero word has a nonzero sign bit and must be stored to preserve bits. A tiny nonzero floating-point value is also stored. Explain bitmap endianness separately from diagram reading direction.

**Audience checkpoint:** The format exploits exact word sparsity, not small magnitudes — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 35 — Zero-Mask reconstruction

**Purpose:** Both directions use the same mask and rank relation.

**Key messages:** Load the bitmap and compute each lane rank; A clear bit reconstructs a literal zero word; A set bit reads its ranked packed word.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Trace lane 6: its rank is two, so it reads packed[2]=2. Lane 5 has rank two too, but its bit is clear and it writes zero. This distinguishes a position calculation from permission to access the compact payload.

**Audience checkpoint:** Both directions use the same mask and rank relation — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 36 — Zero-Mask size economics

**Purpose:** Exactly 62 nonzeros break even before page framing.

**Key messages:** 16 nonzeros: 8 + 64 = 72 bytes; All zeros: only the 8-byte mask; All nonzeros: 264 bytes, so raw fallback is necessary.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** At least three zero words are needed for strict block shrinkage. Our safety guard works on the entire 16-KiB candidate, not necessarily every block: one expanded block may be offset by other compact blocks. Final framing still adds a 64-byte page header.

**Audience checkpoint:** Exactly 62 nonzeros break even before page framing — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 37 — The original Base-Delta-Immediate idea

**Purpose:** Our SIMT-BDI is inspired by BDI, not a complete reproduction.

**Key messages:** One base describes clustered large values; An implicit zero base describes small immediate values; An encoding selector chooses a supported base/width combination.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The PACT 2012 design explicitly handles mixtures of low-dynamic-range values around a nonzero base and small values near zero. Its evaluated cache-line encoding choices differ from our 256-byte, 32-bit-word GPU block.

**Audience checkpoint:** Our SIMT-BDI is inspired by BDI, not a complete reproduction — ask a participant to justify this using the example.

**Sources / provenance:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

**Related original algorithm:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

## Slide 38 — Our SIMT-BDI block format

**Purpose:** The GPU aligned header is 16 bytes, not 8 bytes.

**Key messages:** Use the first nonzero word as a shared base; Choose one signed-delta width for the block; A nonzero mask preserves literal zeros.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The original BDI paper evaluates several base/width encodings and immediate values. Our GPU variant is a specific shared-base, 32-bit word scheme. The Go reference also has a different 13-byte header and can choose implicit-base versus implicit-zero mode.

**Audience checkpoint:** The GPU aligned header is 16 bytes, not 8 bytes — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

## Slide 39 — BDI encoding example

**Purpose:** Zero words are omitted; a zero delta can still be explicitly stored.

**Key messages:** Input words: 0, 1000, 1003, 998, 0, 1001; Base = 1000; nonzero positions = 1,2,3,5; Every emitted delta fits a signed byte.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Bit two is set because 1003 is nonzero, while a stored delta zero represents the base 1000. This is a six-word reduced example, not a complete 64-word encoded block. GPU format size is 16 plus padded delta bytes.

**Audience checkpoint:** Zero words are omitted; a zero delta can still be explicitly stored — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

## Slide 40 — BDI reconstruction and width choice

**Purpose:** Zero extension of 0xFE would reconstruct the wrong value.

**Key messages:** Gather the delta using the nonzero-mask rank; Sign-extend the stored 8- or 16-bit value; Add the base using the agreed 32-bit arithmetic.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** One outlier can widen the whole block to 16 or 32 bits. Select width using widened signed subtraction and overflow checks; encode/decode 32-bit wrap consistently where applicable. Leading-sign-bit hardware results must be interpreted against the ISA semantics.

**Audience checkpoint:** Zero extension of 0xFE would reconstruct the wrong value — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

## Slide 41 — Adjacent deltas versus base deltas

**Purpose:** A good D score is a candidate hint, not proof of byte deltas.

**Key messages:** A ramp can have tiny neighbor differences; The distance from its first value grows across the block; A width vote must inspect actual base deltas.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** This 64-word ramp begins at 1000 and increments by 100, ending at 7300. All adjacent differences fit eight bits; the final base delta does not. Distinguish our SIMT variant from the richer original BDI candidate set.

**Audience checkpoint:** A good D score is a candidate hint, not proof of byte deltas — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

## Slide 42 — Original BPC and Wavefront-BPC

**Purpose:** The algorithm label does not imply byte-format compatibility.

**Key messages:** Original: neighboring deltas, then bit planes and plane XOR; Original: zero-plane runs and frequent-pattern codes; Our variant: sign rotation and zero-plane masks.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Original 32-bit adjacent differences can require 33 bits and preserve an initial base for reconstruction. Our implementation does not apply that neighboring-delta stage and does not reproduce the original frequent-pattern token set. It targets an inexpensive SIMT transform.

**Audience checkpoint:** The algorithm label does not imply byte-format compatibility — ask a participant to justify this using the example.

**Sources / provenance:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 43 — Bit planes transpose the representation

**Purpose:** The four planes are 1111, 0000, 0011 and 0101.

**Key messages:** Rows initially represent words; A plane collects the same bit from every word; Repeated high-order patterns become simple planes.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Read plane strings in word order, not as a claim about machine byte order. The production transform handles two independent 32-by-32 tiles per 64-lane iteration. This toy omits sign rotation to make transposition visible.

**Audience checkpoint:** The four planes are 1111, 0000, 0011 and 0101 — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 44 — Rotate the FP32 sign into bit zero

**Purpose:** This is a bit permutation and is exactly reversible.

**Key messages:** Original order: sign, exponent, fraction; Rotate left by one before transposition; Keep the sign plane separate from exponent differencing.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** After rotation, exponent bits occupy 31..24, fraction 23..1 and sign bit zero. No conversion to floating-point numbers occurs, so signed zero and NaN payloads survive. This FP-oriented variant differs from the original BPC paper transformation.

**Audience checkpoint:** This is a bit permutation and is exactly reversible — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 45 — Adjacent-plane XOR

**Purpose:** Similar adjacent planes become zeros without coupling the sign plane.

**Key messages:** Keep plane 31 unchanged; For b = 1..30, emit Q[b] = P[b] XOR P[b+1]; Keep sign plane zero unchanged.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The figure is a reduced-width conceptual example. Our encoder stores zero-plane masks and nonzero planes. It does not claim every random mantissa compresses, nor that this is the exact token scheme in the original BPC publication.

**Audience checkpoint:** Similar adjacent planes become zeros without coupling the sign plane — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 46 — Reverse the XOR with a suffix scan

**Purpose:** The sign plane is excluded from the scan.

**Key messages:** Recover planes from the most significant plane downward; Use strides 1, 2, 4, 8 and 16 in parallel; Undo the transpose and rotate the sign back.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** Each butterfly stage reads the previous-stage values through cross-lane operations. Predicate b+stride<32 prevents crossing into the other tile; sign lane zero never participates. Transposition is reversible and the final right rotation restores original words.

**Audience checkpoint:** The sign plane is excluded from the scan — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 47 — BPC size and data sensitivity

**Purpose:** Shared exponents help only if enough transformed planes become zero.

**Key messages:** A 32-word tile uses a 4-byte zero-plane mask; Each nonzero encoded plane adds four bytes; Random lower planes can dominate the output.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** At q=32, a 128-byte tile expands to 132 bytes. q=31 breaks even; strict shrinkage needs q<=30. The 256-byte iteration has two masks and up to 64 payload planes. Whole-sub-chunk fallback bounds expansion.

**Audience checkpoint:** Shared exponents help only if enough transformed planes become zero — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Related original algorithm:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

## Slide 48 — Cooperative dictionary search

**Purpose:** Dictionary size and search policy are explicit GPU design choices.

**Key messages:** Hash four-byte prefixes in parallel; Use a 2-KiB table: 1024 two-byte entries per owner; Elect one writer when lanes collide.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** The persistent implementation sorts hash/lane keys with bitonic shuffles for unique writers. It selects a bounded match per 256-byte mini-block rather than reproducing a production CPU LZ4 parser. The 2-KiB table differs from the earlier 4-KiB planning target.

**Audience checkpoint:** Dictionary size and search policy are explicit GPU design choices — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 49 — Our GPU mini-block container

**Purpose:** The GPU payload is not one generic raw LZ4 block.

**Key messages:** Each 16-KiB owner contains 64 mini-blocks; A 128-byte directory stores 64 two-byte lengths; Each mini-block has a bounded LZ4-like parse.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The envelope provides independent boundaries and helps parallel decoding. Go reference LZ4 and this GPU mini-block format are separate contracts; their compressed byte slices need not match. Validate the decoded bytes and dispatch with the correct container magic.

**Audience checkpoint:** The GPU payload is not one generic raw LZ4 block — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 50 — Parallel match copying

**Purpose:** Parallel back-reference copies require more than a prefix sum.

**Key messages:** Literal output positions are independent; A match may read bytes being generated by the match itself; A decoder needs dependency-safe history handling.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Our bounded GPU mini-block decoder uses LDS history and word-aligned matches. A general LZ4 decoder must handle arbitrary byte offsets and valid overlap. Do not generalize the simplified match-copy example to every dictionary stream.

**Audience checkpoint:** Parallel back-reference copies require more than a prefix sum — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 51 — GDeflate is parallelized DEFLATE

**Purpose:** GDeflate in this project uses Huffman coding, not ANS.

**Key messages:** Keep LZ77 and Huffman token semantics; Reorganize packet consumption for 32 logical bit streams; Expose decode parallelism within a tile.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** The official format reformats DEFLATE bit consumption for 32-way decoding. Raw pages are distinct from the DirectStorage tile-stream wrapper. The implementation here emits genuine raw GDeflate pages, not the earlier independent-DEFLATE-tile surrogate.

**Audience checkpoint:** GDeflate in this project uses Huffman coding, not ANS — ask a participant to justify this using the example.

**Sources / provenance:** Microsoft DirectStorage GDeflate reference: https://github.com/microsoft/DirectStorage/tree/main/GDeflate ; detailed format: https://github.com/microsoft/DirectStorage/blob/main/GDeflate/GDeflate/README.md

## Slide 52 — Mapping 32 streams onto a wave64

**Purpose:** 32 logical bit streams do not imply a 32-lane AMD wavefront.

**Key messages:** All 64 lanes cooperate on loads and match work; The lower 32 lanes own the logical packet streams; Decoder history and table accesses are charged.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The persistent backend still uses wave64. Raw bitstream ordering, packet reservation and deferred distance turns must follow the decoder schedule. More scratch and table work are genuine resource costs even when the wire format is interoperable.

**Audience checkpoint:** 32 logical bit streams do not imply a 32-lane AMD wavefront — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 53 — Our bounded dynamic Huffman profile

**Purpose:** This is a frequency-selected profile, not an optimal general tree builder.

**Key messages:** Histogram the literal bytes; Assign the two most frequent literals two-bit codes; Use a complete bounded tree for other symbols.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Check Kraft: 2/4 + 228/512 + 56/1024 = 1. The remaining 284 literal/length symbols include unused symbols and the end marker. Additional histogram/source passes and code-length headers can outweigh entropy savings on small or random data.

**Audience checkpoint:** This is a frequency-selected profile, not an optimal general tree builder — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 54 — Decoder stages and dependencies

**Purpose:** Parallel bit parsing does not remove all LZ77 history dependencies.

**Key messages:** Construct canonical Huffman tables; Consume stream packets in the specified order; Resolve matches before publishing final output.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** Our Go decoder accepts stored, fixed and dynamic blocks. The optimized GPU encoder uses the bounded two-tier profile. The GPU decoder uses explicit history scratch and status checks; CRC and independent upstream fixtures test correctness. No nvCOMP-throughput equivalence is claimed.

**Audience checkpoint:** Parallel bit parsing does not remove all LZ77 history dependencies — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 55 — Which redundancy fits which codec?

**Purpose:** There is no universal best codec.

**Key messages:** Choose from observed value structure; A family match is a hypothesis to test; Mixed pages may need different sub-chunk decisions.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** This table is qualitative guidance from mechanisms, not a measured universal ranking. Our fixed-codec benchmark favors representative sparse and stencil inputs. Always include a bypass option and a measured selection cost.

**Audience checkpoint:** There is no universal best codec — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 56 — Execution tradeoffs on a GPU

**Purpose:** Use measured instructions and traffic, not algorithm names as timing weights.

**Key messages:** A stronger parser often saves bytes but costs work; Encode and decode bottlenecks can differ; Scratch and output packing affect occupancy.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Avoid presenting qualitative complexity as a promised throughput order. A particular decoder may be fast while its encoder is slow. The earlier GB/s targets are not measurements; compiled-kernel results are required for this backend.

**Audience checkpoint:** Use measured instructions and traffic, not algorithm names as timing weights — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 57 — A 64-byte page header

**Purpose:** The sums equal 64 bytes; lengths enable bounded stream parsing.

**Key messages:** Identify the codec and original virtual page; Record four stored sub-chunk lengths and raw/compressed flags; Protect each original sub-chunk with CRC32.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** CMP1 and SMP1 distinguish CPU/reference and GPU-format contracts. The physical DMA backend assembles a finalized header from GPU results after sub-chunks finish; this is not a claim that all future sizes were known before cut-through began.

**Audience checkpoint:** The sums equal 64 bytes; lengths enable bounded stream parsing — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 58 — Fallback bounds space expansion

**Purpose:** Fallback bounds stored space; it does not refund encoding work.

**Key messages:** Encode a 16-KiB candidate into bounded staging; If candidate size is at least 16 KiB, store raw; Clear that sub-chunk bit in the page mask.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** A failed attempt still consumed loads, instructions, and possibly copies or CRC. Wire envelopes, queue traffic and reserved buffers are outside this stored-page bound. Random-data bypass policy can avoid wasted work only if its decision is accurate and charged.

**Audience checkpoint:** Fallback bounds stored space; it does not refund encoding work — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 59 — When does compression save time?

**Purpose:** This inequality is a simplified serial-path test, not our simulator timing model.

**Key messages:** Let U be raw bytes and C be stored payload bytes; Bandwidth B determines only the transfer term; Codec, framing and contention costs must also fit.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** Assume transfer and codec stages do not overlap and B is effective payload bandwidth. Tc and Td must include their actual traffic effects; To includes other overheads. Real packet overhead, overlap and shared resources require measurement rather than blindly adding isolated latencies.

**Audience checkpoint:** This inequality is a simplified serial-path test, not our simulator timing model — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 60 — A break-even example

**Purpose:** Fast links leave little time to pay for software codecs.

**Key messages:** Illustrative U = 64 KiB and C = 16 KiB; Saved bytes = 49,152; The same byte saving buys very different time budgets.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** These are arithmetic examples using decimal bandwidth, with no packet, queue or contention model. They are not measured page latencies. Ask the audience whether a codec taking 100 microseconds can pay at each rate before introducing the real results.

**Audience checkpoint:** Fast links leave little time to pay for software codecs — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 61 — Compression traffic amplification

**Purpose:** Fewer link bytes can coexist with more memory-system work.

**Key messages:** Read the original and write an encoded candidate; Read encoded bytes and write reconstructed output; Add tables, scratch, CRC and queue requests.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** Some requests hit cache, so L2 request bytes cannot be called HBM traffic. Our counters distinguish DRAM-admitted bytes during the ROI from queue requests. Deferred dirty writebacks after the ROI are excluded from those DRAM counters.

**Audience checkpoint:** Fewer link bytes can coexist with more memory-system work — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 62 — Coherence and cache allocation

**Purpose:** Our measured backend does not promise pollution-free L2 behavior.

**Key messages:** A streaming read must see the latest dirty data; Cache bypass policy and coherence are distinct; The measured path uses coherent GLC accesses.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** The previous blanket no-allocation policy was removed from physical-performance claims. Dirty L2 data must be observed. GLC flags and routing are modeled; the current persistent kernel is not evidence that arbitrary SLC behavior is stock gfx803 hardware.

**Audience checkpoint:** Our measured backend does not promise pollution-free L2 behavior — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 63 — Cut-through and prefetch are different

**Purpose:** Earlier work is useful only if resources and frame lifetimes permit it.

**Key messages:** Cut-through overlaps sub-chunks within a transfer; Prefetch starts a future page before it is demanded; Both need real buffers and dependency tracking.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** A four-wave workgroup cannot span CUs; our physical backend uses separate workgroups. Ideal pipeline equations are useful intuition but cannot replace measured kernel/cache/network execution. Prefetch cannot increase codec service capacity indefinitely.

**Audience checkpoint:** Earlier work is useful only if resources and frame lifetimes permit it — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 64 — The executable stride baseline

**Purpose:** A wrong prediction still pays its full transfer and decode cost.

**Key messages:** Learn two equal nonzero page deltas; Predict one page ahead without reading future addresses; Use the other frame; wait without duplicating a request.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Only one speculative request is allowed. The simple mechanism drains it before the next lookup, including after a wrong prediction. It stores 80 bytes of history/counters/tags/flags in an existing VRAM allocation and uses two real frames. This is software paging, not native UVM.

**Audience checkpoint:** A wrong prediction still pays its full transfer and decode cost — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 65 — The experiment contract

**Purpose:** Raw demand, raw prefetch, codec demand and codec prefetch must all be compared.

**Key messages:** Two discrete simulated GPUs, 16 CUs each; Twenty fresh configurations: five matched four-way comparisons; All outputs, final frames and counters were checked.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Snapshot measured 30 October 2026; deck assembled 1 November 2026. Codec paths include GPU CRC; raw DMA has no software CRC. A custom finite DMA frontend is modeled hardware, not stock AMD SDMA. These are microbenchmarks, not native-UVM or silicon results.

**Audience checkpoint:** Raw demand, raw prefetch, codec demand and codec prefetch must all be compared — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 66 — Sparse data: prefetch hides codec delay

**Purpose:** Compare elapsed time, not the count of demand-initiated fetches.

**Key messages:** Codec path time falls by 27.5 percent; Codec-prefetch / raw-prefetch speedup: 0.761x; Useful compressed prefetches: 5; all still late.

**Visual walkthrough:** Read all four bar labels, then compare codec demand to codec prefetch and raw prefetch to codec prefetch.

**Explain:** Measured simulation row: stride-sparse-16. Total transfers remain 8 with 6 evictions; prefetch changes scheduling, not bytes moved. Speedup is raw-prefetch time divided by codec-prefetch time. At 25 MB/s the limit is imposed and extreme; do not call it normal PCIe bandwidth. Oversubscription uses 1.25 MiB of backing, 1 MiB available VRAM and two frames.

**Audience checkpoint:** Compare elapsed time, not the count of demand-initiated fetches — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 67 — Stencil data: BDI still pays execution costs

**Purpose:** Compare elapsed time, not the count of demand-initiated fetches.

**Key messages:** Codec path time falls by 26.1 percent; Codec-prefetch / raw-prefetch speedup: 0.708x; Useful compressed prefetches: 5; all still late.

**Visual walkthrough:** Read all four bar labels, then compare codec demand to codec prefetch and raw prefetch to codec prefetch.

**Explain:** Measured simulation row: stride-stencil-16. Total transfers remain 8 with 6 evictions; prefetch changes scheduling, not bytes moved. Speedup is raw-prefetch time divided by codec-prefetch time. At 25 MB/s the limit is imposed and extreme; do not call it normal PCIe bandwidth. Oversubscription uses 1.25 MiB of backing, 1 MiB available VRAM and two frames.

**Audience checkpoint:** Compare elapsed time, not the count of demand-initiated fetches — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 68 — A severely throttled peer link

**Purpose:** Compare elapsed time, not the count of demand-initiated fetches.

**Key messages:** Codec path time falls by 11.2 percent; Codec-prefetch / raw-prefetch speedup: 1.661x; Useful compressed prefetches: 5; all still late.

**Visual walkthrough:** Read all four bar labels, then compare codec demand to codec prefetch and raw prefetch to codec prefetch.

**Explain:** Measured simulation row: stride-sparse-0.025. Total transfers remain 8 with 6 evictions; prefetch changes scheduling, not bytes moved. Speedup is raw-prefetch time divided by codec-prefetch time. At 25 MB/s the limit is imposed and extreme; do not call it normal PCIe bandwidth. Oversubscription uses 1.25 MiB of backing, 1 MiB available VRAM and two frames.

**Audience checkpoint:** Compare elapsed time, not the count of demand-initiated fetches — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 69 — Oversubscription does not gain resident capacity

**Purpose:** Compare elapsed time, not the count of demand-initiated fetches.

**Key messages:** Codec path time falls by 33.1 percent; Codec-prefetch / raw-prefetch speedup: 0.823x; Useful compressed prefetches: 18; all still late.

**Visual walkthrough:** Read all four bar labels, then compare codec demand to codec prefetch and raw prefetch to codec prefetch.

**Explain:** Measured simulation row: stride-oversub. Total transfers remain 24 with 22 evictions; prefetch changes scheduling, not bytes moved. Speedup is raw-prefetch time divided by codec-prefetch time. At 25 MB/s the limit is imposed and extreme; do not call it normal PCIe bandwidth. Oversubscription uses 1.25 MiB of backing, 1 MiB available VRAM and two frames.

**Audience checkpoint:** Compare elapsed time, not the count of demand-initiated fetches — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 70 — Little independent work means little hiding

**Purpose:** Prefetching does not make an expensive codec disappear.

**Key messages:** Sparse memory-only consumer at 16 GB/s; Codec demand: 6.259 ms; codec prefetch: 6.046 ms; Raw prefetch: 1.508 ms.

**Visual walkthrough:** Define each variable and its units before evaluating the equation.

**Explain:** The same eight-page sparse input now has zero extra arithmetic rounds. It still reads every word. Contrast with 27.5 percent codec time reduction when there is independent arithmetic to overlap. Single realizations do not establish significance for tiny raw differences.

**Audience checkpoint:** Prefetching does not make an expensive codec disappear — ask a participant to justify this using the example.

**Sources / provenance:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.

## Slide 71 — A practical codec decision sequence

**Purpose:** Choose the cheapest complete path that satisfies correctness.

**Key messages:** Check exact sparsity, base range, plane structure and repetition; Estimate benefit using measured stage and traffic costs; Retain bypass and validate against raw-prefetch.

**Visual walkthrough:** Follow the arrows in order.

**Explain:** A deployment selector needs charged sampling and decision costs. Our fixed-codec comparisons demonstrate opportunities, not selector accuracy. Under HBM saturation or unpredictable demand, additional compression and prefetch traffic may be harmful.

**Audience checkpoint:** Choose the cheapest complete path that satisfies correctness — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 72 — Correctness is part of the format

**Purpose:** CRC is useful error detection, not a substitute for decoder validation.

**Key messages:** Round-trip bytes, not just floating-point equality; Reject bad lengths, widths, offsets and truncated streams; Test signed deltas, masks, overflow and wrong predictions.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Our two emulator fixes most relevant to the new consumer preserve explicit EXEC writes and correctly handle VCC half-register aliases. Both are existing ISA semantics, not free timing shortcuts. Independent GDeflate fixtures strengthen format interoperability checks.

**Audience checkpoint:** CRC is useful error detection, not a substitute for decoder validation — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 73 — Evidence and open questions

**Purpose:** Keep algorithm correctness, format compatibility and performance claims separate.

**Key messages:** Five codecs have functional implementations; The latest stride timing sweep measures Zero-Mask and SIMT-BDI; No general application speedup follows from these toy streams.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The installed ROCm compiler requires an optional-machine-pass workaround; no private spills are accepted. The absolute timings describe the current prototype. Historical all-five-codec transfer-only snapshots are separate from the latest two-codec prefetch sweep.

**Audience checkpoint:** Keep algorithm correctness, format compatibility and performance claims separate — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 74 — Exercises for the audience

**Purpose:** Use the decoder to test whether your encoder explanation is complete.

**Key messages:** Encode and reconstruct a sparse eight-word block; Choose the BDI width after adding one outlier; Explain why matching exponents may still compress poorly.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** Answers: bitmap positions are essential; the large base residual does not fit signed 16 bits; random mantissa planes can dominate; raw-prefetch is the appropriate control. Ask participants to explain their bit ordering and metadata assumptions.

**Audience checkpoint:** Use the decoder to test whether your encoder explanation is complete — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

## Slide 75 — Primary sources and code

**Purpose:** The presenter guide contains direct links and per-slide source pointers.

**Key messages:** Information theory: Shannon and MIT lecture notes; Formats and original research: LZ4, DEFLATE, BDI, BPC, GDeflate; Implementation and evidence: local source and sealed result files.

**Visual walkthrough:** Read the table from the first column across; trace positions or fields in the displayed order.

**Explain:** The source list distinguishes conceptual algorithm background from repository-specific variants. All toy diagrams and examples are authored anew rather than copied from paper figures. No target throughput is presented as an experimental result.

**Audience checkpoint:** The presenter guide contains direct links and per-slide source pointers — ask a participant to justify this using the example.

**Sources / provenance:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md


## Source index

**Shannon:** Shannon (1948), A Mathematical Theory of Communication: https://onlinelibrary.wiley.com/doi/10.1002/j.1538-7305.1948.tb01338.x

**MIT:** MIT 6.441 (2010), lectures 1, 4, 5 and 6: https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/

**BDI:** Pekhimenko et al. (PACT 2012), original Base-Delta-Immediate: https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf

**BPC:** Kim et al. (ISCA 2016), original Bit-Plane Compression: https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf

**LZ4:** Official LZ4 block specification: https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md

**RFC:** RFC 1951, DEFLATE: https://www.rfc-editor.org/rfc/rfc1951

**GDeflate:** Microsoft DirectStorage GDeflate reference: https://github.com/microsoft/DirectStorage/tree/main/GDeflate ; detailed format: https://github.com/microsoft/DirectStorage/blob/main/GDeflate/GDeflate/README.md

**Repo:** Local implementation: mgpusim/compression/blocks.go; kernels/persistent_lib.clh; kernels/persistent.cl; GDEFLATE.md; benchmarks/phase2/gpu/scenarios.cl; docs/PHYSICAL_EXECUTION_AUDIT.md

**Results:** Measured snapshot: mgpusim/benchmarks/phase2/prefetch-results/summary.json and comparisons.csv (30 October 2026). Source-sealed snapshot, not a claim about future revisions.