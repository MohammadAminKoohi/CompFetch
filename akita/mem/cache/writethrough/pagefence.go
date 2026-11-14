package writethrough

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// Physical L1S and virtual L1I use different bindings. This cold cache binding
// does not by itself authorize selective native copying or source retirement.
func (c *Cache) BindPageMigration(m *vm.MigrationEpochs, virtual bool) error {
	if m == nil || m.Active() != nil || c.pageEpochs != nil || c.isPaused || !c.PhysicalIdle() {
		return fmt.Errorf("page cache fence requires cold native binding")
	}
	c.pageEpochs, c.pageVirtual = m, virtual
	return nil
}

func (c *Cache) holdPageTransaction(tr *transaction) bool {
	if !c.pageVirtual || c.pageEpochs == nil {
		return false
	}
	a := c.pageEpochs.Active()
	if a == nil || tr.PID() != a.Token.PID || tr.Address() < a.Token.VAddr || tr.Address()-a.Token.VAddr >= a.Token.PageBytes {
		return false
	}
	if tr.pageBirth == 0 {
		tr.pageBirth = a.Token.Allocation
	}
	c.pageHeld = append(c.pageHeld, tr)
	return true
}

func (c *Cache) releasePageHeld(now sim.VTimeInSec) bool {
	if len(c.pageHeld) == 0 {
		return false
	}
	for i, tr := range c.pageHeld {
		va := tr.Address() / 4096 * 4096
		_, binding, found := c.pageEpochs.Lookup(tr.PID(), va)
		if !found || binding.Allocation != tr.pageBirth {
			// Fail the original roots, not a new logical attempt against a
			// reused allocation. Their actual response still obeys backpressure.
			for _, root := range tr.preCoalesceTransactions {
				root.done, root.fault = true, "stale_allocation"
			}
			c.parseBottomStage.removeTransaction(tr)
			c.pageHeld = append(c.pageHeld[:i], c.pageHeld[i+1:]...)
			tracing.EndTask(tr.id, c)
			return true
		}
		a := c.pageEpochs.Active()
		if a != nil && a.Token.PID == tr.PID() && a.Token.VAddr == va {
			continue
		}
		if !c.directoryStage.buf.CanPush() {
			return false
		}
		c.directoryStage.buf.Push(dirPipelineItem{trans: tr})
		c.pageHeld = append(c.pageHeld[:i], c.pageHeld[i+1:]...)
		return true
	}
	return false
}

func (c *Cache) WakePageMigration(k vm.MigrationToken, now sim.VTimeInSec) {
	for _, tr := range c.pageHeld {
		if tr.PID() == k.PID && tr.Address() >= k.VAddr && tr.Address()-k.VAddr < k.PageBytes {
			c.TickLater(now)
			return
		}
	}
}
