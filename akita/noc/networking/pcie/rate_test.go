package pcie

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

type rateProbe struct {
	*sim.TickingComponent
	port        sim.Port
	dst         sim.Port
	left        int
	seen        map[string]bool
	first, last sim.VTimeInSec
}

func (p *rateProbe) Tick(now sim.VTimeInSec) bool {
	progress := false
	if p.left > 0 {
		q := mem.WriteReqBuilder{}.WithSrc(p.port).WithDst(p.dst).WithPID(1).WithData(bytes.Repeat([]byte{37}, 64)).Build()
		q.SendTime = now
		if p.port.Send(q) == nil {
			p.left--
			progress = true
		}
	}
	if msg := p.port.Retrieve(now); msg != nil {
		q := msg.(*mem.WriteReq)
		if p.seen[q.ID] || !bytes.Equal(q.Data, bytes.Repeat([]byte{37}, 64)) {
			panic("corrupt or duplicated network payload")
		}
		p.seen[q.ID] = true
		if p.first == 0 {
			p.first = now
		}
		p.last = now
		progress = true
	}
	return progress
}
func probe(e sim.Engine, name string, n int) *rateProbe {
	p := &rateProbe{left: n, seen: map[string]bool{}}
	p.TickingComponent = sim.NewTickingComponent(name, e, sim.GHz, p)
	p.port = sim.NewLimitNumMsgPort(p, 16, name+".Port")
	return p
}

func transfer(t *testing.T, cycles, n int, nominal uint64) (float64, float64) {
	t.Helper()
	e := sim.NewSerialEngine()
	cpu := probe(e, "CPU", 0)
	src := probe(e, "Src", n)
	dst := probe(e, "Dst", 0)
	src.dst = dst.port
	c := NewConnector().WithEngine(e).WithVersion(3, 16).WithRateLimitedLinks(cycles)
	if nominal != 0 {
		c.WithBandwidth(nominal)
	}
	c.CreateNetwork("PCIe")
	root := c.AddRootComplex([]sim.Port{cpu.port})
	sw := c.AddSwitch(root)
	c.PlugInDevice(sw, []sim.Port{src.port})
	c.PlugInDevice(sw, []sim.Port{dst.port})
	c.EstablishRoute()
	src.TickLater(0)
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if src.left != 0 || len(dst.seen) != n {
		t.Fatal("lost network messages", src.left, len(dst.seen), n)
	}
	return float64(dst.last) * 1e9, float64(dst.last-dst.first) * 1e9
}

func TestP8URealLinkSerialization(t *testing.T) {
	for _, n := range []int{1, 64, 1024} {
		base, span := transfer(t, 0, n, 0)
		nominal, nomspan := transfer(t, 0, n, 1<<30)
		// A service cycle is a real channel clock, not a multiplier of
		// endpoint admission stalls. Once endpoints wake at free admission,
		// two cycles gives half throughput and four gives quarter throughput.
		limited, limitedSpan := transfer(t, 2, n, 0)
		quarter, quarterSpan := transfer(t, 4, n, 0)
		if base != nominal || span != nomspan {
			t.Fatal("nominal unused bandwidth unexpectedly changed timing")
		}
		if limited <= base || quarter <= limited {
			t.Fatal("rate-limited link did not change transfer timing")
		}
		t.Logf("calibration: n=%d baseline_span_ns=%.0f reduced_span_ns=%.0f", n, span, limitedSpan)
		if n == 1024 {
			ratio := span / limitedSpan
			if ratio < 0.4 || ratio > 0.6 {
				t.Fatal("predeclared half-throughput wire target not achieved", ratio)
			}
			quarterRatio := span / quarterSpan
			if quarterRatio < 0.2 || quarterRatio > 0.3 {
				t.Fatal("quarter-throughput wire target not achieved", quarterRatio)
			}
		}
		t.Logf("payload_bytes=%d default_end_ns=%.0f reduced_end_ns=%.0f default_burst_ns=%.0f reduced_burst_ns=%.0f", n*64, base, limited, span, limitedSpan)
	}
}
