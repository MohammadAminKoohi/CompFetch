package replay

import (
	"fmt"
	"math"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

type forecast struct {
	Epoch              uint64    `json:"process_epoch"`
	Event              mmp.Event `json:"event"`
	Model              string    `json:"model"`
	Candidates         []uint64  `json:"candidates"`
	Invalid            uint64    `json:"invalid_attempts"`
	InternalDuplicates uint64    `json:"internal_duplicates"`
}
type lastStride struct {
	vpn    uint64
	stride int64
	valid  bool
}
type lifeKey struct{ pid, epoch uint64 }
type scorer struct {
	epochs            map[uint64]uint64
	observationEpochs []uint64
	ends              map[lifeKey]mmp.Cause
	cfg               Config
	last              map[mmp.Source]lastStride
	observations      []mmp.Event
	forecasts         []forecast
}

func newScorer(c Config) *scorer {
	return &scorer{cfg: c, last: map[mmp.Source]lastStride{}, epochs: map[uint64]uint64{}, ends: map[lifeKey]mmp.Cause{}}
}
func (s *scorer) observe(e mmp.Event) {
	s.epochs[e.PID] = s.epochs[e.PID]
	s.observationEpochs = append(s.observationEpochs, s.epochs[e.PID])
	v := lastStride{vpn: e.VPN}
	if old, ok := s.last[e.Source]; ok {
		if e.VPN >= old.vpn && e.VPN-old.vpn <= 31 {
			v.stride = int64(e.VPN - old.vpn)
			v.valid = true
		} else if e.VPN < old.vpn && old.vpn-e.VPN <= 32 {
			v.stride = -int64(old.vpn - e.VPN)
			v.valid = true
		}
	}
	s.last[e.Source] = v
	s.observations = append(s.observations, e)
}
func (s *scorer) trigger(p mmp.Prediction) {
	if p.Suppressed {
		return
	}
	for _, model := range []string{"libra", "next_page", "single_stride"} {
		s.epochs[p.PID] = s.epochs[p.PID]
		f := forecast{Epoch: s.epochs[p.PID], Event: p.Event, Model: model, Candidates: []uint64{}}
		if model == "libra" {
			for _, c := range p.Candidates {
				f.Candidates = append(f.Candidates, c.VPN)
			}
			f.Invalid = p.Invalid
			f.InternalDuplicates = p.Duplicates
		} else {
			stride := int64(1)
			valid := true
			if model == "single_stride" {
				v := s.last[p.Source]
				stride = v.stride
				valid = v.valid
			}
			if valid && stride != 0 {
				v := p.VPN
				for i := 0; i < s.cfg.Budget; i++ {
					if stride > 0 {
						d := uint64(stride)
						if v > (1<<36)-1-d {
							f.Invalid += uint64(s.cfg.Budget - i)
							break
						}
						v += d
					} else {
						d := uint64(-stride)
						if v < d {
							f.Invalid += uint64(s.cfg.Budget - i)
							break
						}
						v -= d
					}
					f.Candidates = append(f.Candidates, v)
				}
			}
		}
		s.forecasts = append(s.forecasts, f)
	}
}

// Score is a unique candidate-episode diagnostic, never prefetch accuracy.
type Score struct {
	Offered, UniqueEpisodes, RepeatedOverlaps, Scored, Hits, NeverUsed, Censored, AlreadySeen, InvalidAttempts, InternalDuplicates uint64
	FutureHitFraction                                                                                                              *float64       `json:"future_hit_fraction"`
	Wilson95                                                                                                                       *[2]float64    `json:"wilson95_descriptive"`
	Depth                                                                                                                          map[int]uint64 `json:"depth_distribution"`
}

// Episode retains exact issue identity and separate post-hoc scoring fields.
type Episode struct {
	Epoch          uint64
	Model          string
	Event          mmp.Event
	VPN            uint64
	EndSequence    *uint64
	WindowDeadline *float64
	Hit            bool
	Censored       bool
	Repeated       bool
	AlreadySeen    bool
}
type episodeKey struct {
	epoch uint64
	pid   uint64
	gpu   int
	vpn   uint64
}

func (s *scorer) finish(endTime float64) (map[string]Score, []Episode, error) {
	result := map[string]Score{}
	episodes := []Episode{}
	for _, name := range []string{"libra", "next_page", "single_stride"} {
		m := Score{Depth: map[int]uint64{}}
		type lifetime struct {
			sequence uint64
			deadline float64
		}
		active := map[episodeKey]lifetime{}
		for _, f := range s.forecasts {
			if f.Model != name {
				continue
			}
			m.Depth[len(f.Candidates)]++
			m.InvalidAttempts += f.Invalid
			m.InternalDuplicates += f.InternalDuplicates
			for _, vpn := range f.Candidates {
				m.Offered++
				key := episodeKey{f.Epoch, f.Event.PID, f.Event.GPU, vpn}
				ep := Episode{Epoch: f.Epoch, Model: name, Event: f.Event, VPN: vpn}
				if end, ok := active[key]; ok && f.Event.Sequence < end.sequence && (s.cfg.FutureTime == 0 || f.Event.TimeS < end.deadline) {
					m.RepeatedOverlaps++
					ep.Repeated = true
					if end.sequence != math.MaxUint64 {
						ep.EndSequence = ptr(end.sequence)
					}
					if s.cfg.FutureTime > 0 {
						ep.WindowDeadline = ptr(end.deadline)
					}
					episodes = append(episodes, ep)
					continue
				}
				m.UniqueEpisodes++
				n := 0
				full := false
				end := uint64(math.MaxUint64)
				firstHit := uint64(0)
				for index, e := range s.observations {
					if s.observationEpochs[index] != f.Epoch {
						continue
					}
					if e.PID != f.Event.PID || e.GPU != f.Event.GPU {
						continue
					}
					if e.Sequence <= f.Event.Sequence {
						if e.VPN == vpn {
							ep.AlreadySeen = true
						}
						continue
					}
					if s.cfg.FutureTime > 0 && e.TimeS > f.Event.TimeS+s.cfg.FutureTime {
						full = true
						end = e.Sequence
						break
					}
					n++
					if e.VPN == vpn && firstHit == 0 {
						firstHit = e.Sequence
					}
					end = e.Sequence
					if n == s.cfg.FutureWindow {
						full = true
						break
					}
				}
				scopeEnd := endTime
				if boundary, ok := s.ends[lifeKey{f.Event.PID, f.Epoch}]; ok && boundary.TimeS < scopeEnd {
					scopeEnd = boundary.TimeS
				}
				if s.cfg.FutureTime > 0 && scopeEnd >= f.Event.TimeS+s.cfg.FutureTime {
					full = true
				}
				ep.Censored = !full
				ep.Hit = firstHit > 0
				if firstHit > 0 {
					ep.EndSequence = ptr(firstHit)
				} else if n == s.cfg.FutureWindow {
					ep.EndSequence = ptr(end)
				}
				if s.cfg.FutureTime > 0 {
					ep.WindowDeadline = ptr(f.Event.TimeS + s.cfg.FutureTime)
				}
				// A used episode closes at first use even if the remaining window is censored.
				// Unused incomplete episodes remain unresolved through end-of-trace.
				if firstHit > 0 {
					active[key] = lifetime{firstHit, f.Event.TimeS + s.cfg.FutureTime}
				} else if full {
					// Without an event-complete window, elapsed time ends the
					// episode at its deadline, not the last earlier observation.
					if n < s.cfg.FutureWindow && s.cfg.FutureTime > 0 {
						end = math.MaxUint64
					}
					active[key] = lifetime{end, f.Event.TimeS + s.cfg.FutureTime}
				} else {
					active[key] = lifetime{math.MaxUint64, f.Event.TimeS + s.cfg.FutureTime}
				}
				if ep.AlreadySeen {
					m.AlreadySeen++
				}
				if ep.Censored {
					m.Censored++
				} else {
					m.Scored++
					if ep.Hit {
						m.Hits++
					} else {
						m.NeverUsed++
					}
				}
				episodes = append(episodes, ep)
			}
		}
		if m.Offered != m.UniqueEpisodes+m.RepeatedOverlaps || m.UniqueEpisodes != m.Scored+m.Censored || m.Scored != m.Hits+m.NeverUsed {
			return nil, nil, fmt.Errorf("scoring conservation failure")
		}
		if m.Scored > 0 {
			p := float64(m.Hits) / float64(m.Scored)
			m.FutureHitFraction = &p
			n := float64(m.Scored)
			z := 1.959963984540054
			d := 1 + z*z/n
			center := (p + z*z/(2*n)) / d
			radius := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n)) / d
			ci := [2]float64{math.Max(0, center-radius), math.Min(1, center+radius)}
			m.Wilson95 = &ci
		}
		result[name] = m
	}
	return result, episodes, nil
}

// resetProcess closes a diagnostic lifetime without rewriting authentic events.
// Baseline stride history and unresolved scoring windows cannot cross it.
func (s *scorer) resetProcess(pid uint64, c mmp.Cause) {
	s.ends[lifeKey{pid, s.epochs[pid]}] = c
	s.epochs[pid]++
	for key := range s.last {
		if key.PID == pid {
			delete(s.last, key)
		}
	}
}
