package stash

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/validator"
)

// See docs/testing.md: every request a unit test sends is checked against the
// schema of the Stash release this module targets.

const targetSchema = "testdata/schema/v0.32.1"

// Test-only documents that are not meant to exist on a real server.
var schemaExempt = []string{"anything", "nope", "bogus", "notAField"}

var (
	schema         *ast.Schema
	schemaMu       sync.Mutex
	schemaFailures = map[string]string{}
)

func TestMain(m *testing.M) {
	s, err := loadSchema(targetSchema)
	if err != nil {
		fmt.Fprintln(os.Stderr, "loading schema:", err)
		os.Exit(2)
	}
	schema = s
	http.DefaultTransport = schemaCheckingTransport{next: http.DefaultTransport}
	code := m.Run()
	if code == 0 && len(schemaFailures) > 0 {
		keys := make([]string, 0, len(schemaFailures))
		for k := range schemaFailures {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(os.Stderr, "\n%d request(s) do not validate against %s:\n", len(keys), targetSchema)
		for _, k := range keys {
			fmt.Fprintf(os.Stderr, "\n--- %s\n%s\n", schemaFailures[k], k)
		}
		code = 1
	}
	os.Exit(code)
}

func loadSchema(dir string) (*ast.Schema, error) {
	var sources []*ast.Source
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".graphql" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sources = append(sources, &ast.Source{Name: path, Input: string(b)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return gqlparser.LoadSchema(sources...)
}

type schemaCheckingTransport struct{ next http.RoundTripper }

func (t schemaCheckingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil && r.Method == http.MethodPost && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
		checkAgainstSchema(body)
	}
	return t.next.RoundTrip(r)
}

func checkAgainstSchema(body []byte) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if json.Unmarshal(body, &req) != nil || req.Query == "" {
		return
	}
	for _, w := range schemaExempt {
		if strings.Contains(req.Query, w) {
			return
		}
	}
	msg := validateRequest(req.Query, req.Variables)
	if msg == "" {
		return
	}
	schemaMu.Lock()
	schemaFailures[req.Query] = msg
	schemaMu.Unlock()
}

func validateRequest(query string, vars map[string]any) string {
	doc, errs := gqlparser.LoadQuery(schema, query)
	if len(errs) > 0 {
		return errs.Error()
	}
	for _, op := range doc.Operations {
		if _, err := validator.VariableValues(schema, op, vars); err != nil {
			return err.Error()
		}
	}
	return ""
}

func TestSchemaCheckCatchesAnUnknownField(t *testing.T) {
	if validateRequest(`{ version { version nonsense } }`, nil) == "" {
		t.Error("an unknown field validated")
	}
	if validateRequest(`mutation($input: TagCreateInput!) { tagCreate(input: $input) { id } }`,
		map[string]any{"input": map[string]any{"name": "x", "nonsense": 1}}) == "" {
		t.Error("an unknown input field validated")
	}
	if msg := validateRequest(`{ version { version } }`, nil); msg != "" {
		t.Errorf("a valid query failed: %s", msg)
	}
}
