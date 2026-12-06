package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// SceneUpdate.TagIDs replaces a scene's tags. Adding one has to go through
// the bulk update's ADD mode, or every other tag on the scene is lost.
func TestAddSceneTagsUsesAddMode(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"bulkSceneUpdate":[{"id":"1"}]}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).AddSceneTags(context.Background(), []string{"7"}, "1", "2"); err != nil {
		t.Fatalf("AddSceneTags: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	var in struct {
		IDs    []string `json:"ids"`
		TagIDs struct {
			IDs  []string `json:"ids"`
			Mode string   `json:"mode"`
		} `json:"tag_ids"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		t.Fatalf("decoding input: %v", err)
	}
	if in.TagIDs.Mode != "ADD" {
		t.Errorf("mode = %q, want ADD", in.TagIDs.Mode)
	}
	if len(in.IDs) != 2 || len(in.TagIDs.IDs) != 1 {
		t.Errorf("input = %+v", in)
	}
}

func TestRemoveSceneTagsUsesRemoveMode(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"bulkSceneUpdate":[{"id":"1"}]}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).RemoveSceneTags(context.Background(), []string{"7"}, "1"); err != nil {
		t.Fatalf("RemoveSceneTags: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	var in struct {
		TagIDs struct {
			Mode string `json:"mode"`
		} `json:"tag_ids"`
	}
	_ = json.Unmarshal(b, &in)
	if in.TagIDs.Mode != "REMOVE" {
		t.Errorf("mode = %q, want REMOVE", in.TagIDs.Mode)
	}
}

// An empty list either side is a request that changes nothing.
func TestSceneTagsWithNothingToDoMakesNoRequest(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c := NewClient(srv.URL)

	if err := c.AddSceneTags(context.Background(), nil, "1"); err != nil {
		t.Fatalf("AddSceneTags: %v", err)
	}
	if err := c.AddSceneTags(context.Background(), []string{"7"}); err != nil {
		t.Fatalf("AddSceneTags: %v", err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

func TestAddScenePerformersUsesTheRightField(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"bulkSceneUpdate":[{"id":"1"}]}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).AddScenePerformers(context.Background(), []string{"9"}, "1"); err != nil {
		t.Fatalf("AddScenePerformers: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	// performer_ids, not tag_ids: sending the wrong one adds a tag whose id
	// happens to match a performer, which is not visibly wrong afterwards.
	if !strings.Contains(string(b), `"performer_ids"`) || !strings.Contains(string(b), `"ADD"`) {
		t.Errorf("input = %s", b)
	}
}

func TestRemoveScenePerformersUsesRemoveMode(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"bulkSceneUpdate":[{"id":"1"}]}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).RemoveScenePerformers(context.Background(), []string{"9"}, "1"); err != nil {
		t.Fatalf("RemoveScenePerformers: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"REMOVE"`) {
		t.Errorf("input = %s", b)
	}
}

// The error names which kind of thing failed, so a caller reading a log can
// tell a tag failure from a performer one.
func TestBulkSceneErrorNamesTheField(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"nope"}]}`))
	err := c.AddScenePerformers(context.Background(), []string{"9"}, "1")
	if err == nil || !strings.Contains(err.Error(), "performer") {
		t.Errorf("err = %v, want it to name performers", err)
	}
}

func TestSceneURLsUseTheBulkValuesShape(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(c *Client) error
		mode string
	}{
		{"add", func(c *Client) error {
			return c.AddSceneURLs(context.Background(), []string{"https://a.test/1", "https://a.test/2"}, "1", "2")
		}, "ADD"},
		{"remove", func(c *Client) error {
			return c.RemoveSceneURLs(context.Background(), []string{"https://a.test/1", "https://a.test/2"}, "1", "2")
		}, "REMOVE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(`{"data":{"bulkSceneUpdate":[{"id":"1"}]}}`))
			defer srv.Close()

			if err := tc.run(NewClient(srv.URL)); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(capt.reqs[0].Query, "bulkSceneUpdate") {
				t.Errorf("query = %s", capt.reqs[0].Query)
			}
			b, _ := json.Marshal(capt.reqs[0].Variables["input"])
			want := `{"ids":["1","2"],"urls":{"mode":"` + tc.mode + `","values":["https://a.test/1","https://a.test/2"]}}`
			if string(b) != want {
				t.Errorf("input = %s\nwant    %s", b, want)
			}
		})
	}
}

func TestSceneURLsWithNothingToDoSendNothing(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c := NewClient(srv.URL)
	if err := c.AddSceneURLs(context.Background(), nil, "1"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveSceneURLs(context.Background(), []string{"u"}); err != nil {
		t.Fatal(err)
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

func TestSceneURLsErrorNamesTheOperation(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"boom"}]}`))
	err := c.RemoveSceneURLs(context.Background(), []string{"u"}, "1")
	if err == nil || !strings.Contains(err.Error(), "removing scene urls") {
		t.Errorf("err = %v", err)
	}
}
