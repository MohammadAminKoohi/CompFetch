# 8. Experiments, metrics, and reproducibility

[Guide index](README.md) · Previous: [Implementation](07-implementing-research.md) · Next: [Debugging](09-debugging-and-learning.md)

## 8.1 Define the experiment, not just the command

State baseline architecture, mechanism, work assignment, data placement, topology, synchronization, input, and measurement interval. Fix total problem size for strong scaling; scale problem size with device count for weak scaling. Describe precisely how the wrapper changes grid sizes and partitions data.

For fixed-work multi-GPU runs:

```text
speedup(N) = baseline simulated time / modified simulated time
scaling speedup(N) = single-GPU time / N-GPU time
parallel efficiency(N) = scaling speedup(N) / N
```

Use comparable intervals and equal useful work. Report absolute time alongside ratios. A fast run that skipped tail elements or disabled verification is not evidence of an architectural improvement.

## 8.2 Relevant current flags

Exact definitions are in [flag.go](../../mgpusim/samples/runner/flag.go). Use your executable's `-help` as the final check.

- `-timing`: detailed GPU model; absent means emulation.
- `-verify`: independent benchmark verification where implemented.
- `-gpus 1,2`: explicit GPU selection; benchmark determines partitioning.
- `-unified-gpus 1,2`: logical multi-GPU device; mutually exclusive with `-gpus`.
- `-use-unified-memory`: benchmark unified allocation option.
- `-parallel`: host parallel engine.
- `-report-all`: enable current instruction/cache/TLB/RDMA/DRAM/busy/CPI reports.
- `-metric-file-name NAME`: writes `NAME.csv`; do not append `.csv` yourself.
- `-max-inst N`: truncated execution; use for debugging or a clearly defined sampling study, not ordinary full-work speedup.
- `-magic-memory-copy`: bypass copy traffic via global storage.
- `-trace-vis`, `-trace-vis-db sqlite|mysql|csv`, `-trace-vis-db-file NAME`: visual trace backend/output.
- `-trace-vis-start` and `-trace-vis-end`: v3 simulated **seconds**, negative values mean unbounded endpoints.
- `-trace-mem`, `-debug-isa`: detailed memory or instruction observation.
- `-akitartm-port`: monitor port selection.

Flags named `buffer-level-*` exist, but do not assume a declaration is a complete active measurement path; trace use in the selected code. The analyzer spelling is also unusual (`-analyzer-Name`), and some panic text spells it differently. Do not invent corrected CLI names.

## 8.3 Metrics.csv is a row-oriented record

[metrics.go](../../mgpusim/samples/runner/metrics.go) writes rows with an index, `where`, `what`, and `value`. `where` identifies a component; `what` identifies a measurement. It is not one row per benchmark with every quantity as a column.

Normalize whitespace when parsing. Header/separator rows have `-` placeholders and are not numeric observations. A minimal standard-library parser:

```python
import csv
records = []
with open("metrics.csv", newline="") as f:
    for row in csv.DictReader(f, skipinitialspace=True):
        row = {k.strip(): v.strip() for k, v in row.items() if k is not None}
        if row.get("where") == "-":
            continue
        try:
            value = float(row["value"])
        except (KeyError, ValueError):
            continue
        records.append((row["where"], row["what"], value))
```

Preserve raw CSV files even when generating a normalized dataset. Treat `NaN`/`Inf` as missing/undefined where the denominator is zero; do not convert them into apparently valid zero performance.

## 8.4 Time metrics and boundaries

Definitions come from [report.go](../../mgpusim/samples/runner/report.go):

- Driver `total_time` is the engine's current simulated time at reporting.
- Driver `kernel_time` is a busy-time tracer selected by task type.
- Per-GPU CP `kernel_time` measures selected launch tasks on that GPU.
- SIMD `busy_time` measures selected traced busy intervals.
- Cache `req_average_latency` is an average over the selected traced request tasks.

v3 times are seconds. A busy-time interval union is not a sum over overlapped kernels. Total time can include allocation/copy/launch/verification activity depending on how the run is submitted and when reporting occurs. In the stock runner verification precedes termination/reporting; verification performs D2H copies, which can advance time and traffic counters.

For paper results, define an ROI explicitly: for example, start after initialization completes and stop before verification copies. Reset/segment counters at those events, or add ROI-aware tracers. Keep correctness verification enabled while excluding its traffic from the intended measured interval.

The driver tracer currently selects `*driver.LaunchKernelCommand`. Unified logical launches use another command type; inspect/extend the predicate before interpreting its `kernel_time`. This is a concrete example of why a metric name alone is insufficient.

## 8.5 Hit counts are not hit rates

The cache report emits counts for `read-hit`, `read-miss`, `read-mshr-hit`, `write-hit`, `write-miss`, `write-mshr-hit`. Its internal traced step name for a merged miss differs from the output label. Read the tracer/filter path when adding steps.

Choose and label a definition, for example:

```text
ordinary read hit rate = read-hit / (read-hit + read-miss + read-mshr-hit)
merged read fraction   = read-mshr-hit / same denominator
```

A merged miss avoids a new lower-level fetch but still waits for data. Combining it with resident hits conceals latency behavior. Aggregate hit rate by summing counts before dividing; do not average per-cache ratios unless you want an unweighted cache-average statistic.

The same distinction applies to TLB `hit`, `miss`, and `mshr-hit`. MSHRs count pending miss state, not resident capacity.

## 8.6 Instructions, CPI, and occupancy

CU/SIMD instruction counts are simulator-defined traced instruction populations, not necessarily per-lane instruction counts. `report.go` computes some CPI values from global driver kernel busy time and CU frequency divided by a CU's count. This is not automatically that CU's own active-cycle CPI.

Inspect [insttracer.go](../../mgpusim/samples/runner/insttracer.go) and [cu/cpistacktracer.go](../../mgpusim/timing/cu/cpistacktracer.go) before using counts/stall classes. A CU with no instructions can yield undefined ratios. Report wavefront/lane granularity and whether inactive lanes contribute.

For scheduling studies, add residency occupancy, ready-wavefront count, execution-unit admission stalls, resource reservation failures, and work assigned per device. Busy time alone cannot explain why a scheduler improved locality or balance.

## 8.7 Remote and memory traffic

RDMA reports `outgoing_trans_count` and `incoming_trans_count`. These count proxy transactions, not payload bytes, flits, retries, or normalized link utilization. A request and a data response have different size and direction.

DRAM reports reads/writes, average latency, and read/write size. Inspect [dramtracer.go](../../mgpusim/samples/runner/dramtracer.go) for what bytes are accumulated and where latency begins/ends. Distinguish transaction size from the bus transfer unit and command count.

For traffic studies add:

- Logical requested/useful bytes.
- Message `TrafficBytes` and modeled headers.
- Serialized/flit bytes and route/hop attribution.
- Queue wait, service latency, and end-to-end request latency.
- Read request, read response, write data, acknowledgement, migration, and control traffic separately.

An address-based local/remote classification belongs after translation and should identify owner/requester GPUs. Do not classify virtual addresses by physical device ranges.

## 8.8 Calibrate the model you intend to sweep

**Bandwidth:** inject large messages/transfers through the actual endpoints; measure completed modeled bytes per simulated second. Sweep offered load and message size. Find saturation, queue growth, and startup latency. Verify whether the chosen connector parameter reaches endpoint flit size/service width. The selected v3 PCIe wrapper calculates its own bandwidth/flit fields without visibly propagating them to the generic connector, whose default flit size is 64 bytes (the connector overrides the endpoint builder's separate 32-byte default). Therefore the label `PCIe 3 x16` is not sufficient proof of effective physical-link bandwidth.

**Latency:** test one request with empty queues, then repeated independent requests. Separate fixed path latency from sustained initiation throughput.

**Cache:** use cold misses, repeated same-line hits, conflicting lines, concurrent same-line misses, and working sets crossing capacity.

**Translation:** test same-page accesses, many distinct pages, TLB thrashing, and remote ownership changes.

**Migration:** force known ownership and a known requesting GPU; count page moves, transferred bytes, control acknowledgements, and resumed correctness.

**Contention:** compare one stream, independent streams, streams sharing a controller, and streams sharing a switch/link. The experiment should create the resource pressure the mechanism claims to relieve.

## 8.9 Validation ladder

1. Unit-level semantics: request parsing, policy decisions, data/mask correctness, response IDs.
2. Resource pressure: full queues/MSHRs, blocked outputs, retries, no drops/duplicates.
3. Control: flush/drain/restart, stale responses, migration, host copy interactions.
4. Small complete workload: CPU-reference output and expected trace sequence.
5. Microarchitecture calibration: latency/bandwidth/capacity/throughput.
6. Representative benchmark suite and multi-GPU patterns.
7. Hardware comparison if your paper claims hardware accuracy: specify device/compiler/input/config and measured intervals.

Existing tests provide a starting baseline, not coverage of your new mechanism. Add tests that exercise its distinguishing behavior and failure cases rather than mirroring helper functions.

## 8.10 Reproducibility manifest

Save with every run:

```yaml
run_id: fir-2gpu-baseline-001
mgpusim_commit: 70cf961d78d2b2e8e052fcaadabbd47cd3315c0c
akita_module: github.com/sarchlab/akita/v3
akita_version: v3.0.0-alpha.31
akita_replacement: ../akita
akita_commit: 64e340f27afa0b8155eb01dbed38c3c451fdb170
go_version: go1.24.2
mode: timing
gpus: [1, 2]
benchmark: fir
length: 1024
verification: true
magic_memory_copy: false
engine: serial
measurement_interval: stock-runner-reporting
```

Add modified-source patch/commit, effective builder parameters, topology, policy/seed, code-object SHA-256, compiler information for regenerated binaries, command line, host platform, raw outputs, and analysis-script version. The manifest above is illustrative, not an output file generated by the runner.

If inputs/policies are deterministic, identical serial repetitions should agree; investigate differences before averaging them away. If workloads/policies are stochastic, report seed distribution and variation. Architectural simulation can be deterministic and still have unvalidated modeling assumptions.

## 8.11 Ablation and sensitivity

For compression plus prefetching, compare baseline, compression only, prefetching only, and both. Sweep codec latency/throughput, queue capacity, data compressibility, and prefetch degree/distance. For placement/migration, hold scheduling fixed and sweep remote cost, page size, and migration thresholds.

Pair performance with a mechanism metric: reduced remote bytes, fewer misses, lower queue wait, improved balance, or fewer migration stalls. A speedup without the predicted causal change requires investigation.
