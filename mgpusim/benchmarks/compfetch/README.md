# CompFetch software codec kernels

OpenCL compression and decompression kernels for MGPUSim v3, with an explicit
chunk interface and a correctness/microbenchmark harness. This package does not
implement adaptive selection, profiling, prefetching, or migration scheduling.

Build with `bash build.sh --docker` (installed `rocm/dev-ubuntu-20.04:3.8` image),
or `CLANG_OCL=/path/to/clang-ocl bash build.sh`. The committed `kernels.hsaco`
targets gfx803 with code object v2. No GPU or compiler is needed to run it in
MGPUSim. From the `mgpusim` module root:

```bash
go run ./samples/compfetch -codec all -mode emu -chunk-size 256
go run ./samples/compfetch -codec rle -mode timing -pattern runs
COMPFETCH_GPU_TEST=1 go test ./benchmarks/compfetch -count=1
python3 benchmarks/compfetch/tests/test_native.py
```

`Kernel` and `Args` expose the device API for subsequent runtime integration.
`RoundTrip` launches a compressor and decoder and checks the output byte for
byte. Native tests compile the same OpenCL algorithm source as C for rapid
boundary testing; simulator tests execute the real embedded machine code.
