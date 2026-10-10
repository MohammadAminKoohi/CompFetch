# Reading every CompFetch change

Read the implementation in the order below: **contract → host launch → one simple
codec → other codecs → compiled code → validation → instruction semantics → timing
behavior → documentation and editor settings**. This follows dependencies and
keeps the simulator's infrastructure from obscuring the algorithms.

The main checklist covers every repository file added or modified by the seven
codec commits, from baseline `b3687632` through `3817f52c`, plus the subsequent
editor settings. The baseline already contains the Akita/MGPUSim source and the
original research guide; copying upstream source into that baseline is not a new
compression implementation. Foundation reading below is supplied as context.

The changed simulator files are existing, sometimes large files. First read their
diffs and the containing functions, then surrounding code as needed. The new codec
files are small enough to read in full. Run Git commands from the workspace root:

```bash
git diff --name-status b3687632 3817f52c
git diff b3687632 3817f52c -- mgpusim/timing/cu/scheduler.go
git show 207dd66a -- mgpusim/timing/cu/scheduler.go
```

The explicit endpoint preserves this checklist even when later work is committed.
There are nested upstream Git directories inside the source trees; use the root
project repository when reviewing these commits.

## Before the checklist: concepts you need

If the launch/execution terminology is unfamiliar, read these existing chapters:

- [Simulation foundations](02-simulation-foundations.md): simulated seconds,
  events, ticks, ports, and backpressure.
- [Workload execution](03-workload-execution.md): host program, kernel arguments,
  work-groups, wavefronts, instructions, and completion.
- [GPU architecture](04-gpu-architecture.md): CU, register files, caches,
  translation, memory controllers, and where timing comes from.
- [Multi-GPU behavior](05-multigpu.md): placement, remote access, and migration.
- [Experiment methodology](08-experiments-and-metrics.md): correctness, measurement
  intervals, baselines, and reproducibility.

Useful vocabulary for the source:

- **Chunk:** an independent input byte sequence, at most 64 KiB here.
- **Work-item:** one logical GPU thread. Here it processes one complete chunk.
- **Wavefront:** up to 64 work-items executing GPU instructions together.
- **Stride:** reserved distance between chunk slots; it can exceed actual length.
- **Global scratch:** device memory holding temporary codec state.
- **ABI:** the host/kernel agreement on argument order, types, and layout.
- **SGPR/VGPR:** scalar registers shared by a wavefront / vector registers with
  per-lane values. **EXEC** selects active vector lanes; **SCC** is a scalar
  condition bit. Some lane-transfer instructions intentionally ignore EXEC.
- **Emulation:** instruction-level functional execution. **Timing:** instruction
  execution plus modeled dispatch, pipelines, caches, memory, and communication.

For every codec, write down: input interpretation, transform, stream fields,
scratch state, decoder inverse, malformed-input checks, tail handling, and source
of parallelism. The implementation's profile matters as much as its algorithm name.

## Pass 1 — Contract and a complete round trip

1. [CompFetch README](../../mgpusim/benchmarks/compfetch/README.md).
   Read the scope, work-item mapping, device interface, and allocation rules.
   Establish that these are software kernels and the current sample is a
   sequential round trip on one selected device. Identify what would be required
   to turn that sample into your future background multi-GPU pipeline.

2. [FORMATS.md](../../mgpusim/benchmarks/compfetch/FORMATS.md).
   Read shared conventions, RAW, and RLE now; return to the relevant section
   before each later codec. Understand little-endian words, LSB-first bit packing,
   original-size metadata, and which formats are custom profiles versus externally
   compatible raw streams. GDeflate uses fixed-Huffman encoding in this profile.

3. [VALIDATION.md](../../mgpusim/benchmarks/compfetch/VALIDATION.md).
   Read the implementation scope and simulator-change list; skim the test results.
   Keep the measurement limits in view: kernel launch intervals are not application
   speedups, and running on GPU 2 does not by itself test inter-GPU migration.

4. [Sample main.go](../../mgpusim/samples/compfetch/main.go).
   Follow flags → platform construction → context/device selection → deterministic
   input generation → codec loop → reporting/dump. Locate the call to `RoundTrip`.
   Notice where `emu` and `timing` choose different platform builders, and why
   functional runs do not report their synthetic time as codec performance.

5. [codec.go](../../mgpusim/benchmarks/compfetch/codec.go).
   Read constants and `Names`, then `Args`, `Kernel`, `Result`, and `RoundTrip`.
   Trace one chunk through padding, buffer allocation, upload, compression launch,
   decoder argument reassignment, decompression launch, download, and byte equality.
   Mark the three time samples. Distinguish actual encoded length from the output
   slot's capacity; only the encoded prefix would belong in a future transfer.
   `Kernel` and `Args` are the reusable runtime interface; `RoundTrip` is a harness.

6. [codecs.cl](../../mgpusim/benchmarks/compfetch/kernels/codecs.cl).
   Read all includes and the 24 `CF_KERNEL` invocations. A line such as
   `CF_KERNEL(rle_compress, cf_rle_compress)` creates a GPU entry point that calls
   a codec helper. RAW intentionally uses the same copy helper in both directions.

7. [common.clh](../../mgpusim/benchmarks/compfetch/kernels/common.clh).
   Read constants/types, `CF_CODEC_ARGS`, and `CF_KERNEL` first. Expand the macros
   mentally into a normal kernel function: find its work-item ID, slot addresses,
   argument checks, scratch slot, status, and published output length.
   Then read `cf_byte_store`, `cf_put`/`cf_get`, `cf_load`/`cf_store`, and
   `cf_varput`/`cf_varget`. Finally read width, sign extension, and zigzag helpers.
   Pay attention to bit counts versus byte counts and partial-word bounds.

8. [basic.clh](../../mgpusim/benchmarks/compfetch/kernels/basic.clh), first pass.
   Read only `cf_raw`, `cf_rle_compress`, and `cf_rle_decompress` at first.
   Pair each encoded field with the decoder operation that consumes it. See how
   successful byte count and error status travel back through the wrapper.

### Trace RLE by hand before continuing

Use `AAAAABBC`, eight bytes. `cf_rle_compress` emits original length 8 as four
little-endian bytes, then `(5,'A')`, `(2,'B')`, `(1,'C')`. The result is:

```text
08 00 00 00 05 41 02 42 01 43
```

Follow the decoder until `pos == 8`. This example occupies ten encoded bytes,
which demonstrates that correct compression can expand short input. Explain why
a zero-length run is rejected and why output capacity is checked before copying.
Then return to the wrapper and distinguish its status-array write from the codec's
payload writes.

For a small simulator run, from `mgpusim/`:

```bash
go run ./samples/compfetch -codec rle -mode emu -pattern text -chunk-size 32
```

**Checkpoint:** you should now be able to explain which code executes on the host,
which code becomes GPU instructions, where bytes live, and how correctness is checked.

## Pass 2 — Source-level testing and the remaining algorithms

9. [tests/native.c](../../mgpusim/benchmarks/compfetch/tests/native.c).
   Read how OpenCL types/qualifiers are adapted so the same `.cl`/`.clh` source can
   compile as native C. `get_global_id` is a test stub and `mem_fence` is a host
   no-op. This harness tests algorithms quickly; it does not simulate GPU timing,
   divergence, GPU memory ordering, or launch overhead.

10. [tests/test_native.py](../../mgpusim/benchmarks/compfetch/tests/test_native.py).
    Read `Native.__init__` and `Native.run` before the test methods. Track source
    padding, destination canaries, ctypes arguments, scratch allocation, status,
    and output size. Then read round trips, capacity failures, truncation/corruption,
    and the RLE golden stream. A valid shorter raw LZ4 prefix explains why original
    decoded length must be checked separately.

11. Return to [basic.clh](../../mgpusim/benchmarks/compfetch/kernels/basic.clh),
    second pass. Read Delta + Bitpacking, then Cascaded, compression immediately
    followed by its inverse. Delta carries the previous word across 32-word groups;
    each group selects a bit width. Cascaded first forms word runs, transforms run
    values, then packs values and counts. Follow zero padding and tail truncation.
    For a hand example, use words `[10,10,10,12,12]`: the Cascaded run values are
    `[10,12]`, run lengths `[3,2]`, and transformed value deltas `[20,4]` after zigzag.

12. [patterns.clh](../../mgpusim/benchmarks/compfetch/kernels/patterns.clh).
    Read by algorithm, **not simply top to bottom**:
    FPC → BDI → C-Pack+Z → BPC. Read each encoder beside its decoder and format
    section. FPC illustrates tag/payload selection. BDI compares encoded mode
    sizes and uses an immediate bitmap. C-Pack maintains a small block-local
    dictionary and zero-run extension. BPC combines adjacent deltas, transpose,
    plane XOR, and prefix-coded patterns, so leave it until those ideas are clear.
    Write down the reset boundary: BDI/C-Pack operate on 64-byte groups and BPC
    on 128-byte groups. Check the extra metadata in the actual byte count.

13. [lz.clh](../../mgpusim/benchmarks/compfetch/kernels/lz.clh).
    Read `cf_hash`, LZ4 length/sequence helpers, LZ4 encoder, then decoder.
    Next read Snappy literal helper and both codec functions. Finally read the
    bitshuffle transform and its LZ4 wrappers. Separate match finding from stream
    serialization. Trace an overlapping backward copy and inspect its bounds.
    Locate the read-before-write global memory fence in each hash insertion and
    explain why the same source's native test cannot check its simulated cost.

14. [gdeflate.clh](../../mgpusim/benchmarks/compfetch/kernels/gdeflate.clh).
    This is the most involved file. Read writer/reader structs; `cf_gput` packet
    reservation; fixed symbol, length, and distance helpers; then the compressor.
    Draw the distinction between **32 logical format substreams** and actual GPU
    work-items: this kernel serializes those substreams inside one work-item.
    For decoding, read `cf_gget`/`cf_grefill`, `cf_ghuffman`/`cf_gdecode`, and
    `cf_gcopy`, then the main decompressor. Follow a pending length until its later
    distance turn and trace the end-of-block drain. Read stored/fixed handling
    before the dynamic code-length-tree construction. Pay attention to the
    extended length code, refill order, and empty distance-tree case.

**Checkpoint:** for each of the twelve codecs, explain what reduces its payload
size, what can make it expand, and which scratch/state is reset between chunks.
Do not infer an optimized production codec's speed from this reference mapping.

## Pass 3 — Compilation, machine code, and independent validation

15. [build.sh](../../mgpusim/benchmarks/compfetch/build.sh).
    Read the local/Docker branches and compiler flags. Understand `gfx803`, legacy
    HSA v2, disabled loop unrolling, and disabled SDWA peephole optimization. These
    choices target this simulator's supported ABI/ISA and avoid private spills.
    A newer compiler is not automatically a compatible replacement.

16. [kernels.hsaco](../../mgpusim/benchmarks/compfetch/kernels.hsaco).
    This is a generated binary, not a text file to read in the editor. Inspect it
    with the existing disassembler, from `mgpusim/`:

    ```bash
    go run ./insts/gcn3disassembler ./benchmarks/compfetch/kernels.hsaco \
      > /tmp/compfetch-reading.asm
    ```

    Find `rle_compress`, then compare loads, loops, shifts, stores, and termination
    with the source. Source lines do not map one-to-one to instructions. Use the
    ABI test's SGPR/VGPR/private-size output when studying resource requirements.

17. [codec_test.go](../../mgpusim/benchmarks/compfetch/codec_test.go).
    Read `TestKernelABI`, `TestGPU`, `testExternal`, then `TestTiming`.
    Distinguish symbol/private-scratch checks, simulated round trips, independently
    generated decode inputs, and timing execution on GPU 2. Unequal chunks in one
    launch exercise slot ownership and divergent execution. The timing test's
    positive intervals establish completion/measurement, not a throughput claim.

18. [tests/test_interop.py](../../mgpusim/benchmarks/compfetch/tests/test_interop.py).
    Read the GDeflate ctypes adapter, input matrix, and bidirectional checks.
    Identify the two independent questions: can an external decoder read our
    stream, and can our decoder read an external encoder's stream? Also inspect
    the four-byte-element bitshuffle comparison and the reference encoder's
    small-input handling. External libraries are optional host test dependencies.

19. [tests/generate_fixtures.py](../../mgpusim/benchmarks/compfetch/tests/generate_fixtures.py).
    Read deterministic inputs, source-library encoders, metadata, and the manually
    constructed literal-only dynamic GDeflate page. Its external decoder check
    gives a second implementation's opinion about that exceptional format case.
    Running this script rewrites fixtures, so inspect before regenerating.

20. [testdata/interop.json](../../mgpusim/benchmarks/compfetch/testdata/interop.json).
    Read provenance, then a small case. `input` and `encoded` are base64 byte
    sequences, not explanatory text. Do not try to interpret a large base64 string
    visually; decode it to bytes/hex or follow `testExternal` in Go. Labels identify
    stored, fixed, dynamic, and special-case coverage.

21. [tests/check_dump.py](../../mgpusim/benchmarks/compfetch/tests/check_dump.py).
    Follow filename → original input/actual simulated encoded output → native
    decode → independent standard-codec check. This closes the gap between
    testing C algorithms and checking bytes produced by GPU instruction simulation.

22. [tests/sanitize.c](../../mgpusim/benchmarks/compfetch/tests/sanitize.c).
    Read the function-pointer pairs, boundary loop, patterned inputs, and random
    malformed-decode loop. ASan checks illegal accesses and UBSan checks selected
    undefined behavior in the native build. These tests supplement canaries and
    GPU execution; they do not reproduce the simulator's memory model.

Optional checks from `mgpusim/`, once you understand the distinctions:

```bash
python3 benchmarks/compfetch/tests/test_native.py
COMPFETCH_GPU_TEST=1 COMPFETCH_TIMING_TEST=1 \
  go test ./benchmarks/compfetch -v -count=1 -timeout 3m
```

Follow the dependency setup in `VALIDATION.md` before running independent-library
tests. You do not need to rebuild the binary or install ROCm just to run MGPUSim.

## Pass 4 — Why the generated instructions needed simulator changes

The compiler chooses AMD instruction encodings. The decoder identifies operands;
the scratchpad preparer reads registers; the ALU computes results; the commit
path writes them back. Here **scratchpad** means simulator staging for instruction
operands/results, distinct from the codec's global `workspace` allocation.

Read implementation/test pairs together. In Ginkgo tests, `BeforeEach` establishes
state, `It` states an expected behavior, and `Expect` checks it. Focus first on
new tests in the Git diff, rather than reading every pre-existing ALU test.

23. [insts/decodetable.go](../../mgpusim/insts/decodetable.go).
    Inspect the two lane-transfer entries, opcodes 649/650. Their unused third
    source width became zero. The table describes an encoding; it does not
    implement execution or automatically supply missing opcode behavior.

24. [insts/disassembler.go](../../mgpusim/insts/disassembler.go).
    Inspect `decodeVOP3a`: `v_readlane_b32` needs a scalar destination, despite
    using this vector instruction format. Follow how encoded register bits become
    an operand object. This decoder is also used during simulation.

25. [insts/disassembler_test.go](../../mgpusim/insts/disassembler_test.go).
    Read the new lane-read test: encoded bytes must produce SGPR 78 and no third
    operand. This is a decoder check, not yet a check of instruction execution.

26. [emu/scratchpadpreparer.go](../../mgpusim/emu/scratchpadpreparer.go).
    Read `prepareVOP3a` for context, then changed `commitVOP3a` cases 649/650.
    Ordinary vector results follow EXEC; explicit lane transfers commit to the
    selected register/lane even with EXEC zero. Trace source and destination
    layouts rather than treating all scratchpad offsets as arbitrary constants.

27. [emu/scratchpadpreparer_test.go](../../mgpusim/emu/scratchpadpreparer_test.go).
    Read the new decode → prepare → ALU → commit test with EXEC zero. It verifies
    the selected lane changes and another lane remains intact, then reads back
    into a scalar register. This combines several pieces of the instruction path.

28. [emu/alusop2.go](../../mgpusim/emu/alusop2.go).
    Inspect opcode 14 (`s_or_b32`) and 21 (`s_orn2_b64`). Track result width and SCC.

29. [emu/alusop2_test.go](../../mgpusim/emu/alusop2_test.go).
    Read the added tests for truncating a 32-bit result and updating SCC on both
    zero/nonzero results; then inverted-operand OR.

30. [emu/alusopk.go](../../mgpusim/emu/alusopk.go).
    Inspect signed equality, unsigned greater/less comparisons, and signed
    immediate addition. Follow immediate sign/zero extension and overflow status.

31. [emu/alusopk_test.go](../../mgpusim/emu/alusopk_test.go).
    Follow negative immediates, signed overflow, full-register equality, and
    unsigned boundary comparisons. Check expected flags as well as values.

32. [emu/alusopc.go](../../mgpusim/emu/alusopc.go).
    Inspect unsigned greater-or-equal. Compare its operand interpretation with
    neighboring signed comparisons; the Go casts are part of ISA semantics.

33. [emu/alusopc_test.go](../../mgpusim/emu/alusopc_test.go).
    Read the equal/high-bit-set and less-than cases in the added test.

34. [emu/aluvop1.go](../../mgpusim/emu/aluvop1.go).
    Inspect `v_ffbh_u32`: leading-zero count for nonzero data and the ISA sentinel
    for zero. Observe the active-lane mask.

35. [emu/aluvop1_test.go](../../mgpusim/emu/aluvop1_test.go).
    Follow zero, one, most-significant-bit, and untouched inactive-lane checks.

36. [emu/aluvop2.go](../../mgpusim/emu/aluvop2.go).
    Inspect 16-bit reverse left shift. Understand that reverse refers to operand
    order, while both shift count and result width must be masked.

37. [emu/aluvop2_test.go](../../mgpusim/emu/aluvop2_test.go).
    Read the count-above-15 case, overflow truncation, and inactive-lane assertion.

38. [emu/aluvopc.go](../../mgpusim/emu/aluvopc.go).
    Inspect unsigned 16-bit equality/inequality. Comparisons generate a lane mask
    in VCC; they do not write one ordinary Boolean register per lane.

39. [emu/aluvopc_test.go](../../mgpusim/emu/aluvopc_test.go).
    Read tests comparing low halfwords, including ignored upper bits and masks.

40. [emu/aluvop3a.go](../../mgpusim/emu/aluvop3a.go).
    Read added dispatch cases, then bitfield/shift helpers. Group changes into:
    64-bit comparisons; e64 32-bit shift; signed/unsigned extraction; bit alignment;
    explicit lane transfers; 64-bit logical right shift; and existing shift-count
    fixes. Distinguish sign extension from zero extension and masks of 15, 31, 63.
    Lane-transfer instructions help execute the compiler's SGPR spills into VGPR
    lanes; they are not a new compression unit.

41. [emu/aluvop3a_test.go](../../mgpusim/emu/aluvop3a_test.go).
    Read the added masked-lane, field-boundary, bit-alignment, comparison, and
    64-bit shift checks. Pair each expected result with the specific opcode.

42. [emu/alu_flat.go](../../mgpusim/emu/alu_flat.go).
    Inspect three-dword loads and byte stores. Trace virtual-address/storage
    access, active lanes, and the low-byte selection. Functional memory operations
    must agree with the separate timing request/response path.

43. [emu/alu_flat_test.go](../../mgpusim/emu/alu_flat_test.go).
    Read the byte store near a cache-line boundary and three-dword load tests.
    Check neighboring bytes and the fourth register are preserved.

**Checkpoint:** explain why correct C code can fail in simulation when an opcode,
operand type, width, or commit rule is missing. These changes support ordinary
instructions chosen by the compiler; they do not add dedicated codec hardware.

## Pass 5 — Timing execution and memory correctness

44. [timing/cu/scratchpadpreparer.go](../../mgpusim/timing/cu/scratchpadpreparer.go).
    Compare changed `commitVOP3a` with its functional counterpart. This version
    accesses timing register files with allocated wave offsets and SIMD IDs.

45. [timing/cu/scratchpadpreparer_test.go](../../mgpusim/timing/cu/scratchpadpreparer_test.go).
    Read EXEC-independent lane commits into vector and scalar register files.

46. [timing/cu/defaultcoalescer.go](../../mgpusim/timing/cu/defaultcoalescer.go).
    Read `generateWriteReqs` and its request-merging helpers. A byte store must
    submit one byte from the register, rather than dirtying four bytes. Understand
    the dirty mask as part of the memory protocol, not merely a debugging marker.

47. [timing/cu/defaultcoalescer_test.go](../../mgpusim/timing/cu/defaultcoalescer_test.go).
    Read the added addresses-63/64 test. One byte at each address must create two
    line requests with exactly one dirty position each.

48. [timing/cu/computeunit.go](../../mgpusim/timing/cu/computeunit.go).
    Inspect `handleVectorDataLoadReturn`. A returned cache-line response is sliced
    or reconstructed into lane registers; the halfword fix uses both bytes.
    Read surrounding response matching and outstanding-access retirement to see
    how a correct memory value becomes instruction completion.

49. [timing/cu/computeunit_test.go](../../mgpusim/timing/cu/computeunit_test.go).
    Read the added unsigned-halfword test with high bits set and extra neighboring
    bytes. It catches a truncation that byte-oriented checks alone can miss.

50. [timing/cu/scheduler.go](../../mgpusim/timing/cu/scheduler.go).
    Inspect `nopCyclesLeft`, `EvaluateInternalInst`, and `Flush`. The compiler can
    insert `s_nop` for hazard spacing; the scheduler must wait its encoded delay,
    complete the instruction, and advance PC. Distinguish this internal instruction
    handling from GPU work-group dispatch or application scheduling policy.

51. [timing/cu/scheduler_test.go](../../mgpusim/timing/cu/scheduler_test.go).
    Trace the added immediate-2 NOP through three evaluations. PC stays fixed
    while waiting, then advances four bytes and the wavefront becomes ready.

52. [timing/cu/fetcharbiter.go](../../mgpusim/timing/cu/fetcharbiter.go).
    Inspect the early-continue branch in `Arbitrate`: every read lock must be
    released even when the wavefront cannot fetch. This is simulator bookkeeping,
    not a change to interconnect bandwidth or the codec's algorithm.

53. [timing/cu/fetcharbiter_test.go](../../mgpusim/timing/cu/fetcharbiter_test.go).
    Read the skipped-wavefront test and subsequent `TryLock` assertion.

**Checkpoint:** explain why passing functional tests alone is insufficient. The
timing path has separate memory-request widths, response assembly, retirement,
and scheduler progress. Revisit the hash-insertion fence in `lz.clh` after this pass.

## Pass 6 — Documentation maintenance and editor configuration

54. [Research-guide README](README.md).
    Read the baseline-versus-extension statement and chapter index. It distinguishes
    the upstream release snapshot from the later codec/simulator changes.

55. [07-implementing-research.md](07-implementing-research.md).
    Focus on section 7.8. The added paragraph points your software-kernel project
    to CompFetch; the controller-side compression recipe remains an alternative
    architectural experiment. Do not combine the two cost models accidentally.

56. [compression-prefetch-architecture.md](../../mgpusim/docs/compression-prefetch-architecture.md).
    Read the implemented-software section, then actual memory/remote paths and
    future prefetch choices. This explains where later integration work belongs;
    it does not claim that those proposed policies have been implemented.

57. [Research-guide VERIFICATION.md](VERIFICATION.md).
    Read September baseline observations separately from the October extension
    paragraph. Follow its link to the codec validation record for later results.

58. [scripts/generate_atlas.py](scripts/generate_atlas.py).
    Inspect new package notes for `benchmarks/compfetch` and `samples/compfetch`.
    The script generates source inventories using the existing Go-parser helper;
    it does not generate or validate codec implementations.

59. [10-mgpusim-source-atlas.md](10-mgpusim-source-atlas.md).
    Use the CompFetch package entries and per-file declarations as a lookup tool.
    The updated inventory contains 394 Go files. You need not read every unrelated
    package entry to understand these changes. The Akita atlas needed no content
    change because Akita source was unchanged by the codec work.

60. [CompFetch .gitignore](../../mgpusim/benchmarks/compfetch/.gitignore).
    Read its fixture exception: the inherited MGPUSim ignore rules otherwise hide
    JSON files. The independent `testdata/interop.json` is intended source data.

61. [Workspace settings](../../.vscode/settings.json).
    Read the `files.associations` entry mapping `*.clh` to language ID `opencl`.
    This is an editor association and does not affect compilation or simulation.

62. Antigravity user `settings.json`, at
    `~/Library/Application Support/Antigravity/User/settings.json`.
    The only edit made for this request was the same `.clh` association. Existing
    unrelated user settings were preserved. This file is outside the repository
    and is not part of its commits. If you use VS Code/Cursor for this repository,
    the workspace setting in item 61 provides the association.

63. [This reading guide](15-compfetch-reading-guide.md).
    It was added after the implementation commits to provide the complete ordered
    checklist. Its link was added to the research-guide index.

The root [`.gitignore`](../../.gitignore) belongs to the earlier project baseline.
Its already-present uncommitted `slides/` addition was preserved during codec work;
it was not part of the codec implementation commits. Generated compiler temporaries,
Python caches, and files under `/tmp` are not additional simulator implementation
modules. The codec artifact and checked-in fixture are included above explicitly.

## Follow existing infrastructure only when the call path requires it

These files were not changed by the codec commits, but answer the next layer of
questions once you understand the checklist:

- [driver/kernel.go](../../mgpusim/driver/kernel.go): queued/blocking launches,
  code/argument/dispatch allocation, and driver submission.
- [kernels/loadprogram.go](../../mgpusim/kernels/loadprogram.go): selecting a kernel symbol
  from the embedded executable and building its code-object representation.
- [emu/alu.go](../../mgpusim/emu/alu.go): dispatch from instruction format to
  the ALU family files listed above.
- [timing/cu/simdunit.go](../../mgpusim/timing/cu/simdunit.go): prepare, execute,
  commit, and PC advancement in the timing vector pipeline.
- [samples/runner/timingplatform.go](../../mgpusim/samples/runner/timingplatform.go):
  assembling the multi-GPU timing platform used by the sample.
- [Akita sim](../../akita/sim): engine/ticking/message infrastructure supplying
  simulated time. Use [chapter 6](06-akita-framework.md) to choose relevant files.

The kernel sources generate ordinary GPU work. The existing simulator executes
that work; compression ratios come from actual encoded bytes, and timing comes
from the modeled execution path.

## Review history and decide where your next changes belong

The seven implementation commits are useful review boundaries:

- `72f3bf61`: initial integer/byte instruction support and tests.
- `525560d1`: common API, RAW/RLE/Delta/Cascaded, build, and initial harness.
- `4a3ca0a5`: additional integer instruction support and tests.
- `950ab07f`: pattern codecs and LZ families.
- `207dd66a`: GDeflate-required instructions and timing correctness fixes.
- `872700e8`: GDeflate, final source formatting, bounds, and validation tools.
- `3817f52c`: exact profiles, usage, validation record, and research-guide updates.

Read the current files in dependency order first; use commits afterward to review
what was added versus existing upstream behavior. Do not assume the history's
implementation order is the easiest learning order.

When you are ready to work, choose the layer from the question:

- **Codec algorithm, ratio, or per-chunk parallelism:** `.clh` sources, format
  profile, entry points if needed, rebuild, and relevant validation.
- **Buffers, launches, queues, or timing intervals:** `codec.go` and the sample;
  later runtime work should retain device buffers and explicit completion ownership.
- **Background overlap, codec selection, prefetch slack, and migration:** future
  runtime/policy work using the exposed kernels. The current sample is a starting
  example, not an existing implementation of that policy.
- **Unsupported instruction or incorrect simulator execution:** decode table,
  operand decoding, ALU, register commits, or timing memory path, with regression
  tests at the responsible layer.

You have understood the full change when you can trace one original chunk to
encoded bytes and back, identify where simulated time is charged, explain each
simulator fix, and distinguish those checks from the paper's still-unimplemented
adaptive prefetch/transfer pipeline.
