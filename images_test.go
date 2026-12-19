package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestImageCalls(t *testing.T) {
	ctx := context.Background()
	image := `{"id":"3","title":"I","organized":true,"o_counter":2,
		"visual_files":[{"id":"30","path":"/media/images/a.png","basename":"a.png","size":162,"format":"png","width":64,"height":48}],
		"paths":{"thumbnail":"/t","preview":null,"image":"/i"},"galleries":[{"id":"1","title":"G"}],"custom_fields":{}}`
	no := false
	for _, c := range []struct {
		name, reply, wantVars string
		run                   func(*Client) error
	}{
		{"find one", `{"data":{"findImage":` + image + `}}`, `{"id":"3"}`, func(cl *Client) error {
			i, found, err := cl.FindImage(ctx, "3")
			if err == nil && (!found || len(i.Files) != 1 || i.Files[0].Width != 64 || i.Paths.Image != "/i" || i.Galleries[0].ID != "1") {
				t.Errorf("got %+v", i)
			}
			return err
		}},
		{"find by checksum", `{"data":{"findImage":null}}`, `{"c":"abc"}`, func(cl *Client) error {
			if _, found, err := cl.FindImageByChecksum(ctx, "abc"); err != nil || found {
				t.Errorf("found = %v, %v", found, err)
			}
			return nil
		}},
		{"find page", `{"data":{"findImages":{"count":1,"images":[` + image + `]}}}`,
			`{"f":{"galleries":{"modifier":"INCLUDES","value":["1"]},"organized":false,"path":{"modifier":"INCLUDES","value":"\"/media\""}},"filter":{"direction":"ASC","page":1,"per_page":10,"sort":"path"}}`,
			func(cl *Client) error {
				_, n, err := cl.FindImages(ctx, ImageFilter{PathContains: "/media", GalleryIDs: []string{"1"}, Organized: &no}, 1, 10)
				checkLen(t, n, 1)
				return err
			}},
		{"totals", `{"data":{"findImages":{"count":5,"megapixels":1.5,"filesize":1024}}}`, `{"f":{}}`, func(cl *Client) error {
			got, err := cl.ImagesTotals(ctx, ImageFilter{})
			if err == nil && got != (ImageTotals{Count: 5, Megapixels: 1.5, Filesize: 1024}) {
				t.Errorf("got %+v", got)
			}
			return err
		}},
		{"update", `{"data":{"imageUpdate":{"id":"3"}}}`, `{"input":{"id":"3","organized":true,"tag_ids":[]}}`, func(cl *Client) error {
			yes := true
			return cl.UpdateImage(ctx, ImageUpdate{ID: "3", Organized: &yes, TagIDs: []string{}})
		}},
		{"update many", `{"data":{"imagesUpdate":[{"id":"3"},{"id":"4"}]}}`, `{"input":[{"id":"3","title":"a"},{"id":"4","title":"a"}]}`,
			func(cl *Client) error {
				title := "a"
				return cl.UpdateImages(ctx, ImageUpdate{ID: "3", Title: &title}, ImageUpdate{ID: "4", Title: &title})
			}},
		{"clear", `{"data":{"imageUpdate":{"id":"3"}}}`, `{"input":{"gallery_ids":[],"id":"3","rating100":null}}`,
			func(cl *Client) error { return cl.ClearImageFields(ctx, "3", "rating100", "gallery_ids") }},
		{"delete", `{"data":{"imageDestroy":true}}`, `{"input":{"delete_file":true,"delete_generated":false,"destroy_file_entry":false,"id":"3"}}`,
			func(cl *Client) error { return cl.DeleteImage(ctx, "3", DeleteOptions{DeleteFile: true}) }},
		{"delete many", `{"data":{"imagesDestroy":true}}`, `{"input":{"delete_file":false,"delete_generated":false,"destroy_file_entry":false,"ids":["3","4"]}}`,
			func(cl *Client) error { return cl.DeleteImages(ctx, []string{"3", "4"}, DeleteOptions{}) }},
		{"o up", `{"data":{"imageIncrementO":3}}`, `{"id":"3"}`, func(cl *Client) error {
			n, err := cl.IncrementImageO(ctx, "3")
			checkLen(t, n, 3)
			return err
		}},
		{"o down", `{"data":{"imageDecrementO":2}}`, `{"id":"3"}`, func(cl *Client) error { _, err := cl.DecrementImageO(ctx, "3"); return err }},
		{"o reset", `{"data":{"imageResetO":0}}`, `{"id":"3"}`, func(cl *Client) error { _, err := cl.ResetImageO(ctx, "3"); return err }},
		{"add to galleries", `{"data":{"bulkImageUpdate":[]}}`, `{"input":{"gallery_ids":{"ids":["1"],"mode":"ADD"},"ids":["3"]}}`,
			func(cl *Client) error { return cl.AddImagesToGalleries(ctx, []string{"1"}, "3") }},
		{"remove performers", `{"data":{"bulkImageUpdate":[]}}`, `{"input":{"ids":["3"],"performer_ids":{"ids":["5"],"mode":"REMOVE"}}}`,
			func(cl *Client) error { return cl.RemoveImagePerformers(ctx, []string{"5"}, "3") }},
		{"organized", `{"data":{"bulkImageUpdate":[]}}`, `{"input":{"ids":["3","4"],"organized":true}}`,
			func(cl *Client) error { return cl.SetImagesOrganized(ctx, true, "3", "4") }},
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
