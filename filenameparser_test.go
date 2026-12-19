package stash

import (
	"context"
	"testing"
)

func TestParseSceneFilenames(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"parse", `{"data":{"parseSceneFilenames":{"count":1,"results":[{"scene":{"id":"1","files":[{"path":"/m/a.mp4","basename":"a.mp4"}]},
			"title":"A","date":"2024-01-02","performer_ids":["5"],"movies":[{"movie_id":"7","scene_index":"2"}]}]}}}`,
			`{"config":{"capitalizeTitle":true,"ignoreOrganized":false,"ignoreWords":["xxx"],"whitespaceCharacters":"._"},"filter":{"page":1,"per_page":50,"q":"{date}.{title}.{ext}"}}`,
			func(cl *Client) error {
				got, n, err := cl.ParseSceneFilenames(ctx, "{date}.{title}.{ext}",
					FilenameParserOptions{IgnoreWords: []string{"xxx"}, WhitespaceCharacters: "._", CapitalizeTitle: true}, 1, 50)
				if err == nil && (n != 1 || got[0].Title != "A" || got[0].Scene.Files[0].Basename != "a.mp4" || got[0].Groups[0].GroupID != "7") {
					t.Errorf("got %+v of %d", got, n)
				}
				return err
			}},
	})
	if _, _, err := NewClient("http://unused.invalid").ParseSceneFilenames(ctx, "", FilenameParserOptions{}, 1, 1); err == nil {
		t.Error("an empty pattern was accepted")
	}
}
