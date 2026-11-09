package cu

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// The old native request remains in an actual transport while CU retries it.
// Reassigning its ID aliases the old operation to a new completion identity.
func TestP10BShadowRetryImmutableAttempts(t *testing.T) {
	for _, path := range []string{"instruction", "scalar", "read", "write"} {
		t.Run(path, func(t *testing.T) {
			e := sim.NewSerialEngine()
			u := NewComputeUnit("CU", e)
			src := sim.NewLimitNumMsgPort(nil, 4, "Source")
			dst := sim.NewLimitNumMsgPort(nil, 4, "Receiver")
			link := sim.NewDirectConnection("Link", e, sim.GHz)
			link.PlugIn(src, 4)
			link.PlugIn(dst, 4)
			r := mem.ReadReqBuilder{}.WithSrc(src).WithDst(dst).WithPID(3).WithAddress(4096).WithByteSize(64).Build()
			w := mem.WriteReqBuilder{}.WithSrc(src).WithDst(dst).WithPID(3).WithAddress(4096).WithData([]byte{7}).Build()
			var old mem.AccessReq = r
			if path == "write" {
				old = w
			}
			oldID := old.Meta().ID
			if src.Send(old) != nil {
				t.Fatal("initial send")
			}
			var sent bool
			switch path {
			case "instruction":
				u.ToInstMem = src
				u.shadowInFlightInstFetch = []*InstFetchReqInfo{{Req: r}}
				sent = u.sendInstFetchShadowBufferAccesses(0)
			case "scalar":
				u.ToScalarMem = src
				u.shadowInFlightScalarMemAccess = []*ScalarMemAccessInfo{{Req: r}}
				sent = u.sendScalarShadowBufferAccesses(0)
			case "read":
				u.ToVectorMem = src
				u.shadowInFlightVectorMemAccess = []VectorMemAccessInfo{{Read: r}}
				sent = u.sendVectorShadowBufferAccesses(0)
			case "write":
				u.ToVectorMem = src
				u.shadowInFlightVectorMemAccess = []VectorMemAccessInfo{{Write: w}}
				sent = u.sendVectorShadowBufferAccesses(0)
			}
			if !sent {
				t.Fatal("retry send")
			}
			if old.Meta().ID != oldID {
				t.Fatal("CU retry changed ID of an already accepted native attempt")
			}
			if err := e.Run(); err != nil {
				t.Fatal(err)
			}
			first := dst.Retrieve(e.CurrentTime()).(mem.AccessReq)
			second := dst.Retrieve(e.CurrentTime()).(mem.AccessReq)
			if first == second || first.Meta().ID != oldID || second.Meta().ID == oldID || first.GetAddress() != second.GetAddress() || first.GetPID() != second.GetPID() {
				t.Fatal("retry did not retain independent native identities")
			}
		})
	}
}
