# Git artifact tracking cleanup

The previous HEAD tracked5,966 files totaling812.46MiB. This cleanup removes1,861 generated files in total, including bulk captures,
native fixture dumps and a compiled-host artifact, from the index:
742.46MiB. Every local file remains byte-identical. The original scientific commit
history is preserved; this is a forward-only tracking correction, not a history purge.
Older published objects therefore remain in Git history.

Source, original ISA assets, upstream web runtime bundles, the original BFS input,
compact reports/metrics/figures, scripts and provenance hashes remain tracked.
Generated JSONL streams, native Test*.json dumps, raw benchmark output, development
captures and the compiled PCIe acceptance program are ignored. Six complete old
replay reports are retained as small lossless gzip files.

Existing pipeline/replay regressions require six old inputs. Their exact bytes are
packaged under `testdata/libra/legacy-fixtures/` (48.1MB→1.53MB), with SHA256 checks.
A new clone restores ignored raw inputs using `python3 scripts/libra-test-fixtures.py`
before the Go tests. This changes no Go source, simulation, workload or executable.
Fresh-destination restoration and idempotence are verified; the affected original
Go packages are tested without weakening assertions.

`before.json.gz` records every removed Git blob and preserved local SHA256;
`remove-paths.txt` is the exact index-only removal list. `summary.json` records the
bounds. Do not stage whole results folders or force-add bulk outputs.

The original push failed with HTTP408. Its estimated missing-object transfer was
only6.26MB despite the much larger tracked working tree; tracking cleanup alone
cannot establish that the HTTP/proxy timeout is fixed. The retry uses bounded,
per-command HTTP transport settings and visible progress, without rewriting history.
