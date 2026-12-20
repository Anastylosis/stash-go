package stash

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// SceneMarker is a point or span in a scene, labelled by a primary tag.
type SceneMarker struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Seconds    float64  `json:"seconds"`
	EndSeconds *float64 `json:"end_seconds"`
	// Scene carries only ID and Title.
	Scene      Scene  `json:"scene"`
	PrimaryTag Tag    `json:"primary_tag"`
	Tags       []Tag  `json:"tags"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	// Stream, Preview and Screenshot are URLs for [Client.Fetch].
	Stream     string `json:"stream"`
	Preview    string `json:"preview"`
	Screenshot string `json:"screenshot"`
}

// SceneMarkerFields is the selection the marker queries use.
const SceneMarkerFields = `
	id title seconds end_seconds
	scene { id title }
	primary_tag { id name }
	tags { id name }
	created_at updated_at stream preview screenshot`

// SceneMarkerInput is a marker to create.
type SceneMarkerInput struct {
	SceneID      string
	Title        string
	Seconds      float64
	EndSeconds   *float64
	PrimaryTagID string
	TagIDs       []string
}

// SceneMarkerUpdate changes a marker: a nil field is left alone, a set one is
// written, and a non-nil empty TagIDs empties the tags.
type SceneMarkerUpdate struct {
	ID           string
	Title        *string
	Seconds      *float64
	EndSeconds   *float64
	SceneID      *string
	PrimaryTagID *string
	TagIDs       []string
}

func (u SceneMarkerUpdate) fields() map[string]any {
	in := map[string]any{"id": u.ID}
	putStringPtrs(in, map[string]*string{"title": u.Title, "scene_id": u.SceneID, "primary_tag_id": u.PrimaryTagID})
	putListPtrs(in, map[string][]string{"tag_ids": u.TagIDs})
	if u.Seconds != nil {
		in["seconds"] = *u.Seconds
	}
	if u.EndSeconds != nil {
		in["end_seconds"] = *u.EndSeconds
	}
	return in
}

// SceneMarkerFilter narrows [Client.FindSceneMarkers]. An unset field does not
// filter.
type SceneMarkerFilter struct {
	// SceneIDs: markers on any of these scenes.
	SceneIDs []string
	// TagIDs: markers carrying any of these tags, primary or not.
	TagIDs []string
	// Criteria is merged last: any SceneMarkerFilterType criterion.
	Criteria map[string]any
}

func (f SceneMarkerFilter) criteria() map[string]any {
	out := map[string]any{}
	if len(f.SceneIDs) > 0 {
		out["scenes"] = map[string]any{"value": f.SceneIDs, "modifier": "INCLUDES"}
	}
	if len(f.TagIDs) > 0 {
		out["tags"] = map[string]any{"value": f.TagIDs, "modifier": "INCLUDES", "depth": 0}
	}
	mergeCriteria(out, f.Criteria)
	return out
}

var markerPage = page{"findSceneMarkers", "scene_markers", "scene_marker_filter", "SceneMarkerFilterType", "id"}

// FindSceneMarkers returns one page of markers, sorted by id, and the total.
func (c *Client) FindSceneMarkers(ctx context.Context, filter SceneMarkerFilter, page, perPage int) ([]SceneMarker, int, error) {
	return findPage[SceneMarker](ctx, c, markerPage, SceneMarkerFields, filter.criteria(), page, perPage)
}

// FindAllSceneMarkers pages through every marker matching the filter.
func (c *Client) FindAllSceneMarkers(ctx context.Context, filter SceneMarkerFilter, progress Progress) ([]SceneMarker, error) {
	return paginate(ctx, "scene markers", 100, progress, func(page, perPage int) ([]SceneMarker, int, error) {
		return c.FindSceneMarkers(ctx, filter, page, perPage)
	})
}

// FindSceneMarker returns one marker by id.
func (c *Client) FindSceneMarker(ctx context.Context, id string) (*SceneMarker, bool, error) {
	r, err := result[struct {
		Markers []SceneMarker `json:"scene_markers"`
	}](ctx, c, "finding scene marker "+id,
		`query($ids: [ID!]) { findSceneMarkers(ids: $ids) { scene_markers {`+SceneMarkerFields+`} } }`,
		map[string]any{"ids": []string{id}}, "findSceneMarkers")
	if isMarkerNotFound(err, id) {
		return nil, false, nil
	}
	if err != nil || len(r.Markers) == 0 {
		return nil, false, err
	}
	return &r.Markers[0], true, nil
}

// CreateSceneMarker creates a marker and returns its id.
func (c *Client) CreateSceneMarker(ctx context.Context, in SceneMarkerInput) (string, error) {
	if in.SceneID == "" || in.PrimaryTagID == "" {
		return "", fmt.Errorf("stash: creating scene marker: a scene and a primary tag are required")
	}
	input := map[string]any{"scene_id": in.SceneID, "title": in.Title, "seconds": in.Seconds, "primary_tag_id": in.PrimaryTagID}
	if in.EndSeconds != nil {
		input["end_seconds"] = *in.EndSeconds
	}
	putLists(input, map[string][]string{"tag_ids": in.TagIDs})
	return mutateID(ctx, c, "sceneMarkerCreate", "SceneMarkerCreateInput", input)
}

// UpdateSceneMarker writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateSceneMarker(ctx context.Context, update SceneMarkerUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating scene marker: no id")
	}
	_, err := mutateID(ctx, c, "sceneMarkerUpdate", "SceneMarkerUpdateInput", update.fields())
	return err
}

// ClearSceneMarkerFields empties the named SceneMarkerUpdateInput fields
// ("end_seconds", "tag_ids").
func (c *Client) ClearSceneMarkerFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "sceneMarkerUpdate", "SceneMarkerUpdateInput", id, fields, set("tag_ids"))
}

// DeleteSceneMarker removes a marker.
func (c *Client) DeleteSceneMarker(ctx context.Context, id string) error {
	return mutate(ctx, c, "deleting scene marker "+id, `mutation($id: ID!) { sceneMarkerDestroy(id: $id) }`, map[string]any{"id": id})
}

// DeleteSceneMarkers removes several markers in one request.
func (c *Client) DeleteSceneMarkers(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	return mutate(ctx, c, fmt.Sprintf("deleting %d scene markers", len(ids)),
		`mutation($ids: [ID!]!) { sceneMarkersDestroy(ids: $ids) }`, map[string]any{"ids": ids})
}

// AddSceneMarkerTags adds tags to markers, keeping the ones they have.
func (c *Client) AddSceneMarkerTags(ctx context.Context, tagIDs []string, markerIDs ...string) error {
	return c.bulkMarkers(ctx, "adding scene marker tags", markerIDs, map[string]any{"tag_ids": map[string]any{"ids": tagIDs, "mode": "ADD"}}, len(tagIDs))
}

// RemoveSceneMarkerTags removes tags from markers.
func (c *Client) RemoveSceneMarkerTags(ctx context.Context, tagIDs []string, markerIDs ...string) error {
	return c.bulkMarkers(ctx, "removing scene marker tags", markerIDs, map[string]any{"tag_ids": map[string]any{"ids": tagIDs, "mode": "REMOVE"}}, len(tagIDs))
}

// SetSceneMarkersPrimaryTag makes tagID the primary tag of every marker named.
func (c *Client) SetSceneMarkersPrimaryTag(ctx context.Context, tagID string, markerIDs ...string) error {
	return c.bulkMarkers(ctx, "setting scene markers' primary tag", markerIDs, map[string]any{"primary_tag_id": tagID}, len(tagID))
}

// SetSceneMarkersTitle gives every marker named the same title.
func (c *Client) SetSceneMarkersTitle(ctx context.Context, title string, markerIDs ...string) error {
	return c.bulkMarkers(ctx, "setting scene markers' title", markerIDs, map[string]any{"title": title}, 1)
}

func (c *Client) bulkMarkers(ctx context.Context, what string, ids []string, input map[string]any, n int) error {
	if len(ids) == 0 || n == 0 {
		return nil
	}
	input["ids"] = ids
	return mutate(ctx, c, what, `mutation($input: BulkSceneMarkerUpdateInput!) { bulkSceneMarkerUpdate(input: $input) { id } }`,
		map[string]any{"input": input})
}

// MarkerWall returns up to 80 random markers whose title contains q.
func (c *Client) MarkerWall(ctx context.Context, q string) ([]SceneMarker, error) {
	return result[[]SceneMarker](ctx, c, "reading the marker wall",
		`query($q: String) { markerWall(q: $q) {`+SceneMarkerFields+`} }`, map[string]any{"q": q}, "markerWall")
}

// MarkerString is one distinct marker title and how many markers use it.
type MarkerString struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Count int    `json:"count"`
}

// MarkerStrings returns the distinct marker titles matching q (empty: all),
// sorted by sort ("title" or "count"; empty is Stash's default).
func (c *Client) MarkerStrings(ctx context.Context, q, sort string) ([]MarkerString, error) {
	vars := map[string]any{}
	if q != "" {
		vars["q"] = q
	}
	if sort != "" {
		vars["sort"] = sort
	}
	return result[[]MarkerString](ctx, c, "reading marker titles",
		`query($q: String, $sort: String) { markerStrings(q: $q, sort: $sort) { id title count } }`, vars, "markerStrings")
}

// SceneMarkerTag is one primary tag of a scene's markers, with those markers.
type SceneMarkerTag struct {
	Tag     Tag           `json:"tag"`
	Markers []SceneMarker `json:"scene_markers"`
}

// SceneMarkerTags groups one scene's markers by primary tag.
func (c *Client) SceneMarkerTags(ctx context.Context, sceneID string) ([]SceneMarkerTag, error) {
	return result[[]SceneMarkerTag](ctx, c, "reading marker tags of scene "+sceneID,
		`query($id: ID!) { sceneMarkerTags(scene_id: $id) { tag { id name } scene_markers {`+SceneMarkerFields+`} } }`,
		map[string]any{"id": sceneID}, "sceneMarkerTags")
}

// isMarkerNotFound recognises Stash's answer for an id with no marker, an
// error rather than an empty list.
func isMarkerNotFound(err error, id string) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || len(apiErr.Errors) != 1 {
		return false
	}
	var got int
	if _, scanErr := fmt.Sscanf(apiErr.Errors[0].Message, "scene marker with id %d not found", &got); scanErr != nil {
		return false
	}
	want, convErr := strconv.Atoi(id)
	return convErr == nil && got == want
}
