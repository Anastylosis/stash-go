package stash

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindNamedReturnsFirstMatch(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findTags":{"tags":[{"id":"7","name":"anal"}]}}}`))
	id, found, err := c.FindTagIDByName(context.Background(), "anal")
	if err != nil || !found {
		t.Fatalf("FindTagIDByName: %v, found=%v", err, found)
	}
	if id != "7" {
		t.Errorf("id = %q, want 7", id)
	}
}

func TestFindNamedEmptyIsNotAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findStudios":{"studios":[]}}}`))
	id, found, err := c.FindStudioIDByName(context.Background(), "nope")
	if err != nil {
		t.Fatalf("FindStudioIDByName: %v", err)
	}
	if found || id != "" {
		t.Errorf("got (%q, %v), want an empty id and found=false", id, found)
	}
}

func TestCreateReturnsID(t *testing.T) {
	_, c := server(t, reply(`{"data":{"performerCreate":{"id":"42"}}}`))
	id, err := c.CreatePerformer(context.Background(), "Someone")
	if err != nil {
		t.Fatalf("CreatePerformer: %v", err)
	}
	if id != "42" {
		t.Errorf("id = %q, want 42", id)
	}
}

func TestCreateWithoutIDIsAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"studioCreate":{"id":""}}}`))
	if _, err := c.CreateStudio(context.Background(), "X"); err == nil {
		t.Fatal("want an error when the server returns no id")
	}
}

// EnsureTag must check aliases before creating: Stash treats aliases as
// first-class, so a tag can already exist under a name the caller does not
// know, and creating blindly makes a duplicate.
func TestEnsureTagChecksAliasBeforeCreating(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		queries = append(queries, string(body))
		switch {
		case strings.Contains(string(body), "aliases"):
			_, _ = io.WriteString(w, `{"data":{"findTags":{"tags":[{"id":"9","name":"canonical","aliases":["synonym"]}]}}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{"findTags":{"tags":[]}}}`)
		}
	}))
	defer srv.Close()

	id, err := NewClient(srv.URL).EnsureTag(context.Background(), "synonym")
	if err != nil {
		t.Fatalf("EnsureTag: %v", err)
	}
	if id != "9" {
		t.Errorf("id = %q, want the alias match 9", id)
	}
	if len(queries) != 2 {
		t.Fatalf("made %d queries, want 2 (name then alias)", len(queries))
	}
	for _, q := range queries {
		if strings.Contains(q, "tagCreate") {
			t.Error("EnsureTag created a duplicate despite an alias match")
		}
	}
}

func TestEnsureCreatesWhenAbsent(t *testing.T) {
	created := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "studioCreate") {
			created = true
			_, _ = io.WriteString(w, `{"data":{"studioCreate":{"id":"new"}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"findStudios":{"studios":[]}}}`)
	}))
	defer srv.Close()

	id, err := NewClient(srv.URL).EnsureStudio(context.Background(), "Fresh")
	if err != nil {
		t.Fatalf("EnsureStudio: %v", err)
	}
	if !created || id != "new" {
		t.Errorf("created=%v id=%q, want true/new", created, id)
	}
}

func TestEnsureDoesNotCreateWhenPresent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "performerCreate") {
			t.Error("EnsurePerformer created a performer that already existed")
		}
		_, _ = io.WriteString(w, `{"data":{"findPerformers":{"performers":[{"id":"5","name":"X"}]}}}`)
	}))
	defer srv.Close()

	id, err := NewClient(srv.URL).EnsurePerformer(context.Background(), "X")
	if err != nil {
		t.Fatalf("EnsurePerformer: %v", err)
	}
	if id != "5" {
		t.Errorf("id = %q, want 5", id)
	}
}

func TestCreateTagReturnsItsID(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagCreate":{"id":"11"}}}`))
	defer srv.Close()

	id, err := NewClient(srv.URL).CreateTag(context.Background(), "a new tag")
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if id != "11" {
		t.Errorf("id = %q", id)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables)
	if !strings.Contains(string(b), "a new tag") {
		t.Errorf("variables = %s", b)
	}
}

// findCases drives the three lookups through one table, since they share
// findNamed and must all reject what Stash's LIKE lets through.
var findCases = []struct {
	name string
	list string
	op   string
	find func(c *Client, name string) (string, bool, error)
}{
	{"tag", "tags", "findTags", func(c *Client, n string) (string, bool, error) { return c.FindTagIDByName(context.Background(), n) }},
	{"studio", "studios", "findStudios", func(c *Client, n string) (string, bool, error) { return c.FindStudioIDByName(context.Background(), n) }},
	{"performer", "performers", "findPerformers", func(c *Client, n string) (string, bool, error) {
		return c.FindPerformerIDByName(context.Background(), n)
	}},
}

func namedReply(op, list string, items ...string) string {
	return `{"data":{"` + op + `":{"` + list + `":[` + strings.Join(items, ",") + `]}}}`
}

func item(id, name string) string { return `{"id":"` + id + `","name":"` + name + `"}` }

func TestFindNamedChecksTheReturnedName(t *testing.T) {
	for _, tc := range findCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, c := range []struct {
				label, ask string
				items      []string
				wantID     string
				wantFound  bool
			}{
				{"exact hit", "fss_import", []string{item("1", "fss_import")}, "1", true},
				{"wildcard-only hit rejected", "fss_import", []string{item("2", "fssXimport")}, "", false},
				{"percent wildcard rejected", "100%", []string{item("2", "100 things")}, "", false},
				{"case-differing hit", "joi", []string{item("3", "JOI")}, "3", true},
				{"exact chosen among several", "fss_import", []string{item("2", "fssXimport"), item("1", "fss_import"), item("4", "FSS_IMPORT")}, "1", true},
				{"exact case beats folded case", "joi", []string{item("3", "JOI"), item("5", "joi")}, "5", true},
				{"folded kept when no exact", "fss_import", []string{item("2", "fssXimport"), item("4", "FSS_IMPORT")}, "4", true},
			} {
				_, cl := server(t, reply(namedReply(tc.op, tc.list, c.items...)))
				id, found, err := tc.find(cl, c.ask)
				if err != nil {
					t.Fatalf("%s: %v", c.label, err)
				}
				if id != c.wantID || found != c.wantFound {
					t.Errorf("%s: got (%q, %v), want (%q, %v)", c.label, id, found, c.wantID, c.wantFound)
				}
			}
		})
	}
}

// The exact entity can sit behind a full page of wildcard matches, so the
// lookup has to keep reading until it finds it or runs out.
func TestFindNamedReadsPastAPageOfWildcardMatches(t *testing.T) {
	for _, tc := range findCases {
		t.Run(tc.name, func(t *testing.T) {
			var pages []float64
			_, cl := server(t, func(w http.ResponseWriter, r *http.Request) {
				var req graphqlRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				f := req.Variables["f"].(map[string]any)
				if f["per_page"] != float64(namedPageSize) {
					t.Errorf("per_page = %v, want %d", f["per_page"], namedPageSize)
				}
				page := f["page"].(float64)
				pages = append(pages, page)
				var items []string
				if page == 1 {
					for i := 0; i < namedPageSize; i++ {
						items = append(items, item("w", "fssXimport"))
					}
				} else {
					items = []string{item("9", "fss_import")}
				}
				_, _ = io.WriteString(w, namedReply(tc.op, tc.list, items...))
			})
			id, found, err := tc.find(cl, "fss_import")
			if err != nil || !found || id != "9" {
				t.Fatalf("got (%q, %v, %v), want (9, true, nil)", id, found, err)
			}
			if len(pages) != 2 {
				t.Errorf("read pages %v, want 2", pages)
			}
		})
	}
}

func TestFindNamedStopsAtTheLastPage(t *testing.T) {
	calls := 0
	_, cl := server(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		var items []string
		if calls == 1 {
			for i := 0; i < namedPageSize; i++ {
				items = append(items, item("w", "fssXimport"))
			}
		}
		_, _ = io.WriteString(w, namedReply("findTags", "tags", items...))
	})
	if _, found, err := cl.FindTagIDByName(context.Background(), "fss_import"); err != nil || found {
		t.Fatalf("got found=%v err=%v, want not found", found, err)
	}
	if calls != 2 {
		t.Errorf("made %d requests, want 2", calls)
	}
}

// Stash refuses a tag whose name differs from an existing one only in case,
// so EnsureTag must find JOI for "joi" and never try to create it.
func TestEnsureTagFindsATagThatDiffersInCase(t *testing.T) {
	_, cl := server(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "tagCreate") {
			t.Error("EnsureTag tried to create a tag that exists under another case")
		}
		_, _ = io.WriteString(w, namedReply("findTags", "tags", item("3", "JOI")))
	})
	id, err := cl.EnsureTag(context.Background(), "joi")
	if err != nil || id != "3" {
		t.Fatalf("EnsureTag = (%q, %v), want 3", id, err)
	}
}

// A wildcard-only candidate must not stop EnsureTag creating the real tag.
func TestEnsureTagCreatesWhenOnlyAWildcardMatches(t *testing.T) {
	created := false
	_, cl := server(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(body), "tagCreate"):
			created = true
			_, _ = io.WriteString(w, `{"data":{"tagCreate":{"id":"new"}}}`)
		case strings.Contains(string(body), "aliases"):
			_, _ = io.WriteString(w, namedReply("findTags", "tags"))
		default:
			_, _ = io.WriteString(w, namedReply("findTags", "tags", item("2", "fssXimport")))
		}
	})
	id, err := cl.EnsureTag(context.Background(), "fss_import")
	if err != nil || id != "new" || !created {
		t.Fatalf("EnsureTag = (%q, %v), created=%v; want a new tag", id, err, created)
	}
}

func aliasTag(id string, aliases ...string) string {
	b, _ := json.Marshal(aliases)
	return `{"id":"` + id + `","aliases":` + string(b) + `}`
}

func TestFindTagByAliasChecksTheReturnedAliases(t *testing.T) {
	for _, c := range []struct {
		label, ask string
		items      []string
		wantID     string
		wantFound  bool
	}{
		{"exact hit", "fss_import", []string{aliasTag("1", "other", "fss_import")}, "1", true},
		{"wildcard-only hit rejected", "fss_import", []string{aliasTag("2", "fssXimport")}, "", false},
		{"percent wildcard rejected", "100%", []string{aliasTag("2", "100 things")}, "", false},
		{"case-differing hit", "joi", []string{aliasTag("3", "JOI")}, "3", true},
		{"exact chosen among several", "fss_import", []string{aliasTag("2", "fssXimport"), aliasTag("1", "fss_import"), aliasTag("4", "FSS_IMPORT")}, "1", true},
		{"exact case beats folded case", "joi", []string{aliasTag("3", "JOI"), aliasTag("5", "joi")}, "5", true},
		{"folded kept when no exact", "fss_import", []string{aliasTag("2", "fssXimport"), aliasTag("4", "FSS_IMPORT")}, "4", true},
		{"a tag whose name matches but no alias does", "x", []string{aliasTag("6")}, "", false},
	} {
		_, cl := server(t, reply(namedReply("findTags", "tags", c.items...)))
		id, found, err := cl.FindTagIDByAlias(context.Background(), c.ask)
		if err != nil {
			t.Fatalf("%s: %v", c.label, err)
		}
		if id != c.wantID || found != c.wantFound {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.label, id, found, c.wantID, c.wantFound)
		}
	}
}

func TestFindTagByAliasReadsPastAPageOfWildcardMatches(t *testing.T) {
	var pages []float64
	_, cl := server(t, func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !strings.Contains(req.Query, "aliases") || !strings.Contains(req.Query, "id aliases") {
			t.Errorf("aliases not selected: %s", req.Query)
		}
		f := req.Variables["f"].(map[string]any)
		if f["per_page"] != float64(namedPageSize) {
			t.Errorf("per_page = %v, want %d", f["per_page"], namedPageSize)
		}
		page := f["page"].(float64)
		pages = append(pages, page)
		var items []string
		if page == 1 {
			for i := 0; i < namedPageSize; i++ {
				items = append(items, aliasTag("w", "fssXimport"))
			}
		} else {
			items = []string{aliasTag("9", "fss_import")}
		}
		_, _ = io.WriteString(w, namedReply("findTags", "tags", items...))
	})
	id, found, err := cl.FindTagIDByAlias(context.Background(), "fss_import")
	if err != nil || !found || id != "9" {
		t.Fatalf("got (%q, %v, %v), want (9, true, nil)", id, found, err)
	}
	if len(pages) != 2 {
		t.Errorf("read pages %v, want 2", pages)
	}
}

func TestFindTagByAliasStopsAtTheLastPage(t *testing.T) {
	calls := 0
	_, cl := server(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		var items []string
		if calls == 1 {
			for i := 0; i < namedPageSize; i++ {
				items = append(items, aliasTag("w", "fssXimport"))
			}
		}
		_, _ = io.WriteString(w, namedReply("findTags", "tags", items...))
	})
	if _, found, err := cl.FindTagIDByAlias(context.Background(), "fss_import"); err != nil || found {
		t.Fatalf("got found=%v err=%v, want not found", found, err)
	}
	if calls != 2 {
		t.Errorf("made %d requests, want 2", calls)
	}
}
