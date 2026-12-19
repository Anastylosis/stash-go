package stash

import (
	"context"
	"testing"
	"time"
)

func TestSceneHistoryCalls(t *testing.T) {
	ctx := context.Background()
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	resume, played := 30.5, 12.0
	runCallCases(t, []callCase{
		{"add o now", `{"data":{"sceneAddO":{"count":1,"history":["2026-12-19T10:00:00Z"]}}}`, `{"id":"1"}`,
			func(cl *Client) error {
				h, err := cl.AddSceneO(ctx, "1")
				if err == nil && (h.Count != 1 || len(h.Times) != 1) {
					t.Errorf("history = %+v", h)
				}
				return err
			}},
		{"add o at", `{"data":{"sceneAddO":{"count":1,"history":[]}}}`, `{"id":"1","times":["2026-01-02T02:04:05Z"]}`,
			func(cl *Client) error { _, err := cl.AddSceneO(ctx, "1", when); return err }},
		{"delete o", `{"data":{"sceneDeleteO":{"count":0,"history":[]}}}`, `{"id":"1"}`,
			func(cl *Client) error { _, err := cl.DeleteSceneO(ctx, "1"); return err }},
		{"add play", `{"data":{"sceneAddPlay":{"count":2,"history":[]}}}`, `{"id":"1","times":["2026-01-02T02:04:05Z"]}`,
			func(cl *Client) error { _, err := cl.AddScenePlay(ctx, "1", when); return err }},
		{"delete play", `{"data":{"sceneDeletePlay":{"count":1,"history":[]}}}`, `{"id":"1"}`,
			func(cl *Client) error { _, err := cl.DeleteScenePlay(ctx, "1"); return err }},
		{"reset o", `{"data":{"sceneResetO":0}}`, `{"id":"1"}`,
			func(cl *Client) error { _, err := cl.ResetSceneO(ctx, "1"); return err }},
		{"reset plays", `{"data":{"sceneResetPlayCount":0}}`, `{"id":"1"}`,
			func(cl *Client) error { _, err := cl.ResetScenePlayCount(ctx, "1"); return err }},
		{"save activity", `{"data":{"sceneSaveActivity":true}}`, `{"duration":12,"id":"1","resume":30.5}`,
			func(cl *Client) error { return cl.SaveSceneActivity(ctx, "1", &resume, &played) }},
		{"save resume only", `{"data":{"sceneSaveActivity":true}}`, `{"id":"1","resume":30.5}`,
			func(cl *Client) error { return cl.SaveSceneActivity(ctx, "1", &resume, nil) }},
		{"reset activity", `{"data":{"sceneResetActivity":true}}`, `{"d":false,"id":"1","r":true}`,
			func(cl *Client) error { return cl.ResetSceneActivity(ctx, "1", true, false) }},
	})
}
