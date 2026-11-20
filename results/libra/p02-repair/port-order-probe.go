// Synthetic ordering diagnostic only. No simulator configuration is modified.
package main

import (
	"fmt"
	"github.com/sarchlab/akita/v3/sim"
)

type action struct {
	*sim.EventBase
	fn func()
}

func (a *action) Handle(sim.Event) error { a.fn(); return nil }
func main() {
	owner := sim.NewPortOwnerBase()
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("Port[%d]", i)
		owner.AddPort(name, sim.NewLimitNumMsgPort(nil, 1, name))
	}
	unique := map[string]bool{}
	for trial := 0; trial < 24; trial++ {
		engine := sim.NewSerialEngine()
		admit := []string{}
		handled := []string{}
		for _, p := range owner.Ports() {
			name := p.Name()
			admit = append(admit, name)
			a := &action{fn: func() { handled = append(handled, name) }}
			a.EventBase = sim.NewEventBase(10e-9, a)
			engine.Schedule(a)
		}
		if err := engine.Run(); err != nil {
			panic(err)
		}
		if len(handled) != 8 || engine.CurrentTime() != 10e-9 {
			panic("lost or mistimed synthetic event")
		}
		seen := map[string]bool{}
		for _, n := range handled {
			if seen[n] {
				panic("duplicate event")
			}
			seen[n] = true
		}
		unique[fmt.Sprint(handled)] = true
		fmt.Printf("trial=%d admit=%v handled=%v final_ns=10 completed=8\n", trial, admit, handled)
	}
	fmt.Printf("distinct_observed_orders=%d; map/heap observation is not proof of FIR timing causality\n", len(unique))
}
