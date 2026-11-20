# Adaptive Compression-Aware Prefetching for Multi-GPU Systems

This document summarizes the research idea provided by Mohammad Amin Koohi in
this project conversation. It describes the proposed framework and research
questions; it does not present completed experimental results.

## Summary

We propose a software-based, adaptive compression and prefetching framework to
reduce data migration overhead in multi-GPU and MCM-GPU architectures.
Compression and decompression execute as background GPU kernels, with the aim of
overlapping codec execution with useful application computation and inter-GPU
communication.

The central idea is to use prefetching to create enough time for data to be
compressed, transferred, and decompressed before its consumer needs it. While
the application processes chunk N, the runtime prepares upcoming chunks. This
forms a pipeline in which codec overhead may be removed from the application's
critical path when prediction, available resources, and prefetch slack permit.

Compression effectiveness varies with both data characteristics and system
conditions. A lightweight profiling module characterizes migration candidates
using entropy, sparsity, repeated values, and dynamic range. Spatial and temporal
similarity can reduce the need to profile every page. The runtime then selects
a lossless codec or bypasses compression, considering compression ratio,
compression/decompression latency, GPU resource contention, interconnect
bandwidth, and available prefetch slack.

The work investigates whether prefetch-guided, resource-aware compression can
make more aggressive compression algorithms beneficial by hiding their execution
overhead, and which workload and architectural conditions favor lightweight
compression, higher-ratio compression, or uncompressed migration.

## Problem and motivation

Moving data between GPU memory domains consumes communication bandwidth and can
stall consumers. Compression reduces the number of transferred bytes but adds
computation, temporary memory traffic, and competition for GPU resources.
Consequently, a better compression ratio alone does not establish an application
performance benefit.

The proposal studies the tradeoff between saved transfer time and codec costs.
Prefetching provides an opportunity to perform those costs early. Adaptation
provides an opportunity to avoid a codec when its cost, interference, or limited
slack would outweigh its communication benefit.

## Proposed execution pipeline

For an upcoming migration candidate:

1. Predict that the destination GPU will need the data and estimate when it will
   be consumed.
2. Characterize the data, reusing spatial/temporal profiling information when
   appropriate.
3. Select a codec or uncompressed migration based on data properties and current
   resource conditions.
4. Run a compression kernel on the source GPU while useful computation proceeds.
5. Transfer the encoded bytes and the metadata required to reconstruct them.
6. Run the corresponding decompression kernel on the destination GPU.
7. Complete reconstruction before consumption, with explicit synchronization
   between data preparation and the application.

These are the intended stages of the framework. Successful overlap depends on
their dependencies, available GPU/fabric resources, and the accuracy of the
prefetch decision. It is a hypothesis to evaluate, not an assumed outcome.

## Adaptive selection

The proposed selection mechanism considers:

- **Data:** entropy, zeros/sparsity, repeated values, and dynamic range.
- **Codec behavior:** achievable ratio and compression/decompression cost for
  the candidate data.
- **GPU conditions:** resource availability and interference with foreground
  computation.
- **Communication conditions:** interconnect bandwidth and transfer cost.
- **Timing:** time remaining before consumption and whether preparation can fit
  within that interval.

RAW is the baseline and bypass option. The framework should be able to choose it
when compression would not improve the end-to-end outcome. The exact profiling,
prediction, and selection policies remain research design and implementation work.

## Requested codec set

The initial proposal discussed BDI, BPC, FPC, C-Pack, Cascaded, LZ4, Snappy, and
GDeflate. The subsequently requested implementation set is:

1. RAW — no compression baseline.
2. BDI — Base-Delta-Immediate.
3. BPC — Bit-Plane Compression.
4. FPC — Frequent Pattern Compression.
5. C-Pack+Z — dictionary and zero compression.
6. RLE — Run-Length Encoding.
7. Delta + Bitpacking.
8. Cascaded — RLE + Delta + Bitpacking.
9. LZ4.
10. Snappy.
11. GDeflate.
12. Bitshuffle + LZ4.

All are intended to preserve the input bytes exactly. The project's specific
codec profiles, stream formats, and implementation limits are documented in
[FORMATS.md](../mgpusim/benchmarks/compfetch/FORMATS.md).

## Central research question

**Can prefetch-guided, resource-aware compression make more aggressive lossless
codecs beneficial by hiding their execution overhead, and under which workload
and architectural conditions do lightweight compression, higher-ratio
compression, or uncompressed migration provide the best end-to-end performance?**

Supporting questions include how much preparation latency can be hidden, when
GPU contention negates communication savings, and whether profiling reuse can
keep adaptation overhead small enough to justify its decisions.

## Planned implementation and evaluation

The proposed framework is to be implemented and evaluated in MGPUSim with Akita.
Codec work is represented by executing OpenCL kernels, allowing their instruction
and memory activity to compete for modeled resources.

The intended measurements include compression/decompression latency, throughput,
compression ratio, GPU resource utilization, inter-GPU traffic, foreground
interference, and application-level performance across diverse workloads.
The evaluation must establish when saved communication and hidden codec latency
translate into application benefit, rather than reporting ratio or isolated
codec timing as a substitute for that result.

Multi-GPU and MCM-GPU are both architectural targets in the idea. The current
checkout's default timing platform models separate GPUs connected by a PCIe-style
fabric. An MCM-GPU evaluation requires an explicitly defined and validated chiplet
architecture, including its fabric and memory organization.

## Current project status

The implemented layer supplies all twelve compression/decompression kernel pairs,
a common chunk interface, compiled GPU code, a round-trip sample, and validation
tools. Its [README](../mgpusim/benchmarks/compfetch/README.md) explains integration;
its [validation record](../mgpusim/benchmarks/compfetch/VALIDATION.md) records the
checks performed and simulator fixes.

The current kernels are reference implementations with one work-item processing
each chunk sequentially and parallelism across chunks. Their measured behavior
must be interpreted using that mapping and their specified profiles.

Profiling, adaptive codec selection, prefetch prediction, background pipeline
scheduling, compressed inter-GPU migration, and application-level overlap are
not yet implemented. The present sample runs sequential codec round trips on
one selected device. No framework-level speedup or MCM-GPU result is claimed.

For an ordered explanation of the existing code, use the
[complete reading guide](research-guide/15-compfetch-reading-guide.md).
