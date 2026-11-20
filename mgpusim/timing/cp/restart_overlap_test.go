package cp

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

// Admission-only test. Native GPU/PMC tests separately prove data and ACK flow.
func TestP9BRestartAdmission(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		t.Run(map[bool]string{false: "default_off", true: "enabled"}[overlap], func(t *testing.T) {
			c := gomock.NewController(t)
			defer c.Finish()
			pt := vm.NewPageTable(12)
			pt.Insert(vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			if err != nil {
				t.Fatal(err)
			}
			if m.RestartOverlapEnabled() {
				t.Fatal("enabled by default")
			}
			if overlap {
				if err = m.EnableRestartOverlap(); err != nil {
					t.Fatal(err)
				}
			}
			token, err := m.Begin(1, 4096, 2, "actual-parent", 0)
			if err != nil {
				t.Fatal(err)
			}
			pending := vm.Page{PID: 1, VAddr: 4096, PAddr: 12288, PageSize: 4096, DeviceID: 2, Valid: true, Unified: true}
			if err = m.Reserve(token, pending, 1); err != nil {
				t.Fatal(err)
			}
			port := NewMockPort(c)
			p := &CommandProcessor{MigrationEpochs: m, ToDriver: port}
			q := protocol.NewRDMARestartCmdFromDriver(0, nil, port)
			q.ID = "rdma-parent"
			q.Migration = &token
			// Before copy success, even opt-in restart must be rejected.
			port.EXPECT().Retrieve(sim.VTimeInSec(1)).Return(q)
			if p.beginEpochCommand(1, "rdma_restart", q) {
				t.Fatal("restart before copy")
			}
			for i, stage := range []string{"drained", "invalidated", "copy_started", "copy_complete"} {
				bytes := uint64(0)
				if stage == "copy_complete" {
					bytes = 4096
				}
				if err = m.Advance(token, stage, float64(i+2), bytes); err != nil {
					t.Fatal(err)
				}
			}
			wrong := *q
			stale := token
			stale.Epoch++
			wrong.Migration = &stale
			port.EXPECT().Retrieve(sim.VTimeInSec(6)).Return(&wrong)
			if p.beginEpochCommand(6, "rdma_restart", &wrong) {
				t.Fatal("stale restart")
			}
			if !overlap {
				port.EXPECT().Retrieve(sim.VTimeInSec(7)).Return(q)
				if p.beginEpochCommand(7, "rdma_restart", q) {
					t.Fatal("default changed")
				}
				if err = m.Advance(token, "gpu_restarted", 7, 0); err != nil {
					t.Fatal(err)
				}
			}
			if !p.beginEpochCommand(8, "rdma_restart", q) {
				t.Fatal("valid post-copy restart rejected")
			}
			port.EXPECT().Retrieve(sim.VTimeInSec(9)).Return(q)
			if p.beginEpochCommand(9, "rdma_restart", q) {
				t.Fatal("duplicate restart")
			}
			if m.Active().Committed.DeviceID != 1 {
				t.Fatal("admission published destination")
			}
		})
	}
}
