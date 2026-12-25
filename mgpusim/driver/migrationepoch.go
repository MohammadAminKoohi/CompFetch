package driver

import (
	"fmt"
	"sort"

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
	root         *vm.PageMigrationReqToDriver
	token        vm.MigrationToken
	pending      vm.Page
	pendingPages []vm.Page
	participants []uint64
	expected     map[string]map[string]sim.Port
	terminal     *vm.PageMigrationRspFromDriver
}

func (s *epochDriverState) participantPorts(d *Driver) []sim.Port {
	if len(s.participants) == 0 {
		return d.GPUs
	}
	ports := make([]sim.Port, 0, len(s.participants))
	for _, g := range s.participants {
		if g >= 1 && g <= uint64(len(d.GPUs)) {
			ports = append(ports, d.GPUs[g-1])
		}
	}
	return ports
}

func (d *Driver) lookupEpochState(info *protocol.MigrationControl) *epochDriverState {
	if info != nil && info.Migration != nil && d.epochStates != nil {
		if s, ok := d.epochStates[info.Migration.Epoch]; ok {
			return s
		}
	}
	return d.epochState
}

func (d *Driver) syncPrimaryEpochState() {
	if len(d.epochOrder) == 0 {
		d.epochState = nil
		d.currentPageMigrationReq = nil
		d.isCurrentlyHandlingMigrationReq = false
		return
	}
	s := d.epochStates[d.epochOrder[0]]
	d.epochState = s
	d.currentPageMigrationReq = s.root
	d.isCurrentlyHandlingMigrationReq = true
}

func (d *Driver) batchAllocator() internal.BatchMigrationAllocator {
	a, _ := d.memAllocator.(internal.BatchMigrationAllocator)
	return a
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

func scopedUniqueParticipants(req *vm.PageMigrationReqToDriver, srcGPU, dstGPU uint64, numGPUs int) []uint64 {
	var raw []uint64
	if req != nil && len(req.Participants) > 0 {
		raw = append(raw, req.Participants...)
	} else if req != nil && len(req.CurrAccessingGPUs) > 0 {
		raw = append(raw, req.CurrAccessingGPUs...)
	} else {
		// Without an explicit holder list or active DemandVisibility scoping,
		// conservatively include every GPU in the platform domain.
		all := make([]uint64, 0, numGPUs)
		for g := 1; g <= numGPUs; g++ {
			all = append(all, uint64(g))
		}
		return all
	}
	raw = append(raw, srcGPU, dstGPU)
	seen := make(map[uint64]bool, len(raw))
	out := make([]uint64, 0, len(raw))
	for _, g := range raw {
		if g >= 1 && g <= uint64(numGPUs) && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (d *Driver) acceptEpochMigration(now sim.VTimeInSec, r *vm.PageMigrationReqToDriver) bool {
	if r.Epoch == nil {
		d.RejectedMigrationACKs++
		return true
	}
	active := d.MigrationEpochs.ActiveForToken(*r.Epoch)
	if active == nil || active.Token != *r.Epoch || r.ID == "" || active.ProtocolRequestID != r.ID || r.PID != r.Epoch.PID || r.PageSize != r.Epoch.PageBytes || r.CurrPageHostGPU != r.Epoch.SourceGPU || active.Stage != "admitted" {
		d.RejectedMigrationACKs++
		return true
	}
	participants := active.Participants
	if len(participants) == 0 {
		participants = scopedUniqueParticipants(r, r.Epoch.SourceGPU, r.Epoch.DestinationGPU, len(d.GPUs))
	}
	s := &epochDriverState{
		root:         r,
		token:        *r.Epoch,
		participants: participants,
		expected:     map[string]map[string]sim.Port{},
	}
	if d.epochStates == nil {
		d.epochStates = map[uint64]*epochDriverState{}
	}
	d.epochStates[s.token.Epoch] = s
	d.epochOrder = append(d.epochOrder, s.token.Epoch)
	sort.Slice(d.epochOrder, func(i, j int) bool { return d.epochOrder[i] < d.epochOrder[j] })
	d.syncPrimaryEpochState()

	var pendingPages []vm.Page
	var e error
	if r.Epoch.IsBatch() {
		if ba := d.batchAllocator(); ba != nil {
			pendingPages, e = ba.ReserveBatchMigration(*r.Epoch, r.Epoch.BatchVAddrs(), float64(now))
		} else {
			e = fmt.Errorf("allocator lacks batch migration support")
		}
	} else {
		var p vm.Page
		p, e = d.epochAllocator().ReserveMigration(*r.Epoch, float64(now))
		if e == nil {
			pendingPages = []vm.Page{p}
		}
	}
	if e != nil {
		if e = d.epochAllocator().AbortMigration(*r.Epoch, e.Error(), float64(now)); e != nil {
			d.MigrationError = e
			return true
		}
		d.observeEpochFor(s.token)
		d.queueEpochTerminalFor(now, s)
		return true
	}
	s.pending = pendingPages[0]
	s.pendingPages = pendingPages
	d.observeEpochFor(s.token)
	if e := d.MigrationEpochs.StartSynchronization(*r.Epoch); e != nil {
		d.MigrationError = e
		return true
	}
	if d.MigrationEpochs.PageSelectiveEnabled() {
		d.queuePageControlsFor(now, s, true)
		return true
	}
	if d.MigrationEpochs.PhysicalQuiescenceEnabled() {
		vaddrs := s.token.BatchVAddrs()
		for _, port := range s.participantPorts(d) {
			q := protocol.NewShootdownCommand(now, d.gpuPort, port, vaddrs, r.PID)
			q.ProducerClosure = true
			d.expectEpochFor(s, "closure", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
		return true
	}
	d.queueEpochDrainsFor(now, s)
	return true
}
func (d *Driver) queueEpochDrains(now sim.VTimeInSec) {
	if d.epochState != nil {
		d.queueEpochDrainsFor(now, d.epochState)
	}
}
func (d *Driver) queueEpochDrainsFor(now sim.VTimeInSec, s *epochDriverState) {
	for _, port := range s.participantPorts(d) {
		q := protocol.NewRDMADrainCmdFromDriver(now, d.gpuPort, port)
		d.expectEpochFor(s, "drain", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRDMADrainACK = uint64(len(s.expected["drain"]))
}
func (d *Driver) expectEpoch(stage string, q epochControl, port sim.Port) {
	d.expectEpochFor(d.epochState, stage, q, port)
}
func (d *Driver) expectEpochFor(s *epochDriverState, stage string, q epochControl, port sim.Port) {
	if q.Meta().ID == "" {
		q.Meta().ID = sim.GetIDGenerator().Generate()
	}
	token := s.token
	q.MigrationControlInfo().Migration = &token
	q.MigrationControlInfo().PageSelective = d.MigrationEpochs.PageSelectiveEnabled()
	if s.expected[stage] == nil {
		s.expected[stage] = map[string]sim.Port{}
	}
	s.expected[stage][q.Meta().ID] = port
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
	info := r.MigrationControlInfo()
	s := d.lookupEpochState(info)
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
			if e := d.MigrationEpochs.RetireSourceForToken(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return false
			}
		}
		d.observeEpochFor(s.token)
		return true
	}
	switch stage {
	case "closure":
		d.queueEpochDrainsFor(now, s)
	case "drain":
		if d.MigrationEpochs.PhysicalQuiescenceEnabled() && !d.MigrationEpochs.PhysicalTrafficIdle() {
			d.MigrationError = fmt.Errorf("physical traffic reopened after producer/drain join; source retained")
			return true
		}
		if !advance("drained", 0) {
			return true
		}
		vaddrs := s.token.BatchVAddrs()
		for _, port := range s.participantPorts(d) {
			q := protocol.NewShootdownCommand(now, d.gpuPort, port, vaddrs, s.token.PID)
			d.expectEpochFor(s, "shootdown", q, port)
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
			if e := d.MigrationEpochs.CertifySourceIsolationForToken(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			d.observeEpochFor(s.token)
			d.queueEarlyRestartsFor(now, s)
		} else {
			d.queueEpochCopyFor(now, s)
		}
	case "copy":
		d.isCurrentlyMigratingOnePage = false
		if !advance("copy_complete", info.Bytes) {
			return true
		}
		if d.MigrationEpochs.EarlyRestartEnabled() {
			return d.completeEarlyCopyFor(now, s)
		}
		for _, port := range s.participantPorts(d) {
			q := protocol.NewGPURestartReq(now, d.gpuPort, port)
			d.expectEpochFor(s, "gpu_restart", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
		d.numRestartACK = uint64(len(s.expected["gpu_restart"]))
		if d.MigrationEpochs.RestartOverlapEnabled() {
			d.queueEpochRDMARestartsFor(now, s)
		}
	case "gpu_restart":
		if !advance("gpu_restarted", 0) {
			return true
		}
		if d.MigrationEpochs.RestartOverlapEnabled() {
			if d.numRDMARestartACK == 0 {
				return d.completeEpochRestartsFor(now, s)
			}
		} else {
			d.queueEpochRDMARestartsFor(now, s)
		}
	case "rdma_restart":
		if d.MigrationEpochs.RestartOverlapEnabled() && len(s.expected["gpu_restart"]) != 0 {
			return true
		}
		return d.completeEpochRestartsFor(now, s)
	case "early_receivers", "early_rdma_restart":
		if len(s.expected["early_receivers"]) == 0 && len(s.expected["early_rdma_restart"]) == 0 {
			if e := d.MigrationEpochs.RecordEarlyReceiverJoin(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			d.queueEarlyComputeFor(now, s)
			d.queueEpochCopyFor(now, s)
		}
	case "early_gpu_restart":
		if len(s.expected["early_gpu_restart"]) == 0 {
			if e := d.MigrationEpochs.RecordEarlyRestartJoin(s.token, float64(now)); e != nil {
				d.MigrationError = e
				return true
			}
			return d.completeEarlyCopyFor(now, s)
		}
	}
	return true
}

func (d *Driver) completeEarlyCopy(now sim.VTimeInSec) bool {
	return d.completeEarlyCopyFor(now, d.epochState)
}
func (d *Driver) completeEarlyCopyFor(now sim.VTimeInSec, s *epochDriverState) bool {
	a := d.MigrationEpochs.ActiveForToken(s.token)
	if a == nil || a.Stage != "copy_complete" || s.expected["early_gpu_restart"] == nil || len(s.expected["early_gpu_restart"]) != 0 || len(s.expected["early_receivers"]) != 0 || len(s.expected["early_rdma_restart"]) != 0 {
		return true
	}
	if e := d.MigrationEpochs.JoinEarlyCopy(s.token, float64(now)); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpochFor(s.token)
	if e := d.commitEpochState(now, s); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpochFor(s.token)
	d.queueEpochTerminalFor(now, s)
	return true
}

func (d *Driver) commitEpochState(now sim.VTimeInSec, s *epochDriverState) error {
	if s.token.IsBatch() {
		if ba := d.batchAllocator(); ba != nil {
			_, err := ba.CommitBatchMigration(s.token, float64(now))
			return err
		}
		return fmt.Errorf("allocator lacks batch commit support")
	}
	_, err := d.epochAllocator().CommitMigration(s.token, float64(now))
	return err
}

func (d *Driver) queueEarlyRestarts(now sim.VTimeInSec) {
	d.queueEarlyRestartsFor(now, d.epochState)
}
func (d *Driver) queueEarlyRestartsFor(now sim.VTimeInSec, s *epochDriverState) {
	ports := s.participantPorts(d)
	for _, port := range ports {
		g := protocol.NewGPURestartReq(now, d.gpuPort, port)
		g.BeforeCopy = true
		g.RestartPart = "receivers"
		d.expectEpochFor(s, "early_receivers", g, port)
		d.requestsToSend = append(d.requestsToSend, g)
		r := protocol.NewRDMARestartCmdFromDriver(now, d.gpuPort, port)
		r.BeforeCopy = true
		d.expectEpochFor(s, "early_rdma_restart", r, port)
		d.requestsToSend = append(d.requestsToSend, r)
	}
	d.numRestartACK, d.numRDMARestartACK = uint64(len(ports)), uint64(len(ports))
}

func (d *Driver) queueEarlyCompute(now sim.VTimeInSec) {
	d.queueEarlyComputeFor(now, d.epochState)
}
func (d *Driver) queueEarlyComputeFor(now sim.VTimeInSec, s *epochDriverState) {
	ports := s.participantPorts(d)
	for _, port := range ports {
		q := protocol.NewGPURestartReq(now, d.gpuPort, port)
		q.BeforeCopy, q.RestartPart = true, "compute"
		d.expectEpochFor(s, "early_gpu_restart", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRestartACK = uint64(len(ports))
}

func (d *Driver) queueEpochCopy(now sim.VTimeInSec) {
	d.queueEpochCopyFor(now, d.epochState)
}
func (d *Driver) queueEpochCopyFor(now sim.VTimeInSec, s *epochDriverState) {
	q := protocol.NewPageMigrationReqToCP(now, d.gpuPort, d.GPUs[s.token.DestinationGPU-1])
	q.DestinationPMCPort = d.RemotePMCPorts[s.token.SourceGPU-1]
	q.ToReadFromPhysicalAddress, q.ToWriteToPhysicalAddress, q.PageSize = s.token.SourcePA, s.pending.PAddr, s.token.PageBytes
	q.PageMask = s.token.PageMask
	if s.token.IsBatch() {
		q.BatchVAddrs = s.token.BatchVAddrs()
		q.DestPAddrs = make([]uint64, len(s.pendingPages))
		for i, p := range s.pendingPages {
			q.DestPAddrs[i] = p.PAddr
		}
		if snap := d.MigrationEpochs.ActiveForToken(s.token); snap != nil && len(snap.BatchSources) > 0 {
			q.SourcePAddrs = make([]uint64, len(snap.BatchSources))
			for i, p := range snap.BatchSources {
				q.SourcePAddrs[i] = p.PAddr
			}
		}
	}
	d.expectEpochFor(s, "copy", q, q.Dst)
	d.migrationReqToSendToCP = append(d.migrationReqToSendToCP, q)
	d.numPagesMigratingACK = 1
}

func (d *Driver) queueEpochRDMARestarts(now sim.VTimeInSec) {
	d.queueEpochRDMARestartsFor(now, d.epochState)
}
func (d *Driver) queueEpochRDMARestartsFor(now sim.VTimeInSec, s *epochDriverState) {
	for _, port := range s.participantPorts(d) {
		q := protocol.NewRDMARestartCmdFromDriver(now, d.gpuPort, port)
		d.expectEpochFor(s, "rdma_restart", q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
	d.numRDMARestartACK = uint64(len(s.expected["rdma_restart"]))
}

func (d *Driver) completeEpochRestarts(now sim.VTimeInSec) bool {
	return d.completeEpochRestartsFor(now, d.epochState)
}
func (d *Driver) completeEpochRestartsFor(now sim.VTimeInSec, s *epochDriverState) bool {
	if d.MigrationError != nil || s == nil || s.expected["gpu_restart"] == nil || s.expected["rdma_restart"] == nil || len(s.expected["gpu_restart"]) != 0 || len(s.expected["rdma_restart"]) != 0 {
		return true
	}
	if e := d.MigrationEpochs.Advance(s.token, "rdma_restarted", float64(now), 0); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpochFor(s.token)
	if e := d.commitEpochState(now, s); e != nil {
		d.MigrationError = e
		return true
	}
	d.observeEpochFor(s.token)
	d.queueEpochTerminalFor(now, s)
	return true
}
func (d *Driver) epochCopyIssued(now sim.VTimeInSec, q *protocol.PageMigrationReqToCP) {
	if q.Migration == nil || d.lookupEpochState(q.MigrationControlInfo()) == nil {
		d.MigrationError = fmt.Errorf("uncorrelated physical copy issue")
		return
	}
	if e := d.MigrationEpochs.Advance(*q.Migration, "copy_started", float64(now), 0); e != nil {
		d.MigrationError = e
	} else {
		d.observeEpochFor(*q.Migration)
	}
}
func (d *Driver) queueEpochTerminal(now sim.VTimeInSec) {
	d.queueEpochTerminalFor(now, d.epochState)
}
func (d *Driver) queueEpochTerminalFor(now sim.VTimeInSec, s *epochDriverState) {
	snap := d.MigrationEpochs.ActiveForToken(s.token)
	if snap == nil {
		d.MigrationError = fmt.Errorf("missing migration terminal")
		return
	}
	r := vm.NewPageMigrationRspFromDriver(now, d.mmuPort, s.root.Src)
	r.ID = sim.GetIDGenerator().Generate()
	token := snap.Token
	r.Epoch = &token
	r.RespondTo = s.root.ID
	r.VAddr = token.BatchVAddrs()
	r.PageMask = token.PageMask
	r.Participants = append([]uint64(nil), s.participants...)
	r.RspToTop = true
	r.Fault = snap.Failure
	s.terminal = r
	if d.toSendToMMU == nil {
		d.toSendToMMU = r
	} else {
		d.epochTerminals = append(d.epochTerminals, r)
	}
}
func (d *Driver) finishEpochSend(sent *vm.PageMigrationRspFromDriver) {
	if sent != nil && sent.Epoch != nil {
		id := sent.Epoch.Epoch
		delete(d.epochStates, id)
		next := d.epochOrder[:0]
		for _, e := range d.epochOrder {
			if e != id {
				next = append(next, e)
			}
		}
		d.epochOrder = next
	} else if d.epochState != nil && d.epochState.terminal != nil {
		id := d.epochState.token.Epoch
		delete(d.epochStates, id)
		next := d.epochOrder[:0]
		for _, e := range d.epochOrder {
			if e != id {
				next = append(next, e)
			}
		}
		d.epochOrder = next
	}
	if d.toSendToMMU == nil && len(d.epochTerminals) > 0 {
		d.toSendToMMU = d.epochTerminals[0]
		d.epochTerminals = d.epochTerminals[1:]
	}
	d.syncPrimaryEpochState()
}

func (d *Driver) observeEpoch() {
	if d.epochState != nil {
		d.observeEpochFor(d.epochState.token)
	}
}
func (d *Driver) observeEpochFor(t vm.MigrationToken) {
	if d.NumHooks() > 0 {
		if s := d.MigrationEpochs.ActiveForToken(t); s != nil {
			d.InvokeHook(sim.HookCtx{Domain: d, Pos: vm.HookMigrationEpoch, Item: *s})
		}
	}
}
