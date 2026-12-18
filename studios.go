package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// Studio a scene belongs to, and as the studio queries return one.
//
// A studio reached through a scene carries only ID and Name, for the reason
// [Performer] does: the shared scene selection asks for no more, because a
// page of scenes should not drag a full record along for each one.
type Studio struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	URLs       []string `json:"urls"`
	Details    string   `json:"details"`
	Aliases    []string `json:"aliases"`
	Rating100  *int     `json:"rating100"`
	Favorite   bool     `json:"favorite"`
	ImagePath  string   `json:"image_path"`
	SceneCount int      `json:"scene_count"`
	// OCounter (scenes and images) and SceneMarkerCount count this studio alone, not its children.
	OCounter         int       `json:"o_counter"`
	SceneMarkerCount int       `json:"scene_marker_count"`
	StashIDs         []StashID `json:"stash_ids"`
	ParentStudio     *Studio   `json:"parent_studio"`
}

// StudioFields is the selection the studio queries use. Exported for the same
// reason [SceneFields] is.
//
// child_studios is deliberately absent: a studio with many children would
// carry them all on every query, and a caller that wants the tree can ask for
// it. parent_studio is one level deep for the same reason.
const StudioFields = `
	id name urls details aliases rating100 favorite image_path scene_count
	o_counter scene_marker_count ignore_auto_tag organized created_at updated_at
	custom_fields
	tags { id name }
	stash_ids { endpoint stash_id }
	parent_studio { id name }`

// StudioInput is a studio to create. Every field but Name is optional and
// omitted when empty.
type StudioInput struct {
	Name     string
	Details  string
	ParentID string
	// ChildIDs makes these studios its children, taking them from any parent.
	ChildIDs []string
	Aliases  []string
	URLs     []string
	TagIDs   []string
	StashIDs []StashID
	// Image is a URL (fetched by the server) or a data: URI; write-only.
	Image         string
	Rating100     *int
	Favorite      *bool
	IgnoreAutoTag *bool
	Organized     *bool
	CustomFields  map[string]any
}

func (s StudioInput) fields() map[string]any {
	in := map[string]any{"name": s.Name}
	putStrings(in, map[string]string{"details": s.Details, "parent_id": s.ParentID, "image": s.Image})
	putLists(in, map[string][]string{"child_ids": s.ChildIDs, "aliases": s.Aliases, "urls": s.URLs, "tag_ids": s.TagIDs})
	if len(s.StashIDs) > 0 {
		in["stash_ids"] = s.StashIDs
	}
	if s.Rating100 != nil {
		in["rating100"] = *s.Rating100
	}
	putBools(in, map[string]*bool{"favorite": s.Favorite, "ignore_auto_tag": s.IgnoreAutoTag, "organized": s.Organized})
	if len(s.CustomFields) > 0 {
		in["custom_fields"] = s.CustomFields
	}
	return in
}

// StudioUpdate changes a studio: a nil field is left alone, a set one is
// written, and a non-nil empty list empties that list. [Client.ClearStudioFields]
// empties the others.
type StudioUpdate struct {
	ID string

	Name          *string
	Details       *string
	ParentID      *string
	Image         *string
	Rating100     *int
	Favorite      *bool
	IgnoreAutoTag *bool
	Organized     *bool
	CustomFields  *CustomFieldsUpdate

	// Lists replace what is stored. ChildIDs: a current child left out loses
	// its parent.
	ChildIDs []string
	Aliases  []string
	URLs     []string
	TagIDs   []string
	StashIDs []StashID
}

func (s StudioUpdate) fields() map[string]any {
	in := map[string]any{"id": s.ID}
	putStringPtrs(in, map[string]*string{"name": s.Name, "details": s.Details, "parent_id": s.ParentID, "image": s.Image})
	putListPtrs(in, map[string][]string{"child_ids": s.ChildIDs, "aliases": s.Aliases, "urls": s.URLs, "tag_ids": s.TagIDs})
	if s.StashIDs != nil {
		in["stash_ids"] = s.StashIDs
	}
	if s.Rating100 != nil {
		in["rating100"] = *s.Rating100
	}
	putBools(in, map[string]*bool{"favorite": s.Favorite, "ignore_auto_tag": s.IgnoreAutoTag, "organized": s.Organized})
	if s.CustomFields != nil {
		in["custom_fields"] = *s.CustomFields
	}
	return in
}

// FindStudioByID returns one studio with everything Stash stores about it.
func (c *Client) FindStudioByID(ctx context.Context, id string) (studio *Studio, found bool, err error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($id: ID!) { findStudio(id: $id) {` + StudioFields + `} }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return nil, false, fmt.Errorf("stash: finding studio %s: %w", id, err)
	}
	var result struct {
		FindStudio *Studio `json:"findStudio"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding studio %s: %w", id, err)
	}
	if result.FindStudio == nil {
		return nil, false, nil
	}
	return result.FindStudio, true, nil
}

// StudioFilter narrows [Client.FindStudios]. The zero value matches every studio.
type StudioFilter struct {
	// NameContains matches anywhere in the name, case-insensitively.
	NameContains string
	// AliasContains matches anywhere in any alias, case-insensitively. Set
	// with NameContains, both must match; search twice for either.
	AliasContains string

	// Criteria is merged into the criteria last, overriding a typed field on
	// the same key: any criterion of Stash's StudioFilterType, in its own notation.
	Criteria map[string]any
}

func (f StudioFilter) criteria() map[string]any {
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

// FindStudios returns one page of studios matching the filter plus the total
// count. Pages are 1-based and sorted by name, so paging is stable. Matching
// is by substring: check the name or alias of each result before treating it
// as the one meant.
func (c *Client) FindStudios(ctx context.Context, filter StudioFilter, page, perPage int) ([]Studio, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType, $studio_filter: StudioFilterType) {
			findStudios(filter: $filter, studio_filter: $studio_filter) {
				count studios {` + StudioFields + `} } }`,
		Variables: map[string]any{
			"filter": map[string]any{
				"page": page, "per_page": perPage, "sort": "name", "direction": "ASC",
			},
			"studio_filter": filter.criteria(),
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding studios: %w", err)
	}
	var result struct {
		FindStudios struct {
			Count   int      `json:"count"`
			Studios []Studio `json:"studios"`
		} `json:"findStudios"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding studios: %w", err)
	}
	return result.FindStudios.Studios, result.FindStudios.Count, nil
}

// Studios returns one page of studios plus the total count, sorted by name.
func (c *Client) Studios(ctx context.Context, page, perPage int) ([]Studio, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType) { findStudios(filter: $filter) {
			count studios {` + StudioFields + `} } }`,
		Variables: map[string]any{"filter": map[string]any{
			"page": page, "per_page": perPage, "sort": "name", "direction": "ASC",
		}},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding studios: %w", err)
	}
	var result struct {
		FindStudios struct {
			Count   int      `json:"count"`
			Studios []Studio `json:"studios"`
		} `json:"findStudios"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding studios: %w", err)
	}
	return result.FindStudios.Studios, result.FindStudios.Count, nil
}

// CreateStudioFrom creates a studio with full details and returns its ID.
// [Client.CreateStudio] is the same call for a name alone.
func (c *Client) CreateStudioFrom(ctx context.Context, in StudioInput) (string, error) {
	if in.Name == "" {
		return "", fmt.Errorf("stash: creating studio: no name")
	}
	return c.studioMutation(ctx, "studioCreate", "StudioCreateInput", in.Name, in.fields())
}

// UpdateStudio writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateStudio(ctx context.Context, update StudioUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating studio: no id")
	}
	_, err := c.studioMutation(ctx, "studioUpdate", "StudioUpdateInput", update.ID, update.fields())
	return err
}

func (c *Client) studioMutation(ctx context.Context, mutation, inputType, what string, input map[string]any) (string, error) {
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

// ClearStudioFields empties the named StudioUpdateInput fields.
func (c *Client) ClearStudioFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "studioUpdate", "StudioUpdateInput", id, fields, studioLists)
}

// DeleteStudio removes a studio. Its scenes are not touched; they lose the
// studio.
func (c *Client) DeleteStudio(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("stash: deleting studio: no id")
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($id: ID!) { studioDestroy(input: {id: $id}) }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting studio %s: %w", id, err)
	}
	return nil
}

// DeleteStudios removes several studios in one request. All or nothing: one
// id that does not exist fails the call with nothing deleted.
func (c *Client) DeleteStudios(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($ids: [ID!]!) { studiosDestroy(ids: $ids) }`,
		Variables: map[string]any{"ids": ids},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting %d studios: %w", len(ids), err)
	}
	return nil
}

// FindAllStudios pages through every studio matching the filter.
func (c *Client) FindAllStudios(ctx context.Context, filter StudioFilter, progress Progress) ([]Studio, error) {
	return paginate(ctx, "studios", 100, progress, func(page, perPage int) ([]Studio, int, error) {
		return c.FindStudios(ctx, filter, page, perPage)
	})
}
