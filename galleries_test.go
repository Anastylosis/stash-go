package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestGalleryCalls(t *testing.T) {
	ctx := context.Background()
	gallery := `{"id":"1","title":"G","organized":false,"files":[{"id":"20","path":"/media/g.zip","basename":"g.zip","size":546}],
		"folder":null,"chapters":[{"id":"5","title":"Start","image_index":1}],"scenes":[{"id":"2","title":"S"}],
		"image_count":2,"cover":{"id":"30"},"paths":{"cover":"/c","preview":"/p"},"custom_fields":{}}`
	for _, c := range []struct {
		name, reply, wantVars string
		run                   func(*Client) error
	}{
		{"find one", `{"data":{"findGallery":` + gallery + `}}`, `{"id":"1"}`, func(cl *Client) error {
			g, found, err := cl.FindGallery(ctx, "1")
			if err == nil && (!found || g.ImageCount != 2 || g.Chapters[0].ImageIndex != 1 || g.Cover.ID != "30" || g.Files[0].Basename != "g.zip") {
				t.Errorf("got %+v", g)
			}
			return err
		}},
		{"find page", `{"data":{"findGalleries":{"count":1,"galleries":[` + gallery + `]}}}`,
			`{"f":{"title":{"modifier":"INCLUDES","value":"\"G\""}},"filter":{"direction":"ASC","page":1,"per_page":10,"sort":"id"}}`,
			func(cl *Client) error {
				_, _, err := cl.FindGalleries(ctx, GalleryFilter{TitleContains: "G"}, 1, 10)
				return err
			}},
		{"image at", `{"data":{"findGallery":{"image":{"id":"30","title":"I"}}}}`, `{"i":0,"id":"1"}`, func(cl *Client) error {
			img, err := cl.GalleryImage(ctx, "1", 0)
			if err == nil && img.ID != "30" {
				t.Errorf("image = %+v", img)
			}
			return err
		}},
		{"create", `{"data":{"galleryCreate":{"id":"8"}}}`, `{"input":{"scene_ids":["2"],"title":"New"}}`,
			func(cl *Client) error {
				_, err := cl.CreateGallery(ctx, GalleryInput{Title: "New", SceneIDs: []string{"2"}})
				return err
			}},
		{"update", `{"data":{"galleryUpdate":{"id":"1"}}}`, `{"input":{"details":"d","id":"1","performer_ids":[]}}`,
			func(cl *Client) error {
				d := "d"
				return cl.UpdateGallery(ctx, GalleryUpdate{ID: "1", Details: &d, PerformerIDs: []string{}})
			}},
		{"update many", `{"data":{"galleriesUpdate":[{"id":"1"}]}}`, `{"input":[{"id":"1","organized":true}]}`,
			func(cl *Client) error {
				yes := true
				return cl.UpdateGalleries(ctx, GalleryUpdate{ID: "1", Organized: &yes})
			}},
		{"clear", `{"data":{"galleryUpdate":{"id":"1"}}}`, `{"input":{"date":null,"id":"1","scene_ids":[]}}`,
			func(cl *Client) error { return cl.ClearGalleryFields(ctx, "1", "date", "scene_ids") }},
		{"delete", `{"data":{"galleryDestroy":true}}`, `{"input":{"delete_file":false,"delete_generated":true,"destroy_file_entry":false,"ids":["1"]}}`,
			func(cl *Client) error {
				return cl.DeleteGalleries(ctx, []string{"1"}, DeleteOptions{DeleteGenerated: true})
			}},
		{"add images", `{"data":{"addGalleryImages":true}}`, `{"input":{"gallery_id":"1","image_ids":["30","31"]}}`,
			func(cl *Client) error { return cl.AddGalleryImages(ctx, "1", "30", "31") }},
		{"remove images", `{"data":{"removeGalleryImages":true}}`, `{"input":{"gallery_id":"1","image_ids":["30"]}}`,
			func(cl *Client) error { return cl.RemoveGalleryImages(ctx, "1", "30") }},
		{"set cover", `{"data":{"setGalleryCover":true}}`, `{"input":{"cover_image_id":"31","gallery_id":"1"}}`,
			func(cl *Client) error { return cl.SetGalleryCover(ctx, "1", "31") }},
		{"reset cover", `{"data":{"resetGalleryCover":true}}`, `{"input":{"gallery_id":"1"}}`,
			func(cl *Client) error { return cl.ResetGalleryCover(ctx, "1") }},
		{"chapter create", `{"data":{"galleryChapterCreate":{"id":"5"}}}`, `{"input":{"gallery_id":"1","image_index":2,"title":"Two"}}`,
			func(cl *Client) error { _, err := cl.CreateGalleryChapter(ctx, "1", "Two", 2); return err }},
		{"chapter update", `{"data":{"galleryChapterUpdate":{"id":"5"}}}`, `{"input":{"id":"5","image_index":3}}`,
			func(cl *Client) error {
				i := 3
				return cl.UpdateGalleryChapter(ctx, GalleryChapterUpdate{ID: "5", ImageIndex: &i})
			}},
		{"chapter delete", `{"data":{"galleryChapterDestroy":true}}`, `{"id":"5"}`,
			func(cl *Client) error { return cl.DeleteGalleryChapter(ctx, "5") }},
		{"add scenes", `{"data":{"bulkGalleryUpdate":[]}}`, `{"input":{"ids":["1"],"scene_ids":{"ids":["2"],"mode":"ADD"}}}`,
			func(cl *Client) error { return cl.AddGalleryScenes(ctx, []string{"2"}, "1") }},
		{"organized", `{"data":{"bulkGalleryUpdate":[]}}`, `{"input":{"ids":["1"],"organized":false}}`,
			func(cl *Client) error { return cl.SetGalleriesOrganized(ctx, false, "1") }},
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
