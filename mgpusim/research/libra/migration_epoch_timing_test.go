package libra

import (
	"fmt"
	"testing"
)

// This is an untraced/untraced diagnostic, not a scheduler repair or assertion
// that native tick counts are guaranteed identical across fresh platforms.
func TestP7COffTimingProbe(t *testing.T) {
	for i := 0; i < 5; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			x := p7cNew(t, 2, "off", nil)
			x.read(2, 0, x.addr, 0)
			x.read(2, 0, x.addr, 64)
			p7cAssert(t, x)
			x.finish(t)
			t.Logf("mode=off run=%d end_ns=%.0f engine_events=%d physical_port_events=%d", i, x.now(), x.engineEvents, len(x.r.Events))
		})
	}
}
