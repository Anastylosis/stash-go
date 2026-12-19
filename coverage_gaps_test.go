package stash

import (
	"context"
	"testing"
)

// Calls whose other tests stop short of sending, so their requests also pass
// through the schema check.
func TestRemainingRequestsAgainstTheSchema(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"assign file", `{"data":{"sceneAssignFile":true}}`, `{"input":{"file_id":"40","scene_id":"1"}}`,
			func(cl *Client) error { return cl.AssignFile(ctx, "1", "40") }},
		{"auto tag", `{"data":{"metadataAutoTag":"5"}}`, `{"input":{"performers":["*"],"tags":["3"]}}`,
			func(cl *Client) error {
				_, err := cl.MetadataAutoTag(ctx, AutoTagOptions{Performers: []string{"*"}, Tags: []string{"3"}})
				return err
			}},
		{"uninstall packages", `{"data":{"uninstallPackages":"6"}}`, `{"packages":[{"id":"p","sourceURL":"https://index.test/index.yml"}],"type":"Plugin"}`,
			func(cl *Client) error {
				_, err := cl.UninstallPackages(ctx, PackagePlugin, PackageSpec{ID: "p", SourceURL: "https://index.test/index.yml"})
				return err
			}},
		{"batch tag performers", `{"data":{"stashBoxBatchPerformerTag":"7"}}`,
			`{"input":{"createParent":false,"names":["A"],"refresh":true,"stash_box_endpoint":"https://box.test/graphql"}}`,
			func(cl *Client) error {
				_, err := cl.StashBoxBatchTag(ctx, BatchTagPerformers, BatchTagOptions{Endpoint: "https://box.test/graphql", Names: []string{"A"}, Refresh: true})
				return err
			}},
		{"batch tag studios", `{"data":{"stashBoxBatchStudioTag":"8"}}`,
			`{"input":{"createParent":true,"ids":["2"],"refresh":false,"stash_box_endpoint":"https://box.test/graphql"}}`,
			func(cl *Client) error {
				_, err := cl.StashBoxBatchTag(ctx, BatchTagStudios, BatchTagOptions{Endpoint: "https://box.test/graphql", IDs: []string{"2"}, CreateParent: true})
				return err
			}},
	})
}
