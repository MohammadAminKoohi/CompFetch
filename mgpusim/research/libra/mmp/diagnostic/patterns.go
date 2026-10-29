package diagnostic

import (
	"fmt"
	"math/rand"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

// Pattern is an explicitly synthetic fixture, not a measured GPU trace.
type Pattern struct {
	Name   string
	Seed   *int64
	Events []mmp.Event
}

// Patterns fixes all sequences, interleavings and the irregular PRNG seed.
func Patterns() []Pattern {
	makePattern := func(name string, n int, f func(int) (mmp.Source, uint64)) Pattern {
		p := Pattern{Name: name, Events: []mmp.Event{}}
		for i := 0; i < n; i++ {
			s, v := f(i)
			p.Events = append(p.Events, mmp.Event{Source: s, Sequence: uint64(i + 1), RequestID: fmt.Sprintf("synthetic-%d", i+1), VPN: v})
		}
		return p
	}
	s := mmp.Source{GPU: 1, CU: 0, PID: 1}
	out := []Pattern{
		makePattern("A-sequential", 160, func(i int) (mmp.Source, uint64) { return s, uint64(100 + i) }),
		makePattern("B-stride16", 160, func(i int) (mmp.Source, uint64) { return s, uint64(100 + 16*i) }),
		makePattern("C-negative4", 48, func(i int) (mmp.Source, uint64) { return s, uint64(200 - 4*i) }),
		makePattern("D-multiple-regions", 288, func(i int) (mmp.Source, uint64) {
			r := i / 9
			k := i % 9
			switch k / 3 {
			case 0:
				return s, uint64(100 + r*3 + k%3)
			case 1:
				return s, uint64(1000 + r*6 + 2*(k%3))
			default:
				return s, uint64(2000 + r*48 + 16*(k%3))
			}
		}),
	}
	v := uint64(100)
	out = append(out, makePattern("E-alternating", 160, func(i int) (mmp.Source, uint64) {
		if i > 0 {
			v += []uint64{1, 4, 8}[(i-1)%3]
		}
		return s, v
	}))
	seed := int64(0x4c49425241)
	rng := rand.New(rand.NewSource(seed))
	random := makePattern("F-irregular-fixed-seed", 256, func(i int) (mmp.Source, uint64) { return s, uint64(100 + rng.Intn(4096)) })
	random.Seed = &seed
	out = append(out, random)
	out = append(out, makePattern("G-multiple-CUs", 160, func(i int) (mmp.Source, uint64) {
		x := s
		x.CU = i % 2
		if x.CU == 0 {
			return x, uint64(100 + i/2)
		}
		return x, uint64(1000 + 16*(i/2))
	}))
	out = append(out, makePattern("H-multiple-GPUs", 160, func(i int) (mmp.Source, uint64) { x := s; x.GPU = 1 + i%2; return x, uint64(100 + i/2) }))
	return out
}
