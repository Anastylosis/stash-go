package stash

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

// See docs/testing.md: every request a unit test sends is checked against the
// schema of the Stash release this module targets.

const targetSchema = "testdata/schema/" + TestedStashVersion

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
	ct := r.Header.Get("Content-Type")
	if r.Body != nil && r.Method == http.MethodPost && (strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "multipart/form-data")) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
		if strings.HasPrefix(ct, "multipart/") {
			body = multipartOperations(body, ct)
		}
		checkAgainstSchema(body)
	}
	return t.next.RoundTrip(r)
}

// multipartOperations returns a GraphQL multipart request's operations with
// each uploaded file's null replaced by a placeholder, so it validates.
func multipartOperations(body []byte, contentType string) []byte {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil
	}
	form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(1 << 20)
	if err != nil || len(form.Value["operations"]) == 0 {
		return nil
	}
	var ops map[string]any
	var files map[string][]string
	if json.Unmarshal([]byte(form.Value["operations"][0]), &ops) != nil || json.Unmarshal([]byte(form.Value["map"][0]), &files) != nil {
		return nil
	}
	for _, paths := range files {
		for _, p := range paths {
			parts := strings.Split(p, ".")
			node := ops
			for _, k := range parts[:len(parts)-1] {
				node, _ = node[k].(map[string]any)
				if node == nil {
					return nil
				}
			}
			node[parts[len(parts)-1]] = "upload"
		}
	}
	out, _ := json.Marshal(ops)
	return out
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
	doc, errs := gqlparser.LoadQueryWithRules(schema, query, nil)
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

// fill sets every field of a struct to a non-zero value, so a fields() method
// emits every key it knows.
func fill(v reflect.Value) {
	if v.Type() == reflect.TypeFor[CustomFieldsUpdate]() {
		v.Set(reflect.ValueOf(CustomFieldsUpdate{Partial: map[string]any{"k": 1}}))
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i))
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k").Convert(v.Type().Key()), reflect.Zero(v.Type().Elem()))
	case reflect.String:
		v.SetString("1")
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.Bool:
		v.SetBool(true)
	}
}

func filled[T any]() T {
	var v T
	fill(reflect.ValueOf(&v).Elem())
	return v
}

func must(m map[string]any, err error) map[string]any {
	if err != nil {
		panic(err)
	}
	return m
}

// Every input field Stash accepts can be set from the Go type, and nothing
// the Go type sends is unknown to Stash.
func TestInputTypesCoverTheSchema(t *testing.T) {
	// clientMutationId is a client-side correlation id; Stash's sceneUpdate
	// accepts resume_time and ignores it (sceneSaveActivity sets it).
	skip := set("clientMutationId", "resume_time")
	for _, c := range []struct {
		input string
		sent  map[string]any
	}{
		{"SceneUpdateInput", must(filled[SceneUpdate]().fields())},
		{"PerformerCreateInput", filled[PerformerInput]().fields()},
		{"PerformerUpdateInput", filled[PerformerUpdate]().fields()},
		{"StudioCreateInput", filled[StudioInput]().fields()},
		{"StudioUpdateInput", filled[StudioUpdate]().fields()},
		{"TagCreateInput", filled[TagInput]().fields()},
		{"TagUpdateInput", filled[TagUpdate]().fields()},
		{"GroupCreateInput", filled[GroupInput]().fields()},
		{"GroupUpdateInput", filled[GroupUpdate]().fields()},
		{"SceneMarkerUpdateInput", filled[SceneMarkerUpdate]().fields()},
		{"ImageUpdateInput", filled[ImageUpdate]().fields()},
		{"GalleryCreateInput", filled[GalleryInput]().fields()},
		{"GalleryUpdateInput", filled[GalleryUpdate]().fields()},
		{"SceneCreateInput", filled[SceneInput]().fields()},
	} {
		def := schema.Types[c.input]
		if def == nil {
			t.Fatalf("%s is not in the schema", c.input)
		}
		for _, f := range def.Fields {
			if skip[f.Name] || f.Directives.ForName("deprecated") != nil {
				continue
			}
			if _, ok := c.sent[f.Name]; !ok {
				t.Errorf("%s.%s cannot be set", c.input, f.Name)
			}
		}
		for k := range c.sent {
			if def.Fields.ForName(k) == nil {
				t.Errorf("%s has no field %q, which the Go type sends", c.input, k)
			}
		}
	}
}

// Every field a selection constant asks for is decoded by its Go type, so
// nothing is fetched and then dropped.
func TestSelectionsDecodeIntoTheirTypes(t *testing.T) {
	for _, c := range []struct {
		selection string
		typ       reflect.Type
	}{
		{SceneFields, reflect.TypeFor[Scene]()},
		{PerformerFields, reflect.TypeFor[Performer]()},
		{StudioFields, reflect.TypeFor[Studio]()},
		{TagFields, reflect.TypeFor[Tag]()},
		{FileFields, reflect.TypeFor[File]()},
		{FolderFields, reflect.TypeFor[Folder]()},
		{GroupFields, reflect.TypeFor[Group]()},
		{SceneMarkerFields, reflect.TypeFor[SceneMarker]()},
		{ImageFields, reflect.TypeFor[Image]()},
		{GalleryFields, reflect.TypeFor[Gallery]()},
	} {
		decoded := map[string]bool{}
		for i := 0; i < c.typ.NumField(); i++ {
			name, _, _ := strings.Cut(c.typ.Field(i).Tag.Get("json"), ",")
			decoded[name] = true
		}
		for _, f := range topLevelFields(c.selection) {
			if !decoded[f] {
				t.Errorf("%s: the selection asks for %q, which the type does not decode", c.typ.Name(), f)
			}
		}
	}
}

// topLevelFields lists the fields a selection asks for at its top level,
// counting those inside inline fragments ("... on VideoFile { … }").
func topLevelFields(selection string) []string {
	toks := strings.Fields(strings.NewReplacer("{", " { ", "}", " } ").Replace(selection))
	var out []string
	var fragment []bool // per open brace: whether it opened an inline fragment
	depth := 0
	for i := 0; i < len(toks); i++ {
		switch tok := toks[i]; tok {
		case "...":
			i += 2 // "on" and the type name; the next "{" opens the fragment
			fragment = append(fragment, true)
			i++
		case "{":
			fragment = append(fragment, false)
			depth++
		case "}":
			if !fragment[len(fragment)-1] {
				depth--
			}
			fragment = fragment[:len(fragment)-1]
		default:
			if depth == 0 {
				out = append(out, tok)
			}
		}
	}
	return out
}

// Every non-deprecated field of each object type is selected, or left out on
// purpose for the reason given (each is reachable another way).
func TestSelectionsCoverTheSchema(t *testing.T) {
	excluded := map[string]string{
		"Scene.scene_markers": "FindSceneMarkers with SceneIDs",
		"Scene.sceneStreams":  "SceneStreams",
		"Group.scenes":        "FindScenes with a groups criterion",
		"Performer.scenes":    "FindScenes with PerformerName or a performers criterion",
		"Gallery.image":       "GalleryImage (takes an index)",
		"Folder.sub_folders":  "FindFolders with ParentFolderIDs",
		"Folder.mod_time":     "non-null but unset inside zips: selecting it fails the query",
	}
	for typ, sel := range map[string]string{"Scene": SceneFields, "Performer": PerformerFields, "Studio": StudioFields, "Tag": TagFields,
		"Group": GroupFields, "Image": ImageFields, "Gallery": GalleryFields, "SceneMarker": SceneMarkerFields, "Folder": FolderFields} {
		doc, err := parser.ParseQuery(&ast.Source{Input: "fragment f on " + typ + " {" + sel + "}"})
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		chosen := map[string]bool{}
		for _, s := range doc.Fragments[0].SelectionSet {
			if f, ok := s.(*ast.Field); ok {
				chosen[f.Name] = true
			}
		}
		for _, f := range schema.Types[typ].Fields {
			if f.Directives.ForName("deprecated") != nil || chosen[f.Name] {
				continue
			}
			if reason := excluded[typ+"."+f.Name]; reason == "" {
				t.Errorf("%s.%s is neither selected nor excluded with a reason", typ, f.Name)
			}
		}
	}
}

// The README's coverage sentence matches what the code wraps: every
// non-deprecated root field of the target schema whose name the non-test
// sources use, outside comments.
func TestREADMECoverageIsCurrent(t *testing.T) {
	var src strings.Builder
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				src.WriteString(line + "\n")
			}
		}
	}
	code := src.String()
	count := func(def *ast.Definition) (wrapped, total int) {
		for _, f := range def.Fields {
			if f.Directives.ForName("deprecated") != nil || strings.HasPrefix(f.Name, "__") {
				continue
			}
			total++
			if regexp.MustCompile(`\b` + f.Name + `\b`).MatchString(code) {
				wrapped++
			}
		}
		return
	}
	qw, qt := count(schema.Query)
	mw, mt := count(schema.Mutation)
	sw, st := count(schema.Subscription)
	want := fmt.Sprintf("**%d of Stash's %d queries, %d of its %d mutations and %d of its %d subscriptions**", qw, qt, mw, mt, sw, st)
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), want) {
		t.Errorf("README.md should say %s", want)
	}
}
