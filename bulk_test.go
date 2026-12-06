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

// Each bulk helper has to name the right mutation, input type and field, and
// the list's mode; a wrong key is a request the server accepts and ignores.
func TestBulkEntityHelpersPinTheRequest(t *testing.T) {
	const (
		perf   = `mutation($input: BulkPerformerUpdateInput!) { bulkPerformerUpdate(input: $input) { id } }`
		studio = `mutation($input: BulkStudioUpdateInput!) { bulkStudioUpdate(input: $input) { id } }`
		tag    = `mutation($input: BulkTagUpdateInput!) { bulkTagUpdate(input: $input) { id } }`
	)
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		query string
		run   func(*Client) error
		want  string
	}{
		{"AddPerformerTags", perf, func(c *Client) error { return c.AddPerformerTags(ctx, []string{"7"}, "1", "2") },
			`{"ids":["1","2"],"tag_ids":{"ids":["7"],"mode":"ADD"}}`},
		{"RemovePerformerTags", perf, func(c *Client) error { return c.RemovePerformerTags(ctx, []string{"7"}, "1") },
			`{"ids":["1"],"tag_ids":{"ids":["7"],"mode":"REMOVE"}}`},
		{"AddPerformerAliases", perf, func(c *Client) error { return c.AddPerformerAliases(ctx, []string{"A"}, "1") },
			`{"alias_list":{"mode":"ADD","values":["A"]},"ids":["1"]}`},
		{"RemovePerformerAliases", perf, func(c *Client) error { return c.RemovePerformerAliases(ctx, []string{"A"}, "1") },
			`{"alias_list":{"mode":"REMOVE","values":["A"]},"ids":["1"]}`},
		{"AddPerformerURLs", perf, func(c *Client) error { return c.AddPerformerURLs(ctx, []string{"https://x.test"}, "1") },
			`{"ids":["1"],"urls":{"mode":"ADD","values":["https://x.test"]}}`},
		{"RemovePerformerURLs", perf, func(c *Client) error { return c.RemovePerformerURLs(ctx, []string{"https://x.test"}, "1") },
			`{"ids":["1"],"urls":{"mode":"REMOVE","values":["https://x.test"]}}`},
		{"SetPerformersFavorite", perf, func(c *Client) error { return c.SetPerformersFavorite(ctx, false, "1", "2") },
			`{"favorite":false,"ids":["1","2"]}`},
		{"AddStudioTags", studio, func(c *Client) error { return c.AddStudioTags(ctx, []string{"7"}, "3") },
			`{"ids":["3"],"tag_ids":{"ids":["7"],"mode":"ADD"}}`},
		{"RemoveStudioTags", studio, func(c *Client) error { return c.RemoveStudioTags(ctx, []string{"7"}, "3") },
			`{"ids":["3"],"tag_ids":{"ids":["7"],"mode":"REMOVE"}}`},
		{"AddStudioURLs", studio, func(c *Client) error { return c.AddStudioURLs(ctx, []string{"https://x.test"}, "3") },
			`{"ids":["3"],"urls":{"mode":"ADD","values":["https://x.test"]}}`},
		{"RemoveStudioURLs", studio, func(c *Client) error { return c.RemoveStudioURLs(ctx, []string{"https://x.test"}, "3") },
			`{"ids":["3"],"urls":{"mode":"REMOVE","values":["https://x.test"]}}`},
		{"SetStudiosParent", studio, func(c *Client) error { return c.SetStudiosParent(ctx, "9", "3", "4") },
			`{"ids":["3","4"],"parent_id":"9"}`},
		{"AddTagParents", tag, func(c *Client) error { return c.AddTagParents(ctx, []string{"9"}, "3", "4") },
			`{"ids":["3","4"],"parent_ids":{"ids":["9"],"mode":"ADD"}}`},
		{"RemoveTagParents", tag, func(c *Client) error { return c.RemoveTagParents(ctx, []string{"9"}, "3") },
			`{"ids":["3"],"parent_ids":{"ids":["9"],"mode":"REMOVE"}}`},
		{"AddTagChildren", tag, func(c *Client) error { return c.AddTagChildren(ctx, []string{"9"}, "3") },
			`{"child_ids":{"ids":["9"],"mode":"ADD"},"ids":["3"]}`},
		{"RemoveTagChildren", tag, func(c *Client) error { return c.RemoveTagChildren(ctx, []string{"9"}, "3") },
			`{"child_ids":{"ids":["9"],"mode":"REMOVE"},"ids":["3"]}`},
		{"AddTagAliases", tag, func(c *Client) error { return c.AddTagAliases(ctx, []string{"A"}, "3") },
			`{"aliases":{"mode":"ADD","values":["A"]},"ids":["3"]}`},
		{"RemoveTagAliases", tag, func(c *Client) error { return c.RemoveTagAliases(ctx, []string{"A"}, "3") },
			`{"aliases":{"mode":"REMOVE","values":["A"]},"ids":["3"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(`{"data":{"bulkUpdate":[{"id":"1"},{"id":"2"}]}}`))
			defer srv.Close()
			if err := tc.run(NewClient(srv.URL)); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if len(capt.reqs) != 1 {
				t.Fatalf("sent %d requests, want 1", len(capt.reqs))
			}
			if capt.reqs[0].Query != tc.query {
				t.Errorf("query = %q, want %q", capt.reqs[0].Query, tc.query)
			}
			got, _ := json.Marshal(capt.reqs[0].Variables["input"])
			if string(got) != tc.want {
				t.Errorf("input = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestBulkEntityHelpersWithNothingToDoMakeNoRequest(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c, ctx := NewClient(srv.URL), context.Background()

	for name, err := range map[string]error{
		"no tags":       c.AddPerformerTags(ctx, nil, "1"),
		"no performers": c.AddPerformerTags(ctx, []string{"7"}),
		"no aliases":    c.RemoveTagAliases(ctx, nil, "1"),
		"no studios":    c.SetStudiosParent(ctx, "9"),
		"no favourites": c.SetPerformersFavorite(ctx, true),
	} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

// A tag or studio parented to itself is a request Stash would have to refuse;
// it is refused before it is sent.
func TestBulkParentsRefuseSelfReference(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c, ctx := NewClient(srv.URL), context.Background()

	for name, err := range map[string]error{
		"studio":        c.SetStudiosParent(ctx, "3", "3", "4"),
		"studio no id":  c.SetStudiosParent(ctx, "", "3"),
		"tag parent":    c.AddTagParents(ctx, []string{"3"}, "3"),
		"tag child":     c.AddTagChildren(ctx, []string{"4"}, "3", "4"),
		"tag parent rm": c.RemoveTagParents(ctx, []string{"3"}, "3"),
	} {
		if err == nil || !strings.HasPrefix(err.Error(), "stash:") {
			t.Errorf("%s: err = %v, want a stash: error", name, err)
		}
	}
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests, want none", len(capt.reqs))
	}
}

func TestBulkEntityErrorNamesWhatFailed(t *testing.T) {
	_, c := server(t, reply(`{"errors":[{"message":"boom"}]}`))
	err := c.AddPerformerTags(context.Background(), []string{"7"}, "1")
	if err == nil || !strings.Contains(err.Error(), "stash: adding performer tags") {
		t.Errorf("err = %v", err)
	}
}
