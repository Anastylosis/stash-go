package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindStudioByIDDecodes(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findStudio":{
		"id":"3","name":"Example Studio","details":"A studio.","scene_count":42,
		"o_counter":7,"scene_marker_count":5,
		"urls":["https://example.test"],"aliases":["Example"],
		"stash_ids":[{"endpoint":"https://example.test/graphql","stash_id":"abc"}],
		"parent_studio":{"id":"1","name":"Parent"}}}}`))

	s, found, err := c.FindStudio(context.Background(), "3")
	if err != nil || !found {
		t.Fatalf("FindStudio: %v, found=%v", err, found)
	}
	if s.SceneCount != 42 || s.OCounter != 7 || s.SceneMarkerCount != 5 || s.ParentStudio == nil || s.ParentStudio.Name != "Parent" {
		t.Errorf("studio = %+v", s)
	}
	if len(s.StashIDs) != 1 {
		t.Errorf("stash ids = %+v", s.StashIDs)
	}
}

func TestFindStudioByIDNotFound(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findStudio":null}}`))
	s, found, err := c.FindStudio(context.Background(), "404")
	if err != nil || found || s != nil {
		t.Errorf("got (%v, %v, %v)", s, found, err)
	}
}

// The same partial-update shape as scenes and performers: only what is set
// goes on the wire.
func TestUpdateStudioSendsOnlyWhatIsSet(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioUpdate":{"id":"3"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).UpdateStudio(context.Background(),
		StudioUpdate{ID: "3", Details: ptr("Only this.")}); err != nil {
		t.Fatalf("UpdateStudio: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	var in map[string]any
	_ = json.Unmarshal(b, &in)
	if len(in) != 2 || in["id"] != "3" || in["details"] != "Only this." {
		t.Errorf("input = %v", in)
	}
}

func TestUpdateStudioSendsChildIDs(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioUpdate":{"id":"3"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).UpdateStudio(context.Background(),
		StudioUpdate{ID: "3", ChildIDs: []string{"4", "5"}}); err != nil {
		t.Fatalf("UpdateStudio: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"child_ids":["4","5"],"id":"3"}` {
		t.Errorf("input = %s", b)
	}
}

func TestUpdateStudioNeedsAnID(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if err := c.UpdateStudio(context.Background(), StudioUpdate{Name: ptr("x")}); err == nil {
		t.Error("want an error without an id")
	}
	if _, err := c.CreateStudioFrom(context.Background(), StudioInput{}); err == nil {
		t.Error("want an error creating without a name")
	}
}

// A create must not carry an id, even when the caller reused a struct that
// had one.
func TestCreateStudioSendsWhatIsSet(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioCreate":{"id":"9"}}}`))
	defer srv.Close()

	id, err := NewClient(srv.URL).CreateStudioFrom(context.Background(), StudioInput{Name: "New Studio", URLs: []string{}})
	if err != nil || id != "9" {
		t.Fatalf("CreateStudioFrom = %q, %v", id, err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"name":"New Studio"}` {
		t.Errorf("input = %s", b)
	}
}

// The third state: a non-nil empty list empties it.
func TestUpdateStudioEmptiesAListGivenAnEmptyOne(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioUpdate":{"id":"3"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).UpdateStudio(context.Background(), StudioUpdate{ID: "3", Aliases: []string{}, Details: ptr("")}); err != nil {
		t.Fatalf("UpdateStudio: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"aliases":[],"details":"","id":"3"}` {
		t.Errorf("input = %s", b)
	}
}

func TestClearStudioFieldsPicksTheRightEmptyValue(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioUpdate":{"id":"3"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ClearStudioFields(context.Background(), "3", "details", "aliases", "child_ids", "parent_id"); err != nil {
		t.Fatalf("ClearStudioFields: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"aliases":[],"child_ids":[],"details":null,"id":"3","parent_id":null}` {
		t.Errorf("input = %s", b)
	}
}

func TestStudiosPagesAndCounts(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findStudios":{"count":9,"studios":[
		{"id":"3","name":"Example Studio","scene_count":42}]}}}`))
	defer srv.Close()

	got, count, err := NewClient(srv.URL).FindStudios(context.Background(), StudioFilter{}, 2, 25)
	if err != nil {
		t.Fatalf("FindStudios: %v", err)
	}
	if count != 9 || len(got) != 1 {
		t.Errorf("got %d of %d", len(got), count)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["filter"])
	if !strings.Contains(string(b), `"page":2`) || !strings.Contains(string(b), `"per_page":25`) {
		t.Errorf("filter = %s", b)
	}
}

func TestDeleteStudio(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studioDestroy":true}}`))
	defer srv.Close()
	c := NewClient(srv.URL)

	if err := c.DeleteStudio(context.Background(), "3"); err != nil {
		t.Fatalf("DeleteStudio: %v", err)
	}
	if got := capt.reqs[0].Variables["id"]; got != "3" {
		t.Errorf("id = %v", got)
	}
	if err := c.DeleteStudio(context.Background(), ""); err == nil {
		t.Error("want an error without an id")
	}
}

func TestDeleteStudios(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"studiosDestroy":true}}`))
	defer srv.Close()
	c := NewClient(srv.URL)

	if err := c.DeleteStudios(context.Background(), "3", "4"); err != nil {
		t.Fatalf("DeleteStudios: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["ids"])
	if string(b) != `["3","4"]` {
		t.Errorf("ids = %s", b)
	}
	// Nothing to delete is not a request worth making.
	if err := c.DeleteStudios(context.Background()); err != nil {
		t.Fatalf("DeleteStudios with no ids: %v", err)
	}
	if len(capt.reqs) != 1 {
		t.Errorf("sent %d requests, want 1", len(capt.reqs))
	}
}

func TestClearStudioFieldsRejectsSomethingThatIsNotAField(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if err := c.ClearStudioFields(context.Background(), "3", "details aliases"); err == nil {
		t.Error("want an error for something that is not a field name")
	}
	if err := c.ClearStudioFields(context.Background(), "", "details"); err == nil {
		t.Error("want an error without an id")
	}
	if err := c.ClearStudioFields(context.Background(), "3"); err != nil {
		t.Errorf("clearing nothing should be a no-op, got %v", err)
	}
}

func TestFindStudiosFiltersByNameAndAlias(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findStudios":{"count":3,"studios":[{"id":"1","name":"Example"}]}}}`))
	defer srv.Close()

	got, count, err := NewClient(srv.URL).FindStudios(context.Background(), StudioFilter{NameContains: "ex", AliasContains: "alt"}, 1, 10)
	if err != nil {
		t.Fatalf("FindStudios: %v", err)
	}
	if count != 3 || len(got) != 1 || got[0].Name != "Example" {
		t.Errorf("got %d of %d: %+v", len(got), count, got)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["studio_filter"])
	if !strings.Contains(string(b), `"aliases":{"modifier":"INCLUDES","value":"\"alt\""}`) ||
		!strings.Contains(string(b), `"name":{"modifier":"INCLUDES","value":"\"ex\""}`) {
		t.Errorf("filter = %s", b)
	}
	if len(StudioFilter{}.criteria()) != 0 {
		t.Error("an empty filter should filter nothing")
	}
}

func TestFindStudioIDByStashIDComparesExactly(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(`{"data":{"findStudios":{"studios":[
		{"id":"1","stash_ids":[{"endpoint":"https://a.test/graphql","stash_id":"ABC"}]},
		{"id":"2","stash_ids":[{"endpoint":"https://b.test/graphql","stash_id":"abc"}]},
		{"id":"3","stash_ids":[{"endpoint":"https://a.test/graphql","stash_id":"abc"}]}]}}}`))
	for endpoint, want := range map[string]string{"https://a.test/graphql": "3", "": "2"} {
		if id, found, err := c.FindStudioIDByStashID(context.Background(), endpoint, "abc"); err != nil || !found || id != want {
			t.Errorf("under %q: %q, %v, %v; want %s", endpoint, id, found, err, want)
		}
	}
	if _, found, err := c.FindStudioIDByStashID(context.Background(), "", "a_c"); err != nil || found {
		t.Errorf("a wildcard matched: %v, %v", found, err)
	}
	if _, _, err := c.FindStudioIDByStashID(context.Background(), "", ""); err == nil {
		t.Error("no stash id was accepted")
	}
}
