// Run from mgpusim/: go run ../docs/research-guide/examples/event-v3/main.go
package main

import (
	"fmt"

	"github.com/sarchlab/akita/v3/sim"
)

type printer struct{}

func (*printer) Handle(e sim.Event) error {
	fmt.Printf("event at %.0f ns\n", float64(e.Time())*1e9)
	return nil
}

func main() {
	engine := sim.NewSerialEngine()
	handler := &printer{}
	engine.Schedule(sim.NewEventBase(3e-9, handler))
	engine.Schedule(sim.NewEventBase(1e-9, handler))
	if err := engine.Run(); err != nil {
		panic(err)
	}
	engine.Finished()
}
