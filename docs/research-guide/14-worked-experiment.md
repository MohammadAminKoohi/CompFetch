# 14. A complete small research experiment

[Guide index](README.md)

The [research-baseline-v3 example](examples/research-baseline-v3/main.go) is a complete host experiment, not a new hardware model. It illustrates where to configure the platform, submit work, verify correctness, and label time boundaries.

## Build and run

From `mgpusim/`:

```bash
go run ../docs/research-guide/examples/research-baseline-v3/main.go \
  -num-gpus 2 -length 1024 -page-bits 12
```

Unlike stock sample flags, this example's `-num-gpus` is a **count**, not an ID list. It builds/selects IDs `1..N` and validates that FIR length divides evenly. These flags belong to this example; do not transfer their spelling/semantics blindly to the stock sample executable.

Its explicit builder is `runner.MakeR9NanoBuilder().WithNumGPU(N).WithLog2PageSize(bits).Build()`. No monitor is attached, so it does not need to start an HTTP server. It uses the actual v3 dependency automatically through the surrounding MGPUSim module.

## What its time values mean

`benchmark.Run()` includes initialization, H2D data/code/argument/packet copies, and kernels. The timestamp immediately afterward is **workload end time**, not kernel-only runtime. `benchmark.Verify()` adds D2H traffic. The difference between its end timestamp and workload end is the verification-copy interval.

This isolates one measurement pitfall without claiming a new kernel ROI implementation. For a kernel-only study, add precise start/end instrumentation around kernel submission/completion and record overlap consistently.

## First controlled comparison

```bash
go run ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 1 -length 1024
go run ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024
```

Hold useful work fixed, confirm verification in both runs, and compare the **same** time metric. The workload end includes setup/copy time and therefore answers a different question from kernel scaling. A tiny problem may not amortize launch/copy overhead or distribute enough pages to exercise the intended placement.

## Turning it into your experiment

1. Copy the host entry point into your own versioned experiment package/module.
2. Replace FIR with your workload while preserving an independent reference check.
3. Add explicit flags/effective configuration for your policy and costs.
4. For topology/CU/cache changes, copy or modify the relevant version-matching platform/GPU builder and instantiate the changed model there.
5. Attach counters/tracers at the actual intervention and define an ROI.
6. Save raw output, effective configuration, source/dependency revisions, and kernel/input hashes.

Do not sweep page size simply because the example exposes it. A page-size experiment must verify allocator alignment, translation geometry, placement, migration, controller mapping, and workload behavior for each setting. Only the baseline 4 KiB setting was smoke-tested here.

The example changes no simulator defaults and introduces no new GPU instructions. It is a small, inspectable starting point for building your own experiment harness.
