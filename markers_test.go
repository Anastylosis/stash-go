package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSceneMarkerCalls(t *testing.T) {
	ctx := context.Background()
	marker := `{"id":"4","title":"Intro","seconds":1.5,"end_seconds":3,"scene":{"id":"1","title":"S"},
		"primary_tag":{"id":"2","name":"T"},"tags":[{"id":"3","name":"U"}],"stream":"/s","preview":"/p","screenshot":"/c"}`
	for _, c := range []struct {
		name, reply, wantVars string
		run                   func(*Client) error
	}{
		{"find page", `{"data":{"findSceneMarkers":{"count":1,"scene_markers":[` + marker + `]}}}`,
			`{"f":{"scenes":{"modifier":"INCLUDES","value":["1"]}},"filter":{"direction":"ASC","page":1,"per_page":10,"sort":"id"}}`,
			func(cl *Client) error {
				got, n, err := cl.FindSceneMarkers(ctx, SceneMarkerFilter{SceneIDs: []string{"1"}}, 1, 10)
				if err == nil && (n != 1 || got[0].EndSeconds == nil || *got[0].EndSeconds != 3 || got[0].PrimaryTag.Name != "T") {
					t.Errorf("got %+v of %d", got, n)
				}
				return err
			}},
		{"find one", `{"data":{"findSceneMarkers":{"scene_markers":[` + marker + `]}}}`, `{"ids":["4"]}`,
			func(cl *Client) error {
				m, found, err := cl.FindSceneMarker(ctx, "4")
				if err == nil && (!found || m.Scene.ID != "1") {
					t.Errorf("got %+v, %v", m, found)
				}
				return err
			}},
		{"create", `{"data":{"sceneMarkerCreate":{"id":"9"}}}`,
			`{"input":{"end_seconds":4,"primary_tag_id":"2","scene_id":"1","seconds":2,"tag_ids":["3"],"title":"x"}}`,
			func(cl *Client) error {
				end := 4.0
				id, err := cl.CreateSceneMarker(ctx, SceneMarkerInput{SceneID: "1", Title: "x", Seconds: 2, EndSeconds: &end, PrimaryTagID: "2", TagIDs: []string{"3"}})
				if err == nil && id != "9" {
					t.Errorf("id = %q", id)
				}
				return err
			}},
		{"update", `{"data":{"sceneMarkerUpdate":{"id":"4"}}}`, `{"input":{"id":"4","seconds":5,"tag_ids":[]}}`,
			func(cl *Client) error {
				s := 5.0
				return cl.UpdateSceneMarker(ctx, SceneMarkerUpdate{ID: "4", Seconds: &s, TagIDs: []string{}})
			}},
		{"clear", `{"data":{"sceneMarkerUpdate":{"id":"4"}}}`, `{"input":{"end_seconds":null,"id":"4"}}`,
			func(cl *Client) error { return cl.ClearSceneMarkerFields(ctx, "4", "end_seconds") }},
		{"delete", `{"data":{"sceneMarkerDestroy":true}}`, `{"id":"4"}`,
			func(cl *Client) error { return cl.DeleteSceneMarker(ctx, "4") }},
		{"delete many", `{"data":{"sceneMarkersDestroy":true}}`, `{"ids":["4","5"]}`,
			func(cl *Client) error { return cl.DeleteSceneMarkers(ctx, "4", "5") }},
		{"add tags", `{"data":{"bulkSceneMarkerUpdate":[]}}`, `{"input":{"ids":["4"],"tag_ids":{"ids":["3"],"mode":"ADD"}}}`,
			func(cl *Client) error { return cl.AddSceneMarkerTags(ctx, []string{"3"}, "4") }},
		{"remove tags", `{"data":{"bulkSceneMarkerUpdate":[]}}`, `{"input":{"ids":["4"],"tag_ids":{"ids":["3"],"mode":"REMOVE"}}}`,
			func(cl *Client) error { return cl.RemoveSceneMarkerTags(ctx, []string{"3"}, "4") }},
		{"primary tag", `{"data":{"bulkSceneMarkerUpdate":[]}}`, `{"input":{"ids":["4","5"],"primary_tag_id":"2"}}`,
			func(cl *Client) error { return cl.SetSceneMarkersPrimaryTag(ctx, "2", "4", "5") }},
		{"title", `{"data":{"bulkSceneMarkerUpdate":[]}}`, `{"input":{"ids":["4"],"title":"y"}}`,
			func(cl *Client) error { return cl.SetSceneMarkersTitle(ctx, "y", "4") }},
		{"wall", `{"data":{"markerWall":[` + marker + `]}}`, `{"q":"x"}`,
			func(cl *Client) error { got, err := cl.MarkerWall(ctx, "x"); checkLen(t, len(got), 1); return err }},
		{"strings", `{"data":{"markerStrings":[{"id":"4","title":"Intro","count":2}]}}`, `{"sort":"count"}`,
			func(cl *Client) error {
				got, err := cl.MarkerStrings(ctx, "", "count")
				if err == nil && (len(got) != 1 || got[0].Count != 2) {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"tags of scene", `{"data":{"sceneMarkerTags":[{"tag":{"id":"2","name":"T"},"scene_markers":[` + marker + `]}]}}`, `{"id":"1"}`,
			func(cl *Client) error {
				got, err := cl.SceneMarkerTags(ctx, "1")
				if err == nil && (len(got) != 1 || len(got[0].Markers) != 1) {
					t.Errorf("got %+v", got)
				}
				return err
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(c.reply))
			defer srv.Close()
			if err := c.run(NewClient(srv.URL)); err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(capt.reqs[0].Variables)
			if string(b) != c.wantVars {
				t.Errorf("variables = %s\nwant        %s", b, c.wantVars)
			}
		})
	}
}

func TestSceneMarkerCallsRefuseEmptyInput(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, err := c.CreateSceneMarker(context.Background(), SceneMarkerInput{Title: "x"}); err == nil {
		t.Error("a marker without scene and primary tag was sent")
	}
	if err := c.UpdateSceneMarker(context.Background(), SceneMarkerUpdate{}); err == nil {
		t.Error("an update without id was sent")
	}
	_ = c.DeleteSceneMarkers(context.Background())
	_ = c.AddSceneMarkerTags(context.Background(), nil, "4")
	if len(capt.reqs) != 0 {
		t.Errorf("sent %d requests", len(capt.reqs))
	}
}

func checkLen(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("len = %d, want %d", got, want)
	}
}
