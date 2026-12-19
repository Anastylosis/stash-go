package stash

import (
	"context"
	"testing"
)

func TestScraperCalls(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"scene with", `{"data":{"scrapeSingleScene":[{"title":"T","tags":[{"name":"x","stored_id":"3"}]}]}}`,
			`{"input":{"scene_id":"1"},"source":{"scraper_id":"builtin_autotag"}}`,
			func(cl *Client) error {
				got, err := cl.ScrapeSceneWith(ctx, "builtin_autotag", "1")
				if err == nil && (len(got) != 1 || got[0].Tags[0].StoredID != "3") {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"scenes with", `{"data":{"scrapeSingleScene":[]}}`, `{"input":{"query":"q"},"source":{"scraper_id":"s"}}`,
			func(cl *Client) error { _, err := cl.ScrapeScenesWith(ctx, "s", "q"); return err }},
		{"performers with", `{"data":{"scrapeSinglePerformer":[{"name":"P","career_start":"2010"}]}}`, `{"input":{"query":"P"},"source":{"scraper_id":"s"}}`,
			func(cl *Client) error {
				got, err := cl.ScrapePerformersWith(ctx, "s", "P")
				if err == nil && got[0].CareerStart != "2010" {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"gallery with", `{"data":{"scrapeSingleGallery":[{"title":"G","performers":[{"name":"P","stored_id":"5"}]}]}}`,
			`{"input":{"gallery_id":"2"},"source":{"scraper_id":"s"}}`,
			func(cl *Client) error {
				got, err := cl.ScrapeGalleryWith(ctx, "s", "2")
				if err == nil && got[0].Performers[0].StoredID != "5" {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"image with", `{"data":{"scrapeSingleImage":[{"title":"I"}]}}`, `{"input":{"image_id":"3"},"source":{"scraper_id":"s"}}`,
			func(cl *Client) error { _, err := cl.ScrapeImageWith(ctx, "s", "3"); return err }},
		{"multi performers", `{"data":{"scrapeMultiPerformers":[[{"name":"A"}],[]]}}`,
			`{"input":{"performer_ids":["1","2"]},"source":{"stash_box_endpoint":"https://box.test/graphql"}}`,
			func(cl *Client) error {
				got, err := cl.ScrapeMultiPerformers(ctx, "https://box.test/graphql", []string{"1", "2"})
				if err == nil && (len(got) != 2 || len(got[1]) != 0) {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"gallery url", `{"data":{"scrapeGalleryURL":{"title":"G"}}}`, `{"url":"https://site.test/g"}`,
			func(cl *Client) error {
				g, found, err := cl.ScrapeGalleryURL(ctx, "https://site.test/g")
				if err == nil && (!found || g.Title != "G") {
					t.Errorf("got %+v, %v", g, found)
				}
				return err
			}},
		{"image url none", `{"data":{"scrapeImageURL":null}}`, `{"url":"https://site.test/i"}`,
			func(cl *Client) error {
				if _, found, err := cl.ScrapeImageURL(ctx, "https://site.test/i"); err != nil || found {
					t.Errorf("found = %v, %v", found, err)
				}
				return nil
			}},
		{"group url", `{"data":{"scrapeGroupURL":{"name":"A Series","duration":"90"}}}`, `{"url":"https://site.test/m"}`,
			func(cl *Client) error {
				g, _, err := cl.ScrapeGroupURL(ctx, "https://site.test/m")
				if err == nil && g.Duration != "90" {
					t.Errorf("got %+v", g)
				}
				return err
			}},
		{"url as scene", `{"data":{"scrapeURL":{"title":"S"}}}`, `{"ty":"SCENE","url":"https://site.test/s"}`,
			func(cl *Client) error {
				got, err := cl.ScrapeURL(ctx, "https://site.test/s", ScrapesScenes)
				if err == nil && (got.Scene == nil || got.Scene.Title != "S" || got.Performer != nil) {
					t.Errorf("got %+v", got)
				}
				return err
			}},
		{"url as group", `{"data":{"scrapeURL":null}}`, `{"ty":"GROUP","url":"https://site.test/m"}`,
			func(cl *Client) error {
				got, err := cl.ScrapeURL(ctx, "https://site.test/m", ScrapesGroups)
				if err == nil && got.Group != nil {
					t.Errorf("got %+v", got)
				}
				return err
			}},
	})
	if _, err := NewClient("http://unused.invalid").ScrapeURL(ctx, "https://site.test", "MOVIE"); err == nil {
		t.Error("an unsupported kind was accepted")
	}
}
