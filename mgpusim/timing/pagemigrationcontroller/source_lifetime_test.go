package pagemigrationcontroller

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

type lifetimeRoutes map[uint64]sim.Port

func (r lifetimeRoutes) Find(a uint64) sim.Port { return r[a/4096*4096] }

// Component admission test with real ports/queues; full DRAM/copy/reuse is tested
// separately in research/libra. No mock completion certifies retirement here.
func TestP9JSourceLifetimeAdmission(t *testing.T) {
	for _, bad := range []string{"stale", "birth", "version", "epoch", "source", "destination", "wrong_port", "address", "duplicate", "duplicate_new_id", "duplicate_new_address", "pid", "request", "missing", "size", "overflow"} {
		t.Run(bad, func(t *testing.T) {
			engine := sim.NewSerialEngine()
			source := NewPageMigrationController("Source", engine, nil, nil)
			dest := NewPageMigrationController("Destination", engine, nil, nil)
			sink := sim.NewLimitNumMsgPort(nil, 8, "Memory")
			source.MemCtrlFinder = &mem.SingleLowModuleFinder{LowModule: sink}
			source.RemotePMCAddressTable = lifetimeRoutes{4096: source.remotePort, 20480: dest.remotePort}
			pt := vm.NewPageTable(12)
			page := vm.Page{PID: 1, VAddr: 4096, PAddr: 4096, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true}
			pt.Insert(page)
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			if err != nil {
				t.Fatal(err)
			}
			source.Epochs = m
			token, err := m.Begin(1, 4096, 2, "real-native-operation", 0)
			if err != nil {
				t.Fatal(err)
			}
			pending := page
			pending.PAddr = 20480
			pending.DeviceID = 2
			if err = m.Reserve(token, pending, 1); err != nil {
				t.Fatal(err)
			}
			for i, s := range []string{"drained", "invalidated", "copy_started"} {
				if err = m.Advance(token, s, float64(i+2), 0); err != nil {
					t.Fatal(err)
				}
			}
			r := DataPullReqBuilder{}.WithSrc(dest.remotePort).WithDst(source.remotePort).WithReadFromPhyAddress(4096).WithDataTransferSize(64).Build()
			v := token
			r.Migration = &v
			if bad == "duplicate" || bad == "duplicate_new_id" || bad == "duplicate_new_address" {
				if source.remotePort.Recv(r) != nil {
					t.Fatal("receive")
				}
				source.handleDataPullReq(4, r)
				source.processReadPageReqFromAnotherPMC(4)
				if len(source.toSendLocalMemPort) != 1 {
					t.Fatal("current pull lost")
				}
				if bad == "duplicate_new_id" {
					r.ID = sim.GetIDGenerator().Generate()
				}
				if bad == "duplicate_new_address" {
					r.ToReadFromPhyAddress += 64
				}
			} else {
				switch bad {
				case "stale":
					m.Advance(token, "copy_complete", 5, 4096)
				case "pid":
					v.PID++
				case "request":
					v.RequestID = "wrong-native-operation"
				case "missing":
					r.Migration = nil
				case "size":
					r.DataTransferSize = 128
				case "overflow":
					r.ToReadFromPhyAddress = ^uint64(0)
				case "birth":
					v.Allocation++
				case "version":
					v.Mapping++
				case "epoch":
					v.Epoch++
				case "source":
					v.SourceGPU = 2
				case "destination":
					v.DestinationGPU = 1
				case "wrong_port":
					r.Src = source.remotePort
				case "address":
					r.ToReadFromPhyAddress = 8192
				}
			}
			before := len(source.toSendLocalMemPort)
			if source.remotePort.Recv(r) != nil {
				t.Fatal("receive")
			}
			source.handleDataPullReq(5, r)
			source.processReadPageReqFromAnotherPMC(5)
			if len(source.toSendLocalMemPort) != before {
				t.Fatal("invalid or duplicate lifetime initiated a physical read")
			}
		})
	}
}
