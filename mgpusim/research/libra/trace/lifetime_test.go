package trace

import (
	"encoding/json"
	"testing"
)

func TestP9JStrictLifetimeOptionalFields(t *testing.T) {
	for _, k := range []string{"SourceRetired", "SourceReleased"} {
		fields := nativeProof(t)
		var m map[string]json.RawMessage
		json.Unmarshal(fields["migration"], &m)
		m[k] = json.RawMessage("null")
		fields["migration"], _ = json.Marshal(m)
		if requiredMigrationFields(fields) == nil {
			t.Fatal("null lifetime state accepted", k)
		}
	}
}
