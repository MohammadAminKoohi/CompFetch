# Coverage and scope

The deck contains 75 slides. Slide numbering matches the PDF and presenter guide.

## Covered

- **Orientation:** slides 1–2. Compression and decompression; The learning route.

- **Theory:** slides 3–11. Lossless reconstruction; Self-information; Entropy is an average; A complete entropy example; The lossless source-coding bound; Order changes what a model can exploit; Why every file cannot shrink; Transforms do not destroy information; Compression ratio has a denominator.

- **Families:** slides 12–21. A map of algorithm families; Run-length encoding; Bitmap omission; Prediction and residuals; The Huffman tree; Huffman coding by hand; Arithmetic coding and ANS; LZ77 dictionary references; LZ4 sequence format; DEFLATE combines two mechanisms.

- **GPU foundations:** slides 22–30. Address locality and value locality; Temporal value similarity; Value locality depends on layout; SIMT execution on gfx803; The page-to-lane mapping; Ballot and population count; Prefix rank enables compaction; Registers, LDS and occupancy; Variable-length output needs coordination.

- **Sampler:** slides 31–33. A 256-byte micro-sample; The floating-point sign-bit trap; A feature score is not a compression guarantee.

- **Zero-Mask:** slides 34–36. Zero-Mask encoding; Zero-Mask reconstruction; Zero-Mask size economics.

- **SIMT-BDI:** slides 37–41. The original Base-Delta-Immediate idea; Our SIMT-BDI block format; BDI encoding example; BDI reconstruction and width choice; Adjacent deltas versus base deltas.

- **Wavefront-BPC:** slides 42–47. Original BPC and Wavefront-BPC; Bit planes transpose the representation; Rotate the FP32 sign into bit zero; Adjacent-plane XOR; Reverse the XOR with a suffix scan; BPC size and data sensitivity.

- **Warp-LZ4:** slides 48–50. Cooperative dictionary search; Our GPU mini-block container; Parallel match copying.

- **GDeflate:** slides 51–54. GDeflate is parallelized DEFLATE; Mapping 32 streams onto a wave64; Our bounded dynamic Huffman profile; Decoder stages and dependencies.

- **Comparison:** slides 55–56. Which redundancy fits which codec?; Execution tradeoffs on a GPU.

- **Formats:** slides 57–58. A 64-byte page header; Fallback bounds space expansion.

- **Systems:** slides 59–64. When does compression save time?; A break-even example; Compression traffic amplification; Coherence and cache allocation; Cut-through and prefetch are different; The executable stride baseline.

- **Measured evidence:** slides 65–70. The experiment contract; Sparse data: prefetch hides codec delay; Stencil data: BDI still pays execution costs; A severely throttled peer link; Oversubscription does not gain resident capacity; Little independent work means little hiding.

- **Decision:** slides 71–73. A practical codec decision sequence; Correctness is part of the format; Evidence and open questions.

- **Discussion:** slides 74–74. Exercises for the audience.

- **References:** slides 75–75. Primary sources and code.


## Explicit distinctions

- Lossless bit equality versus numerical equality; compressed size versus wire bytes versus elapsed time.
- Zero-order entropy versus entropy rate; reversible transforms preserve joint information.
- Original BDI/BPC research versus local SIMT variants; CPU versus GPU container formats.
- GDeflate raw pages versus the DirectStorage wrapper; Huffman coding versus ANS.
- Standalone four-wave workgroup versus persistent four independent wave workgroups on four CUs.
- Tier-2 sample (64 bytes per owner) versus full SIMD iteration (256 bytes per owner).
- Measured snapshot versus analytical targets; no old legacy timing credits are used as evidence.
- A correctly predicted but late prefetch versus an on-time hit; fewer demand fetches versus fewer total migrations.

## Introduced only, not derived or implemented here

- Arithmetic coding and ANS: mechanism-level overview, not finite-precision encoder implementations.
- Original BDI and original BPC: explicit bridge slides, source references and conceptual distinction, not their full original token sets.
- Lossy compression: scope boundary only; no quantization or rate-distortion implementation.
- Hardware instruction timing: operations and resource costs explained; full ISA timing derivation excluded.

## Not covered

- A full proof of the source-coding theorem, Shannon channel-coding theorem, or Kolmogorov complexity.
- Detailed finite-precision arithmetic/rANS/tANS renormalization and optimal length-limited Huffman construction.
- Production Zstandard, Brotli, JPEG, video codecs, learned compression, or full nvCOMP implementation internals.
- FP16-specific exponent sampling and packed-half bit-plane heuristics.
- Native UVM fault handling, driver policies, cache-compressed residency or read/write ownership protocols as implemented features.
- Full application, silicon, power, area or energy measurements; these require additional experiments.
- Performance of all five codecs under the latest stride sweep: it measures Zero-Mask and SIMT-BDI only.
- General predictor accuracy, irregular multi-stream workloads, deep prefetch queues or research-policy comparisons.
- Fully optimized compiler output: current scenario code has a documented compiler workaround.

## Useful follow-up modules

1. Implement and compare length-limited Huffman and ANS on the same GPU token stream.
2. Trace malformed LZ4/GDeflate streams through a hardened decoder.
3. Profile codec, CRC, control and scratch costs separately on actual instruction traces.
4. Evaluate predictor accuracy and cache/frame pollution on full applications with matched raw-prefetch controls.
