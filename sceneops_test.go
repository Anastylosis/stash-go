package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

type callCase struct {
	name, reply, wantVars string
	run                   func(*Client) error
}

func runCallCases(t *testing.T, cases []callCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(c.reply))
			defer srv.Close()
			if err := c.run(NewClient(srv.URL)); err != nil {
				t.Fatal(err)
			}
			if len(capt.reqs) == 0 {
				t.Fatal("no request sent")
			}
			b, _ := json.Marshal(capt.reqs[0].Variables)
			if string(b) != c.wantVars {
				t.Errorf("variables = %s\nwant        %s", b, c.wantVars)
			}
		})
	}
}

func TestSceneCreateAndBulkCalls(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"create", `{"data":{"sceneCreate":{"id":"9"}}}`,
			`{"input":{"file_ids":["40"],"groups":[{"group_id":"7"}],"stash_ids":[{"endpoint":"https://box.test","stash_id":"x"}],"title":"New"}}`,
			func(cl *Client) error {
				id, err := cl.CreateScene(ctx, SceneInput{Title: "New", FileIDs: []string{"40"},
					Groups: []SceneGroupInput{{GroupID: "7"}}, StashIDs: []StashID{{Endpoint: "https://box.test", ID: "x"}}})
				if err == nil && id != "9" {
					t.Errorf("id = %q", id)
				}
				return err
			}},
		{"update many", `{"data":{"scenesUpdate":[{"id":"1"},{"id":"2"}]}}`, `{"input":[{"id":"1","tag_ids":[]},{"id":"2","organized":true}]}`,
			func(cl *Client) error {
				yes := true
				return cl.UpdateScenes(ctx, SceneUpdate{ID: "1", TagIDs: []string{}}, SceneUpdate{ID: "2", Organized: &yes})
			}},
		{"screenshot at", `{"data":{"sceneGenerateScreenshot":"12"}}`, `{"at":2.5,"id":"1"}`,
			func(cl *Client) error {
				at := 2.5
				job, err := cl.GenerateSceneScreenshot(ctx, "1", &at)
				if err == nil && job != "12" {
					t.Errorf("job = %q", job)
				}
				return err
			}},
		{"screenshot default", `{"data":{"sceneGenerateScreenshot":"13"}}`, `{"id":"1"}`,
			func(cl *Client) error { _, err := cl.GenerateSceneScreenshot(ctx, "1", nil); return err }},
		{"wall", `{"data":{"sceneWall":[{"id":"1"}]}}`, `{"q":"beach"}`,
			func(cl *Client) error { got, err := cl.SceneWall(ctx, "beach"); checkLen(t, len(got), 1); return err }},
	})
}
