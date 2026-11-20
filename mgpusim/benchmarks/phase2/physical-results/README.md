> Historical source-sealed snapshot: these transfer-only results predate the
> streaming frontend and explicit-EXEC commit fix used by the new
> [GPU scenario suite](../scenario-results/README.md). Their hashes were not
> rewritten. The analyzer rejects them against newer simulator source.

# Instruction-executed persistent transfer results

The service-credit backend, its experiment tools and invalid datasets were
deleted on 2026-10-30. Neighboring `results/` and `demand-results/` directories
contain withdrawal notices only. This dataset uses the instruction-executed
replacement; it is simulator output, not a physical GPU measurement.

All five codecs execute the compiled gfx803 persistent kernel on actual modeled
CUs. SPSC rings reside in allocated VRAM. A specified finite 1-GHz DMA frontend
fetches descriptors and moves serialized bytes through the existing coherent
L2/DRAM/PCIe path. That frontend is an explicit hardware extension, not stock
AMD SDMA. The [audit](../../../docs/PHYSICAL_EXECUTION_AUDIT.md) defines resources,
control ownership, timing boundaries, assumptions and excluded features.

`validate-codec0..5.json` contain 36 byte-exact cases across the six frozen
64-KiB profiles. Codec 0 is raw DMA. `run.json` contains 21 timing cases: sparse,
stencil and random data at 0.25, 1 and 16 GB/s; raw and Zero-Mask throughout,
plus BDI for stencil. Each case uses a fresh two-GPU platform, 16 CUs per GPU,
16 HBM banks, and four helper CUs per GPU for codec cases. No prefetching runs.
Four independent wave64 workgroups process the four contiguous sub-chunks;
a single four-wavefront workgroup cannot span four CUs.

No tested compressed transfer was faster than its matched raw control. Sparse
Zero-Mask saved 76.20% of wire bytes, but took 680.201 vs 330.306 microseconds at
0.25 GB/s and 604.687 vs 5.470 microseconds at 16 GB/s. These latencies include
executed GPU CRC/polling; plain raw DMA does not calculate a software CRC.
Do not interpret the lower wire volume as an application performance gain.

Warm transfer starts at the first command-tail publication after worker
initialization. Cold transfer also includes worker launch/initialization;
normal provisioning and driver teardown are reported separately. Counters
labelled `QueueReadBytes` are DMA requests at L2, not HBM bytes. Both directions'
wire counters include protocol envelopes, command bytes and acknowledgements.
The 64-byte container header is finalized in destination VRAM. Each endpoint
uses 33,056 SRAM bytes; pair-wide ring backing is 131,072 VRAM bytes (33,792
bytes of ring layout), within 917,504 bytes of measured buffer allocations.
Normal driver code/argument/AQL allocations add another 393,216 bytes across
the pair for codec cases (three separately rounded 64-KiB allocations per GPU),
giving 1,310,720 bytes total. `AllocatedVRAMBytes` in raw records refers only to
the explicit buffers; the analyzer's `VRAMAccounting` includes kernel backing.

From `mgpusim/`:

```sh
go run ./cmd/physical-experiment -mode validate -codec 0
# Repeat for codecs 1 through 5. Shards use independent filenames.
go run ./cmd/physical-experiment -mode run
python3 benchmarks/phase2/analyze_physical.py
```

The analyzer produces `summary.json`, `validation.csv` and `comparisons.csv`.
It refuses changed simulator sources, kernels or corpus hashes. Runs are
single deterministic simulator realizations, not statistical silicon samples.
Native UVM migration/oversubscription, late-prefetch coalescing, elastic helper
reclamation and automatic bandwidth throttling are excluded from this backend.
