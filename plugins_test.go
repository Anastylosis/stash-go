package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPluginsDecodes(t *testing.T) {
	_, c := server(t, reply(`{"data":{"plugins":[
		{"id":"example-plugin","name":"Example Plugin","description":"An example plugin","url":"https://example.test","version":"1.2.3","enabled":true},
		{"id":"other","name":"Other","enabled":false}]}}`))

	got, err := c.Plugins(context.Background())
	if err != nil {
		t.Fatalf("Plugins: %v", err)
	}
	if len(got) != 2 || got[0].ID != "example-plugin" || !got[0].Enabled || got[1].Enabled {
		t.Errorf("plugins = %+v", got)
	}
}

func TestSetPluginsEnabledSendsTheMap(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"setPluginsEnabled":true}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).SetPluginsEnabled(context.Background(), map[string]bool{"example-plugin": true}); err != nil {
		t.Fatalf("SetPluginsEnabled: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["m"])
	if string(b) != `{"example-plugin":true}` {
		t.Errorf("enabledMap = %s", b)
	}
}

// An empty map is a request to change nothing, and Stash need not hear about
// it.
func TestSetPluginsEnabledEmptyMakesNoRequest(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).SetPluginsEnabled(context.Background(), nil); err != nil {
		t.Fatalf("SetPluginsEnabled: %v", err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

func TestInterfaceConfigAsksForTheNamedFields(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"configuration":{"interface":{"javascript":"x","javascriptEnabled":true}}}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).InterfaceConfig(context.Background(), "javascript", "javascriptEnabled")
	if err != nil {
		t.Fatalf("InterfaceConfig: %v", err)
	}
	if got["javascript"] != "x" || got["javascriptEnabled"] != true {
		t.Errorf("config = %+v", got)
	}
	if !strings.Contains(capt.reqs[0].Query, "javascript javascriptEnabled") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
}

// Field names are spliced into the query, so they have to be field names.
func TestInterfaceConfigRefusesAnythingButAFieldName(t *testing.T) {
	for _, bad := range []string{"", "javascript css", "javascript }", "1st", "a-b", "a{b}"} {
		_, c := server(t, reply(`{"data":{}}`))
		if _, err := c.InterfaceConfig(context.Background(), bad); err == nil {
			t.Errorf("InterfaceConfig(%q): want an error", bad)
		}
	}
	_, c := server(t, reply(`{"data":{}}`))
	if _, err := c.InterfaceConfig(context.Background()); err == nil {
		t.Error("InterfaceConfig with no fields: want an error")
	}
}

func TestConfigureInterfaceSendsOnlyWhatItWasGiven(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"configureInterface":{"__typename":"ConfigInterfaceResult"}}}`))
	defer srv.Close()

	err := NewClient(srv.URL).ConfigureInterface(context.Background(), map[string]any{"javascriptEnabled": true})
	if err != nil {
		t.Fatalf("ConfigureInterface: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"javascriptEnabled":true}` {
		t.Errorf("input = %s, want only the key given", b)
	}
}

func TestReloadPlugins(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"reloadPlugins":true}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ReloadPlugins(context.Background()); err != nil {
		t.Fatalf("ReloadPlugins: %v", err)
	}
	if !strings.Contains(capt.reqs[0].Query, "reloadPlugins") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
}

func TestReloadPluginsReportsFailure(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"nope"}]}`))
	if err := c.ReloadPlugins(context.Background()); err == nil {
		t.Error("want the server's error")
	}
}

func TestRunPluginOperationSendsPluginIDAndArgs(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"runPluginOperation":{"ok":true}}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).RunPluginOperation(context.Background(), "some-plugin", map[string]any{"mode": "scan"})
	if err != nil {
		t.Fatalf("RunPluginOperation: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Errorf("result = %s", got)
	}
	if !strings.Contains(capt.reqs[0].Query, "runPluginOperation(plugin_id: $plugin_id, args: $args)") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	if capt.reqs[0].Variables["plugin_id"] != "some-plugin" {
		t.Errorf("plugin_id = %v", capt.reqs[0].Variables["plugin_id"])
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["args"])
	if string(b) != `{"mode":"scan"}` {
		t.Errorf("args = %s", b)
	}
}

// A nil args map is a plugin operation that takes no arguments, and Stash's
// Map is nullable, so it has to go through as JSON null rather than fail to
// marshal.
func TestRunPluginOperationNilArgs(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"runPluginOperation":null}}`))
	defer srv.Close()

	if _, err := NewClient(srv.URL).RunPluginOperation(context.Background(), "some-plugin", nil); err != nil {
		t.Fatalf("RunPluginOperation: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["args"])
	if string(b) != `null` {
		t.Errorf("args = %s, want null", b)
	}
}

func TestRunPluginOperationScalarResult(t *testing.T) {
	_, c := server(t, reply(`{"data":{"runPluginOperation":"done"}}`))

	got, err := c.RunPluginOperation(context.Background(), "some-plugin", nil)
	if err != nil {
		t.Fatalf("RunPluginOperation: %v", err)
	}
	if string(got) != `"done"` {
		t.Errorf("result = %s, want %q", got, `"done"`)
	}
}

func TestRunPluginOperationNullResult(t *testing.T) {
	_, c := server(t, reply(`{"data":{"runPluginOperation":null}}`))

	got, err := c.RunPluginOperation(context.Background(), "some-plugin", nil)
	if err != nil {
		t.Fatalf("RunPluginOperation: %v", err)
	}
	if string(got) != "null" {
		t.Errorf("result = %s, want null", got)
	}
}

func TestRunPluginOperationSurfacesGraphQLError(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"plugin not found"}]}`))
	if _, err := c.RunPluginOperation(context.Background(), "no-such-plugin", nil); err == nil {
		t.Error("want the server's error")
	}
}

// An empty plugin id can never match anything on the server, so this is
// refused before a request is made.
func TestRunPluginOperationRefusesEmptyPluginID(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"runPluginOperation":null}}`))
	defer srv.Close()

	if _, err := NewClient(srv.URL).RunPluginOperation(context.Background(), "", nil); err == nil {
		t.Error("RunPluginOperation(\"\"): want an error")
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}
