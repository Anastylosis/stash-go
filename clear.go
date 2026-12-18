package stash

import (
	"context"
	"fmt"
)

// See docs/usage.md#clearing-a-field.

var (
	sceneLists     = set("urls", "tag_ids", "performer_ids", "gallery_ids", "stash_ids", "groups")
	performerLists = set("alias_list", "urls", "tag_ids", "stash_ids")
	studioLists    = set("aliases", "urls", "tag_ids", "stash_ids", "child_ids")
	tagLists       = set("aliases", "parent_ids", "child_ids", "stash_ids")

	booleanFields = set("favorite", "organized", "ignore_auto_tag")
)

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

func (c *Client) clearFields(ctx context.Context, mutation, inputType, id string, fields []string, lists map[string]bool) error {
	if id == "" {
		return fmt.Errorf("stash: %s: no id", mutation)
	}
	if len(fields) == 0 {
		return nil
	}
	in := map[string]any{"id": id}
	for _, f := range fields {
		switch {
		case !isFieldName(f):
			return fmt.Errorf("stash: %s: %q is not a field name", mutation, f)
		case booleanFields[f]:
			return fmt.Errorf("stash: %s: %q is a boolean and cannot be cleared; set it to false", mutation, f)
		case lists[f]:
			in[f] = []any{}
		case f == "custom_fields":
			in[f] = map[string]any{"full": map[string]any{}}
		default:
			in[f] = nil
		}
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ` + inputType + `!) { ` + mutation + `(input: $input) { id } }`,
		Variables: map[string]any{"input": in},
	})
	if err != nil {
		return fmt.Errorf("stash: clearing fields on %s: %w", id, err)
	}
	return nil
}
