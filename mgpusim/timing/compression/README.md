# Persistent GPU compression transfers

The only persistent transfer backend is `physical/`, paired with the compiled
`compression/kernels/persistent.cl` GPU kernel. The legacy service-credit
engine, Go queues, analytical pipeline, runtime callbacks and opt-in API were
removed on 2026-10-30. Its experiment commands and invalid datasets were also
removed.

## Software and hardware mapping

All five codecs, CRC, raw fallback, polling, sleep and priority instructions
execute on modeled gfx803 CUs through the normal dispatcher and resource
allocator. Four independent wave64 workgroups process four contiguous 16-KiB
sub-chunks. Their OCQ/IDQ rings are allocated VRAM and use actual memory
instructions. No Go codec or estimated codec service callback runs in the
measured transfer path.

`physical.Controller` is an explicit additional DMA hardware model. Its finite
SRAM budget is 33,056 bytes per GPU, with 64 job slots, bounded transactions and
packet buffers, a 1-GHz clock and backpressure. It issues at most one memory
request and one outgoing packet per cycle. It moves serialized bytes through
the existing coherent L2/DRAM/PCIe path; it does not execute codecs or CRC.
It is not claimed to be AMD's stock SDMA protocol or synthesized RTL.

The GPU worker publishes completion only after its stores drain. The DMA
frontend fetches completed descriptors, transfers sub-chunks, publishes inbound
work and acknowledges completion. Queue depth is bounded; oversized batches
fail. Queue and payload accesses use GLC-only coherence. L2 pollution is
possible.

## Configuration and verification

Use `runner.MakeR9NanoBuilder().WithPhysicalCompression()` to attach the finite
DMA frontend. Persistent code and queues must be provisioned explicitly through
the driver. See `benchmarks/phase2/physical.go` for a complete working harness.

From the `mgpusim/` directory:

```sh
go test ./timing/compression/physical ./timing/cp/internal/resource
go test ./benchmarks/phase2 -run TestPhysical -v -timeout 10m
for codec_id in 0 1 2 3 4 5; do
  go run ./cmd/physical-experiment -mode validate -codec "$codec_id"
done
go run ./cmd/physical-experiment -mode run
python3 benchmarks/phase2/analyze_physical.py
```

The Go codecs in `compression/` remain independent correctness references.
Phase 1 analytical target tables remain labeled as targets and cannot be used
as this backend's execution time. Native UVM migration, lazy TLB shootdown,
elastic reclamation, late-demand boosting and automatic throttling are outside
the current physical backend. Their old uncharged callback implementations
have been deleted; baseline MMU/TLB migration behavior remains intact.

See the [execution audit](../../docs/PHYSICAL_EXECUTION_AUDIT.md) and
[measured artifacts](../../benchmarks/phase2/physical-results/README.md).

## GPU demand queue extension

`physical/stream.go` optionally adds 64 bytes of finite control registers per
GPU (33,120 bytes total SRAM per frontend) for an explicit GPU-written demand
counter (`0xe000`), destination-ready publication (`0xe004`), link congestion
telemetry (`0xe008`, `len(packets) | (inflightPages << 8)`), per-slot ready
counters (`0xe010 + slot*4`), generation checks, and `StreamWindow` (`1..4`
concurrent pages, up to 16 sub-chunk jobs) slot reuse. `Packet.HighPrio`
(`FLAG_HIGH_PRIO` or control/ack packets) arbitrates ahead of speculative
prefetch packets in `sendPacket`. VRAM rings wrap at depth 16. All policy and
command publication execute in the GPU consumer; the DMA frontend only fetches
commands and moves bytes. See
[scenario mapping and results](../../benchmarks/phase2/scenario-results/README.md).
This is software-managed read-only paging, not native MMU/UVM migration.

The [minimal stride prefetcher](../../benchmarks/phase2/prefetch-results/README.md)
executes entirely in `benchmarks/phase2/gpu/scenarios.cl`, using the same bounded
frontend and two resident frames. Predictor state is in the existing VRAM root;
no additional custom hardware or host policy callback is involved.
