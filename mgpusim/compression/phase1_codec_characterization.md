# Phase 1 codec characterization

Ratios include the 64-byte header. Rates use original bytes and decimal GB/s. Default timing is specification-target-derived, not measured GPU execution. Four-CU latency is a projection with independent workgroups; the four-wavefront team itself resides on one CU. See CSV for single-workgroup latency and HBM traffic. Compression latency includes the 8-cycle sampler, excludes memory stalls and launch overhead. Raw fallback uses bypass decode cost.

| Codec | DataProfile | Z | D | E | CompressionRatio | PerCU_Comp_GBps | FourCU_Comp_Latency_us | FourCU_Decomp_Latency_us |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| Zero-Mask | A_SparseReLU | 0.7969 | 0.5625 | 0.0000 | 4.3059 | 10.9960 | 1.4980 | 1.1710 |
| Zero-Mask | B_AlternatingSignGradients | 0.0000 | 0.0000 | 0.9375 | 0.9990 | 10.9960 | 1.4980 | 0.5120 |
| Zero-Mask | C_IntegerStencil | 0.0000 | 0.9375 | 0.9375 | 0.9990 | 10.9960 | 1.4980 | 0.5120 |
| Zero-Mask | D_RepeatedRecords | 0.0469 | 0.0312 | 0.0625 | 1.0273 | 10.9960 | 1.4980 | 1.1710 |
| Zero-Mask | E_SkewedSymbols | 0.0000 | 0.0938 | 0.3594 | 0.9990 | 10.9960 | 1.4980 | 0.5120 |
| Zero-Mask | F_CryptoRandom | 0.0000 | 0.0000 | 0.0156 | 0.9990 | 10.9960 | 1.4980 | 0.5120 |
| SIMT-BDI | A_SparseReLU | 0.7969 | 0.5625 | 0.0000 | 3.9719 | 7.4984 | 2.1930 | 1.4900 |
| SIMT-BDI | B_AlternatingSignGradients | 0.0000 | 0.0000 | 0.9375 | 0.9990 | 7.4984 | 2.1930 | 0.5120 |
| SIMT-BDI | C_IntegerStencil | 0.0000 | 0.9375 | 0.9375 | 3.3574 | 7.4984 | 2.1930 | 1.4900 |
| SIMT-BDI | D_RepeatedRecords | 0.0469 | 0.0312 | 0.0625 | 1.0109 | 7.4984 | 2.1930 | 1.4900 |
| SIMT-BDI | E_SkewedSymbols | 0.0000 | 0.0938 | 0.3594 | 0.9990 | 7.4984 | 2.1930 | 0.5120 |
| SIMT-BDI | F_CryptoRandom | 0.0000 | 0.0000 | 0.0156 | 0.9990 | 7.4984 | 2.1930 | 0.5120 |
| Wavefront-BPC | A_SparseReLU | 0.7969 | 0.5625 | 0.0000 | 1.0867 | 4.0000 | 4.1040 | 2.9790 |
| Wavefront-BPC | B_AlternatingSignGradients | 0.0000 | 0.0000 | 0.9375 | 1.8788 | 4.0000 | 4.1040 | 2.9790 |
| Wavefront-BPC | C_IntegerStencil | 0.0000 | 0.9375 | 0.9375 | 10.8936 | 4.0000 | 4.1040 | 2.9790 |
| Wavefront-BPC | D_RepeatedRecords | 0.0469 | 0.0312 | 0.0625 | 0.9990 | 4.0000 | 4.1040 | 0.5120 |
| Wavefront-BPC | E_SkewedSymbols | 0.0000 | 0.0938 | 0.3594 | 1.2549 | 4.0000 | 4.1040 | 2.9790 |
| Wavefront-BPC | F_CryptoRandom | 0.0000 | 0.0000 | 0.0156 | 0.9990 | 4.0000 | 4.1040 | 0.5120 |
| Warp-LZ4 | A_SparseReLU | 0.7969 | 0.5625 | 0.0000 | 3.4112 | 2.0000 | 8.2000 | 2.0480 |
| Warp-LZ4 | B_AlternatingSignGradients | 0.0000 | 0.0000 | 0.9375 | 0.9990 | 2.0000 | 8.2000 | 0.5120 |
| Warp-LZ4 | C_IntegerStencil | 0.0000 | 0.9375 | 0.9375 | 0.9990 | 2.0000 | 8.2000 | 0.5120 |
| Warp-LZ4 | D_RepeatedRecords | 0.0469 | 0.0312 | 0.0625 | 104.5231 | 2.0000 | 8.2000 | 2.0480 |
| Warp-LZ4 | E_SkewedSymbols | 0.0000 | 0.0938 | 0.3594 | 1.3752 | 2.0000 | 8.2000 | 2.0480 |
| Warp-LZ4 | F_CryptoRandom | 0.0000 | 0.0000 | 0.0156 | 0.9990 | 2.0000 | 8.2000 | 0.5120 |
| GDeflate | A_SparseReLU | 0.7969 | 0.5625 | 0.0000 | 3.2006 | 0.8000 | 20.4880 | 4.6820 |
| GDeflate | B_AlternatingSignGradients | 0.0000 | 0.0000 | 0.9375 | 1.0542 | 0.8000 | 20.4880 | 4.6820 |
| GDeflate | C_IntegerStencil | 0.0000 | 0.9375 | 0.9375 | 1.4030 | 0.8000 | 20.4880 | 4.6820 |
| GDeflate | D_RepeatedRecords | 0.0469 | 0.0312 | 0.0625 | 39.4795 | 0.8000 | 20.4880 | 4.6820 |
| GDeflate | E_SkewedSymbols | 0.0000 | 0.0938 | 0.3594 | 1.5419 | 0.8000 | 20.4880 | 4.6820 |
| GDeflate | F_CryptoRandom | 0.0000 | 0.0000 | 0.0156 | 0.9990 | 0.8000 | 20.4880 | 0.5120 |
