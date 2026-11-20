package driver_test

import (
	"bytes"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestP8AConcurrentRealCopiesAndDisjointFree(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithLog2PageSize(12).Build()
	d := p.Driver
	c := d.Init()
	data := d.AllocateMemory(c, 4096)
	start := make(chan struct{})
	var wg sync.WaitGroup
	d.Run()
	defer d.Terminate()
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 32; i++ {
			src := bytes.Repeat([]byte{byte(i + 1)}, 128)
			dst := make([]byte, 128)
			d.MemCopyH2D(c, data, src)
			d.MemCopyD2H(c, dst, data)
			if !bytes.Equal(src, dst) {
				t.Error("timed copy bytes corrupted")
				return
			}
		}
	}()
	close(start)
	// Same context metadata, disjoint frames: physical free either succeeds at
	// checked quiescence or explicitly rejects while commands/engine are active.
	var pending []driver.Ptr
	for i := 0; i < 32; i++ {
		ptr := d.AllocateMemory(c, 4096)
		if e := d.FreeMemory(c, ptr); e != nil {
			pending = append(pending, ptr)
		}
	}
	wg.Wait()
	// Queue completion precedes the asynchronous engine's return. A busy
	// rejection is part of FreeMemory's contract, even after the copy APIs
	// return. Wait for host-side quiescence, without adding simulator events or
	// accepting any other error; every allocation still must be freed.
	deadline := time.Now().Add(10 * time.Second)
	free := func(ptr driver.Ptr) {
		for {
			e := d.FreeMemory(c, ptr)
			if e == nil {
				return
			}
			if e.Error() != "cannot free while engine is active" || time.Now().After(deadline) {
				t.Fatal("quiescent free failed", e)
			}
			runtime.Gosched()
		}
	}
	for _, ptr := range pending {
		free(ptr)
	}
	free(data)
}
