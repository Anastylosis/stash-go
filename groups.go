package stash

import (
	"context"
	"fmt"
)

// Group is a Stash group (a movie before Stash 0.28). One reached through a
// scene carries only ID and Name.
type Group struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Aliases          string             `json:"aliases"`
	Duration         *int               `json:"duration"`
	Date             string             `json:"date"`
	Rating100        *int               `json:"rating100"`
	Studio           *Studio            `json:"studio"`
	Director         string             `json:"director"`
	Synopsis         string             `json:"synopsis"`
	URLs             []string           `json:"urls"`
	Tags             []Tag              `json:"tags"`
	ContainingGroups []GroupDescription `json:"containing_groups"`
	SubGroups        []GroupDescription `json:"sub_groups"`
	FrontImagePath   string             `json:"front_image_path"`
	BackImagePath    string             `json:"back_image_path"`
	SceneCount       int                `json:"scene_count"`
	PerformerCount   int                `json:"performer_count"`
	SubGroupCount    int                `json:"sub_group_count"`
	OCounter         *int               `json:"o_counter"`
	CreatedAt        string             `json:"created_at"`
	UpdatedAt        string             `json:"updated_at"`
	CustomFields     map[string]any     `json:"custom_fields"`
}

// GroupDescription is a group's place in another, with the description that
// relation carries.
type GroupDescription struct {
	Group       Group  `json:"group"`
	Description string `json:"description"`
}

// GroupFields is the selection the group queries use; related groups carry
// only id and name, and the scene list is left out.
const GroupFields = `
	id name aliases duration date rating100 director synopsis urls
	studio { id name }
	tags { id name }
	containing_groups { group { id name } description }
	sub_groups { group { id name } description }
	front_image_path back_image_path
	scene_count performer_count sub_group_count o_counter
	created_at updated_at custom_fields`

// GroupRelation names a group and the description of the relation.
type GroupRelation struct {
	GroupID     string  `json:"group_id"`
	Description *string `json:"description,omitempty"`
}

// GroupInput is a group to create. Every field but Name is optional and
// omitted when empty.
type GroupInput struct {
	Name     string
	Aliases  string
	Duration int
	Date     string
	// Rating100 is 1–100.
	Rating100        *int
	StudioID         string
	Director         string
	Synopsis         string
	URLs             []string
	TagIDs           []string
	ContainingGroups []GroupRelation
	SubGroups        []GroupRelation
	// FrontImage and BackImage are URLs (fetched by the server) or data:
	// URIs; write-only.
	FrontImage   string
	BackImage    string
	CustomFields map[string]any
}

func (g GroupInput) fields() map[string]any {
	in := map[string]any{"name": g.Name}
	putStrings(in, map[string]string{"aliases": g.Aliases, "date": g.Date, "studio_id": g.StudioID,
		"director": g.Director, "synopsis": g.Synopsis, "front_image": g.FrontImage, "back_image": g.BackImage})
	putLists(in, map[string][]string{"urls": g.URLs, "tag_ids": g.TagIDs})
	if g.Duration > 0 {
		in["duration"] = g.Duration
	}
	if g.Rating100 != nil {
		in["rating100"] = *g.Rating100
	}
	if len(g.ContainingGroups) > 0 {
		in["containing_groups"] = g.ContainingGroups
	}
	if len(g.SubGroups) > 0 {
		in["sub_groups"] = g.SubGroups
	}
	if len(g.CustomFields) > 0 {
		in["custom_fields"] = g.CustomFields
	}
	return in
}

// GroupUpdate changes a group: a nil field is left alone, a set one is
// written, and a non-nil empty list empties that list.
type GroupUpdate struct {
	ID string

	Name       *string
	Aliases    *string
	Duration   *int
	Date       *string
	Rating100  *int
	StudioID   *string
	Director   *string
	Synopsis   *string
	FrontImage *string
	BackImage  *string

	URLs             []string
	TagIDs           []string
	ContainingGroups []GroupRelation
	SubGroups        []GroupRelation
	CustomFields     *CustomFieldsUpdate
}

func (u GroupUpdate) fields() map[string]any {
	in := map[string]any{"id": u.ID}
	putStringPtrs(in, map[string]*string{"name": u.Name, "aliases": u.Aliases, "date": u.Date, "studio_id": u.StudioID,
		"director": u.Director, "synopsis": u.Synopsis, "front_image": u.FrontImage, "back_image": u.BackImage})
	putListPtrs(in, map[string][]string{"urls": u.URLs, "tag_ids": u.TagIDs})
	if u.Duration != nil {
		in["duration"] = *u.Duration
	}
	if u.Rating100 != nil {
		in["rating100"] = *u.Rating100
	}
	if u.ContainingGroups != nil {
		in["containing_groups"] = u.ContainingGroups
	}
	if u.SubGroups != nil {
		in["sub_groups"] = u.SubGroups
	}
	if u.CustomFields != nil {
		in["custom_fields"] = *u.CustomFields
	}
	return in
}

// GroupFilter narrows [Client.FindGroups]. An unset field does not filter.
type GroupFilter struct {
	// NameContains matches anywhere in the name, case-insensitively.
	NameContains string
	// StudioIDs: groups of any of these studios.
	StudioIDs []string
	// Criteria is merged last: any GroupFilterType criterion.
	Criteria map[string]any
}

func (f GroupFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.NameContains != "" {
		out["name"] = contains(f.NameContains)
	}
	if len(f.StudioIDs) > 0 {
		out["studios"] = map[string]any{"value": f.StudioIDs, "modifier": "INCLUDES", "depth": 0}
	}
	mergeCriteria(out, f.Criteria)
	return out
}

var groupPage = page{"findGroups", "groups", "group_filter", "GroupFilterType", "id"}

// FindGroup returns one group by id.
func (c *Client) FindGroup(ctx context.Context, id string) (*Group, bool, error) {
	return findByID[Group](ctx, c, "findGroup", GroupFields, id)
}

// FindGroups returns one page of groups, sorted by id, and the total.
func (c *Client) FindGroups(ctx context.Context, filter GroupFilter, page, perPage int) ([]Group, int, error) {
	return findPage[Group](ctx, c, groupPage, GroupFields, filter.criteria(), page, perPage)
}

// FindAllGroups pages through every group matching the filter.
func (c *Client) FindAllGroups(ctx context.Context, filter GroupFilter, progress Progress) ([]Group, error) {
	return paginate(ctx, "groups", 100, progress, func(page, perPage int) ([]Group, int, error) {
		return c.FindGroups(ctx, filter, page, perPage)
	})
}

// CreateGroup creates a group and returns its id.
func (c *Client) CreateGroup(ctx context.Context, in GroupInput) (string, error) {
	if in.Name == "" {
		return "", fmt.Errorf("stash: creating group: no name")
	}
	return mutateID(ctx, c, "groupCreate", "GroupCreateInput", in.fields())
}

// UpdateGroup writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateGroup(ctx context.Context, update GroupUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating group: no id")
	}
	_, err := mutateID(ctx, c, "groupUpdate", "GroupUpdateInput", update.fields())
	return err
}

// ClearGroupFields empties the named GroupUpdateInput fields.
func (c *Client) ClearGroupFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "groupUpdate", "GroupUpdateInput", id, fields,
		set("urls", "tag_ids", "containing_groups", "sub_groups"))
}

// DeleteGroup removes a group; its scenes leave it.
func (c *Client) DeleteGroup(ctx context.Context, id string) error {
	return mutate(ctx, c, "deleting group "+id, `mutation($id: ID!) { groupDestroy(input: {id: $id}) }`, map[string]any{"id": id})
}

// DeleteGroups removes several groups in one request.
func (c *Client) DeleteGroups(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	return mutate(ctx, c, fmt.Sprintf("deleting %d groups", len(ids)),
		`mutation($ids: [ID!]!) { groupsDestroy(ids: $ids) }`, map[string]any{"ids": ids})
}

// AddGroupSubGroups puts groups inside containingID, at insertIndex when it
// is not nil (otherwise at the end).
func (c *Client) AddGroupSubGroups(ctx context.Context, containingID string, subGroups []GroupRelation, insertIndex *int) error {
	if len(subGroups) == 0 {
		return nil
	}
	input := map[string]any{"containing_group_id": containingID, "sub_groups": subGroups}
	if insertIndex != nil {
		input["insert_index"] = *insertIndex
	}
	return mutate(ctx, c, "adding sub-groups to group "+containingID,
		`mutation($input: GroupSubGroupAddInput!) { addGroupSubGroups(input: $input) }`, map[string]any{"input": input})
}

// RemoveGroupSubGroups takes groups out of containingID.
func (c *Client) RemoveGroupSubGroups(ctx context.Context, containingID string, subGroupIDs ...string) error {
	if len(subGroupIDs) == 0 {
		return nil
	}
	return mutate(ctx, c, "removing sub-groups from group "+containingID,
		`mutation($input: GroupSubGroupRemoveInput!) { removeGroupSubGroups(input: $input) }`,
		map[string]any{"input": map[string]any{"containing_group_id": containingID, "sub_group_ids": subGroupIDs}})
}

// ReorderSubGroups moves subGroupIDs, in that order, before (or with after,
// after) the sub-group insertAtID within groupID.
func (c *Client) ReorderSubGroups(ctx context.Context, groupID string, subGroupIDs []string, insertAtID string, after bool) error {
	if len(subGroupIDs) == 0 {
		return nil
	}
	return mutate(ctx, c, "reordering sub-groups of group "+groupID,
		`mutation($input: ReorderSubGroupsInput!) { reorderSubGroups(input: $input) }`,
		map[string]any{"input": map[string]any{"group_id": groupID, "sub_group_ids": subGroupIDs, "insert_at_id": insertAtID, "insert_after": after}})
}

// AddGroupTags adds tags to groups, keeping the ones they have.
func (c *Client) AddGroupTags(ctx context.Context, tagIDs []string, groupIDs ...string) error {
	return c.bulkEntityList(ctx, groupBulk, "tag_ids", "ids", "ADD", tagIDs, groupIDs)
}

// RemoveGroupTags removes tags from groups.
func (c *Client) RemoveGroupTags(ctx context.Context, tagIDs []string, groupIDs ...string) error {
	return c.bulkEntityList(ctx, groupBulk, "tag_ids", "ids", "REMOVE", tagIDs, groupIDs)
}

// AddGroupURLs adds urls to groups, keeping the ones they have.
func (c *Client) AddGroupURLs(ctx context.Context, urls []string, groupIDs ...string) error {
	return c.bulkEntityList(ctx, groupBulk, "urls", "values", "ADD", urls, groupIDs)
}

// RemoveGroupURLs removes urls from groups.
func (c *Client) RemoveGroupURLs(ctx context.Context, urls []string, groupIDs ...string) error {
	return c.bulkEntityList(ctx, groupBulk, "urls", "values", "REMOVE", urls, groupIDs)
}
