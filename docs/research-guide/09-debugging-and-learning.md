# 9. Debugging and a practical learning path

[Guide index](README.md) · Previous: [Experiments](08-experiments-and-metrics.md) · Next: [MGPUSim source atlas](10-mgpusim-source-atlas.md)

## 9.1 Read along one transaction

Trying to understand every file sequentially is inefficient. Begin with a tiny FIR launch, then follow one vector load and its response. At each boundary write down source/destination port, request ID, address domain, byte size, pending state, service delay, and completion owner.

Recommended order:

1. `samples/fir/fir.go` and benchmark `fir.go`.
2. Runner flags and platform construction.
3. Driver launch command and CP launch handling.
4. Dispatcher and CU wavefront mapping.
5. CU scheduler, decoder, vector memory unit, coalescer.
6. ROB, translator, TLB, L1, L2, controller.
7. Response matching back to CU and driver.
8. Repeat with a remote address through RDMA.
9. Repeat with migration/control messages.

Use the atlas for symbol names rather than guessing a file from a paper's architecture diagram.

## 9.2 Useful source searches

From the workspace root:

```bash
rg -n 'NewLaunchKernelReq|processLaunchKernel|EnqueueLaunchKernel' mgpusim
rg -n 'Tick\(|runPipeline|processInputFromVectorMem' mgpusim/timing/cu
rg -n 'SetLowModuleFinder|LowModule|ModuleForOtherAddresses' mgpusim/samples/runner
rg -n 'Send\(|Retrieve\(|GetRspTo|RespondTo' mgpusim/timing/rdma
rg -n 'Migration|Shootdown|Restart|Drain' mgpusim/driver mgpusim/timing
rg -n 'Collect\(|StartTask|EndTask|Step' mgpusim/samples/runner mgpusim/timing
```

Resolve Akita with chapter 12's module command, then search the sibling `akita/`: it is now the source of the running cache/TLB/network.

## 9.3 Compile-time failures

**Missing `sim` package or incompatible port/ID types:** confirm both local module declarations and the replacement path. This baseline requires Akita v3 APIs; changing only one repository to another major version breaks compatibility.

**Your changes compile but results do not change:** inspect `go list -m`, builder selection, the chosen mode (`-timing`), and whether the new component/policy is wired. Print/export effective configuration and count a known request at the intervention.

**Unsupported HSACO or instruction:** confirm target ISA, code-object ABI, kernel symbol, and decoder support. First test an unchanged embedded binary. A modern compiler may emit an unsupported format/opcode even for a similar source program.

## 9.4 Incorrect output

Find the first divergence, not just the final checksum. Compare against a CPU reference or functional run using a tiny deterministic input. Inspect ABI field layout, global offsets/tails, pointer ownership, dirty masks, active lanes, response IDs, and stale mappings.

For memory changes, test a full write, masked write, read-after-write, dirty eviction, DMA copy, remote read/write, and migration independently. If only multi-GPU output fails, separate work coverage from data locality before assuming the fabric is at fault.

An instruction debugger can expose register/PC differences. It is expensive at large scale; restrict the problem first. The input/trace file's decompression is host tooling behavior, distinct from a simulated memory-compression engine.

## 9.5 Hangs and apparent deadlocks

Classify what is stuck:

- The engine advances forever: likely endless ticking, cyclic retry, or workload that never reaches completion.
- Engine time stops with pending host work: a component may have lost its wakeup or the driver may wait on a response that will never arrive.
- Queues fill: trace which downstream resource refuses admission and whether it can eventually drain.
- A control operation stalls: inspect outstanding acknowledgement counts and whether normal traffic is correctly paused/drained.

Check:

1. Every accepted request has a retained transaction owner.
2. Every sent request has a valid destination on the connection.
3. Every response matches the ID expected by its receiver.
4. Failed sends retain input/output state and have a retry wakeup.
5. Timed internal work schedules ticks/events until it can complete.
6. Responses are not blocked behind a request that waits for those responses.
7. Flush/drain does not cancel work whose completion count is still awaited.
8. Restart acknowledgements and state transitions occur exactly once.

Monitor the smallest failing configuration. Full-buffer snapshots are evidence of where pressure accumulates; they do not by themselves identify the root cause upstream or downstream.

## 9.6 Tracing without drowning in output

Use metrics to locate suspicious components, then trace a short interval around the event. The v3 runner supports partial visual trace windows in seconds. A 1 microsecond boundary is `0.000001`, not `1`.

Trace concepts:

- Start/end task: a duration at a named component/location.
- Parent task: causal nesting, such as a request caused by an instruction.
- Step: an event within a task, such as cache hit/miss classification.
- Request lifecycle: initiate, receive, complete, finalize across boundaries.

Preserve causal IDs when adding instrumentation. A count of emitted messages is not the same as a count of completed operations. Incomplete tasks may indicate truncation, cancellation, or a real lost completion.

The matching local tools are Akita v3 `monitoring`, `tracing`, and `daisen`. Confirm visualizer/trace compatibility before debugging a database import problem as a simulator problem.

## 9.7 Host performance versus architecture

If simulation is slow but simulated time/metrics look correct, profile the Go process. Full tracing, repeated allocations, linear ID searches, and unnecessary ticks can dominate wall time. Improve infrastructure carefully without changing queue service or event order.

Benchmark a host optimization using identical workload, architectural metrics, and output correctness. A hardware-model optimization can increase host runtime while reducing simulated runtime; report them separately.

## 9.8 A staged learning curriculum

**Exercise 1 — events:** run the v3 event example, change insertion order and times, and explain the output. Read engine/ticker source in the active dependency.

**Exercise 2 — workload:** run FIR emulation and timing at length 1024 with verification. Identify which code allocates data and which code executes instructions. Parse metrics and convert seconds to nanoseconds/microseconds.

**Exercise 3 — one memory request:** trace a vector load through coalescer, ROB, translator, cache, and response matching. Explain why one wavefront produces fewer than 64 transactions on contiguous data.

**Exercise 4 — capacity:** change one cache capacity in an isolated experiment. Construct a working set that crosses that capacity; predict miss behavior. Verify effective geometry and unchanged output.

**Exercise 5 — multi-GPU:** run FIR on 1,2 devices with divisible lengths. Inspect work offsets, page owners, and RDMA counts. Change placement while holding work split fixed.

**Exercise 6 — scheduling:** inspect partition/round-robin/greedy dispatch and resource reservation. Add counters for allocation failures or work assigned per CU before inventing a policy.

**Exercise 7 — pass-through:** insert a bounded forwarding component at a chosen memory boundary. Prove request/response identity and baseline correctness before adding delay.

**Exercise 8 — mechanism:** add one explicit service cost or decision rule. Use a microbenchmark whose expected latency/traffic effect you can calculate. Only then begin a full research sweep.

**Exercise 9 — component construction:** study local Akita's ideal controller, then build a small v3 component with bounded state and correct port retries. Compare its behavior with its intended latency/throughput.

## 9.9 Questions to answer before a paper-scale sweep

- Can I prove the selected source/parameters are active?
- Does each device execute its intended useful work?
- Is physical data placement the intended one?
- Is the bottleneck modeled and exercised?
- Are new state/resources finite and are costs explicit?
- Do flush/migration/copy paths obey the new mechanism?
- Are time and traffic metrics measuring the stated ROI?
- Do correctness and mechanism-specific tests pass under pressure?
- Can another researcher reconstruct the exact binary, sources, configuration, and inputs?

If one answer is unknown, use the smallest experiment that resolves it before expanding the suite.
