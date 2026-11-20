package main

import (
	"flag"
	"os"
	"testing"
)

// Explicit genuine ISA regression; ordinary suites do not silently run a full
// benchmark. All twelve kernels, independent CPU outputs, logical completion,
// native outcomes and bounded capture integrity use the production assertions.
func TestP10KBankSelectiveISA(t *testing.T) {
	dir := os.Getenv("LIBRA_P10K_BANK")
	if dir == "" {
		t.Skip("explicit four-GPU original FIR bank integration")
	}
	wd, _ := os.Getwd()
	if e := os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(wd)
	args, flags := os.Args, flag.CommandLine
	defer func() { os.Args, flag.CommandLine = args, flags }()
	flag.CommandLine = flag.NewFlagSet("libra", flag.ContinueOnError)
	os.Args = []string{"libra", "-num-gpus", "4", "-fir-bank", "2", "-length", "16384", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-page-selective", "-restart-overlap", "-capture=true", "-causal-audit", "-memory-profile", "-out", dir}
	main()
}
