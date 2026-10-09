# Verification and evidence record

[Guide index](README.md)

Revalidated after local version alignment on 28 September 2026, before the two source trees were imported as ordinary files into this project repository:

- **MGPUSim v3.0.0**, commit `70cf961d78d2b2e8e052fcaadabbd47cd3315c0c`.
- **Akita v3.0.0-alpha.31**, commit `64e340f27afa0b8155eb01dbed38c3c451fdb170`.
- Active replacement in MGPUSim: `github.com/sarchlab/akita/v3 => ../akita`.
- Resolved dependency directory: `/Users/amin/Desktop/MultiGpu-Simulator/akita`.
- Both module files declare Go 1.20. Verified host toolchain: `go1.24.2 darwin/arm64`.

## Version and resolution checks

```bash
# From the workspace root:
git log -1 --oneline
git status --short
# From mgpusim/:
go list -m -f '{{.Path}} {{.Version}} {{.Dir}}' github.com/sarchlab/akita/v3
```

MGPUSim was already at its v3.0.0 tag. Akita was switched from its previous v5 checkout to the exact version required by MGPUSim. Their pinned source trees are now included in the root project repository, so new clones have a single Git history. Create a branch at the root when implementing research changes.

## Full package tests

Passed from **each** repository:

```bash
GOCACHE=/tmp/mgpusim-guide-go-cache go test ./...
```

MGPUSim's full suite passed while resolving the local Akita replacement. Akita's full suite passed with its own pinned dependencies, including engine, pipeline, tracing, caches, DRAM/internal timing/queues, translation, networks, and monitor tests.

Akita's older dependency versions required downloads. Its initial sandboxed test attempt was blocked from writing Go module-cache lock files; the authorized rerun downloaded the dependencies and passed. There were no simulator test failures to fix.

These commands execute available Go tests and build packages with no tests. They do not automatically execute every standalone acceptance program or validate against physical GPUs.

## Examples and smoke run

The v3 event example passed from both modules:

```bash
GOCACHE=/tmp/mgpusim-guide-go-cache go run \
  ../docs/research-guide/examples/event-v3/main.go
```

Expected/observed output:

```text
event at 1 ns
event at 3 ns
```

The standalone timing experiment passed independent CPU-reference verification:

```bash
# From mgpusim/:
GOCACHE=/tmp/mgpusim-guide-go-cache go run \
  ../docs/research-guide/examples/research-baseline-v3/main.go \
  -num-gpus 2 -length 1024 -page-bits 12
```

Observed:

```text
mode=timing engine=serial gpu_ids=[1 2] length=1024 page_bytes=4096
workload_end_seconds=0.000012559000
verification_copy_interval_seconds=0.000000872000
final_simulated_seconds=0.000013431000
```

The final time agrees with the pre-alignment stock timing smoke run because the local Akita checkout now matches the previously selected dependency source. These are smoke-test observations, not a hardware-accuracy study. This standalone experiment attaches no HTTP monitor.

The stock FIR sample also built successfully against local Akita:

```bash
GOCACHE=/tmp/mgpusim-guide-go-cache go build \
  -o /tmp/mgpusim-local-v3-fir ./samples/fir
```

That rebuilt stock executable also passed functional verification with `-length 1024 -verify -gpus 1,2`.

## Documentation coverage and integrity

Regenerated the Go-parser source atlases for this exact pair:

- MGPUSim: **391 Go files**, 285 non-test, 106 test/mock, 100 source directories.
- Akita: **340 Go files**, 189 non-test, 151 test/mock, 49 source directories.
- Total: **731 Go files**.

The guide's framework chapter now describes v3 sim/components/ports and matching tools. The obsolete v5 event example was removed. The compression/prefetch note was rewritten for current v3 paths, HBM/controller traffic, and local replacement.

Run [the documentation checker](scripts/check_documentation.py) to verify relative links, atlas anchors, fences, and Go-file coverage. The source inventories can be regenerated with [generate_atlas.py](scripts/generate_atlas.py) and its Go parser helper.

## Historical limits of the September baseline verification

- No new GPU code object was compiled and no ROCm installation was performed.
- No physical GPU performance comparison or full standalone acceptance-program sweep was made.
- Research implementation recipes remain conceptual designs, not completed hardware mechanisms.
- Model behavior was not changed; the only tracked MGPUSim source-tree edit is its local dependency configuration. Akita's source matches the selected release tag.
- Extracted source declarations/comments identify file responsibilities; they do not independently validate every feature.

## CompFetch extension — 9 October 2026

The limits above describe the original baseline run. Subsequent work compiled
24 OpenCL entry points for twelve software compression/decompression codecs and
added tested MGPUSim emulator, decoder, and timing fixes. The matching local
Akita module and Go module versions are unchanged. See the detailed
[CompFetch validation record](../../mgpusim/benchmarks/compfetch/VALIDATION.md)
for native, independent-format, functional, timing, sanitizer, and baseline
regression checks. Its [README](../../mgpusim/benchmarks/compfetch/README.md)
describes the implemented scope and research limitations.
