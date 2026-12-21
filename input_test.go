package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestCustomFieldsUpdateShapes(t *testing.T) {
	for _, c := range []struct {
		in   CustomFieldsUpdate
		want string
	}{
		{CustomFieldsUpdate{Partial: map[string]any{"a": 1}, Remove: []string{"b"}}, `{"partial":{"a":1},"remove":["b"]}`},
		{CustomFieldsUpdate{Full: map[string]any{}}, `{"full":{}}`},
		{CustomFieldsUpdate{Remove: []string{"b"}}, `{"remove":["b"]}`},
	} {
		b, err := json.Marshal(c.in)
		if err != nil || string(b) != c.want {
			t.Errorf("%+v marshalled to %s, %v; want %s", c.in, b, err, c.want)
		}
	}
	if _, err := json.Marshal(CustomFieldsUpdate{Full: map[string]any{}, Partial: map[string]any{}}); err == nil {
		t.Error("Full and Partial together marshalled")
	}
}

func TestUpdatePerformerSendsCustomFields(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"performerUpdate":{"id":"1"}}}`))
	defer srv.Close()

	err := NewClient(srv.URL).UpdatePerformer(context.Background(), PerformerUpdate{ID: "1",
		CustomFields: &CustomFieldsUpdate{Partial: map[string]any{"agency": "x"}}})
	if err != nil {
		t.Fatalf("UpdatePerformer: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"custom_fields":{"partial":{"agency":"x"}},"id":"1"}` {
		t.Errorf("input = %s", b)
	}
}

func TestUpdatePerformerRefusesFullAndPartial(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	err := c.UpdatePerformer(context.Background(), PerformerUpdate{ID: "1",
		CustomFields: &CustomFieldsUpdate{Full: map[string]any{}, Partial: map[string]any{"a": 1}}})
	if err == nil {
		t.Error("want an error")
	}
}

func TestClearingCustomFieldsReplacesThemWithNothing(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagUpdate":{"id":"5"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ClearTagFields(context.Background(), "5", "custom_fields"); err != nil {
		t.Fatalf("ClearTagFields: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"custom_fields":{"full":{}},"id":"5"}` {
		t.Errorf("input = %s", b)
	}
}

// Unquoted, Stash splits a substring value on spaces and matches any word.
func TestContainsQuotesTheValue(t *testing.T) {
	if got := contains("rig part")["value"]; got != `"rig part"` {
		t.Errorf("value = %v", got)
	}
}

// Stash binds an INCLUDES value into LIKE without escaping it.
func TestContainsMatchesWildcardsLiterally(t *testing.T) {
	for in, want := range map[string][2]string{
		"beach day": {`"beach day"`, "INCLUDES"},
		"set_1":     {`(?i)set_1`, "MATCHES_REGEX"},
		"100%":      {`(?i)100%`, "MATCHES_REGEX"},
		`"`:         {`(?i)"`, "MATCHES_REGEX"},
		"a_b (c).x": {`(?i)a_b \(c\)\.x`, "MATCHES_REGEX"},
	} {
		if got := contains(in); got["value"] != want[0] || got["modifier"] != want[1] {
			t.Errorf("contains(%q) = %v, want %v", in, got, want)
		}
	}
}
