package stash

import (
	"context"
	"time"
)

// History is a scene's play or o history after a change: how many entries,
// and when each was (as the server formats them, newest first).
type History struct {
	Count int      `json:"count"`
	Times []string `json:"history"`
}

// AddSceneO records an o at each of times, or one now when none is given.
func (c *Client) AddSceneO(ctx context.Context, id string, times ...time.Time) (History, error) {
	return c.history(ctx, "sceneAddO", id, times)
}

// DeleteSceneO removes the o recorded at each of times, or the latest one
// when none is given.
func (c *Client) DeleteSceneO(ctx context.Context, id string, times ...time.Time) (History, error) {
	return c.history(ctx, "sceneDeleteO", id, times)
}

// AddScenePlay records a play at each of times, or one now when none is given.
func (c *Client) AddScenePlay(ctx context.Context, id string, times ...time.Time) (History, error) {
	return c.history(ctx, "sceneAddPlay", id, times)
}

// DeleteScenePlay removes the play recorded at each of times, or the latest
// one when none is given.
func (c *Client) DeleteScenePlay(ctx context.Context, id string, times ...time.Time) (History, error) {
	return c.history(ctx, "sceneDeletePlay", id, times)
}

func (c *Client) history(ctx context.Context, mutation, id string, times []time.Time) (History, error) {
	vars := map[string]any{"id": id}
	if len(times) > 0 {
		ts := make([]string, len(times))
		for i, t := range times {
			ts[i] = t.UTC().Format(time.RFC3339)
		}
		vars["times"] = ts
	}
	return result[History](ctx, c, mutation+" "+id,
		`mutation($id: ID!, $times: [Timestamp!]) { `+mutation+`(id: $id, times: $times) { count history } }`, vars, mutation)
}

// ResetSceneO empties a scene's o history.
func (c *Client) ResetSceneO(ctx context.Context, id string) (int, error) {
	return result[int](ctx, c, "resetting the o history of scene "+id,
		`mutation($id: ID!) { sceneResetO(id: $id) }`, map[string]any{"id": id}, "sceneResetO")
}

// ResetScenePlayCount empties a scene's play history.
func (c *Client) ResetScenePlayCount(ctx context.Context, id string) (int, error) {
	return result[int](ctx, c, "resetting the play history of scene "+id,
		`mutation($id: ID!) { sceneResetPlayCount(id: $id) }`, map[string]any{"id": id}, "sceneResetPlayCount")
}

// SaveSceneActivity sets the resume point (seconds) when resumeTime is not
// nil, and adds playDuration seconds to the time watched when it is not nil.
func (c *Client) SaveSceneActivity(ctx context.Context, id string, resumeTime, playDuration *float64) error {
	vars := map[string]any{"id": id}
	if resumeTime != nil {
		vars["resume"] = *resumeTime
	}
	if playDuration != nil {
		vars["duration"] = *playDuration
	}
	return mutate(ctx, c, "saving activity on scene "+id,
		`mutation($id: ID!, $resume: Float, $duration: Float) { sceneSaveActivity(id: $id, resume_time: $resume, playDuration: $duration) }`, vars)
}

// ResetSceneActivity clears the resume point, the time watched, or both.
func (c *Client) ResetSceneActivity(ctx context.Context, id string, resume, duration bool) error {
	return mutate(ctx, c, "resetting activity on scene "+id,
		`mutation($id: ID!, $r: Boolean, $d: Boolean) { sceneResetActivity(id: $id, reset_resume: $r, reset_duration: $d) }`,
		map[string]any{"id": id, "r": resume, "d": duration})
}
