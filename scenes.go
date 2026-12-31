package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SceneFields is the selection set [Scene] decodes from, for queries of your
// own through [Client.Execute].
const SceneFields = `
  id
  title
  code
  date
  production_date
  details
  director
  urls
  rating100
  organized
  o_counter
  files {
    id
    basename
    path
    size
    mod_time
    format
    width
    height
    duration
    video_codec
    audio_codec
    frame_rate
    bit_rate
    fingerprints { type value }
  }
  tags { id name }
  performers { id name gender }
  studio { id name }
  stash_ids { endpoint stash_id }
  galleries { id title }
  captions { language_code caption_type }
  groups { group { id name } scene_index }
  play_count
  play_history
  o_history
  play_duration
  last_played_at
  resume_time
  created_at
  updated_at
  custom_fields
  paths { screenshot preview webp stream sprite vtt funscript interactive_heatmap caption }
  interactive
  interactive_speed`

// FindScene returns one scene by ID.
func (c *Client) FindScene(ctx context.Context, id string) (scene *Scene, found bool, err error) {
	return c.FindSceneSelecting(ctx, id, SceneFields)
}

// FindSceneSelecting is [Client.FindScene] with the caller's selection set, for
// a server that lacks one of [SceneFields] or a call that needs few of them;
// fields left out stay zero.
func (c *Client) FindSceneSelecting(ctx context.Context, id, selection string) (scene *Scene, found bool, err error) {
	if strings.TrimSpace(selection) == "" {
		return nil, false, errors.New("stash: finding scene: empty selection")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($id: ID!) { findScene(id: $id) {` + selection + ` } }`,
		Variables: map[string]any{"id": id},
	})
	if err != nil {
		return nil, false, fmt.Errorf("stash: finding scene %s: %w", id, err)
	}
	var result struct {
		FindScene *Scene `json:"findScene"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding scene %s: %w", id, err)
	}
	if result.FindScene == nil {
		return nil, false, nil
	}
	return result.FindScene, true, nil
}

func findScenesQuery(selection string) string {
	return `
query FindScenes($filter: FindFilterType, $scene_filter: SceneFilterType) {
  findScenes(filter: $filter, scene_filter: $scene_filter) {
    count
    scenes {` + selection + `
    }
  }
}`
}

func stashIDCriterion(modifier, endpoint string) (map[string]any, error) {
	criterion := map[string]any{"modifier": modifier}
	if endpoint != "" {
		if strings.Contains(endpoint, "'") {
			return nil, errQuoteInEndpoint
		}
		criterion["endpoint"] = endpoint
	}
	return criterion, nil
}

// addShapeCriteria adds the title, missing-field, resolution and duration
// criteria.
func addShapeCriteria(sceneFilter map[string]any, filter SceneFilter) error {
	if filter.TitleContains != "" {
		sceneFilter["title"] = contains(filter.TitleContains)
	}
	if filter.Missing != "" {
		sceneFilter["is_missing"] = filter.Missing
	}
	resolution, err := resolutionCriterion(filter)
	if err != nil {
		return err
	}
	if resolution != nil {
		sceneFilter["resolution"] = resolution
	}
	if duration := durationCriterion(filter.DurationMin, filter.DurationMax); duration != nil {
		sceneFilter["duration"] = duration
	}
	return nil
}

func resolutionCriterion(filter SceneFilter) (map[string]any, error) {
	var set []map[string]any
	for _, r := range []struct{ value, modifier string }{
		{filter.Resolution, "EQUALS"},
		{filter.ResolutionBelow, "LESS_THAN"},
		{filter.ResolutionAbove, "GREATER_THAN"},
	} {
		if r.value != "" {
			set = append(set, map[string]any{"value": r.value, "modifier": r.modifier})
		}
	}
	switch len(set) {
	case 0:
		return nil, nil
	case 1:
		return set[0], nil
	default:
		return nil, errTwoResolutions
	}
}

// durationCriterion bounds whole seconds inclusively; Stash's one-sided forms
// are strict.
func durationCriterion(lo, hi int) map[string]any {
	switch {
	case lo > 0 && hi > 0:
		return map[string]any{"value": lo, "value2": hi, "modifier": "BETWEEN"}
	case lo > 0:
		return map[string]any{"value": lo - 1, "modifier": "GREATER_THAN"}
	case hi > 0:
		return map[string]any{"value": hi + 1, "modifier": "LESS_THAN"}
	}
	return nil
}

// SceneFilterCriteria renders a [SceneFilter] as Stash's criteria map,
// resolving names to ids.
func (c *Client) SceneFilterCriteria(ctx context.Context, filter SceneFilter) (map[string]any, error) {
	sceneFilter := map[string]any{}

	if filter.Organized != nil {
		sceneFilter["organized"] = *filter.Organized
	}

	if filter.HasStashID != nil {
		modifier := "IS_NULL"
		if *filter.HasStashID {
			modifier = "NOT_NULL"
		}
		criterion, err := stashIDCriterion(modifier, filter.StashIDEndpoint)
		if err != nil {
			return nil, err
		}
		sceneFilter["stash_id_endpoint"] = criterion
	}

	if err := addShapeCriteria(sceneFilter, filter); err != nil {
		return nil, err
	}

	if filter.PerformerName != "" {
		id, found, err := c.FindPerformerIDByName(ctx, filter.PerformerName)
		if err != nil {
			return nil, fmt.Errorf("stash: resolving performer %q: %w", filter.PerformerName, err)
		}
		if !found {
			return nil, fmt.Errorf("%w: %q", ErrPerformerNotFound, filter.PerformerName)
		}
		sceneFilter["performers"] = map[string]any{
			"value":    []string{id},
			"modifier": "INCLUDES_ALL",
		}
	}

	if filter.StudioName != "" {
		id, found, err := c.FindStudioIDByName(ctx, filter.StudioName)
		if err != nil {
			return nil, fmt.Errorf("stash: resolving studio %q: %w", filter.StudioName, err)
		}
		if !found {
			return nil, fmt.Errorf("%w: %q", ErrStudioNotFound, filter.StudioName)
		}
		// depth 0: this studio only.
		sceneFilter["studios"] = map[string]any{
			"value":    []string{id},
			"modifier": "INCLUDES_ALL",
			"depth":    0,
		}
	}

	// Stash takes one tags criterion.
	if len(filter.TagNames) > 0 && len(filter.ExcludeTagNames) > 0 {
		return nil, errTwoTagFilters
	}
	for _, tags := range []struct {
		names    []string
		modifier string
	}{
		{filter.TagNames, "INCLUDES_ALL"},
		{filter.ExcludeTagNames, "EXCLUDES"},
	} {
		if len(tags.names) == 0 {
			continue
		}
		ids := make([]string, 0, len(tags.names))
		for _, name := range tags.names {
			id, found, err := c.FindTagIDByName(ctx, name)
			if err != nil {
				return nil, fmt.Errorf("stash: resolving tag %q: %w", name, err)
			}
			if !found {
				return nil, fmt.Errorf("%w: %q", ErrTagNotFound, name)
			}
			ids = append(ids, id)
		}
		sceneFilter["tags"] = map[string]any{
			"value":    ids,
			"modifier": tags.modifier,
			"depth":    0,
		}
	}

	date, err := dateCriterion(filter)
	if err != nil {
		return nil, err
	}
	if date != nil {
		sceneFilter["date"] = date
	}

	if filter.PathContains != "" {
		sceneFilter["path"] = contains(filter.PathContains)
	}

	if filter.UpdatedAfter != "" {
		// Stash compares the stored RFC 3339 text with the value as text.
		if _, err := time.Parse(time.RFC3339, filter.UpdatedAfter); err != nil {
			return nil, fmt.Errorf("stash: UpdatedAfter %q is not an RFC 3339 timestamp; pass back an updated_at the server returned", filter.UpdatedAfter)
		}
		sceneFilter["updated_at"] = map[string]any{
			"value":    filter.UpdatedAfter,
			"modifier": "GREATER_THAN",
		}
	}

	if filter.MultiFile != nil {
		modifier := "EQUALS"
		if *filter.MultiFile {
			modifier = "GREATER_THAN"
		}
		sceneFilter["file_count"] = map[string]any{"value": 1, "modifier": modifier}
	}

	mergeCriteria(sceneFilter, filter.Criteria)
	return sceneFilter, nil
}

// FindScenes returns one page of scenes, sorted by path, and the total count.
func (c *Client) FindScenes(ctx context.Context, filter SceneFilter, page, perPage int) ([]Scene, int, error) {
	return c.FindScenesSelecting(ctx, filter, SceneFields, page, perPage)
}

// FindScenesSelecting is [Client.FindScenes] with the caller's selection set;
// fields left out stay zero.
func (c *Client) FindScenesSelecting(ctx context.Context, filter SceneFilter, selection string, page, perPage int) ([]Scene, int, error) {
	if strings.TrimSpace(selection) == "" {
		return nil, 0, errors.New("stash: finding scenes: empty selection")
	}
	sceneFilter, err := c.SceneFilterCriteria(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	findFilter := map[string]any{
		"page":      page,
		"per_page":  perPage,
		"sort":      "path",
		"direction": "ASC",
	}

	vars := map[string]any{"filter": findFilter}
	if len(sceneFilter) > 0 {
		vars["scene_filter"] = sceneFilter
	}

	data, err := c.do(ctx, graphqlRequest{Query: findScenesQuery(selection), Variables: vars})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding scenes (page %d): %w", page, err)
	}

	var result struct {
		FindScenes struct {
			Count  int     `json:"count"`
			Scenes []Scene `json:"scenes"`
		} `json:"findScenes"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding scenes: %w", err)
	}
	return result.FindScenes.Scenes, result.FindScenes.Count, nil
}

// Progress reports pagination: fetched so far and the first page's total.
type Progress func(fetched, total int)

// FindAllScenes pages through every scene matching the filter. Cancelling
// returns what was collected with ctx.Err().
func (c *Client) FindAllScenes(ctx context.Context, filter SceneFilter, progress Progress) ([]Scene, error) {
	return c.FindAllScenesSelecting(ctx, filter, SceneFields, 100, progress)
}

// FindAllScenesSelecting is [Client.FindAllScenes] with the caller's selection
// set and page size.
func (c *Client) FindAllScenesSelecting(ctx context.Context, filter SceneFilter, selection string, perPage int, progress Progress) ([]Scene, error) {
	if perPage < 1 {
		return nil, fmt.Errorf("stash: paginating scenes: page size %d", perPage)
	}
	return paginate(ctx, "scenes", perPage, progress, func(page, perPage int) ([]Scene, int, error) {
		return c.FindScenesSelecting(ctx, filter, selection, page, perPage)
	})
}

// UpdateScene writes the fields set on update, leaving the rest untouched.
func (c *Client) UpdateScene(ctx context.Context, update SceneUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: UpdateScene: ID is required")
	}
	input, err := update.fields()
	if err != nil {
		return fmt.Errorf("stash: updating scene %s: %w", update.ID, err)
	}
	_, err = c.do(ctx, graphqlRequest{
		Query:     `mutation($input: SceneUpdateInput!) { sceneUpdate(input: $input) { id } }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: updating scene %s: %w", update.ID, err)
	}
	return nil
}

func (u SceneUpdate) fields() (map[string]any, error) {
	b, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	var in map[string]any
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	for name, empty := range map[string]bool{
		"urls":          u.URLs != nil && len(u.URLs) == 0,
		"tag_ids":       u.TagIDs != nil && len(u.TagIDs) == 0,
		"performer_ids": u.PerformerIDs != nil && len(u.PerformerIDs) == 0,
		"gallery_ids":   u.GalleryIDs != nil && len(u.GalleryIDs) == 0,
		"stash_ids":     u.StashIDs != nil && len(u.StashIDs) == 0,
		"groups":        u.Groups != nil && len(u.Groups) == 0,
	} {
		if empty {
			in[name] = []any{}
		}
	}
	return in, nil
}

// SetSceneStashIDs replaces a scene's stash ids; nil clears them.
func (c *Client) SetSceneStashIDs(ctx context.Context, sceneID string, ids []StashID) error {
	if sceneID == "" {
		return fmt.Errorf("stash: setting stash ids: no scene id")
	}
	list := make([]map[string]string, 0, len(ids))
	for _, id := range ids {
		list = append(list, map[string]string{"endpoint": id.Endpoint, "stash_id": id.ID})
	}
	_, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: SceneUpdateInput!) { sceneUpdate(input: $input) { id } }`,
		Variables: map[string]any{"input": map[string]any{
			"id":        sceneID,
			"stash_ids": list,
		}},
	})
	if err != nil {
		return fmt.Errorf("stash: setting stash ids on scene %s: %w", sceneID, err)
	}
	return nil
}

// ClearSceneFields empties the named SceneUpdateInput fields.
func (c *Client) ClearSceneFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "sceneUpdate", "SceneUpdateInput", id, fields, sceneLists)
}

// FindDuplicateScenes returns groups of scenes whose phashes are within distance
// and runtimes within durationDiff seconds (negative: any). filter narrows the
// search; nil searches the library.
func (c *Client) FindDuplicateScenes(ctx context.Context, distance int, durationDiff float64, filter *SceneFilter) ([][]Scene, error) {
	vars := map[string]any{"distance": distance, "duration_diff": durationDiff}
	if filter != nil {
		criteria, err := c.SceneFilterCriteria(ctx, *filter)
		if err != nil {
			return nil, fmt.Errorf("stash: finding duplicate scenes: %w", err)
		}
		vars["scene_filter"] = criteria
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($distance: Int, $duration_diff: Float, $scene_filter: SceneFilterType) {
			findDuplicateScenes(distance: $distance, duration_diff: $duration_diff, scene_filter: $scene_filter) {` +
			SceneFields + ` } }`,
		Variables: vars,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: finding duplicate scenes: %w", err)
	}
	var result struct {
		FindDuplicateScenes [][]Scene `json:"findDuplicateScenes"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding duplicate scenes: %w", err)
	}
	return result.FindDuplicateScenes, nil
}

// SceneInput is a scene to create. Every field is optional and omitted when
// empty; FileIDs attaches existing files, the first becoming the primary one
// (taken from another scene if needed, but not if primary there).
type SceneInput struct {
	Title          string
	Code           string
	Details        string
	Director       string
	URLs           []string
	Date           string
	ProductionDate string
	Rating100      *int
	Organized      *bool
	StudioID       string
	GalleryIDs     []string
	PerformerIDs   []string
	Groups         []SceneGroupInput
	TagIDs         []string
	// CoverImage is a data URI; write-only.
	CoverImage   string
	StashIDs     []StashID
	FileIDs      []string
	CustomFields map[string]any
}

func (s SceneInput) fields() map[string]any {
	in := map[string]any{}
	putStrings(in, map[string]string{"title": s.Title, "code": s.Code, "details": s.Details, "director": s.Director,
		"date": s.Date, "production_date": s.ProductionDate, "studio_id": s.StudioID, "cover_image": s.CoverImage})
	putLists(in, map[string][]string{"urls": s.URLs, "gallery_ids": s.GalleryIDs, "performer_ids": s.PerformerIDs,
		"tag_ids": s.TagIDs, "file_ids": s.FileIDs})
	putBools(in, map[string]*bool{"organized": s.Organized})
	if s.Rating100 != nil {
		in["rating100"] = *s.Rating100
	}
	if len(s.Groups) > 0 {
		in["groups"] = s.Groups
	}
	if len(s.StashIDs) > 0 {
		in["stash_ids"] = s.StashIDs
	}
	if len(s.CustomFields) > 0 {
		in["custom_fields"] = s.CustomFields
	}
	return in
}

// CreateScene creates a scene and returns its id.
func (c *Client) CreateScene(ctx context.Context, in SceneInput) (string, error) {
	return mutateID(ctx, c, "sceneCreate", "SceneCreateInput", in.fields())
}

// UpdateScenes applies several updates in one request.
func (c *Client) UpdateScenes(ctx context.Context, updates ...SceneUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	inputs := make([]map[string]any, len(updates))
	for i, u := range updates {
		if u.ID == "" {
			return fmt.Errorf("stash: updating scenes: update %d has no id", i)
		}
		in, err := u.fields()
		if err != nil {
			return fmt.Errorf("stash: updating scenes: %w", err)
		}
		inputs[i] = in
	}
	return mutate(ctx, c, fmt.Sprintf("updating %d scenes", len(updates)),
		`mutation($input: [SceneUpdateInput!]!) { scenesUpdate(input: $input) { id } }`, map[string]any{"input": inputs})
}

// GenerateSceneScreenshot regenerates a scene's cover from the frame at the
// given second, or Stash's default frame when at is nil, and returns the job id.
func (c *Client) GenerateSceneScreenshot(ctx context.Context, id string, at *float64) (jobID string, err error) {
	vars := map[string]any{"id": id}
	if at != nil {
		vars["at"] = *at
	}
	return result[string](ctx, c, "generating a screenshot of scene "+id,
		`mutation($id: ID!, $at: Float) { sceneGenerateScreenshot(id: $id, at: $at) }`, vars, "sceneGenerateScreenshot")
}

// SceneWall returns up to 80 random scenes whose details contain q.
func (c *Client) SceneWall(ctx context.Context, q string) ([]Scene, error) {
	return result[[]Scene](ctx, c, "reading the scene wall",
		`query($q: String) { sceneWall(q: $q) {`+SceneFields+`} }`, map[string]any{"q": q}, "sceneWall")
}

// dateCriterion renders HasDate or the exclusive date bounds as Stash's date
// criterion, or nil when neither is set.
func dateCriterion(f SceneFilter) (map[string]any, error) {
	if f.HasDate != nil && (f.DateAfter != "" || f.DateBefore != "") {
		return nil, errHasDateWithBounds
	}
	if f.HasDate != nil {
		modifier := "IS_NULL"
		if *f.HasDate {
			modifier = "NOT_NULL"
		}
		// value is required even where the modifier ignores it.
		return map[string]any{"modifier": modifier, "value": ""}, nil
	}
	after, err := parseDateBound("DateAfter", f.DateAfter)
	if err != nil {
		return nil, err
	}
	before, err := parseDateBound("DateBefore", f.DateBefore)
	if err != nil {
		return nil, err
	}
	const day = "2006-01-02"
	switch {
	case !after.IsZero() && !before.IsZero():
		// One criterion holds both bounds, and Stash's BETWEEN is inclusive.
		return map[string]any{"modifier": "BETWEEN",
			"value": after.AddDate(0, 0, 1).Format(day), "value2": before.AddDate(0, 0, -1).Format(day)}, nil
	case !after.IsZero():
		return map[string]any{"modifier": "GREATER_THAN", "value": f.DateAfter}, nil
	case !before.IsZero():
		return map[string]any{"modifier": "LESS_THAN", "value": f.DateBefore}, nil
	}
	return nil, nil
}

// parseDateBound checks a date bound; Stash compares an unparseable one with
// the zero date instead of refusing it.
func parseDateBound(name, v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, fmt.Errorf("stash: %s %q is not a date in 2006-01-02 form", name, v)
	}
	return t, nil
}
