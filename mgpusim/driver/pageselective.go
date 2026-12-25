package driver

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

// LocalPoolCompletionHook is implemented by Stage 2B / PMC integration to execute
// authentic mem.Storage compact (on demote) or unpack (on promote) after a
// single-GPU local TLB+L1/L2 page flush completes with 0 PCIe messages.
type LocalPoolCompletionHook interface {
	OnLocalPoolDemoteFlushed(gpu uint64, pid vm.PID, va uint64, srcPAddr uint64, done func(extent uint64, err error))
	OnLocalPoolPromoteReady(gpu uint64, pid vm.PID, va uint64, extent uint64, dstPAddr uint64, done func(err error))
}

// SetLocalPoolHook registers the PMC local compact/unpack completion callback.
func (d *Driver) SetLocalPoolHook(h LocalPoolCompletionHook) {
	d.localPoolHook = h
}

// AllocateLocalPoolFrame allocates one real 4 KiB physical HBM slab frame
// strictly inside the GPU's F-frame budget while the engine is executing.
func (d *Driver) AllocateLocalPoolFrame(gpu int) (uint64, error) {
	if alloc, ok := d.memAllocator.(internal.LocalPoolAllocator); ok {
		return alloc.AllocateLocalPoolFrame(gpu)
	}
	return 0, fmt.Errorf("allocator does not support local pool frame allocation")
}

// ReleaseLocalPoolFrame returns an emptied 4 KiB local pool slab frame back to
// the GPU's strict F-frame free list while the engine is executing.
func (d *Driver) ReleaseLocalPoolFrame(gpu int, pAddr uint64) error {
	if alloc, ok := d.memAllocator.(internal.LocalPoolAllocator); ok {
		return alloc.ReleaseLocalPoolFrame(gpu, pAddr)
	}
	return fmt.Errorf("allocator does not support local pool frame release")
}

// StartLocalPoolDemote holds MMU walks for (pid, va) in DemandVisibility as
// "demoting" (never setting page.Valid = false while walks could emit
// "global_unallocated") and queues a single-GPU local TLB+L1/L2 flush with
// 0 PCIe/RDMA messages.
func (d *Driver) StartLocalPoolDemote(now sim.VTimeInSec, gpu uint64, pid vm.PID, va uint64, extent uint64) error {
	if d.MigrationEpochs == nil || gpu < 1 || gpu > uint64(len(d.GPUs)) {
		return fmt.Errorf("invalid local pool demote parameters")
	}
	p, _, ok := vm.LookupPageBinding(d.pageTable, pid, va)
	if !ok || !p.Valid || p.DeviceID != gpu {
		return fmt.Errorf("local pool demote page not resident on GPU %d", gpu)
	}
	if err := d.MigrationEpochs.LocalPoolDemoteBegin(pid, va, extent); err != nil {
		return err
	}
	req := protocol.NewLocalPoolFlushReq(now, d.gpuPort, d.GPUs[gpu-1], gpu, pid, []uint64{va}, "demote")
	req.OldPAddr = p.PAddr
	req.Extent = extent
	d.requestsToSend = append(d.requestsToSend, req)
	return nil
}

// StartLocalPoolPromote transitions a pool-resident page into "promoting" and
// requests local unpack via the registered LocalPoolCompletionHook (if any) or
// commits directly into dstPAddr after local invalidation.
func (d *Driver) StartLocalPoolPromote(now sim.VTimeInSec, gpu uint64, pid vm.PID, va uint64, extent uint64, dstPAddr uint64) error {
	if d.MigrationEpochs == nil || gpu < 1 || gpu > uint64(len(d.GPUs)) {
		return fmt.Errorf("invalid local pool promote parameters")
	}
	if err := d.MigrationEpochs.LocalPoolPromoteBegin(pid, va, dstPAddr); err != nil {
		return err
	}
	req := protocol.NewLocalPoolFlushReq(now, d.gpuPort, d.GPUs[gpu-1], gpu, pid, []uint64{va}, "promote")
	req.NewPAddr = dstPAddr
	req.Extent = extent
	d.requestsToSend = append(d.requestsToSend, req)
	return nil
}

// HandleLocalPoolFlushRsp completes the single-GPU local flush stage of an
// on-die local pool demote or promote, invoking the PMC hook if registered.
func (d *Driver) HandleLocalPoolFlushRsp(now sim.VTimeInSec, rsp *protocol.LocalPoolFlushRsp) bool {
	if d.MigrationEpochs == nil || rsp == nil || len(rsp.VAddr) == 0 {
		return true
	}
	va := rsp.VAddr[0]
	if rsp.Failure != "" {
		d.MigrationError = fmt.Errorf("local pool %s flush failed on GPU %d: %s", rsp.Op, rsp.GPU, rsp.Failure)
		return true
	}
	switch rsp.Op {
	case "demote":
		p, _, ok := vm.LookupPageBinding(d.pageTable, rsp.PID, va)
		if !ok {
			d.MigrationError = fmt.Errorf("local pool demote missing page (%d,%#x)", rsp.PID, va)
			return true
		}
		commitDemote := func(extent uint64, err error) {
			if err != nil {
				d.MigrationError = err
				return
			}
			if e := d.MigrationEpochs.LocalPoolDemoteComplete(rsp.PID, va, extent); e != nil {
				d.MigrationError = e
				return
			}
			if alloc, ok := d.memAllocator.(internal.LocalPoolAllocator); ok {
				if e := alloc.ReleaseLocalPoolFrame(int(rsp.GPU), p.PAddr); e != nil {
					d.MigrationError = e
				}
			}
		}
		if d.localPoolHook != nil {
			d.localPoolHook.OnLocalPoolDemoteFlushed(rsp.GPU, rsp.PID, va, p.PAddr, commitDemote)
		} else {
			commitDemote(rsp.Extent, nil)
		}
	case "promote":
		commitPromote := func(dstPA uint64) func(err error) {
			return func(err error) {
				if err != nil {
					d.MigrationError = err
					return
				}
				if alloc, ok := d.memAllocator.(internal.LocalPoolAllocator); ok {
					if _, _, e := alloc.CommitLocalPoolPromote(rsp.PID, va, dstPA, float64(now)); e != nil {
						d.MigrationError = e
					}
					return
				}
				if _, e := d.MigrationEpochs.LocalPoolPromoteCommit(rsp.PID, va, dstPA, float64(now)); e != nil {
					d.MigrationError = e
				}
			}
		}
		dstPA := uint64(0)
		if alloc, ok := d.memAllocator.(internal.LocalPoolAllocator); ok {
			pa, err := alloc.AllocateLocalPoolFrame(int(rsp.GPU))
			if err != nil {
				d.MigrationError = err
				return true
			}
			dstPA = pa
		}
		if d.localPoolHook != nil && dstPA != 0 {
			d.localPoolHook.OnLocalPoolPromoteReady(rsp.GPU, rsp.PID, va, rsp.Extent, dstPA, commitPromote(dstPA))
		} else if dstPA != 0 {
			commitPromote(dstPA)(nil)
		}
	}
	return true
}

func (d *Driver) queuePageControls(now sim.VTimeInSec, close bool) {
	d.queuePageControlsFor(now, d.epochState, close)
}
func (d *Driver) queuePageControlsFor(now sim.VTimeInSec, s *epochDriverState, close bool) {
	stage := "page_flush"
	if close {
		stage = "page_close"
	}
	vaddrs := s.token.BatchVAddrs()
	for _, port := range s.participantPorts(d) {
		q := protocol.NewShootdownCommand(now, d.gpuPort, port, vaddrs, s.token.PID)
		q.ProducerClosure = close
		d.expectEpochFor(s, stage, q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
}
func (d *Driver) processPageACK(now sim.VTimeInSec, stage string, r epochControl) bool {
	// Separate page-specific joins. No restart ACK is invented: producers and
	// receivers were never globally paused in this protocol.
	if stage == "closure" {
		stage = "page_close"
	}
	if stage == "shootdown" {
		stage = "page_flush"
	}
	if stage == "drain" {
		stage = "page_drain"
	}
	v := r.MigrationControlInfo()
	s := d.lookupEpochState(v)
	if d.MigrationError != nil || s == nil || v.Migration == nil || *v.Migration != s.token || !v.PageSelective || v.BeforeCopy || v.RestartPart != "" || v.RespondTo == "" || s.expected[stage][v.RespondTo] == nil || s.expected[stage][v.RespondTo] != r.Meta().Src {
		d.RejectedMigrationACKs++
		return true
	}
	if v.Failure != "" || stage == "copy" && v.Bytes != s.token.PageBytes {
		d.MigrationError = fmt.Errorf("page migration %s failed: %s (%d bytes); source retained", stage, v.Failure, v.Bytes)
		return true
	}
	delete(s.expected[stage], v.RespondTo)
	switch stage {
	case "copy":
		d.numPagesMigratingACK = uint64(len(s.expected[stage]))
	case "page_drain":
		d.numRDMADrainACK = uint64(len(s.expected[stage]))
	case "page_flush":
		d.numShootDownACK = uint64(len(s.expected[stage]))
	}
	if len(s.expected[stage]) != 0 {
		return true
	}
	fail := func(e error) bool {
		if e != nil {
			d.MigrationError = e
			return true
		}
		return false
	}
	switch stage {
	case "page_close":
		for _, port := range s.participantPorts(d) {
			q := protocol.NewRDMADrainCmdFromDriver(now, d.gpuPort, port)
			d.expectEpochFor(s, "page_drain", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
	case "page_drain":
		if fail(d.MigrationEpochs.Advance(s.token, "drained", float64(now), 0)) {
			return true
		}
		d.observeEpochFor(s.token)
		d.queuePageControlsFor(now, s, false)
	case "page_flush":
		if fail(d.MigrationEpochs.Advance(s.token, "invalidated", float64(now), 0)) {
			return true
		}
		d.observeEpochFor(s.token)
		if fail(d.MigrationEpochs.CertifySourceIsolationForToken(s.token, float64(now))) {
			return true
		}
		d.observeEpochFor(s.token)
		d.queueEpochCopyFor(now, s)
	case "copy":
		d.isCurrentlyMigratingOnePage = false
		if fail(d.MigrationEpochs.Advance(s.token, "copy_complete", float64(now), v.Bytes)) {
			return true
		}
		if fail(d.MigrationEpochs.RetireSourceForToken(s.token, float64(now))) {
			return true
		}
		d.observeEpochFor(s.token)
		if fail(d.commitEpochState(now, s)) {
			return true
		}
		d.observeEpochFor(s.token)
		d.queueEpochTerminalFor(now, s)
	default:
		d.MigrationError = fmt.Errorf("unexpected page control stage %s", stage)
	}
	return true
}
