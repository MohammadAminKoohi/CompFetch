package dram

import "github.com/sarchlab/akita/v3/sim"

const HBMUtilizationWindow sim.VTimeInSec = 5e-6

type occupancySample struct {
	time  sim.VTimeInSec
	value float64
}

func (c *MemController) recordOccupancy(now sim.VTimeInSec) {
	capacity := c.queueCapacity
	if capacity <= 0 {
		capacity = 32
	}
	value := float64(len(c.inflightTransactions)) / float64(capacity)
	if value > 1 {
		value = 1
	}
	n := len(c.occupancy)
	if n == 0 || c.occupancy[n-1].value != value {
		c.occupancy = append(c.occupancy, occupancySample{now, value})
	}
	c.trimOccupancy(now)
}
func (c *MemController) trimOccupancy(now sim.VTimeInSec) {
	cut := now - HBMUtilizationWindow
	i := 0
	for i+1 < len(c.occupancy) && c.occupancy[i+1].time <= cut {
		i++
	}
	if i > 0 {
		c.occupancy = append([]occupancySample(nil), c.occupancy[i:]...)
	}
}

// GetHBMUtilization returns time-averaged normalized queue occupancy over 5 us.
// Idle simulation gaps contribute zero after the last completion.
func (c *MemController) GetHBMUtilization() float64 {
	return c.utilizationAt(c.Engine.CurrentTime())
}
func (c *MemController) utilizationAt(now sim.VTimeInSec) float64 {
	c.trimOccupancy(now)
	start := now - HBMUtilizationWindow
	var area float64
	for i, sample := range c.occupancy {
		left := sample.time
		if left < start {
			left = start
		}
		right := now
		if i+1 < len(c.occupancy) && c.occupancy[i+1].time < right {
			right = c.occupancy[i+1].time
		}
		if right > left {
			area += float64(right-left) * sample.value
		}
	}
	return area / float64(HBMUtilizationWindow)
}
