# LIBRA multi-GPU research workspace

A LIBRA research implementation built on **MGPUSim v3** and **Akita v3**, with
original GPU ISA workloads, causal prediction and placement decisions, and native
page migration with checked retirement and frame reuse.

See the [current research status](docs/libra/STATUS.md) for validated capabilities,
measured results, and remaining limitations. Supported simulator profiles are
reported separately; this repository does not claim paper-equivalent hardware or
benchmark results.

## Repository layout

| Directory | Contents |
| --- | --- |
| `mgpusim/` | GPU simulator, original applications, and LIBRA implementation/tests |
| `akita/` | Event engine, memory, translation, cache, and interconnect components |
| `docs/libra/` | Implementation contracts and experimental reports |
| `docs/research-guide/` | Architecture guide, setup, and source navigation |
| `scripts/` | Reproduction and verification commands |
| `testdata/libra/` | Compact, checksum-verified regression inputs |
| `results/` | Reviewed metrics, summaries, figures, and evidence manifests |

## Build and test

Use Go 1.20 or newer and Python 3.9 or newer. Both Go modules are included here;
MGPUSim resolves Akita through its local `replace` directive.

```sh
python3 scripts/libra-test-fixtures.py
go -C akita test ./...
go -C mgpusim test ./...
```

The fixture command restores six exact legacy regression inputs to ignored local
paths. It verifies checksums and preserves changed existing files. No synthetic
replacement or filtered event population is used.

For simulator setup and reproducible experiments, start with the
[research guide](docs/research-guide/README.md) and
[version/setup instructions](docs/research-guide/01-versions-and-setup.md).
The benchmark entry point is `mgpusim/samples/libra-performance/`; configurations
and accepted measurements are documented with their corresponding reports.

## Artifact policy

Track source, original runtime assets, compact regression inputs, documentation,
reviewed summaries, figures, and provenance hashes. Bulk traces, native fixture
dumps, full benchmark captures, compiled host programs, and local agent planning
files remain outside Git. Historical measurements and local raw evidence are
preserved; a Git tracking cleanup does not delete those files.

Pinned upstream baseline: MGPUSim **v3.0.0** and Akita **v3.0.0-alpha.31**.
