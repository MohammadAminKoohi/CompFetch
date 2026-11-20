package writethrough

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// CanSetUncacheableModule permits selection only on an empty, idle hierarchy.
// It cannot turn a previously cached remote line into an untracked stale hit.
func (c *Cache) CanSetUncacheableModule(port sim.Port) bool {
	return port != nil && c.uncacheableModule == nil && c.lowModuleFinder != nil && !c.isPaused && c.PhysicalIdle() && cache.DirectoryEmpty(c.directory)
}

// SetUncacheableModule classifies locality using the actual physical route.
// Only physical data L1s are configured; virtual instruction caches are excluded.
func (c *Cache) SetUncacheableModule(port sim.Port) error {
	if !c.CanSetUncacheableModule(port) {
		return fmt.Errorf("uncacheable route requires cold empty cache")
	}
	c.uncacheableModule = port
	return nil
}

func (c *Cache) isUncacheable(t *transaction) bool {
	return c.uncacheableModule != nil && c.lowModuleFinder.Find(t.Address()) == c.uncacheableModule
}

// A coalesced remote request retains its existing transaction and original
// parents through the real response. No requester victim, fill or MSHR is made.
func (d *directory) processUncacheable(now sim.VTimeInSec, t *transaction) bool {
	if t.write != nil {
		if !d.writeBottom(now, t) {
			return false
		}
	} else {
		q := mem.ReadReqBuilder{}.WithSendTime(now).WithSrc(d.cache.bottomPort).
			WithDst(d.cache.lowModuleFinder.Find(t.Address())).WithAddress(t.Address()).
			WithPID(t.PID()).WithByteSize(t.read.AccessByteSize).Build()
		if d.cache.bottomPort.Send(q) != nil {
			return false
		}
		t.readToBottom = q
		tracing.TraceReqInitiate(q, d.cache, t.id)
	}
	t.uncacheable = true
	d.buf.Pop()
	tracing.AddTaskStep(t.id, d.cache, "remote-uncacheable")
	return true
}

func (p *bottomParser) processUncacheableData(now sim.VTimeInSec, r *mem.DataReadyRsp, t *transaction) bool {
	q := t.readToBottom
	if r.Src != q.Dst || r.Dst != p.cache.bottomPort || uint64(len(r.Data)) != q.AccessByteSize {
		// A malformed/wrong-source response cannot complete the retained parent.
		p.cache.bottomPort.Retrieve(now)
		return true
	}
	for _, root := range t.preCoalesceTransactions {
		off := root.Address() - q.Address
		root.data = append([]byte(nil), r.Data[off:off+root.read.AccessByteSize]...)
		root.done = true
	}
	p.removeTransaction(t)
	p.cache.bottomPort.Retrieve(now)
	tracing.TraceReqFinalize(q, p.cache)
	tracing.EndTask(t.id, p.cache)
	return true
}
