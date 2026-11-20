# Compression tutorial: slide map

Audience: GPU/software architects; basic binary arithmetic assumed. Suggested delivery: two 60-minute sessions, plus optional exercises. All diagrams remain editable in LaTeX.

01. **Orientation / Compression and decompression** — Visual: flow. Teaching point: Fewer bytes are useful only when the system finishes sooner.
02. **Orientation / The learning route** — Visual: table. Teaching point: Keep representation, execution and deployment separate.
03. **Theory / Lossless reconstruction** — Visual: math. Teaching point: Equal numerical values are not always equal bit patterns.
04. **Theory / Self-information** — Visual: math. Teaching point: Probability supplies a useful code-length target.
05. **Theory / Entropy is an average** — Visual: math. Teaching point: Always state the source model and symbol alphabet.
06. **Theory / A complete entropy example** — Visual: table. Teaching point: Entropy = 1.75 bits/symbol; 16 symbols suggest 28 bits.
07. **Theory / The lossless source-coding bound** — Visual: math. Teaching point: This bound describes an average, not every individual file.
08. **Theory / Order changes what a model can exploit** — Visual: table. Teaching point: A histogram alone cannot describe all compressibility.
09. **Theory / Why every file cannot shrink** — Visual: math. Teaching point: Some inputs must remain raw or expand.
10. **Theory / Transforms do not destroy information** — Visual: flow. Teaching point: Delta coding and transposition expose redundancy; they do not create it.
11. **Theory / Compression ratio has a denominator** — Visual: math. Teaching point: Ratio, space saved and speedup are three different quantities.
12. **Families / A map of algorithm families** — Visual: table. Teaching point: A family names a mechanism, not a guaranteed ranking.
13. **Families / Run-length encoding** — Visual: table. Teaching point: With 8-bit symbols and counts: 12 bytes become 6 bytes.
14. **Families / Bitmap omission** — Visual: table. Teaching point: The mask preserves the positions that compaction removes.
15. **Families / Prediction and residuals** — Visual: table. Teaching point: A wide absolute value may need only a narrow residual.
16. **Families / The Huffman tree** — Visual: tree. Teaching point: A codeword ends at a leaf, so the decoder knows when to restart.
17. **Families / Huffman coding by hand** — Visual: table. Teaching point: Total = 28 payload bits; a codebook still has a cost.
18. **Families / Arithmetic coding and ANS** — Visual: flow. Teaching point: These are entropy-coding mechanisms, not dictionary match finders.
19. **Families / LZ77 dictionary references** — Visual: table. Teaching point: Repeated byte sequences become references to earlier output.
20. **Families / LZ4 sequence format** — Visual: table. Teaching point: A sequence description is not automatically a valid complete block.
21. **Families / DEFLATE combines two mechanisms** — Visual: flow. Teaching point: A better token histogram can help even when long matches are scarce.
22. **GPU foundations / Address locality and value locality** — Visual: table. Teaching point: A cache hit and a compressible value are different observations.
23. **GPU foundations / Temporal value similarity** — Visual: table. Teaching point: Our five page codecs do not maintain a cross-snapshot temporal reference.
24. **GPU foundations / Value locality depends on layout** — Visual: table. Teaching point: The same application can expose different redundancy under a different layout.
25. **GPU foundations / SIMT execution on gfx803** — Visual: flow. Teaching point: Four wavefronts in one workgroup do not occupy four CUs.
26. **GPU foundations / The page-to-lane mapping** — Visual: table. Teaching point: A full vector iteration spans four 64-byte cache lines.
27. **GPU foundations / Ballot and population count** — Visual: table. Teaching point: For the toy mask 0x52, population count is three.
28. **GPU foundations / Prefix rank enables compaction** — Visual: table. Teaching point: Exclusive rank avoids a serial output-pointer update per value.
29. **GPU foundations / Registers, LDS and occupancy** — Visual: table. Teaching point: Saving bytes is not free when the working state consumes GPU resources.
30. **GPU foundations / Variable-length output needs coordination** — Visual: flow. Teaching point: Output allocation is part of the codec cost.
31. **Sampler / A 256-byte micro-sample** — Visual: table. Teaching point: The sample is 0.390625% of a 64-KiB page.
32. **Sampler / The floating-point sign-bit trap** — Visual: table. Teaching point: Discard the sign bit before interpreting the exponent prefix.
33. **Sampler / A feature score is not a compression guarantee** — Visual: flow. Teaching point: Use the sample to propose a codec; validate the actual output size.
34. **Zero-Mask / Zero-Mask encoding** — Visual: table. Teaching point: The format exploits exact word sparsity, not small magnitudes.
35. **Zero-Mask / Zero-Mask reconstruction** — Visual: table. Teaching point: Both directions use the same mask and rank relation.
36. **Zero-Mask / Zero-Mask size economics** — Visual: math. Teaching point: Exactly 62 nonzeros break even before page framing.
37. **SIMT-BDI / The original Base-Delta-Immediate idea** — Visual: table. Teaching point: Our SIMT-BDI is inspired by BDI, not a complete reproduction.
38. **SIMT-BDI / Our SIMT-BDI block format** — Visual: table. Teaching point: The GPU aligned header is 16 bytes, not 8 bytes.
39. **SIMT-BDI / BDI encoding example** — Visual: table. Teaching point: Zero words are omitted; a zero delta can still be explicitly stored.
40. **SIMT-BDI / BDI reconstruction and width choice** — Visual: table. Teaching point: Zero extension of 0xFE would reconstruct the wrong value.
41. **SIMT-BDI / Adjacent deltas versus base deltas** — Visual: table. Teaching point: A good D score is a candidate hint, not proof of byte deltas.
42. **Wavefront-BPC / Original BPC and Wavefront-BPC** — Visual: table. Teaching point: The algorithm label does not imply byte-format compatibility.
43. **Wavefront-BPC / Bit planes transpose the representation** — Visual: table. Teaching point: The four planes are 1111, 0000, 0011 and 0101.
44. **Wavefront-BPC / Rotate the FP32 sign into bit zero** — Visual: math. Teaching point: This is a bit permutation and is exactly reversible.
45. **Wavefront-BPC / Adjacent-plane XOR** — Visual: table. Teaching point: Similar adjacent planes become zeros without coupling the sign plane.
46. **Wavefront-BPC / Reverse the XOR with a suffix scan** — Visual: math. Teaching point: The sign plane is excluded from the scan.
47. **Wavefront-BPC / BPC size and data sensitivity** — Visual: math. Teaching point: Shared exponents help only if enough transformed planes become zero.
48. **Warp-LZ4 / Cooperative dictionary search** — Visual: flow. Teaching point: Dictionary size and search policy are explicit GPU design choices.
49. **Warp-LZ4 / Our GPU mini-block container** — Visual: table. Teaching point: The GPU payload is not one generic raw LZ4 block.
50. **Warp-LZ4 / Parallel match copying** — Visual: table. Teaching point: Parallel back-reference copies require more than a prefix sum.
51. **GDeflate / GDeflate is parallelized DEFLATE** — Visual: flow. Teaching point: GDeflate in this project uses Huffman coding, not ANS.
52. **GDeflate / Mapping 32 streams onto a wave64** — Visual: table. Teaching point: 32 logical bit streams do not imply a 32-lane AMD wavefront.
53. **GDeflate / Our bounded dynamic Huffman profile** — Visual: table. Teaching point: This is a frequency-selected profile, not an optimal general tree builder.
54. **GDeflate / Decoder stages and dependencies** — Visual: flow. Teaching point: Parallel bit parsing does not remove all LZ77 history dependencies.
55. **Comparison / Which redundancy fits which codec?** — Visual: table. Teaching point: There is no universal best codec.
56. **Comparison / Execution tradeoffs on a GPU** — Visual: table. Teaching point: Use measured instructions and traffic, not algorithm names as timing weights.
57. **Formats / A 64-byte page header** — Visual: table. Teaching point: The sums equal 64 bytes; lengths enable bounded stream parsing.
58. **Formats / Fallback bounds space expansion** — Visual: math. Teaching point: Fallback bounds stored space; it does not refund encoding work.
59. **Systems / When does compression save time?** — Visual: math. Teaching point: This inequality is a simplified serial-path test, not our simulator timing model.
60. **Systems / A break-even example** — Visual: table. Teaching point: Fast links leave little time to pay for software codecs.
61. **Systems / Compression traffic amplification** — Visual: flow. Teaching point: Fewer link bytes can coexist with more memory-system work.
62. **Systems / Coherence and cache allocation** — Visual: flow. Teaching point: Our measured backend does not promise pollution-free L2 behavior.
63. **Systems / Cut-through and prefetch are different** — Visual: table. Teaching point: Earlier work is useful only if resources and frame lifetimes permit it.
64. **Systems / The executable stride baseline** — Visual: table. Teaching point: A wrong prediction still pays its full transfer and decode cost.
65. **Measured evidence / The experiment contract** — Visual: table. Teaching point: Raw demand, raw prefetch, codec demand and codec prefetch must all be compared.
66. **Measured evidence / Sparse data: prefetch hides codec delay** — Visual: bars. Teaching point: Compare elapsed time, not the count of demand-initiated fetches.
67. **Measured evidence / Stencil data: BDI still pays execution costs** — Visual: bars. Teaching point: Compare elapsed time, not the count of demand-initiated fetches.
68. **Measured evidence / A severely throttled peer link** — Visual: bars. Teaching point: Compare elapsed time, not the count of demand-initiated fetches.
69. **Measured evidence / Oversubscription does not gain resident capacity** — Visual: bars. Teaching point: Compare elapsed time, not the count of demand-initiated fetches.
70. **Measured evidence / Little independent work means little hiding** — Visual: math. Teaching point: Prefetching does not make an expensive codec disappear.
71. **Decision / A practical codec decision sequence** — Visual: flow. Teaching point: Choose the cheapest complete path that satisfies correctness.
72. **Decision / Correctness is part of the format** — Visual: table. Teaching point: CRC is useful error detection, not a substitute for decoder validation.
73. **Decision / Evidence and open questions** — Visual: table. Teaching point: Keep algorithm correctness, format compatibility and performance claims separate.
74. **Discussion / Exercises for the audience** — Visual: table. Teaching point: Use the decoder to test whether your encoder explanation is complete.
75. **References / Primary sources and code** — Visual: table. Teaching point: The presenter guide contains direct links and per-slide source pointers.
