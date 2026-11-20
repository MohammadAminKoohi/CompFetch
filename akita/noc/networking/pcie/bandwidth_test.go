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

func TestWithVersionBandwidth(t *testing.T) {
	// Gen 3 x16 should yield 16 GB/s (16 GiB/s = 17,179,869,184 B/s)
	cGen3 := NewConnector().WithVersion(3, 16)
	expectedGen3 := uint64(16 * (1 << 30))
	if cGen3.bandwidth != expectedGen3 {
		t.Fatalf("expected Gen 3 x16 bandwidth %d, got %d", expectedGen3, cGen3.bandwidth)
	}

	// Gen 4 x16 should yield 32 GB/s (32 GiB/s = 34,359,738,368 B/s)
	cGen4 := NewConnector().WithVersion(4, 16)
	expectedGen4 := uint64(32 * (1 << 30))
	if cGen4.bandwidth != expectedGen4 {
		t.Fatalf("expected Gen 4 x16 bandwidth %d, got %d", expectedGen4, cGen4.bandwidth)
	}
}
