package compression_test

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestPersistentKernelPhysicalResources(t *testing.T) {
	k, err := compression.PersistentKernel()
	if err != nil {
		t.Fatal(err)
	}
	if k.WIPrivateSegmentByteSize != 0 || k.WGGroupSegmentByteSize != 10912 || k.WIVgprCount != 125 || k.WFSgprCount != 104 {
		t.Fatalf("persistent register/LDS contract changed: private=%d LDS=%d VGPR=%d SGPR=%d", k.WIPrivateSegmentByteSize, k.WGGroupSegmentByteSize, k.WIVgprCount, k.WFSgprCount)
	}
	if len(compression.PersistentCRCTable()) != 1152*4 || len(k.Data) > 65536 || k.KernargSegmentByteSize > 65536 || binary.Size(kernels.HsaKernelDispatchPacket{}) > 65536 {
		t.Fatal("persistent backing allocation contract changed")
	}
	// The code object also reserves three HiddenNone and one unused multi-grid pointer.
	if uint64(binary.Size(compression.PersistentArgs{}))+32 != k.KernargSegmentByteSize {
		t.Fatalf("persistent kernel argument ABI mismatch: host %d, code object %d", binary.Size(compression.PersistentArgs{}), k.KernargSegmentByteSize)
	}
	t.Logf("kernel code %d B, arguments %d B, AQL packet 64 B; each has separate 64-KiB backing per GPU", len(k.Data), k.KernargSegmentByteSize)
}

func TestFPShuffleGoReference(t *testing.T) {
	c, err := compression.NewCodec(compression.CodecFPShuffle)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name() != "FP-Shuffle" {
		t.Fatalf("unexpected name %q", c.Name())
	}
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, prof := range profiles {
		for _, sz := range []int{compression.SubChunkSize, compression.PageSize} {
			src := prof.Page[:sz]
			enc, err := c.Compress(src)
			if err != nil {
				t.Fatalf("%s/%d compress: %v", prof.Name, sz, err)
			}
			dec, err := c.Decompress(enc, sz)
			if err != nil {
				t.Fatalf("%s/%d decompress: %v", prof.Name, sz, err)
			}
			if !bytes.Equal(dec, src) {
				t.Fatalf("%s/%d round-trip mismatch", prof.Name, sz)
			}
		}
	}
}

type ringAckEvent struct {
	*sim.EventBase
	engine  sim.Engine
	storage *mem.Storage
	ocqPA   uint64
	idqPA   uint64
	stride  uint64
	workers int
}

func (e *ringAckEvent) Handle(evt sim.Event) error {
	now := evt.Time()
	allDone := true
	for w := 0; w < e.workers; w++ {
		oq := e.ocqPA + uint64(w)*e.stride
		iq := e.idqPA + uint64(w)*e.stride
		for _, q := range []uint64{oq, iq} {
			d := q + 64
			st, err := e.storage.Read(d+56, 4)
			if err == nil && binary.LittleEndian.Uint32(st) == 3 {
				_ = e.storage.Write(d+56, make([]byte, 4))
			}
		}
		tailB, _ := e.storage.Read(oq+4, 4)
		headB, _ := e.storage.Read(oq, 4)
		itB, _ := e.storage.Read(iq+4, 4)
		ihB, _ := e.storage.Read(iq, 4)
		if binary.LittleEndian.Uint32(headB) != binary.LittleEndian.Uint32(tailB) ||
			binary.LittleEndian.Uint32(ihB) != binary.LittleEndian.Uint32(itB) {
			allDone = false
		}
	}
	if allDone {
		for w := 0; w < e.workers; w++ {
			oq := e.ocqPA + uint64(w)*e.stride
			var one [4]byte
			binary.LittleEndian.PutUint32(one[:], 1)
			_ = e.storage.Write(oq+8, one[:])
		}
		return nil
	}
	e.engine.Schedule(&ringAckEvent{
		EventBase: sim.NewEventBase(now+sim.VTimeInSec(50e-9), e),
		engine:    e.engine,
		storage:   e.storage,
		ocqPA:     e.ocqPA,
		idqPA:     e.idqPA,
		stride:    e.stride,
		workers:   e.workers,
	})
	return nil
}

func runPersistentEncodeDecodeGPU(t *testing.T, p *runner.Platform, ctx *driver.Context, id compression.CodecID, page []byte, flags uint32) (encUS, decUS float64, encInst, decInst uint64, encodedBytes int, decoded []byte) {
	t.Helper()
	k, err := compression.PersistentKernel()
	if err != nil {
		t.Fatal(err)
	}

	const workers = 4
	const depth = 4
	const stride = 64 + depth*128
	const ringBytes = workers * stride

	rootPtr1 := p.Driver.AllocateMemory(ctx, 131072)
	rootPtr2 := p.Driver.AllocateMemory(ctx, 131072)
	inPtr := p.Driver.AllocateMemory(ctx, 65536)
	encPtr := p.Driver.AllocateMemory(ctx, workers*32768)
	outPtr := p.Driver.AllocateMemory(ctx, 65536)
	scratchPtr := p.Driver.AllocateMemory(ctx, workers*32768)
	crcPtr := p.Driver.AllocateMemory(ctx, 1152*4)
	defer p.Driver.FreeMemory(ctx, rootPtr1)
	defer p.Driver.FreeMemory(ctx, rootPtr2)
	defer p.Driver.FreeMemory(ctx, inPtr)
	defer p.Driver.FreeMemory(ctx, encPtr)
	defer p.Driver.FreeMemory(ctx, outPtr)
	defer p.Driver.FreeMemory(ctx, scratchPtr)
	defer p.Driver.FreeMemory(ctx, crcPtr)

	p.Driver.MemCopyH2D(ctx, inPtr, page)
	p.Driver.MemCopyH2D(ctx, crcPtr, compression.PersistentCRCTable())

	observer := compression.NewSIMTObserver(p.Engine, 1e9)
	observer.AllowTemporalMemory = true
	for _, c := range p.GPUs[0].CUs {
		c.AcceptHook(observer)
	}

	runOp := func(op uint32, rootPtr driver.Ptr, sizes [4]uint32, expectedCRCs [4]uint32, inFlags [4]uint32) (maxUS float64, insts uint64, outSizes [4]uint32, outCRCs [4]uint32, outFlags [4]uint32, outErrs [4]uint32) {
		root := make([]byte, 131072)
		for w := 0; w < workers; w++ {
			var qOff uint64
			if op == 1 {
				qOff = uint64(w) * stride
			} else {
				qOff = ringBytes + uint64(w)*stride
			}
			binary.LittleEndian.PutUint32(root[qOff+4:], 1)
			dOff := qOff + 64
			binary.LittleEndian.PutUint32(root[dOff+0:], uint32(w))
			binary.LittleEndian.PutUint32(root[dOff+4:], op)
			if op == 1 {
				binary.LittleEndian.PutUint64(root[dOff+8:], uint64(inPtr)+uint64(w*16384))
				binary.LittleEndian.PutUint64(root[dOff+16:], uint64(encPtr)+uint64(w*32768))
			} else {
				binary.LittleEndian.PutUint64(root[dOff+8:], uint64(encPtr)+uint64(w*32768))
				binary.LittleEndian.PutUint64(root[dOff+16:], uint64(outPtr)+uint64(w*16384))
			}
			binary.LittleEndian.PutUint64(root[dOff+24:], uint64(scratchPtr)+uint64(w*32768))
			binary.LittleEndian.PutUint32(root[dOff+32:], uint32(id))
			binary.LittleEndian.PutUint32(root[dOff+36:], sizes[w])
			binary.LittleEndian.PutUint32(root[dOff+40:], expectedCRCs[w])
			binary.LittleEndian.PutUint32(root[dOff+44:], inFlags[w]|4) // FLAG_PROFILE
			binary.LittleEndian.PutUint32(root[dOff+56:], 1)
		}
		p.Driver.MemCopyH2D(ctx, rootPtr, root)

		args := compression.PersistentArgs{
			OCQ:      rootPtr,
			IDQ:      rootPtr + driver.Ptr(ringBytes),
			CRCTable: crcPtr,
			Depth:    depth,
		}
		pk, err := p.Driver.PrepareKernel(ctx, k, [3]uint32{workers * 256, 1, 1}, [3]uint16{256, 1, 1}, &args)
		if err != nil {
			t.Fatal(err)
		}

		observer.Reset()
		tStart := p.Engine.CurrentTime()
		q := p.Driver.CreateCommandQueue(ctx)
		if err := p.Driver.EnqueuePreparedKernel(q, pk); err != nil {
			t.Fatal(err)
		}
		ringBuf := make([]byte, 2*ringBytes)
		var zero4 [4]byte
		var one4 [4]byte
		binary.LittleEndian.PutUint32(one4[:], 1)
		acked := [4]bool{}
		time.Sleep(400 * time.Millisecond)
		for {
			p.Driver.MemCopyD2H(ctx, ringBuf, rootPtr)
			doneCount := 0
			for w := 0; w < workers; w++ {
				var qOff uint64
				if op == 1 {
					qOff = uint64(w) * stride
				} else {
					qOff = ringBytes + uint64(w)*stride
				}
				dOff := qOff + 64
				if !acked[w] && binary.LittleEndian.Uint32(ringBuf[dOff+56:]) == 3 {
					p.Driver.MemCopyH2D(ctx, rootPtr+driver.Ptr(dOff+56), zero4[:])
					acked[w] = true
				}
				if acked[w] {
					doneCount++
				}
			}
			if doneCount == workers {
				for w := 0; w < workers; w++ {
					oqOff := uint64(w) * stride
					p.Driver.MemCopyH2D(ctx, rootPtr+driver.Ptr(oqOff+8), one4[:])
				}
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		p.Driver.DrainCommandQueue(q)
		wallUS := float64(p.Engine.CurrentTime()-tStart) * 1e6
		for _, s := range observer.Snapshot() {
			insts += s.Instructions
		}

		rb := make([]byte, 131072)
		p.Driver.MemCopyD2H(ctx, rb, rootPtr)
		for w := 0; w < workers; w++ {
			var qOff uint64
			if op == 1 {
				qOff = uint64(w) * stride
			} else {
				qOff = ringBytes + uint64(w)*stride
			}
			dOff := qOff + 64
			outSizes[w] = binary.LittleEndian.Uint32(rb[dOff+48:])
			outCRCs[w] = binary.LittleEndian.Uint32(rb[dOff+52:])
			outFlags[w] = binary.LittleEndian.Uint32(rb[dOff+44:])
			outErrs[w] = binary.LittleEndian.Uint32(rb[dOff+60:])

			recOff := uint64(0xf000 + (w&63)*64)
			t0 := binary.LittleEndian.Uint64(rb[recOff+0:])
			t1 := binary.LittleEndian.Uint64(rb[recOff+8:])
			if t1 > t0 {
				us := float64(t1-t0) / 1000.0 // 1 GHz s_memtime -> us
				if us > maxUS {
					maxUS = us
				}
			}
		}
		if maxUS == 0 {
			maxUS = wallUS
		}
		return
	}

	var zero4 [4]uint32
	var encInFlags [4]uint32
	for w := 0; w < workers; w++ {
		encInFlags[w] = flags
	}
	encUS, encInst, encSizes, encCRCs, encOutFlags, encErrs := runOp(1, rootPtr1, zero4, zero4, encInFlags)
	for w := 0; w < workers; w++ {
		if encErrs[w] != 0 {
			t.Fatalf("encode worker %d error %d", w, encErrs[w])
		}
		encodedBytes += int(encSizes[w])
	}

	var decErrs [4]uint32
	decUS, decInst, _, _, _, decErrs = runOp(2, rootPtr2, encSizes, encCRCs, encOutFlags)
	for w := 0; w < workers; w++ {
		if decErrs[w] != 0 {
			t.Fatalf("decode worker %d error %d", w, decErrs[w])
		}
	}

	decoded = make([]byte, 65536)
	p.Driver.MemCopyD2H(ctx, decoded, outPtr)
	return
}

func TestPersistentFastCodecsOnGFX803(t *testing.T) {
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	sparse := profiles[0] // A_SparseReLU

	p := runner.MakeR9NanoBuilder().WithNumGPU(1).WithComputeUnitsPerGPU(1, 4).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()

	for _, tc := range []struct {
		name  string
		id    compression.CodecID
		flags uint32
	}{
		{"ZeroMask_CRC", compression.CodecZeroMask, 0},
		{"ZeroMask_SkipCRC", compression.CodecZeroMask, 8},
		{"BDI_CRC", compression.CodecSIMTBDI, 0},
		{"BDI_SkipCRC", compression.CodecSIMTBDI, 8},
		{"FPShuffle_SkipCRC_Local", compression.CodecFPShuffle, 8 | 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encUS, decUS, encInst, decInst, encBytes, decoded := runPersistentEncodeDecodeGPU(t, p, ctx, tc.id, sparse.Page, tc.flags)
			if !bytes.Equal(decoded, sparse.Page) {
				t.Fatalf("%s round-trip mismatch", tc.name)
			}
			t.Logf("%s: enc=%.3fus (%d inst) dec=%.3fus (%d inst) total=%.3fus encoded=%dB",
				tc.name, encUS, encInst, decUS, decInst, encUS+decUS, encBytes)
		})
	}
}
