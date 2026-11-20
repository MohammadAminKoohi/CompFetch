# Phase 5/6 verified checkpoint

Automated verification sign-off: Codex, 2026-10-30. This records completed
standalone work, not approval for active LIBRA. P3 remains PARTIAL.

The single Git root is this project. `akita/` and `mgpusim/` are ordinary tracked
directories, not independent repositories or submodules. Branch `LIBRA`, parent
`a7a0f860456d52b082a8dec9c9cf44015512eb30` → verified checkpoint
`819781cb005fec69cde931134d7c4480c3a25d46`. The parent/tree and post-commit status
are recorded in `results/libra/p07/checkpoint/commit.json`. This paragraph was
updated after the commit, without amending it. No tag or push is requested.

## Review and preservation

The checkpoint includes the P5 estimator, monitoring extension, PPC and connection;
P6 replay, CLI, tests and experiment scripts; P5/P6 specifications and instructions;
STATUS; small evidence manifests, commands and summaries. The exact reviewed file
inventory is `results/libra/p07/checkpoint/staged-inventory.json`. No simulator,
protocol, scheduler, timing, dependencies or GRIT files changed in P5/P6.

The authoritative P6 cohort is `results/libra/p06/validated-authoritative/`.
Independent SHA256 verification matches all 4488 P6 manifest entries. P5's manifest
differs only in the three files explicitly superseded in P6 (STATUS, pipeline and
trace adapter); all other entries match. Historical verifier scripts have historic
HEAD expectations and write results; they were inspected, not rerun over preserved
evidence. Full initial status, diff, ownership and verification are in
`results/libra/p07/checkpoint/initial.json`.

ZIPs, generated executable binaries, raw large traces/logs, caches and unrelated
files are excluded. `lll.zip` is a pre-existing user file. `LIBRA.pdf` is already
tracked in the parent and is unchanged. P7's instruction file and new checkpoint
run evidence remain deliberately outside the P5/P6 commit. Untracked raw evidence
is intentional; see [retention policy](../../results/libra/RAW_EVIDENCE.md).

## Fresh checkpoint validation

All commands use `GOCACHE=/tmp/libra-phase0-go-cache GOTOOLCHAIN=local` and the
unchanged Go1.22.2/local Akita configuration. Exact argv, cwd, exit status and
host durations are in `results/libra/p07/checkpoint/commands.json`.

| Check | Result |
| --- | --- |
| Akita: `go test -mod=readonly -count=1 ./...` | PASS |
| MGPUSim: `go test -mod=readonly -count=1 ./...` | PASS |
| P2/P2R integrated migration, original stale-translation/rollback reproducers; P3 tracing; Figure8; maintenance duplicate trigger; P5 connections; P6 scenarios | PASS (focused-all-phases.log) |
| Akita focused R1/R2 tests | PASS (mmu-tlb.log) |
| Original FIR 2 GPUs, length1024, page-bits12 | PASS; workload12559 ns, verify872 ns, final13431 ns |
| Original FIR 4 GPUs, same input | PASS; workload15460 ns, verify871 ns, final16331 ns |

Staging is selective and reviewed with `git diff --cached --stat` and
`git diff --cached --check`. The resulting commit is the sole authorized checkpoint.
The source/docs/script whitespace check passed; the full raw check reported only
preserved CSV CRLF endings and intentional Markdown hard breaks in the user's
Phase 6 instructions. Those historical bytes were not normalized.
The full test logs remain at the stable local checkpoint path. Phase 7 source
implementation begins only after the commit succeeds. No Phase 7 commit is authorized.
