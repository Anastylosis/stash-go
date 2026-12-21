package stash

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// #1: Stash answers a query it rejects with HTTP 400 and GraphQL errors.
func TestRejectedQueryIsAnAPIError(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"errors":[{"message":"Cannot query field \"x\"","extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}],"data":null}`)
	})
	_, err := c.Execute(context.Background(), `{ nope }`, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 || apiErr.Errors[0].Extensions["code"] != "GRAPHQL_VALIDATION_FAILED" {
		t.Fatalf("err = %#v", err)
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		t.Error("a rejected query also matched *HTTPError")
	}
}

func TestNonGraphQLErrorBodyStaysAnHTTPError(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `<html>login</html>`)
	})
	var httpErr *HTTPError
	if err := c.Ping(context.Background()); !errors.As(err, &httpErr) || httpErr.StatusCode != 401 || httpErr.Body != "<html>login</html>" {
		t.Fatalf("err = %#v", err)
	}
}

func TestGraphQLErrorsOnA503AreRetryable(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"errors":[{"message":"starting"}]}`)
	})
	if err := c.Ping(context.Background()); !IsRetryable(err) {
		t.Fatalf("IsRetryable(%v) = false", err)
	}
}

// #2: with no Sources, MetadataIdentify sends the server's defaults.
func TestMetadataIdentifyUsesTheServerDefaults(t *testing.T) {
	capt := &capture{}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		h := capt.handler(`{"data":{"configuration":{"defaults":{"identify":{"sources":[{"source":{"stash_box_endpoint":null,"scraper_id":"builtin_autotag"},"options":null}],"options":{"setOrganized":true,"fieldOptions":[],"performerGenders":null,"setCoverImage":false,"skipMultipleMatches":true,"skipMultipleMatchTag":null,"skipSingleNamePerformers":false,"skipSingleNamePerformerTag":null}}}}}}`)
		if calls == 2 {
			h = capt.handler(`{"data":{"metadataIdentify":"9"}}`)
		}
		h(w, r)
	}))
	defer srv.Close()
	job, err := NewClient(srv.URL).MetadataIdentify(context.Background(), IdentifyOptions{SceneIDs: []string{"1"}})
	if err != nil || job != "9" {
		t.Fatalf("job = %q, %v", job, err)
	}
	b, _ := json.Marshal(capt.reqs[1].Variables["input"])
	if !strings.Contains(string(b), `"scraper_id":"builtin_autotag"`) || !strings.Contains(string(b), `"setOrganized":true`) || !strings.Contains(string(b), `"sceneIDs":["1"]`) {
		t.Errorf("input = %s", b)
	}
}

// The job applies only the options it is sent, so the configured ones go along
// with sources the caller names too.
func TestMetadataIdentifySendsTheConfiguredOptionsWithNamedSources(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := `{"data":{"metadataIdentify":"9"}}`
		if len(capt.reqs) == 0 {
			body = `{"data":{"configuration":{"defaults":{"identify":{
				"sources":[{"source":{"stash_box_endpoint":"https://box.test/graphql","scraper_id":null},"options":{"setCoverImage":false}}],
				"options":{"skipMultipleMatches":true}}}}}}`
		}
		capt.handler(body)(w, r)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL).MetadataIdentify(context.Background(),
		IdentifyOptions{Sources: []string{"https://box.test/graphql", "a_scraper"}}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(capt.reqs[1].Variables["input"])
	want := `{"options":{"skipMultipleMatches":true},"sources":[{"options":{"setCoverImage":false},"source":{"stash_box_endpoint":"https://box.test/graphql"}},{"source":{"scraper_id":"a_scraper"}}]}`
	if string(b) != want {
		t.Errorf("input = %s\nwant    %s", b, want)
	}
}

func TestMetadataIdentifyWithoutSourcesOrDefaultsIsAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"configuration":{"defaults":{"identify":{"sources":[],"options":null}}}}}`))
	if _, err := c.MetadataIdentify(context.Background(), IdentifyOptions{}); err == nil || !strings.Contains(err.Error(), "no default identify sources") {
		t.Fatalf("err = %v", err)
	}
}

// #4: SaveSceneFilter refuses fields the saved notation is not rendered for,
// rather than saving a filter that matches more than was asked.
func TestSaveSceneFilterRefusesWhatItCannotSave(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c := NewClient(srv.URL)
	for name, f := range map[string]SceneFilter{
		"TitleContains":           {TitleContains: "beach"},
		"Missing":                 {Missing: "date"},
		"Resolution":              {ResolutionBelow: "FULL_HD"},
		"DurationMin/DurationMax": {DurationMin: 300},
		"MultiFile":               {MultiFile: new(bool)},
		"UpdatedAfter":            {UpdatedAfter: "2026-01-01"},
		"Criteria":                {Criteria: map[string]any{"interactive": true}},
	} {
		if _, err := c.SaveSceneFilter(context.Background(), "x", f, nil); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests", len(capt.reqs))
	}
}

func TestSavedStashIDCriterionKeepsTheEndpoint(t *testing.T) {
	yes := true
	got, err := NewClient("http://unused.invalid").savedSceneCriteria(context.Background(), SceneFilter{HasStashID: &yes, StashIDEndpoint: "https://box.test/graphql"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got["stash_id_endpoint"])
	if string(b) != `{"modifier":"NOT_NULL","value":{"endpoint":"https://box.test/graphql","stashID":""}}` {
		t.Errorf("criterion = %s", b)
	}
}

// #5: a cancel while a page is in flight keeps what was already collected.
func TestFindAllKeepsWhatItHasWhenCancelledMidRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	page := 0
	_, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		page++
		if page == 1 {
			_, _ = io.WriteString(w, `{"data":{"findScenes":{"count":5,"scenes":[{"id":"1"},{"id":"2"}]}}}`)
			return
		}
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
	})
	got, err := c.FindAllScenesSelecting(ctx, SceneFilter{}, "id", 2, nil)
	if !errors.Is(err, context.Canceled) || len(got) != 2 {
		t.Fatalf("got %d scenes, err %v; want the first page and context.Canceled", len(got), err)
	}
}

// #6: an empty list in MergeScenes' values empties it, as in UpdateScene.
func TestMergeScenesSendsAnEmptyList(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneMerge":{"id":"1"}}}`))
	defer srv.Close()
	if err := NewClient(srv.URL).MergeScenes(context.Background(), "1", []string{"2"}, &SceneUpdate{TagIDs: []string{}}, MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"values":{"id":"1","tag_ids":[]}`) {
		t.Errorf("input = %s", b)
	}
}

// #7: a missing marker is found == false, as for every other lookup.
func TestFindSceneMarkerNotFound(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"scene marker with id 99 not found","path":["findSceneMarkers"]}],"data":null}`))
	m, found, err := c.FindSceneMarker(context.Background(), "99")
	if err != nil || found || m != nil {
		t.Fatalf("got %v, %v, %v", m, found, err)
	}
	_, c = server(t, reply(`{"errors":[{"message":"database is locked"}],"data":null}`))
	if _, _, err := c.FindSceneMarker(context.Background(), "99"); err == nil {
		t.Error("another error was taken for not found")
	}
}

// #9: scrubbing the key from an error keeps the chain for errors.Is.
func TestRedactionKeepsTheErrorChain(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer slow.Close()
	c := NewClient(slow.URL, WithAPIKey("secretkey"))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var out strings.Builder
	_, _, err := c.Fetch(ctx, slow.URL+"/scene/1/funscript?apikey=secretkey", &out)
	if err == nil || strings.Contains(err.Error(), "secretkey") {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || !IsRetryable(err) {
		t.Errorf("errors.Is(DeadlineExceeded) = %v, IsRetryable = %v for %v", errors.Is(err, context.DeadlineExceeded), IsRetryable(err), err)
	}
}

// #10: Input maps a scraped gender to Stash's enum, dropping what is none.
func TestScrapedPerformerInputNormalisesGender(t *testing.T) {
	for in, want := range map[string]string{
		"FEMALE": "FEMALE", "Female": "FEMALE", " male ": "MALE", "Transgender Female": "TRANSGENDER_FEMALE",
		"non-binary": "NON_BINARY", "Intersex": "INTERSEX", "woman": "", "": "",
	} {
		if got := (ScrapedPerformer{Name: "x", Gender: in}).Input("").Gender; got != want {
			t.Errorf("%q gave %q, want %q", in, got, want)
		}
	}
}

// Round 2: two date bounds stay exclusive; an unparseable date and HasDate
// with a bound are refused.
func TestDateBoundsAreExclusiveAndChecked(t *testing.T) {
	c := NewClient("http://unused.invalid")
	ctx := context.Background()
	got, err := c.SceneFilterCriteria(ctx, SceneFilter{DateAfter: "2001-02-03", DateBefore: "2001-02-05"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got["date"])
	if string(b) != `{"modifier":"BETWEEN","value":"2001-02-04","value2":"2001-02-04"}` {
		t.Errorf("date = %s", b)
	}
	if _, err := c.SceneFilterCriteria(ctx, SceneFilter{DateAfter: "garbage"}); err == nil {
		t.Error("an unparseable date was accepted")
	}
	no := false
	if _, err := c.SceneFilterCriteria(ctx, SceneFilter{HasDate: &no, DateBefore: "2001-01-01"}); err == nil {
		t.Error("HasDate with a bound was accepted")
	}
}

// Round 2: UpdatedAfter must be RFC 3339; Stash compares it as text.
func TestUpdatedAfterMustBeRFC3339(t *testing.T) {
	c := NewClient("http://unused.invalid")
	if _, err := c.SceneFilterCriteria(context.Background(), SceneFilter{UpdatedAfter: "2026-12-19 14:51:34"}); err == nil {
		t.Error("a non-RFC 3339 timestamp was accepted")
	}
	if _, err := c.SceneFilterCriteria(context.Background(), SceneFilter{UpdatedAfter: "2026-12-19T14:51:34+01:00"}); err != nil {
		t.Error(err)
	}
}

// Round 2: Stash redirects an unauthenticated media request to /login;
// Fetch reports that as 401 instead of downloading the login page.
func TestFetchReportsALoginRedirectAs401(t *testing.T) {
	srv, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			_, _ = io.WriteString(w, "<html>login</html>")
			return
		}
		http.Redirect(w, r, "/login?returnURL=%2Fscene%2F5%2Fscreenshot", http.StatusFound)
	})
	var out strings.Builder
	_, _, err := c.Fetch(context.Background(), srv.URL+"/scene/5/screenshot", &out)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 401 || out.Len() != 0 {
		t.Fatalf("err = %v, wrote %q", err, out.String())
	}
}

func TestFetchStillFollowsOtherRedirects(t *testing.T) {
	srv, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/new" {
			_, _ = io.WriteString(w, "bytes")
			return
		}
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	var out strings.Builder
	if _, _, err := c.Fetch(context.Background(), srv.URL+"/old", &out); err != nil || out.String() != "bytes" {
		t.Fatalf("got %q, %v", out.String(), err)
	}
}

// Round 2: re-saving a scene filter without a FindFilter keeps the stored one.
func TestSaveSceneFilterKeepsTheStoredFindFilter(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(
		`{"data":{"findSavedFilters":[{"id":"3","mode":"SCENES","name":"n","find_filter":{"sort":"date","direction":"DESC","per_page":60},"object_filter":{},"ui_options":{"zoom":2}}]}}`,
		`{"data":{"saveFilter":{"id":"3"}}}`))
	defer srv.Close()
	yes := true
	if _, err := NewClient(srv.URL).SaveSceneFilter(context.Background(), "n", SceneFilter{Organized: &yes}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(capt.reqs[1].Variables["input"])
	if !strings.Contains(string(b), `"find_filter":{"direction":"DESC","per_page":60,"sort":"date"}`) || !strings.Contains(string(b), `"ui_options":{"zoom":2}`) {
		t.Errorf("input = %s", b)
	}
}

// Round 2: a rename in place sends the file's own folder as the destination.
func TestMoveFilesRenameInPlaceSendsTheFilesFolder(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(
		`{"data":{"findFile":{"parent_folder":{"id":"12"}}}}`,
		`{"data":{"moveFiles":true}}`))
	defer srv.Close()
	if err := NewClient(srv.URL).MoveFiles(context.Background(), []string{"40"}, MoveTarget{Basename: "new.mp4"}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(capt.reqs[1].Variables["input"])
	if string(b) != `{"destination_basename":"new.mp4","destination_folder_id":"12","ids":["40"]}` {
		t.Errorf("input = %s", b)
	}
}

// Round 2: a zero-padded marker id is still not found, not an error.
func TestFindSceneMarkerNotFoundWithAPaddedID(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"scene marker with id 999999 not found"}],"data":null}`))
	if _, found, err := c.FindSceneMarker(context.Background(), "0999999"); err != nil || found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
}

// Round 2: a URL that does not parse is quoted with the key scrubbed.
func TestUnparseableURLErrorIsScrubbed(t *testing.T) {
	c := NewClient("http://x.test", WithAPIKey("secretkey"))
	_, _, err := c.Fetch(context.Background(), "http://x/%zz?apikey=secretkey", io.Discard)
	if err == nil || strings.Contains(err.Error(), "secretkey") {
		t.Fatalf("err = %v", err)
	}
}

// Each of these would reach the server and do nothing, or half of it.
func TestCallsThatCannotWorkAreRefused(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c, ctx := NewClient(srv.URL), context.Background()

	if err := c.ConfigureGeneral(ctx, map[string]any{"username": "new"}); err == nil {
		t.Error("ConfigureGeneral: want a username without a password refused")
	}
	if _, err := c.MetadataAutoTag(ctx, AutoTagOptions{Paths: []string{"/media"}}); err == nil {
		t.Error("MetadataAutoTag: want paths alone refused")
	}
	for _, u := range []string{"", "http://stash.test", "?t=1"} {
		if _, _, err := c.Fetch(ctx, u, io.Discard); err == nil {
			t.Errorf("Fetch(%q): want an error, not the web UI's page", u)
		}
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests", len(capt.reqs))
	}
}

func TestGenerateAPIKeyWithoutAUsernameIsAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"generateAPIKey":""}}`))
	if _, err := c.GenerateAPIKey(context.Background()); err == nil {
		t.Error("GenerateAPIKey: want an error for an empty key")
	}
	if err := c.ClearAPIKey(context.Background()); err != nil {
		t.Errorf("ClearAPIKey: %v", err)
	}
}
