package main

import (
	"testing"

	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestKernelROIFIR(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithLog2PageSize(12).Build()
	r := attachKernelROI(p)
	b := fir.NewBenchmark(p.Driver)
	b.Length = 1024
	b.SelectGPU([]int{1, 2})
	p.Driver.Run()
	b.Run()
	work := float64(p.Engine.CurrentTime()) * 1e9
	b.Verify()
	p.Driver.Terminate()
	p.Engine.Finished()
	if e := p.Engine.Run(); e != nil {
		t.Fatal(e)
	}
	if e := r.finish(); e != nil {
		t.Fatal(e)
	}
	if len(r.entries) != 2 {
		t.Fatal("expected one actual launch/completion per GPU", r.entries)
	}
	seen := map[int]bool{}
	for _, v := range r.entries {
		if v.RequestID == "" || v.PID == 0 || v.AdmissionNS <= 0 || *v.KernelCompleteNS <= v.AdmissionNS || *v.DriverCompleteNS < *v.KernelCompleteNS || *v.DriverCompleteNS > work {
			t.Fatal(v)
		}
		seen[v.GPU] = true
	}
	if !seen[1] || !seen[2] {
		t.Fatal("GPU attribution", seen)
	}
	// An unrelated response must be rejected without inventing a boundary.
	r.complete("not-an-outstanding-launch", 1, false)
	if r.finish() == nil || len(r.entries) != 2 {
		t.Fatal("accepted uncorrelated completion")
	}
}
