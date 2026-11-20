package pipeline

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"sort"
)

// NativeBinding is observed page lifetime, not physical frame reachability.
type NativeBinding struct {
	Page     ppc.PageKey
	Identity vm.MappingIdentity
}

const nativeBindingBound = 100000

// RecordNativePage records a current serial/quiescent ownership/lifetime
// snapshot without supplying counts or predictions. It cannot overwrite an
// existing different lifetime; live transitions still use authentic P3 events.
func (c *Connection) RecordNativePage(p vm.Page, b vm.MappingIdentity, cause mmp.Cause) error {
	if !c.cfg.Enabled {
		return nil
	}
	key := ppc.PageKey{PID: uint64(p.PID), VPN: p.VAddr / 4096}
	if !p.Valid || p.PID == 0 || p.VAddr%4096 != 0 || p.PageSize != 4096 || p.IsMigrating || p.DeviceID < 1 || b.Allocation == 0 || b.Version == 0 {
		return fmt.Errorf("invalid native setup snapshot")
	}
	if old, ok := c.nativeBindings[key]; ok && old != b {
		return fmt.Errorf("native setup cannot replace live lifetime")
	}
	if _, ok := c.nativeBindings[key]; !ok && len(c.nativeBindings) >= nativeBindingBound {
		return fmt.Errorf("native binding evidence bound exceeded")
	}
	owner := int(p.DeviceID)
	if err := c.Owner(ppc.Ownership{Page: key, Owner: &owner, Cause: cause, Evidence: "actual_quiescent_native_binding_snapshot"}); err != nil {
		return err
	}
	if c.nativeBindings == nil {
		c.nativeBindings = map[ppc.PageKey]vm.MappingIdentity{}
	}
	c.nativeBindings[key] = b
	return c.log("native_setup_binding", cause, NativeBinding{key, b})
}

func (c *Connection) observeNativeBinding(r lt.Record) error {
	if !c.cfg.Enabled || r.Mapping == nil {
		return nil
	}
	key := ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}
	old, known := c.nativeBindings[key]
	if known && old.Allocation == r.Mapping.Allocation && r.Mapping.Version < old.Version {
		return fmt.Errorf("stale native mapping evidence")
	}
	if known && old.Allocation != r.Mapping.Allocation {
		e := mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}
		cause := fromEvent(e, "native_allocation_reset")
		// Existing keys lack allocation generation. A causal coarse policy reset is
		// explicit; it does not reset MMU/TLB state or pretend physical quiescence.
		if err := c.ResetProcess(uint64(r.PID), cause); err != nil {
			return err
		}
		if err := c.log("native_allocation_reset", cause, struct {
			Page     ppc.PageKey
			Old, New vm.MappingIdentity
		}{key, old, *r.Mapping}); err != nil {
			return err
		}
	}
	if c.nativeBindings == nil {
		c.nativeBindings = map[ppc.PageKey]vm.MappingIdentity{}
	}
	if _, ok := c.nativeBindings[key]; !ok && len(c.nativeBindings) >= nativeBindingBound {
		return fmt.Errorf("native binding evidence bound exceeded")
	}
	c.nativeBindings[key] = *r.Mapping
	return nil
}
func (c *Connection) NativeBindings() []NativeBinding {
	if len(c.nativeBindings) == 0 {
		return nil
	}
	out := make([]NativeBinding, 0, len(c.nativeBindings))
	for k, b := range c.nativeBindings {
		out = append(out, NativeBinding{k, b})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Page.PID != out[j].Page.PID {
			return out[i].Page.PID < out[j].Page.PID
		}
		return out[i].Page.VPN < out[j].Page.VPN
	})
	return out
}
