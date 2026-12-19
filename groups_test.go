package stash

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestGroupCalls(t *testing.T) {
	ctx := context.Background()
	group := `{"id":"7","name":"A Series","duration":3600,"studio":{"id":"2","name":"S"},
		"sub_groups":[{"group":{"id":"8","name":"Part 1"},"description":"first"}],"scene_count":4,"custom_fields":{"k":"v"}}`
	for _, c := range []struct {
		name, reply, wantVars string
		run                   func(*Client) error
	}{
		{"find one", `{"data":{"findGroup":` + group + `}}`, `{"id":"7"}`, func(cl *Client) error {
			g, found, err := cl.FindGroup(ctx, "7")
			if err == nil && (!found || g.Duration == nil || *g.Duration != 3600 || g.SubGroups[0].Description != "first" || g.CustomFields["k"] != "v") {
				t.Errorf("got %+v", g)
			}
			return err
		}},
		{"find missing", `{"data":{"findGroup":null}}`, `{"id":"9"}`, func(cl *Client) error {
			if _, found, err := cl.FindGroup(ctx, "9"); err != nil || found {
				t.Errorf("found = %v, err = %v", found, err)
			}
			return nil
		}},
		{"find page", `{"data":{"findGroups":{"count":1,"groups":[` + group + `]}}}`,
			`{"f":{"name":{"modifier":"INCLUDES","value":"\"Ser\""}},"filter":{"direction":"ASC","page":1,"per_page":5,"sort":"id"}}`,
			func(cl *Client) error {
				got, n, err := cl.FindGroups(ctx, GroupFilter{NameContains: "Ser"}, 1, 5)
				if err == nil && (n != 1 || len(got) != 1) {
					t.Errorf("got %d of %d", len(got), n)
				}
				return err
			}},
		{"create", `{"data":{"groupCreate":{"id":"7"}}}`,
			`{"input":{"duration":60,"name":"A Series","sub_groups":[{"description":"first","group_id":"8"},{"group_id":"9"}],"tag_ids":["3"]}}`,
			func(cl *Client) error {
				d := "first"
				_, err := cl.CreateGroup(ctx, GroupInput{Name: "A Series", Duration: 60, TagIDs: []string{"3"},
					SubGroups: []GroupRelation{{GroupID: "8", Description: &d}, {GroupID: "9"}}})
				return err
			}},
		{"update", `{"data":{"groupUpdate":{"id":"7"}}}`, `{"input":{"custom_fields":{"remove":["k"]},"id":"7","synopsis":"","urls":[]}}`,
			func(cl *Client) error {
				empty := ""
				return cl.UpdateGroup(ctx, GroupUpdate{ID: "7", Synopsis: &empty, URLs: []string{}, CustomFields: &CustomFieldsUpdate{Remove: []string{"k"}}})
			}},
		{"clear", `{"data":{"groupUpdate":{"id":"7"}}}`, `{"input":{"duration":null,"id":"7","studio_id":null,"sub_groups":[]}}`,
			func(cl *Client) error { return cl.ClearGroupFields(ctx, "7", "duration", "studio_id", "sub_groups") }},
		{"delete", `{"data":{"groupDestroy":true}}`, `{"id":"7"}`, func(cl *Client) error { return cl.DeleteGroup(ctx, "7") }},
		{"delete many", `{"data":{"groupsDestroy":true}}`, `{"ids":["7","8"]}`, func(cl *Client) error { return cl.DeleteGroups(ctx, "7", "8") }},
		{"add sub-groups", `{"data":{"addGroupSubGroups":true}}`,
			`{"input":{"containing_group_id":"7","insert_index":0,"sub_groups":[{"group_id":"9"}]}}`,
			func(cl *Client) error {
				zero := 0
				return cl.AddGroupSubGroups(ctx, "7", []GroupRelation{{GroupID: "9"}}, &zero)
			}},
		{"remove sub-groups", `{"data":{"removeGroupSubGroups":true}}`, `{"input":{"containing_group_id":"7","sub_group_ids":["9"]}}`,
			func(cl *Client) error { return cl.RemoveGroupSubGroups(ctx, "7", "9") }},
		{"reorder", `{"data":{"reorderSubGroups":true}}`,
			`{"input":{"group_id":"7","insert_after":true,"insert_at_id":"8","sub_group_ids":["9"]}}`,
			func(cl *Client) error { return cl.ReorderSubGroups(ctx, "7", []string{"9"}, "8", true) }},
		{"add tags", `{"data":{"bulkGroupUpdate":[]}}`, `{"input":{"ids":["7"],"tag_ids":{"ids":["3"],"mode":"ADD"}}}`,
			func(cl *Client) error { return cl.AddGroupTags(ctx, []string{"3"}, "7") }},
		{"remove urls", `{"data":{"bulkGroupUpdate":[]}}`, `{"input":{"ids":["7"],"urls":{"mode":"REMOVE","values":["https://x.test"]}}}`,
			func(cl *Client) error { return cl.RemoveGroupURLs(ctx, []string{"https://x.test"}, "7") }},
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
