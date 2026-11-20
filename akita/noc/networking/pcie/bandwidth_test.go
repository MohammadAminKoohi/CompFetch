package pcie

import "testing"

func TestBandwidthSetsActualNetworkFlitSize(t *testing.T) {
	for _, test := range []struct {
		rate uint64
		want int
	}{{16e9, 16}, {4e9, 4}, {1e9, 1}} {
		c := NewConnector().WithBandwidth(test.rate)
		if got := c.connector.GetFlitSize(); got != test.want {
			t.Fatalf("rate%d flit%d want%d", test.rate, got, test.want)
		}
	}
}
