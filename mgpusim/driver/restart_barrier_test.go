package driver

import (
	"fmt"
	"sort"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

// Isolates the driver's ACK contract over a real native reservation/authority.
// Passive peers do not prove copying; full GPU integration tests cover data.
func restartBarrierFixture(t *testing.T, overlap ...bool) (*Driver, vm.MigrationToken) {
	return restartBarrierFixtureGPUs(t, 2, overlap...)
}

func restartBarrierFixtureGPUs(t *testing.T, gpus int, overlap ...bool) (*Driver, vm.MigrationToken) {
	return restartBarrierFixtureGPUsInspect(t, gpus, nil, overlap...)
}
func restartBarrierFixtureGPUsInspect(t *testing.T, gpus int, pageIdle func(vm.MigrationToken) bool, overlap ...bool) (*Driver, vm.MigrationToken) {
	t.Helper()
	e := sim.NewSerialEngine()
	pt := vm.NewPageTable(12)
	d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).WithGlobalStorage(mem.NewStorage(9 * mem.GB)).Build("RestartDriver")
	peer := &epochPassive{sim.NewComponentBase("RestartPeers")}
	for gpu := 1; gpu <= gpus; gpu++ {
		name := fmt.Sprintf("GPU%d", gpu)
		d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, name), DeviceProperties{CUCount: 64, DRAMSize: 8192})
		d.RemotePMCPorts = append(d.RemotePMCPorts, sim.NewLimitNumMsgPort(peer, 16, name+".PMC"))
	}
	c := d.Init()
	va := d.AllocateUnifiedMemory(c, 4096)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(gpus))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.EnableMigrationEpochs(m); err != nil {
		t.Fatal(err)
	}
	if len(overlap) != 0 && overlap[0] {
		if err = m.EnableRestartOverlap(); err != nil {
			t.Fatal(err)
		}
	}
	if len(overlap) > 1 && overlap[1] {
		if err = m.EnablePhysicalQuiescence(func() bool { return true }); err != nil {
			t.Fatal(err)
		}
	}
	if len(overlap) > 3 && overlap[3] {
		if pageIdle == nil {
			pageIdle = func(vm.MigrationToken) bool { return true }
		}
		if m.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil || m.EnablePageSelective(pageIdle, func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
			t.Fatal("controlled page selection")
		}
	}
	if len(overlap) > 2 && overlap[2] {
		if err = m.EnableLifecycle(func(vm.MigrationToken) bool { return true }); err != nil {
			t.Fatal(err)
		}
		if err = m.EnableEarlyRestart(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }); err != nil {
			t.Fatal(err)
		}
	}
	token, err := m.Begin(c.pid, uint64(va), 2, "original-native-demand", 0)
	if err != nil {
		t.Fatal(err)
	}
	q := vm.NewPageMigrationReqToDriver(0, sim.NewLimitNumMsgPort(peer, 16, "MMUPeer"), d.mmuPort)
	q.ID = "native-driver-parent"
	q.Epoch = &token
	q.PID = c.pid
	q.PageSize = 4096
	q.CurrPageHostGPU = 1
	if err = m.BindProtocol(token, q.ID); err != nil {
		t.Fatal(err)
	}
	d.acceptEpochMigration(0, q)
	if d.MigrationError != nil || m.Active().Stage != "reserved" {
		t.Fatal("reservation", d.MigrationError, m.Active())
	}
	return d, token
}

func restartACK(d *Driver, token vm.MigrationToken, stage, id string, now sim.VTimeInSec) epochControl {
	port := d.epochState.expected[stage][id]
	var r epochControl
	switch stage {
	case "drain", "page_drain":
		r = protocol.NewRDMADrainRspToDriver(now, port, d.gpuPort)
	case "closure", "shootdown", "page_close", "page_flush":
		r = protocol.NewShootdownCompleteRsp(now, port, d.gpuPort)
	case "copy":
		r = protocol.NewPageMigrationRspToDriver(now, port, d.gpuPort)
	case "gpu_restart", "early_gpu_restart", "early_receivers":
		r = protocol.NewGPURestartRsp(now, port, d.gpuPort)
	case "rdma_restart", "early_rdma_restart":
		r = protocol.NewRDMARestartRspToDriver(now, port, d.gpuPort)
	default:
		panic(stage)
	}
	r.MigrationControlInfo().PageSelective = d.MigrationEpochs.PageSelectiveEnabled()
	r.MigrationControlInfo().Migration = &token
	r.MigrationControlInfo().RespondTo = id
	r.MigrationControlInfo().BeforeCopy = stage == "early_gpu_restart" || stage == "early_rdma_restart" || stage == "early_receivers"
	if stage == "early_receivers" {
		r.MigrationControlInfo().RestartPart = "receivers"
	}
	if stage == "early_gpu_restart" {
		r.MigrationControlInfo().RestartPart = "compute"
	}
	if stage == "copy" {
		r.MigrationControlInfo().Bytes = 4096
	}
	return r
}

func restartIDs(d *Driver, stage string) []string {
	var ids []string
	for id := range d.epochState.expected[stage] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func restartCompletePrefix(t *testing.T, d *Driver, token vm.MigrationToken) {
	t.Helper()
	for _, stage := range []string{"drain", "shootdown"} {
		for _, id := range restartIDs(d, stage) {
			d.processEpochACK(1, stage, restartACK(d, token, stage, id, 1))
		}
	}
	if len(d.migrationReqToSendToCP) != 1 {
		t.Fatal("copy not queued")
	}
	d.epochCopyIssued(2, d.migrationReqToSendToCP[0])
	for _, id := range restartIDs(d, "copy") {
		d.processEpochACK(3, "copy", restartACK(d, token, "copy", id, 3))
	}
	if d.MigrationEpochs.Active().Stage != "copy_complete" {
		t.Fatal("prefix incomplete", d.MigrationEpochs.Active())
	}
}

func TestP9BRestartFailureCannotCommit(t *testing.T) {
	d, token := restartBarrierFixture(t)
	restartCompletePrefix(t, d, token)
	ids := restartIDs(d, "gpu_restart")
	r := restartACK(d, token, "gpu_restart", ids[0], 4)
	r.MigrationControlInfo().Failure = "injected_restart_failure"
	d.processEpochACK(4, "gpu_restart", r)
	if d.MigrationError == nil || d.epochState.expected["gpu_restart"][ids[0]] == nil {
		t.Fatal("declared restart failure was accepted as a successful barrier")
	}
	// A later success for that same parent cannot revive a fail-stopped epoch.
	for _, id := range ids {
		d.processEpochACK(5, "gpu_restart", restartACK(d, token, "gpu_restart", id, 5))
	}
	p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if p.DeviceID != 1 || d.MigrationEpochs.Active().Stage != "copy_complete" || d.toSendToMMU != nil || !d.isCurrentlyHandlingMigrationReq || len(d.epochAllocator().MigrationReservations()) != 1 {
		t.Fatal("post-failure commit/release/resource cleanup", p, d.MigrationEpochs.Active())
	}
}

func TestP9BRestartJoinAllACKOrders(t *testing.T) {
	var orders [][]int
	var permutations func([]int, []int)
	permutations = func(prefix, rest []int) {
		if len(rest) == 0 {
			orders = append(orders, append([]int(nil), prefix...))
			return
		}
		for i, n := range rest {
			next := append([]int(nil), rest[:i]...)
			next = append(next, rest[i+1:]...)
			permutations(append(prefix, n), next)
		}
	}
	permutations(nil, []int{0, 1, 2, 3})
	for _, order := range orders {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			d, token := restartBarrierFixture(t, true)
			restartCompletePrefix(t, d, token)
			var replies []epochControl
			stages := []string{"gpu_restart", "gpu_restart", "rdma_restart", "rdma_restart"}
			for _, stage := range []string{"gpu_restart", "rdma_restart"} {
				ids := restartIDs(d, stage)
				if len(ids) != 2 {
					t.Fatal("both restart sets not submitted after full copy", stage, ids)
				}
				for _, id := range ids {
					replies = append(replies, restartACK(d, token, stage, id, 4))
				}
			}
			// Correct parent ID with a wrong epoch must not consume either set.
			bad := restartACK(d, token, "rdma_restart", restartIDs(d, "rdma_restart")[0], 4)
			wrong := token
			wrong.Epoch++
			bad.MigrationControlInfo().Migration = &wrong
			d.processEpochACK(4, "rdma_restart", bad)
			if d.numRDMARestartACK != 2 || d.MigrationError != nil {
				t.Fatal("wrong epoch consumed or poisoned current operation")
			}
			for i, n := range order {
				d.processEpochACK(sim.VTimeInSec(5+i), stages[n], replies[n])
				if i == 0 {
					before := d.RejectedMigrationACKs
					d.processEpochACK(5, stages[n], replies[n])
					if d.RejectedMigrationACKs != before+1 {
						t.Fatal("duplicate was not rejected")
					}
				}
				p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
				if i < 3 {
					if p.DeviceID != 1 || d.toSendToMMU != nil || d.MigrationEpochs.Active().Stage == "committed" {
						t.Fatal("join released before every real ACK", order, i, p)
					}
				} else if p.DeviceID != 2 || !p.IsPinned || d.toSendToMMU == nil || d.MigrationError != nil {
					t.Fatal("complete sets did not commit", order, p, d.MigrationError)
				}
			}
			if _, err := d.MigrationEpochs.Finish(token, 9); err != nil {
				t.Fatal(err)
			}
			if d.MigrationEpochs.EnableRestartOverlap() == nil {
				t.Fatal("after-use configuration admitted")
			}
		})
	}
}

func TestP9BRestartOverlapMissingACKAndFailure(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(fmt.Sprint("failure=", failure), func(t *testing.T) {
			d, token := restartBarrierFixture(t, true)
			restartCompletePrefix(t, d, token)
			ids := restartIDs(d, "rdma_restart")
			if failure {
				r := restartACK(d, token, "rdma_restart", ids[0], 4)
				r.MigrationControlInfo().Failure = "injected_rdma_restart_failure"
				d.processEpochACK(4, "rdma_restart", r)
			}
			for _, id := range restartIDs(d, "gpu_restart") {
				d.processEpochACK(5, "gpu_restart", restartACK(d, token, "gpu_restart", id, 5))
			}
			d.processEpochACK(6, "rdma_restart", restartACK(d, token, "rdma_restart", ids[1], 6))
			p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
			if p.DeviceID != 1 || d.toSendToMMU != nil || d.MigrationEpochs.CheckQuiescent() == nil || len(d.epochAllocator().MigrationReservations()) != 1 {
				t.Fatal("missing/failed ACK released or freed state", p)
			}
			if failure && d.MigrationError == nil {
				t.Fatal("declared failure did not latch")
			}
		})
	}
}
