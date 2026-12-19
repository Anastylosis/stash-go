package stash

import (
	"context"
	"strings"
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
)

func TestAdminRemainderCalls(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"dlna config", `{"data":{"configuration":{"dlna":{"serverName":"s"}}}}`, `null`,
			func(cl *Client) error {
				got, err := cl.DLNAConfig(ctx, "serverName")
				if err == nil && got["serverName"] != "s" {
					t.Errorf("got %v", got)
				}
				return err
			}},
		{"configure dlna", `{"data":{"configureDLNA":{"__typename":"ConfigDLNAResult"}}}`, `{"input":{"serverName":"s"}}`,
			func(cl *Client) error { return cl.ConfigureDLNA(ctx, map[string]any{"serverName": "s"}) }},
		{"configure scraping", `{"data":{"configureScraping":{"__typename":"ConfigScrapingResult"}}}`, `{"input":{"scraperCertCheck":false}}`,
			func(cl *Client) error { return cl.ConfigureScraping(ctx, map[string]any{"scraperCertCheck": false}) }},
		{"configure defaults", `{"data":{"configureDefaults":{"__typename":"ConfigDefaultSettingsResult"}}}`, `{"input":{"deleteFile":true}}`,
			func(cl *Client) error { return cl.ConfigureDefaults(ctx, map[string]any{"deleteFile": true}) }},
		{"ui config", `{"data":{"configuration":{"ui":{"k":1}}}}`, `null`,
			func(cl *Client) error { got, err := cl.UIConfig(ctx); checkLen(t, len(got), 1); return err }},
		{"replace ui", `{"data":{"configureUI":{}}}`, `{"ui":{}}`,
			func(cl *Client) error { return cl.ReplaceUIConfig(ctx, map[string]any{}) }},
		{"merge ui", `{"data":{"configureUI":{"k":1}}}`, `{"p":{"k":1}}`,
			func(cl *Client) error { return cl.MergeUIConfig(ctx, map[string]any{"k": 1}) }},
		{"ui setting", `{"data":{"configureUISetting":{}}}`, `{"k":"a.b","v":null}`,
			func(cl *Client) error { return cl.SetUISetting(ctx, "a.b", nil) }},
		{"plugin settings", `{"data":{"configurePlugin":{"x":1}}}`, `{"id":"example","s":{"x":1}}`,
			func(cl *Client) error { return cl.SetPluginSettings(ctx, "example", map[string]any{"x": 1}) }},
		{"plugin tasks", `{"data":{"pluginTasks":[{"name":"Scan","plugin":{"id":"example","name":"Example"}}]}}`, `null`,
			func(cl *Client) error {
				got, err := cl.PluginTasks(ctx)
				if err == nil && (len(got) != 1 || got[0].Plugin.ID != "example") {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"run plugin task", `{"data":{"runPluginTask":"21"}}`, `{"args":{"mode":"x"},"id":"example","task":"Scan"}`,
			func(cl *Client) error {
				job, err := cl.RunPluginTask(ctx, "example", "Scan", "", map[string]any{"mode": "x"})
				if err == nil && job != "21" {
					t.Errorf("job = %q", job)
				}
				return err
			}},
		{"directory", `{"data":{"directory":{"path":"/media","parent":"/","directories":["/media/a"]}}}`, `{"locale":"pt-BR","path":"/media"}`,
			func(cl *Client) error {
				d, err := cl.ListDirectory(ctx, "/media", "pt-BR")
				if err == nil && (d.Parent != "/" || len(d.Directories) != 1) {
					t.Errorf("got %+v", d)
				}
				return err
			}},
		{"reveal file", `{"data":{"revealFileInFileManager":true}}`, `{"id":"4"}`,
			func(cl *Client) error { return cl.RevealFileInFileManager(ctx, "4") }},
		{"reveal folder", `{"data":{"revealFolderInFileManager":true}}`, `{"id":"5"}`,
			func(cl *Client) error { return cl.RevealFolderInFileManager(ctx, "5") }},
	})
}

// ConfigurationFields keeps up with the schema: every non-deprecated field of
// the configuration tree is selected, credentials excepted.
func TestConfigurationFieldsSelectEverything(t *testing.T) {
	doc, errs := gqlparser.LoadQueryWithRules(schema, `{ configuration {`+ConfigurationFields+`} }`, nil)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	credentials := set("ConfigGeneralResult.apiKey", "ConfigGeneralResult.password", "StashBox.api_key", "ConfigInterfaceResult.handyKey")
	var walk func(typ string, sel ast.SelectionSet, path string)
	walk = func(typ string, sel ast.SelectionSet, path string) {
		chosen := map[string]ast.SelectionSet{}
		for _, s := range sel {
			if f, ok := s.(*ast.Field); ok {
				chosen[f.Name] = f.SelectionSet
			}
		}
		for _, f := range schema.Types[typ].Fields {
			if f.Directives.ForName("deprecated") != nil || strings.HasPrefix(f.Name, "__") {
				continue
			}
			sub, ok := chosen[f.Name]
			if credentials[typ+"."+f.Name] {
				if ok {
					t.Errorf("%s.%s is a credential and must not be selected", path, f.Name)
				}
				continue
			}
			if !ok {
				t.Errorf("%s.%s is not selected", path, f.Name)
				continue
			}
			if inner := schema.Types[f.Type.Name()]; inner.Kind == ast.Object {
				walk(inner.Name, sub, path+"."+f.Name)
			}
		}
	}
	walk("ConfigResult", doc.Operations[0].SelectionSet[0].(*ast.Field).SelectionSet, "configuration")
}
