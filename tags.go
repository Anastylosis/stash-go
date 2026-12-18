package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// TagFields is the selection the tag queries use.
const TagFields = `
	id name sort_name description aliases favorite ignore_auto_tag image_path
	scene_count created_at updated_at custom_fields
	stash_ids { endpoint stash_id }
	parents { id name }
	children { id name }`

// TagInput is a tag to create. Every field but Name is optional and omitted
// when empty.
type TagInput struct {
	Name        string
	SortName    string
	Description string
	Aliases     []string
	ParentIDs   []string
	ChildIDs    []string
	StashIDs    []StashID
	// Image is a URL (fetched by the server) or a data: URI; write-only.
	Image         string
	Favorite      *bool
	IgnoreAutoTag *bool
	CustomFields  map[string]any
}

func (t TagInput) fields() map[string]any {
	in := map[string]any{"name": t.Name}
	putStrings(in, map[string]string{"sort_name": t.SortName, "description": t.Description, "image": t.Image})
	putLists(in, map[string][]string{"aliases": t.Aliases, "parent_ids": t.ParentIDs, "child_ids": t.ChildIDs})
	if len(t.StashIDs) > 0 {
		in["stash_ids"] = t.StashIDs
	}
	putBools(in, map[string]*bool{"favorite": t.Favorite, "ignore_auto_tag": t.IgnoreAutoTag})
	if len(t.CustomFields) > 0 {
		in["custom_fields"] = t.CustomFields
	}
	return in
}

// TagUpdate changes a tag: a nil field is left alone, a set one is written,
// and a non-nil empty list empties that list. [Client.ClearTagFields] empties
// the others.
type TagUpdate struct {
	ID string

	Name          *string
	SortName      *string
	Description   *string
	Image         *string
	Favorite      *bool
	IgnoreAutoTag *bool
	CustomFields  *CustomFieldsUpdate

	// Lists replace what is stored, including the tag's place in the hierarchy.
	Aliases   []string
	ParentIDs []string
	ChildIDs  []string
	StashIDs  []StashID
}

func (t TagUpdate) fields() map[string]any {
	in := map[string]any{}
	if t.ID != "" {
		in["id"] = t.ID
	}
	putStringPtrs(in, map[string]*string{"name": t.Name, "sort_name": t.SortName, "description": t.Description, "image": t.Image})
	putListPtrs(in, map[string][]string{"aliases": t.Aliases, "parent_ids": t.ParentIDs, "child_ids": t.ChildIDs})
	if t.StashIDs != nil {
		in["stash_ids"] = t.StashIDs
	}
	putBools(in, map[string]*bool{"favorite": t.Favorite, "ignore_auto_tag": t.IgnoreAutoTag})
	if t.CustomFields != nil {
		in["custom_fields"] = *t.CustomFields
	}
	return in
}

// FindTagByID returns one tag with everything Stash stores about it.
func (c *Client) FindTagByID(ctx context.Context, id string) (tag *Tag, found bool, err error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($id: ID!) { findTag(id: $id) {` + TagFields + `} }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return nil, false, fmt.Errorf("stash: finding tag %s: %w", id, err)
	}
	var result struct {
		FindTag *Tag `json:"findTag"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding tag %s: %w", id, err)
	}
	if result.FindTag == nil {
		return nil, false, nil
	}
	return result.FindTag, true, nil
}

// TagFilter narrows [Client.FindTags]. The zero value matches every tag.
type TagFilter struct {
	// NameContains matches anywhere in the name, case-insensitively.
	NameContains string
	// AliasContains matches anywhere in any alias, case-insensitively. Set
	// with NameContains, both must match; search twice for either.
	AliasContains string

	// Criteria is merged into the criteria last, overriding a typed field on
	// the same key: any criterion of Stash's TagFilterType, in its own notation.
	Criteria map[string]any
}

func (f TagFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.NameContains != "" {
		out["name"] = map[string]any{"value": f.NameContains, "modifier": "INCLUDES"}
	}
	if f.AliasContains != "" {
		out["aliases"] = map[string]any{"value": f.AliasContains, "modifier": "INCLUDES"}
	}
	mergeCriteria(out, f.Criteria)
	return out
}

// FindTags returns one page of tags matching the filter plus the total
// count. Pages are 1-based and sorted by name, so paging is stable. Matching
// is by substring: check the name or alias of each result before treating it
// as the one meant.
func (c *Client) FindTags(ctx context.Context, filter TagFilter, page, perPage int) ([]Tag, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType, $tag_filter: TagFilterType) {
			findTags(filter: $filter, tag_filter: $tag_filter) {
				count tags {` + TagFields + `} } }`,
		Variables: map[string]any{
			"filter": map[string]any{
				"page": page, "per_page": perPage, "sort": "name", "direction": "ASC",
			},
			"tag_filter": filter.criteria(),
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding tags: %w", err)
	}
	var result struct {
		FindTags struct {
			Count int   `json:"count"`
			Tags  []Tag `json:"tags"`
		} `json:"findTags"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding tags: %w", err)
	}
	return result.FindTags.Tags, result.FindTags.Count, nil
}

// Tags returns one page of tags plus the total count, sorted by name.
func (c *Client) Tags(ctx context.Context, page, perPage int) ([]Tag, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType) { findTags(filter: $filter) {
			count tags {` + TagFields + `} } }`,
		Variables: map[string]any{"filter": map[string]any{
			"page": page, "per_page": perPage, "sort": "name", "direction": "ASC",
		}},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding tags: %w", err)
	}
	var result struct {
		FindTags struct {
			Count int   `json:"count"`
			Tags  []Tag `json:"tags"`
		} `json:"findTags"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding tags: %w", err)
	}
	return result.FindTags.Tags, result.FindTags.Count, nil
}

// CreateTagFrom creates a tag with full details and returns its ID.
// [Client.CreateTag] is the same call for a name alone.
func (c *Client) CreateTagFrom(ctx context.Context, in TagInput) (string, error) {
	if in.Name == "" {
		return "", fmt.Errorf("stash: creating tag: no name")
	}
	return c.tagMutation(ctx, "tagCreate", "TagCreateInput", in.Name, in.fields())
}

// UpdateTag writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateTag(ctx context.Context, update TagUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating tag: no id")
	}
	_, err := c.tagMutation(ctx, "tagUpdate", "TagUpdateInput", update.ID, update.fields())
	return err
}

func (c *Client) tagMutation(ctx context.Context, mutation, inputType, what string, input map[string]any) (string, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ` + inputType + `!) { ` + mutation + `(input: $input) { id } }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return "", fmt.Errorf("stash: %s %q: %w", mutation, what, err)
	}
	var result map[string]struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding %s: %w", mutation, err)
	}
	return result[mutation].ID, nil
}

// ClearTagFields empties the named TagUpdateInput fields.
func (c *Client) ClearTagFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "tagUpdate", "TagUpdateInput", id, fields, tagLists)
}

// DeleteTag removes a tag. Scenes carrying it simply lose it.
func (c *Client) DeleteTag(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("stash: deleting tag: no id")
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($id: ID!) { tagDestroy(input: {id: $id}) }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting tag %s: %w", id, err)
	}
	return nil
}

// DeleteTags removes several tags in one request. All or nothing: one id that
// does not exist fails the call with nothing deleted.
func (c *Client) DeleteTags(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($ids: [ID!]!) { tagsDestroy(ids: $ids) }`,
		Variables: map[string]any{"ids": ids},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting %d tags: %w", len(ids), err)
	}
	return nil
}

// MergeTags folds the source tags into the destination and deletes them,
// moving everything they were on across.
//
// values, when set, is applied to the destination as part of the merge — the
// place to keep a source's better name or description, since the sources are
// gone afterwards. This is not reversible.
func (c *Client) MergeTags(ctx context.Context, destinationID string, sourceIDs []string, values *TagUpdate) error {
	if destinationID == "" {
		return fmt.Errorf("stash: merging tags: no destination")
	}
	if len(sourceIDs) == 0 {
		return fmt.Errorf("stash: merging tags: no sources")
	}
	for _, id := range sourceIDs {
		if id == destinationID {
			// Stash would fold the destination into itself and delete it.
			return fmt.Errorf("stash: merging tags: %s is both source and destination", id)
		}
	}
	input := map[string]any{"source": sourceIDs, "destination": destinationID}
	if values != nil {
		v := *values
		v.ID = destinationID
		input["values"] = v.fields()
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: TagsMergeInput!) { tagsMerge(input: $input) { id } }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: merging %d tags into %s: %w", len(sourceIDs), destinationID, err)
	}
	return nil
}

// FindAllTags pages through every tag matching the filter.
func (c *Client) FindAllTags(ctx context.Context, filter TagFilter, progress Progress) ([]Tag, error) {
	return paginate(ctx, "tags", 100, progress, func(page, perPage int) ([]Tag, int, error) {
		return c.FindTags(ctx, filter, page, perPage)
	})
}
