package driver

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

type epochControl interface {
	sim.Msg
	MigrationControlInfo() *protocol.MigrationControl
}
type epochDriverState struct {
	root     *vm.PageMigrationReqToDriver
	token    vm.MigrationToken
	pending  vm.Page
	expected map[string]map[string]sim.Port
}

// EnableMigrationEpochs binds the existing driver's opt-in authority. No new
// controller or policy is introduced; visibility remains independently opt-in.
func (d *Driver) EnableMigrationEpochs(m *vm.MigrationEpochs) error {
	if m == nil || vm.MigrationAuthority(d.pageTable) != m || d.MigrationEpochs != nil || d.isCurrentlyHandlingMigrationReq {
		return fmt.Errorf("invalid/cold driver migration binding")
	}
	if _, ok := d.memAllocator.(internal.MigrationAllocator); !ok {
		return fmt.Errorf("allocator has no pending-destination capability")
	}
	d.MigrationEpochs = m
	return nil
}
func (d *Driver) epochAllocator() internal.MigrationAllocator {
	return d.memAllocator.(internal.MigrationAllocator)
}
func (d *Driver) acceptEpochMigration(now sim.VTimeInSec, r *vm.PageMigrationReqToDriver) bool {
	active := d.MigrationEpochs.Active()
	if r.Epoch == nil || active == nil || active.Token != *r.Epoch || r.ID == "" || active.ProtocolRequestID != r.ID || r.PID != r.Epoch.PID || r.PageSize != r.Epoch.PageBytes || r.CurrPageHostGPU != r.Epoch.SourceGPU || active.Stage != "admitted" {
		d.RejectedMigrationACKs++
		return true
	}
	d.currentPageMigrationReq = r
	d.isCurrentlyHandlingMigrationReq = true
	d.epochState = &epochDriverState{root: r, token: *r.Epoch, expected: map[string]map[string]sim.Port{}}
	pending, e := d.epochAllocator().ReserveMigration(*r.Epoch, float64(now))
	if e != nil {
		if e = d.epochAllocator().AbortMigration(*r.Epoch, e.Error(), float64(now)); e != nil {
			d.MigrationError = e
			return true
		}
		d.observeEpoch()
		d.queueEpochTerminal(now)
		return true
	}
	d.epochState.pending = pending
	d.observeEpoch()
	if e := d.MigrationEpochs.StartSynchronization(*r.Epoch); e != nil {
		d.MigrationError = e
		return true
	}
	if d.MigrationEpochs.PageSelectiveEnabled() {
		d.queuePageControls(now, true)
		return true
	}
	if d.MigrationEpochs.PhysicalQuiescenceEnabled() {
		for _, port := range d.GPUs {
			q := protocol.NewShootdownCommand(now, d.gpuPort, port, []uint64{r.Epoch.VAddr}, r.PID)
			q.ProducerClosure = true
			d.expectEpoch("closure", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
		return true
	}
	d.queueEpochDrains(now)
	return true
}
func (d *Driver) queueEpochDrains(now sim.VTimeInSec) {
	for _, port := range d.GPUs {
		q := protocol.NewRDMADrainCmdFromDriver(now, d.gpuPort, port)
		d.expectEpoch("drain", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRDMADrainACK = uint64(len(d.epochState.expected["drain"]))
}
func (d *Driver) expectEpoch(stage string, q epochControl, port sim.Port) {
	if q.Meta().ID == "" {
		q.Meta().ID = sim.GetIDGenerator().Generate()
	}
	token := d.epochState.token
	q.MigrationControlInfo().Migration = &token
	q.MigrationControlInfo().PageSelective = d.MigrationEpochs.PageSelectiveEnabled()
	if d.epochState.expected[stage] == nil {
		d.epochState.expected[stage] = map[string]sim.Port{}
	}
	d.epochState.expected[stage][q.Meta().ID] = port
}
func (d *Driver) processEpochACK(now sim.VTimeInSec, stage string, r epochControl) bool {
	if d.MigrationEpochs.PageSelectiveEnabled() {
		return d.processPageACK(now, stage, r)
	}
	// Post-control errors are fail-stop. A late positive response cannot turn a
	// previously rejected synchronization barrier into a committed migration.
	if d.MigrationError != nil {
		d.RejectedMigrationACKs++
		return true
	}
	s := d.epochState
	info := r.MigrationControlInfo()
	var expected sim.Port
	found := false
	wantPart := ""
	if stage == "early_receivers" {
		wantPart = "receivers"
	}
	if stage == "early_gpu_restart" {
		wantPart = "compute"
	}
	if s != nil {
		expected, found = s.expected[stage][info.RespondTo]
	}
	if s == nil || !found || expected == nil || info.Migration == nil || *info.Migration != s.token || info.RespondTo == "" || expected != r.Meta().Src || info.BeforeCopy != (stage == "early_receivers" || stage == "early_gpu_restart" || stage == "early_rdma_restart") || info.RestartPart != wantPart {
		d.RejectedMigrationACKs++
		return true
	}
	if info.Failure != "" || stage == "copy" && info.Bytes != s.token.PageBytes {
		d.RejectedMigrationACKs++
		if info.Failure != "" {
			d.MigrationError = fmt.Errorf("native %s rejected: %s; source retained", stage, info.Failure)
		}
		return true
	}
	delete(s.expected[stage], info.RespondTo)
	left := uint64(len(s.expected[stage]))
	switch stage {
	case "drain":
		d.numRDMADrainACK = left
	case "shootdown":
		d.numShootDownACK = left
	case "copy":
		d.numPagesMigratingACK = left
	case "gpu_restart", "early_gpu_restart", "early_receivers":
		d.numRestartACK = left
	case "rdma_restart", "early_rdma_restart":
		d.numRDMARestartACK = left
	}
	if left != 0 {
		return true
	}
	advance := func(next string, bytes uint64) bool {
		if e := d.MigrationEpochs.Advance(s.token, next, float64(now), bytes); e != nil {
			d.MigrationError = e
			return false
		}
		if next == "copy_complete" && d.MigrationEpochs.LifecycleEnabled() {
			if e := d.MigrationEpochs.RetireSource(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return false
			}
		}
		d.observeEpoch()
		return true
	}
	switch stage {
	case "closure":
		d.queueEpochDrains(now)
	case "drain":
		if d.MigrationEpochs.PhysicalQuiescenceEnabled() && !d.MigrationEpochs.PhysicalTrafficIdle() {
			d.MigrationError = fmt.Errorf("physical traffic reopened after producer/drain join; source retained")
			return true
		}
		if !advance("drained", 0) {
			return true
		}
		for _, port := range d.GPUs {
			q := protocol.NewShootdownCommand(now, d.gpuPort, port, []uint64{s.token.VAddr}, s.token.PID)
			d.expectEpoch("shootdown", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
		d.numShootDownACK = uint64(len(s.expected["shootdown"]))
	case "shootdown":
		if d.MigrationEpochs.PhysicalQuiescenceEnabled() && !d.MigrationEpochs.PhysicalTrafficIdle() {
			d.MigrationError = fmt.Errorf("physical traffic remains after final flush; source retained")
			return true
		}
		if !advance("invalidated", 0) {
			return true
		}
		if d.MigrationEpochs.EarlyRestartEnabled() {
			if e := d.MigrationEpochs.CertifySourceIsolation(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			d.observeEpoch()
			d.queueEarlyRestarts(now)
		} else {
			d.queueEpochCopy(now)
		}
	case "copy":
		d.isCurrentlyMigratingOnePage = false
		if !advance("copy_complete", info.Bytes) {
			return true
		}
		if d.MigrationEpochs.EarlyRestartEnabled() {
			return d.completeEarlyCopy(now)
		}
		for _, port := range d.GPUs {
			q := protocol.NewGPURestartReq(now, d.gpuPort, port)
			d.expectEpoch("gpu_restart", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
		d.numRestartACK = uint64(len(s.expected["gpu_restart"]))
		if d.MigrationEpochs.RestartOverlapEnabled() {
			d.queueEpochRDMARestarts(now)
		}
	case "gpu_restart":
		if !advance("gpu_restarted", 0) {
			return true
		}
		if d.MigrationEpochs.RestartOverlapEnabled() {
			if d.numRDMARestartACK == 0 {
				return d.completeEpochRestarts(now)
			}
		} else {
			d.queueEpochRDMARestarts(now)
		}
	case "rdma_restart":
		if d.MigrationEpochs.RestartOverlapEnabled() && d.numRestartACK != 0 {
			// The early RDMA ACK set is complete, but the GPU set is not.
			// Preserve source ownership and closed translations until the join.
			return true
		}
		return d.completeEpochRestarts(now)
	case "early_receivers", "early_rdma_restart":
		if len(s.expected["early_receivers"]) == 0 && len(s.expected["early_rdma_restart"]) == 0 {
			if e := d.MigrationEpochs.RecordEarlyReceiverJoin(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			d.queueEarlyCompute(now)
			d.queueEpochCopy(now)
		}
	case "early_gpu_restart":
		if len(s.expected["early_gpu_restart"]) == 0 {
			if e := d.MigrationEpochs.RecordEarlyRestartJoin(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			return d.completeEarlyCopy(now)
		}
	}
	return true
}

func (d *Driver) completeEarlyCopy(now sim.VTimeInSec) bool {
	s := d.epochState
	a := d.MigrationEpochs.Active()
	if a == nil || a.Stage != "copy_complete" || s.expected["early_gpu_restart"] == nil || len(s.expected["early_gpu_restart"]) != 0 || len(s.expected["early_receivers"]) != 0 || len(s.expected["early_rdma_restart"]) != 0 {
		return true
	}
	if e := d.MigrationEpochs.JoinEarlyCopy(s.token, float64(now)); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpoch()
	if _, e := d.epochAllocator().CommitMigration(s.token, float64(now)); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpoch()
	d.queueEpochTerminal(now)
	return true
}

func (d *Driver) queueEarlyRestarts(now sim.VTimeInSec) {
	for _, port := range d.GPUs {
		g := protocol.NewGPURestartReq(now, d.gpuPort, port)
		g.BeforeCopy = true
		g.RestartPart = "receivers"
		d.expectEpoch("early_receivers", g, port)
		d.requestsToSend = append(d.requestsToSend, g)
		r := protocol.NewRDMARestartCmdFromDriver(now, d.gpuPort, port)
		r.BeforeCopy = true
		d.expectEpoch("early_rdma_restart", r, port)
		d.requestsToSend = append(d.requestsToSend, r)
	}
	d.numRestartACK, d.numRDMARestartACK = uint64(len(d.GPUs)), uint64(len(d.GPUs))
}

func (d *Driver) queueEarlyCompute(now sim.VTimeInSec) {
	for _, port := range d.GPUs {
		q := protocol.NewGPURestartReq(now, d.gpuPort, port)
		q.BeforeCopy, q.RestartPart = true, "compute"
		d.expectEpoch("early_gpu_restart", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRestartACK = uint64(len(d.GPUs))
}

func (d *Driver) queueEpochCopy(now sim.VTimeInSec) {
	s := d.epochState
	q := protocol.NewPageMigrationReqToCP(now, d.gpuPort, d.GPUs[s.token.DestinationGPU-1])
	q.DestinationPMCPort = d.RemotePMCPorts[s.token.SourceGPU-1]
	q.ToReadFromPhysicalAddress, q.ToWriteToPhysicalAddress, q.PageSize = s.token.SourcePA, s.pending.PAddr, s.token.PageBytes
	d.expectEpoch("copy", q, q.Dst)
	d.migrationReqToSendToCP = append(d.migrationReqToSendToCP, q)
	d.numPagesMigratingACK = 1
}

func (d *Driver) queueEpochRDMARestarts(now sim.VTimeInSec) {
	for _, port := range d.GPUs {
		q := protocol.NewRDMARestartCmdFromDriver(now, d.gpuPort, port)
		d.expectEpoch("rdma_restart", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRDMARestartACK = uint64(len(d.epochState.expected["rdma_restart"]))
}

// Both real response sets must have been issued and consumed. The canonical
// rdma_restarted stage is the join barrier when RDMA finishes before GPU restart;
// raw port observations retain the actual ACK times. No ACK is synthesized.
func (d *Driver) completeEpochRestarts(now sim.VTimeInSec) bool {
	s := d.epochState
	if d.MigrationError != nil || s == nil || s.expected["gpu_restart"] == nil || s.expected["rdma_restart"] == nil || len(s.expected["gpu_restart"]) != 0 || len(s.expected["rdma_restart"]) != 0 {
		return true
	}
	if e := d.MigrationEpochs.Advance(s.token, "rdma_restarted", float64(now), 0); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpoch()
	if _, e := d.epochAllocator().CommitMigration(s.token, float64(now)); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpoch()
	d.queueEpochTerminal(now)
	return true
}
func (d *Driver) epochCopyIssued(now sim.VTimeInSec, q *protocol.PageMigrationReqToCP) {
	if q.Migration == nil || d.epochState == nil || *q.Migration != d.epochState.token {
		d.MigrationError = fmt.Errorf("uncorrelated physical copy issue")
		return
	}
	if e := d.MigrationEpochs.Advance(*q.Migration, "copy_started", float64(now), 0); e != nil {
		d.MigrationError = e
	} else {
		d.observeEpoch()
	}
}
func (d *Driver) queueEpochTerminal(now sim.VTimeInSec) {
	s := d.MigrationEpochs.Active()
	if s == nil {
		d.MigrationError = fmt.Errorf("missing migration terminal")
		return
	}
	r := vm.NewPageMigrationRspFromDriver(now, d.mmuPort, d.epochState.root.Src)
	r.ID = sim.GetIDGenerator().Generate()
	token := s.Token
	r.Epoch = &token
	r.RespondTo = d.epochState.root.ID
	r.VAddr = []uint64{token.VAddr}
	r.RspToTop = true
	r.Fault = s.Failure
	d.toSendToMMU = r
}
func (d *Driver) finishEpochSend() {
	d.currentPageMigrationReq = nil
	d.isCurrentlyHandlingMigrationReq = false
	d.epochState = nil
}

func (d *Driver) observeEpoch() {
	if d.NumHooks() > 0 {
		if s := d.MigrationEpochs.Active(); s != nil {
			d.InvokeHook(sim.HookCtx{Domain: d, Pos: vm.HookMigrationEpoch, Item: *s})
		}
	}
}
