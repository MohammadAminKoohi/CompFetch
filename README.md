# Multi-GPU simulator research workspace

Start with the [Akita and MGPUSim research guide](docs/research-guide/README.md).

It explains simulation mechanics, GPU execution and memory paths, multi-GPU placement/RDMA/migration, research extension points, experiment methodology, and both source trees by package/file.

**Pinned baseline:** MGPUSim **v3.0.0** and Akita **v3.0.0-alpha.31**. Both source trees are included in this repository, and MGPUSim uses the adjacent `akita/` directory through `replace github.com/sarchlab/akita/v3 => ../akita`. Both modules declare Go 1.20. See [versions and setup](docs/research-guide/01-versions-and-setup.md).

Before running the LIBRA pipeline/replay Go tests on a fresh clone, restore their
six checksum-verified legacy inputs:

```sh
python3 scripts/libra-test-fixtures.py
```

The compact inputs live under `testdata/libra/legacy-fixtures/`; the command
restores the exact original bytes to ignored result paths without overwriting
changed local files. Bulk traces, benchmark captures and compiled host programs
are local artifacts. Keep only reviewed source, scripts, compact summaries,
figures and evidence hashes in Git.
