package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

// Pilot-only observation, not a service, scheduler, counter or policy. Legacy
// control messages often lack IDs/correlation; nil preserves that limitation.
type causalRecord struct {
	PageSelective                          bool    `json:"page_selective,omitempty"`
	ProducerClosure                        bool    `json:"producer_closure,omitempty"`
	BeforeCopy                             bool    `json:"before_copy,omitempty"`
	RestartPart                            string  `json:"restart_part,omitempty"`
	Version                                int     `json:"schema_version"`
	Record                                 uint64  `json:"record_id"`
	TimeS                                  float64 `json:"sim_time_s"`
	Scope, Direction, Type, Port, Src, Dst string
	ID, RespondTo                          *string
	GPU                                    *int
	PID                                    *vm.PID
	VAddrs                                 []uint64
	Epoch                                  *vm.MigrationToken
	AccessingGPUs                          []uint64
	ReadPA, WritePA, PageBytes             *uint64
}
type causalAudit struct {
	p               *runner.Platform
	output          *compressed
	enc             *json.Encoder
	records         uint64
	limit           uint64
	err             error
	migrating       bool // observation filter only, never authorizes a simulator action.
	restarts        map[int]bool
	restartsSent    int
	gpuRestarts     map[int]bool
	gpuRestartsSent int
}

func causalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func attachCausalAudit(p *runner.Platform, enabled bool, out string) *causalAudit {
	if !enabled {
		return nil
	}
	a := &causalAudit{p: p, output: output(out, "causal"), limit: 250000}
	if len(p.GPUs) == 4 {
		a.limit = 2000000
	} // bounded four-GPU/two-pair64-page pilot, host records only.
	a.enc = json.NewEncoder(a.output.z)
	attach := func(port sim.Port, scope string, gpu int) {
		port.AcceptHook(&hook{func(h sim.HookCtx) {
			direction := ""
			if h.Pos == sim.HookPosPortMsgSend {
				direction = "send"
			}
			if h.Pos == sim.HookPosPortMsgRetrieve {
				direction = "retrieve"
			}
			if direction == "" {
				return
			}
			m, ok := h.Item.(sim.Msg)
			if !ok {
				return
			}
			r := causalRecord{Scope: scope, Direction: direction, Type: fmt.Sprintf("%T", m), Port: port.Name(), ID: causalString(m.Meta().ID)}
			if m.Meta().Src != nil {
				r.Src = m.Meta().Src.Name()
			}
			if m.Meta().Dst != nil {
				r.Dst = m.Meta().Dst.Name()
			}
			if gpu > 0 {
				g := gpu
				r.GPU = &g
			} else {
				for i, g := range p.GPUs {
					if m.Meta().Src == g.CommandProcessor.ToDriver || m.Meta().Dst == g.CommandProcessor.ToDriver {
						id := i + 1
						r.GPU = &id
						break
					}
				}
			}
			if v, ok := m.(interface {
				MigrationControlInfo() *protocol.MigrationControl
			}); ok {
				r.PageSelective = v.MigrationControlInfo().PageSelective
				r.ProducerClosure = v.MigrationControlInfo().ProducerClosure
				r.BeforeCopy = v.MigrationControlInfo().BeforeCopy
				r.RestartPart = v.MigrationControlInfo().RestartPart
				r.Epoch = v.MigrationControlInfo().Migration
				r.RespondTo = causalString(v.MigrationControlInfo().RespondTo)
			}
			if v, ok := m.(sim.Rsp); ok {
				r.RespondTo = causalString(v.GetRspTo())
			}
			switch v := m.(type) {
			case *vm.PageMigrationReqToDriver:
				if scope == "driver_mmu" && direction == "retrieve" {
					a.migrating = true
					a.restarts = map[int]bool{}
					a.restartsSent = 0
					a.gpuRestarts = map[int]bool{}
					a.gpuRestartsSent = 0
				}
				r.PID = &v.PID
				r.Epoch = v.Epoch
				r.AccessingGPUs = v.CurrAccessingGPUs
				r.PageBytes = &v.PageSize
				if v.Epoch != nil {
					r.VAddrs = []uint64{v.Epoch.VAddr}
				} else if v.MigrationInfo != nil {
					var keys []uint64
					for g := range v.MigrationInfo.GPUReqToVAddrMap {
						keys = append(keys, g)
					}
					sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
					for _, g := range keys {
						r.VAddrs = append(r.VAddrs, v.MigrationInfo.GPUReqToVAddrMap[g]...)
					}
				}
			case *vm.PageMigrationRspFromDriver:
				r.VAddrs = v.VAddr
				r.Epoch = v.Epoch
				r.RespondTo = causalString(v.RespondTo)
				if p.MigrationEpochs != nil && p.MigrationEpochs.PageSelectiveEnabled() {
					active := p.MigrationEpochs.Active()
					if v.Epoch == nil || active == nil || active.Token != *v.Epoch || active.ProtocolRequestID != v.RespondTo || v.Fault == "" && (active.Stage != "committed" || !active.SourceRetired || !active.SourceReleased || active.Bytes != 4096) {
						a.err = fmt.Errorf("invalid page-selective terminal audit identity/lifetime")
					} else {
						a.migrating = false
					}
				}
				if v.Fault != "" || (p.MigrationEpochs != nil && p.MigrationEpochs.EarlyRestartEnabled()) {
					a.migrating = false
				}
			case *protocol.ShootDownCommand:
				r.PID = &v.PID
				r.VAddrs = v.VAddr
			case *protocol.PageMigrationReqToCP:
				r.ReadPA = &v.ToReadFromPhysicalAddress
				r.WritePA = &v.ToWriteToPhysicalAddress
				r.PageBytes = &v.PageSize
			case *pagemigrationcontroller.PageMigrationReqToPMC:
				r.Epoch = v.Migration
				r.ReadPA = &v.ToReadFromPhysicalAddress
				r.WritePA = &v.ToWriteToPhysicalAddress
				r.PageBytes = &v.PageSize
			case *pagemigrationcontroller.PageMigrationRspFromPMC:
				r.Epoch = v.Migration
				r.RespondTo = causalString(v.RespondTo)
				r.PageBytes = &v.Bytes
			case *cache.FlushReq:
				r.Epoch = v.PageScope
			case *tlb.FlushReq:
				r.Epoch = v.PageScope
			case *cache.FlushRsp:
				r.RespondTo = causalString(v.RspTo)
			case *cache.RestartRsp:
				r.RespondTo = causalString(v.RspTo)
			case *tlb.FlushRsp:
				r.RespondTo = causalString(v.RespondTo)
			case *tlb.RestartRsp:
				r.RespondTo = causalString(v.RespondTo)
			case *protocol.CUPipelineFlushRsp:
				r.RespondTo = causalString(v.RespondTo)
			case *protocol.CUPipelineRestartRsp:
				r.RespondTo = causalString(v.RespondTo)
			case *mem.ControlMsg:
				r.RespondTo = causalString(v.RespondTo)
			case *protocol.RDMARestartCmdFromDriver:
				if direction == "send" && scope == "driver_gpu" && r.GPU != nil && a.migrating {
					a.restarts[*r.GPU] = true
					a.restartsSent++
				}
			case *protocol.RDMARestartRspToDriver:
				if direction == "retrieve" && scope == "driver_gpu" && r.GPU != nil && a.migrating {
					delete(a.restarts, *r.GPU)
				}
			case *protocol.GPURestartReq:
				if direction == "send" && scope == "driver_gpu" && r.GPU != nil && a.migrating {
					a.gpuRestarts[*r.GPU] = true
					a.gpuRestartsSent++
				}
			case *protocol.GPURestartRsp:
				if direction == "retrieve" && scope == "driver_gpu" && r.GPU != nil && a.migrating {
					delete(a.gpuRestarts, *r.GPU)
				}
			}
			// Early mode has separate receiver and compute joins; a receiver ACK
			// is not the end of the copy. Its real driver response ends capture.
			// Either domain may finish first in global/stock mode.
			if (p.MigrationEpochs == nil || !p.MigrationEpochs.EarlyRestartEnabled()) && a.migrating && a.restartsSent == len(p.GPUs) && len(a.restarts) == 0 && a.gpuRestartsSent > 0 && len(a.gpuRestarts) == 0 {
				a.migrating = false
			}
			// Regular D2H verification flushes produce much more traffic than
			// migrations. Driver boundaries remain complete; child detail is
			// needed only while a real migration is observed to be active.
			if strings.HasPrefix(scope, "cp_") && !a.migrating {
				return
			}
			a.emit(r)
		}})
	}
	attach(p.Driver.GetPortByName("GPU"), "driver_gpu", 0)
	attach(p.Driver.GetPortByName("MMU"), "driver_mmu", 0)
	for i, g := range p.GPUs {
		cp := g.CommandProcessor
		attach(cp.ToCUs, "cp_cu", i+1)
		attach(cp.ToAddressTranslators, "cp_at", i+1)
		attach(cp.ToCaches, "cp_cache", i+1)
		attach(cp.ToTLBs, "cp_tlb", i+1)
		attach(cp.ToPMC, "cp_pmc", i+1)
	}
	return a
}
func (a *causalAudit) emit(r causalRecord) {
	if a == nil || a.err != nil {
		return
	}
	if a.records >= a.limit {
		a.err = fmt.Errorf("causal control audit record bound exceeded")
		return
	}
	a.records++
	r.Version = 1
	r.Record = a.records
	r.TimeS = float64(a.p.Engine.CurrentTime())
	a.err = a.enc.Encode(r)
}
func (a *causalAudit) finish() map[string]interface{} {
	if a == nil {
		return nil
	}
	a.output.close()
	if a.migrating && a.err == nil {
		a.err = fmt.Errorf("incomplete native control audit sequence")
	}
	must(a.err)
	return map[string]interface{}{"records": a.records, "complete": true, "scheduled_events": 0, "classification": "read_only_simulator_control_messages_not_fault_or_counter_events"}
}
