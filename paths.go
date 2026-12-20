package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// ScenePaths are the URLs of a scene's media, for [Client.Fetch]. Stash
// returns them whether or not the media exists; fetching one that was never
// generated gives ErrNotFound. Funscript carries the API key.
type ScenePaths struct {
	Screenshot string `json:"screenshot"`
	Preview    string `json:"preview"`
	Webp       string `json:"webp"`
	Stream     string `json:"stream"`
	Sprite     string `json:"sprite"`
	VTT        string `json:"vtt"`
	// Funscript, InteractiveHeatmap and Caption are set for an interactive or
	// captioned scene.
	Funscript          string `json:"funscript"`
	InteractiveHeatmap string `json:"interactive_heatmap"`
	Caption            string `json:"caption"`
}

const scenePathFields = `screenshot preview webp stream sprite vtt funscript interactive_heatmap caption`

// ScenePaths returns the media URLs for one scene.
func (c *Client) ScenePaths(ctx context.Context, id string) (ScenePaths, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($id: ID!) { findScene(id: $id) {
			paths { ` + scenePathFields + ` } } }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return ScenePaths{}, fmt.Errorf("stash: reading paths for scene %s: %w", id, err)
	}
	var result struct {
		FindScene *struct {
			Paths ScenePaths `json:"paths"`
		} `json:"findScene"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return ScenePaths{}, fmt.Errorf("stash: decoding paths for scene %s: %w", id, err)
	}
	if result.FindScene == nil {
		return ScenePaths{}, fmt.Errorf("stash: no scene %s", id)
	}
	return result.FindScene.Paths, nil
}

// SceneStream is one way the server will play a scene.
type SceneStream struct {
	URL string `json:"url"`
	// MimeType is empty when the server does not say.
	MimeType string `json:"mime_type"`
	Label    string `json:"label"`
}

// SceneStreams lists the ways the server will stream one scene; listing
// transcodes nothing.
func (c *Client) SceneStreams(ctx context.Context, id string) ([]SceneStream, error) {
	if id == "" {
		return nil, fmt.Errorf("stash: reading scene streams: no scene id")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($id: ID) { sceneStreams(id: $id) { url mime_type label } }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading streams for scene %s: %w", id, err)
	}
	var result struct {
		SceneStreams []SceneStream `json:"sceneStreams"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding streams for scene %s: %w", id, err)
	}
	return result.SceneStreams, nil
}
