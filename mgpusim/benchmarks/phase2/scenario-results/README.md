> Historical protocol-v1 snapshot: the subsequent
> [minimal stride-prefetch suite](../prefetch-results/README.md) uses a new
> consumer binary and fresh matched demand baselines. These source seals are
> preserved and are expected to reject the newer simulator revision.

# GPU demand-paging and interference measurements

These are instruction-executed **simulation microbenchmarks**, using two
separate modeled gfx803 GPUs with 16 CUs, 4 GiB VRAM and 2 MiB L2 each. They use
GPU software-managed read-only paging, not native UVM, CPU fault callbacks, or
prefetching. See `comparisons.csv` and `summary.json` for the completed sweep.
Every individual JSON record retains its options, frozen data hash, code-object
hashes, simulator source seals and verification status. The analyzer rejects
mixed or stale revisions.

## Observed results

All 21 configurations passed; the analyzer verified 626 current source seals
and produced 12 matched comparisons (nine codec cases and three reservation
controls). Only one codec case improved consumer or joint completion time:

- Sparse Zero-Mask at 25 MB/s: **18.585 ms → 10.910 ms, 1.70× faster**.
  At 250 MB/s: 2.490 ms → 3.870 ms; at 16 GB/s: 0.753 ms → 3.127 ms.
  Sparse DMA wire reduction was about 76.2%; total declared PCIe reduction
  was smaller because remote queue traffic remained.
- Oversubscription at 16 GB/s: sparse raw 4.492 ms → Zero-Mask 18.699 ms;
  stencil raw 4.492 ms → BDI 20.399 ms. All had 24 faults and 22 evictions.
  Stencil BDI saved 67.0% of DMA wire bytes without improving performance.
- Streaming/HBM co-run joint completion: one partition 1.770 ms → 1.794 ms;
  16 partitions 0.993 ms → 1.133 ms. The one-partition queue occupancy reached
  100%. In that case the consumer grew from 0.481 ms to 1.363 ms even though
  much of its delay overlapped foreground work.
- Compute co-run joint completion: 0.771 ms → 1.334 ms.
- Random fallback: 0.193 ms → 0.788 ms with zero DMA wire savings.

CU placement is material: the 16-partition streaming reservation-only control
finished in 0.942 ms, faster than unrestricted raw at 0.993 ms. Active helpers
still lost to both controls (1.133 ms). This prevents crediting a reservation or
placement effect to the compression algorithm. Do not attach statistical
significance to small differences from these single realizations.

These results support compression only under the extreme imposed peer-link
throttle tested here. They do not establish native oversubscription or full
application speedups. Keep the current codecs experimental and profile/optimize
codec, CRC and queue handling separately; their individual latency shares were
not isolated in this sweep.

## What is actually run

`gpu/scenarios.cl:paged_consumer` is a compiled wave64 kernel on GPU 2. It reads
its trace and frame tags from VRAM, finds a cached page, or chooses a FIFO victim.
On a miss it creates four 128-byte descriptors through actual **remote GPU
loads/stores**, publishes queue tails and a demand doorbell in GPU 1's VRAM,
and polls a completion counter in GPU 2's VRAM using `s_sleep`. It then consumes
every word of the 64 KiB page and writes per-lane results. Go compares all these
results with independent CPU answers and checks each final resident frame byte
for byte. No Go hook chooses a victim, generates a demand, or services a codec.

Raw mode sends each page through the finite DMA frontend. Zero-Mask and
SIMT-BDI modes execute the existing persistent codec/CRC kernels on four CUs per
GPU and transfer each completed sub-chunk through the normal coherent L2,
DRAM and shared PCIe path. The choice of codec is fixed per experiment; these
runs do not test adaptive codec selection. Only pages fetched on a consumer
miss are compressed; background application memory accesses remain ordinary
uncompressed loads/stores, and resident frames contain uncompressed pages.
Codec cases perform GPU CRC; plain
raw DMA has no software CRC. The random-data control still pays compression
and CRC work before raw fallback.

`physical/stream.go` adds bounded generation/recycling and ready/stop handling
to the specified DMA hardware extension. It reuses four job entries only after
all acknowledgements and outstanding operations drain. Sixteen ring slots per
worker wrap after sixteen pages; 24-fault runs exercise this wrap. Each GPU has
64 additional control-register bytes: **33,120 bytes total frontend SRAM per
GPU**, not unbounded host storage. Queue words, descriptors, tags, traces,
physical-page address tables and descriptor templates all occupy real VRAM.
This frontend is proposed hardware, not an assertion about stock AMD SDMA.

The consumer deliberately uses a simple serial lane-0 queue producer. Its
remote descriptor traffic is charged and is expensive. This is an executable
prototype, not an optimized production paging runtime. The background kernels
are fixed-work streaming and dependent integer arithmetic microbenchmarks;
they are not unmodified Rodinia or DNN applications.

## Scenarios and controls

- **Oversubscription:** reserve 4 GiB minus 1 MiB on GPU 2 using the existing
  allocator, without changing HBM address geometry. Twenty distinct pages
  (1.25 MiB) exceed that remaining memory budget. Two resident frames and trace
  `0..19,0,1,2,3` cause 24 faults and 22 evictions. Source backing is on GPU 1.
  Both modes use the same two frames. The raw destination provisions 448 KiB;
  codec workers/buffers raise this to 960 KiB, plus the allocator's 64 KiB
  aperture guard. Compression reduces transferred bytes, not resident frames.
  The inactive reservation establishes capacity pressure but generates no HBM
  traffic. A real allocator OOM regression independently rejects a fully
  resident 20-page allocation under this budget.
- **Link pressure:** four compulsory page misses at configured PCIe bandwidths
  16 GB/s, 0.25 GB/s and **0.025 GB/s (25 MB/s)**. The last is an extreme imposed
  throttle, not normal PCIe capability. Queue/control and DMA share that link.
- **HBM pressure:** 48 foreground wavefronts stream 3 MiB input and 3 MiB output
  for four passes (24 MiB useful reads/writes). Compare 16 HBM/L2 partitions
  with one partition; VRAM remains 4 GiB and total L2 remains 2 MiB. Reducing
  partitions also changes bank parallelism and cache request concurrency, so
  this is not an isolated DRAM clock experiment. Useful work and geometry are
  identical within each raw/codec comparison.
- **Compute pressure:** 48 foreground wavefronts plus the consumer each execute
  8,192 dependent rotate/multiply/add rounds. Memory input is small. All
  foreground outputs are checked.
- **Incompressibility:** a frozen cryptographic-random page exercises raw
  fallback and exposes the cost of attempting compression without byte savings.

Raw uses all 16 CUs. `raw-reserved` reserves the same four CUs as compression,
without running helpers, to expose the CU reservation cost. Compressed cases
allow foreground work on 12 CUs and run four actual helper CUs per GPU. All
runs use fixed reservations; there is no elastic reclaim, prefetch or automatic
HBM throttling in this experiment.

## Measurement boundaries

- `ApplicationUS`: consumer first instruction issue to last completion,
  including software lookup/enqueue/polling, demand transfers, and consumption.
- `BackgroundUS`: foreground pressure kernel first issue to last completion.
- `JointUS`: first instruction of consumer/background to the last of both.
  This is the appropriate fixed-work makespan comparison for co-runs.
- `DriverUS` also covers dispatch, helper startup/shutdown and kernel return.
  Provisioning and verification are outside these intervals; `SetupUS` records
  provisioning separately. Host seconds are only simulator runtime diagnostics.
- DMA `LinkBytes` include serialized descriptors, data envelopes, acknowledgements
  and stop. `PCIeDeclaredBytes` additionally counts MsgMeta-declared traffic on
  GPU domain ports, including remote GPU queue accesses; it is not PCIe
  electrical encoding or a measurement of every protocol overhead bit.
- `HBM` counts requests admitted to DRAM during the measured interval, including
  instruction/kernarg misses and cache writebacks. Dirty data written back only
  during later validation is excluded. Queue read bytes are L2 requests and
  must not be called HBM traffic.
- `MaxDestinationHBMQueueOccupancy` is the maximum sampled average, across
  destination controllers, of their normalized **5 µs moving-average queue
  occupancy**. It is not DRAM bus utilization. Samples occur at DRAM request
  admissions. `KernelResidentOverlapUS` measures background/helper residency
  span overlap; it does not prove simultaneous codec arithmetic execution.

Single simulation realizations per configuration are reported, not
statistical measurements on silicon. The serial engine is used; asynchronous
host enqueueing can cause small timing differences between repeats. No
confidence intervals are claimed. Ratios are matched raw time / codec time;
values below one mean slower. CRC and initialization remain implementation
costs; they are not replaced by the earlier target-throughput tables.

## Reproduction and compiler limitation

From `mgpusim/`:

```sh
benchmarks/phase2/gpu/build.sh
go test ./benchmarks/phase2 -run 'TestScenario|TestActualAllocator' -v -timeout 3m
go run ./cmd/scenario-experiment
python3 benchmarks/phase2/analyze_scenarios.py
```

Use `-group oversubscription|link|hbm|compute|random`, or `-case NAME` for a single
case. The analyzer accepts `--out DIRECTORY` for a separate result directory.
Existing verified checkpoints are reused only if options, input and source
seals still match; use a fresh `-out` after source changes.

The installed ROCm 3.8 compiler's SI Fold Operands pass corrupts immediate
operand target flags for the scenario consumer. `gpu/build.sh` keeps the O2 IR
pipeline but stops optional machine optimizations before that pass using
`-opt-bisect-limit=421`, and rejects changed pass ordering. The resulting
kernels have zero private-memory spills and execute real instructions, but
are not fully machine-optimized: consumer 38 VGPRs/86 SGPRs, streaming 7/14,
compute 9/8, all zero LDS. Both baselines and codec cases use exactly the same
consumer and pressure binary. Do not generalize their absolute latency to an
optimized runtime or physical GPU.

The demand tests also exposed a simulator bug: explicit SOP1 writes to EXEC
were overwritten by the saved mask during commit. Both timing and functional
scratchpad commit paths now preserve the explicit destination. Regression tests
exercise single-lane, zero and upper-half masks. These fresh records use that
fix; `../physical-results` is an earlier source-sealed transfer-only snapshot,
not current-revision evidence.

The foreground kernels also required the existing e64 logical/arithmetic
reverse-right-shift encodings (VOP3 opcodes 272/273). Their emulation now
handles 32-bit width, modulo-32 shift counts and masked lanes; regression tests
cover all 64 lanes. All scenario records use this same emulator revision.

## Verification run

- Scenario kernel ABI/resource checks, raw and Zero-Mask frame reuse, FIFO
  oracle, insufficient-budget rejection, and actual allocator OOM tests passed.
- Explicit EXEC commit regressions passed in functional and timing emulation.
  Subsequent e64 shift regressions passed all 64 lanes, masked lanes, sign
  extension and modulo-32 shift cases.
- The broader MGPUSim run after the EXEC fix passed 26 packages using
  `go test ./... -skip '^TestSIMTCrossCalibration$' -count=1 -timeout 12m`.
  The e64 extension was added subsequently and checked with the emulation/CU
  suites and all 21 current-revision scenarios. The long standalone timing
  cross-calibration was not rerun.
- Akita `go test ./... -count=1 -timeout 3m` passed 29 packages.
- `go vet` passed the changed emulation, CU, physical controller, scenario
  harness and CLI packages. The scenario analyzer passed all 21 cases and
  source/input/binary seals. A deliberately stale CLI checkpoint was rejected.
- Native UVM and physical GPU validation were not performed. Optional live
  GDeflate library validation was not required by this lightweight-codec sweep.
