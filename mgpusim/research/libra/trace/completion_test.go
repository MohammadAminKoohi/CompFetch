package trace

import (
	"bytes"
	"testing"
)

func TestP8QStrictCUCompletion(t *testing.T) {
	r := valid()
	c := r
	c.EventID = 2
	c.Type = "demand_complete"
	c.Class = "cu_memory_response_retrieved"
	c.VA = c.VPN * 4096
	if err := Read(bytes.NewReader(append(encoded(r), encoded(c)...)), nil); err != nil {
		t.Fatal(err)
	}
	duplicate := c
	duplicate.EventID = 3
	if err := Read(bytes.NewReader(append(append(encoded(r), encoded(c)...), encoded(duplicate)...)), nil); err == nil {
		t.Fatal("duplicate CU completion accepted")
	}
	c.RootID = "wrong-request"
	if err := Read(bytes.NewReader(append(encoded(r), encoded(c)...)), nil); err == nil {
		t.Fatal("uncorrelated completion accepted")
	}
}
