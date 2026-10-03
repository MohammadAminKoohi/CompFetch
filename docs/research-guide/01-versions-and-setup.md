# 1. Versions, dependencies, and first runs

[Guide index](README.md) · Next: [Simulation foundations](02-simulation-foundations.md)

## 1.1 What each project supplies

Akita supplies event scheduling, component clocks, messages and buffered communication, reusable memory/network models, hooks, and observation tools. MGPUSim supplies GPU-specific instruction handling, wavefront execution, compute units, command processing, a simulated driver, workload wrappers, and assembled GPU platforms. The official [Akita overview](https://akitasim.dev/docs/akita/) describes this framework/simulator split.

The executable you normally run is a **Go program containing both the host workload and simulator**. You do not need physical AMD GPUs to execute an already supplied benchmark. An AMD-targeting compiler is relevant when producing a new GPU code object, not when building the Go simulator around existing embedded code objects.

## 1.2 Exact dependency situation here

The workspace is pinned to a matching v3 pair:

- `mgpusim/`: module `github.com/sarchlab/mgpusim/v3`, source imported from release **v3.0.0**, upstream commit `70cf961d78d2b2e8e052fcaadabbd47cd3315c0c`.
- `akita/`: module `github.com/sarchlab/akita/v3`, source imported from release **v3.0.0-alpha.31**, upstream commit `64e340f27afa0b8155eb01dbed38c3c451fdb170`.
- This project tracks both source trees as ordinary files in one Git repository. A fresh clone has one `.git` directory at the workspace root.
- Both modules declare **Go 1.20**; the verified host toolchain is Go 1.24.2.
- MGPUSim requires that Akita version and actively replaces it with the sibling checkout:

```go
replace github.com/sarchlab/akita/v3 => ../akita
```

Verify from `mgpusim/`:

```bash
go version
go env GOWORK
go list -m -f '{{.Path}} {{.Version}} {{.Dir}}' github.com/sarchlab/akita/v3
git status --short
git log -1 --oneline
```

The module directory must point to this workspace's `akita/`, not a Go module-cache copy. For example:

```text
github.com/sarchlab/akita/v3 v3.0.0-alpha.31 /Users/amin/Desktop/MultiGpu-Simulator/akita
```

`GOWORK` matters because a parent Go workspace can alter resolution. Record actual resolution and the root repository revision/patch in every experiment. With replacement active, the `require` tag is a baseline label; the contents of the local directory are what Go compiles.

## 1.3 Development and restoring the pinned baseline

The project is one repository containing both source trees. Create a development branch at the workspace root before changing either module:

```bash
# From the workspace root:
git switch -c research/my-experiment
```

MGPUSim GPU/driver/builder edits belong in `mgpusim/`. Shared engine/cache/TLB/DRAM/network edits belong in `akita/`. Rebuild MGPUSim after changing either tree; the local replacement already connects them.

Cloning this project recreates both source trees and the active replacement. To reconstruct them separately from upstream, select MGPUSim `v3.0.0` and Akita `v3.0.0-alpha.31`, place them side by side, and run from `mgpusim/`:

```bash
go mod edit -replace=github.com/sarchlab/akita/v3=../akita
go list -m -f '{{.Dir}}' github.com/sarchlab/akita/v3
go test ./...
```

Preserve local edits before switching revisions. Keep the two module directories adjacent so the relative replacement resolves. No `go.work` is required. Do not change only one module to another major API generation; first choose a matching pair and revalidate the complete baseline.

## 1.4 Build and run the present MGPUSim

From the workspace root:

```bash
cd mgpusim
go build -o /tmp/mgpusim-fir ./samples/fir
mkdir -p /tmp/mgpusim-first-run
cd /tmp/mgpusim-first-run
/tmp/mgpusim-fir -help
/tmp/mgpusim-fir -length 1024 -verify
/tmp/mgpusim-fir -timing -length 1024 -verify -report-all
```

The first workload run is functional emulation. The second creates the detailed timing GPU. Output paths are relative to your working directory; separate output directories prevent metrics and traces from overwriting another run.

The timing runner starts a monitoring HTTP server and prints its address. A restrictive sandbox can reject socket binding before simulation starts. That is an execution-environment restriction, not a failed GPU correctness test. Use an environment that permits the monitoring server or deliberately modify your own runner to omit monitoring; this stock runner has no `-no-monitor` flag.

The supplied HSACO is embedded in the Go benchmark. The first-run procedure does not install ROCm or compile OpenCL.

## 1.5 Two-GPU first run

```bash
/tmp/mgpusim-fir -timing -length 1024 -gpus 1,2 -verify -report-all
```

The ascending GPU list is intentional: [runner.go](../../mgpusim/samples/runner/runner.go) builds as many GPUs as the **last list entry**, not its maximum. GPU IDs start at 1. A list such as `2,1` can ask for GPU 2 while only building one GPU. Use ascending, distinct, positive IDs.

FIR explicitly partitions work across selected GPUs. Arbitrary benchmarks are not automatically partitioned just because `-gpus` contains multiple devices. Read each benchmark's `SelectGPU`, allocation, and `exec` methods. Choose lengths compatible with its work split; FIR's division by GPU count truncates remainders.

## 1.6 Practical checks before editing

```bash
cd /path/to/MultiGpu-Simulator/mgpusim
go test ./driver/... ./timing/... ./kernels ./insts ./emu
git rev-parse HEAD
git status --short
go list -m all
```

The full MGPUSim `go test ./...` suite passed after local dependency alignment; these focused packages are a quicker development check. Functional and timing two-GPU FIR runs with length 1024 also passed. See the [verification record](VERIFICATION.md) for commands, measurements, and limits.

The installed Go 1.24.2 toolchain satisfies both modules' Go 1.20 directives. Both checkouts can now be built with the same toolchain.

## 1.7 Read older tutorials critically

The local [benchmark tutorial](../../mgpusim/doc/prepare_benchmarks.md) contains older `GPUPtr`, allocation signatures, and `go-bindata` examples. Present FIR uses `driver.Ptr`, a `Context`, and `//go:embed`. The README mentions a `samples/experiment` directory that is absent here. Use actual `samples/runner/` and a real sample as templates.

Keep a simple rule: **a tutorial teaches intent; the selected source establishes the API.**
