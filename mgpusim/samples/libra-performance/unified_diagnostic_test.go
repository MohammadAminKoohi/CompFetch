package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	"github.com/sarchlab/mgpusim/v3/timing/rob"
)

// Read-only test inspection of actual private queues. No unsafe access, queue
// removal, event injection, migration configuration or synthetic demand.
func p10bState(object interface{}) map[string]interface{} {
	v := reflect.ValueOf(object)
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	r := map[string]interface{}{}
	if v.Kind() != reflect.Struct {
		return r
	}
	for i := 0; i < v.NumField(); i++ {
		f, n := v.Field(i), v.Type().Field(i).Name
		switch f.Kind() {
		case reflect.Bool:
			r[n] = f.Bool()
		case reflect.Int, reflect.Int32, reflect.Int64:
			r[n] = f.Int()
		case reflect.Uint, reflect.Uint32, reflect.Uint64:
			r[n] = f.Uint()
		case reflect.Slice, reflect.Map:
			r[n+"_length"] = f.Len()
		case reflect.Ptr, reflect.Interface:
			if f.IsNil() {
				continue
			}
			x := f
			for x.Kind() == reflect.Ptr || x.Kind() == reflect.Interface {
				if x.IsNil() {
					break
				}
				x = x.Elem()
			}
			if x.Kind() == reflect.Struct {
				for _, field := range []string{"ID", "RespondTo", "VAddr", "PID"} {
					y := x.FieldByName(field)
					if !y.IsValid() {
						continue
					}
					if y.Kind() == reflect.String {
						r[n+"."+field] = y.String()
					}
					if y.Kind() == reflect.Uint64 {
						r[n+"."+field] = y.Uint()
					}
				}
			}
		}
	}
	return r
}

func p10bReflectTransaction(v reflect.Value) map[string]interface{} {
	r := map[string]interface{}{}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		n := v.Type().Field(i).Name
		for f.Kind() == reflect.Ptr || f.Kind() == reflect.Interface {
			if f.IsNil() {
				break
			}
			f = f.Elem()
		}
		if f.Kind() != reflect.Struct {
			continue
		}
		for _, key := range []string{"ID", "RespondTo", "Address", "VAddr"} {
			x := f.FieldByName(key)
			if x.IsValid() && x.Kind() == reflect.String {
				r[n+"."+key] = x.String()
			}
			if x.IsValid() && x.Kind() == reflect.Uint64 {
				r[n+"."+key] = x.Uint()
			}
		}
	}
	return r
}

func p10bDeep(v reflect.Value, depth int) interface{} {
	if !v.IsValid() {
		return nil
	}
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if depth == 0 {
		return v.Type().String()
	}
	switch v.Kind() {
	case reflect.Bool:
		return v.Bool()
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int32, reflect.Int64:
		return v.Int()
	case reflect.Uint, reflect.Uint32, reflect.Uint64:
		return v.Uint()
	case reflect.Slice, reflect.Array:
		x := []interface{}{}
		for i := 0; i < v.Len() && i < 3; i++ {
			x = append(x, p10bDeep(v.Index(i), depth-1))
		}
		return map[string]interface{}{"length": v.Len(), "first": x}
	case reflect.Map:
		return map[string]interface{}{"length": v.Len()}
	case reflect.Struct:
		x := map[string]interface{}{}
		for i := 0; i < v.NumField(); i++ {
			n := v.Type().Field(i).Name
			if n == "TickingComponent" || n == "cache" || n == "storage" || n == "mu" || n == "engine" {
				continue
			}
			x[n] = p10bDeep(v.Field(i), depth-1)
		}
		return x
	}
	return v.Kind().String()
}

func TestP10BUnifiedProgressDiagnostic(t *testing.T) {
	root := os.Getenv("LIBRA_P10B_DIAGNOSTIC")
	if root == "" {
		t.Skip("explicit diagnostic snapshot; no production behavior enabled")
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(wd, "../..")); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	for _, tc := range []struct {
		gpus    int
		unified bool
	}{{1, true}, {2, true}, {4, true}, {4, false}} {
		t.Run(fmt.Sprintf("gpu%d-unified%t", tc.gpus, tc.unified), func(t *testing.T) {
			dir := filepath.Join(root, fmt.Sprintf("gpu%d-unified%t", tc.gpus, tc.unified))
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			p := runner.MakeR9NanoBuilder().WithNumGPU(tc.gpus).WithLog2PageSize(12).Build()
			d := p.Driver
			c := d.Init()
			m := watch(p, c.ProcessID())
			ports := map[string]string{}
			for _, g := range p.GPUs {
				for _, x := range g.CUs {
					u := x.(*cu.ComputeUnit)
					for _, port := range []sim.Port{u.ToInstMem, u.ToScalarMem, u.ToVectorMem} {
						name := port.Name()
						port.AcceptHook(&hook{func(h sim.HookCtx) {
							if h.Pos == sim.HookPosPortMsgSend {
								if q, ok := h.Item.(mem.AccessReq); ok {
									ports[q.Meta().ID] = name
								}
							}
						}})
					}
				}
			}
			audit := attachCausalAudit(p, true, dir)
			pathEvents := []map[string]interface{}{}
			rb := p.GPUs[0].CUs[0].(*cu.ComputeUnit).InstMem.Component().(*rob.ReorderBuffer)
			for _, comp := range []sim.Component{rb, rb.BottomUnit.Component()} {
				for _, name := range []string{"Top", "Bottom", "Control"} {
					pt := comp.GetPortByName(name)
					pt.AcceptHook(&hook{func(h sim.HookCtx) {
						direction := ""
						if h.Pos == sim.HookPosPortMsgRecvd {
							direction = "recv"
						}
						if h.Pos == sim.HookPosPortMsgSend {
							direction = "send"
						}
						if h.Pos == sim.HookPosPortMsgRetrieve {
							direction = "retrieve"
						}
						if direction == "" {
							return
						}
						q := h.Item.(sim.Msg)
						pathEvents = append(pathEvents, map[string]interface{}{"time": p.Engine.CurrentTime(), "direction": direction, "type": fmt.Sprintf("%T", q), "port": pt.Name(), "id": q.Meta().ID, "send_time": q.Meta().SendTime, "state": p10bState(comp)})
					}})
				}
			}
			for _, port := range p.GPUs[0].CommandProcessor.AddressTranslators {
				at := port.Component()
				if at.Name() != "GPU[1].SA[0].L1IAddrTrans" {
					continue
				}
				for _, name := range []string{"Top", "Control"} {
					pt := at.GetPortByName(name)
					pt.AcceptHook(&hook{func(h sim.HookCtx) {
						if h.Pos != sim.HookPosPortMsgRetrieve {
							return
						}
						q := h.Item.(sim.Msg)
						r := map[string]interface{}{"time": p.Engine.CurrentTime(), "type": fmt.Sprintf("%T", q), "port": pt.Name(), "id": q.Meta().ID, "state": p10bState(at)}
						if x, ok := q.(*mem.ControlMsg); ok {
							r["restart"] = x.Restart
						}
						pathEvents = append(pathEvents, r)
					}})
				}
			}
			input := make([]float32, 256*256)
			for i := range input {
				input[i] = math.Float32frombits(uint32(i))
			}
			in, out, qs, parked, _ := prepareTransposeGPUs(d, c, input, 256, tc.gpus, tc.unified)
			d.TickLater(p.Engine.CurrentTime())
			err := p.RunChecked()
			for i, cmds := range parked {
				for _, cmd := range cmds {
					qs[i].Enqueue(cmd)
				}
			}
			d.TickLater(p.Engine.CurrentTime())
			if err == nil {
				err = p.RunChecked()
			}
			qstate := []map[string]interface{}{}
			pending := 0
			for _, q := range qs {
				n := q.NumCommand()
				pending += n
				qstate = append(qstate, map[string]interface{}{"gpu": q.GPUID, "running": q.IsRunning, "pending": n, "head": fmt.Sprintf("%T", q.Peek()), "command": p10bState(q.Peek())})
			}
			unresolved := map[string]interface{}{}
			pages := map[uint64]interface{}{}
			for id, r := range m.Requests {
				if r.Completions == 0 && r.ReplayedAs == "" {
					unresolved[id] = map[string]interface{}{"request": r, "source_port": ports[id]}
					p, b, ok := d.InspectBinding(c.ProcessID(), r.VA/4096*4096)
					pages[r.VA/4096] = map[string]interface{}{"page": p, "binding": b, "found": ok}
				}
			}
			nativeMMU := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
			gs := []interface{}{}
			for _, g := range p.GPUs {
				cus := map[string]interface{}{}
				for _, x := range g.CUs {
					u := x.(*cu.ComputeUnit)
					st := p10bState(u)
					if st["isPaused"] == true || len(u.InFlightInstFetch)+len(u.InFlightScalarMemAccess)+len(u.InFlightVectorMemAccess) > 0 {
						ids := []interface{}{}
						for _, info := range u.InFlightInstFetch {
							ids = append(ids, map[string]interface{}{"info_pointer": fmt.Sprintf("%p", info), "request_pointer": fmt.Sprintf("%p", info.Req), "request_id": info.Req.ID})
						}
						st["instruction_entries"] = ids
						shadow := reflect.ValueOf(u).Elem().FieldByName("shadowInFlightInstFetch")
						ptrs := []string{}
						for j := 0; j < shadow.Len(); j++ {
							ptrs = append(ptrs, fmt.Sprintf("0x%x", shadow.Index(j).Pointer()))
						}
						st["shadow_instruction_pointers"] = ptrs
						st["instruction_link_idle"] = sim.DirectPortIdle(u.ToInstMem)
						st["instruction_receiver"] = p10bState(u.InstMem.Component())
						if rb, ok := u.InstMem.Component().(*rob.ReorderBuffer); ok {
							st["below_ROB_name"] = rb.BottomUnit.Component().Name()
							st["below_ROB_state"] = p10bState(rb.BottomUnit.Component())
							cv := reflect.ValueOf(rb.BottomUnit.Component()).Elem()
							for _, field := range []string{"directoryStage", "postCoalesceTransactions", "mshr"} {
								st["cache_"+field] = p10bDeep(cv.FieldByName(field), 8)
							}
							list := reflect.ValueOf(rb).Elem().FieldByName("transactions").Elem()
							head := list.FieldByName("root").FieldByName("next")
							if !head.IsNil() {
								elem := head.Elem().FieldByName("Value")
								if !elem.IsNil() {
									st["ROB_head"] = p10bReflectTransaction(elem.Elem().Elem())
								}
							}
						}
						cus[u.Name()] = st
					}
				}
				dispatch := []interface{}{}
				for _, x := range g.CommandProcessor.Dispatchers {
					dispatch = append(dispatch, p10bState(x))
				}
				ats := map[string]interface{}{}
				for _, port := range g.CommandProcessor.AddressTranslators {
					st := p10bState(port.Component())
					if st["isFlushing"] == true || st["transactions_length"] != nil && st["transactions_length"] != 0 || st["inflightReqToBottom_length"] != nil && st["inflightReqToBottom_length"] != 0 {
						ats[port.Component().Name()] = st
					}
				}
				gs = append(gs, map[string]interface{}{"CP": p10bState(g.CommandProcessor), "dispatchers": dispatch, "RDMA": p10bState(g.RDMAEngine), "PMC": p10bState(g.PMC), "CUs": cus, "translators": ats})
			}
			write(dir, "quiescence.json", map[string]interface{}{"gpus": tc.gpus, "unified": tc.unified, "time_s": p.Engine.CurrentTime(), "error": fmt.Sprint(err), "queues": qstate, "kernels": m.Kernels, "unresolved_requests": unresolved, "affected_pages": pages, "driver": p10bState(d), "mmu": p10bState(nativeMMU), "gpu_state": gs, "input": d.InspectMemory(c, in), "output": d.InspectMemory(c, out)})
			audit.output.close() // Preserve even an intentionally incomplete native sequence.
			write(dir, "instruction-path.json", pathEvents)
			if err != nil || pending != 0 {
				t.Fatalf("actual native work incomplete: error=%v pending=%d", err, pending)
			}
			result := make([]float32, len(input))
			d.EnqueueMemCopyD2H(qs[len(qs)-1], result, out)
			d.TickLater(p.Engine.CurrentTime())
			if e := p.RunChecked(); e != nil {
				t.Fatal(e)
			}
			for row := 0; row < 256; row++ {
				for col := 0; col < 256; col++ {
					if math.Float32bits(result[row*256+col]) != uint32(col*256+row) {
						t.Fatal("CPU reference mismatch", row, col)
					}
				}
			}
			write(dir, "verified.json", map[string]interface{}{"cpu_values": len(result), "gpus": tc.gpus, "correct": true})
		})
	}
}
