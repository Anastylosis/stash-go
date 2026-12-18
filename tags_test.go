package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindTagByIDDecodes(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findTag":{
		"id":"5","name":"date_from_scene","description":"read off the video",
		"aliases":["from the card"],"scene_count":2070,
		"parents":[{"id":"1","name":"dates"}],"children":[]}}}`))

	tag, found, err := c.FindTagByID(context.Background(), "5")
	if err != nil || !found {
		t.Fatalf("FindTagByID: %v, found=%v", err, found)
	}
	if tag.SceneCount != 2070 || len(tag.Parents) != 1 || tag.Parents[0].Name != "dates" {
		t.Errorf("tag = %+v", tag)
	}
}

func TestUpdateTagSendsOnlyWhatIsSet(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagUpdate":{"id":"5"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).UpdateTag(context.Background(),
		TagInput{ID: "5", Description: "Only this."}); err != nil {
		t.Fatalf("UpdateTag: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	var in map[string]any
	_ = json.Unmarshal(b, &in)
	if len(in) != 2 || in["description"] != "Only this." {
		t.Errorf("input = %v", in)
	}
}

func TestMergeTagsSendsSourcesAndDestination(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagsMerge":{"id":"5"}}}`))
	defer srv.Close()

	name := "the better name"
	err := NewClient(srv.URL).MergeTags(context.Background(), "5", []string{"6", "7"}, &TagInput{Name: name})
	if err != nil {
		t.Fatalf("MergeTags: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	var in map[string]any
	_ = json.Unmarshal(b, &in)
	if in["destination"] != "5" {
		t.Errorf("destination = %v", in["destination"])
	}
	if sources, _ := in["source"].([]any); len(sources) != 2 {
		t.Errorf("source = %v", in["source"])
	}
	// values carries the destination's id, not a source's.
	values, ok := in["values"].(map[string]any)
	if !ok || values["id"] != "5" || values["name"] != name {
		t.Errorf("values = %v", in["values"])
	}
}

// Stash would fold the destination into itself and delete it.
func TestMergeTagsRefusesToMergeIntoItself(t *testing.T) {
	_, c := server(t, reply(`{"data":{"tagsMerge":{"id":"5"}}}`))
	if err := c.MergeTags(context.Background(), "5", []string{"6", "5"}, nil); err == nil {
		t.Error("want an error when a source is the destination")
	}
	if err := c.MergeTags(context.Background(), "5", nil, nil); err == nil {
		t.Error("want an error with no sources")
	}
	if err := c.MergeTags(context.Background(), "", []string{"6"}, nil); err == nil {
		t.Error("want an error with no destination")
	}
}

func TestClearTagFieldsPicksTheRightEmptyValue(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagUpdate":{"id":"5"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ClearTagFields(context.Background(), "5", "description", "aliases"); err != nil {
		t.Fatalf("ClearTagFields: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"description":""`) || !strings.Contains(string(b), `"aliases":[]`) {
		t.Errorf("input = %s", b)
	}
}

func TestDeleteTagsWithNothingToDo(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	if err := NewClient(srv.URL).DeleteTags(context.Background()); err != nil {
		t.Fatalf("DeleteTags: %v", err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

func TestTagsPagesAndCounts(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findTags":{"count":212,"tags":[
		{"id":"5","name":"date_from_scene","scene_count":2070}]}}}`))
	got, count, err := c.Tags(context.Background(), 1, 10)
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}
	if count != 212 || len(got) != 1 || got[0].SceneCount != 2070 {
		t.Errorf("got %d of %d: %+v", len(got), count, got)
	}
}

func TestCreateTagFromSendsEverythingGiven(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagCreate":{"id":"5"}}}`))
	defer srv.Close()

	id, err := NewClient(srv.URL).CreateTagFrom(context.Background(), TagInput{
		ID: "leftover", Name: "a tag", Description: "what it means",
		Aliases: []string{"an alias"}, ParentIDs: []string{"1"},
	})
	if err != nil {
		t.Fatalf("CreateTagFrom: %v", err)
	}
	if id != "5" {
		t.Errorf("id = %q", id)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	// A create must not carry an id, even when the caller reused a struct.
	if strings.Contains(string(b), "leftover") {
		t.Errorf("input = %s, want no id on a create", b)
	}
	if !strings.Contains(string(b), "an alias") || !strings.Contains(string(b), `"parent_ids"`) {
		t.Errorf("input = %s", b)
	}
}

func TestCreateTagFromNeedsAName(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if _, err := c.CreateTagFrom(context.Background(), TagInput{}); err == nil {
		t.Error("want an error without a name")
	}
	if err := c.UpdateTag(context.Background(), TagInput{Name: "x"}); err == nil {
		t.Error("want an error updating without an id")
	}
}

func TestDeleteTag(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagDestroy":true}}`))
	defer srv.Close()
	c := NewClient(srv.URL)

	if err := c.DeleteTag(context.Background(), "5"); err != nil {
		t.Fatalf("DeleteTag: %v", err)
	}
	if got := capt.reqs[0].Variables["id"]; got != "5" {
		t.Errorf("id = %v", got)
	}
	if err := c.DeleteTag(context.Background(), ""); err == nil {
		t.Error("want an error without an id")
	}
}

func TestDeleteTagsSendsTheList(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"tagsDestroy":true}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).DeleteTags(context.Background(), "5", "6"); err != nil {
		t.Fatalf("DeleteTags: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["ids"])
	if string(b) != `["5","6"]` {
		t.Errorf("ids = %s", b)
	}
}

func TestFindTagsFiltersByNameAndAlias(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findTags":{"count":3,"tags":[{"id":"1","name":"Example"}]}}}`))
	defer srv.Close()

	got, count, err := NewClient(srv.URL).FindTags(context.Background(), TagFilter{NameContains: "ex", AliasContains: "alt"}, 1, 10)
	if err != nil {
		t.Fatalf("FindTags: %v", err)
	}
	if count != 3 || len(got) != 1 || got[0].Name != "Example" {
		t.Errorf("got %d of %d: %+v", len(got), count, got)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["tag_filter"])
	if !strings.Contains(string(b), `"aliases":{"modifier":"INCLUDES","value":"alt"}`) ||
		!strings.Contains(string(b), `"name":{"modifier":"INCLUDES","value":"ex"}`) {
		t.Errorf("filter = %s", b)
	}
	if len(TagFilter{}.criteria()) != 0 {
		t.Error("an empty filter should filter nothing")
	}
}
