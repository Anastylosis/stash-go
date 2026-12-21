package stash

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestStashBoxesDecodes(t *testing.T) {
	_, c := server(t, reply(`{"data":{"configuration":{"general":{"stashBoxes":[
		{"endpoint":"https://example.test/graphql","name":"Example"}]}}}}`))

	boxes, err := c.StashBoxes(context.Background())
	if err != nil {
		t.Fatalf("StashBoxes: %v", err)
	}
	if len(boxes) != 1 || boxes[0].Endpoint != "https://example.test/graphql" {
		t.Errorf("boxes = %+v", boxes)
	}
}

// The API key is the server's credential for a third party, and a struct
// field for it is an invitation to log one.
func TestStashBoxesDoesNotCarryTheAPIKey(t *testing.T) {
	if _, ok := reflect.TypeOf(StashBox{}).FieldByName("APIKey"); ok {
		t.Error("StashBox has an APIKey field")
	}
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"configuration":{"general":{"stashBoxes":[]}}}}`))
	defer srv.Close()

	if _, err := NewClient(srv.URL).StashBoxes(context.Background()); err != nil {
		t.Fatalf("StashBoxes: %v", err)
	}
	if strings.Contains(capt.reqs[0].Query, "api_key") {
		t.Errorf("the query asks for the API key: %s", capt.reqs[0].Query)
	}
}

func TestScrapePerformersDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSinglePerformer":[{
		"name":"Example Performer","gender":"FEMALE","country":"US","height":"167",
		"aliases":"Alias One, Alias Two","images":["https://example.test/1","https://example.test/2"],
		"remote_site_id":"abc-123"}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapePerformers(context.Background(), "https://example.test/graphql", "abc-123")
	if err != nil {
		t.Fatalf("ScrapePerformers: %v", err)
	}
	if len(got) != 1 || got[0].RemoteSiteID != "abc-123" {
		t.Fatalf("scraped = %+v", got)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["source"])
	if !strings.Contains(string(b), "stash_box_endpoint") {
		t.Errorf("source = %s", b)
	}
}

func TestScrapePerformersRequiresBothArguments(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if _, err := c.ScrapePerformers(context.Background(), "", "x"); err == nil {
		t.Error("want an error without an endpoint")
	}
	if _, err := c.ScrapePerformers(context.Background(), "https://example.test/graphql", ""); err == nil {
		t.Error("want an error without a query")
	}
}

// The conversion is the fiddly part: strings to numbers, one comma-separated
// string to a list, and the first image out of many.
func TestScrapedPerformerInput(t *testing.T) {
	in := ScrapedPerformer{
		Name:         "Example Performer",
		Height:       "167 cm",
		Weight:       "55",
		Aliases:      "Alias One, Alias Two ,, ",
		Images:       []string{"https://example.test/1", "https://example.test/2"},
		RemoteSiteID: "abc-123",
	}.Input("https://example.test/graphql")

	if in.HeightCM != 167 {
		t.Errorf("HeightCM = %d, want 167", in.HeightCM)
	}
	if in.Weight != 55 {
		t.Errorf("Weight = %d, want 55", in.Weight)
	}
	if !reflect.DeepEqual(in.Aliases, []string{"Alias One", "Alias Two"}) {
		t.Errorf("Aliases = %q", in.Aliases)
	}
	if in.Image != "https://example.test/1" {
		t.Errorf("Image = %q, want the first", in.Image)
	}
	if len(in.StashIDs) != 1 || in.StashIDs[0].ID != "abc-123" {
		t.Errorf("StashIDs = %+v", in.StashIDs)
	}
}

func TestScrapedPerformerInputWithNothingToConvert(t *testing.T) {
	in := ScrapedPerformer{Name: "Example"}.Input("")
	if in.HeightCM != 0 || in.Weight != 0 || in.Aliases != nil || in.Image != "" {
		t.Errorf("input = %+v", in)
	}
	// No endpoint means no stash id to record it against, and a stash id
	// with an empty endpoint matches nothing later.
	if len(in.StashIDs) != 0 {
		t.Errorf("StashIDs = %+v, want none", in.StashIDs)
	}
}

func TestMeasureIgnoresJunk(t *testing.T) {
	for in, want := range map[string]int{"167": 167, "167 cm": 167, "167CM": 167, "": 0, "tall": 0, "-5": 0,
		`5'7"`: 0, "1.70 m": 0, "125 lbs": 0} {
		if got := measure(in, "cm"); got != want {
			t.Errorf("measure(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestScrapeScenesDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSingleScene":[{
		"title":"A Scene","code":"CODE1","date":"2010-07-21","duration":1479,
		"remote_site_id":"abc-123",
		"studio":{"name":"A Studio","stored_id":"3"},
		"performers":[{"name":"Someone","stored_id":"5"}],
		"tags":[{"name":"a tag"}]}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapeScenes(context.Background(), "https://example.test/graphql", "CODE1")
	if err != nil {
		t.Fatalf("ScrapeScenes: %v", err)
	}
	if len(got) != 1 || got[0].Duration != 1479 || got[0].Studio == nil || got[0].Studio.StoredID != "3" {
		t.Fatalf("scraped = %+v", got)
	}
	// stored_id is what says the box's performer is already in the library,
	// and is the difference between finding one and creating a second.
	if len(got[0].Performers) != 1 || got[0].Performers[0].StoredID != "5" {
		t.Errorf("performers = %+v", got[0].Performers)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"query"`) {
		t.Errorf("input = %s", b)
	}
}

// Matching on the file's fingerprints rather than on text, which is a
// different input field and the difference between exact and fuzzy.
func TestScrapeSceneByIDSendsTheSceneID(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSingleScene":[]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapeSceneByID(context.Background(), "https://example.test/graphql", "36")
	if err != nil {
		t.Fatalf("ScrapeSceneByID: %v", err)
	}
	// An empty result is the ordinary answer for a library the box does not
	// cover, not a failure.
	if len(got) != 0 {
		t.Errorf("scraped = %+v", got)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"scene_id":"36"`) {
		t.Errorf("input = %s", b)
	}
}

func TestScrapeSceneCallsNeedBothArguments(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if _, err := c.ScrapeScenes(context.Background(), "", "x"); err == nil {
		t.Error("want an error without an endpoint")
	}
	if _, err := c.ScrapeSceneByID(context.Background(), "https://example.test/graphql", ""); err == nil {
		t.Error("want an error without a scene id")
	}
}

func TestScrapeMultiScenesKeepsResultsParallelToInput(t *testing.T) {
	capt := &capture{}
	// The middle scene is one the stash-box does not know: its entry is
	// empty rather than absent, which is what keeps the slices aligned.
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeMultiScenes":[
		[{"title":"First","remote_site_id":"aaa"}],
		[],
		[{"title":"Third","remote_site_id":"ccc"},{"title":"Third alt","remote_site_id":"ddd"}]
	]}}`))
	defer srv.Close()

	ids := []string{"1", "2", "3"}
	got, err := NewClient(srv.URL).ScrapeMultiScenes(context.Background(), "https://box.test/graphql", ids)
	if err != nil {
		t.Fatalf("ScrapeMultiScenes: %v", err)
	}
	if len(got) != len(ids) {
		t.Fatalf("len(got) = %d, want one entry per scene (%d)", len(got), len(ids))
	}
	if len(got[0]) != 1 || got[0][0].RemoteSiteID != "aaa" {
		t.Errorf("scene 1 = %+v", got[0])
	}
	if len(got[1]) != 0 {
		t.Errorf("unmatched scene 2 = %+v, want empty", got[1])
	}
	if len(got[2]) != 2 {
		t.Errorf("scene 3 = %+v, want 2 candidates", got[2])
	}

	vars := capt.reqs[0].Variables
	src, _ := vars["source"].(map[string]any)
	if src["stash_box_endpoint"] != "https://box.test/graphql" {
		t.Errorf("source = %v", src)
	}
	in, _ := vars["input"].(map[string]any)
	sent, _ := in["scene_ids"].([]any)
	if len(sent) != 3 || sent[0] != "1" || sent[2] != "3" {
		t.Errorf("scene_ids = %v, want all three in order", in["scene_ids"])
	}
}

func TestScrapeSceneURLDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSceneURL":{
		"title":"A Scene","code":"CODE1","remote_site_id":"abc-123",
		"studio":{"name":"A Studio","stored_id":"3"},
		"performers":[{"name":"Someone","stored_id":"5"}]}}}`))
	defer srv.Close()

	got, found, err := NewClient(srv.URL).ScrapeSceneURL(context.Background(), "https://studio.example/scenes/1")
	if err != nil {
		t.Fatalf("ScrapeSceneURL: %v", err)
	}
	if !found {
		t.Fatal("found = false, want true")
	}
	if got.Title != "A Scene" || got.RemoteSiteID != "abc-123" {
		t.Errorf("scraped = %+v", got)
	}
	if got.Studio == nil || got.Studio.StoredID != "3" {
		t.Errorf("studio = %+v", got.Studio)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["url"])
	if string(b) != `"https://studio.example/scenes/1"` {
		t.Errorf("url = %s", b)
	}
}

// A null result is the ordinary answer for a URL no scraper recognises, not
// a failure.
func TestScrapeSceneURLNullIsNotFoundNotError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"scrapeSceneURL":null}}`))

	got, found, err := c.ScrapeSceneURL(context.Background(), "https://unknown.example/1")
	if err != nil {
		t.Fatalf("ScrapeSceneURL: %v", err)
	}
	if found {
		t.Errorf("found = true, want false")
	}
	if got.Title != "" || got.RemoteSiteID != "" || got.Studio != nil {
		t.Errorf("scraped = %+v, want the zero value", got)
	}
}

func TestScrapeSceneURLRequiresAURL(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if _, _, err := c.ScrapeSceneURL(context.Background(), ""); err == nil {
		t.Error("want an error without a url")
	}
}

func TestScrapeSceneURLSurfacesTypedError(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"scraper timed out"}]}`))

	_, _, err := c.ScrapeSceneURL(context.Background(), "https://studio.example/scenes/1")
	if err == nil {
		t.Fatal("want an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Errorf("err = %v, want an *APIError", err)
	}
}

func TestScrapeMultiScenesEmptyInputMakesNoRequest(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeMultiScenes":[]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapeMultiScenes(context.Background(), "https://box.test/graphql", nil)
	if err != nil || got != nil {
		t.Errorf("got (%v, %v), want (nil, nil)", got, err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("made %d request(s) for no scenes", len(capt.reqs))
	}
	if _, err := NewClient(srv.URL).ScrapeMultiScenes(context.Background(), "", []string{"1"}); err == nil {
		t.Error("no endpoint was allowed")
	}
}

func TestScrapePerformerURLPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapePerformerURL":{
		"name":"Example Performer","gender":"FEMALE","height":"167 cm","career_length":"2010 - ",
		"career_start":"2010","career_end":"","aliases":"A, B","urls":["https://x.test/p/1"],
		"images":["https://x.test/i.jpg"],"remote_site_id":"r1","stored_id":"12",
		"tags":[{"name":"t","stored_id":"3"}]}}}`))
	defer srv.Close()

	got, found, err := NewClient(srv.URL).ScrapePerformerURL(context.Background(), "https://x.test/p/1")
	if err != nil || !found {
		t.Fatalf("ScrapePerformerURL: found=%v err=%v", found, err)
	}
	if got.Name != "Example Performer" || got.CareerStart != "2010" || got.StoredID != "12" ||
		len(got.Tags) != 1 || got.Tags[0].StoredID != "3" {
		t.Errorf("got %+v", got)
	}
	if in := got.Input(""); in.HeightCM != 167 || len(in.Aliases) != 2 {
		t.Errorf("Input() = %+v", in)
	}
	if !strings.HasPrefix(capt.reqs[0].Query, `query($url: String!) { scrapePerformerURL(url: $url) {`) ||
		!strings.Contains(capt.reqs[0].Query, "career_start career_end") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	if capt.reqs[0].Variables["url"] != "https://x.test/p/1" || len(capt.reqs[0].Variables) != 1 {
		t.Errorf("variables = %v", capt.reqs[0].Variables)
	}
}

func TestScrapePerformerURLNoMatchIsNotAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"scrapePerformerURL":null}}`))
	got, found, err := c.ScrapePerformerURL(context.Background(), "https://nothing.test/p")
	if err != nil || found || got.Name != "" {
		t.Errorf("got (%+v, %v, %v)", got, found, err)
	}
	if _, _, err := c.ScrapePerformerURL(context.Background(), ""); err == nil {
		t.Error("no url: want an error")
	}
}

func TestScrapeStudiosPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSingleStudio":[
		{"stored_id":"4","name":"Example Studio","urls":["https://studio.test","https://alt.test"],
		 "image":"https://x.test/logo.png","details":"About.","aliases":"ES, Example",
		 "remote_site_id":"s-1","parent":{"stored_id":null,"name":"Network","remote_site_id":"s-0"},
		 "tags":[{"name":"t","stored_id":null}]}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapeStudios(context.Background(), "https://box.test/graphql", "Example")
	if err != nil {
		t.Fatalf("ScrapeStudios: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	s := got[0]
	if s.Name != "Example Studio" || s.StoredID != "4" || s.RemoteSiteID != "s-1" || s.Aliases != "ES, Example" ||
		s.Parent == nil || s.Parent.Name != "Network" || s.Parent.RemoteSiteID != "s-0" || len(s.Tags) != 1 {
		t.Errorf("studio = %+v", s)
	}
	if s.URL != "https://studio.test" || len(s.URLs) != 2 {
		t.Errorf("URL = %q, URLs = %v; want URL to be the first of URLs", s.URL, s.URLs)
	}
	if !strings.Contains(capt.reqs[0].Query, "scrapeSingleStudio(source: $source, input: $input)") ||
		!strings.Contains(capt.reqs[0].Query, "ScrapeSingleStudioInput!") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	src, _ := json.Marshal(capt.reqs[0].Variables["source"])
	in, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(src) != `{"stash_box_endpoint":"https://box.test/graphql"}` || string(in) != `{"query":"Example"}` {
		t.Errorf("source = %s, input = %s", src, in)
	}
}

func TestScrapeTagsPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeSingleTag":[
		{"stored_id":null,"name":"Example Tag","description":"A tag.","alias_list":["ET","Ex"],
		 "remote_site_id":"t-1","parent":{"stored_id":"9","name":"Category","remote_site_id":"t-0"}}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ScrapeTags(context.Background(), "https://box.test/graphql", "Example")
	if err != nil {
		t.Fatalf("ScrapeTags: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Example Tag" || got[0].Description != "A tag." ||
		len(got[0].Aliases) != 2 || got[0].RemoteSiteID != "t-1" ||
		got[0].Parent == nil || got[0].Parent.StoredID != "9" {
		t.Errorf("got %+v", got)
	}
	if !strings.Contains(capt.reqs[0].Query, "scrapeSingleTag(source: $source, input: $input)") ||
		!strings.Contains(capt.reqs[0].Query, "ScrapeSingleTagInput!") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	src, _ := json.Marshal(capt.reqs[0].Variables["source"])
	in, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(src) != `{"stash_box_endpoint":"https://box.test/graphql"}` || string(in) != `{"query":"Example"}` {
		t.Errorf("source = %s, input = %s", src, in)
	}
}

func TestScrapeStudiosAndTagsRequireBothArguments(t *testing.T) {
	c := NewClient("http://unused.invalid")
	ctx := context.Background()
	if _, err := c.ScrapeStudios(ctx, "", "x"); err == nil {
		t.Error("ScrapeStudios with no endpoint: want an error")
	}
	if _, err := c.ScrapeStudios(ctx, "https://box.test/graphql", ""); err == nil {
		t.Error("ScrapeStudios with no query: want an error")
	}
	if _, err := c.ScrapeTags(ctx, "", "x"); err == nil {
		t.Error("ScrapeTags with no endpoint: want an error")
	}
	if _, err := c.ScrapeTags(ctx, "https://box.test/graphql", ""); err == nil {
		t.Error("ScrapeTags with no query: want an error")
	}
}

func TestListScrapersPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"listScrapers":[
		{"id":"ExampleSite","name":"Example Site",
		 "performer":{"urls":["site.test/people/"],"supported_scrapes":["NAME","FRAGMENT","URL"]},
		 "scene":{"urls":["site.test/videos/"],"supported_scrapes":["FRAGMENT","NAME","URL"]}},
		{"id":"SearchOnly","name":"Search Only","performer":null,
		 "scene":{"urls":null,"supported_scrapes":["NAME"]}}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).ListScrapers(context.Background(), ScrapesPerformers, ScrapesScenes)
	if err != nil {
		t.Fatalf("ListScrapers: %v", err)
	}
	if len(got) != 2 || got[0].ID != "ExampleSite" || got[0].Performer == nil ||
		got[0].Performer.URLs[0] != "site.test/people/" || len(got[0].Scene.SupportedScrapes) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got[1].Performer != nil || got[1].Scene == nil || got[1].Scene.URLs != nil {
		t.Errorf("sparse scraper = %+v", got[1])
	}
	if !strings.Contains(capt.reqs[0].Query, "query($types: [ScrapeContentType!]!) { listScrapers(types: $types) {") {
		t.Errorf("query = %s", capt.reqs[0].Query)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables)
	if string(b) != `{"types":["PERFORMER","SCENE"]}` {
		t.Errorf("variables = %s", b)
	}
}

func TestListScrapersRequiresAType(t *testing.T) {
	if _, err := NewClient("http://unused.invalid").ListScrapers(context.Background()); err == nil {
		t.Error("no types: want an error")
	}
}

func TestReloadScrapersPinsTheRequest(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"reloadScrapers":true}}`))
	defer srv.Close()
	if err := NewClient(srv.URL).ReloadScrapers(context.Background()); err != nil {
		t.Fatalf("ReloadScrapers: %v", err)
	}
	if capt.reqs[0].Query != `mutation { reloadScrapers }` || len(capt.reqs[0].Variables) != 0 {
		t.Errorf("request = %q %v", capt.reqs[0].Query, capt.reqs[0].Variables)
	}
}

func TestScrapedSceneCarriesFingerprints(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"scrapeMultiScenes":[[{"title":"First",
		"fingerprints":[{"algorithm":"OSHASH","hash":"abc","duration":1800,"submissions":3},{"algorithm":"PHASH","hash":"def","duration":1799}]}]]}}`))
	defer srv.Close()
	got, err := NewClient(srv.URL).ScrapeMultiScenes(context.Background(), "https://box.test/graphql", []string{"1"})
	if err != nil {
		t.Fatal(err)
	}
	fps := got[0][0].Fingerprints
	if len(fps) != 2 || fps[0] != (ScrapedFingerprint{Algorithm: "OSHASH", Hash: "abc", Duration: 1800, Submissions: 3}) {
		t.Errorf("fingerprints = %+v", fps)
	}
	if !strings.Contains(capt.reqs[0].Query, "fingerprints { algorithm hash duration submissions }") {
		t.Error("the query does not ask for fingerprints")
	}
}

func TestScrapedPerformerInputFallsBackToCareerLength(t *testing.T) {
	for _, c := range []struct{ length, start, end string }{
		{"2010 - 2015", "2010", "2015"},
		{"2010 -", "2010", ""},
		{"2010 - Present", "2010", ""},
		{"2010", "2010", ""},
		{"", "", ""},
		{"active", "", ""},
	} {
		in := ScrapedPerformer{CareerLength: c.length}.Input("")
		if in.CareerStart != c.start || in.CareerEnd != c.end {
			t.Errorf("%q gave %q..%q, want %q..%q", c.length, in.CareerStart, in.CareerEnd, c.start, c.end)
		}
	}
	in := ScrapedPerformer{CareerLength: "1999 - 2001", CareerStart: "2000"}.Input("")
	if in.CareerStart != "2000" || in.CareerEnd != "" {
		t.Errorf("career_start did not win over career_length: %q..%q", in.CareerStart, in.CareerEnd)
	}
}

// A stash-box fills only the studio's urls.
func TestScrapedSceneStudioHasItsURL(t *testing.T) {
	_, c := server(t, reply(`{"data":{"scrapeSingleScene":[{"title":"x","studio":{"name":"s","url":null,"urls":["https://studio.test"]}}]}}`))
	got, err := c.ScrapeSceneByID(context.Background(), "https://box.test/graphql", "1")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	if got[0].Studio.URL != "https://studio.test" {
		t.Errorf("URL = %q", got[0].Studio.URL)
	}
}
