package main

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// Read-only accepted-request boundary counters. Outstanding is NOT an internal
// queue occupancy or a utilization measurement. Hooks never schedule events.
type serviceProfile struct {
	Completed, ReadBytes, WriteBytes uint64
	SumNS, MaxNS, OutstandingAreaNS  float64
	MaxOutstanding                   int
	LatencyHistogram                 map[uint64]uint64  // floor(ns), exact histogram, not samples
	Pending                          map[string]float64 `json:"-"`
	lastNS                           float64
}

func (s *serviceProfile) update(now float64) {
	s.OutstandingAreaNS += float64(len(s.Pending)) * (now - s.lastNS)
	s.lastNS = now
}
func (s *serviceProfile) accept(id string, bytes uint64, write bool, now float64) {
	s.update(now)
	require(s.Pending[id] == 0, "duplicate accepted physical request")
	s.Pending[id] = now
	if write {
		s.WriteBytes += bytes
	} else {
		s.ReadBytes += bytes
	}
	if len(s.Pending) > s.MaxOutstanding {
		s.MaxOutstanding = len(s.Pending)
	}
}
func (s *serviceProfile) complete(id string, now float64) {
	s.update(now)
	begin, ok := s.Pending[id]
	require(ok, "uncorrelated physical service response")
	delete(s.Pending, id)
	lat := now - begin
	s.Completed++
	s.SumNS += lat
	if lat > s.MaxNS {
		s.MaxNS = lat
	}
	s.LatencyHistogram[uint64(lat+0.0001)]++
}
func attachMemoryProfile(p *runner.Platform, enabled bool) map[string]*serviceProfile {
	if !enabled {
		return nil
	}
	result := map[string]*serviceProfile{}
	attach := func(port sim.Port, remote bool) {
		s := &serviceProfile{Pending: map[string]float64{}, LatencyHistogram: map[uint64]uint64{}}
		result[port.Name()] = s
		port.AcceptHook(&hook{func(h sim.HookCtx) {
			now := float64(p.Engine.CurrentTime()) * 1e9
			// DRAM acceptance -> response send; network remote send ->
			// returned response retrieval (includes transport and owner cache).
			requestPos, responsePos := sim.HookPosPortMsgRetrieve, sim.HookPosPortMsgSend
			if remote {
				requestPos, responsePos = responsePos, requestPos
			}
			if h.Pos == requestPos {
				if q, ok := h.Item.(mem.AccessReq); ok {
					_, write := q.(*mem.WriteReq)
					s.accept(q.Meta().ID, q.GetByteSize(), write, now)
				}
			}
			if h.Pos == responsePos {
				if q, ok := h.Item.(mem.AccessRsp); ok {
					s.complete(q.GetRspTo(), now)
				}
			}
		}})
	}
	for _, g := range p.GPUs {
		for _, m := range g.MemControllers {
			attach(m.(sim.PortOwner).GetPortByName("Top"), false)
		}
		attach(g.RDMAEngine.ToOutside, true)
	}
	return result
}
