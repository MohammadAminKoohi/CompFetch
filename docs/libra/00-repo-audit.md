# Phase 0 — Repository audit and baseline freeze

Audit date: 2026-10-29. **Gate P0: PASS, for the repository audit only.**
Phase 1 is **not started and not authorized**. This report records the existing
implementation, fresh baseline checks, and limitations; it does not establish
LIBRA feasibility or reproduce paper performance.

**Scope and source-control state**

The initial checkout was `GRIT`, contrary to the stated branch. After the user
explicitly authorized switching/creating the branch, the only branch mutation was:

```bash
git switch -c LIBRA libra
```

`LIBRA` was created from the existing lowercase `libra`, which matched `main`.
No GRIT commits were imported. The branches and source identities are:

| Identity | Value |
| --- | --- |
| Active branch | `LIBRA` (case-sensitive) |
| Root commit; also `main` and lowercase `libra` | `b3687632a033ed1e823cc1adde022b6e6600c930` |
| Read-only GRIT reference | `90b9a290e013678fc37f6df92d7e82c1af402ee4` |
| MGPUSim subtree at the audited commit | `f4d60089df7e32a724e94319abae68287e0f26d5` |
| Akita subtree at the audited commit | `81b62c8ce14e80692a52b8895e6238c13f5af71a` |

Both source trees are ordinary tracked directories in the root repository.
There are no separate checked-out MGPUSim/Akita Git revisions to report. The
subtree IDs above identify their exact contents. Akita has the same tree ID on
GRIT. The difference between the branches adds analytical GRIT code and reports;
the module files, driver, timing components, VM code, and runner are unchanged.

`git diff --stat GRIT...LIBRA` is empty because LIBRA is the merge-base ancestor.
`git diff --stat LIBRA..GRIT` correctly exposes the 27-file GRIT addition. The
empty three-dot comparison must not be interpreted as identical branch contents.

No tracked modifications existed at entry. These pre-existing untracked files
were preserved: `LIBRA.pdf`, `LIBRA_CODEX_ROADMAP.md`, `lll.zip`, and four reports
under `results/grit-demo/` (`index.html`, `normalized_performance.svg`,
`page_faults.svg`, `results.csv`). The reports became visible in status because
LIBRA does not contain GRIT's extra ignore rule. The existing stash was preserved.
An ignored GRIT CSV fixture also remains locally; see the GRIT findings below.
The ZIP was fingerprinted, not extracted or treated as the active checkout.

The only project files added in Phase 0 are this report, `STATUS.md`, and four
small JSON evidence files under `results/libra/audit/`. There is no simulator,
dependency, benchmark, policy, or architecture edit and no commit was made.

**Versions, dependencies, and build environment**

| Item | Fresh observation |
| --- | --- |
| Host toolchain | `go version go1.22.2 linux/amd64` |
| Both module Go directives | `go 1.20` |
| MGPUSim module | `github.com/sarchlab/mgpusim/v3` |
| Akita requirement in MGPUSim | `github.com/sarchlab/akita/v3 v3.0.0-alpha.31` |
| Active replacement | `replace github.com/sarchlab/akita/v3 => ../akita` |
| Actual resolved Akita directory | `/home/ali/Desktop/mgpu/CompFetch/akita` |
| `GOWORK` | Empty; no active Go workspace override |
| Root `GOMOD` | `/dev/null`; tests must run in the individual modules |
| MGPUSim selected module graph | 69 entries, including the main module; captured in `inventory.json` |
| Audit build settings | `GOCACHE=/tmp/libra-phase0-go-cache`, `GOTOOLCHAIN=local`, `-mod=readonly` |
| Tracked Go inventory | MGPUSim: 391 files, 106 named `*_test.go`, 100 directories; Akita: 340 files, 151 named `*_test.go`, 49 directories |

The included [version guide](../research-guide/01-versions-and-setup.md) identifies
MGPUSim as v3.0.0, originally imported from
`70cf961d78d2b2e8e052fcaadabbd47cd3315c0c`, and Akita as v3.0.0-alpha.31,
originally imported from `64e340f27afa0b8155eb01dbed38c3c451fdb170`.
These are **documented upstream provenance**, not the current root revision.
Those original commit objects and cached release `.info` files are absent here;
an independent upstream release-content comparison was not performed. The live
module definitions, local resolution, imported tree IDs, and unchanged source
state were verified. No dependency or toolchain upgrade was performed.

The installed Go version satisfies the declared minimum. The old verification
record used Go 1.24.2 on Darwin/arm64; its environment and times are historical
evidence. The present Go-file counts agree with that record. SHA-256 hashes for
both `go.mod`/`go.sum` pairs, the smoke harness, embedded FIR kernel, supplied
documents, and old reports are recorded in the inventory.

**Active architecture inventory**

These are source-inspected builder settings for the existing timing platform,
not new latency/bandwidth calibration results. File line numbers refer to the
root commit above.

| Component | Existing configuration and source evidence |
| --- | --- |
| GPU execution | R9 Nano-style GCN3; 16 shader arrays × 4 CUs = 64 CUs/GPU. `mgpusim/samples/runner/timingplatform.go:47`, `r9nanobuilder.go:84` |
| Clock and granularity | GPU 1 GHz; 64-byte cache lines; 4096-byte pages. `r9nanobuilder.go:84` |
| Device memory | 4 GiB/GPU; global storage includes an additional 4 GiB address region. `r9nanobuilder.go:94`, `timingplatform.go:145`. This reservation alone does not prove CPU first-touch behavior. |
| L2 cache | 2 MiB/GPU across 16 slices, 16-way. `r9nanobuilder.go:93`, `r9nanobuilder.go:511` |
| Translation hierarchy | Per-CU vector L1 TLBs and shared scalar/instruction L1 TLBs feed one GPU L2 TLB; it feeds the shared MMU. `shaderarray.go:330`, `r9nanobuilder.go:361`, `r9nanobuilder.go:817` |
| L2 TLB capacity | 64 ways × (4 GiB / 4 KiB / 64) sets = 1,048,576 entries/GPU; 64 MSHRs, 1024 requests/cycle configured. `r9nanobuilder.go:817` |
| MMU/page table | One MMU and page table created at platform scope; configured 100-cycle walk latency, 16 maximum requests in flight by the MMU builder default. `timingplatform.go:147`, `timingplatform.go:325`, `akita/mem/vm/mmu/builder.go:20` |
| Interconnect | `pcie.Connector`, `WithVersion(3,16)`, `WithSwitchLatency(140)`. `timingplatform.go:284`. Effective bandwidth was not measured. |
| Smoke configuration | Serial engine, GPUs 1 and 2, default non-unified allocations, no magic-copy middleware, no monitor. `docs/research-guide/examples/research-baseline-v3/main.go:29` |

Relevant translation/migration files are inventoried here for later work:

| Responsibility | Existing file / entry point |
| --- | --- |
| Virtual-to-physical translation | `akita/mem/vm/addresstranslator/addresstranslator.go` |
| TLB lookup and pending misses | `akita/mem/vm/tlb/tlb.go`, `tlbmshr.go` |
| Translation/migration messages | `akita/mem/vm/protocol.go:9` and `:158` |
| Page identity and ownership metadata | `akita/mem/vm/pagetable.go:13` |
| MMU walk completion and migration decision | `akita/mem/vm/mmu/mmu.go:81`, `:121`, `:162` |
| Physical allocation and static placement | `mgpusim/driver/internal/memoryallocator.go`, `mgpusim/driver/distributor.go:27` |
| Driver migration orchestration | `mgpusim/driver/driver.go:538` (`parseFromMMU`), `:561` (RDMA drain), `:585` (shootdown), `:689` (page preparation), `:732` (completion), `:811` (restart response) |
| GPU control | `mgpusim/timing/cp/commandprocessor.go`, `mgpusim/protocol/driverprotocol.go` |
| Page data transfer | `mgpusim/timing/pagemigrationcontroller/pmc.go:123`, `pmcprotocol.go` |
| Remote requests | `mgpusim/timing/rdma/comp.go`, `rdmaprotocol.go` |
| Platform assembly and reporting | `mgpusim/samples/runner/{timingplatform.go,r9nanobuilder.go,shaderarray.go,runner.go,report.go,metrics.go}` |

This inventory is not the Phase 1 feasibility matrix. No new migration,
first-touch, PTE-only, contention, or origin-propagation probes were run.

**GRIT reference review and reuse boundaries**

On LIBRA, `mgpusim/research/grit/`, the Go source of `mgpusim/cmd/grit-replay/`,
`grit_implementation/`, `docs/grit-demo.md`, and `scripts/grit-demo.sh` are absent
from the tracked checkout. The command directory exists only because an ignored
CSV fixture was left there. Directory existence does not make the Go package
available. Consequently:

- `go test ./research/grit ./cmd/grit-replay`: **not runnable here; not executed**.
- `./scripts/grit-demo.sh -out ../results/libra/audit/grit-demo`: **not runnable here; not executed**.

This follows Phase 0 tasks 3 and 6, which explicitly permit reference inspection
when sources are absent. GRIT was inspected with `git show`/`git ls-tree` and its
trace blobs were streamed through `git show`; no checkout or source copy was used.

The four Go files `grit.go`, `grit_test.go`, `trace.go`, and `stats.go` are
blob-identical between `GRIT:grit_implementation/grit/` and
`GRIT:mgpusim/research/grit/`. The latter is a pure analytical model. Its CLI
compares on-touch, access-counter, duplication, and adaptive GRIT over the same
recorded sequence. It does not execute an Akita timing engine or modify page
placement in the timing simulator. `normalized_performance` is baseline modeled
cost divided by policy modeled cost.

All seven cost constants in `GRIT:mgpusim/research/grit/grit.go:65` are explicitly
illustrative arbitrary units:

| Constant | Value |
| --- | ---: |
| `CostLocalHit` | 1 |
| `CostRemoteAccess` | 8 |
| `CostHostFault` | 15 |
| `CostDuplicate` | 20 |
| `CostWriteCollapse` | 30 |
| `CostMigration` | 40 |
| `CostPALookup` | 1 |

The code uses an access-counter threshold of 256, fault threshold of 4, and a
fixed 8-page group. Policy selection uses switch ratio 0.15 and write ratio 0.35;
the comments identify these ratios as the implementation's calibration. The
model resets its per-page state on policy changes and propagates a policy when
more than half of the entire eight-page group agrees. It has no modeled timed
queues, contention, page-byte transfer, or full hierarchical GRIT grouping.
Its costs must not calibrate LIBRA's migration/remote-access tradeoff.

The five policy tests and three top-level CLI tests were read, not freshly run.
The CLI has a reproducibility gap: `TestBundledResultsMatchSuppliedModel` reads
`testdata/supplied-results.csv`, but that file is absent from the GRIT commit.
It exists only in this local workspace and is ignored by `mgpusim/.gitignore:11`
(`*.csv`). Read-only reproducers:

```bash
git ls-tree -r GRIT mgpusim/cmd/grit-replay/testdata
git check-ignore -v mgpusim/cmd/grit-replay/testdata/supplied-results.csv
git show GRIT:mgpusim/cmd/grit-replay/main_test.go
```

The first command produces no entries; the second identifies the ignore rule.
Thus the committed test is expected to lack its fixture in a clean checkout.
This is a source-level finding, not a newly observed failing test. A future,
separately authorized reuse should include and validate the fixture explicitly.

**Trace inventory and archived results**

All five committed compressed traces were read completely, without executing
the replay model. Counts, field names, timestamps, blob IDs, and SHA-256 hashes
are in [grit-trace-inventory.json](../../results/libra/audit/grit-trace-inventory.json).

| Archived trace | Translation-completion records | Old GRIT modeled ratio | Old GRIT modeled faults |
| --- | ---: | ---: | ---: |
| aes | 15,000 | 12.2097 | 43 |
| bitonicsort | 15,000 | 0.9748 | 630 |
| fir | 8,829 | 2.2031 | 44 |
| matrixmultiplication | 15,000 | 1.9136 | 140 |
| stencil2d | 11,235 | 1.3269 | 522 |

The last two columns are **pre-existing offline analytical results**, checked
against `GRIT:docs/grit-demo.md`, not fresh replay or timing measurements. The
local old CSV has 20 rows and is byte-identical to the ignored comparison fixture
(SHA-256 `18a50d1d1e8db4f8f16b18bb544619860f5eaba0b38968ed4dce95382d647cd4`).
No old report was overwritten or published as a new experiment.

Across 65,064 raw records, the only event type is `translate_complete`. All five
traces contain device IDs 1–4, no malformed JSON lines, and no decreasing
`time_ns` values in file order. These are schema/content checks, not a verification
of their original capture conditions or kernel correctness.

The raw JSON has 21 fields: `event`, `time_ns`, `component`, `device_id`, `pid`,
`vaddr`, `paddr`, `page_size`, `vpn`, `ppn`, `offset_in_page`, `log2_granule`,
`granule_index`, `access_bytes`, `req_kind`, `req_id`, `translation_req_id`,
`page_vaddr`, `page_paddr`, `page_device_id`, and `page_valid`.
It has **no explicit `SMID`/CU-ID field and no TLB-miss/far-fault distinction**.
Component names contain partial topology information, including shared
instruction translators such as `GPU[1].SA[0].L1IAddrTrans`; they are not a
validated originating-SM identifier for every event.

`GRIT:mgpusim/research/grit/trace.go:17` retains only `TimeNs`, `Device`, `VPN`,
and `Write`. It drops physical ownership, PID, request IDs, and component names;
silently skips malformed JSON; filters to translation completions; and preserves
file order rather than sorting. The cost simulation does not use timestamps to
schedule hardware events. Its reported faults are policy-model outcomes, not
observed timing-simulator far faults. The loader's comment references an
`akita/mem/vm/memtrace/memtrace.go` exporter which is absent from both audited
source trees; the archived capture cannot currently be regenerated from that
referenced exporter. No capture command/input manifest was established in Phase 0.

Reuse plan, without importing anything now: retain test/CLI/report conventions
and immutable trace fixtures for parser or offline diagnostics; audit any reused
bookkeeping and fixture first; create separate LIBRA policy/parser code only in
its authorized later phase. Do not import these cost constants, synthesize SM
identity, treat completions as last-level misses/far faults, or use this model as
a timed GRIT performance baseline.

**Fresh baseline commands and exact results**

The following tests were run once in each module, with no cached test results
(`-count=1`). No modules or sums changed. The two suites ran concurrently; their
host wall times include compilation and test orchestration.

```bash
# From akita/ and, separately, from mgpusim/:
/usr/bin/time -f 'wall_seconds=%e max_rss_kib=%M exit_status=%x' \
  env GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go test -mod=readonly -count=1 -timeout=10m ./...

# From mgpusim/:
GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go list -mod=readonly -m -f '{{.Path}} {{.Version}} {{.Dir}}' \
  github.com/sarchlab/akita/v3

/usr/bin/time -f 'wall_seconds=%e max_rss_kib=%M exit_status=%x' \
  env GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local \
  go run -mod=readonly ../docs/research-guide/examples/research-baseline-v3/main.go \
  -num-gpus 2 -length 1024 -page-bits 12
```

| Fresh check | Exact result | Host wall time |
| --- | --- | ---: |
| Local Akita resolution | `github.com/sarchlab/akita/v3 v3.0.0-alpha.31 /home/ali/Desktop/mgpu/CompFetch/akita`; exit 0 | Not timed |
| Akita full suite | Exit 0; 28 `ok` packages, 21 packages with no test files; no failures | 37.80 s |
| MGPUSim full suite | Exit 0; 20 `ok` packages, 80 packages with no test files; one `ok` package (`samples/fir`) explicitly has no tests to run; no failures | 41.46 s |
| One unmodified two-GPU FIR timing run | Exit 0; independent CPU-reference verifier printed `Passed!` | 0.92 s |
| GRIT unit/CLI tests and demo | Not runnable in LIBRA; source-review exception used | Not run |

These are package counts, not individual test-case counts. Full `go test ./...`
builds packages with no tests; it does not run every standalone benchmark or
acceptance program. No race-detector or multi-workload campaign was run.

The fresh timing output was:

```text
mode=timing engine=serial gpu_ids=[1 2] length=1024 page_bytes=4096
workload_end_seconds=0.000012558000
verification_copy_interval_seconds=0.000000871000
final_simulated_seconds=0.000013429000
2026/10/29 12:09:56 Passed!
wall_seconds=0.92 max_rss_kib=372296 exit_status=0
```

Evidence class: **timed MGPUSim smoke result**. The harness records time after
`benchmark.Run()` (initialization, host copies, and kernels), then separately
measures `benchmark.Verify()`'s copy interval. The final time includes both.
Kernel-only runtime is **not measured**. The verifier checks all 1,024 FIR outputs
against an independent 16-tap CPU computation.

The harness does not enable unified allocation or any LIBRA policy. Its input
and output arrays are each one 4 KiB page; the existing distributor's remainder
rule places each on the first selected GPU. This is source-derived placement,
not a newly instrumented ownership/traffic measurement. The run does not prove
dynamic migration, dirty-page handoff, CPU-first-touch, PTE-only prefetch,
prefetch coverage, concurrency safety, or paper-equivalent performance.

| Time boundary | Fresh run | Historical guide snapshot | Fresh minus historical |
| --- | ---: | ---: | ---: |
| Workload end | 12,558 ns | 12,559 ns | −1 ns |
| Verification copy | 871 ns | 872 ns | −1 ns |
| Final time | 13,429 ns | 13,431 ns | −2 ns |

The older [verification record](../research-guide/VERIFICATION.md) is not an exact
timing oracle for this host/toolchain. Functional verification passed; the small
timing difference is recorded without assigning an unproven cause. Only the one
requested timing smoke test was run, so cross-run determinism is not established.
If exact repeatability becomes a gate, the limited follow-up is to repeat this
same command under a fixed environment before changing simulator code.

**Paper context, assumptions, and remaining risks**

The local [LIBRA paper](../../LIBRA.pdf), DOI
`10.1109/ISCA66397.2026.00158`, was read for Section IV-A/B/C and Figures 7–13,
Section V and Tables III/IV, and Section VI and Figures 14–24/Tables V/VI.
Rendered PDF pages 5–12 were inspected as well as extracted text. The complete
856-line roadmap and its prescribed local guide chapters were read.

The paper trains per-SM multi-way/multi-stride state from last-level TLB misses,
triggers prediction on far faults, and coordinates migration versus PTE-only
mapping with estimated access counts and measured costs. The archived GRIT
events and policies do not implement these mechanisms.

Material baseline differences already visible in the inventory are 64 CUs rather
than the paper's 108 SMs/GPU, two TLB levels rather than three, one shared MMU/page
table rather than per-GPU GMMUs/tables, the PCIe-style fabric rather than the
paper's GPU-GPU NVLink/CPU-GPU PCIe-v4 models, fixed 4 GiB/GPU rather than capacity
at 70% of each workload footprint, and a tiny two-GPU FIR rather than the paper's
four-GPU, 23-application evaluation. Table III also specifies an 8-way L2 cache;
this builder uses 16 ways. These differences are recorded, not repaired.

The paper's 81.8% accuracy, 83.9% coverage, 19,967 average prefetched pages,
30% improvement over GRIT, and 3.2% CPU overhead are published reference targets,
not measured results from this audit. Its Figure 8 example and Equation 2 are
future validation requirements. Specification inconsistencies such as 108 SMs
in Table III versus 100 in the MMAT area discussion and differing counter widths
remain unresolved; no implementation defaults were invented.

Known limitations to carry forward: missing timed GRIT/other paper baselines;
unreproducible archived capture provenance; ignored GRIT fixture; source-version
labels not independently compared to upstream releases; no calibrated link or
migration costs; no validation of authentic source-SM/far-fault events; and no
full migration/PTE-only/oversubscription correctness evidence. A Phase 1 audit
must assess these capabilities before implementation decisions. None requires
an unapproved architecture change in Phase 0.

**Acceptance criteria and artifacts**

| P0 criterion | Status | Evidence |
| --- | --- | --- |
| Exact LIBRA branch confirmed | PASS | Authorized creation from lowercase `libra`; current branch and root commit recorded |
| Architecture/dependency inventory | PASS | Actual builders, module resolution, tree IDs, hashes, selected module graph |
| Existing GRIT studied read-only | PASS | Code, all five traces, historical outputs, missing fixture/exporter limitations documented |
| Runnable baseline/test status explicit | PASS | Both full Go suites and one verified timing run; GRIT packages explicitly not runnable here |
| Required Phase 0 documentation | PASS | This report and `STATUS.md` |
| No unexplained source/dependency changes | PASS | Final integrity checks recorded in `inventory.json`; only allowed documentation/evidence additions |
| Phase boundary respected | PASS | No Phase 1 deliverable or LIBRA implementation created |

Evidence artifacts are [inventory.json](../../results/libra/audit/inventory.json),
[baseline-tests.json](../../results/libra/audit/baseline-tests.json) (complete raw
test/smoke output), [grit-trace-inventory.json](../../results/libra/audit/grit-trace-inventory.json),
and [commands.json](../../results/libra/audit/commands.json) (inspection and test
commands). Go build cache and PDF inspection intermediates are under `/tmp`.
No dependency on those temporary files is needed to read the recorded results.

**Recommendation: REQUEST APPROVAL FOR NEXT PHASE, then STOP.** Phase 0 is
complete. Per roadmap Section 0.1 and Phase 1's entry condition, explicit user
approval is required before producing the Phase 1 memory-system feasibility audit.
