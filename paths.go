package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// ScenePaths are the URLs of a scene's generated media — the things GraphQL
// will not return as data. Fetch one with [Client.Fetch].
//
// An empty field means Stash has not generated that piece for this scene.
// Sprite and VTT go together: the sheet is a grid of frames and the WebVTT is
// what says which frame is which moment.
type ScenePaths struct {
	// Screenshot is the scene's cover, at the video's own resolution.
	Screenshot string `json:"screenshot"`
	// Preview is a short video, Webp a short animation.
	Preview string `json:"preview"`
	Webp    string `json:"webp"`
	// Stream serves the video itself, and honours range requests — which is
	// what lets a frame be pulled from the middle of a file without
	// downloading it.
	Stream string `json:"stream"`
	Sprite string `json:"sprite"`
	VTT    string `json:"vtt"`
}

// ScenePaths returns the media URLs for one scene.
//
// This is a call of its own rather than a field on [Scene] because
// [SceneFields] is shared by every scene query, and a field that turns out to
// be missing on an older server costs all of them their whole response. A
// caller that wants paths asks for paths.
func (c *Client) ScenePaths(ctx context.Context, id string) (ScenePaths, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($id: ID!) { findScene(id: $id) {
			paths { screenshot preview webp stream sprite vtt } } }`,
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

// SceneStream is one way the server will play a scene: a URL, the container
// it serves, and the label the UI shows for it.
type SceneStream struct {
	URL string `json:"url"`
	// MimeType is "video/mp4", "video/webm", "application/vnd.apple.mpegurl"
	// for HLS or "application/dash+xml" for DASH. It is empty when the
	// server does not say.
	MimeType string `json:"mime_type"`
	// Label is the server's own name for the option, such as "Direct stream"
	// or "MP4 HD (720p)".
	Label string `json:"label"`
}

// SceneStreams lists the ways the server will stream one scene: the original
// file, and the transcodes it would produce at each resolution in MP4, WebM,
// HLS and DASH.
//
// The list is what Stash offers for this scene; nothing is transcoded by
// asking. Fetching one of the URLs with
// [Client.Fetch] starts the transcode, which is the expensive part. Use
// [ScenePaths].Stream for the original file alone.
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
