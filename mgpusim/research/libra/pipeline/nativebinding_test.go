package pipeline

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"reflect"
	"testing"
)

func TestP7CNativeLifetimeResetPreservesOtherProcess(t *testing.T) {
	c, a := fresh(t, DefaultConfig())
	other := source
	other.PID++
	learn(t, c, source, 2, 100)
	learn(t, c, other, 3, 100)
	observe(t, c, source, 4, 100, 8) // Two existing threshold-4 updates.
	observe(t, c, other, 5, 100, 12)
	owner(t, c, source.PID, 100, 1, 6)
	owner(t, c, other.PID, 100, 2, 7)
	before, _ := c.MMP.Snapshot(other)
	r := lt.Record{GPU: source.GPU, CU: source.CU, PID: uint32(source.PID), VPN: 100, RequestID: "observed-native-binding", EventID: 8, Mapping: &vm.MappingIdentity{Allocation: 1, Version: 1}}
	check(t, c.observeNativeBinding(r))
	r.EventID = 9
	r.Mapping = &vm.MappingIdentity{Allocation: 1, Version: 2}
	check(t, c.observeNativeBinding(r))
	state, ok := c.MMP.Snapshot(source)
	if !ok || state.Ways[0].AccessCount != 8 {
		t.Fatal("mapping change erased same-allocation learning")
	}
	r.EventID = 10
	r.Mapping = &vm.MappingIdentity{Allocation: 1, Version: 1}
	if c.observeNativeBinding(r) == nil {
		t.Fatal("stale native version accepted")
	}
	r.EventID = 11
	r.Mapping = &vm.MappingIdentity{Allocation: 2, Version: 1}
	check(t, c.observeNativeBinding(r))
	if _, ok = c.MMP.Snapshot(source); ok {
		t.Fatal("new allocation inherited old MMAT/estimate")
	}
	if _, ok = c.PPC.Snapshot(ppc.PageKey{PID: source.PID, VPN: 100}); ok {
		t.Fatal("new allocation inherited old owner/proposal")
	}
	after, _ := c.MMP.Snapshot(other)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("other process reset")
	}
	if s, ok := c.PPC.Snapshot(ppc.PageKey{PID: other.PID, VPN: 100}); !ok || s.Owner == nil || *s.Owner != 2 {
		t.Fatal("other process ownership lost")
	}
	bindings := c.NativeBindings()
	if len(bindings) != 1 || bindings[0].Identity.Allocation != 2 {
		t.Fatal("native evidence reset lost new incarnation")
	}
	n := 0
	for _, row := range *a {
		if row.Kind == "native_allocation_reset" {
			n++
		}
	}
	if n != 1 {
		t.Fatal("allocation reset audit", n)
	}
}
