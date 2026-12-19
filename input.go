package stash

import (
	"encoding/json"
	"fmt"
)

func putStrings(in map[string]any, fields map[string]string) {
	for k, v := range fields {
		if v != "" {
			in[k] = v
		}
	}
}

func putLists(in map[string]any, fields map[string][]string) {
	for k, v := range fields {
		if len(v) > 0 {
			in[k] = v
		}
	}
}

func putStringPtrs(in map[string]any, fields map[string]*string) {
	for k, v := range fields {
		if v != nil {
			in[k] = *v
		}
	}
}

func putListPtrs(in map[string]any, fields map[string][]string) {
	for k, v := range fields {
		if v != nil {
			in[k] = v
		}
	}
}

func putBools(in map[string]any, fields map[string]*bool) {
	for k, v := range fields {
		if v != nil {
			in[k] = *v
		}
	}
}

// CustomFieldsUpdate changes an object's custom fields. Full replaces them all
// (an empty, non-nil map removes every one), Partial sets only its keys, and
// Remove deletes keys. Values are strings, numbers or booleans.
type CustomFieldsUpdate struct {
	Full    map[string]any
	Partial map[string]any
	Remove  []string
}

// MarshalJSON renders the update as Stash's CustomFieldsInput.
func (u CustomFieldsUpdate) MarshalJSON() ([]byte, error) {
	if u.Full != nil && u.Partial != nil {
		return nil, fmt.Errorf("stash: custom fields: Full and Partial are alternatives; Stash ignores Partial when Full is set")
	}
	m := map[string]any{}
	if u.Full != nil {
		m["full"] = u.Full
	}
	if u.Partial != nil {
		m["partial"] = u.Partial
	}
	if len(u.Remove) > 0 {
		m["remove"] = u.Remove
	}
	return json.Marshal(m)
}

func mergeCriteria(out, extra map[string]any) {
	for k, v := range extra {
		out[k] = v
	}
}
