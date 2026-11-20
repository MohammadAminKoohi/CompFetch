package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Version2 introduces nested proof/token objects. Reject duplicate nested keys
// as strictly as v1 rejected duplicate flat fields; never take "last value wins".
func uniqueJSONKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) error
	value = func(depth int) error {
		if depth > 16 {
			return fmt.Errorf("JSON nesting bound exceeded")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return e
				}
				k, ok := key.(string)
				if !ok || seen[k] {
					return fmt.Errorf("duplicate JSON field %v", key)
				}
				seen[k] = true
				if e := value(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e := value(depth + 1); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("unexpected JSON delimiter")
		}
		_, e = d.Token()
		return e
	}
	return value(0)
}

func requiredVisibilityFields(raw json.RawMessage) error {
	var p map[string]json.RawMessage
	if e := json.Unmarshal(raw, &p); e != nil {
		return e
	}
	for _, k := range []string{"token", "requester_gpu", "translation_request_id", "service_id", "status", "requester_was_absent"} {
		v, ok := p[k]
		if !ok || (k != "token" && bytes.Equal(v, []byte("null"))) {
			return fmt.Errorf("missing/null visibility field %s", k)
		}
	}
	if r, ok := p["cold_registration"]; ok {
		var c map[string]json.RawMessage
		if e := json.Unmarshal(r, &c); e != nil {
			return e
		}
		for _, k := range []string{"Page", "Binding", "BeforeCUAdmission"} {
			if v, ok := c[k]; !ok || bytes.Equal(v, []byte("null")) {
				return fmt.Errorf("missing/null cold registration %s", k)
			}
		}
		for object, fields := range map[string][]string{"Page": {"PID", "PAddr", "VAddr", "PageSize", "Valid", "DeviceID", "Unified", "IsMigrating", "IsPinned"}, "Binding": {"Allocation", "Version"}} {
			var nested map[string]json.RawMessage
			if e := json.Unmarshal(c[object], &nested); e != nil {
				return e
			}
			for _, k := range fields {
				if v, ok := nested[k]; !ok || bytes.Equal(v, []byte("null")) {
					return fmt.Errorf("missing/null cold %s.%s", object, k)
				}
			}
		}
	}
	if m, ok := p["migration"]; ok {
		if e := requiredMigrationFields(map[string]json.RawMessage{"migration": m}); e != nil {
			return e
		}
	}
	if bytes.Equal(p["token"], []byte("null")) {
		return nil
	}
	if previous, ok := p["previous_token"]; ok {
		if e := requiredVisibilityToken(previous); e != nil {
			return e
		}
	}
	return requiredVisibilityToken(p["token"])
}

func requiredVisibilityToken(raw json.RawMessage) error {
	var token map[string]json.RawMessage
	if e := json.Unmarshal(raw, &token); e != nil {
		return e
	}
	for _, k := range []string{"Allocation", "Mapping", "PID", "VAddr", "PAddr", "PageBytes", "Owner", "Incarnation", "Generation", "Writable"} {
		v, ok := token[k]
		if !ok || bytes.Equal(v, []byte("null")) {
			return fmt.Errorf("missing/null visibility token field %s", k)
		}
	}
	return nil
}
