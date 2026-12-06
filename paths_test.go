package stash

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestScenePathsDecodes(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findScene":{"paths":{
		"screenshot":"http://x/scene/1/screenshot","preview":"http://x/scene/1/preview",
		"webp":"http://x/scene/1/webp","stream":"http://x/scene/1/stream",
		"sprite":"http://x/scene/abc_sprite.jpg","vtt":"http://x/scene/abc_thumbs.vtt"}}}}`))

	paths, err := c.ScenePaths(context.Background(), "1")
	if err != nil {
		t.Fatalf("ScenePaths: %v", err)
	}
	if paths.Sprite != "http://x/scene/abc_sprite.jpg" || paths.VTT != "http://x/scene/abc_thumbs.vtt" {
		t.Errorf("paths = %+v", paths)
	}
	if paths.Stream != "http://x/scene/1/stream" {
		t.Errorf("stream = %q", paths.Stream)
	}
}

// Stash generates these lazily, so an empty field is "not generated yet"
// rather than an error.
func TestScenePathsOfAnUngeneratedScene(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findScene":{"paths":{"screenshot":"http://x/s","sprite":""}}}}`))
	paths, err := c.ScenePaths(context.Background(), "1")
	if err != nil {
		t.Fatalf("ScenePaths: %v", err)
	}
	if paths.Sprite != "" || paths.Screenshot == "" {
		t.Errorf("paths = %+v", paths)
	}
}

func TestScenePathsOfAMissingScene(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findScene":null}}`))
	if _, err := c.ScenePaths(context.Background(), "404"); err == nil {
		t.Error("ScenePaths: want an error for a scene that does not exist")
	}
}

func TestSceneStreamsPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneStreams":[
		{"url":"https://s.test/scene/405/stream","mime_type":"video/mp4","label":"Direct stream"},
		{"url":"https://s.test/scene/405/stream.m3u8?resolution=LOW","mime_type":"application/vnd.apple.mpegurl","label":"HLS Low (240p)"},
		{"url":"https://s.test/scene/405/stream.x","mime_type":null,"label":null}]}}`))
	defer srv.Close()

	got, err := NewClient(srv.URL).SceneStreams(context.Background(), "405")
	if err != nil {
		t.Fatalf("SceneStreams: %v", err)
	}
	if len(got) != 3 || got[0].Label != "Direct stream" || got[1].MimeType != "application/vnd.apple.mpegurl" ||
		got[2].MimeType != "" || got[2].URL == "" {
		t.Errorf("got %+v", got)
	}
	if capt.reqs[0].Query != `query($id: ID) { sceneStreams(id: $id) { url mime_type label } }` ||
		capt.reqs[0].Variables["id"] != "405" {
		t.Errorf("request = %q %v", capt.reqs[0].Query, capt.reqs[0].Variables)
	}
}

func TestSceneStreamsRequiresAnID(t *testing.T) {
	if _, err := NewClient("http://unused.invalid").SceneStreams(context.Background(), ""); err == nil {
		t.Error("no id: want an error")
	}
}
