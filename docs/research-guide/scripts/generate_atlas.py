#!/usr/bin/env python3
"""Regenerate linked source inventories using source_symbols.go's parsed output.

From the workspace root:
  GO111MODULE=off go build -o /tmp/guide-symbols docs/research-guide/scripts/source_symbols.go
  python3 docs/research-guide/scripts/generate_atlas.py /tmp/guide-symbols

Only the two atlas files are overwritten. Interpretive package notes are maintained
here; symbols and source comments are extracted, not invented from filenames.
"""
import json
import re
import subprocess
import sys
from collections import defaultdict
from pathlib import Path
from urllib.parse import quote

HERE = Path(__file__).resolve().parent.parent
ROOT = HERE.parent.parent

NOTES = {
    "mgpusim": {
        "driver": "Simulated host/device runtime: contexts, command queues, API submission, copies, launches, device registration, and migration orchestration. Modify host policy and command flow here.",
        "driver/internal": "Physical/virtual memory allocation, device state, buddy allocator, and remapping. Modify page placement/allocation here, with page-table and data-movement consistency.",
        "timing/cp": "GPU command processor plus DMA engine. Routes launch/copy/control operations and coordinates CU/cache/TLB/translator/RDMA/PMC flush and restart.",
        "timing/cp/internal/dispatching": "Work-group dispatch algorithms and lifecycle. Default builder selects partition; alternatives include round-robin and greedy. This schedules work within a GPU.",
        "timing/cp/internal/resource": "CU resource availability, register/LDS/wavefront reservations, masks, and placement records. Dispatch policy must obey these limits.",
        "timing/cu": "Timing compute unit and called subunits: fetch/issue, decode, scalar/SIMD/branch/LDS/vector memory, coalescing, register staging, response retirement, flush, and tracing.",
        "timing/wavefront": "Timing-side wavefront/work-group/instruction state, distinct from logical kernel geometry and the functional emulator's state.",
        "timing/rdma": "Remote memory proxy with original/forwarded request mappings, local/remote ports, and drain/restart. Modify remote arbitration or preserve metadata across cloning here.",
        "timing/pagemigrationcontroller": "Page data-transfer component and migration messages. Works with driver and CP control; changing page-table entries alone does not move data.",
        "timing/rob": "Memory request reorder buffer and response mapping between CUs and memory/translation. This is not a speculative CPU instruction ROB.",
        "insts": "AMD GCN instruction formats, operand/register descriptions, decode tables, disassembler, and HSA code-object metadata. Inspect for unsupported opcode/ABI changes.",
        "insts/gcn3disassembler": "Standalone disassembler command; useful for inspecting the actual binary submitted to the simulator.",
        "emu": "Functional AMD instruction execution and simpler CU execution. Timing units reuse its ALU semantics; pure emulation is not a detailed performance baseline.",
        "kernels": "Code-object loading, HSA dispatch packet, grid/work-group/wavefront geometry, and grid construction.",
        "protocol": "Driver/CP and CP/CU command/control message contracts, including launch, work-group mapping, flush, shootdown, migration, and restart.",
        "bitops": "Bit manipulation and numeric conversion support for instruction semantics.",
        "samples/runner": "Main machine construction and run/report orchestration. Read runner, flags, timing platform, per-GPU builder, and shader-array builder first.",
        "benchmarks": "Benchmark interface expected by the sample runner: execution, verification, GPU selection, and unified allocation selection.",
        "benchmarks/compfetch": "Twelve lossless OpenCL codec pairs: common chunk ABI, embedded gfx803 kernels, byte-exact round-trip harness, and opt-in functional/timing/interop tests. No adaptive policy or prefetch scheduler.",
        "samples/compfetch": "Standalone codec correctness and timing sample with deterministic patterns, chunk/GPU selection, and optional encoded-byte dumps. Builds functional or R9 Nano timing platforms explicitly.",
        "benchmarks/mccl": "GPU-kernel-based collective helpers (communicators, broadcast, ring all-reduce average). Host queue drains define synchronization and overlap.",
        "benchmarks/matrix/csr": "CSR sparse-matrix data structures/generation consumed by matrix/graph workloads.",
        "server": "HTTP service facade for device, memory, and kernel operations; this is a host/control interface, not a GPU pipeline stage.",
        "accelsim_tracing": "Separate NVIDIA/Accel-Sim trace-oriented entry point. It is not selected by the normal AMD sample runner; inspect and validate independently before NVIDIA research.",
        "accelsim_tracing/trace": "Trace input structures, kernels, warps, blocks, memory-copy records, conversion, and execution grouping.",
        "accelsim_tracing/alu": "Functional execution helpers for the separate trace path.",
        "accelsim_tracing/benchmark": "Benchmark submission wrapper for the separate trace path.",
        "accelsim_tracing/gpu": "Trace-path GPU construction/assembly.",
        "accelsim_tracing/gpc": "Trace-path GPU processing cluster assembly.",
        "accelsim_tracing/sm": "Trace-path streaming multiprocessor assembly.",
        "accelsim_tracing/smunit": "Trace-path dispatch, register files, execution/memory/branch units, and SM-unit behavior.",
        "accelsim_tracing/nvidia": "NVIDIA instruction/register/type definitions for the separate trace-oriented path.",
        "tests/acceptance": "End-to-end workload acceptance program and case selection; broader than an individual component unit test.",
    },
    "akita": {'analysis': 'Sampled component/port/buffer analysis and performance recording.',
 'daisen': 'Matching v3 post-simulation trace visualization server, trace queries and component information.',
 'daisen/static': 'Visualization frontend/embedded assets; inspect source under static/src for frontend '
                  'changes.',
 'mem/acceptancetests': 'Memory acceptance agents and setup support, not a default hardware component.',
 'mem/cache': 'Shared cache directory, block metadata, MSHRs, victim selection, and control contracts. A tag '
              'directory is not automatically an inter-GPU coherence directory.',
 'mem/cache/writearound': 'Baseline vector L1 policy: staged admission, directory/miss merge, coalescing, '
                          'banks, fills, response and control. Read allocation/partial-write behavior before '
                          'modifying.',
 'mem/cache/writeback': 'Baseline L2: top parser, directory, bank, MSHR replay, fetch/dirty eviction/write '
                        'buffer, and flush state machine.',
 'mem/cache/writeevict': 'Available write-evict cache policy. It is not selected by the default R9 Nano '
                         'timing assembly.',
 'mem/cache/writethrough': 'Baseline scalar/instruction L1 policy, with staged directory/bank/fill/response '
                           'and control behavior.',
 'mem/dram': 'Command-level DRAM/HBM controller and builder, transaction admission/splitting, channel/queue '
             'advancement, issue and response.',
 'mem/dram/internal/addressmapping': 'Controller address mapping into channel/rank/bank/row/column location.',
 'mem/dram/internal/cmdq': 'DRAM command queue/eligibility interface and implementation.',
 'mem/dram/internal/org': 'DRAM channel/bank state and timing constraints; changes here affect command '
                          'legality and modeled service.',
 'mem/dram/internal/signal': 'Internal transaction, subtransaction and command structures linking DRAM '
                             'pipeline stages.',
 'mem/dram/internal/trans': 'Subtransaction splitting and queueing, FCFS ordering, close-page command '
                            'creation, and policy interfaces.',
 'mem/idealmemcontroller': 'Simpler fixed-latency storage service used by emulation and isolated tests, '
                           'rather than stock timing HBM.',
 'mem/mem': 'Backing byte storage, read/write/control message builders, physical-address converters and '
            'low-module finders. Direct storage operations bypass timed component paths.',
 'mem/trace': 'Memory request trace observation; file handling here is host tooling, not simulated '
              'compression.',
 'mem/vm': 'Page table, PID/page state, translation/migration messages and translation tracing.',
 'mem/vm/addresstranslator': 'Converts upper virtual accesses via a translation provider into physical '
                             'requests, retains correlation, and handles control.',
 'mem/vm/mmu': 'Page-table query/walk latency, translation concurrency and migration decisions/requests to '
               'the driver.',
 'mem/vm/tlb': 'Translation cache, MSHR merging, replacement/hit/miss, responses and flush/restart.',
 'mem/vm/tlb/internal': 'TLB set/replacement structures used by the selected translation cache.',
 'monitoring': 'Live HTTP monitor, state/buffer inspection, engine control, progress and profiling.',
 'monitoring/web': 'Embedded live-monitor frontend assets and tests; not hardware timing logic.',
 'noc/acceptance': 'System-level traffic test scaffolding; presence does not imply default platform '
                   'activation.',
 'noc/messaging': 'Network flits, channels, transfer events, request buffers and traffic counts.',
 'noc/networking/arbitration': 'Network resource/output arbitration among competing traffic.',
 'noc/networking/mesh': 'Mesh topology construction.',
 'noc/networking/networkconnector': 'Topology wiring, endpoint/switch/link construction, flit-size settings, '
                                    'and route establishment.',
 'noc/networking/noctracing': 'Network information and trace support for topology visualization.',
 'noc/networking/nvlink': 'Alternate NVLink/PCIe-style fabric connector; not selected by the default '
                          'platform.',
 'noc/networking/pcie': 'Stock PCIe-style wrapper/topology settings. Verify bandwidth propagation into the '
                        'generic connector before a sweep.',
 'noc/networking/routing': 'Route tables and lookup support.',
 'noc/networking/switching': 'Endpoint message packetization/reassembly, switch routing/forwarding, and '
                             'timed/buffered network service.',
 'noc/standalone': 'Standalone traffic agents/injectors for network modeling and calibration.',
 'pipelining': 'Bounded staged pipeline model used by timing CU/cache units. Depth, width, and service '
               'advancement determine modeled latency and throughput.',
 'sim': 'Core v3 simulation contracts: floating-point seconds, events/handlers, engines, ticks, '
        'ports/messages, direct connections, buffering, naming, hooks, and IDs. This is the infrastructure '
        'actually linked into MGPUSim.',
 'tracing': 'Task/request lifecycle hooks, step/count/busy/latency tracers and SQLite/MySQL/CSV backends. '
            'Filters define measured populations.'},
}

FILE_NOTES = {
    "mgpusim/samples/runner/timingplatform.go": "Builds the entire timing system, shared MMU/storage, device ranges, RDMA/PMC lookup tables, and PCIe switch-pair topology.",
    "mgpusim/samples/runner/r9nanobuilder.go": "Builds/wires each R9 Nano-style timing GPU, including shader arrays, L2 slices, HBM controllers, CP/DMA/RDMA/PMC, and L2 TLB.",
    "mgpusim/samples/runner/shaderarray.go": "Builds per-CU vector hierarchies and shared scalar/instruction hierarchies; establishes the different instruction-cache/translator order.",
    "mgpusim/samples/runner/runner.go": "Selects platform/mode/devices, runs workload goroutines through the driver, attaches metrics, and terminates/reports.",
    "mgpusim/samples/runner/flag.go": "Declares current CLI options and applies them to Runner. Check actual spelling/defaults here.",
    "mgpusim/samples/runner/report.go": "Attaches task-filtered tracers and computes output metrics; inspect filter populations and ROI before interpreting names.",
    "mgpusim/samples/runner/metrics.go": "Collects named component/measurement values and writes indexed CSV rows.",
    "mgpusim/driver/driver.go": "Processes queues/responses, tracks launch completion, splits unified launches, and orchestrates migration/drain/shootdown/restart state.",
    "mgpusim/driver/api.go": "Public simulated runtime API for contexts, selection, allocations, copies, command queues, and device queries/registration.",
    "mgpusim/driver/distributor.go": "Remaps page-aligned virtual allocations into contiguous physical page chunks across selected GPUs; remainder behavior matters.",
    "mgpusim/driver/kernel.go": "Serializes/prepares code, arguments, and dispatch packets; enqueues ordinary or unified kernel commands.",
    "mgpusim/driver/memorycopyglobalstorage.go": "Magic-copy middleware bypassing modeled memory-copy traffic through direct shared backing storage operations.",
    "mgpusim/timing/cu/defaultcoalescer.go": "Converts active-lane memory accesses into cache-line read/write transactions, including per-byte dirty masks.",
    "mgpusim/timing/cu/cubuilder.go": "Constructs CU subunits, register files, wavefront pools, and vector-memory pipelines; some nondefault settings require auditing hard-coded counts.",
    "mgpusim/timing/cu/computeunit.go": "CU tick order, input/output processing, inflight response matching, work completion, flush/shadow/restart behavior.",
    "mgpusim/timing/cu/scheduler.go": "Instruction fetch/issue and readiness transitions coordinating CU execution subunits.",
    "mgpusim/timing/cu/vectormemoryunit.go": "Issues vector memory instructions through coalescing/pipelines and tracks ownership needed for completion.",
    "mgpusim/timing/cu/scratchpadpreparer.go": "Stages operands from architectural registers into ALU scratchpads and commits results; this scratchpad is distinct from LDS.",
    "mgpusim/timing/rdma/comp.go": "Proxies local-to-remote and remote-to-local accesses with cloned requests/responses and correlation tables; handles drain/restart.",
    "mgpusim/timing/cp/commandprocessor.go": "Routes launches/copies and coordinates local GPU control state for flush, shootdown, migration, and restart.",
    "mgpusim/timing/pagemigrationcontroller/pmc.go": "Transfers page bytes via remote PMC and local-memory ports and acknowledges migration completion.",
}


def brief(value, limit=210):
    value = re.sub(r"\s+", " ", value or "").strip()
    value = value.replace("`", "'").replace("[", "\\[").replace("]", "\\]")
    if len(value) > limit:
        value = value[:limit].rsplit(" ", 1)[0] + "…"
    return value


def package_note(tree, directory, files):
    if directory in NOTES[tree]:
        return NOTES[tree][directory]
    if tree == "mgpusim" and directory.startswith("samples/"):
        return "Executable host entry point: select/configure a workload and hand it to the simulator runner. It assembles/submits work, rather than defining a new GPU execution unit."
    if directory.startswith("benchmarks/dnn/dataset/"):
        return "DNN input dataset loading/parsing. These host data utilities determine workload inputs rather than timing hardware service."
    if directory.startswith("benchmarks/dnn/"):
        return "DNN workload layer/tensor/training support. Follow declarations below to distinguish host reference implementations from GPU-kernel submission and memory allocation."
    if directory.startswith("benchmarks/"):
        return "Workload host wrapper and associated GPU kernel artifacts. Inspect allocation, per-device partitioning, submission, synchronization, and verification before a multi-GPU study."
    if directory.startswith("tests/") or "acceptancetests" in directory or directory.startswith("noc/acceptance/"):
        return "Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage."
    if directory.startswith("examples/"):
        return "Small learning executable illustrating framework behavior. Read its main/setup before copying version-sensitive APIs."
    package_docs = [f["doc"] for f in files if f.get("doc")]
    return brief(package_docs[0], 350) if package_docs else "Supporting package; the source-derived declarations below identify its entry points."


def describe(tree, f):
    key = tree + "/" + f["path"]
    if key in FILE_NOTES:
        return FILE_NOTES[key]
    if f["generated"]:
        return "Generated source. Modify the originating generator/artifact rather than treating this as a hand-authored model."
    if f["path"].endswith("_test.go"):
        return "Component/unit test or mock fixture."
    if f["doc"]:
        return brief(f["doc"])
    for s in (f.get("types") or []) + (f.get("funcs") or []):
        if s["doc"] and not s["name"].startswith("With"):
            return "Source comment: " + brief(s["doc"])
    stem = Path(f["path"]).stem
    if f["package"] == "main":
        return "Executable entry point/setup; inspect main and its called builders/workload."
    if stem == "doc":
        return "Package documentation."
    if stem == "builder":
        return "Construction/defaults and configuration wiring for this package."
    symbols = [s["name"] for s in (f.get("types") or []) + (f.get("funcs") or [])]
    return ("Defines " + ", ".join(symbols[:4]) + ".") if symbols else "Package constants/variables, registrations, or embedded assets; inspect linked source."


def selected_symbols(f):
    types = (f.get("types") or [])[:5]
    funcs = f.get("funcs") or []
    preferred = [s for s in funcs if not s["name"].startswith(("With", "with"))]
    funcs = (preferred or funcs)[:6]
    result = []
    for kind, symbols in [("types", types), ("entry points", funcs)]:
        if symbols:
            result.append(kind + ": " + ", ".join("`" + s["name"] + "`" for s in symbols))
    total = len(f.get("types") or []) + len(f.get("funcs") or [])
    shown = len(types) + len(funcs)
    if total > shown:
        result.append(f"{total - shown} additional declarations in source")
    return "; ".join(result)


def generate(tree, output, extractor):
    files = json.loads(subprocess.check_output([extractor, str(ROOT / tree)], text=True))
    groups = defaultdict(list)
    for f in files:
        groups[str(Path(f["path"]).parent)].append(f)
    prod = sum(not f["path"].endswith("_test.go") for f in files)
    lines = [f"# {'10. MGPUSim v3' if tree == 'mgpusim' else '11. Local Akita v3'} source atlas", "",
             "[Guide index](README.md)", "",
             f"Inventory: **{len(files)} Go files**, **{prod} non-test Go files**, **{len(files)-prod} test/mock Go files**, in **{len(groups)} source directories**.", "",
             "Package explanations are curated. Per-file declarations and source comments are extracted with the Go parser; short comment excerpts describe author intent and are not independent validation. Every non-test Go file has an entry. Test/mock files are listed separately by package. Symbols shown are selected entry points, not an exhaustive API signature reference.", "",
             "This atlas includes alternate executables, examples, tooling, and acceptance programs. Presence in the tree does not imply use in the default GPU/platform. Non-Go kernel binaries, datasets, frontends, docs, and build configuration are covered in the support-artifact notes at the end.", "",
             "Regenerate from the workspace root using the commands documented in [scripts/generate_atlas.py](scripts/generate_atlas.py).", "", "## Source directories", ""]
    for directory in sorted(groups):
        anchor = re.sub(r"[^a-z0-9-]", "", directory.lower().replace("/", "").replace("_", ""))
        # Explicit IDs avoid renderer-dependent automatic heading rules.
        anchor = "pkg-" + re.sub(r"[^a-z0-9]+", "-", directory.lower()).strip("-")
        lines.append(f"- [{directory}](#{anchor})")
    for directory in sorted(groups):
        fs = sorted(groups[directory], key=lambda f: f["path"])
        anchor = "pkg-" + re.sub(r"[^a-z0-9]+", "-", directory.lower()).strip("-")
        link = "../../" + quote(tree + ("/" + directory if directory != "." else ""))
        lines.extend(["", f'<a id="{anchor}"></a>', "", f"## `{directory}`", "", package_note(tree, directory, fs), "", f"[Open source directory]({link})", ""])
        for f in fs:
            if f["path"].endswith("_test.go"):
                continue
            link = "../../" + quote(tree + "/" + f["path"])
            lines.append(f"- [{Path(f['path']).name}]({link}) — {describe(tree, f)}")
            symbols = selected_symbols(f)
            if symbols and not f["generated"]:
                lines.append("  " + symbols + ".")
        tests = [f for f in fs if f["path"].endswith("_test.go")]
        if tests:
            lines.extend(["", "Tests and fixtures: " + "; ".join(f"[{Path(f['path']).name}](../../{quote(tree + '/' + f['path'])})" for f in tests) + "."])
    lines.extend(["", "## Support artifacts beyond Go", ""])
    if tree == "mgpusim":
        lines.extend([
            "- `.cl`, `.asm`, `.hsaco`, and embedded/bindata artifacts under benchmarks/driver: GPU program sources, assembly, compiled code objects, and packaging. Changing a `.cl` file alone does not change an already embedded `.hsaco`; rebuild with a compatible compiler and record its hash.",
            "- [go.mod](../../mgpusim/go.mod) and [go.sum](../../mgpusim/go.sum): selected dependencies and checksums; replacement directives/workspaces determine which source is compiled.",
            "- [doc](../../mgpusim/doc): older tutorials, configuration and multi-GPU placement explanations; several signatures and packaging recipes are historical.",
            "- [docs](../../mgpusim/docs): research notes, including compression/prefetch guidance updated for this local v3 baseline.",
            "- [server/api.md](../../mgpusim/server/api.md): host HTTP service contract.",
            "- [benchmarks/dnn/dataset](../../mgpusim/benchmarks/dnn/dataset): data readers and dataset assets/documentation; ensure inputs and seeds are reproducible.",
            "- [.github](../../mgpusim/.github): CI workflows and contribution/issue automation; these define upstream checks rather than hardware timing.",
            "- [.vscode](../../mgpusim/.vscode): editor launch/configuration support.",
        ])
    else:
        lines.extend([
            "- [go.mod](../../akita/go.mod) and [go.sum](../../akita/go.sum): dependencies/toolchain and checksums. This v3.0.0-alpha.31 checkout declares Go 1.20.",
            "- [doc](../../akita/doc): event/component/connection/hook/testing tutorials; older import spellings must be checked against the v3 module.",
            "- [daisen/README.md](../../akita/daisen/README.md) and [daisen/static](../../akita/daisen/static): matching visualizer usage and frontend assets.",
            "- [monitoring/api.md](../../akita/monitoring/api.md) and [monitoring/web](../../akita/monitoring/web): live-monitor APIs and frontend.",
            "- [mem/cache/writeback/readme.md](../../akita/mem/cache/writeback/readme.md): staged L2 transaction lifecycle and flush behavior.",
            "- [analysis/README.md](../../akita/analysis/README.md): optional sampled performance analysis.",
            "- [.github](../../akita/.github): CI/build/test workflows. [.vscode](../../akita/.vscode): editor configuration.",
        ])
    (HERE / output).write_text("\n".join(lines) + "\n")
    print(f"{output}: {len(files)} Go files ({prod} non-test), {len(groups)} directories")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: generate_atlas.py /path/to/guide-symbols")
    generate("mgpusim", "10-mgpusim-source-atlas.md", sys.argv[1])
    generate("akita", "11-akita-source-atlas.md", sys.argv[1])
